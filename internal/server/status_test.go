package server_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"git.subcult.tv/PatrickFanella/llama-line/internal/config"
	"git.subcult.tv/PatrickFanella/llama-line/internal/logger"
	"git.subcult.tv/PatrickFanella/llama-line/internal/proxy"
	"git.subcult.tv/PatrickFanella/llama-line/internal/queue"
	"git.subcult.tv/PatrickFanella/llama-line/internal/server"
)

func newTestServer() *server.Server {
	cfg := &config.Config{
		ListenAddr:            ":0",
		MaxQueueDepth:         10,
		HeartbeatIntervalSecs: 5,
	}
	q := queue.New(cfg.MaxQueueDepth)
	log := logger.New("error")
	fwd := proxy.New("http://127.0.0.1:1", 1, log) // unreachable — not used in status tests
	return server.New(cfg, q, fwd, log)
}

func TestHandleBrokerStatus_ReturnsJSON(t *testing.T) {
	srv := newTestServer()
	r := httptest.NewRequest("GET", "/broker/status", nil)
	w := httptest.NewRecorder()
	srv.HandleBrokerStatus(w, r)

	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", w.Code)
	}
	var resp map[string]interface{}
	if err := json.NewDecoder(w.Body).Decode(&resp); err != nil {
		t.Fatalf("decode error: %v", err)
	}
	for _, field := range []string{"queue_depth", "max_depth", "in_flight_client", "connected_clients"} {
		if _, ok := resp[field]; !ok {
			t.Errorf("missing field %q in response", field)
		}
	}
}

func TestHandleBrokerStatus_NoAuthRequired(t *testing.T) {
	srv := newTestServer()
	// No Authorization header — should still succeed
	r := httptest.NewRequest("GET", "/broker/status", nil)
	w := httptest.NewRecorder()
	srv.HandleBrokerStatus(w, r)
	if w.Code != http.StatusOK {
		t.Errorf("status = %d, want 200 (no auth required)", w.Code)
	}
}

func TestHandleBrokerStatus_BrokerHeader(t *testing.T) {
	srv := newTestServer()
	r := httptest.NewRequest("GET", "/broker/status", nil)
	w := httptest.NewRecorder()
	srv.HandleBrokerStatus(w, r)
	if w.Header().Get("X-Ollama-Broker") != "true" {
		t.Error("X-Ollama-Broker header missing")
	}
}
