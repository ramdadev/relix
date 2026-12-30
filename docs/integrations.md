# Integrations

## Chatwoot

Forward incoming WhatsApp messages to [Chatwoot](https://www.chatwoot.com/) so your support team sees them there. Answers written in Chatwoot are **not** sent to WhatsApp yet; use the [inbox](dashboard.md) or your phone to reply. Only text messages are forwarded. When one arrives, Relix:

1. Searches for an existing contact by phone number; creates one if not found.
2. Finds the most recent open conversation for that contact; creates one if none exists.
3. Posts the message as an incoming message to that conversation.

Set it up under **Automation → Integrations** in the dashboard, or [through the API](api.md#integrations):

| Field | Description |
|-------|-------------|
| Chatwoot address | Base URL of your Chatwoot instance |
| API token | Agent bot API token (from Chatwoot Settings → Agent Bots) |
| Account ID | Your Chatwoot account ID (visible in the URL) |
| Inbox ID | The inbox to use for new conversations |

**Turn off** also deletes the saved token.

---

## n8n

Post incoming WhatsApp messages to an [n8n](https://n8n.io/) webhook in the WhatsApp Business API format expected by n8n's WhatsApp trigger node.

Enter the webhook URL under **Automation → Integrations** in the dashboard, or [through the API](api.md#integrations). The API key is optional and sent as the `X-N8N-API-KEY` header.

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

---

## Custom Webhook Payload Template

Override the default webhook payload format with a [Go template](https://pkg.go.dev/text/template) to match any downstream system (Zapier, Make, custom APIs) without changing code.

Enter it under **Automation → Integrations → Webhook → Custom format**. **Start with an example** fills in a format to change. Click tags, such as **Message text**, to build the format, or write it yourself and click a tag to put that value at the cursor. The preview below shows the result with example data for each event. Relix refuses a template that doesn't work.

```
{
  "type": "whatsapp_message",
  "from": {{json .From}},
  "text": {{json .Message}},
  "timestamp": "{{.Time.Unix}}"
}
```

`json` writes a value as JSON, including the quotes around text and the escapes inside it, so don't add quotes yourself. It works with all fields. `{{.From}}` alone writes the bare value.

**Available template fields:**

| Field | Type | Description |
|-------|------|-------------|
| `.Event` | string | [Event type](webhooks.md#events) |
| `.MessageID` | string | Unique message ID |
| `.DeviceID` | string | Receiving WhatsApp number |
| `.From` | string | Sender's phone number |
| `.Chat` | string | Full JID of the chat; the group for group messages |
| `.Sender` | string | Full JID of the sender |
| `.PushName` | string | Sender's display name |
| `.Message` | string | Text content |
| `.MediaType` | string | `image`, `audio`, `video`, `document`, `sticker`, `location`, `contact`, `poll`, or empty |
| `.MediaMime` | string | MIME type of media |
| `.Caption` | string | Media caption |
| `.IsGroup` | bool | `true` for group messages |
| `.Time` | time.Time | Time of the event |
| `.QuotedID`, `.FromMe`, `.Reaction`, `.Options`, `.MessageIDs`, `.Status`, `.Action`, `.Value`, `.Participants`, `.CallID`, `.Video`, `.Reason`, `.Available` | | As in [the other events](webhooks.md#events) |

One template formats all events. To treat them differently, start with `{{if eq .Event "message"}}`.

Leave it empty to use the standard JSON.

---

## AI Auto-Reply

Relix can answer incoming text messages with Claude or any OpenAI-compatible service. Messages are sent to the provider you choose, under your own account.

### In the dashboard

Open **Automation → AI auto-reply**, choose a provider, enter an API key and a model, and describe how the AI should answer. Write a few messages under **Try it** first: that uses the settings on the page, saved or not, and sends nothing to WhatsApp. Then choose **Save and turn on**.

- Changes apply from the next message, without a restart.
- Under **Numbers** you choose which numbers answer. New numbers start switched on.
- If a message gets no reply because of an error, the reason is shown under **Status**.
- The settings are stored in the Relix database. You can also change them through [`PUT /api/ai`](api.md#ai-auto-reply).
- The API key is stored unencrypted in the database, so protect that file as you would `relix.yaml`. The API never returns it. Changing the provider or its address clears the saved key, so it can't end up at another service.

### Skills and instructions per chat

What the AI knows comes from three places, and a reply can use all of them:

| Where | Applies to | Good for |
|-------|------------|----------|
| **Instructions** in the settings | Every chat | Who the AI speaks for, tone, language |
| **Skills** on the same page | All chats, or only chats that choose them | A price list, opening hours, how returns work |
| **The robot button** in an open chat | That contact or group | "This is a reseller, give the reseller price" |

The robot button also sets whether the AI answers there. **Always** makes it answer in one group while groups are off in the settings, and **Never** keeps it out of a chat. Neither turns the AI on when it is off, or off for that number.

- If instructions for a chat contradict the general ones, the AI is told to follow those for the chat.
- **The AI may repeat anything you write here**, so leave out secrets and what that person shouldn't know.
- All of it is sent to your provider with every reply, so long skills make each reply cost more. Use long ones only in the chats that need them.
- Skills and instructions for chats are stored [encrypted](configuration.md#encryption). Removing a number deletes the instructions for its chats; skills stay.

They can also be set [through the API](api.md#skills).

### All settings

These are the names in the [API](api.md#ai-auto-reply). The dashboard has all of them, except that `headers` can only be changed through the API.

| Field | Description |
|-------|-------------|
| `skip_groups` | Don't reply in group chats (default: `true`) |
| `max_tokens` | Token limit per reply (default: `4096` for Claude, whose thinking counts towards it, otherwise `1024`) |
| `max_history` | Messages the AI sees of each chat, including its own; in groups, per person (default: `20`) |
| `history_ttl` | Seconds without a message before a conversation starts fresh (default: `3600` = 1 hour) |
| `reply_delay` | Seconds to wait before a reply, up to 300. The actual wait is random, up to twice as long (default: `3`, `0` = no wait) |
| `base_url` | Address of the service (`openai` provider only) |
| `headers` | Extra HTTP headers sent with every AI request |

### How it behaves

- The AI waits 3 to 6 seconds before it replies, unless you change that. Messages someone sends in the meantime get one reply together. This makes for calmer conversations and fewer messages, but **it doesn't rule out a ban**: WhatsApp can restrict any number that uses an unofficial client.
- Only text messages get a reply. Status updates and channels never do.
- In a group, the reply goes to the group. Every text message there gets one, so leave groups off unless you want that, or choose [single groups](#skills-and-instructions-per-chat).
- In a private chat, the AI continues from the [saved messages](dashboard.md#message-history), also after a restart. That includes what you wrote yourself from the phone, the dashboard or the API, so it knows what a person already answered. Those messages are sent to your AI provider.
- In a group, it remembers only its own exchange with each person, until the server restarts.
- A failed reply is logged and not retried. Webhooks are not affected.
