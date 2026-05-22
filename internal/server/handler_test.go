package server_test

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"git.subcult.tv/PatrickFanella/llama-line/internal/config"
	"git.subcult.tv/PatrickFanella/llama-line/internal/proxy"
	"git.subcult.tv/PatrickFanella/llama-line/internal/queue"
	"git.subcult.tv/PatrickFanella/llama-line/internal/server"
)

func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func testConfig(ollamaURL string) *config.Config {
	return &config.Config{
		ListenAddr:            "127.0.0.1:0",
		OllamaURL:             ollamaURL,
		MaxQueueDepth:         5,
		RequestTimeoutSecs:    30,
		QueueWaitTimeoutSecs:  60,
		HeartbeatIntervalSecs: 60,
		OllamaRetryMaxSecs:    1,
		Keys:                  []config.APIKey{{Name: "test", Key: "secret"}},
	}
}

type testHarness struct {
	serverURL string
	queue     *queue.Queue
	cleanup   func()
}

func newTestHarness(t *testing.T, ollamaHandler http.HandlerFunc) testHarness {
	t.Helper()

	fakeOllama := httptest.NewServer(ollamaHandler)
	cfg := testConfig(fakeOllama.URL)
	q := queue.New(cfg.MaxQueueDepth)
	fwd := proxy.New(fakeOllama.URL, cfg.OllamaRetryMaxSecs, testLogger())
	forwardFn := func(ctx context.Context, r *queue.Request) queue.Result { return fwd.Forward(ctx, r) }
	dispatcher := queue.NewDispatcher(q, forwardFn, time.Duration(cfg.RequestTimeoutSecs)*time.Second, time.Duration(cfg.QueueWaitTimeoutSecs)*time.Second)
	srv := server.New(cfg, q, fwd, testLogger())

	mux := http.NewServeMux()
	mux.HandleFunc("/broker/status", srv.HandleBrokerStatus)
	mux.Handle("/", server.AuthMiddleware(cfg.Keys, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if server.IsInferenceEndpoint(r.URL.Path) {
			srv.HandleInference(w, r)
			return
		}
		srv.HandlePassThrough(w, r)
	})))

	ctx, cancel := context.WithCancel(context.Background())
	go dispatcher.Run(ctx)
	httpSrv := httptest.NewServer(mux)

	cleanup := func() {
		cancel()
		httpSrv.CloseClientConnections()
		fakeOllama.CloseClientConnections()
	}

	t.Cleanup(cleanup)

	return testHarness{serverURL: httpSrv.URL, queue: q, cleanup: cleanup}
}

func authedRequest(t *testing.T, method, url string, body io.Reader) *http.Request {
	t.Helper()
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer secret")
	return req
}

func waitForLine(t *testing.T, body io.ReadCloser) map[string]any {
	t.Helper()
	scanner := bufio.NewScanner(body)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		var got map[string]any
		if err := json.Unmarshal([]byte(payload), &got); err != nil {
			t.Fatalf("decode SSE payload: %v", err)
		}
		return got
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scan SSE: %v", err)
	}
	t.Fatal("no SSE data line received")
	return nil
}

func waitForCondition(t *testing.T, timeout time.Duration, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("condition not met before timeout")
}

func TestHandlerInference_QueuedSSEPosition(t *testing.T) {
	var count atomic.Int32
	releaseHeaders := make(chan struct{})
	releaseBody := make(chan struct{})
	firstSeen := make(chan struct{}, 1)
	harness := newTestHarness(t, func(w http.ResponseWriter, r *http.Request) {
		switch count.Add(1) {
		case 1:
			firstSeen <- struct{}{}
			<-releaseHeaders
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusOK)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			<-releaseBody
			_, _ = w.Write([]byte(`{"response":"first"}`))
		default:
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"response":"second"}`))
		}
	})

	client := &http.Client{}
	firstRespCh := make(chan *http.Response, 1)
	firstErrCh := make(chan error, 1)
	go func() {
		req := authedRequest(t, http.MethodPost, harness.serverURL+"/api/generate", strings.NewReader(`{}`))
		resp, err := client.Do(req)
		if err != nil {
			firstErrCh <- err
			return
		}
		firstRespCh <- resp
	}()

	select {
	case <-firstSeen:
	case err := <-firstErrCh:
		t.Fatalf("first request failed: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for first upstream request")
	}

	secondRespCh := make(chan *http.Response, 1)
	secondErrCh := make(chan error, 1)
	go func() {
		secondReq := authedRequest(t, http.MethodPost, harness.serverURL+"/api/generate", strings.NewReader(`{}`))
		resp, err := client.Do(secondReq)
		if err != nil {
			secondErrCh <- err
			return
		}
		secondRespCh <- resp
	}()

	waitForCondition(t, 2*time.Second, func() bool { return harness.queue.Depth() == 1 })
	close(releaseHeaders)

	var secondResp *http.Response
	select {
	case secondResp = <-secondRespCh:
	case err := <-secondErrCh:
		t.Fatalf("second request failed: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for second response")
	}
	defer secondResp.Body.Close()

	got := waitForLine(t, secondResp.Body)
	if got["position"] != float64(1) {
		t.Fatalf("position = %v, want 1", got["position"])
	}
	if got["status"] != "queued" {
		t.Fatalf("status = %v, want queued", got["status"])
	}

	close(releaseBody)

	select {
	case resp := <-firstRespCh:
		defer resp.Body.Close()
		_, _ = io.ReadAll(resp.Body)
	case err := <-firstErrCh:
		t.Fatalf("first request failed: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for first response")
	}
}

func TestHandlerInference_ClientDisconnect(t *testing.T) {
	started := make(chan struct{}, 1)
	harness := newTestHarness(t, func(w http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		<-r.Context().Done()
	})

	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, harness.serverURL+"/api/generate", strings.NewReader(`{}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer secret")

	client := &http.Client{}
	go func() {
		resp, _ := client.Do(req)
		if resp != nil {
			resp.Body.Close()
		}
	}()

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for upstream request")
	}

	time.AfterFunc(50*time.Millisecond, cancel)

	waitForCondition(t, 2*time.Second, func() bool { return harness.queue.Depth() == 0 })
}

func TestHandlerPassThrough(t *testing.T) {
	harness := newTestHarness(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"models":[]}`))
	})

	req := authedRequest(t, http.MethodGet, harness.serverURL+"/api/tags", nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("request failed: %v", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read body: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if string(body) != `{"models":[]}` {
		t.Fatalf("body = %s, want {\"models\":[]}", body)
	}
	if resp.Header.Get("X-Ollama-Broker") != "true" {
		t.Fatalf("X-Ollama-Broker = %q, want true", resp.Header.Get("X-Ollama-Broker"))
	}
}
