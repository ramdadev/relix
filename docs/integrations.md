# Integrations

## Chatwoot

Let your support team answer WhatsApp from a [Chatwoot](https://www.chatwoot.com/) inbox. Messages and files go both ways:

- What people send to your numbers appears in Chatwoot, and so does what you send from the phone, the dashboard, the API or the AI.
- What agents answer in Chatwoot goes to WhatsApp, with files. Agents see when it was delivered and read, and **an answer that couldn't be sent is marked as failed**, with the reason. They can send it again from there.
- Replies to a certain message show which one, on both sides.
- Each group gets a conversation of its own, with the sender's name above each message. You can leave groups out.

### Set it up

1. In Chatwoot, go to **Settings → Inboxes → Add Inbox** and choose **API**. Leave the webhook URL empty for now, and add the agents who will answer.
2. In Relix, open **Automation → Integrations** and fill in:

   | Field | Description |
   |-------|-------------|
   | Chatwoot address | Where you open Chatwoot, for example `https://chatwoot.example.com` |
   | Access token | At the bottom of **Profile Settings** in Chatwoot, of a user who can open the inbox. The token of an agent bot doesn't work |
   | Account ID, Inbox ID | Both are in the address of the inbox settings: `/app/accounts/1/settings/inboxes/2` |

   Relix checks them when you save.
3. Copy the **Address for answers** that appears, and enter it as the **Webhook URL** in the settings of the Chatwoot inbox. If Chatwoot can't open the address you use for Relix, for example `localhost`, replace the start with one it can.

Send your number a message from another phone, and answer it in Chatwoot.

**The address for answers is a secret**, like an API key: anyone who has it can send messages from your numbers. Use HTTPS when Chatwoot and Relix talk over the internet. **Turn off** deletes the token and makes the address invalid, so you get a new one when you turn it on again.

### The AI and your agents

If the [AI auto-reply](#ai-auto-reply) is on, it stops in a chat as soon as an agent answers there, and starts again when the conversation is resolved in Chatwoot. Answers from the phone or the dashboard don't stop it. Switch off **Pause the AI when an agent answers** if you want both.

### How it behaves

- Messages that you send from Relix, such as a broadcast, only appear in conversations that already exist, so a broadcast to 500 people doesn't open 500 conversations. Messages from the phone do start one.
- When a conversation was resolved, the next message from that person starts a new one, or reopens the last if the Chatwoot inbox is set to a single conversation.
- An agent can also start a chat from Chatwoot, if exactly one number is linked to Relix. With several, start it on WhatsApp, so Relix knows which number to use.
- Several numbers can share an inbox. Each has its own conversation with a person.
- If Chatwoot can't be reached, Relix tries each message again for about 6 minutes. **Messages that wait are lost when Relix restarts.** They stay in Relix's own [inbox](dashboard.md).
- Chatwoot doesn't accept every kind of file, and none over 40 MB unless you change that. The conversation then says that there is a file to open on the phone. View-once photos are never copied.
- Photos (JPEG, PNG), videos (MP4) and audio (MP3, M4A, AAC, OGG) from agents show up as such on WhatsApp. Other files arrive as documents.
- Not copied: status updates, reactions, edits, deletions, and messages from before you turned it on.
- Messages from the phone and from Relix appear in Chatwoot under the name of the user whose token you entered.

### If answers don't arrive

- The integrations page shows when Chatwoot last reported something. If it never did, check the webhook URL of the inbox, and whether the Chatwoot server can open it.
- **Chatwoot 4 refuses to call private addresses**, such as `192.168.1.5` or `localhost`. If both run on your own network, set `SAFE_FETCH_ALLOW_PRIVATE_NETWORK=true` in the environment of Chatwoot.
- With an [IP allowlist](configuration.md#ip-allowlist), add the address of the Chatwoot server.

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
- The AI doesn't answer messages older than 15 minutes, for example from while Relix was off.
- In a private chat, the AI continues from the [saved messages](dashboard.md#message-history), also after a restart. That includes what you wrote yourself from the phone, the dashboard or the API, so it knows what a person already answered. Those messages are sent to your AI provider.
- In a group, it remembers only its own exchange with each person, until the server restarts.
- A failed reply is logged and not retried. Webhooks are not affected.
