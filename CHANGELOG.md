# Changelog

The notes under a version become its GitHub release.

## v1.2.0

### Highlights

- **Chats are saved.** The inbox is still there after a restart, and includes what you send from the phone, through the API and with the AI. See [Message history](https://github.com/ramdadev/relix/blob/main/docs/dashboard.md#message-history).
- **History from the phone.** Linking a number brings in its recent chats, and **Load older messages** asks the phone for more.
- **You decide how long messages are kept:** 30 days by default, any number of days, forever, or not at all.
- **Stored messages are encrypted**, and so are scheduled and queued ones. See [Encryption](https://github.com/ramdadev/relix/blob/main/docs/configuration.md#encryption).
- **The AI continues conversations after a restart**, and sees what you answered yourself.

### Also new

- API endpoints to list chats, read messages and fetch older ones, and WebSocket events for them. See [Message History](https://github.com/ramdadev/relix/blob/main/docs/api.md#message-history).
- Stickers, locations, contacts and polls show up in the inbox.
- Forwarding and downloading also work for messages you sent, and no longer only for the last 200.

### Changed

- The inbox no longer lists status updates and channel posts. Webhooks and WebSocket events still deliver them.

### Before you upgrade

- **Messages are now stored in the Relix database.** If you don't want that, turn it off with the clock button in the inbox.
- **Back up the new `relix.key`**, but not together with the database. It is made on the first start, and stored messages can't be read without it.
- Back up the database first if you may want to go back. An older version would send messages that are still scheduled or queued in encrypted form.
- API keys for a single number can read the chats of that number.
- To get the existing chats of a number you linked before, and for **Load older messages** to work, remove it and link it again. Removing it also deletes its label and webhook URL.

### Install

Download the archive for your system below, unpack it and start Relix:

```bash
tar -xzf relix_linux_amd64.tar.gz
./relix serve
```

Then open `http://localhost:8080`. `amd64` is for Intel and AMD, `arm64` for ARM and Apple silicon. `checksums.txt` holds the SHA-256 checksums.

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
