package main

import (
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func testLogger() *log.Logger {
	return log.New(io.Discard, "", 0)
}

func sampleTrack() TrackDetails {
	return TrackDetails{
		Artist:  `Fred again..`,
		Track:   `Rumble "VIP"`,
		Label:   "Atlantic",
		BPM:     140,
		Artwork: "data:image/jpeg;base64,AAAA",
		Time:    time.Now(),
	}
}

// capture collects request bodies from a test endpoint.
type capture struct {
	mu      sync.Mutex
	bodies  []string
	headers []http.Header
	done    chan struct{}
	want    int
}

func newCapture(want int) *capture {
	return &capture{done: make(chan struct{}), want: want}
}

func (c *capture) record(r *http.Request) {
	body, _ := io.ReadAll(r.Body)

	c.mu.Lock()
	defer c.mu.Unlock()

	c.bodies = append(c.bodies, string(body))
	c.headers = append(c.headers, r.Header.Clone())
	if len(c.bodies) == c.want {
		close(c.done)
	}
}

func (c *capture) wait(t *testing.T) {
	t.Helper()
	select {
	case <-c.done:
	case <-time.After(5 * time.Second):
		c.mu.Lock()
		got := len(c.bodies)
		c.mu.Unlock()
		t.Fatalf("timed out waiting for %d request(s), got %d", c.want, got)
	}
}

func TestDispatchStripsArtworkByDefault(t *testing.T) {
	cap := newCapture(1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cap.record(r)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	d := NewWebhookDispatcher([]WebhookConfig{{Name: "t", URL: srv.URL}}, testLogger())
	if d == nil {
		t.Fatal("dispatcher should not be nil for one valid endpoint")
	}
	defer d.Stop()

	d.Dispatch(sampleTrack())
	cap.wait(t)

	var got TrackDetails
	if err := json.Unmarshal([]byte(cap.bodies[0]), &got); err != nil {
		t.Fatalf("body was not valid JSON: %v", err)
	}

	if got.Artwork != "" {
		t.Errorf("artwork should be stripped by default, got %q", got.Artwork)
	}
	if got.Artist != "Fred again.." || got.Track != `Rumble "VIP"` {
		t.Errorf("unexpected payload: %+v", got)
	}
	if ct := cap.headers[0].Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q, want application/json", ct)
	}
}

func TestDispatchIncludesArtworkWhenRequested(t *testing.T) {
	cap := newCapture(1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cap.record(r)
	}))
	defer srv.Close()

	d := NewWebhookDispatcher([]WebhookConfig{
		{Name: "t", URL: srv.URL, IncludeArtwork: true},
	}, testLogger())
	defer d.Stop()

	d.Dispatch(sampleTrack())
	cap.wait(t)

	var got TrackDetails
	json.Unmarshal([]byte(cap.bodies[0]), &got)
	if got.Artwork == "" {
		t.Error("artwork should be present when includeArtwork is true")
	}
}

func TestBodyTemplateEscapesJSON(t *testing.T) {
	cap := newCapture(1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cap.record(r)
	}))
	defer srv.Close()

	d := NewWebhookDispatcher([]WebhookConfig{{
		Name:         "discord",
		URL:          srv.URL,
		BodyTemplate: `{"content":"Now playing: {{esc .Artist}} - {{esc .Track}}"}`,
		Headers:      map[string]string{"Authorization": "Bearer secret"},
	}}, testLogger())
	defer d.Stop()

	d.Dispatch(sampleTrack())
	cap.wait(t)

	// The track title contains quotes; the rendered body must still parse.
	var got struct {
		Content string `json:"content"`
	}
	if err := json.Unmarshal([]byte(cap.bodies[0]), &got); err != nil {
		t.Fatalf("templated body was not valid JSON (%s): %v", cap.bodies[0], err)
	}

	want := `Now playing: Fred again.. - Rumble "VIP"`
	if got.Content != want {
		t.Errorf("content = %q, want %q", got.Content, want)
	}

	if auth := cap.headers[0].Get("Authorization"); auth != "Bearer secret" {
		t.Errorf("Authorization header = %q", auth)
	}
}

func TestRetriesThenSucceeds(t *testing.T) {
	var attempts int32
	cap := newCapture(1)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&attempts, 1) == 1 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		cap.record(r)
	}))
	defer srv.Close()

	d := NewWebhookDispatcher([]WebhookConfig{{Name: "flaky", URL: srv.URL}}, testLogger())
	defer d.Stop()

	d.Dispatch(sampleTrack())
	cap.wait(t)

	if n := atomic.LoadInt32(&attempts); n != 2 {
		t.Errorf("expected 2 attempts (1 fail + 1 success), got %d", n)
	}
}

// A slow endpoint must receive the newest track, not a backlog of stale ones.
func TestCoalescesToLatestTrack(t *testing.T) {
	release := make(chan struct{})
	cap := newCapture(2)

	var seen int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if atomic.AddInt32(&seen, 1) == 1 {
			<-release // hold the first request open
		}
		cap.record(r)
	}))
	defer srv.Close()

	d := NewWebhookDispatcher([]WebhookConfig{{Name: "slow", URL: srv.URL}}, testLogger())
	defer d.Stop()

	first := sampleTrack()
	first.Track = "first"
	d.Dispatch(first)

	// Wait until the worker is actually blocked in the handler.
	deadline := time.Now().Add(2 * time.Second)
	for atomic.LoadInt32(&seen) == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}

	for _, name := range []string{"second", "third", "fourth"} {
		next := sampleTrack()
		next.Track = name
		d.Dispatch(next)
	}

	close(release)
	cap.wait(t)

	cap.mu.Lock()
	defer cap.mu.Unlock()

	if len(cap.bodies) != 2 {
		t.Fatalf("expected exactly 2 deliveries, got %d", len(cap.bodies))
	}

	var last TrackDetails
	json.Unmarshal([]byte(cap.bodies[1]), &last)
	if last.Track != "fourth" {
		t.Errorf("second delivery should be the newest track, got %q", last.Track)
	}
}

func TestInvalidEndpointsAreSkipped(t *testing.T) {
	d := NewWebhookDispatcher([]WebhookConfig{
		{Name: "no-url"},
		{Name: "bad-scheme", URL: "ftp://example.com"},
		{Name: "bad-template", URL: "https://example.com", BodyTemplate: "{{"},
		{Name: "disabled", URL: "https://example.com", Disabled: true},
	}, testLogger())

	if d != nil {
		t.Errorf("expected nil dispatcher, got %d target(s)", d.Count())
		d.Stop()
	}
}

// A nil dispatcher is the no-webhooks-configured case and must be inert.
func TestNilDispatcherIsSafe(t *testing.T) {
	var d *WebhookDispatcher
	d.Dispatch(sampleTrack())
	d.Stop()
	if d.Count() != 0 || d.Status() != nil {
		t.Error("nil dispatcher should report no targets")
	}
}

func TestWebhookDefaultsApplied(t *testing.T) {
	got := WebhookConfig{URL: "https://example.com/hook"}.normalized()

	if got.Method != "POST" {
		t.Errorf("Method = %q, want POST", got.Method)
	}
	if got.TimeoutSeconds != defaultWebhookTimeoutSecs {
		t.Errorf("TimeoutSeconds = %d", got.TimeoutSeconds)
	}
	if got.MaxAttempts != defaultWebhookAttempts {
		t.Errorf("MaxAttempts = %d", got.MaxAttempts)
	}
	if got.Name != "https://example.com/hook" {
		t.Errorf("Name should fall back to URL, got %q", got.Name)
	}
}
