# llama-line

## Overview

`llama-line` is a lightweight Ollama broker/gateway. It queues inference requests in FIFO order, emits SSE queue status to waiting clients, and transparently proxies non-queued endpoints upstream.

## Requirements

- Go 1.21+
- Ollama running locally or reachable over HTTP

## Install

```bash
make build && make install
```

Or:

```bash
go install git.subcult.tv/PatrickFanella/llama-line/cmd/app@latest
```

## Configuration

YAML config file plus optional env overrides.

| Field | Type | Env Var | Default | Description |
| --- | --- | --- | --- | --- |
| `listen_addr` | string | `LLAMA_LINE_LISTEN_ADDR` | `:11435` | Address to listen on |
| `ollama_url` | string | `LLAMA_LINE_OLLAMA_URL` | required | Upstream Ollama URL |
| `max_queue_depth` | int | `LLAMA_LINE_MAX_QUEUE_DEPTH` | `10` | Max queued requests |
| `request_timeout_secs` | int | `LLAMA_LINE_REQUEST_TIMEOUT_SECS` | `300` | Per-request timeout |
| `queue_wait_timeout_secs` | int | `LLAMA_LINE_QUEUE_WAIT_TIMEOUT_SECS` | `600` | Max queue wait |
| `heartbeat_interval_secs` | int | `LLAMA_LINE_HEARTBEAT_INTERVAL_SECS` | `5` | SSE heartbeat interval |
| `ollama_retry_max_secs` | int | none | `60` | Max retry backoff when Ollama unreachable |
| `log_level` | string | `LLAMA_LINE_LOG_LEVEL` | `info` | Log level: debug/info/warn/error |
| `keys` | list | none | required | API key list |

## API Keys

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

## Queued vs Pass-through Endpoints

Queued inference endpoints:

- `/api/generate`
- `/api/chat`
- `/api/embed`
- `/v1/chat/completions`
- `/v1/completions`
- `/v1/embeddings`

All other routes pass through directly.

## SSE Status Events

Waiting clients receive SSE `data:` messages like:

```text
data: {"position":N,"wait_seconds":N,"status":"queued"}
```

## GET /broker/status

No auth required.

Example:

```json
{"queue_depth":2,"max_depth":10,"in_flight_client":"alice","connected_clients":3}
```

## Systemd Deployment

```bash
cp bin/llama-line /usr/local/bin/llama-line
install -d /etc/llama-line
cp config.yaml /etc/llama-line/config.yaml
cp deploy/llama-line.service /etc/systemd/system/llama-line.service
systemctl daemon-reload
systemctl enable --now llama-line
```

## CLI Flags

- `--config` - config file path
- `--log-level` - override log level
- `--version` - print version and exit

## Open Pilot

This repository keeps the base Open Pilot issue template and PR template.
Bootstrap labels after creating a repo from this template:

```bash
open-pilot labels bootstrap subculture-collective/project-template-go
```

## License

GPL-3.0-only. See `LICENSE`.
