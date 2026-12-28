package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// newTestPoller mirrors how startPolling constructs a Poller, minus the
// TUI-owned pieces.
func newTestPoller(t *testing.T, webhooks []WebhookConfig) (*Poller, chan TrackDetails) {
	t.Helper()

	trackChan := make(chan TrackDetails, 16)
	p := &Poller{
		mode:           ModeVirtualDJ,
		wsClients:      make(map[*websocket.Conn]bool),
		virtualDJDecks: make(map[string]TrackDetails),
		traktorDecks:   make(map[string]*TrackDetails),
		trackChan:      trackChan,
		logger:         testLogger(),
		upgrader:       websocket.Upgrader{ReadBufferSize: 1024, WriteBufferSize: 1024},
	}

	p.webhooks = NewWebhookDispatcher(webhooks, p.logger)
	t.Cleanup(p.webhooks.Stop)

	return p, trackChan
}

func postJSON(t *testing.T, handler http.HandlerFunc, body string) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	rec := httptest.NewRecorder()
	handler(rec, req)
	return rec
}

// This is the regression that motivated the change: BroadcastMessage used to
// return early when no WebSocket client was connected, which would have meant
// no webhooks in the headless case — the main reason to configure them.
func TestWebhookFiresWithNoWebSocketClients(t *testing.T) {
	cap := newCapture(1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cap.record(r)
	}))
	defer srv.Close()

	p, trackChan := newTestPoller(t, []WebhookConfig{{Name: "headless", URL: srv.URL}})

	if len(p.wsClients) != 0 {
		t.Fatal("precondition: no WebSocket clients should be connected")
	}

	if rec := postJSON(t, p.handleVirtualDJDeckLoaded,
		`{"deck":"1","artist":"Bicep","title":"Glue","remix":""}`); rec.Code != http.StatusOK {
		t.Fatalf("deckLoaded returned %d", rec.Code)
	}

	if rec := postJSON(t, p.handleVirtualDJActiveDeck, `{"deck":"1"}`); rec.Code != http.StatusOK {
		t.Fatalf("activeDeck returned %d", rec.Code)
	}

	cap.wait(t)

	var got TrackDetails
	if err := json.Unmarshal([]byte(cap.bodies[0]), &got); err != nil {
		t.Fatalf("webhook body was not valid JSON: %v", err)
	}
	if got.Artist != "Bicep" || got.Track != "Glue" {
		t.Errorf("webhook payload = %+v, want Bicep / Glue", got)
	}

	// The TUI must still receive the track.
	select {
	case tr := <-trackChan:
		if tr.Track != "Glue" {
			t.Errorf("trackChan got %q", tr.Track)
		}
	case <-time.After(time.Second):
		t.Error("track never reached trackChan")
	}
}

// WebSocket clients and webhooks must both be served from the same event.
func TestWebSocketAndWebhookBothReceive(t *testing.T) {
	cap := newCapture(1)
	hookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cap.record(r)
	}))
	defer hookSrv.Close()

	p, _ := newTestPoller(t, []WebhookConfig{{Name: "both", URL: hookSrv.URL}})

	wsSrv := httptest.NewServer(http.HandlerFunc(p.handleWebSocket))
	defer wsSrv.Close()

	conn, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(wsSrv.URL, "http")+"/ws", nil)
	if err != nil {
		t.Fatalf("could not dial WebSocket: %v", err)
	}
	defer conn.Close()

	// Wait for the server side to register the client.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		p.wsClientsMu.Lock()
		n := len(p.wsClients)
		p.wsClientsMu.Unlock()
		if n == 1 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	var wg sync.WaitGroup
	wg.Add(1)
	var wsPayload TrackDetails
	var wsErr error
	go func() {
		defer wg.Done()
		conn.SetReadDeadline(time.Now().Add(5 * time.Second))
		_, data, err := conn.ReadMessage()
		if err != nil {
			wsErr = err
			return
		}
		wsErr = json.Unmarshal(data, &wsPayload)
	}()

	postJSON(t, p.handleVirtualDJDeckLoaded, `{"deck":2,"artist":"Overmono","title":"So U Kno","remix":""}`)
	postJSON(t, p.handleVirtualDJActiveDeck, `{"deck":2}`)

	cap.wait(t)
	wg.Wait()

	if wsErr != nil {
		t.Fatalf("WebSocket client did not receive the track: %v", wsErr)
	}
	if wsPayload.Track != "So U Kno" {
		t.Errorf("WebSocket payload = %+v", wsPayload)
	}

	var hookPayload TrackDetails
	json.Unmarshal([]byte(cap.bodies[0]), &hookPayload)
	if hookPayload.Track != "So U Kno" {
		t.Errorf("webhook payload = %+v", hookPayload)
	}
}

// A repeated track must not re-fire the webhook; isNewTrack already gates this
// and the dispatch sits behind it.
func TestRepeatedTrackDoesNotRefire(t *testing.T) {
	cap := newCapture(1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cap.record(r)
	}))
	defer srv.Close()

	p, _ := newTestPoller(t, []WebhookConfig{{Name: "dedupe", URL: srv.URL}})

	postJSON(t, p.handleVirtualDJDeckLoaded, `{"deck":"1","artist":"Joy O","title":"Sicko Cell","remix":""}`)
	for i := 0; i < 3; i++ {
		postJSON(t, p.handleVirtualDJActiveDeck, `{"deck":"1"}`)
	}

	cap.wait(t)
	time.Sleep(300 * time.Millisecond) // allow any stray delivery to land

	cap.mu.Lock()
	defer cap.mu.Unlock()
	if len(cap.bodies) != 1 {
		t.Errorf("expected exactly 1 delivery for a repeated track, got %d", len(cap.bodies))
	}
}

// With no webhooks configured the dispatcher is nil; broadcasting must still work.
func TestBroadcastWorksWithNoWebhooksConfigured(t *testing.T) {
	p, trackChan := newTestPoller(t, nil)

	if p.webhooks != nil {
		t.Fatal("dispatcher should be nil when nothing is configured")
	}

	postJSON(t, p.handleVirtualDJDeckLoaded, `{"deck":"1","artist":"Four Tet","title":"Baby","remix":""}`)
	if rec := postJSON(t, p.handleVirtualDJActiveDeck, `{"deck":"1"}`); rec.Code != http.StatusOK {
		t.Fatalf("activeDeck returned %d", rec.Code)
	}

	select {
	case tr := <-trackChan:
		if tr.Track != "Baby" {
			t.Errorf("trackChan got %q", tr.Track)
		}
	case <-time.After(time.Second):
		t.Error("track never reached trackChan")
	}
}
