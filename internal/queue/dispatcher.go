package queue

import (
	"context"
	"time"
)

// ForwardFn is the function the dispatcher calls to execute a request against ollama.
// It must respect ctx cancellation.
type ForwardFn func(ctx context.Context, r *Request) Result

// Dispatcher serialises inference requests through the queue one at a time.
type Dispatcher struct {
	queue            *Queue
	forward          ForwardFn
	requestTimeout   time.Duration
	queueWaitTimeout time.Duration
}

// NewDispatcher creates a Dispatcher.
func NewDispatcher(q *Queue, fn ForwardFn, requestTimeout, queueWaitTimeout time.Duration) *Dispatcher {
	return &Dispatcher{
		queue:            q,
		forward:          fn,
		requestTimeout:   requestTimeout,
		queueWaitTimeout: queueWaitTimeout,
	}
}

// Run starts the dispatch loop. Blocks until ctx is cancelled.
func (d *Dispatcher) Run(ctx context.Context) {
	for {
		r := d.queue.Dequeue(ctx)
		if r == nil {
			// ctx cancelled
			return
		}

		// Check queue wait timeout.
		if time.Since(r.EnqueuedAt) > d.queueWaitTimeout {
			r.ResponseCh <- Result{Err: ErrQueueWaitTimeout}
			d.queue.Complete()
			d.queue.broadcastPositions()
			continue
		}

		// Execute with per-request timeout, also respecting client disconnect.
		childCtx, cancel := context.WithTimeout(r.Ctx, d.requestTimeout)
		result := d.forward(childCtx, r)
		cancel()

		r.ResponseCh <- result
		d.queue.Complete()
		d.queue.broadcastPositions()
	}
}
