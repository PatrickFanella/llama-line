# llama-line

`llama-line` is a Go HTTP broker/gateway for `ollama`.
Clients connect to `llama-line` instead of talking to `ollama` directly.
It serialises GPU inference into a strict FIFO queue, streams SSE queue status to waiting clients on the same connection, then forwards the upstream response when dequeued.
Non-inference endpoints are proxied immediately.

## Overview

### Architecture

```text
Client → llama-line (:11434) → ollama (:11435)
```

### Why it exists

- `ollama` GPU inference contention is expensive.
- Strict serialisation avoids concurrent in-flight model work.
- Clients keep one connection open and receive live queue updates.
- Non-inference traffic stays transparent and unqueued.

### Key features

- Strict FIFO queue for inference requests
- One in-flight inference request at a time
- SSE queue-position and elapsed-wait updates while queued
- Immediate proxying for non-inference endpoints
- Disconnect handling for queued and in-flight clients
- Retry with backoff when upstream `ollama` is unavailable
- YAML config with env and CLI overrides
- Static API-key auth

## How It Works

### Request lifecycle

1. Authenticate request.
2. Check whether the path is an inference endpoint.
3. If queued and the queue is full, return `503`.
4. Enqueue the request.
5. Stream SSE status updates while waiting.
6. Dequeue when it reaches the front.
7. Forward to upstream `ollama`.
8. Pipe the `ollama` response back to the client.

### Routing

Inference requests are queued:

- `/api/generate`
- `/api/chat`
- `/api/embed`
- `/v1/chat/completions`
- `/v1/completions`
- `/v1/embeddings`

All other routes are proxied immediately without queuing.

### SSE status events

While waiting in queue, clients receive SSE `data:` events with queue position and elapsed wait.

```text
data: {"position":1,"wait_seconds":12,"status":"queued"}
```

When `ollama` is temporarily unreachable, waiting clients receive retry status updates until upstream recovers.

### Disconnect handling

- Queued client disconnects: request is dropped from the queue.
- In-flight client disconnects: upstream request is cancelled.

### Upstream retry

If `ollama` is unavailable, the broker retries with exponential backoff up to `ollama_retry_max_secs`.
The front-of-queue request stays active until upstream becomes reachable or the request times out.

## Requirements

- Go 1.21+ to build from source
- `ollama` running locally or reachable over HTTP

## Installation

### Build and install via Make

```bash
make build && make install
```

### Install with `go install`

```bash
go install git.subcult.tv/PatrickFanella/llama-line/cmd/app@latest
```

### Install from source

```bash
git clone https://git.subcult.tv/PatrickFanella/llama-line.git
cd llama-line
make build
sudo cp bin/llama-line /usr/local/bin/llama-line
```

## Configuration

Config loading priority:

```text
CLI flags > env vars > config file > defaults
```

| Field | Type | Env Var | Default | Description |
| --- | --- | --- | --- | --- |
| `listen_addr` | string | `LLAMA_LINE_LISTEN_ADDR` | `:11435` | Address to listen on |
| `ollama_url` | string | `LLAMA_LINE_OLLAMA_URL` | required | Upstream `ollama` URL |
| `max_queue_depth` | int | `LLAMA_LINE_MAX_QUEUE_DEPTH` | `10` | Max queued requests before `503` |
| `request_timeout_secs` | int | `LLAMA_LINE_REQUEST_TIMEOUT_SECS` | `300` | Per-request timeout in seconds |
| `queue_wait_timeout_secs` | int | `LLAMA_LINE_QUEUE_WAIT_TIMEOUT_SECS` | `600` | Max queue wait in seconds |
| `heartbeat_interval_secs` | int | `LLAMA_LINE_HEARTBEAT_INTERVAL_SECS` | `5` | SSE heartbeat interval in seconds |
| `ollama_retry_max_secs` | int | none | `60` | Max backoff seconds when upstream is unreachable |
| `log_level` | string | `LLAMA_LINE_LOG_LEVEL` | `info` | `debug`, `info`, `warn`, or `error` |
| `keys` | list | none | required | API key list `[{name, key}]` |

### Example config

```yaml
listen_addr: ":11435"
ollama_url: "http://127.0.0.1:11435"
max_queue_depth: 10
request_timeout_secs: 300
queue_wait_timeout_secs: 600
heartbeat_interval_secs: 5
ollama_retry_max_secs: 60
log_level: info
keys:
  - name: my-app
    key: change-me
  - name: second-app
    key: change-me-too
```

## API Keys

Define keys in YAML:

```yaml
keys:
  - name: app-a
    key: secret-1
  - name: app-b
    key: secret-2
```

Send one key as:

```http
Authorization: Bearer <key>
```

`GET /broker/status` does not require auth.

## CLI Flags

- `--config <path>` — config file path
- `--log-level <level>` — override log level
- `--version` — print version and exit

## API Reference

See `docs/api.md` for full request/response shapes, SSE event format, and error codes.

## Systemd Deployment

1. Move `ollama` to port `11435` with a systemd drop-in:

```ini
[Service]
Environment=OLLAMA_HOST=127.0.0.1:11435
```

2. Install the `llama-line` binary.
3. Create `/etc/llama-line/config.yaml`.
4. Install and enable `deploy/llama-line.service`.
5. Verify the broker:

```bash
curl http://localhost:11434/broker/status
```

## Upgrading

```bash
make build && make install
sudo systemctl restart llama-line
```

## Development

```bash
make verify
```

`make verify` runs `fmt`, `vet`, and `test`.

```bash
make run
```

`make run` starts the broker with `config.example.yaml`.

```bash
go test ./...
```

## License

GPL-3.0-only.
