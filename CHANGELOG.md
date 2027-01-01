# Changelog

The notes under a version become its GitHub release.

## Unreleased

- **Stickers in the inbox:** a button next to the emoji shows the favorite stickers of your phone and the ones you used last. A click sends one. Also in the API.
- **Message info:** the menu of a message you sent shows when it was delivered and read. In a group it lists this for every member. Also in the API and as the MCP tool `get_message_info`. This works for messages sent from this version on.
- **Animated stickers** sent from Relix now tell WhatsApp that they move and how large they are.
- **Skin tones** in the emoji picker only show where there are emoji that have them.

## v1.6.7

- **Delete a whole chat** with the ⋮ menu in the inbox. It is removed from Relix and from your own WhatsApp; the other person keeps their messages. Also in the API and as the MCP tool `delete_chat`.
- **Members of a group are shown by name,** with their number and labels, instead of only the number.
- **People have the same name everywhere:** the one you gave them in Relix, else the one in the phone's address book, else the one they chose themselves. Before, messages in groups always showed the last one. This also works for messages you already have.
- **The chat with your own number** shows your name with "(you)" instead of only the number, and its messages have blue ticks, as on the phone.
- The bar at the top no longer has an icon next to the name of the page.

## v1.6.6

- **Writing quickly in the inbox:** the box is empty as soon as you send, so the next message no longer gets added to the previous one. You can send several in a row; they go out in order. If one fails, its text comes back.

## v1.6.5

- **Ticks in groups** now go further than one: two grey ticks when everyone received your message, and blue when everyone read it, as on WhatsApp. This works for messages sent from this version on.

## v1.6.4

- The blue ticks of read messages no longer have a white box around them.

## v1.6.3

- **Messages from while Relix was off now arrive.** WhatsApp keeps them, but sends more than the first few only when asked, batch by batch. Relix now asks, as WhatsApp Web does.
- **Messages that can't be read** are now also asked for from your phone, instead of only from the sender. Before, they could stay missing from the inbox without a trace.
- **The AI doesn't answer messages older than 15 minutes,** so it won't reply to everything at once after Relix was off. Webhooks and n8n still get them.
- **A number that can't connect when Relix starts keeps trying,** for example when the network isn't up yet. Before, it stayed offline until the next restart.
- Relix finishes storing the messages it is receiving before it stops.
- The log shows how many updates WhatsApp had waiting after a restart, which messages couldn't be read, and why a number can't connect.

## v1.6.2

- **Click a photo in the inbox to see it large,** with its text and a button to download it.
- **Tagged people are shown by name** in the inbox, instead of a long number such as `@190000000000001`. This also works for messages you already have, and in Chatwoot for new ones. In the API the text stays as it was, with the names in the new field `mentions`.

## v1.6.1

- **Profile photos in the inbox,** for people and groups, also on the overview and in the search. People without a photo, or who hide it from your number, get an icon instead of the initials used before.
- In the API, `GET /api/devices/{id}/user/avatar` accepts `preview=true` for the small photo, and answers with an empty `url` instead of an error when someone hides their photo.

## v1.6.0

### Highlights

