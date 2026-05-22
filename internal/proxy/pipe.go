package proxy

import (
	"io"
	"net/http"
)

// PipeResponse copies all headers from resp to w, injects X-Ollama-Broker: true,
// writes the status code (unless headersAlreadySent is true), then streams the body to w.
// Flushes after each write if w implements http.Flusher.
// Pass headersAlreadySent=true when the caller has already committed the response (e.g. after SSE events).
func PipeResponse(w http.ResponseWriter, resp *http.Response, headersAlreadySent bool) error {
	if !headersAlreadySent {
		for k, vv := range resp.Header {
			for _, v := range vv {
				w.Header().Add(k, v)
			}
		}
		w.Header().Set("X-Ollama-Broker", "true")
		w.WriteHeader(resp.StatusCode)
	}

	flusher, canFlush := w.(http.Flusher)
	buf := make([]byte, 4096)
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				return werr
			}
			if canFlush {
				flusher.Flush()
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
	}
	return nil
}
