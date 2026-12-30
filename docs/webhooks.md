# Incoming Webhook

Open **Automation → Integrations** in the dashboard and enter a webhook URL. Every incoming text or media message (not sent by yourself) is then delivered as an HTTP POST to that URL. You can also set it [through the API](api.md#integrations).

Under **Incoming messages** and **Online status** you choose which events are sent (`message` and `presence`).

Each number can have its own URL instead; the signing secret, events and format still apply to it. Set it when you link the number, or change it later in the dashboard (**Devices > Edit webhook**, or **Device settings**) or through the [API](api.md#change-the-webhook-url).

## HMAC Signature Verification

With a **signing secret**, every webhook request includes an `X-Relix-Signature` header:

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
mac := hmac.New(sha256.New, []byte(secret))
mac.Write(body)
expected := "sha256=" + hex.EncodeToString(mac.Sum(nil))
ok := hmac.Equal([]byte(expected), []byte(header))
```

## Automatic Retry

If delivery fails (network error or HTTP 5xx), Relix retries up to 3 times with exponential backoff:

| Attempt | Delay before retry |
|---------|--------------------|
| 1 (initial) | — |
| 2 | 1 second |
| 3 | 2 seconds |
| 4 | 4 seconds |

HTTP 4xx responses are not retried — the payload is considered invalid.

## Payload Format

```json
{
  "event": "message",
  "message_id": "ABCD1234EFGH5678",
  "device_id": "628123456789",
  "from": "628111222333",
  "chat": "628111222333@s.whatsapp.net",
  "sender": "628111222333@s.whatsapp.net",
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
| `message_id` | Use as `quoted_id` for replies, and for mark-as-read, revoke, react, and edit |
| `device_id` | The WhatsApp number that received the message |
| `from` | Sender's phone number — use as `quoted_sender` when replying. WhatsApp sometimes hides the number; Relix looks it up, and sends the hidden ID only if it can't be found |
| `chat` | Full JID of the chat: the group for group messages, otherwise the sender. Use it as `phone` to answer in the same chat |
| `sender` | Full JID of the sender |
| `push_name` | Sender's display name |
| `message` | Text content (empty for media messages) |
| `media_type` | `image`, `audio`, `video`, or `document` (empty for text) |
| `media_mime` | Media MIME type |
| `caption` | Media caption if present |
| `is_group` | `true` if the message is from a group |
