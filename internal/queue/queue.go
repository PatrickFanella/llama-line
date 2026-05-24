package queue

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"
)

// Sentinel errors.
var (
	ErrQueueFull        = errors.New("queue full")
	ErrQueueWaitTimeout = errors.New("queue wait timeout")
	ErrRequestTimeout   = errors.New("request timeout")
)

// StatusUpdate is an SSE payload sent to a waiting client.
type StatusUpdate struct {
	Position    int    `json:"position"`
	WaitSeconds int    `json:"wait_seconds"`
	Status      string `json:"status,omitempty"` // "queued", "ollama_unavailable"
}

// Result is the outcome of a forwarded request.
type Result struct {
	Resp *http.Response
	Err  error
	// Cancel releases resources held by the per-request timeout context.
	// The consumer of Resp.Body (the handler) MUST call Cancel after fully
	// reading the body; calling it sooner cancels the body stream mid-flight.
	Cancel context.CancelFunc
}

// Request represents a single queued inference request.
type Request struct {
	ID         string
	ClientName string
	EnqueuedAt time.Time
	Ctx        context.Context
	Cancel     context.CancelFunc
	ResponseCh chan Result
	StatusCh   chan StatusUpdate
	HTTPReq    *http.Request
}

// QueueSnapshot is a point-in-time view of queue state.
type QueueSnapshot struct {
	Depth          int
	MaxDepth       int
	InFlightClient string // empty if none
}

// Queue is a concurrency-safe FIFO queue of inference requests.
type Queue struct {
	mu       sync.Mutex
	items    []*Request
	maxDepth int
	inFlight *Request
	notify   chan struct{}
}

// New creates a Queue with the given maximum depth.
func New(maxDepth int) *Queue {
	return &Queue{
		maxDepth: maxDepth,
		notify:   make(chan struct{}, 1),
	}
}

// Enqueue adds r to the queue. Returns ErrQueueFull if at capacity.
func (q *Queue) Enqueue(r *Request) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if len(q.items) >= q.maxDepth {
		return ErrQueueFull
	}
	q.items = append(q.items, r)
	// Wake Dequeue if it is blocking.
	select {
	case q.notify <- struct{}{}:
	default:
	}
	return nil
}

// Dequeue blocks until a request is available or ctx is cancelled.
// Returns nil if ctx is cancelled.
func (q *Queue) Dequeue(ctx context.Context) *Request {
	for {
		q.mu.Lock()
		if len(q.items) > 0 {
			r := q.items[0]
			q.items = q.items[1:]
			q.inFlight = r
			q.mu.Unlock()
			return r
		}
		q.mu.Unlock()

		select {
		case <-ctx.Done():
			return nil
		case <-q.notify:
			// retry
		}
	}
}

// Drop removes the request with the given ID from the queue (not in-flight).
func (q *Queue) Drop(id string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	for i, r := range q.items {
		if r.ID == id {
			q.items = append(q.items[:i], q.items[i+1:]...)
			return
		}
	}
}

// Complete clears the in-flight request.
func (q *Queue) Complete() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.inFlight = nil
}

// Depth returns the number of queued (not in-flight) requests.
func (q *Queue) Depth() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return len(q.items)
}

// Snapshot returns a point-in-time view of queue state.
func (q *Queue) Snapshot() QueueSnapshot {
	q.mu.Lock()
	defer q.mu.Unlock()
	s := QueueSnapshot{
		Depth:    len(q.items),
		MaxDepth: q.maxDepth,
	}
	if q.inFlight != nil {
		s.InFlightClient = q.inFlight.ClientName
	}
	return s
}

// Positions returns a map of request ID to 1-based queue position.
func (q *Queue) Positions() map[string]int {
	q.mu.Lock()
	defer q.mu.Unlock()
	m := make(map[string]int, len(q.items))
	for i, r := range q.items {
		m[r.ID] = i + 1
	}
	return m
}

// broadcastPositions sends non-blocking StatusUpdate to all queued requests.
// Caller must NOT hold q.mu.
func (q *Queue) broadcastPositions() {
	q.mu.Lock()
	items := make([]*Request, len(q.items))
	copy(items, q.items)
	q.mu.Unlock()

	for i, r := range items {
		update := StatusUpdate{
			Position:    i + 1,
			WaitSeconds: int(time.Since(r.EnqueuedAt).Seconds()),
			Status:      "queued",
		}
		select {
		case r.StatusCh <- update:
		default:
		}
	}
}
