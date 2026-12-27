# Relix

Relix is a self-hosted WhatsApp gateway built on top of [whatsmeow](https://github.com/tulir/whatsmeow). It provides a simple HTTP API for sending messages, receiving incoming messages via webhook, and managing multiple WhatsApp numbers in a single instance.

---

## Features

- **Multi-device** — manage multiple WhatsApp numbers from one instance
- **Send text** — plain messages or as a reply to a specific message
- **Send media** — generic endpoint (auto-detects MIME type) or explicit `/send/image`, `/send/video`, `/send/audio`, `/send/document` endpoints
- **Voice note** — send audio as a push-to-talk voice note with `ptt: true` on `/send/audio`
- **Send sticker** — send sticker images to any chat
- **Send location** — send geographic coordinates with optional label
- **Send contact** — share a vCard contact
- **Send poll** — create polls with up to 12 options
- **Typing indicator** — set composing / paused presence
- **Mark as read** — programmatically mark messages as read
- **Revoke message** — delete a sent message for everyone
- **React to message** — send emoji reactions
- **Edit message** — edit the text of a previously sent message
- **Download media** — download media from received messages via the API
- **Check phone numbers** — verify if a number is registered on WhatsApp before sending
- **Incoming webhook** — received messages (text & media) are forwarded to a configured URL with automatic retry
- **Per-device webhook** — each number can have its own webhook URL, persisted across restarts
- **WebSocket events** — subscribe to real-time events (messages, presence) via WebSocket
- **Prometheus metrics** — expose `messages_sent`, `messages_received`, `webhook_deliveries`, and `devices_connected` at `/metrics`
- **Group management** — create groups, update participants, join via link, leave, get group info, list all joined groups
- **Group admin** — rename group, set description, set group icon, toggle announce-only or locked mode, get/revoke invite link
- **User operations** — get/set profile picture, set About text, view blocked contacts, block/unblock users, privacy settings (last seen, profile, status, online, read receipts), subscribe to presence updates
- **Pairing code login** — link a device without scanning a QR code
- **Blast messages** — send the same text to a list of recipients in one API call with optional per-message delay
- **Star / unstar messages** — programmatically star or unstar any received message
- **Status / Story** — post text or image WhatsApp Status visible to your contacts
- **Scheduled messages** — schedule a message to be sent at a future time, stored in SQLite
- **Webhook HMAC signing** — webhook payloads are signed with HMAC-SHA256 (`X-Relix-Signature`) for authenticity verification
- **Newsletter management** — list, follow/unfollow, and mute WhatsApp newsletters (channels)
- **Per-device proxy** — route each WhatsApp number through its own HTTP or SOCKS5 proxy
- **Mention in group** — tag specific participants with @mention in a group message
- **Forward message** — re-send a received message (from cache) to any recipient with forwarding context
- **Pin / Unpin message** — pin or unpin a message in any chat for all participants
- **Buttons message** — send interactive messages with clickable buttons (experimental)
- **AI auto-reply** — incoming messages can be automatically answered by an AI (Anthropic Claude or any OpenAI-compatible API including Ollama)
- **Chatwoot integration** — automatically forward incoming messages to Chatwoot; contacts and conversations are created/reused automatically
- **n8n integration** — post incoming messages to an n8n webhook in WhatsApp Business API format, compatible with n8n's WhatsApp trigger node
- **Custom webhook payload template** — define a Go template to format the webhook body for any consumer (Zapier, Make, custom APIs) without code changes
- **MCP server** — expose Relix as a tool for AI agents via the Model Context Protocol (Claude Desktop, Cursor, etc.)
- **IP allowlist** — restrict API access to specific IPs or CIDR ranges; requests from other IPs receive `403 Forbidden`
- **Webhook event filtering** — configure which event types (`message`, `presence`) are forwarded to webhooks; unneeded traffic is silently dropped
- **Message queue** — SQLite/Postgres-backed send queue with persistent retry and exponential backoff; keeps messages safe if a device goes offline temporarily
- **API key auth** — protect all endpoints with an `X-API-Key` header; supports per-device keys scoped to a single WhatsApp number
- **OpenAPI 3.1 / Swagger UI** — interactive API docs at `/docs`; machine-readable spec at `/openapi.json`; both protected by API key in production
- **Rate limiting** — cap requests per second to prevent abuse
- **Auto-reconnect** — previously linked devices reconnect automatically on server restart
- **Single binary** — compile once, deploy anywhere without a Go installation

---

## Architecture

![Relix architecture overview](docs/overview.svg)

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

### IP Allowlist

Restrict API access to specific IPs or CIDR ranges. If `ip_allowlist` is configured, requests from any other IP receive `403 Forbidden`. Leave it empty (or omit it) to allow all IPs.

```yaml
ip_allowlist:
  - 127.0.0.1
  - 192.168.1.0/24
  - 10.0.0.1
```

### Webhook Event Filtering

Control which event types are forwarded to your webhook URL. Supported values are `message` (incoming text or media) and `presence` (online/offline status). Leave empty to forward all events (backward-compatible default).

```yaml
webhook_events:
  - message    # only forward message events; drop presence events
```

### Database

By default Relix uses an embedded **SQLite** database (`relix.db`). For production or multi-instance deployments you can switch to **PostgreSQL**:

```yaml
database:
  driver: postgres
  dsn: "host=localhost user=relix dbname=relix password=secret sslmode=disable"
```

For SQLite (the default) the `database` block is optional. The `db` key / `--db` flag is still supported for backward compatibility and acts as the SQLite file path when `database.dsn` is not set.

| `database.driver` | Description |
|-------------------|-------------|
| `sqlite` _(default)_ | Embedded, zero-config, good for single-node |
| `postgres` | PostgreSQL — suitable for high-volume or clustered deployments |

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

The `/health` and `/metrics` endpoints do not require authentication.

### Per-device API Keys

In addition to the single global key, you can create API keys scoped to a specific device. A device-scoped key can only access endpoints for that one WhatsApp number.

| Key type | Access |
|----------|--------|
| Global (`--api-key`) | Full access — all devices and management endpoints |
| Device key | Restricted — only endpoints for the specific `{device_id}` the key was created for |

**Create a key for a device** (requires the global key):

```bash
curl -X POST http://localhost:8080/api/devices/{device_id}/keys \
  -H "X-API-Key: <global-key>" \
  -H "Content-Type: application/json" \
  -d '{"label": "my-service"}'
# Response: {"key": "abc123...", "device_id": "...", "label": "my-service"}
```

**List keys for a device** (requires the global key):

```bash
curl http://localhost:8080/api/devices/{device_id}/keys \
  -H "X-API-Key: <global-key>"
# Response: {"keys": [...]}
```

**Revoke a key** (requires the global key):

```bash
curl -X DELETE http://localhost:8080/api/keys/{key} \
  -H "X-API-Key: <global-key>"
# Response: {"revoked": true}
```

Once issued, a device key can call any `POST /api/devices/{device_id}/...` or `GET /api/devices/{device_id}/...` endpoint. Attempts to use a device key on a different device's endpoints, or on global endpoints (`GET /api/devices`, `POST /api/devices`), will be rejected with `403 Forbidden`.

---

## API Reference

### Interactive Docs (Swagger UI)

```
GET /docs
```

Opens a Swagger UI in the browser — browse all endpoints, read request/response schemas, and **try requests directly** without curl. If `api_key` is configured, the UI will prompt for the key once and cache it in `localStorage`.

The machine-readable spec is also available:

```
GET /openapi.json
```

Returns the full OpenAPI 3.1 JSON spec. Import it into Postman, Insomnia, VS Code REST Client, or any other API tool.

Both endpoints require `X-API-Key` if an API key is configured.

---

### Health Check

```
GET /health
```

Response:
```json
{"status": "ok"}
```

---

### Prometheus Metrics

```
GET /metrics
```

Exposes Prometheus metrics in text format. No authentication required.

| Metric | Description |
|--------|-------------|
| `relix_messages_sent_total` | Total messages sent via the API |
| `relix_messages_received_total` | Total incoming messages received |
| `relix_webhook_deliveries_total` | Webhook delivery attempts (label: `status=success\|failed`) |
| `relix_devices_connected` | Current number of connected devices |

---

### WebSocket Events

```
GET /ws
```

Requires authentication. Upgrade to WebSocket to receive real-time events for all devices.

**Event types:**

- `message` — incoming message (same schema as webhook payload)
- `presence` — presence update from a contact

```json
{"event": "presence", "device_id": "628123456789", "from": "628987654321@s.whatsapp.net", "available": true}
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

### Add a New Device (QR Scan)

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

### Add a New Device (Pairing Code)

```
POST /api/devices/pair
Content-Type: application/json

{
  "phone": "628123456789",
  "webhook_url": "https://app.com/webhook/number-a"
}
```

Links a device using a pairing code instead of a QR code. Open **WhatsApp > Linked Devices > Link with phone number** and enter the returned code.

Response (`201 Created`):
```json
{"device_id": "uuid-xxx", "pairing_code": "ABCD-1234"}
```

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

### Reconnect a Device

```
POST /api/devices/{id}/reconnect
```

Triggers a manual reconnect for a device that has gone offline.

Response:
```json
{"status": "reconnecting"}
```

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

### Send Image

```
POST /api/devices/{id}/send/image
Content-Type: application/json

{
  "phone": "628987654321",
  "url": "https://example.com/photo.jpg",
  "caption": "Look at this"
}
```

Or via file upload (`multipart/form-data` with `phone`, `caption`, and `file` fields).

Response:
```json
{"status": "sent"}
```

---

### Send Video

```
POST /api/devices/{id}/send/video
Content-Type: application/json

{
  "phone": "628987654321",
  "url": "https://example.com/clip.mp4",
  "caption": "Check this out"
}
```

Or via file upload (`multipart/form-data` with `phone`, `caption`, and `file` fields).

Response:
```json
{"status": "sent"}
```

---

### Send Audio / Voice Note

```
POST /api/devices/{id}/send/audio
Content-Type: application/json

{
  "phone": "628987654321",
  "url": "https://example.com/audio.ogg",
  "ptt": true
}
```

Set `ptt: true` to deliver as a **voice note** (push-to-talk); `false` (default) sends as a regular audio file.

For file upload (`multipart/form-data`): use `phone`, `file`, and `ptt=true` fields.

Response:
```json
{"status": "sent"}
```

---

### Send Document

```
POST /api/devices/{id}/send/document
Content-Type: application/json

{
  "phone": "628987654321",
  "url": "https://example.com/report.pdf",
  "filename": "monthly-report.pdf",
  "caption": "Monthly report"
}
```

`filename` overrides the displayed name; if omitted it is derived from the URL path.

For file upload (`multipart/form-data`): use `phone`, `file`, `filename` (optional), and `caption` fields.

Response:
```json
{"status": "sent"}
```

---

### Send Media (generic)

The generic endpoint auto-detects MIME type and routes accordingly. Prefer the explicit endpoints above when you know the media type.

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
- MIME type `video/*` → sent as **video**
- Anything else → sent as a **document**
- Max file size: **50 MB**

Response:
```json
{"status": "sent"}
```

---

### Send Sticker

```
POST /api/devices/{id}/send/sticker
Content-Type: application/json

{
  "phone": "628987654321",
  "url": "https://example.com/sticker.webp"
}
```

Or via direct file upload (`multipart/form-data` with `phone` and `file` fields).

Response:
```json
{"status": "sent"}
```

---

### Send Location

```
POST /api/devices/{id}/send/location
Content-Type: application/json

{
  "phone": "628987654321",
  "latitude": -6.2088,
  "longitude": 106.8456,
  "name": "Jakarta, Indonesia"
}
```

Response:
```json
{"status": "sent"}
```

---

### Send Contact

```
POST /api/devices/{id}/send/contact
Content-Type: application/json

{
  "phone": "628987654321",
  "contact_name": "John Doe",
  "contact_phone": "628111222333"
}
```

Response:
```json
{"status": "sent"}
```

---

### Send Poll

```
POST /api/devices/{id}/send/poll
Content-Type: application/json

{
  "phone": "628987654321",
  "question": "Which day works best?",
  "options": ["Monday", "Tuesday", "Wednesday"],
  "selectable_count": 1
}
```

- `selectable_count` — number of options a voter can select (0 = unlimited)

Response:
```json
{"status": "sent"}
```

---

### Set Typing Indicator

```
POST /api/devices/{id}/send/presence
Content-Type: application/json

{
  "phone": "628987654321",
  "action": "composing"
}
```

- `action`: `"composing"` (typing) or `"paused"` (stopped typing)

Response:
```json
{"status": "ok"}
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

### Revoke Message

```
POST /api/devices/{id}/message/revoke
Content-Type: application/json

{
  "phone": "628987654321",
  "message_id": "ABCD1234EFGH5678"
}
```

Deletes the message for everyone in the chat.

Response:
```json
{"status": "revoked"}
```

---

### React to Message

```
POST /api/devices/{id}/message/react
Content-Type: application/json

{
  "phone": "628987654321",
  "message_id": "ABCD1234EFGH5678",
  "sender": "628987654321",
  "emoji": "👍"
}
```

Set `emoji` to `""` (empty string) to remove an existing reaction.

Response:
```json
{"status": "sent"}
```

---

### Edit Message

```
POST /api/devices/{id}/message/edit
Content-Type: application/json

{
  "phone": "628987654321",
  "message_id": "ABCD1234EFGH5678",
  "new_text": "Updated message text"
}
```

Response:
```json
{"status": "sent"}
```

---

### Download Media

```
GET /api/devices/{id}/message/{msg_id}/download
```

Downloads the media file from a received message. The message must have been received while the server was running (cached in memory, up to 200 messages per device).

Returns the raw file bytes with the appropriate `Content-Type` header.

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

### Get Contact Info

```
POST /api/devices/{id}/user/info
Content-Type: application/json

{
  "phone": "628987654321"
}
```

Response:
```json
{
  "jid": "628987654321@s.whatsapp.net",
  "profile_picture_url": "https://..."
}
```

---

### Block / Unblock User

```
POST /api/devices/{id}/user/block
Content-Type: application/json

{
  "phone": "628987654321",
  "action": "block"
}
```

- `action`: `"block"` or `"unblock"`

Response:
```json
{"status": "ok"}
```

---

### Subscribe to Presence

```
POST /api/devices/{id}/user/presence/subscribe
Content-Type: application/json

{
  "phone": "628987654321"
}
```

Subscribes to online/offline presence updates for a contact. Updates are delivered via webhook and WebSocket with `event: "presence"`.

Response:
```json
{"status": "subscribed"}
```

---

### Profile Management

#### Get Profile Picture

```
GET /api/devices/{id}/user/avatar?phone=628987654321
```

Omit `phone` (or leave it empty) to get the own account's profile picture.

Response:
```json
{"url": "https://pps.whatsapp.net/v/..."}
```

---

#### Set Profile Photo

```
PUT /api/devices/{id}/user/avatar
```

Accepts three body formats:

**Multipart upload:**
```bash
curl -X PUT http://localhost:8080/api/devices/628123456789/user/avatar \
  -H "X-API-Key: secret" \
  -F "file=@photo.jpg"
```

**JSON with URL:**
```json
{"url": "https://example.com/photo.jpg"}
```

**JSON with base64:**
```json
{"image": "<base64-encoded JPEG>"}
```

Response: `{"updated": true}`

---

#### Set About Text

```
PUT /api/devices/{id}/user/about
Content-Type: application/json

{"text": "Available for messages"}
```

Response: `{"updated": true}`

---

#### Get Blocklist

```
GET /api/devices/{id}/user/blocklist
```

Response:
```json
{"blocked": ["628987654321", "628111222333"]}
```

---

### Privacy Settings

#### Get Privacy Settings

```
GET /api/devices/{id}/user/privacy
```

Response:
```json
{
  "last_seen":     "contacts",
  "profile":       "contacts",
  "status":        "contacts",
  "online":        "all",
  "read_receipts": "all",
  "group_add":     "contacts",
  "call_add":      "all",
  "messages":      "all"
}
```

#### Update Privacy Settings

Only the fields you include will be changed.

```
PUT /api/devices/{id}/user/privacy
```

```json
{
  "last_seen":     "contacts",
  "profile":       "contacts",
  "status":        "contacts",
  "online":        "all",
  "read_receipts": "all",
  "group_add":     "contacts",
  "call_add":      "all",
  "messages":      "all"
}
```

| Field | Valid values |
|-------|-------------|
| `last_seen` | `all` \| `contacts` \| `contact_blacklist` \| `none` |
| `profile` | `all` \| `contacts` \| `contact_blacklist` \| `none` |
| `status` | `all` \| `contacts` \| `contact_blacklist` \| `none` |
| `online` | `all` \| `match_last_seen` |
| `read_receipts` | `all` \| `none` |
| `group_add` | `all` \| `contacts` \| `contact_blacklist` \| `none` |
| `call_add` | `all` \| `known` |
| `messages` | `all` \| `contacts` |

---

### Group Management

#### List Joined Groups

```
GET /api/devices/{id}/group/list
```

Response:
```json
{"groups": [{"jid": "120363000000000001@g.us", "name": "My Group", ...}]}
```

---

#### Get Group Info

```
GET /api/devices/{id}/group?jid=120363000000000001@g.us
```

Response:
```json
{
  "jid": "120363000000000001@g.us",
  "name": "My Group",
  "owner": "628123456789@s.whatsapp.net",
  "participants": [
    {"jid": "628123456789@s.whatsapp.net", "is_admin": true},
    {"jid": "628987654321@s.whatsapp.net", "is_admin": false}
  ]
}
```

---

#### Create Group

```
POST /api/devices/{id}/group
Content-Type: application/json

{
  "name": "My New Group",
  "participants": ["628987654321", "628111222333"]
}
```

Response:
```json
{"jid": "120363000000000001@g.us"}
```

---

#### Update Group Participants

```
POST /api/devices/{id}/group/participants
Content-Type: application/json

{
  "jid": "120363000000000001@g.us",
  "action": "add",
  "participants": ["628444555666"]
}
```

- `action`: `"add"`, `"remove"`, `"promote"`, or `"demote"`

Response:
```json
{"status": "ok"}
```

---

#### Join Group via Link

```
POST /api/devices/{id}/group/join
Content-Type: application/json

{
  "link": "https://chat.whatsapp.com/XXXXXXXXXXXXXXXXXX"
}
```

Response:
```json
{"jid": "120363000000000001@g.us"}
```

---

#### Leave Group

```
POST /api/devices/{id}/group/leave
Content-Type: application/json

{
  "jid": "120363000000000001@g.us"
}
```

Response:
```json
{"status": "ok"}
```

---

#### Rename Group

```
PUT /api/devices/{id}/group/name
Content-Type: application/json

{
  "group_jid": "120363000000000001@g.us",
  "name": "New Group Name"
}
```

Response: `{"updated": true}`

---

#### Set Group Description

```
PUT /api/devices/{id}/group/description
Content-Type: application/json

{
  "group_jid": "120363000000000001@g.us",
  "description": "This group is for project updates."
}
```

Response: `{"updated": true}`

---

#### Set Group Icon

```
PUT /api/devices/{id}/group/icon?group_jid=120363000000000001@g.us
```

Same body formats as [Set Profile Photo](#set-profile-photo) (multipart, URL, or base64).

Response: `{"updated": true}`

---

#### Set Group Settings

Toggle announce-only mode (only admins can send) or locked mode (only admins can change group info):

```
PUT /api/devices/{id}/group/settings
Content-Type: application/json

{
  "group_jid": "120363000000000001@g.us",
  "announce": true,
  "locked": false
}
```

Both `announce` and `locked` are optional — omit either to leave it unchanged.

Response: `{"updated": true}`

---

#### Get Group Invite Link

```
GET /api/devices/{id}/group/invite-link?group_jid=120363000000000001@g.us
```

Add `&reset=true` to revoke the current link and get a new one.

Response:
```json
{"link": "https://chat.whatsapp.com/XXXXXXXXXXXXXXXXXX"}
```

---

### Blast Messages

Send the same message to multiple recipients at once:

```
POST /api/devices/{id}/send/blast
Content-Type: application/json

{
  "phones": ["6281234567890", "6289876543210"],
  "message": "Hello everyone!",
  "delay_ms": 500
}
```

Response:
```json
{
  "results": [
    {"phone": "6281234567890", "success": true},
    {"phone": "6289876543210", "success": true}
  ]
}
```

`delay_ms` adds a pause between sends (0 = no delay). Useful to avoid rate limits.

---

### Star / Unstar Message

```
POST /api/devices/{id}/message/star
Content-Type: application/json

{
  "phone": "6281234567890",
  "message_id": "ABCDEF1234567890",
  "starred": true
}
```

Response: `{"starred": true}`

---

### Send WhatsApp Status (Story)

#### Text status

```
POST /api/devices/{id}/send/status/text
Content-Type: application/json

{
  "text": "Hello world!",
  "background_color": 4278215167
}
```

`background_color` is an ARGB integer (default: `4278215167` = blue). Optional.

#### Image status

```
POST /api/devices/{id}/send/status/image
Content-Type: application/json

{
  "url": "https://example.com/image.jpg",
  "caption": "Morning view"
}
```

---

### Scheduled Messages

Schedule a message to be sent at a future time:

```
POST /api/devices/{id}/scheduled
Content-Type: application/json

{
  "phone": "6281234567890",
  "message": "Don't forget our meeting!",
  "scheduled_at": "2026-01-15T09:00:00Z"
}
```

Response: `201 Created` with the scheduled message object including `id`, `status`, `scheduled_at`.

#### List scheduled messages

```
GET /api/devices/{id}/scheduled
```

#### Cancel a scheduled message

```
DELETE /api/scheduled/{id}
```

---

### Message Queue

The message queue persists send requests in the database and retries them automatically if the device is temporarily offline. Messages are tried every 10 seconds; failed sends use exponential backoff (30 s, 60 s, 120 s, 240 s, 480 s) up to 5 retries before the message is marked `failed`.

You can also enqueue a message inline through the existing send endpoint by passing `"queued": true`:

```
POST /api/devices/{id}/send
Content-Type: application/json

{
  "phone": "628987654321",
  "message": "Hello!",
  "queued": true
}
```

Response (`201 Created`): the queued message object including `id`, `status`, `next_retry`.

#### Enqueue a message

```
POST /api/devices/{id}/queue
Content-Type: application/json

{
  "phone": "628987654321",
  "message": "Hello from the queue!"
}
```

Response (`201 Created`):
```json
{
  "id": "550e8400-e29b-41d4-a716-446655440000",
  "device_id": "628123456789",
  "phone": "628987654321",
  "message": "Hello from the queue!",
  "status": "pending",
  "retry_count": 0,
  "max_retries": 5,
  "created_at": "2026-01-15T09:00:00Z",
  "next_retry": "2026-01-15T09:00:00Z"
}
```

#### List queued messages for a device

```
GET /api/devices/{id}/queue
```

Response:
```json
{"queued": [...]}
```

#### Cancel a pending queued message

```
DELETE /api/queue/{id}
```

Response:
```json
{"cancelled": true}
```

---

### Newsletter Management

#### List subscribed newsletters

```
GET /api/devices/{id}/newsletter
```

#### Get newsletter info

```
GET /api/devices/{id}/newsletter/{jid}
```

#### Follow / unfollow a newsletter

```
POST /api/devices/{id}/newsletter/follow
Content-Type: application/json

{
  "jid": "120363000000000001@newsletter",
  "follow": true
}
```

#### Mute / unmute a newsletter

```
POST /api/devices/{id}/newsletter/mute
Content-Type: application/json

{
  "jid": "120363000000000001@newsletter",
  "muted": true
}
```

---

### Per-device Proxy

Each WhatsApp device connection can be routed through its own HTTP or SOCKS5 proxy. This is useful when you want each number to appear from a different IP address.

Supported URL formats: `http://host:port`, `http://user:pass@host:port`, `socks5://host:port`.

Changes take effect on the next reconnect. If the device is already connected, the proxy is applied immediately.

#### Get the proxy for a device

```
GET /api/devices/{id}/proxy
```

Response:
```json
{"device_id": "628123456789", "proxy_url": "http://user:pass@proxy.example.com:8080"}
```

If no proxy is set, `proxy_url` is `""`.

#### Set or update the proxy for a device

```
PUT /api/devices/{id}/proxy
Content-Type: application/json

{"proxy_url": "http://user:pass@proxy.example.com:8080"}
```

#### Remove the proxy for a device

Send an empty `proxy_url` to clear it:

```
PUT /api/devices/{id}/proxy
Content-Type: application/json

{"proxy_url": ""}
```

---

### Mention in Group

Send a message to a group and @mention specific participants:

```
POST /api/devices/{id}/send/mention
Content-Type: application/json

{
  "group_jid": "120363000000000001@g.us",
  "message": "Hey @6281234567890, please check this.",
  "mentions": ["6281234567890", "6289876543210"]
}
```

Response: `{"sent": true}`

---

### Forward Message

Re-send a received message (looked up from the in-memory cache) to another recipient:

```
POST /api/devices/{id}/send/forward
Content-Type: application/json

{
  "message_id": "ABCDEF1234567890",
  "to": "6289876543210"
}
```

Response: `{"forwarded": true}`

Text messages are forwarded with WhatsApp's forwarding context. Media messages are re-sent as-is.

---

### Pin / Unpin Message

Pin or unpin a message in a chat for all participants:

```
POST /api/devices/{id}/message/pin
Content-Type: application/json

{
  "phone": "6281234567890",
  "message_id": "ABCDEF1234567890",
  "pinned": true,
  "duration": 86400
}
```

`duration` (seconds): `86400` (1 day), `604800` (7 days), `2592000` (30 days). Defaults to `86400`.
Set `"pinned": false` to unpin.

Response: `{"pinned": true}`

---

### Buttons Message (Experimental)

Send a message with clickable buttons. Note: may not display on all WhatsApp client versions.

```
POST /api/devices/{id}/send/buttons
Content-Type: application/json

{
  "phone": "6281234567890",
  "body": "Choose an option:",
  "footer": "Relix Bot",
  "buttons": [
    {"id": "btn1", "text": "Option 1"},
    {"id": "btn2", "text": "Option 2"},
    {"id": "btn3", "text": "Option 3"}
  ]
}
```

Response: `{"sent": true, "note": "buttons are experimental and may not display on all WhatsApp versions"}`

---

## Integrations

### Chatwoot

Forward incoming WhatsApp messages to [Chatwoot](https://www.chatwoot.com/) so your support team can respond from the Chatwoot UI. When a message arrives, Relix:

1. Searches for an existing contact by phone number; creates one if not found.
2. Finds the most recent open conversation for that contact; creates one if none exists.
3. Posts the message as an incoming message to that conversation.

Agents can reply from Chatwoot — to route those replies back through Relix, configure a Chatwoot webhook that calls Relix's send API (not implemented in Relix itself).

```yaml
chatwoot:
  url: https://chatwoot.example.com
  api_key: your-agent-bot-token
  account_id: 1
  inbox_id: 1
```

| Field | Description |
|-------|-------------|
| `url` | Base URL of your Chatwoot instance |
| `api_key` | Agent bot API token (from Chatwoot Settings → Agent Bots) |
| `account_id` | Your Chatwoot account ID (visible in the URL) |
| `inbox_id` | The inbox ID to use for new conversations |

Leave `url` empty or remove the block to disable Chatwoot integration.

---

### n8n

Post incoming WhatsApp messages to an [n8n](https://n8n.io/) webhook in the WhatsApp Business API format expected by n8n's WhatsApp trigger node.

```yaml
n8n:
  webhook_url: https://your-n8n.com/webhook/abc123
  api_key: ""   # optional — sent as X-N8N-API-KEY header when non-empty
```

The payload sent to n8n looks like:

```json
{
  "object": "whatsapp_business_account",
  "entry": [{
    "changes": [{
      "value": {
        "messages": [{"from": "628123456789", "id": "MSGID", "timestamp": "1700000000", "text": {"body": "Hello"}, "type": "text"}],
        "contacts": [{"profile": {"name": "John"}, "wa_id": "628123456789"}]
      },
      "field": "messages"
    }]
  }]
}
```

Leave `webhook_url` empty or remove the block to disable n8n integration.

---

### Custom Webhook Payload Template

By default, Relix sends a fixed JSON payload to the webhook URL. You can override the format with a [Go template](https://pkg.go.dev/text/template) to match any downstream system (Zapier, Make, custom APIs) without changing code.

```yaml
webhook_template: |
  {
    "type": "whatsapp_message",
    "from": "{{.From}}",
    "text": "{{.Message}}",
    "timestamp": "{{.Time.Unix}}"
  }
```

**Available template fields:**

| Field | Type | Description |
|-------|------|-------------|
| `.Event` | string | Event type (`message`, `presence`) |
| `.MessageID` | string | Unique message ID |
| `.DeviceID` | string | Receiving WhatsApp number |
| `.From` | string | Sender's phone number |
| `.PushName` | string | Sender's display name |
| `.Message` | string | Text content |
| `.MediaType` | string | `image`, `audio`, `video`, `document`, or empty |
| `.MediaMime` | string | MIME type of media |
| `.Caption` | string | Media caption |
| `.IsGroup` | bool | `true` for group messages |
| `.Time` | time.Time | Message timestamp |

Leave `webhook_template` absent or empty to use the default JSON format.

---

## AI Auto-Reply

Relix can automatically reply to incoming messages using any AI backend.

### Option A — Anthropic Claude

```yaml
ai_reply:
  provider: anthropic
  api_key: sk-ant-...
  model: claude-haiku-5-5
  system_prompt: "Reply concisely and helpfully."
  max_tokens: 1024
  skip_groups: true
```

### Option B — OpenAI-compatible

Covers OpenAI, Groq, Mistral, Together, Fireworks, Ollama, LM Studio, and any other service that speaks `/v1/chat/completions`. Set `base_url` to point at any compatible endpoint.

```yaml
ai_reply:
  provider: openai
  api_key: sk-...
  model: gpt-4o-mini
  base_url: https://api.groq.com/openai/v1   # omit to use OpenAI default
  system_prompt: "Reply concisely and helpfully."
  max_tokens: 1024
  skip_groups: true
  headers:                        # optional — extra headers for any provider
    X-Custom-Header: "value"
```

**All options:**

| Field | Description |
|-------|-------------|
| `skip_groups` | Don't reply in group chats (default: `false`) |
| `max_tokens` | Max tokens in the AI response (default: `1024`) |
| `max_history` | Max conversation turns to remember per chat (default: `20`) |
| `history_ttl` | Seconds of inactivity before conversation resets (default: `3600` = 1 hour) |
| `base_url` | Override the API endpoint (openai provider only) |
| `headers` | Extra HTTP headers sent with every AI request |

Each incoming text message triggers a goroutine that calls the configured backend and sends the reply back to the sender. The full conversation history (up to `max_history` turns) is sent with every request so the AI can maintain context. History is per-chat, in-memory, and resets after `history_ttl` seconds of inactivity. Errors are logged and silently dropped — the original webhook delivery is not affected.

---

## MCP Server (Model Context Protocol)

Relix exposes a built-in MCP server so AI agents (Claude Desktop, Cursor, Continue, etc.) can use it as a tool.

**Endpoint:** `POST /mcp`  
**Auth:** `X-API-Key` header required

### Claude Desktop configuration

Add to `claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "relix": {
      "command": "curl",
      "args": [
        "-s", "-X", "POST",
        "-H", "Content-Type: application/json",
        "-H", "X-API-Key: your-secret-key",
        "--data-binary", "@-",
        "http://localhost:8080/mcp"
      ]
    }
  }
}
```

Or use any MCP client that supports the Streamable HTTP transport.

### Available MCP tools

| Tool | Description |
|------|-------------|
| `list_devices` | List all connected WhatsApp devices |
| `send_message` | Send a text message to a phone number or group |
| `send_media` | Send an image, audio, or document via URL |
| `check_phones` | Check if phone numbers are registered on WhatsApp |
| `get_group_info` | Get metadata for a WhatsApp group |
| `create_group` | Create a new WhatsApp group |
| `send_location` | Send a GPS location message |

### Example MCP call

```bash
curl -s -X POST http://localhost:8080/mcp \
  -H "X-API-Key: your-secret-key" \
  -H "Content-Type: application/json" \
  -d '{
    "jsonrpc": "2.0",
    "id": 1,
    "method": "tools/list",
    "params": {}
  }'
```

---

## Incoming Webhook

If `webhook_url` is configured, every incoming text or media message (not sent by yourself) will be delivered as an HTTP POST to that URL.

### HMAC Signature Verification

If `webhook_secret` is configured in `relix.yaml`, every webhook request includes an `X-Relix-Signature` header:

```
X-Relix-Signature: sha256=<hex-encoded HMAC-SHA256 of the request body>
```

Verify the signature in your receiver to confirm the payload came from Relix:

```python
import hmac, hashlib

def verify(body: bytes, header: str, secret: str) -> bool:
    expected = "sha256=" + hmac.new(secret.encode(), body, hashlib.sha256).hexdigest()
    return hmac.compare_digest(expected, header)
```

```go
// Go example
mac := hmac.New(sha256.New, []byte(secret))
mac.Write(body)
expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
ok := hmac.Equal([]byte(expected), []byte(header))
```

---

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
| `message_id` | Message ID — use as `quoted_id` for replies, for mark as read, revoke, react, and edit |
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
    I -- video/* --> V[Upload as\nMediaVideo]
    I -- other --> L[Upload as\nMediaDocument]
    J --> M[Send ImageMessage]
    K --> N[Send AudioMessage]
    V --> W[Send VideoMessage]
    L --> O[Send DocumentMessage]
    M & N & W & O --> P[200 OK\nstatus: sent]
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

# 2. Add a new device (QR scan, optional per-device webhook)
curl -X POST http://localhost:8080/api/devices \
  -H "X-API-Key: secret" \
  -H "Content-Type: application/json" \
  -d '{"webhook_url": "https://app.com/webhook/number-a"}'
# → {"device_id": "uuid-xxx"}

# -- OR -- Link without QR using a pairing code
curl -X POST http://localhost:8080/api/devices/pair \
  -H "X-API-Key: secret" \
  -H "Content-Type: application/json" \
  -d '{"phone": "628123456789", "webhook_url": "https://app.com/webhook/number-a"}'
# → {"device_id": "uuid-xxx", "pairing_code": "ABCD-1234"}

# 3. Scan the QR code (open in browser) — only needed for QR flow
# http://localhost:8080/api/devices/uuid-xxx/qr

# 4. List devices (after scan/pair succeeds)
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
curl -X POST http://localhost:8080/api/devices/628123456789/send \
  -H "X-API-Key: secret" \
  -H "Content-Type: application/json" \
  -d '{
    "phone": "628987654321",
    "message": "Got it!",
    "quoted_id": "ABCD1234EFGH5678",
    "quoted_sender": "628987654321"
  }'

# 8. Send a location
curl -X POST http://localhost:8080/api/devices/628123456789/send/location \
  -H "X-API-Key: secret" \
  -H "Content-Type: application/json" \
  -d '{"phone": "628987654321", "latitude": -6.2088, "longitude": 106.8456, "name": "Jakarta"}'

# 9. Send a poll
curl -X POST http://localhost:8080/api/devices/628123456789/send/poll \
  -H "X-API-Key: secret" \
  -H "Content-Type: application/json" \
  -d '{
    "phone": "628987654321",
    "question": "Lunch choice?",
    "options": ["Pizza", "Sushi", "Salad"],
    "selectable_count": 1
  }'

# 10. React to a message
curl -X POST http://localhost:8080/api/devices/628123456789/message/react \
  -H "X-API-Key: secret" \
  -H "Content-Type: application/json" \
  -d '{"phone": "628987654321", "message_id": "ABCD1234EFGH5678", "sender": "628987654321", "emoji": "👍"}'

# 11. Edit a sent message
curl -X POST http://localhost:8080/api/devices/628123456789/message/edit \
  -H "X-API-Key: secret" \
  -H "Content-Type: application/json" \
  -d '{"phone": "628987654321", "message_id": "ABCD1234EFGH5678", "new_text": "Corrected text"}'

# 12. Revoke (delete for everyone) a sent message
curl -X POST http://localhost:8080/api/devices/628123456789/message/revoke \
  -H "X-API-Key: secret" \
  -H "Content-Type: application/json" \
  -d '{"phone": "628987654321", "message_id": "ABCD1234EFGH5678"}'

# 13. Mark a message as read
curl -X POST http://localhost:8080/api/devices/628123456789/message/read \
  -H "X-API-Key: secret" \
  -H "Content-Type: application/json" \
  -d '{"phone": "628987654321", "message_id": "ABCD1234EFGH5678", "sender": "628987654321"}'

# 14. Download media from a received message
curl http://localhost:8080/api/devices/628123456789/message/ABCD1234EFGH5678/download \
  -H "X-API-Key: secret" \
  --output received-photo.jpg

# 15. Create a group
curl -X POST http://localhost:8080/api/devices/628123456789/group \
  -H "X-API-Key: secret" \
  -H "Content-Type: application/json" \
  -d '{"name": "My Group", "participants": ["628987654321", "628111222333"]}'
# → {"jid": "120363000000000001@g.us"}

# 16. Check if numbers are registered on WhatsApp
curl -X POST http://localhost:8080/api/devices/628123456789/user/check \
  -H "X-API-Key: secret" \
  -H "Content-Type: application/json" \
  -d '{"phones": ["628987654321", "628111222333"]}'
# → [{"phone": "628987654321", "is_on_whatsapp": true, "jid": "628987654321@s.whatsapp.net"}, ...]

# 17. Subscribe to real-time events via WebSocket
# wscat -H "X-API-Key: secret" -c ws://localhost:8080/ws

# 18. View Prometheus metrics
curl http://localhost:8080/metrics

# 19. Remove a device
curl -X DELETE http://localhost:8080/api/devices/628123456789 \
  -H "X-API-Key: secret"
```

---

## License

MIT
