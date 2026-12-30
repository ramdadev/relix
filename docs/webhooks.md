# Incoming Webhook

Open **Automation → Integrations** in the dashboard and enter a webhook URL. Relix then sends each [event](#events) you choose as an HTTP POST to that URL. You can also set it [through the API](api.md#integrations).

Incoming messages and online status are on from the start. The others are off until you choose them, so an app that expects only messages keeps working. **Default** and **All** choose several at once.

Each number can have its own URL instead; the signing secret, events and format still apply to it. Set it when you link the number, or change it later in the dashboard (**Devices > Edit webhook**, or **Device settings**) or through the [API](api.md#change-the-webhook-url).

## HMAC Signature Verification

The **signing secret** is optional. Type your own or click **Generate**, and copy it to your app before you save, because Relix never shows it again. With a secret, every webhook request includes an `X-Relix-Signature` header:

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

Relix waits 30 seconds for an answer. Events are sent as they happen and can arrive in another order, so sort by `time`. The same event can also arrive twice.

## Events

| Event | When | Fields besides `event`, `device_id` and `time` |
|-------|------|--------|
| `message` | Someone sends a message | See [below](#messages) |
| `message_sent` | This number sends a message, from the phone, the dashboard, the API or the AI | As `message`, with `from_me` |
| `message_edited` | A message is changed | `message_id` of that message, the new text in `message`, `from`, `chat` |
| `message_deleted` | A message is deleted for everyone | `message_id` of that message, `from`, `chat` |
| `reaction` | Someone reacts to a message | `message_id` of that message, `reaction` (empty = taken back), `from`, `chat` |
| `poll_vote` | Someone votes | `message_id` of the poll, `options` with all current choices (empty = taken back), `from`, `chat` |
| `receipt` | People get, read or play what you sent | `message_ids`, `status` (`delivered`, `read` or `played`), `from`, `chat` |
| `presence` | Someone you [watch](api.md#subscribe-to-presence) comes online or goes offline | `from`, `available` |
| `group` | A group changes | `action`, `value`, `participants`; see [below](#groups) |
| `call` | Someone calls | `call_id`, `status` (`ringing`, `accepted`, `rejected` or `ended`), `video` while ringing, `reason`, `from`, `chat` |
| `connection` | A number connects or not | `status` (`connected`, `disconnected`, `logged_out` or `banned`), `reason` |

- Edits, deletions, reactions and votes that come from this number have `from_me`: `true`.
- There is no `read` for people who turned off read receipts. Receipts for your [status](dashboard.md#status) have the chat `status@broadcast`.
- After `disconnected`, Relix reconnects by itself. After `logged_out`, link the number again.
- Votes can only be read for polls that Relix still has [saved](dashboard.md#message-history).

```json
{"event": "receipt", "device_id": "628123456789", "message_ids": ["ABCD1234EFGH5678"], "status": "read", "from": "628111222333", "chat": "628111222333@s.whatsapp.net", "sender": "628111222333@s.whatsapp.net", "time": "2026-12-27T13:00:05Z"}
```

### Groups

| `action` | `value` |
|----------|---------|
| `joined` | This number was added; `value` is the group's name |
| `member_joined`, `member_left`, `promoted`, `demoted` | None; `participants` lists the phone numbers |
| `name`, `description`, `invite_link` | The new one |
| `locked`, `announce_only`, `join_approval` | `on` or `off` |
| `disappearing` | Seconds, `0` = off |
| `deleted` | None |

`from` is who changed it, if WhatsApp tells.

### Messages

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
| `message` | The text. For a location, contact or poll, its content as text |
| `media_type` | `image`, `audio`, `video`, `document`, `sticker`, `location`, `contact` or `poll` (missing for text) |
| `media_mime` | Media MIME type |
| `caption` | Media caption if present |
| `quoted_id` | `message_id` of the message this one replies to |
| `is_group` | `true` if the message is from a group |

Fields without a value are left out.
