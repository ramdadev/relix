# Integrations

## Chatwoot

Forward incoming WhatsApp messages to [Chatwoot](https://www.chatwoot.com/) so your support team can respond from the Chatwoot UI. When a message arrives, Relix:

1. Searches for an existing contact by phone number; creates one if not found.
2. Finds the most recent open conversation for that contact; creates one if none exists.
3. Posts the message as an incoming message to that conversation.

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

Leave `url` empty or remove the block to disable.

---

## n8n

Post incoming WhatsApp messages to an [n8n](https://n8n.io/) webhook in the WhatsApp Business API format expected by n8n's WhatsApp trigger node.

```yaml
n8n:
  webhook_url: https://your-n8n.com/webhook/abc123
  api_key: ""   # optional — sent as X-N8N-API-KEY header when non-empty
```

The payload sent to n8n:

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

Leave `webhook_url` empty or remove the block to disable.

---

## Custom Webhook Payload Template

Override the default webhook payload format with a [Go template](https://pkg.go.dev/text/template) to match any downstream system (Zapier, Make, custom APIs) without changing code.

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

Covers OpenAI, Groq, Mistral, Together, Fireworks, Ollama, LM Studio, and any other service that speaks `/v1/chat/completions`.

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

Each incoming text message triggers a goroutine that calls the configured backend and sends the reply back to the sender. Conversation history (up to `max_history` turns) is sent with every request and resets after `history_ttl` seconds of inactivity. Errors are logged and silently dropped — webhook delivery is not affected.
