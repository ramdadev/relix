# API Reference

## Interactive Docs

```
GET /docs
```

Swagger UI — browse all endpoints and try requests directly in the browser. The dashboard also has its own [API playground](dashboard.md#api-playground). For Swagger UI, sign in to the [dashboard](dashboard.md) first; requests then use your session. To try a specific key instead, enter it under **Authorize**.

Machine-readable spec:

```
GET /openapi.json
```

Both need a dashboard session or the global API key.

## Authentication

Every endpoint except `/health` needs an API key, as `X-API-Key: <key>` or `Authorization: Bearer <key>`. Without one the answer is `401 Unauthorized`. See [Authentication](configuration.md#authentication) for where to find the key.

---

## Health Check

```
GET /health
```

Needs no API key. Response: `{"status": "ok"}`, or `{"status": "error"}` with the status `503` when the database doesn't answer. Point your uptime monitor at it. It says nothing about WhatsApp, because restarting Relix wouldn't help there.

```
GET /api/health
```

Needs the global API key, and shows the details behind the [Server health](dashboard.md#server-health) page:

```json
{
  "status": "warning",
  "version": "1.6.7",
  "started_at": "2026-01-12T08:00:00Z",
  "memory": 48234496,
  "memory_of": "process",
  "database": {"status": "ok", "type": "sqlite", "latency_ms": 0.4, "size": 12582912, "disk_free": 53687091200},
  "numbers": [
    {"id": "6281234567890", "label": "Shop", "status": "ok", "connection": "connected", "since": "2026-01-15T07:12:00Z", "drops": 1}
  ],
  "outbox": {"status": "ok", "queued": 0, "queue_failed": 0, "scheduled_overdue": 0, "scheduled_failed": 0, "broadcasts": 1, "broadcasts_paused": 0},
  "webhook": {"status": "warning", "done": 120, "last_error": "the server answered 404 Not Found", "last_error_at": "2026-01-15T09:00:00Z"},
  "chatwoot": {"status": "off", "done": 0},
  "n8n": {"status": "off", "done": 0},
  "ai": {"status": "ok", "done": 12, "last_done_at": "2026-01-15T09:00:00Z"}
}
```

- Each part is `ok`, `warning`, `error` or `off` (not set up). The `status` at the top is the worst of them.
- `connection` is `connected`, `disconnected`, `logged_out` or `banned`.
- `memory_of` is `process` on Linux: the memory of all of Relix, as `htop` shows it. Elsewhere it is `data`, which leaves out the program itself.
- Sizes are in bytes. `disk_free` is only there with SQLite. Counts start with the server.

---

## New versions

```
GET /api/updates
```

Needs the global API key. Tells whether a newer release of Relix exists, from what GitHub answered last:

```json
{
  "current": "1.4.0",
  "supported": true,
  "enabled": true,
  "available": true,
  "latest": "1.5.0",
  "url": "https://github.com/ramdadev/relix/releases/tag/v1.5.0",
  "checked_at": "2026-01-15T08:00:00Z"
}
```

- `supported` is `false` for a build that isn't a release, such as one you made yourself. It never asks GitHub.
- `latest`, `url` and `checked_at` are left out until GitHub has answered, and while this is off, unless you asked by hand.

```
PUT /api/updates
```

Turns it on or off with `{"enabled": false}`. See [New versions](dashboard.md#new-versions) for what is sent.

```
POST /api/updates/check
```

Asks GitHub right away, also while the daily check is off, and answers like `GET`. `409` means that this build isn't a release, and `502` that GitHub didn't answer.

```
POST /api/updates/install
```

Installs the available version, named in the body as `{"version": "1.5.0"}`, and restarts Relix. The answer comes after the download was checked: `{"installed": "1.5.0", "restarting": true}`. `409` means that this isn't the available version.

- `install_problem` in `GET /api/updates` says why Relix can't do that on this server, such as in a container.
- `install_failed` says why the last update was undone.

---

## Prometheus Metrics

```
GET /metrics
```

Needs the global API key, because the metrics name your numbers. In `prometheus.yml`:

```yaml
scrape_configs:
  - job_name: relix
    authorization:
      credentials: your-key
    static_configs:
      - targets: ["localhost:8080"]
```

| Metric | Description |
|--------|-------------|
| `relix_messages_sent_total` | Total messages sent through Relix, also by the AI, broadcasts and Chatwoot |
| `relix_messages_received_total` | Total incoming messages received |
| `relix_webhook_deliveries_total` | Webhook delivery attempts (label: `status=success\|failed`) |
| `relix_devices_connected` | Current number of connected devices |

---

## WebSocket Events

```
GET /ws
```

Requires authentication. Upgrade to WebSocket to receive real-time events for all devices.

Browsers can't set headers on a WebSocket. There, offer the key as a subprotocol instead, base64url-encoded without padding:

```js
const key = btoa("your-api-key").replace(/\+/g, "-").replace(/\//g, "_").replace(/=/g, "")
new WebSocket("wss://relix.example.com/ws", ["relix", `key.${key}`])
```

**Event types:**
- all [webhook events](webhooks.md#events), such as `message`, `receipt` and `connection`, with the same fields and whatever is chosen for the webhook
- `chat` — a [saved message](#message-history) is new or changed (sent, received, edited, reacted to, revoked, starred, pinned, delivered, read); `new` is `true` when it is new, and `message` holds it as in [Read a Chat](#read-a-chat). Its `chat` is `status@broadcast` for [your own status](#list-your-statuses)
- `chats` — the chats of a number changed as a whole, so load them again. `read` names the chat when only its unread count was reset; `changed` names the chat whose [name or labels](#change-a-chat) changed. Without `device_id` it concerns all numbers
- `history` — the phone answered a [request for older messages](#get-older-messages-from-the-phone); `added` is how many were new, and `status` what the phone says it has left: `more`, `end`, `no_access` (it has more but won't share them), or empty when it doesn't say

```json
{"event": "presence", "device_id": "628123456789", "from": "628987654321", "available": true}
{"event": "history", "device_id": "628123456789", "chats": ["628987654321@s.whatsapp.net"], "added": 50, "status": "more"}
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
    "label": "Online store",
    "phone": "628123456789",
    "connected": true,
    "logged_in": true,
    "qr_pending": false,
    "webhook_url": "https://app.com/webhook/number-a",
    "webhook_default": false,
    "linked_at": "2026-01-15T09:00:00Z"
  }
]
```

`linked_at` is when the number was linked to this server. It starts anew when you remove a number and link it again, and is missing while a number isn't linked yet.

`webhook_default` is `true` when the number has no webhook URL of its own. `webhook_url` is then the one from [Integrations](#integrations), or missing if there is none.

---

### Add a New Device (QR Scan)

```
POST /api/devices
Content-Type: application/json

{
  "webhook_url": "https://app.com/webhook/number-a",
  "label": "Online store"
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
  "webhook_url": "https://app.com/webhook/number-a",
  "label": "Online store"
}
```

`webhook_url` and `label` are optional.

Open **WhatsApp > Linked Devices > Link with phone number** and enter the returned code.

Response (`201 Created`):
```json
{"device_id": "uuid-xxx", "code": "ABCD-1234"}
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

### Change the Webhook URL

```
PUT /api/devices/{id}/webhook
Content-Type: application/json

{"webhook_url": "https://app.com/webhook/number-a"}
```

Applies from the next event on, without a restart. Send `""` to use the one from [Integrations](#integrations) again. Needs the global API key, because it decides who receives the messages.

Response: `{"device_id": "628123456789", "webhook_url": "https://app.com/webhook/number-a", "webhook_default": false}`

---

### Label a Device

```
PUT /api/devices/{id}/label
Content-Type: application/json

{"label": "Online store"}
```

A name to show instead of the phone number, up to 50 characters. Send `""` to remove it. The device `id` stays the phone number.

Response: `{"device_id": "628123456789", "label": "Online store"}`

---

### Remove a Device

```
DELETE /api/devices/{id}
```

Signs out of the WhatsApp account and deletes the number's saved messages from Relix.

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

The same two fields work for images, videos, audio, documents, stickers, locations, contacts, polls and mentions, in JSON and in file uploads. `quoted_sender` is only needed for messages that Relix has not saved.

Response: `{"status": "sent", "message_id": "ABCD1234EFGH5678"}`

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

Response: `{"status": "sent", "message_id": "ABCD1234EFGH5678"}`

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

Response: `{"status": "sent", "message_id": "ABCD1234EFGH5678"}`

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

Response: `{"status": "sent", "message_id": "ABCD1234EFGH5678"}`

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

Response: `{"status": "sent", "message_id": "ABCD1234EFGH5678"}`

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

Response: `{"status": "sent", "message_id": "ABCD1234EFGH5678"}`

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

Or via `multipart/form-data` with `phone` and `file` fields. To send one of the [stickers of the number](#list-stickers), pass its ID as `sticker_id` instead of `url`.

Response: `{"status": "sent", "message_id": "ABCD1234EFGH5678"}`

### List Stickers

```
GET /api/devices/{id}/stickers
GET /api/devices/{id}/stickers/{sticker}
```

The first returns the IDs of the stickers that are favorites on the phone, and of the last 60 that were sent from this number:

```json
{ "favorites": ["9f86d081…"], "recent": ["9f86d081…"], "loading": false }
```

Relix reads the favorites from WhatsApp the first time you ask, and then loads the files. While `loading` is `true`, ask again in a moment for the rest. The second returns one sticker as WebP. Lottie stickers, which are animations and not pictures, are left out.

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

Response: `{"status": "sent", "message_id": "ABCD1234EFGH5678"}`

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

Response: `{"status": "sent", "message_id": "ABCD1234EFGH5678"}`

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

Response: `{"status": "sent", "message_id": "ABCD1234EFGH5678"}`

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

### Broadcasts

```
POST /api/devices/{id}/broadcasts
Content-Type: application/json

{
  "name": "October orders",
  "message": "Hi {name}, order {order} is on its way.",
  "recipients": [
    {"phone": "6281234567890", "values": {"name": "Maya", "order": "A-102"}},
    {"phone": "6289876543210", "values": {"name": "Adi", "order": "A-103"}}
  ],
  "min_delay": 5,
  "max_delay": 15,
  "daily_limit": 200,
  "send_from": "08:00",
  "send_until": "20:00",
  "time_zone": "Asia/Jakarta"
}
```

Starts a broadcast to up to 10,000 recipients and answers at once with status `201` and the broadcast. The messages go out [in the background](dashboard.md#broadcasts), also after a restart.

| Field | Meaning |
|-------|---------|
| `message` | The text, or the caption of the file. `{tags}` are replaced by the `values` of each recipient; upper and lower case don't matter. A tag without a value is refused |
| `recipients` | Who gets it. A number that is listed twice gets two messages. Without tags you can send `"phones": ["6281234567890"]` instead |
| `url`, `filename` | Optional file for the server to download and send along, at most 50 MB |
| `min_delay`, `max_delay` | Seconds between messages, at random between these two. 5 and 15 by default |
| `daily_limit` | Messages a day for all broadcasts of the number together, 200 by default. `0` is no limit |
| `send_from`, `send_until` | Only send between these times. At any time by default |
| `time_zone` | For the hours and the daily limit. The server's by default |

To upload the file, send a form with the JSON in `data` and the file in `file`:

```bash
curl -X POST http://localhost:8080/api/devices/{id}/broadcasts \
  -H "X-API-Key: YOUR_API_KEY" \
  -F 'data={"message":"Our new catalogue","phones":["6281234567890"]}' \
  -F "file=@catalogue.pdf"
```

| Request | Does |
|---------|------|
| `GET /api/devices/{id}/broadcasts` | Lists the broadcasts, the newest first |
| `GET /api/devices/{id}/broadcasts/{broadcast}` | One broadcast with its progress |
| `POST /api/devices/{id}/broadcasts/{broadcast}/pause` | Also `/resume` and `/cancel` |
| `GET /api/devices/{id}/broadcasts/{broadcast}/recipients` | What happened to each message. Optional: `status`, `limit` (100, at most 1000) and `offset` |
| `GET /api/devices/{id}/broadcasts/{broadcast}/report` | The same as a CSV file |
| `DELETE /api/devices/{id}/broadcasts/{broadcast}` | Deletes one that has ended |

A broadcast looks like this:

```json
{
  "id": "7d3c1c1e-55b3-4c0f-9f0b-6a2f4e1c9a11",
  "name": "October orders",
  "message": "Hi {name}, order {order} is on its way.",
  "settings": {"min_delay": 5, "max_delay": 15, "daily_limit": 200, "send_from": "08:00", "send_until": "20:00", "time_zone": "Asia/Jakarta"},
  "status": "running",
  "waiting": "hours",
  "next_at": "2026-01-16T01:00:00Z",
  "total": 120,
  "counts": {"pending": 75, "sent": 10, "delivered": 15, "read": 18, "failed": 0, "skipped": 2},
  "created_at": "2026-01-15T08:45:00Z"
}
```

- `status` is `running`, `paused`, `finished` or `cancelled`. `problem` says why Relix paused it by itself.
- `waiting` says why a running one isn't sending: `offline`, `hours`, `daily_limit`, `queue` (another broadcast goes first) or `error` (WhatsApp didn't answer).
- `counts` has each recipient once, under the latest status. `skipped` numbers aren't on WhatsApp.

---

### Blast Messages

For a few recipients, this sends the same text and waits until all are done. If the connection closes, the rest isn't sent, so use a [broadcast](#broadcasts) for longer lists.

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

WhatsApp often rejects these messages or hides the buttons, even when the request succeeds. Use a [poll](#send-poll) or a numbered list if the message matters.

---

### Send WhatsApp Status (Story)

```
POST /api/devices/{id}/send/status/text
POST /api/devices/{id}/send/status/image
POST /api/devices/{id}/send/status/video
POST /api/devices/{id}/send/status/audio
```

**Text:**
```json
{
  "text": "Hello world!",
  "background_color": 4278215167
}
```

**Photo, video or voice:**
```json
{
  "url": "https://example.com/image.jpg",
  "caption": "Morning view"
}
```

Or upload the file as `multipart/form-data`:
```bash
curl -X POST http://localhost:8080/api/devices/628123456789/send/status/video \
  -H "X-API-Key: your-api-key" \
  -F "file=@store.mp4" -F "caption=Our new store"
```

| Kind | File | Limit | Other fields |
|------|------|-------|--------------|
| `text` | — | — | `text`, `background_color` |
| `image` | Photo | 16 MB | `caption` |
| `video` | MP4, preferably H.264 with AAC sound | 50 MB | `caption` |
| `audio` | OGG with Opus audio | 16 MB | `background_color` |

`background_color` is an ARGB integer (default: `4280265215` = blue). Relix doesn't convert files.

**Who can see it:** normally everyone the phone shares statuses with. To show one status to fewer people, add one of these lists of phone numbers:

| Field | Description |
|-------|-------------|
| `only` | Only these people |
| `except` | Everyone except these people |

In a form, separate the numbers with commas. This never reaches more people than the setting on the phone allows, and doesn't change that setting. A status is refused with `400` when someone in `only` can't get it, because they aren't a saved contact of the phone or its setting leaves them out. If the phone shares statuses with selected people only, a list only works when all of those people are allowed by it.

Response: `{"sent": true, "message_id": "ABCD1234EFGH5678"}`

### See Who Gets Your Statuses

```
GET /api/devices/{id}/statuses/audience
```

Response: `{"setting": "contacts", "recipients": 41}`. `setting` is what is chosen on the phone: `contacts` (all saved contacts), `blacklist` (all except some) or `whitelist` (only some).

### List Your Statuses

```
GET /api/devices/{id}/statuses
```

```json
{
  "statuses": [
    {
      "id": "ABCD1234EFGH5678",
      "type": "text",
      "text": "Hello world!",
      "background_color": 4278215167,
      "time": "2026-01-15T09:00:00Z",
      "expires_at": "2026-01-16T09:00:00Z"
    }
  ]
}
```

The statuses this number posted that people can still see, the newest first, whether through Relix or on the phone. `type` is `text`, `image`, `video` or `audio`; `text` is the caption for the last three. [Download the file](#download-media) with the `id`. Statuses of other people are not stored.

### Delete a Status

```
DELETE /api/devices/{id}/statuses/{status}
```

Takes the status back for everyone. Response: `{"deleted": true}`, or `404` when it isn't a visible status of this number.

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

Deletes your own message. To delete someone else's message as a group admin, add `"sender"` with the number of the person who sent it.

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

Downloads the photo, video, audio, sticker or file of a message, for as long as Relix has that message ([Message History](#message-history)). Returns raw bytes with the appropriate `Content-Type`. WhatsApp deletes files after a while; the request then fails.

### Message Info

```
GET /api/devices/{id}/message/{msg_id}/info
```

Tells who received and read a message sent from this number, and when:

```json
{
  "id": "ABCD1234EFGH5678",
  "chat": "120363000000000000@g.us",
  "status": "delivered",
  "time": "2026-01-01T09:00:00Z",
  "receipts": [
    { "jid": "628987654321@s.whatsapp.net", "name": "Budi", "status": "read", "delivered_at": "2026-01-01T09:00:02Z", "read_at": "2026-01-01T09:05:00Z" },
    { "jid": "628555000111@s.whatsapp.net", "name": "Sari", "status": "delivered", "delivered_at": "2026-01-01T09:01:00Z" }
  ]
}
```

`receipts` has the other person, or everyone who was in the group when the message was sent. It is empty in the chat with your own number, and for group messages that Relix doesn't follow. `delivered_at` and `read_at` are missing when they aren't known, such as for messages sent with v1.6.7 or older. Relix keeps this for 30 days. Returns `404` for messages from others.

### Previews for Links You Send

```
GET /api/link-previews
PUT /api/link-previews
Content-Type: application/json

{ "enabled": false }
```

Needs the global key and applies to all numbers. It is on by default: a text message gets a preview of its first link that starts with `http://`, `https://` or `www.`. Relix opens the page for that, which delays the message by 5 seconds at most, and sends it without a preview if that doesn't work. Turn it off if you send links that work only once, such as sign-in links, because opening one can use it up. See [Links](dashboard.md#links).

### Get the Picture of a Link

```
GET /api/devices/{id}/message/{msg_id}/link-image
```

Returns the small picture (JPEG or PNG) of a message whose `link` has `has_image`, or `404`.

---

## Message History

Chats are saved, [encrypted](configuration.md#encryption), for 30 days unless you [change that](#keep-messages-longer-or-shorter). Channels and the status updates of others are not saved; [your own](#list-your-statuses) are kept for as long as people can see them.

### List Chats

```
GET /api/devices/{id}/chats
```

```json
{
  "chats": [
    {
      "chat": "628111222333@s.whatsapp.net",
      "name": "Budi",
      "custom_name": "",
      "labels": [{ "id": "0b9f6a52-6c1e-4b7e-9f0a-3d2c1b4a5e6f", "name": "New order", "color": "orange" }],
      "pinned": true,
      "archived": false,
      "muted": false,
      "unread": 1,
      "last_message": {
        "id": "3EB0C767D26A1B2E4F",
        "chat": "628111222333@s.whatsapp.net",
        "sender": "628111222333@s.whatsapp.net",
        "sender_name": "Budi",
        "from_me": false,
        "type": "text",
        "text": "Is size 42 still available?",
        "time": "2026-01-15T09:00:00Z"
      }
    }
  ]
}
```

The most recent chat comes first, up to 1000 chats. `name` is missing for groups and for people without a known name. If you [gave the chat a name](#change-a-chat), `name` and `custom_name` both hold it. `pinned`, `archived` and `muted` are the same as on the phone; pinned chats are not moved to the front of this list.

### Read a Chat

```
GET /api/devices/{id}/chats/{jid}/messages?limit=50
```

`jid` is a phone number or a full JID such as `120363000000000001@g.us`. Returns the latest messages in the order they were sent:

```json
{ "messages": [ ... ], "has_more": true }
```

While `has_more` is `true`, get the ones before that by passing the `id` of the first message as `before`. `limit` can be up to 200.

| Field | Description |
|-------|-------------|
| `type` | `text`, `image`, `video`, `audio`, `document`, `sticker`, `location`, `contact` or `poll` |
| `text` | The text or caption; the file name of a document without a caption; the details of a location, contact or poll |
| `media_mime` | Type of the attached file. [Download it](#download-media) with the message `id` |
| `link` | Preview of the first link, as `{"url", "title", "description", "has_image"}`. Only present when the sender's app sent one. It is what the sender says about the page, so don't trust it blindly. [Get the picture](#get-the-picture-of-a-link) with the message `id` |
| `quoted` | Text of the message this one replies to |
| `mentions` | Names of the people tagged in `text` and `quoted`, such as `{"190000000000001": "Budi"}` for `@190000000000001`. WhatsApp puts a number or a hidden ID in the text, which Relix leaves as it is |
| `reactions` | List of `{"sender", "emoji"}` |
| `edited`, `revoked`, `starred`, `pinned` | Only present when `true`. A revoked message has no text |
| `sender_name` | The name given in Relix, else the one in the phone's address book, else the one they chose |
| `status` | How far a message from this number got: `sent`, `delivered` or `read`. In groups it is what every member has reached. Missing for messages from others and when it isn't known |

### Mark a Chat as Read

```
POST /api/devices/{id}/chats/{jid}/read
```

Resets `unread` in Relix only. To send a read receipt, use [Mark as Read](#mark-as-read), which resets it too.

### Change a Chat

```
PUT /api/devices/{id}/chats/{jid}
Content-Type: application/json

{ "name": "Budi (reseller)", "labels": ["0b9f6a52-6c1e-4b7e-9f0a-3d2c1b4a5e6f"], "pinned": true }
```

The name and labels exist in Relix only. `pinned` and `archived` also change on the phone. Fields you leave out keep their value. Returns the new `custom_name`, `labels`, `pinned`, `archived` and `muted`.

| Field | Description |
|-------|-------------|
| `name` | Up to 100 characters. `""` goes back to the name from WhatsApp |
| `labels` | IDs of all [labels](#manage-labels) the chat should have. `[]` removes them |
| `pinned` | Pins or unpins the chat. Pinning takes it out of the archive |
| `archived` | Archives the chat or takes it out of the archive. Archiving unpins it |

`pinned` and `archived` answer with `409` when the number isn't connected or WhatsApp allows no more pinned chats: 3, or 20 with WhatsApp Plus. Relix notices Plus by a fourth chat pinned on the phone.

### Delete a Chat

```
DELETE /api/devices/{id}/chats/{jid}
```

Deletes the whole chat in Relix and on this number's own WhatsApp. The other person keeps their messages, and you stay in a group. The name and labels stay, and the chat comes back when a new message arrives. This can't be undone.

Returns `{"status": "ok"}`, `404` when the chat has no saved messages, and `409` when the number isn't connected.

### Manage Labels

```
GET    /api/labels
POST   /api/labels
PUT    /api/labels/{label}
DELETE /api/labels/{label}
```

Labels are shared by all numbers, so these endpoints need the global key. `GET` returns `{"labels": [...]}`. `POST` creates a label and `PUT` changes one; both take a `name` and a `color` and return the label with its `id`:

```json
{ "name": "New order", "color": "orange" }
```

`name` can have up to 30 characters and must be unique. `color` is `blue`, `teal`, `green`, `yellow`, `orange`, `pink`, `purple` or `gray`. There can be up to 50 labels. Deleting one also takes it off the chats that have it.

### Get Older Messages From the Phone

```
POST /api/devices/{id}/chats/{jid}/history
```

Asks the phone for about 50 messages from before the oldest saved one. Returns `202` at once. The phone answers later, and only while it is online; the `history` event on the [WebSocket](#websocket-events) tells when. Returns `409` when the chat has no saved message to look back from. Messages older than the retention period are not saved.

Phones usually only continue from messages they sent when the number was linked. For a number linked before version 1.2.0, `added` stays `0` until you remove it and link it again.

### Count Messages

```
GET /api/stats?since=2026-01-15T00:00:00Z
```

```json
{ "since": "2026-01-15T00:00:00Z", "sent": 42, "received": 87, "saved": true }
```

Needs the global key and counts the saved messages of all numbers, also those sent from the phone, without status updates. Without `since`, it counts from midnight on the server. `saved` is `false` when messages are not saved; the counts then start with the server and go back a day at most.

### Keep Messages Longer or Shorter

```
GET /api/history
PUT /api/history
Content-Type: application/json

{ "save": true, "days": 90 }
```

Needs the global key and applies to all numbers. Fields you leave out keep their value.

| Field | Description |
|-------|-------------|
| `days` | Delete messages older than this, at once and from then on (default: `30`, `0` = never) |
| `save` | `false` deletes everything saved and keeps new messages in memory for a day at most (default: `true`) |

---

## User Operations

### List Contacts

```
GET /api/devices/{id}/contacts
```

```json
{
  "contacts": [
    {
      "jid": "628111222333@s.whatsapp.net",
      "phone": "628111222333",
      "name": "Budi (reseller)",
      "custom_name": "Budi (reseller)",
      "labels": [{ "id": "0b9f6a52-6c1e-4b7e-9f0a-3d2c1b4a5e6f", "name": "New order", "color": "orange" }],
      "saved": true
    }
  ]
}
```

Returns the people in the phone's address book and those you named or labelled in Relix, by name. Add `?all=true` to include people who aren't saved but whose WhatsApp name is known, such as members of your groups.

| Field | Description |
|-------|-------------|
| `name` | `custom_name`, or else the name from WhatsApp. Missing when there is none |
| `saved` | `true` when the person is in the phone's address book |

To add or rename a contact, [name the chat](#change-a-chat) with that phone number. That works before the first message too. To remove one you added, send `{"name": "", "labels": []}`. Relix never changes the address book on the phone.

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

Response:
```json
[{"phone": "628987654321", "picture_url": "https://..."}]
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

Omit `phone` to get the own account's profile picture. It can also be the ID of a group. `url` is empty if there is no picture, or if it is hidden from this number.

Add `preview=true` for the small picture. Use it to show many chats: Relix remembers these for up to 6 hours and asks WhatsApp for one at a time.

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

Each entry of `Participants` has a `Name`: the one given in Relix, else the one in the phone's address book, else the one they chose. It is empty when none is known. `Labels` are the labels given in Relix.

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

`status` is `pending`, `sending`, `sent`, `failed` or `cancelled`. When the number is offline at that time, the message waits until it is back, up to 24 hours. `error` says why one failed.

### Repeating messages

```
POST /api/devices/{id}/repeating
Content-Type: application/json

{
  "phone": "6281234567890",
  "message": "Good morning, team!",
  "repeat": "weekly",
  "weekdays": ["monday", "friday"],
  "time": "09:00",
  "time_zone": "Asia/Jakarta",
  "end_date": "2026-12-31"
}
```

| Field | Description |
|-------|-------------|
| `repeat` | `daily`, `weekly` or `monthly` |
| `weekdays` | For `weekly`: `monday` to `sunday` |
| `day` | For `monthly`: 1 to 31. Shorter months use their last day |
| `time`, `time_zone` | 24-hour time, and a name such as `Asia/Jakarta`. Without one, the server's time zone |
| `end_date` | Optional: the last day it can go out |
| `max_sent` | Optional: stop after this many sent messages |

Response: `201 Created` with the same fields plus `id`, `status` (`active`, `paused` or `finished`), `sent`, `next` (the next 3 times) and `last_run`.

| Request | What it does |
|---------|--------------|
| `GET /api/devices/{id}/repeating` | List them, as `{"repeating": [...]}` |
| `GET /api/devices/{id}/repeating/{repeating}` | Get one |
| `PUT /api/devices/{id}/repeating/{repeating}` | Change it; send all fields |
| `DELETE /api/devices/{id}/repeating/{repeating}` | Delete it and its history |
| `POST /api/devices/{id}/repeating/{repeating}/pause` | Pause it; also `resume`, and `skip` for the next time |
| `GET /api/devices/{id}/repeating/{repeating}/runs` | The last 100 times: `due_at`, `status` (`sent`, `failed` or `skipped`), `error` |
| `POST /api/devices/{id}/repeating/preview` | The next 3 times of a rule, without saving it |

A time that is missed by more than an hour is skipped. See [Repeating messages](dashboard.md#repeating-messages).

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

## Integrations

Where incoming messages are forwarded to. These endpoints need the global API key or a dashboard sign-in.

### Get the Settings

```http
GET /api/integrations
```

```json
{
  "webhook": { "url": "https://app.com/webhook", "secret_set": true, "events": ["message"], "template": "" },
  "chatwoot": {
    "url": "https://chatwoot.example.com", "api_key_set": true, "account_id": 1, "inbox_id": 1,
    "skip_groups": false, "pause_ai": true, "webhook_path": "/api/chatwoot/webhook/your-secret-token",
    "status": { "copied": 12, "replies": 3, "last_webhook_at": "2026-01-15T09:00:00Z" }
  },
  "n8n": { "webhook_url": "", "api_key_set": false }
}
```

`webhook.url` is for numbers without [their own](#change-the-webhook-url). [Events](webhooks.md#events) lists what `events` can hold; an empty list means `message` and `presence`. The secret and the API keys are never returned.

`chatwoot.webhook_path`, after the address of Relix, is the webhook URL to [enter in Chatwoot](integrations.md#set-it-up). It holds a secret token instead of needing an API key, so don't share it. `chatwoot.status` counts since the server started, and has `last_error` when the last message didn't get through.

### Change the Settings

```http
PUT /api/integrations
Content-Type: application/json

{
  "webhook": { "url": "https://app.com/webhook", "secret": "your-signing-secret" },
  "n8n": { "webhook_url": "https://n8n.example.com/webhook/abc123", "api_key": "" }
}
```

Fields you leave out keep their value, and an empty URL turns that part off. Changing the URL of Chatwoot or n8n clears its saved `api_key`, so send the new one along. Changing the URL of Chatwoot also changes its `webhook_path`. Applies from the next message. The response is the same as for `GET`.

For Chatwoot, `api_key` is the access token of a user. When the URL, token, account or inbox changes, Relix asks Chatwoot whether they work, and answers with status 400 and the reason if not. `skip_groups` leaves groups out, and `pause_ai` (default `true`) keeps the AI out of a chat once an agent answers.

### Try a Webhook Template

```http
POST /api/integrations/webhook/preview
Content-Type: application/json

{ "event": "message", "template": "{\"text\": {{json .Message}}}" }
```

Shows what a [template](integrations.md#custom-webhook-payload-template) makes of an example event, and sends nothing. The response has the `body`, and in `fields` the template fields this event fills in. Without a `template`, `body` is the standard JSON. A template that doesn't work returns `400` with the reason.

---

## AI Auto-Reply

These endpoints need the global API key or a dashboard sign-in. See [AI auto-reply](integrations.md#ai-auto-reply) for what the settings do.

### Get the Settings and Status

```http
GET /api/ai
```

```json
{
  "enabled": true,
  "provider": "anthropic",
  "model": "claude-haiku-5-5",
  "base_url": "",
  "system_prompt": "Reply concisely and helpfully.",
  "max_tokens": 4096,
  "skip_groups": true,
  "max_history": 20,
  "history_ttl": 3600,
  "reply_delay": 3,
  "disabled_devices": [],
  "headers": [],
  "api_key_set": true,
  "status": { "replies": 12, "last_reply_at": "2026-01-15T10:30:00Z" }
}
```

The API key and header values are never returned. After a failed reply, `status` also has `last_error` and `last_error_at`.

### Change the Settings

```http
PUT /api/ai
Content-Type: application/json

{
  "enabled": true,
  "provider": "anthropic",
  "api_key": "sk-ant-...",
  "model": "claude-haiku-5-5",
  "disabled_devices": ["628123456789"]
}
```

Fields you leave out keep their value. `headers` is an object of names and values and replaces the saved ones. Changing `provider` or `base_url` clears the saved `api_key` and `headers`, so send the new ones along. The response is the same as for `GET`.

### Forget the Settings

```http
DELETE /api/ai
```

Turns the replies off and deletes the settings, including the key.

### Try It

```http
POST /api/ai/test
Content-Type: application/json

{
  "settings": { "system_prompt": "Answer in one sentence." },
  "messages": [{ "role": "user", "content": "Are you open today?" }]
}
```

```json
{ "reply": "Yes, we're open until 9 pm.", "ms": 850 }
```

Asks your AI provider for real, but sends nothing to WhatsApp. `settings` is optional and takes the fields of `PUT /api/ai` without saving them. Skills for all chats are used too. `messages` must start and end with a `user` message. If the provider refuses the request, the status is `502` and `error` holds its message.

### Skills

```
GET    /api/ai/skills
POST   /api/ai/skills
PUT    /api/ai/skills/{skill}
DELETE /api/ai/skills/{skill}
```

A skill is something the AI should know or do. `GET` returns `{"skills": [...]}`. `POST` creates a skill and `PUT` replaces one; both return it with its `id`:

```json
{ "name": "Returns", "instructions": "Shoes can be returned within 7 days.", "all_chats": true }
```

| Field | Description |
|-------|-------------|
| `name` | Up to 60 characters, unique |
| `instructions` | Up to 20,000 characters |
| `all_chats` | `true` uses it in every chat, `false` only in the [chats that choose it](#ai-in-one-chat) (default: `false`) |

There can be up to 100 skills. Deleting one also takes it off the chats that use it.

### AI in One Chat

```
GET /api/devices/{id}/chats/{jid}/ai
PUT /api/devices/{id}/chats/{jid}/ai
Content-Type: application/json

{
  "reply": "always",
  "instructions": "This is a reseller. Give the reseller price.",
  "skills": ["5f0c2b1e-8a7d-4c3e-9b6f-1a2b3c4d5e6f"]
}
```

`jid` is a phone number or the JID of a group. Fields you leave out keep their value.

| Field | Description |
|-------|-------------|
| `reply` | `default` follows the settings, `always` also answers in a group while `skip_groups` is on, `never` doesn't answer. AI replies still have to be on, also for the number |
| `instructions` | Added after the general instructions and skills, up to 20,000 characters |
| `skills` | IDs of the extra skills to use here. `[]` removes them |

---

## Full Usage Example

```bash
# 1. Start the server
./relix serve --api-key secret --rate-limit 10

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
# → {"device_id": "uuid-xxx", "code": "ABCD-1234"}

# 3. Download and scan the QR code — only needed for QR flow
curl -o qr.png http://localhost:8080/api/devices/uuid-xxx/qr -H "X-API-Key: secret"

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
curl http://localhost:8080/metrics -H "X-API-Key: secret"

# 12. Remove a device
curl -X DELETE http://localhost:8080/api/devices/628123456789 -H "X-API-Key: secret"
```
