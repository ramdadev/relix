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
| `.Chat` | string | Full JID of the chat; the group for group messages |
| `.Sender` | string | Full JID of the sender |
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

Relix can answer incoming text messages with Claude or any OpenAI-compatible service. Messages are sent to the provider you choose, under your own account.

### In the dashboard

Open **Automation → AI auto-reply**, choose a provider, enter an API key and a model, and describe how the AI should answer. Write a few messages under **Try it** first: that uses the settings on the page, saved or not, and sends nothing to WhatsApp. Then choose **Save and turn on**.

- Changes apply from the next message, without a restart.
- Under **Numbers** you choose which numbers answer. New numbers start switched on.
- If a message gets no reply because of an error, the reason is shown under **Status**.
- Settings saved here, or through [`PUT /api/ai`](api.md#ai-auto-reply), are stored in the Relix database and replace the whole `ai_reply` block below. **Use relix.yaml again** deletes them.
- The API key is stored unencrypted in the database, so protect that file as you would `relix.yaml`. The API never returns it. Changing the provider or its address clears the saved key, so it can't end up at another service.

### In `relix.yaml`

Claude:

```yaml
ai_reply:
  provider: anthropic
  api_key: sk-ant-...
  model: claude-haiku-5-5
  system_prompt: "Reply concisely and helpfully."
  skip_groups: true
```

OpenAI, Groq, Mistral, Together, Fireworks, Ollama, LM Studio, and any other service that speaks `/v1/chat/completions`:

```yaml
ai_reply:
  provider: openai
  api_key: sk-...
  model: gpt-4o-mini
  base_url: https://api.groq.com/openai/v1   # omit to use OpenAI default
  system_prompt: "Reply concisely and helpfully."
  skip_groups: true
  headers:                        # optional: extra headers for any provider
    X-Custom-Header: "value"
```

| Field | Description |
|-------|-------------|
| `skip_groups` | Don't reply in group chats (default: `false`) |
| `max_tokens` | Token limit per reply (default: `4096` for Claude, whose thinking counts towards it, otherwise `1024`) |
| `max_history` | Messages the AI sees of each chat, including its own; in groups, per person (default: `20`) |
| `history_ttl` | Seconds without a message before a conversation starts fresh (default: `3600` = 1 hour) |
| `base_url` | Address of the service (`openai` provider only) |
| `headers` | Extra HTTP headers sent with every AI request |

### How it behaves

- Only text messages get a reply. Status updates and channels never do.
- In a group, the reply goes to the group. Every text message there gets one, so leave groups off unless you want that.
- In a private chat, the AI continues from the [saved messages](dashboard.md#message-history), also after a restart. That includes what you wrote yourself from the phone, the dashboard or the API, so it knows what a person already answered. Those messages are sent to your AI provider.
- In a group, it remembers only its own exchange with each person, until the server restarts.
- A failed reply is logged and not retried. Webhooks are not affected.
