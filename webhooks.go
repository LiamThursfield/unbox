package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"sort"
	"strings"
	"sync"
	"text/template"
	"time"
)

// webhookSlotDepth is deliberately 1. "Now playing" is a last-write-wins value:
// if delivery is slow and two tracks land in the meantime, the newest one is
// the only one worth sending. A deeper queue would faithfully deliver a stale
// track after a fresh one, which is worse than dropping it.
const webhookSlotDepth = 1

// webhookTarget owns exactly one endpoint: its config, its compiled body
// template, its HTTP client, its pending-track slot and its delivery stats.
type webhookTarget struct {
	cfg    WebhookConfig
	tmpl   *template.Template
	client *http.Client
	slot   chan TrackDetails
	logger *log.Logger

	mu       sync.Mutex
	sent     int
	failed   int
	dropped  int
	lastErr  error
	lastSent time.Time
}

// WebhookDispatcher fans new tracks out to every configured endpoint without
// ever blocking the caller.
type WebhookDispatcher struct {
	targets []*webhookTarget
	logger  *log.Logger
	ctx     context.Context
	cancel  context.CancelFunc
	wg      sync.WaitGroup
	once    sync.Once
}

// templateFuncs are available inside bodyTemplate.
//
//	{{json .Artist}}  -> "Fred again.."   (includes the surrounding quotes)
//	{{esc .Artist}}   ->  Fred again..    (escaped for use *inside* a JSON string)
var templateFuncs = template.FuncMap{
	"json": func(v interface{}) (string, error) {
		b, err := json.Marshal(v)
		if err != nil {
			return "", err
		}
		return string(b), nil
	},
	"esc": func(v interface{}) (string, error) {
		b, err := json.Marshal(v)
		if err != nil {
			return "", err
		}
		s := string(b)
		if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
			return s[1 : len(s)-1], nil
		}
		return s, nil
	},
	"upper": strings.ToUpper,
	"lower": strings.ToLower,
}

// NewWebhookDispatcher builds and starts a worker per valid endpoint. Invalid
// or disabled entries are logged and skipped rather than failing the whole
// startup. Returns nil when nothing is configured.
func NewWebhookDispatcher(cfgs []WebhookConfig, logger *log.Logger) *WebhookDispatcher {
	ctx, cancel := context.WithCancel(context.Background())

	d := &WebhookDispatcher{
		logger: logger,
		ctx:    ctx,
		cancel: cancel,
	}

	for _, raw := range cfgs {
		cfg := raw.normalized()

		if cfg.Disabled {
			logger.Printf("Webhooks: skipping disabled endpoint %q\n", cfg.Name)
			continue
		}

		if err := cfg.validate(); err != nil {
			logger.Printf("Webhooks: skipping endpoint %q: %v\n", cfg.Name, err)
			continue
		}

		var tmpl *template.Template
		if cfg.BodyTemplate != "" {
			parsed, err := template.New(cfg.Name).Funcs(templateFuncs).Parse(cfg.BodyTemplate)
			if err != nil {
				logger.Printf("Webhooks: skipping endpoint %q: bad bodyTemplate: %v\n", cfg.Name, err)
				continue
			}
			tmpl = parsed
		}

		target := &webhookTarget{
			cfg:    cfg,
			tmpl:   tmpl,
			slot:   make(chan TrackDetails, webhookSlotDepth),
			logger: logger,
			// A dedicated client. Poller.httpClient sets InsecureSkipVerify
			// for scraping, which must never carry a user's auth headers.
			client: &http.Client{
				Timeout: time.Duration(cfg.TimeoutSeconds)*time.Second + 5*time.Second,
				Transport: &http.Transport{
					MaxIdleConnsPerHost: 2,
					IdleConnTimeout:     90 * time.Second,
				},
			},
		}

		d.targets = append(d.targets, target)

		d.wg.Add(1)
		go func() {
			defer d.wg.Done()
			target.run(ctx)
		}()

		logger.Printf("Webhooks: endpoint %q ready (%s %s, artwork=%v, template=%v, headers=%v)\n",
			cfg.Name, cfg.Method, cfg.URL, cfg.IncludeArtwork, tmpl != nil, headerNames(cfg.Headers))
	}

	if len(d.targets) == 0 {
		cancel()
		return nil
	}

	return d
}

