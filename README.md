# Relix

Relix is a self-hosted WhatsApp gateway built on top of [whatsmeow](https://github.com/tulir/whatsmeow). It provides a simple HTTP API for sending messages, receiving incoming messages via webhook, and managing multiple WhatsApp numbers in a single instance.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/dashboard-overview-dark.png">
  <img src="docs/images/dashboard-overview-light.png" alt="Relix dashboard: numbers online, message counters, quick actions and recent messages">
</picture>

<table>
  <tr>
    <th width="33%">Inbox</th>
    <th width="33%">AI auto-reply</th>
    <th width="33%">API playground</th>
  </tr>
  <tr>
    <td><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/dashboard-inbox-dark.png">
  <img src="docs/images/dashboard-inbox-light.png" alt="Inbox with a list of conversations and an open chat">
</picture></td>
    <td><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/dashboard-ai-dark.png">
  <img src="docs/images/dashboard-ai-light.png" alt="AI auto-reply settings with a test conversation">
</picture></td>
    <td><picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/images/dashboard-playground-dark.png">
  <img src="docs/images/dashboard-playground-light.png" alt="API playground showing a request and its response">
</picture></td>
  </tr>
</table>

The [dashboard](docs/dashboard.md) follows your system's light or dark mode. The screenshots use sample data.

---

## Features

- **Web dashboard** — manage numbers, chats, groups and settings in the browser; built into the binary
- **English and Indonesian** — the dashboard follows your browser's language, or the one you choose
- **Master password** — chosen the first time you open the dashboard, then asked for at every sign-in
- **Multi-device** — manage multiple WhatsApp numbers from one instance, each with its own label
- **Send text** — plain messages or as a reply to a specific message
- **Send media** — generic endpoint (auto-detects MIME type) or explicit `/send/image`, `/send/video`, `/send/audio`, `/send/document` endpoints
- **Voice note** — send audio as a push-to-talk voice note with `ptt: true`
- **Send sticker, location, contact, poll** — full message type support
- **Typing indicator** — set composing / paused presence
- **Mark as read, revoke, react, edit, star, pin** — full message action support
- **Download media** — download media from received messages via the API
- **Check phone numbers** — verify if a number is registered on WhatsApp
- **Incoming webhook** — received messages forwarded to a configured URL with automatic retry
- **Per-device webhook** — each number can have its own webhook URL, changeable at any time
- **Message history** — chats are saved encrypted for 30 days (configurable), including what you send from the phone, and older ones can be fetched from the phone
- **Everything from the inbox** — drop or paste files, record voice messages, pick emoji and the favorite stickers of your phone, send polls and locations, and keep a draft per chat
- **Chat names and labels** — give chats your own name and coloured labels, and filter the inbox by them
- **Pin, archive and delete chats** — the same in the inbox and on the phone, whichever you change
- **Ticks and link previews** — see what was delivered and read, when, and by whom in a group, and show links with their title and picture
- **Contacts** — search the contacts of the linked phone, add your own in Relix, and pick them as recipients
- **WebSocket events** — all webhook events and saved messages in real time
- **Server health** — a page and API that show whether the database, numbers, webhook and other services work, and `/health` for uptime monitors
- **Updates from the dashboard** — it tells you when a newer release exists and installs it with one click; never without asking
- **Prometheus metrics** — `messages_sent`, `messages_received`, `webhook_deliveries`, `devices_connected`
- **Group management** — create, update, join, leave, rename, describe, icon, settings, invite link
- **User operations** — profile picture, About text, blocklist, block/unblock, privacy settings, presence subscribe
- **Privacy settings** — control last seen, profile, status, online, read receipts, group add, call add, messages
- **Pairing code login** — link a device without scanning a QR code
- **Broadcasts** — send a personal message to a list or CSV file in the background, with random pauses, a daily limit, sending hours and a report of who got and read it
- **Status / Story** — post text, photo, video or voice WhatsApp Status, choose who can see it, see the ones you posted, and delete them
- **Scheduled messages** — schedule a message for later, or repeat one daily, on chosen weekdays or monthly
- **Message queue** — persistent retry with exponential backoff; keeps messages safe if a device goes offline
- **Webhook HMAC signing** — payloads signed with HMAC-SHA256 (`X-Relix-Signature`)
- **Newsletter management** — list, follow/unfollow, mute WhatsApp newsletters
- **Per-device proxy** — route each number through its own HTTP or SOCKS5 proxy
- **Mention, forward** — @mention participants or forward messages
- **Buttons message** — interactive messages with clickable buttons (experimental)
- **AI auto-reply** — auto-answer incoming messages via Anthropic Claude or any OpenAI-compatible API, set up and tested in the dashboard
- **AI skills** — teach the AI prices, rules and more, for all chats or per contact and group
- **Chatwoot integration** — your team answers WhatsApp from a Chatwoot inbox, with files, groups and read receipts; the AI steps aside when an agent answers
- **n8n integration** — post messages to n8n in WhatsApp Business API format
- **Custom webhook template** — Go template to format the webhook body for any consumer
- **MCP server** — let Claude, Cursor and other AI apps read chats, send messages and manage groups, with 75 tools and optional read-only access
- **IP allowlist** — restrict API access to specific IPs or CIDR ranges
- **Webhook events** — choose from 11: incoming and sent messages, read receipts, reactions, edits, poll votes, group changes, calls, connection and more
- **API key auth** — always required, with a global key or keys for one number
- **API playground** — try every endpoint from the dashboard and copy the code as cURL, JavaScript or Python
- **OpenAPI 3.1 / Swagger UI** — interactive docs at `/docs`, spec at `/openapi.json`
- **Rate limiting** — cap requests per second
- **Auto-reconnect** — previously linked devices reconnect automatically on restart, also when the network comes up later, and receive the messages they missed
- **Single binary** — compile once, deploy anywhere

---

## Architecture

![Relix architecture overview](docs/overview.svg)

---

## Performance

| Aspect | Relix | Baileys-based (Node.js) | Puppeteer-based |
|--------|-------|------------------------|-----------------|
| Runtime | None (single binary) | Node.js | Node.js + Chrome |
| Memory (1 number, idle) | ~35–45 MB, measured on Linux | Node.js on top | Node.js and Chrome on top |
| Startup time | < 1 second until the API answers | Not measured | Not measured |
| WA connection | Direct via WebSocket | Direct via WebSocket | Through headless browser |
| Deploy-ready binary | Yes | No | No |

---

## Requirements

- Linux or macOS server
- To build from source: [Go](https://golang.org/dl/) 1.26 or later and [Node.js](https://nodejs.org/) 22.22 or later

---

## Installation

### Download

From v1.1.0 on, every [release](https://github.com/ramdadev/relix/releases) has ready-made binaries for Linux and macOS, on Intel/AMD (`amd64`) and ARM (`arm64`):

```bash
curl -LO https://github.com/ramdadev/relix/releases/latest/download/relix_linux_amd64.tar.gz
tar -xzf relix_linux_amd64.tar.gz
```

The archive holds the `relix` binary, dashboard included, and an example configuration. It needs no Go or Node.js.

### Build from source

```bash
git clone https://github.com/ramdadev/relix.git
cd relix

# Dashboard (embedded into the binary)
cd web && npm ci && npm run build && cd ..

go build -o relix .
```

### Updating

The dashboard tells you when there is a [new version](docs/dashboard.md#new-versions). Click **Update now** there, and Relix downloads it, checks it and restarts.

To do it by hand:

1. Read the notes of the [release](https://github.com/ramdadev/relix/releases).
2. Stop Relix, and copy your database and the `.key` files to a safe place.
3. Replace the `relix` binary with the new one and start it again. Your numbers stay linked.

---

## Quick Start

```bash
./relix serve
```

The first start makes an API key, shows it in the terminal and keeps it in `relix-api.key`. To use your own, set `api_key` in `relix.yaml`.

Open `http://localhost:8080` for the [dashboard](docs/dashboard.md), enter the API key and choose a master password, then link a number under **Devices**.

The API always needs a key, sent as `X-API-Key`. See [Authentication](docs/configuration.md#authentication) for per-device keys.

---

## Documentation

| Topic | File |
|-------|------|
| Changelog | [CHANGELOG.md](CHANGELOG.md) |
| Dashboard — features, building, development | [docs/dashboard.md](docs/dashboard.md) |
| Configuration, database, auth, IP allowlist | [docs/configuration.md](docs/configuration.md) |
| Full API reference (all endpoints) | [docs/api.md](docs/api.md) |
| Integrations — Chatwoot, n8n, AI auto-reply, webhook template | [docs/integrations.md](docs/integrations.md) |
| Incoming webhook — HMAC, retry, payload format | [docs/webhooks.md](docs/webhooks.md) |
| MCP server — connect AI apps, limit access, available tools | [docs/mcp.md](docs/mcp.md) |
| Activity diagrams | [docs/diagrams.md](docs/diagrams.md) |

---

## Contributing

Bug reports, ideas and pull requests are welcome. [CONTRIBUTING.md](CONTRIBUTING.md) explains how to set up the project and what to check. Please report security problems [privately](SECURITY.md).

---

## License

[MIT](LICENSE)
