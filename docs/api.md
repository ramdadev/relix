# API Reference

## Interactive Docs

```
GET /docs
```

Swagger UI — browse all endpoints and try requests directly in the browser. If `api_key` is configured, the UI prompts for it once and caches it in `localStorage`.

Machine-readable spec:

```
GET /openapi.json
```

Both require `X-API-Key` if an API key is configured.

---

## Health Check

```
GET /health
```

Response: `{"status": "ok"}`

---

## Prometheus Metrics

```
GET /metrics
```

No authentication required.

| Metric | Description |
|--------|-------------|
| `relix_messages_sent_total` | Total messages sent via the API |
| `relix_messages_received_total` | Total incoming messages received |
| `relix_webhook_deliveries_total` | Webhook delivery attempts (label: `status=success\|failed`) |
| `relix_devices_connected` | Current number of connected devices |

---

## WebSocket Events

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

## Device Management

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

Body is optional. Response (`201 Created`):
```json
{"device_id": "550e8400-e29b-41d4-a716-446655440000"}
```

> `device_id` is a temporary UUID. After the QR is scanned, the ID changes to the phone number.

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

Open **WhatsApp > Linked Devices > Link with phone number** and enter the returned code.

Response (`201 Created`):
```json
{"device_id": "uuid-xxx", "pairing_code": "ABCD-1234"}
```

---

### QR Code

```
GET /api/devices/{id}/qr
```

Returns a PNG image of the QR code.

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
{"id": "628123456789", "phone": "628123456789", "connected": true, "logged_in": true, "qr_pending": false}
```

---

### Remove a Device

```
DELETE /api/devices/{id}
```

Response: `204 No Content`

---

### Reconnect a Device

```
POST /api/devices/{id}/reconnect
```

Response: `{"status": "reconnecting"}`

---

## Sending Messages

### Send Text

```
POST /api/devices/{id}/send
Content-Type: application/json

{
  "phone": "628987654321",
  "message": "Hello from Relix!"
}
```

To reply to a specific message, include `quoted_id` and `quoted_sender`:

```json
{
  "phone": "628987654321",
  "message": "Got it!",
  "quoted_id": "ABCD1234EFGH5678",
  "quoted_sender": "628987654321"
}
```

Response: `{"status": "sent"}`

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

Or via `multipart/form-data` with `phone`, `caption`, and `file` fields.

Response: `{"status": "sent"}`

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

Or via `multipart/form-data` with `phone`, `caption`, and `file` fields.

Response: `{"status": "sent"}`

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

Set `ptt: true` to deliver as a **voice note**; `false` (default) sends as a regular audio file.

For file upload: `multipart/form-data` with `phone`, `file`, and `ptt=true` fields.

Response: `{"status": "sent"}`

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

Response: `{"status": "sent"}`

---

### Send Media (generic)

Auto-detects MIME type and routes accordingly. Prefer the explicit endpoints above when you know the media type.

**Via URL:**
```
POST /api/devices/{id}/send/media
Content-Type: application/json

{
  "phone": "628987654321",
  "url": "https://example.com/image.jpg",
  "caption": "Photo from Relix"
}
```

**Direct file upload:**
```bash
curl -X POST http://localhost:8080/api/devices/628123456789/send/media \
  -H "X-API-Key: secret" \
  -F "phone=628987654321" \
  -F "caption=Photo from Relix" \
  -F "file=@/path/to/photo.jpg"
