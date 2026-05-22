package proxy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"time"

	"git.subcult.tv/PatrickFanella/llama-line/internal/queue"
)

// Forwarder proxies requests to the upstream ollama instance.
type Forwarder struct {
	OllamaURL    string
	maxRetrySecs int
	client       *http.Client
	log          *slog.Logger
}

// New creates a Forwarder targeting ollamaURL.
func New(ollamaURL string, maxRetrySecs int, log *slog.Logger) *Forwarder {
	return &Forwarder{
		OllamaURL:    ollamaURL,
		maxRetrySecs: maxRetrySecs,
		client: &http.Client{
			Timeout: 0,
			Transport: &http.Transport{
				DisableCompression: true,
			},
		},
		log: log,
	}
}

// Forward implements queue.ForwardFn.
func (f *Forwarder) Forward(ctx context.Context, r *queue.Request) queue.Result {
	target, err := buildTargetURL(f.OllamaURL, r.HTTPReq.URL)
	if err != nil {
		return queue.Result{Err: fmt.Errorf("proxy: build URL: %w", err)}
	}

	// Buffer the body so it can be replayed on retry.
	var bodyBytes []byte
	if r.HTTPReq.Body != nil {
		bodyBytes, err = io.ReadAll(r.HTTPReq.Body)
		if err != nil {
			return queue.Result{Err: fmt.Errorf("proxy: read body: %w", err)}
		}
	}

	backoff := time.Second
	maxBackoff := time.Duration(f.maxRetrySecs) * time.Second

	for {
		var bodyReader io.Reader
		if bodyBytes != nil {
			bodyReader = bytes.NewReader(bodyBytes)
		}
		req, err := http.NewRequestWithContext(ctx, r.HTTPReq.Method, target, bodyReader)
		if err != nil {
			return queue.Result{Err: fmt.Errorf("proxy: clone request: %w", err)}
		}
		for k, vv := range r.HTTPReq.Header {
			if k == "Authorization" {
				continue
			}
			for _, v := range vv {
				req.Header.Add(k, v)
			}
		}

		resp, err := f.client.Do(req)
		if err == nil {
			return queue.Result{Resp: resp}
		}

		// Only retry on connection-level errors.
		if !isConnError(err) {
			return queue.Result{Err: err}
		}

		f.log.Warn("ollama unavailable, retrying", "backoff", backoff)
		select {
		case r.StatusCh <- queue.StatusUpdate{Status: "ollama_unavailable", Position: 1}:
		default:
		}

		select {
		case <-ctx.Done():
			return queue.Result{Err: ctx.Err()}
		case <-time.After(backoff):
		}

		backoff *= 2
		if backoff > maxBackoff {
			backoff = maxBackoff
		}
	}
}

func buildTargetURL(base string, orig *url.URL) (string, error) {
	b, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	b.Path = orig.Path
	b.RawQuery = orig.RawQuery
	return b.String(), nil
}

func isConnError(err error) bool {
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	// connection refused, no such host, etc.
	var opErr *net.OpError
	return errors.As(err, &opErr)
}