- **Send everything from the inbox:** photos, videos, documents, voice messages, stickers, locations, contacts, polls and mentions, without going to the Send message page. See [Writing in the inbox](https://github.com/ramdadev/relix/blob/main/docs/dashboard.md#writing-in-the-inbox).
- **Drag and drop files** onto a chat, or paste them. Several at a time work too.
- **An emoji button** with all emoji, search in English and Indonesian, and skin tones.
- **Drafts:** what you write stays with its chat when you open another one.

### Also new

- Replies work with every type of message. In the API, `quoted_id` and `quoted_sender` are accepted by all of `/send`, except buttons. See [API](https://github.com/ramdadev/relix/blob/main/docs/api.md#send-text).

## v1.5.2

### Highlights

- **Ticks in the inbox:** your messages show whether they were sent, delivered or read, in private chats. See [Ticks](https://github.com/ramdadev/relix/blob/main/docs/dashboard.md#ticks). Also in the [API](https://github.com/ramdadev/relix/blob/main/docs/api.md#read-a-chat) as `status`.
- **Links can be clicked**, and show the preview that the sender's app sent along, also in messages you already have.
- **Links you send get a preview** with the title, description and picture of the page. Relix opens the page for that; turn it off under Integrations if you send links that work only once. See [Links](https://github.com/ramdadev/relix/blob/main/docs/dashboard.md#links).
- **Check for updates** on the Server health page looks for a new version right away, instead of once a day.

### Changed

- The phone lists newly linked numbers as **Relix** under Linked devices, instead of "whatsmeow". Numbers you already linked keep the old name until you link them again; nothing else depends on it.

## v1.5.1

### Highlights

- **A sound for new messages** while the dashboard is open. It stays quiet for the chat you are reading and for chats that are archived or muted on WhatsApp. Turn it off in the account menu. See [Sound](https://github.com/ramdadev/relix/blob/main/docs/dashboard.md#sound).

### Also new

- `GET /api/devices/{id}/chats` has `muted`, and the `chat` event on the WebSocket has `new`. See [API](https://github.com/ramdadev/relix/blob/main/docs/api.md#websocket-events).

## v1.5.0

### Highlights

- **Repeating messages:** send a text every day, on chosen weekdays or once a month, until a date or a number of messages. Pause, edit or skip one, and see what happened each time. See [Repeating messages](https://github.com/ramdadev/relix/blob/main/docs/dashboard.md#repeating-messages). Also in the [API](https://github.com/ramdadev/relix/blob/main/docs/api.md#repeating-messages) and as MCP tools.
- **Update from the dashboard:** Relix looks for a new release once a day and tells you in the menu. **Update now** on the Server health page downloads it, checks it and restarts; if it can't start, Relix goes back to the version before. The check can be turned off, and nothing is installed without your click. See [New versions](https://github.com/ramdadev/relix/blob/main/docs/dashboard.md#new-versions). Also in the [API](https://github.com/ramdadev/relix/blob/main/docs/api.md#new-versions).
- **Pin and archive chats** in the inbox. It works both ways: what you pin or archive on the phone shows in Relix, and the other way round. See [Pinned and archived chats](https://github.com/ramdadev/relix/blob/main/docs/dashboard.md#pinned-and-archived-chats). Also in the [API](https://github.com/ramdadev/relix/blob/main/docs/api.md#change-a-chat) and in the MCP tools `list_chats` and `update_chat`.

### Changed

- Server health also counts scheduled messages that failed or were missed in the last 24 hours, as `scheduled_failed` in the API.
- Removing a number cancels its scheduled messages.
- Labels in the inbox list are next to the name, so every chat has the same height. A chat with more labels shows the first one and how many others there are.

### Fixed

- A scheduled message that is due while the number is offline waits up to 24 hours for it, instead of failing at once.
- A scheduled message is no longer sent twice when Relix stops at the moment it sends it.
- A scheduled message that failed shows the reason.
- Long options no longer stick out of their list, such as under Profile & privacy in Indonesian.

## v1.4.0

### Highlights

- **Broadcasts run on the server.** You can close the page, pause, resume or cancel them, and they go on after a restart. See [Broadcasts](https://github.com/ramdadev/relix/blob/main/docs/dashboard.md#broadcasts).
- **Personal messages:** take the recipients from a CSV file and use its columns in the text, such as `Hi {name}`, with a preview for each person. A photo, video or document can go along.
- **A report per person:** sent, delivered, read, failed with the reason, or not on WhatsApp. It can be downloaded as CSV.
- **A careful pace:** random pauses, a daily limit and sending hours. Relix skips numbers without WhatsApp and pauses after 5 failures in a row.
- **Server health:** a new page shows whether the database, numbers, webhook, Chatwoot, n8n and AI work, with the last error of each. Also in the [API](https://github.com/ramdadev/relix/blob/main/docs/api.md#health-check).
- **Profile photos** of your numbers on the Devices, Overview and Server health pages and in the number switcher.
- **When a number was added** is shown on the Devices page, also for numbers you already have, and as `linked_at` in the API.
- Broadcasts are also in the [API](https://github.com/ramdadev/relix/blob/main/docs/api.md#broadcasts) and as the MCP tools `list_broadcasts`, `get_broadcast` and `change_broadcast`.

### Changed

- `/health` answers with the status `503` when the database doesn't work, instead of always `ok`.
- The MCP tool `send_to_many` starts a broadcast instead of waiting until everything is sent. `min_delay` and `max_delay`, in seconds, replace `delay_ms`.
- The overview shows the messages sent and received today, also from the phone, instead of since the last restart. Also in the [API](https://github.com/ramdadev/relix/blob/main/docs/api.md#count-messages) as `GET /api/stats`.

### Fixed

- Recent messages on the overview show the names of groups.
- The metric `relix_messages_sent_total` left out answers from the AI, videos, stickers, locations, contacts and polls.

## v1.3.0

### Highlights

- **Answer WhatsApp from Chatwoot:** what agents write goes to WhatsApp, with files, and they see when it was read or why it failed. Media, groups and messages from the phone now appear in Chatwoot too, and the AI stops in a chat once an agent answers there. See [Chatwoot](https://github.com/ramdadev/relix/blob/main/docs/integrations.md#chatwoot).
- **The dashboard speaks Indonesian.** It follows the language of your browser, and you can change it in the account menu or on the sign-in page. See [Language](https://github.com/ramdadev/relix/blob/main/docs/dashboard.md#language).
- **Contacts:** the Contacts page lists the people in the phone's address book, and lets you add your own in Relix with an encrypted name. Pick them, also by label, when you send a message or a broadcast. Available in the [API](https://github.com/ramdadev/relix/blob/main/docs/api.md#list-contacts) and as the MCP tool `list_contacts`. See [Contacts](https://github.com/ramdadev/relix/blob/main/docs/dashboard.md#contacts).
- **Video and voice statuses**, with a recorder for your voice, and a choice of who can see each status: everyone, only some contacts, or everyone except some.
- **See and delete your statuses:** the Status page lists what the number posted in the last 24 hours, also from the phone. Files can be uploaded from your computer instead of only linked. Also in the [API](https://github.com/ramdadev/relix/blob/main/docs/api.md#list-your-statuses) and as MCP tools.
- **More webhook events:** sent messages, delivered and read receipts, edits, deletions, reactions, poll votes, group changes, calls, and numbers that disconnect or are logged out. They are off until you choose them under **Integrations**. The WebSocket sends all of them. See [Events](https://github.com/ramdadev/relix/blob/main/docs/webhooks.md#events).

### Also new

- **Custom webhook formats are easier:** click tags to insert values, start from an example, and see a preview for each event while you type. The new template function `json` takes care of quotes and escapes.
- **Quick search:** press Ctrl K (⌘ K on a Mac) to jump to a page, a chat or a number.
- The webhook's signing secret can be generated with one click.
- The top bar shows where you are, and keeps language, theme and password in one menu.
- The Relix logo shows while a page opens.
- Dates and numbers in the dashboard follow the chosen language.

### Fixed

- Votes on polls that Relix sends can be read. Before, those polls lacked the key that votes are encrypted with.

### Changed

- **If you already use Chatwoot,** check two things under **Integrations**: the token has to be the access token of a user, because Chatwoot refuses those of agent bots, and the new **Address for answers** has to be entered in the Chatwoot inbox, which has to be of the type API. Group messages now go to a conversation of the group instead of the sender's.
- An empty `webhook.events` list now means `message` and `presence`, instead of all events.
- The `message` event now also covers stickers, locations, contacts, polls and button replies, and has `quoted_id` for replies.
- Webhook servers that don't answer within 30 seconds count as failed.
- Buttons are marked as experimental on the Send message page, because WhatsApp often hides them.

## v1.2.0

### Highlights

- **Chats are saved.** The inbox is still there after a restart, and includes what you send from the phone, through the API and with the AI. See [Message history](https://github.com/ramdadev/relix/blob/main/docs/dashboard.md#message-history).
- **History from the phone.** Linking a number brings in its recent chats, and **Load older messages** asks the phone for more.
- **You decide how long messages are kept:** 30 days by default, any number of days, forever, or not at all.
- **Stored messages are encrypted**, and so are scheduled and queued ones. See [Encryption](https://github.com/ramdadev/relix/blob/main/docs/configuration.md#encryption).
- **The AI continues conversations after a restart**, and sees what you answered yourself.
- **The API always needs a key**, also before you choose a master password. If you don't set one, Relix makes one. See [Authentication](https://github.com/ramdadev/relix/blob/main/docs/configuration.md#authentication).
- **`relix.yaml` only holds what Relix needs to start.** Webhooks, Chatwoot, n8n and AI replies are set in the dashboard and apply without a restart. Relix moves your old values by itself. See [Configuration](https://github.com/ramdadev/relix/blob/main/docs/configuration.md).

### Also new

- **AI skills and instructions per chat:** teach the AI something for all chats, or only for certain contacts and groups, and choose where it answers. See [Skills](https://github.com/ramdadev/relix/blob/main/docs/integrations.md#skills-and-instructions-per-chat).
- **A complete MCP server:** 65 tools instead of 7, so AI apps can read chats, open photos, send, schedule and manage groups. It works with keys for one number, can be read-only, and supports the newest protocol version. See [MCP](https://github.com/ramdadev/relix/blob/main/docs/mcp.md).
- **Name and label chats** in the inbox, and filter by label. Only Relix shows them. See [Chat names and labels](https://github.com/ramdadev/relix/blob/main/docs/dashboard.md#chat-names-and-labels).
- **Change the webhook URL of a number** at any time, in the dashboard or through the [API](https://github.com/ramdadev/relix/blob/main/docs/api.md#change-the-webhook-url). Before, you had to link the number again.
- API endpoints to list chats, read messages and fetch older ones, and WebSocket events for them. See [Message History](https://github.com/ramdadev/relix/blob/main/docs/api.md#message-history).
- The AI waits a few seconds before it replies, and answers several messages in a row with one reply. See [AI Auto-Reply](https://github.com/ramdadev/relix/blob/main/docs/integrations.md#ai-auto-reply).
- Stickers, locations, contacts and polls show up in the inbox.
- The inbox looks more like a chat app: bubbles have a tail, and each shows its own time.
- Forwarding and downloading also work for messages you sent, and no longer only for the last 200.

### Fixed

- Unpinning a message now sends the request the way WhatsApp expects it. Before, it stayed pinned on the phone.
- The MCP setup for Claude Desktop in the docs could not work. The new one uses `mcp-remote`.

### Changed

- Numbers without a webhook URL of their own follow the one under **Integrations** when you change it. Before, they kept the one from when they were linked.
- `webhook_url`, `webhook_secret`, `webhook_events`, `webhook_template`, `chatwoot`, `n8n` and `ai_reply` in `relix.yaml` are only read until they have been moved to the dashboard. The same goes for `--webhook-url`, which will be removed.
- `GET /api/ai` no longer has `source` and `has_config`, and `DELETE /api/ai` deletes the settings instead of going back to `relix.yaml`.
- A webhook URL has to start with `http://` or `https://`.
- Setting the master password always asks for the API key, so nobody else can claim a new server.
- `/metrics` needs the global API key, because it names your numbers.
- API keys are also accepted as `Authorization: Bearer <key>`.
- Relix no longer starts if `relix.yaml` can't be read. Before, it ignored the file without saying so.
- The MCP tool `create_group` now calls the name of the group `name`, and `get_group_info` takes `group_jid`. The old arguments still work.
- The inbox no longer lists status updates and channel posts. Webhooks and WebSocket events still deliver them.

### Before you upgrade

- **If you ran Relix without an `api_key`,** the first start makes one and keeps it in `relix-api.key`, next to the database. Give it to the apps that call the API without a key. Your master password and the keys per number keep working.
- **Check Integrations and AI auto-reply in the dashboard** after the first start, then remove the settings that the log names from `relix.yaml`. Changing them there no longer does anything.
- **If your `api_key` is still `your-secret-key`** from the example file, Relix won't start until you change or remove it.
- **If Prometheus reads `/metrics`,** give it the key. See [Prometheus Metrics](https://github.com/ramdadev/relix/blob/main/docs/api.md#prometheus-metrics).
- **Messages are now stored in the Relix database.** If you don't want that, turn it off with the clock button in the inbox.
- **Back up the new `relix.key`**, but not together with the database. It is made on the first start, and stored messages can't be read without it.
- Back up the database first if you may want to go back. An older version would send messages that are still scheduled or queued in encrypted form.
- API keys for a single number can read the chats of that number.
- To get the existing chats of a number you linked before, and for **Load older messages** to work, remove it and link it again. Removing it also deletes its label, its webhook URL and the names, labels and AI instructions of its chats.

### Install

Download the archive for your system below, unpack it and start Relix:

```bash
tar -xzf relix_linux_amd64.tar.gz
./relix serve
```

Then open `http://localhost:8080` and enter the API key that the first start shows and keeps in `relix-api.key`. `amd64` is for Intel and AMD, `arm64` for ARM and Apple silicon. `checksums.txt` holds the SHA-256 checksums.

## v1.1.0

### Highlights

- **Web dashboard**, built into the binary: link numbers, chat, send, broadcast, and manage groups, channels, contacts and settings in the browser. You choose a master password the first time you open it. See [Dashboard](https://github.com/ramdadev/relix/blob/main/docs/dashboard.md).
- **AI auto-reply** with Claude or any OpenAI-compatible service, set up and tested in the dashboard, and switchable per number.
- **API playground** in the dashboard, plus an OpenAPI 3.1 spec at `/openapi.json` and Swagger UI at `/docs`.
- **Prebuilt binaries** for Linux and macOS, with the dashboard included.

### Also new

- **Messages:** video, stickers, locations, contacts, polls, mentions, forwards, buttons (experimental), status updates, blasts, scheduled messages, and a queue that retries
- **Message actions:** react, edit, revoke, star, pin, download media, typing indicator
- **Groups, channels and profile:** group management, following channels, profile photo and About text, blocklist, privacy settings
- **Numbers:** linking by pairing code, labels, and a proxy and API keys for each number
- **Integrations:** Chatwoot, n8n, an MCP server for AI agents, custom webhook templates
- **Operations:** WebSocket events, Prometheus metrics, PostgreSQL, signed webhooks, webhook event filter, IP allowlist

### Before you upgrade

- Back up your database first (`relix.db` by default).
- Open the dashboard and choose the master password right after upgrading, because whoever opens it first gets to choose it.
- **Setting the password locks the API**, also if you ran it without an `api_key`. Set an `api_key`, or create a key per number, so your integrations keep working. See [Authentication](https://github.com/ramdadev/relix/blob/main/docs/configuration.md#authentication).

### Install

Download the archive for your system below, unpack it and start Relix:

```bash
tar -xzf relix_linux_amd64.tar.gz
./relix serve
```

Then open `http://localhost:8080`. `amd64` is for Intel and AMD, `arm64` for ARM and Apple silicon. `checksums.txt` holds the SHA-256 checksums.