```

MIME routing: `image/*` → image, `audio/*` → audio, `video/*` → video, everything else → document. Max 50 MB.

Response: `{"status": "sent"}`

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

Or via `multipart/form-data` with `phone` and `file` fields.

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

`selectable_count`: number of options a voter can select (0 = unlimited).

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

`action`: `"composing"` or `"paused"`. Response: `{"status": "ok"}`

---

### Mention in Group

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

```
POST /api/devices/{id}/send/forward
Content-Type: application/json

{
  "message_id": "ABCDEF1234567890",
  "to": "6289876543210"
}
```

Response: `{"forwarded": true}`

---

### Blast Messages

```
POST /api/devices/{id}/send/blast
Content-Type: application/json

{
  "phones": ["6281234567890", "6289876543210"],
  "message": "Hello everyone!",
  "delay_ms": 500
}
```

`delay_ms` adds a pause between sends (0 = no delay).

Response:
```json
{
  "results": [
    {"phone": "6281234567890", "success": true},
    {"phone": "6289876543210", "success": true}
  ]
}
```

---

### Buttons Message (Experimental)

```
POST /api/devices/{id}/send/buttons
Content-Type: application/json

{
  "phone": "6281234567890",
  "body": "Choose an option:",
  "footer": "Relix Bot",
  "buttons": [
    {"id": "btn1", "text": "Option 1"},
    {"id": "btn2", "text": "Option 2"}
  ]
}
```

May not display on all WhatsApp client versions.

---

### Send WhatsApp Status (Story)

**Text status:**
```
POST /api/devices/{id}/send/status/text
Content-Type: application/json

{
  "text": "Hello world!",
  "background_color": 4278215167
}
```

`background_color` is an ARGB integer (default: `4278215167` = blue).

**Image status:**
```
POST /api/devices/{id}/send/status/image
Content-Type: application/json

{
  "url": "https://example.com/image.jpg",
  "caption": "Morning view"
}
```

---

## Message Actions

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

`sender` = same as `phone` for private chats; use the sender's number for groups.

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

Response: `{"status": "revoked"}`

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

Set `emoji` to `""` to remove an existing reaction.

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

### Pin / Unpin Message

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

`duration` (seconds): `86400` (1 day), `604800` (7 days), `2592000` (30 days). Set `"pinned": false` to unpin.

---

### Download Media

```
GET /api/devices/{id}/message/{msg_id}/download
```

Downloads media from a received message (cached in memory, up to 200 messages per device). Returns raw bytes with the appropriate `Content-Type`.

---

## User Operations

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
  {"phone": "628111222333", "is_on_whatsapp": true, "jid": "628111222333@s.whatsapp.net"},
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

Response: `{"jid": "628987654321@s.whatsapp.net", "profile_picture_url": "https://..."}`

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

`action`: `"block"` or `"unblock"`. Response: `{"status": "ok"}`

---

### Subscribe to Presence

```
POST /api/devices/{id}/user/presence/subscribe
Content-Type: application/json

{
  "phone": "628987654321"
}
```

Response: `{"status": "subscribed"}`

---

### Get Profile Picture

```
GET /api/devices/{id}/user/avatar?phone=628987654321
```

Omit `phone` to get the own account's profile picture.

Response: `{"url": "https://pps.whatsapp.net/v/..."}`

---

### Set Profile Photo

```
PUT /api/devices/{id}/user/avatar
```

Three formats accepted:

```bash
# Multipart upload
curl -X PUT http://localhost:8080/api/devices/628123456789/user/avatar \
  -H "X-API-Key: secret" \
  -F "file=@photo.jpg"
```

```json
// JSON with URL
{"url": "https://example.com/photo.jpg"}

// JSON with base64
{"image": "<base64-encoded JPEG>"}
```

Response: `{"updated": true}`

---

### Set About Text

```
PUT /api/devices/{id}/user/about
Content-Type: application/json

{"text": "Available for messages"}
```

Response: `{"updated": true}`

---

### Get Blocklist

```
GET /api/devices/{id}/user/blocklist
```

Response: `{"blocked": ["628987654321", "628111222333"]}`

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
Content-Type: application/json

{
  "last_seen": "contacts",
  "online":    "match_last_seen"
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

## Group Management

### List Joined Groups

```
GET /api/devices/{id}/group/list
```

---

### Get Group Info

```
GET /api/devices/{id}/group?jid=120363000000000001@g.us
```

---

### Create Group

```
POST /api/devices/{id}/group
Content-Type: application/json

{
  "name": "My New Group",
  "participants": ["628987654321", "628111222333"]
}
```

Response: `{"jid": "120363000000000001@g.us"}`

---

### Update Group Participants

```
POST /api/devices/{id}/group/participants
Content-Type: application/json

{
  "jid": "120363000000000001@g.us",
  "action": "add",
  "participants": ["628444555666"]
}
```

`action`: `"add"`, `"remove"`, `"promote"`, or `"demote"`.

---

### Join Group via Link

```
POST /api/devices/{id}/group/join
Content-Type: application/json

{"link": "https://chat.whatsapp.com/XXXXXXXXXXXXXXXXXX"}
```

---

### Leave Group

```
POST /api/devices/{id}/group/leave
Content-Type: application/json

{"jid": "120363000000000001@g.us"}
```

---

### Rename Group

```
PUT /api/devices/{id}/group/name
Content-Type: application/json

{
  "group_jid": "120363000000000001@g.us",
  "name": "New Group Name"
}
```

---

### Set Group Description

```
PUT /api/devices/{id}/group/description
Content-Type: application/json

{
  "group_jid": "120363000000000001@g.us",
  "description": "This group is for project updates."
}
```

---

### Set Group Icon

```
PUT /api/devices/{id}/group/icon?group_jid=120363000000000001@g.us
```

Same body formats as [Set Profile Photo](#set-profile-photo).

---

### Set Group Settings

```
PUT /api/devices/{id}/group/settings
Content-Type: application/json

{
  "group_jid": "120363000000000001@g.us",
  "announce": true,
  "locked": false
}
```

Both fields are optional — omit either to leave it unchanged. `announce: true` = only admins can send.

---

### Get Group Invite Link

```
GET /api/devices/{id}/group/invite-link?group_jid=120363000000000001@g.us
```

Add `&reset=true` to revoke the current link and get a new one.

Response: `{"link": "https://chat.whatsapp.com/XXXXXXXXXXXXXXXXXX"}`

---

## Scheduled Messages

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

**List scheduled messages:**
```
GET /api/devices/{id}/scheduled
```

**Cancel a scheduled message:**
```
DELETE /api/scheduled/{id}
```

---

## Message Queue

The queue persists send requests and retries automatically if the device is offline. Retry schedule: 30 s, 60 s, 120 s, 240 s, 480 s (5 retries max before marking `failed`).

Enqueue inline via the send endpoint with `"queued": true`:

```
POST /api/devices/{id}/send
Content-Type: application/json

{
  "phone": "628987654321",
  "message": "Hello!",
  "queued": true
}
```

**Enqueue a message directly:**

```
POST /api/devices/{id}/queue
Content-Type: application/json

{"phone": "628987654321", "message": "Hello from the queue!"}
```

**List queued messages:**
```
GET /api/devices/{id}/queue
```

**Cancel a queued message:**
```
DELETE /api/queue/{id}
```

---

## Newsletter Management

```
GET  /api/devices/{id}/newsletter           # list subscribed newsletters
GET  /api/devices/{id}/newsletter/{jid}     # get newsletter info
```

**Follow / unfollow:**
```
POST /api/devices/{id}/newsletter/follow
Content-Type: application/json

{"jid": "120363000000000001@newsletter", "follow": true}
```

**Mute / unmute:**
```
POST /api/devices/{id}/newsletter/mute
Content-Type: application/json

{"jid": "120363000000000001@newsletter", "muted": true}
```

---

## Per-device Proxy

Route each device connection through its own HTTP or SOCKS5 proxy.

Supported URL formats: `http://host:port`, `http://user:pass@host:port`, `socks5://host:port`.

```
GET /api/devices/{id}/proxy           # get current proxy
PUT /api/devices/{id}/proxy           # set or clear proxy
```

**Set proxy:**
```json
{"proxy_url": "http://user:pass@proxy.example.com:8080"}
```

**Clear proxy:** send `{"proxy_url": ""}`.

---

## Full Usage Example

```bash
# 1. Start the server
./relix serve --api-key secret --webhook-url https://app.com/webhook --rate-limit 10

# 2. Add a new device (QR scan)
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
curl http://localhost:8080/api/devices -H "X-API-Key: secret"
# → [{"id": "628123...", "phone": "628123...", "connected": true, ...}]

# 5. Send a text message
curl -X POST http://localhost:8080/api/devices/628123456789/send \
  -H "X-API-Key: secret" \
  -H "Content-Type: application/json" \
  -d '{"phone": "628987654321", "message": "Hello from Relix!"}'

# 6. Send an image via URL
curl -X POST http://localhost:8080/api/devices/628123456789/send/image \
  -H "X-API-Key: secret" \
  -H "Content-Type: application/json" \
  -d '{"phone": "628987654321", "url": "https://example.com/photo.jpg", "caption": "Look at this"}'

# 7. Send a voice note
curl -X POST http://localhost:8080/api/devices/628123456789/send/audio \
  -H "X-API-Key: secret" \
  -H "Content-Type: application/json" \
  -d '{"phone": "628987654321", "url": "https://example.com/note.ogg", "ptt": true}'

# 8. Reply to a specific message
curl -X POST http://localhost:8080/api/devices/628123456789/send \
  -H "X-API-Key: secret" \
  -H "Content-Type: application/json" \
  -d '{"phone": "628987654321", "message": "Got it!", "quoted_id": "ABCD1234EFGH5678", "quoted_sender": "628987654321"}'

# 9. Create a group
curl -X POST http://localhost:8080/api/devices/628123456789/group \
  -H "X-API-Key: secret" \
  -H "Content-Type: application/json" \
  -d '{"name": "My Group", "participants": ["628987654321", "628111222333"]}'
# → {"jid": "120363000000000001@g.us"}

# 10. Subscribe to real-time events via WebSocket
# wscat -H "X-API-Key: secret" -c ws://localhost:8080/ws

# 11. View Prometheus metrics
curl http://localhost:8080/metrics

# 12. Remove a device
curl -X DELETE http://localhost:8080/api/devices/628123456789 -H "X-API-Key: secret"
```
