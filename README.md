# Relix

Relix is a self-hosted WhatsApp gateway built on top of [whatsmeow](https://github.com/tulir/whatsmeow). It provides a simple HTTP API for sending messages, receiving incoming messages via webhook, and managing multiple WhatsApp numbers in a single instance.

---

## Features

- **Multi-device** — manage multiple WhatsApp numbers from one instance
- **Send text** — plain messages or as a reply to a specific message
- **Send media** — image, audio, or document via URL or direct file upload
- **Mark as read** — programmatically mark messages as read
- **Check phone numbers** — verify if a number is registered on WhatsApp before sending
- **Incoming webhook** — received messages (text & media) are forwarded to a configured URL with automatic retry
- **Per-device webhook** — each number can have its own webhook URL
- **API key auth** — protect all endpoints with an `X-API-Key` header
- **Rate limiting** — cap requests per second to prevent abuse
- **Auto-reconnect** — previously linked devices reconnect automatically on server restart
- **Single binary** — compile once, deploy anywhere without a Go installation

---

## Performance & Advantages

Relix is designed to be minimal — no browser, no heavy runtime, no unnecessary framework.

### Lightweight architecture

| Aspect | Relix | Baileys-based (Node.js) | Puppeteer-based |
|--------|-------|------------------------|-----------------|
| Runtime | None (single binary) | Node.js | Node.js + Chrome |
| Memory per device (idle) | ~20–30 MB | ~100–200 MB | ~300–500 MB |
| Startup time | < 1 second | 3–10 seconds | 15–30 seconds (browser launch) |
| WA connection | Direct via WebSocket | Direct via WebSocket | Through headless browser |
| Deploy-ready binary | Yes | No | No |

### Why it's efficient

- **No browser** — whatsmeow implements the WA Web protocol directly. No Puppeteer, no Chrome running in the background.
- **Go goroutines** — each device connection is handled by a goroutine, far lighter than OS threads. Hundreds of devices can run in one process with low memory.
- **Pure Go SQLite** — no CGO or separate database server required. The database runs in-process with near-zero latency.
- **Standard library HTTP** — no framework overhead; requests are handled directly by Go's `net/http`.
- **Single binary** — no runtime dependencies. Copy the binary to a server and run.

### Current limitations

- Webhooks are not retried on 4xx errors (payload is assumed invalid; retrying would not help)
- Rate limiting is global, not per-IP
- Incoming media messages are detected in the webhook (type & MIME), but the content cannot be downloaded via the API

---

## Requirements

- [Go](https://golang.org/dl/) 1.22 or later (for building from source)
- Linux or macOS server

---

## Installation

```bash
git clone https://github.com/ramdadev/relix.git
cd relix
go mod tidy
```

### Build binary

```bash
go build -o relix .
```

The `relix` binary runs without Go installed on the target server.

---

## Configuration

Relix can be configured via **CLI flags**, **environment variables**, or a **`relix.yaml`** file in the working directory.

### CLI flags

| Flag | Default | Description |
|------|---------|-------------|
| `--host` | `0.0.0.0` | Server listen address |
| `--port` | `8080` | Server port |
| `--db` | `relix.db` | SQLite file path for WhatsApp sessions |
| `--api-key` | _(empty)_ | API key for authentication; leave empty to disable |
| `--webhook-url` | _(empty)_ | URL to POST incoming messages to |
| `--rate-limit` | `10` | Max requests per second (0 = disabled) |

### `relix.yaml`

Copy from the example and adjust:

```bash
cp relix.example.yaml relix.yaml
```

```yaml
host: 0.0.0.0
port: 8080
db: relix.db
api_key: replace-with-your-secret
webhook_url: https://your-app.com/webhook/whatsapp
rate_limit: 10  # requests per second, 0 = disabled
```

---

## Running the Server

```bash
# Without auth
./relix serve

# With API key and webhook
./relix serve --api-key secret --webhook-url https://app.com/webhook

# Or via config file
./relix serve
```

---

## Authentication

If `--api-key` is set, all `/api/*` endpoints require the following header:

```
X-API-Key: <your-api-key>
```

The `/health` endpoint does not require authentication.

---

## API Reference

### Health Check

```
GET /health
```

Response:
```json
{"status": "ok"}
```

---

### List All Devices

```
GET /api/devices
```

Response:
```json
[
  {
    "id": "628123456789",
    "phone": "628123456789",
    "connected": true,
    "logged_in": true,
    "qr_pending": false,
    "webhook_url": "https://app.com/webhook/number-a"
  }
]
```

---

### Add a New Device

```
POST /api/devices
Content-Type: application/json

{
  "webhook_url": "https://app.com/webhook/number-a"
}
```

Starts the QR scan flow to link a new WhatsApp number. The request body is **optional** — if `webhook_url` is omitted, the global webhook from config is used.

Response (`201 Created`):
```json
{"device_id": "550e8400-e29b-41d4-a716-446655440000"}
```

> `device_id` is temporary (UUID). After the QR is successfully scanned, the ID changes to the phone number.

---

### QR Code

```
GET /api/devices/{id}/qr
```

Returns a PNG image of the QR code, suitable for opening in a browser or embedding in an application.

| Condition | HTTP Status |
|-----------|-------------|
| QR available | `200 OK` + PNG image |
| Already logged in | `409 Conflict` |
| QR not ready yet | `503 Service Unavailable` — retry in a moment |
| Device not found | `404 Not Found` |

---

### Device Status

```
GET /api/devices/{id}/status
```

Response:
```json
{
  "id": "628123456789",
  "phone": "628123456789",
  "connected": true,
  "logged_in": true,
  "qr_pending": false
}
```

---

### Remove a Device

```
DELETE /api/devices/{id}
```

Logs out of WhatsApp and removes the device session.

Response: `204 No Content`

---

### Send Text Message

```
POST /api/devices/{id}/send
Content-Type: application/json

{
  "phone": "628987654321",
  "message": "Hello from Relix!"
}
```

To **reply** to a specific message, include `quoted_id` and `quoted_sender`. Both values are available in the incoming webhook payload.

```json
{
  "phone": "628987654321",
  "message": "Got it!",
  "quoted_id": "ABCD1234EFGH5678",
  "quoted_sender": "628987654321"
}
```

Response:
```json
{"status": "sent"}
```

---

### Mark as Read

```
POST /api/devices/{id}/message/read
Content-Type: application/json

{
  "phone": "628987654321",
  "message_id": "ABCD1234EFGH5678",
  "sender": "628987654321"
}
```

- `phone` — chat phone number (or group JID)
- `message_id` — from the `message_id` field in the incoming webhook payload
- `sender` — who sent the message; same as `phone` for private chats, use the sender's number for groups

Response:
```json
{"status": "ok"}
```

---

### Check Phone Numbers

```
POST /api/devices/{id}/user/check
Content-Type: application/json

{
  "phones": ["628111222333", "628444555666"]
}
```

Response:
```json
[
  {"phone": "628111222333", "is_on_whatsapp": true,  "jid": "628111222333@s.whatsapp.net"},
  {"phone": "628444555666", "is_on_whatsapp": false, "jid": ""}
]
```

---

### Send Media

Supports two delivery methods — via URL or direct file upload.

#### Via URL

```
POST /api/devices/{id}/send/media
Content-Type: application/json

{
  "phone": "628987654321",
  "url": "https://example.com/image.jpg",
  "caption": "Photo from Relix"
}
```

#### Direct File Upload

```
POST /api/devices/{id}/send/media
Content-Type: multipart/form-data

phone=628987654321
caption=Photo from Relix
file=<binary>
```

```bash
curl -X POST http://localhost:8080/api/devices/628123456789/send/media \
  -H "X-API-Key: secret" \
  -F "phone=628987654321" \
  -F "caption=Photo from Relix" \
  -F "file=@/path/to/photo.jpg"
```

- MIME type `image/*` → sent as an **image**
- MIME type `audio/*` → sent as **audio**
- Anything else → sent as a **document**
- Max file size: **50 MB**

Response:
```json
{"status": "sent"}
```

---

## Incoming Webhook

If `webhook_url` is configured, every incoming text or media message (not sent by yourself) will be delivered as an HTTP POST to that URL.

### Automatic Retry

If delivery fails (network error or HTTP 5xx response), Relix retries up to **3 times** with exponential backoff:

| Attempt | Delay before retry |
|---------|--------------------|
| 1 (initial) | — |
| 2 | 1 second |
| 3 | 2 seconds |
| 4 | 4 seconds |

HTTP 4xx responses are not retried — the payload is considered invalid and retrying will not help.

### Payload Format

```json
{
  "event": "message",
  "message_id": "ABCD1234EFGH5678",
  "device_id": "628123456789",
  "from": "628111222333",
  "push_name": "John",
  "message": "Hello!",
  "media_type": "image",
  "media_mime": "image/jpeg",
  "caption": "check this out",
  "is_group": false,
  "time": "2026-12-27T13:00:00Z"
}
```

| Field | Description |
|-------|-------------|
| `message_id` | Message ID — use as `quoted_id` for replies and for mark as read |
| `device_id` | The WhatsApp number that received the message |
| `from` | Sender's phone number — use as `quoted_sender` when replying |
| `push_name` | Sender's display name |
| `message` | Text content (empty for media messages) |
| `media_type` | `image`, `audio`, `video`, or `document` (empty for text messages) |
| `media_mime` | Media MIME type |
| `caption` | Media caption if present |
| `is_group` | `true` if the message is from a group |

---

## Activity Diagrams

### 1. Linking a New Device (QR Scan)

```mermaid
flowchart TD
    A([Start]) --> B[POST /api/devices]
    B --> C[Server creates a new device\nand starts QR session]
    C --> D[Receive device_id UUID]
    D --> E[Open GET /api/devices/uuid/qr\nin browser]
    E --> F{QR available?}
    F -- Not ready 503 --> E
    F -- Available --> G[Display QR PNG]
    G --> H[Scan QR with\nWhatsApp on phone]
    H --> I{Success?}
    I -- Failed/Timeout --> J([Start over])
    I -- Success --> K[Device linked\nID changes to phone number]
    K --> L[GET /api/devices\nto see phone number]
    L --> M([Done])
```

---

### 2. Sending a Text Message

```mermaid
flowchart TD
    A([Start]) --> B[POST /api/devices/id/send\nwith phone and message]
    B --> C{Device found?}
    C -- No --> D[404 Not Found]
    C -- Yes --> E{Device connected?}
    E -- No --> F[Error: not connected]
    E -- Yes --> G[Send message via whatsmeow]
    G --> H{Success?}
    H -- Failed --> I[500 Internal Server Error]
    H -- Success --> J[200 OK\nstatus: sent]
    J --> K([Done])
```

---

### 3. Receiving an Incoming Message (Webhook + Retry)

```mermaid
flowchart TD
    A([Incoming message from WhatsApp]) --> B{Sent by myself?}
    B -- Yes --> C([Ignore])
    B -- No --> D{Recognized text\nor media?}
    D -- No --> C
    D -- Yes --> E{webhook_url configured?}
    E -- No --> C
    E -- Yes --> F[Build payload:\nmessage_id, from, media_type, etc.]
    F --> G[HTTP POST\nto webhook_url]
    G --> H{Response?}
    H -- 2xx / 3xx / 4xx --> I([Done])
    H -- 5xx or error --> J{Retried 3 times?}
    J -- No --> K[Wait 1s / 2s / 4s]
    K --> G
    J -- Yes --> L[Log error\nstop]
    L --> I
```

---

### 4. Sending Media

```mermaid
flowchart TD
    A([Start]) --> B{Content-Type?}
    B -- application/json --> C[Read phone + url + caption]
    B -- multipart/form-data --> D[Read phone + caption + binary file]
    C --> E[Download file from URL]
    E --> F{Download OK?}
    F -- Failed --> G[500 Error]
    F -- Success --> H[Detect MIME type]
    D --> H
    H --> I{MIME type?}
    I -- image/* --> J[Upload as\nMediaImage]
    I -- audio/* --> K[Upload as\nMediaAudio]
    I -- other --> L[Upload as\nMediaDocument]
    J --> M[Send ImageMessage]
    K --> N[Send AudioMessage]
    L --> O[Send DocumentMessage]
    M & N & O --> P[200 OK\nstatus: sent]
    P --> Q([Done])
```

---

### 5. Server Restart (Auto-Reconnect)

```mermaid
flowchart TD
    A([Server start]) --> B[Load all devices\nfrom SQLite]
    B --> C{Saved devices\nexist?}
    C -- No --> D[Server ready\nno active devices]
    C -- Yes --> E[Loop through each device]
    E --> F[Create whatsmeow client\nand connect]
    F --> G{Connect OK?}
    G -- Failed --> H[Log warning\ncontinue to next device]
    G -- Success --> I[Device active]
    H --> E
    I --> E
    E --> J[All devices processed]
    J --> K[Server listening]
    K --> D
```

---

## Full Usage Example

```bash
# 1. Start the server
./relix serve --api-key secret --webhook-url https://app.com/webhook --rate-limit 10

# 2. Add a new device (optional: per-device webhook)
curl -X POST http://localhost:8080/api/devices \
  -H "X-API-Key: secret" \
  -H "Content-Type: application/json" \
  -d '{"webhook_url": "https://app.com/webhook/number-a"}'
# → {"device_id": "uuid-xxx"}

# 3. Scan the QR code (open in browser)
# http://localhost:8080/api/devices/uuid-xxx/qr

# 4. List devices (after scan succeeds)
curl http://localhost:8080/api/devices \
  -H "X-API-Key: secret"
# → [{"id": "628123...", "phone": "628123...", "connected": true, ...}]

# 5. Send a text message
curl -X POST http://localhost:8080/api/devices/628123456789/send \
  -H "X-API-Key: secret" \
  -H "Content-Type: application/json" \
  -d '{"phone": "628987654321", "message": "Hello from Relix!"}'

# 6a. Send an image via URL
curl -X POST http://localhost:8080/api/devices/628123456789/send/media \
  -H "X-API-Key: secret" \
  -H "Content-Type: application/json" \
  -d '{"phone": "628987654321", "url": "https://example.com/photo.jpg", "caption": "Look at this"}'

# 6b. Send an image via direct upload
curl -X POST http://localhost:8080/api/devices/628123456789/send/media \
  -H "X-API-Key: secret" \
  -F "phone=628987654321" \
  -F "caption=Look at this" \
  -F "file=@/path/to/photo.jpg"

# 7. Reply to a specific message
# message_id and from are available in the incoming webhook payload
curl -X POST http://localhost:8080/api/devices/628123456789/send \
  -H "X-API-Key: secret" \
  -H "Content-Type: application/json" \
  -d '{
    "phone": "628987654321",
    "message": "Got it!",
    "quoted_id": "ABCD1234EFGH5678",
    "quoted_sender": "628987654321"
  }'

# 8. Mark a message as read
curl -X POST http://localhost:8080/api/devices/628123456789/message/read \
  -H "X-API-Key: secret" \
  -H "Content-Type: application/json" \
  -d '{
    "phone": "628987654321",
    "message_id": "ABCD1234EFGH5678",
    "sender": "628987654321"
  }'

# 9. Check if numbers are registered on WhatsApp
curl -X POST http://localhost:8080/api/devices/628123456789/user/check \
  -H "X-API-Key: secret" \
  -H "Content-Type: application/json" \
  -d '{"phones": ["628987654321", "628111222333"]}'
# → [{"phone": "628987654321", "is_on_whatsapp": true, "jid": "628987654321@s.whatsapp.net"}, ...]

# 10. Remove a device
curl -X DELETE http://localhost:8080/api/devices/628123456789 \
  -H "X-API-Key: secret"
```

---

## License

MIT
