# llama-line API Reference

`llama-line` is an HTTP broker/gateway in front of Ollama.

Module: `git.subcult.tv/PatrickFanella/llama-line`

## Authentication

All endpoints require:

```http
Authorization: Bearer <key>
```

Exception:

- `GET /broker/status` does not require auth.

Invalid or missing credentials return:

```json
{"error":"unauthorized"}
```

HTTP status: `401`

## Inference Endpoints (Queued)

These endpoints are queued; only one runs at a time:

- `POST /api/generate`
- `POST /api/chat`
- `POST /api/embed`
- `POST /v1/chat/completions`
- `POST /v1/completions`
- `POST /v1/embeddings`

### Common behavior

- Auth required.
- Request is enqueued FIFO.
- While waiting, the client receives SSE status events.
- `position` is 1-based while queued; `0` means the request is in flight.
- `wait_seconds` is seconds since enqueue.
- `status` is normally `"queued"`.
- If Ollama is unreachable, status becomes `"ollama_unavailable"`.
- A heartbeat SSE event is sent every `heartbeat_interval_secs` seconds to keep the connection alive.
- On success, Ollama’s response body is piped directly back.
- Ollama response headers are preserved.
- Client disconnect removes the request from the queue immediately; if already in flight, the upstream request is cancelled.

### SSE waiting event

```text
data: {"position":1,"wait_seconds":12,"status":"queued"}
```

### Errors

- `503` queue full:

```json
{"error":"queue full","queue_depth":5,"max_depth":10}
```

- `504` request timeout:

```json
{"error":"request timeout"}
```

- `504` queue wait timeout:

```json
{"error":"queue wait timeout"}
```

- `502` Ollama unreachable after retries:

```json
{"error":"<message>"}
```

### `POST /api/generate`

- Auth: required
- Behavior: queued; SSE while waiting; Ollama response piped back on success

### `POST /api/chat`

- Auth: required
- Behavior: queued; SSE while waiting; Ollama response piped back on success

### `POST /api/embed`

- Auth: required
- Behavior: queued; SSE while waiting; Ollama response piped back on success

### `POST /v1/chat/completions`

- Auth: required
- Behavior: queued; SSE while waiting; Ollama response piped back on success

### `POST /v1/completions`

- Auth: required
- Behavior: queued; SSE while waiting; Ollama response piped back on success

### `POST /v1/embeddings`

- Auth: required
- Behavior: queued; SSE while waiting; Ollama response piped back on success

## Pass-Through Endpoints

All non-inference paths are proxied to Ollama immediately.

- Auth required.
- Response is Ollama’s response verbatim.
- Broker adds `X-Ollama-Broker: true` to the response.
- `502` is returned if Ollama is unreachable.

Examples include:

- `GET /api/tags`
- `GET /api/version`
- `POST /api/pull`
- `POST /api/delete`
- `GET /api/ps`
- `POST /api/show`

## GET /broker/status

- Auth: not required
- Returns broker state

Response:

```json
{
  "queue_depth": 2,
  "max_depth": 10,
  "in_flight_client": "my-app",
  "connected_clients": 3
}
```

Fields:

- `queue_depth`: requests waiting, not in flight
- `max_depth`: configured maximum queue depth
- `in_flight_client`: API key owner currently being served; empty string if none
- `connected_clients`: clients currently in the SSE loop

## Response Headers

| Header | Value | Present on |
| --- | --- | --- |
| `X-Ollama-Broker` | `true` | All responses |

## HTTP Status Codes

| Code | Meaning | When |
| --- | --- | --- |
| `200` | OK | Successful inference or pass-through |
| `401` | Unauthorized | Missing or invalid API key |
| `502` | Bad Gateway | Ollama unreachable |
| `503` | Service Unavailable | Queue full |
| `504` | Gateway Timeout | Request timeout or queue wait timeout exceeded |

## Example: Inference Request

```bash
curl -N \
  -H "Authorization: Bearer secret-1" \
  -H "Content-Type: application/json" \
  http://localhost:11435/api/generate \
  -d '{"model":"llama3.1","prompt":"Say hello"}'
```

Example waiting output:

```text
data: {"position":1,"wait_seconds":12,"status":"queued"}
data: {"position":1,"wait_seconds":17,"status":"queued"}
```

Final response from Ollama is then streamed through unchanged, for example:

```json
{"model":"llama3.1","created_at":"...","response":"Hello","done":true}
```

## Example: Check Queue Status

```bash
curl http://localhost:11435/broker/status
```

Example response:

```json
{
  "queue_depth": 2,
  "max_depth": 10,
  "in_flight_client": "my-app",
  "connected_clients": 3
}
```
