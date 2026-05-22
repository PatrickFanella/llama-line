package server

import (
	"context"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	"git.subcult.tv/PatrickFanella/llama-line/internal/config"
	"git.subcult.tv/PatrickFanella/llama-line/internal/proxy"
	"git.subcult.tv/PatrickFanella/llama-line/internal/queue"
)

// Server wires together config, queue, forwarder, and HTTP routing.
type Server struct {
	cfg              *config.Config
	queue            *queue.Queue
	forwarder        *proxy.Forwarder
	log              *slog.Logger
	connectedClients atomic.Int32
}

// New creates a Server.
func New(cfg *config.Config, q *queue.Queue, f *proxy.Forwarder, log *slog.Logger) *Server {
	return &Server{cfg: cfg, queue: q, forwarder: f, log: log}
}

// ListenAndServe starts the HTTP server and blocks until ctx is cancelled.
func (s *Server) ListenAndServe(ctx context.Context) error {
	mux := http.NewServeMux()

	mux.HandleFunc("/broker/status", s.HandleBrokerStatus)

	authed := AuthMiddleware(s.cfg.Keys, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if IsInferenceEndpoint(r.URL.Path) {
			s.HandleInference(w, r)
		} else {
			s.HandlePassThrough(w, r)
		}
	}))
	mux.Handle("/", authed)

	srv := &http.Server{
		Addr:    s.cfg.ListenAddr,
		Handler: mux,
	}

	go func() {
		<-ctx.Done()
		shutCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		srv.Shutdown(shutCtx)
	}()

	s.log.Info("listening", "addr", s.cfg.ListenAddr)
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		return err
	}
	return nil
}