// headerNames lists configured header keys without their values, which are
// frequently bearer tokens and must stay out of the log viewer.
func headerNames(headers map[string]string) []string {
	names := make([]string, 0, len(headers))
	for k := range headers {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// Dispatch hands a track to every endpoint. It never blocks and is safe to
// call on a nil dispatcher, so callers need no guard.
func (d *WebhookDispatcher) Dispatch(track TrackDetails) {
	if d == nil {
		return
	}

	for _, t := range d.targets {
		t.offer(track)
	}
}

// Stop cancels in-flight requests and waits for the workers to exit.
func (d *WebhookDispatcher) Stop() {
	if d == nil {
		return
	}

	d.once.Do(func() {
		d.cancel()
		d.wg.Wait()
		d.logger.Println("Webhooks: dispatcher stopped.")
	})
}

// Count reports how many endpoints are live.
func (d *WebhookDispatcher) Count() int {
	if d == nil {
		return 0
	}
	return len(d.targets)
}

// Status returns one human-readable line per endpoint for the TUI.
func (d *WebhookDispatcher) Status() []string {
	if d == nil {
		return nil
	}

	lines := make([]string, 0, len(d.targets))
	for _, t := range d.targets {
		lines = append(lines, t.status())
	}
	return lines
}

// offer places a track in the target's slot, evicting any older track that has
// not been sent yet. Bounded so a pathological scheduling interleaving can
// never spin here — the poller goroutine must not be held up.
func (t *webhookTarget) offer(track TrackDetails) {
	for i := 0; i < 4; i++ {
		select {
		case t.slot <- track:
			return
		default:
		}

		select {
		case stale := <-t.slot:
			t.mu.Lock()
			t.dropped++
			t.mu.Unlock()
			t.logger.Printf("Webhook[%s]: superseding undelivered track '%s - %s'\n",
				t.cfg.Name, stale.Artist, stale.Track)
		default:
		}
	}

	t.mu.Lock()
	t.dropped++
	t.mu.Unlock()
	t.logger.Printf("Webhook[%s]: slot contended, dropping '%s - %s'\n",
		t.cfg.Name, track.Artist, track.Track)
}

func (t *webhookTarget) run(ctx context.Context) {
	t.logger.Printf("Webhook[%s]: worker started.\n", t.cfg.Name)

	for {
		select {
		case <-ctx.Done():
			t.logger.Printf("Webhook[%s]: worker stopping.\n", t.cfg.Name)
			return
		case track := <-t.slot:
			t.deliver(ctx, track)
		}
	}
}

// deliver posts one track, retrying with exponential backoff. A retry is
// abandoned as soon as a newer track arrives: delivering the old one at that
// point would leave the endpoint showing the wrong song.
func (t *webhookTarget) deliver(ctx context.Context, track TrackDetails) {
	backoff := time.Second

	for attempt := 1; attempt <= t.cfg.MaxAttempts; attempt++ {
		status, err := t.post(ctx, track)
		if err == nil {
			t.mu.Lock()
			t.sent++
			t.lastErr = nil
			t.lastSent = time.Now()
			t.mu.Unlock()
			t.logger.Printf("Webhook[%s]: delivered '%s - %s' (%s)\n",
				t.cfg.Name, track.Artist, track.Track, status)
			return
		}

		if ctx.Err() != nil {
			t.logger.Printf("Webhook[%s]: shutting down, abandoning '%s - %s'\n",
				t.cfg.Name, track.Artist, track.Track)
			return
		}

		if len(t.slot) > 0 {
			t.logger.Printf("Webhook[%s]: newer track queued, abandoning retry of '%s - %s' (%v)\n",
				t.cfg.Name, track.Artist, track.Track, err)
			return
		}

		if attempt == t.cfg.MaxAttempts {
			t.mu.Lock()
			t.failed++
			t.lastErr = err
			t.mu.Unlock()
			t.logger.Printf("Webhook[%s]: giving up on '%s - %s' after %d attempts: %v\n",
				t.cfg.Name, track.Artist, track.Track, attempt, err)
			return
		}

		t.logger.Printf("Webhook[%s]: attempt %d/%d failed (%v), retrying in %s\n",
			t.cfg.Name, attempt, t.cfg.MaxAttempts, err, backoff)

		select {
		case <-ctx.Done():
			return
		case <-time.After(backoff):
		}
		backoff *= 2
	}
}

func (t *webhookTarget) post(ctx context.Context, track TrackDetails) (string, error) {
	body, contentType, err := t.buildBody(track)
	if err != nil {
		return "", fmt.Errorf("could not build body: %w", err)
	}

	reqCtx, cancel := context.WithTimeout(ctx, time.Duration(t.cfg.TimeoutSeconds)*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, t.cfg.Method, t.cfg.URL, bytes.NewReader(body))
	if err != nil {
		return "", err
	}

	req.Header.Set("Content-Type", contentType)
	req.Header.Set("User-Agent", "unbox")
	for k, v := range t.cfg.Headers {
		req.Header.Set(k, v)
	}

	resp, err := t.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	// Drain a bounded amount so the connection can be reused.
	io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return resp.Status, fmt.Errorf("endpoint returned %s", resp.Status)
	}

	return resp.Status, nil
}

// buildBody renders the outbound payload. Artwork is a base64 data URL of the
// full cover image — routinely hundreds of kilobytes — so it is stripped
// unless the endpoint explicitly asks for it.
func (t *webhookTarget) buildBody(track TrackDetails) ([]byte, string, error) {
	payload := track
	if !t.cfg.IncludeArtwork {
		payload.Artwork = ""
	}

	if t.tmpl == nil {
		data, err := json.Marshal(payload)
		return data, defaultWebhookContentType, err
	}

	var buf bytes.Buffer
	if err := t.tmpl.Execute(&buf, payload); err != nil {
		return nil, "", err
	}

	return buf.Bytes(), t.cfg.ContentType, nil
}

func (t *webhookTarget) status() string {
	t.mu.Lock()
	defer t.mu.Unlock()

	switch {
	case t.lastErr != nil:
		return fmt.Sprintf("%s: failing (%v)", t.cfg.Name, t.lastErr)
	case t.sent > 0:
		return fmt.Sprintf("%s: %d sent, last %s", t.cfg.Name, t.sent, t.lastSent.Format("15:04:05"))
	default:
		return fmt.Sprintf("%s: idle", t.cfg.Name)
	}
}
