package server_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"git.subcult.tv/PatrickFanella/llama-line/internal/config"
	"git.subcult.tv/PatrickFanella/llama-line/internal/proxy"
	"git.subcult.tv/PatrickFanella/llama-line/internal/queue"
	"git.subcult.tv/PatrickFanella/llama-line/internal/server"
)

type adminHarness struct {
	serverURL string
	queue     *queue.Queue
	cleanup   func()
}

func newAdminHarness(t *testing.T, ollamaHandler http.HandlerFunc) adminHarness {
	t.Helper()
	fakeOllama := httptest.NewServer(ollamaHandler)
	cfg := &config.Config{
		ListenAddr:            "127.0.0.1:0",
		OllamaURL:             fakeOllama.URL,
		MaxQueueDepth:         5,
		RequestTimeoutSecs:    30,
		QueueWaitTimeoutSecs:  60,
		HeartbeatIntervalSecs: 60,
		OllamaRetryMaxSecs:    1,
		AdminKey:              "admin-secret",
		Keys:                  []config.APIKey{{Name: "test", Key: "secret"}},
	}
	q := queue.New(cfg.MaxQueueDepth)
	fwd := proxy.New(fakeOllama.URL, cfg.OllamaRetryMaxSecs, testLogger())
	forwardFn := func(ctx context.Context, r *queue.Request) queue.Result { return fwd.Forward(ctx, r) }
	dispatcher := queue.NewDispatcher(q, forwardFn, time.Duration(cfg.RequestTimeoutSecs)*time.Second, time.Duration(cfg.QueueWaitTimeoutSecs)*time.Second)
	srv := server.New(cfg, q, fwd, testLogger())

	mux := http.NewServeMux()
	mux.HandleFunc("/broker/status", srv.HandleBrokerStatus)
	mux.Handle("/admin/", srv.AdminHandler())
	mux.Handle("/", server.AuthMiddlewareFromKeys(cfg.Keys, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if server.IsInferenceEndpoint(r.URL.Path) {
			srv.HandleInference(w, r)
		} else {
			srv.HandlePassThrough(w, r)
		}
	})))

	ctx, cancel := context.WithCancel(context.Background())
	go dispatcher.Run(ctx)
	httpSrv := httptest.NewServer(mux)

	t.Cleanup(func() {
		cancel()
		httpSrv.CloseClientConnections()
		fakeOllama.CloseClientConnections()
	})

	return adminHarness{serverURL: httpSrv.URL, queue: q, cleanup: func() {
		cancel()
		httpSrv.CloseClientConnections()
		fakeOllama.CloseClientConnections()
	}}
}

func adminRequest(t *testing.T, method, url string, body io.Reader) *http.Request {
	t.Helper()
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("X-Admin-Key", "admin-secret")
	return req
}

func decodeJSON(t *testing.T, body io.ReadCloser) map[string]any {
	t.Helper()
	defer body.Close()
	var m map[string]any
	if err := json.NewDecoder(body).Decode(&m); err != nil {
		t.Fatalf("decode JSON: %v", err)
	}
	return m
}

func TestAdminAuth_MissingKey(t *testing.T) {
	h := newAdminHarness(t, func(w http.ResponseWriter, r *http.Request) {})
	req, _ := http.NewRequest(http.MethodGet, h.serverURL+"/admin/queue", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", resp.StatusCode)
	}
}

func TestAdminAuth_WrongKey(t *testing.T) {
	h := newAdminHarness(t, func(w http.ResponseWriter, r *http.Request) {})
	req, _ := http.NewRequest(http.MethodGet, h.serverURL+"/admin/queue", nil)
	req.Header.Set("X-Admin-Key", "wrong")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", resp.StatusCode)
	}
}

func TestAdminGetQueue_Empty(t *testing.T) {
	h := newAdminHarness(t, func(w http.ResponseWriter, r *http.Request) {})
	req := adminRequest(t, http.MethodGet, h.serverURL+"/admin/queue", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	m := decodeJSON(t, resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
	if m["depth"] != float64(0) {
		t.Errorf("depth = %v, want 0", m["depth"])
	}
}

func TestAdminDropRequest_NotFound(t *testing.T) {
	h := newAdminHarness(t, func(w http.ResponseWriter, r *http.Request) {})
	req := adminRequest(t, http.MethodDelete, h.serverURL+"/admin/queue/nonexistent-id", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want 404", resp.StatusCode)
	}
}

func TestAdminDrainQueue(t *testing.T) {
	// Block ollama so requests pile up in queue.
	block := make(chan struct{})
	h := newAdminHarness(t, func(w http.ResponseWriter, r *http.Request) {
		<-block
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"response":"ok"}`))
	})

	client := &http.Client{}

	// Send first request (will be in-flight, blocking ollama).
	go func() {
		req := authedRequest(t, http.MethodPost, h.serverURL+"/api/generate", strings.NewReader(`{}`))
		resp, _ := client.Do(req)
		if resp != nil {
			resp.Body.Close()
		}
	}()

	// Wait for queue to have in-flight.
	waitForCondition(t, 2*time.Second, func() bool {
		snap := h.queue.Snapshot()
		return snap.InFlightClient != ""
	})

	// Enqueue a second request.
	go func() {
		req := authedRequest(t, http.MethodPost, h.serverURL+"/api/generate", strings.NewReader(`{}`))
		resp, _ := client.Do(req)
		if resp != nil {
			resp.Body.Close()
		}
	}()

	waitForCondition(t, 2*time.Second, func() bool { return h.queue.Depth() == 1 })

	// Drain.
	req := adminRequest(t, http.MethodDelete, h.serverURL+"/admin/queue", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	m := decodeJSON(t, resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Errorf("status = %d, want 200", resp.StatusCode)
	}
	if m["dropped"] != float64(1) {
		t.Errorf("dropped = %v, want 1", m["dropped"])
	}
	if h.queue.Depth() != 0 {
		t.Errorf("queue depth after drain = %d, want 0", h.queue.Depth())
	}

	close(block) // unblock in-flight
}

func TestAdminGetInflight_None(t *testing.T) {
	h := newAdminHarness(t, func(w http.ResponseWriter, r *http.Request) {})
	req := adminRequest(t, http.MethodGet, h.serverURL+"/admin/inflight", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	m := decodeJSON(t, resp.Body)
	if m["in_flight"] != false {
		t.Errorf("in_flight = %v, want false", m["in_flight"])
	}
}

func TestAdminCancelInflight_None(t *testing.T) {
	h := newAdminHarness(t, func(w http.ResponseWriter, r *http.Request) {})
	req := adminRequest(t, http.MethodPost, h.serverURL+"/admin/inflight/cancel", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Errorf("status = %d, want 404", resp.StatusCode)
	}
}
