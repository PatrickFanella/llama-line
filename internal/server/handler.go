package server

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"time"

	"git.subcult.tv/PatrickFanella/llama-line/internal/proxy"
	"git.subcult.tv/PatrickFanella/llama-line/internal/queue"
)

func newUUID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// HandleInference enqueues the request, streams SSE status updates while waiting,
// then pipes the ollama response when dequeued.
func (s *Server) HandleInference(w http.ResponseWriter, r *http.Request) {
	clientName := clientNameFromCtx(r.Context())

	snap := s.queue.Snapshot()
	if snap.Depth >= snap.MaxDepth {
		writeError(w, http.StatusServiceUnavailable, "queue full", snap.Depth, snap.MaxDepth)
		return
	}

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	req := &queue.Request{
		ID:         newUUID(),
		ClientName: clientName,
		EnqueuedAt: time.Now(),
		Ctx:        ctx,
		Cancel:     cancel,
		ResponseCh: make(chan queue.Result, 1),
		StatusCh:   make(chan queue.StatusUpdate, 8),
		HTTPReq:    r,
	}

	if err := s.queue.Enqueue(req); err != nil {
		writeError(w, http.StatusServiceUnavailable, "queue full", snap.Depth, snap.MaxDepth)
		return
	}
	defer s.queue.Drop(req.ID)

	s.connectedClients.Add(1)
	defer s.connectedClients.Add(-1)

	SetSSEHeaders(w)
	heartbeat := time.NewTicker(time.Duration(s.cfg.HeartbeatIntervalSecs) * time.Second)
	defer heartbeat.Stop()

	for {
		select {
		case <-r.Context().Done():
			s.log.Info("client disconnected while queued", "client", clientName, "id", req.ID)
			return

		case update := <-req.StatusCh:
			WriteStatusEvent(w, update)

		case <-heartbeat.C:
			pos := s.queue.Positions()[req.ID]
			elapsed := int(time.Since(req.EnqueuedAt).Seconds())
			WriteStatusEvent(w, queue.StatusUpdate{Position: pos, WaitSeconds: elapsed, Status: "queued"})

		case result := <-req.ResponseCh:
			if result.Err != nil {
				// Headers already committed via SSE — write error as a final SSE event.
				WriteStatusEvent(w, queue.StatusUpdate{Status: result.Err.Error()})
				return
			}
			if result.Cancel != nil {
				defer result.Cancel()
			}
			defer result.Resp.Body.Close()
			proxy.PipeResponse(w, result.Resp, true) // SSE headers already committed
			return
		}
	}
}

// HandlePassThrough forwards non-inference requests to ollama immediately.
func (s *Server) HandlePassThrough(w http.ResponseWriter, r *http.Request) {
	req := &queue.Request{
		ID:         newUUID(),
		ClientName: clientNameFromCtx(r.Context()),
		Ctx:        r.Context(),
		HTTPReq:    r,
		StatusCh:   make(chan queue.StatusUpdate, 1),
	}
	result := s.forwarder.Forward(r.Context(), req)
	if result.Err != nil {
		writeError(w, http.StatusBadGateway, result.Err.Error(), 0, 0)
		return
	}
	defer result.Resp.Body.Close()
	proxy.PipeResponse(w, result.Resp, false) // no prior headers
}
