# Relix

Relix is a self-hosted WhatsApp gateway built on top of [whatsmeow](https://github.com/tulir/whatsmeow). It provides a simple HTTP API for sending messages, receiving incoming messages via webhook, and managing multiple WhatsApp numbers in a single instance.

---

## Features

- **Multi-device** — manage multiple WhatsApp numbers from one instance
- **Send text** — plain messages or as a reply to a specific message
- **Send media** — generic endpoint (auto-detects MIME type) or explicit `/send/image`, `/send/video`, `/send/audio`, `/send/document` endpoints
- **Voice note** — send audio as a push-to-talk voice note with `ptt: true`
- **Send sticker, location, contact, poll** — full message type support
- **Typing indicator** — set composing / paused presence
- **Mark as read, revoke, react, edit, star, pin** — full message action support
- **Download media** — download media from received messages via the API
- **Check phone numbers** — verify if a number is registered on WhatsApp
- **Incoming webhook** — received messages forwarded to a configured URL with automatic retry
- **Per-device webhook** — each number can have its own webhook URL
- **WebSocket events** — real-time events (messages, presence) via WebSocket
- **Prometheus metrics** — `messages_sent`, `messages_received`, `webhook_deliveries`, `devices_connected`
- **Group management** — create, update, join, leave, rename, describe, icon, settings, invite link
- **User operations** — profile picture, About text, blocklist, block/unblock, privacy settings, presence subscribe
- **Privacy settings** — control last seen, profile, status, online, read receipts, group add, call add, messages
- **Pairing code login** — link a device without scanning a QR code
- **Blast messages** — send the same text to a list of recipients in one call
- **Status / Story** — post text or image WhatsApp Status
- **Scheduled messages** — schedule a message to be sent at a future time
- **Message queue** — persistent retry with exponential backoff; keeps messages safe if a device goes offline
- **Webhook HMAC signing** — payloads signed with HMAC-SHA256 (`X-Relix-Signature`)
- **Newsletter management** — list, follow/unfollow, mute WhatsApp newsletters
- **Per-device proxy** — route each number through its own HTTP or SOCKS5 proxy
- **Mention, forward** — @mention participants or forward cached messages
- **Buttons message** — interactive messages with clickable buttons (experimental)
- **AI auto-reply** — auto-answer incoming messages via Anthropic Claude or any OpenAI-compatible API
- **Chatwoot integration** — forward messages to Chatwoot; contacts and conversations created automatically
- **n8n integration** — post messages to n8n in WhatsApp Business API format
- **Custom webhook template** — Go template to format the webhook body for any consumer
- **MCP server** — expose Relix as a tool for AI agents via the Model Context Protocol
- **IP allowlist** — restrict API access to specific IPs or CIDR ranges
- **Webhook event filtering** — configure which event types are forwarded
- **API key auth** — global key or per-device scoped keys
- **OpenAPI 3.1 / Swagger UI** — interactive docs at `/docs`, spec at `/openapi.json`
- **Rate limiting** — cap requests per second
- **Auto-reconnect** — previously linked devices reconnect automatically on restart
- **Single binary** — compile once, deploy anywhere

---

## Architecture

![Relix architecture overview](docs/overview.svg)

---

## Performance

| Aspect | Relix | Baileys-based (Node.js) | Puppeteer-based |
|--------|-------|------------------------|-----------------|
| Runtime | None (single binary) | Node.js | Node.js + Chrome |
| Memory per device (idle) | ~20–30 MB | ~100–200 MB | ~300–500 MB |
| Startup time | < 1 second | 3–10 seconds | 15–30 seconds |
| WA connection | Direct via WebSocket | Direct via WebSocket | Through headless browser |
| Deploy-ready binary | Yes | No | No |

---

## Requirements

- [Go](https://golang.org/dl/) 1.22 or later (for building from source)
- Linux or macOS server

---

## Installation

```bash
git clone https://github.com/ramdadev/relix.git
cd relix
go mod tidy
go build -o relix .
```

The `relix` binary runs without Go installed on the target server.

---

## Quick Start

```bash
# Without auth
./relix serve

# With API key and webhook
./relix serve --api-key secret --webhook-url https://app.com/webhook
```

If `--api-key` is set, all `/api/*` endpoints require `X-API-Key: <your-api-key>`. See [Authentication](docs/configuration.md#authentication) for per-device keys.

---

## Documentation

| Topic | File |
|-------|------|
| Configuration, database, auth, IP allowlist | [docs/configuration.md](docs/configuration.md) |
| Full API reference (all endpoints) | [docs/api.md](docs/api.md) |
| Integrations — Chatwoot, n8n, AI auto-reply, webhook template | [docs/integrations.md](docs/integrations.md) |
| Incoming webhook — HMAC, retry, payload format | [docs/webhooks.md](docs/webhooks.md) |
| MCP server — Claude Desktop, available tools | [docs/mcp.md](docs/mcp.md) |
| Activity diagrams | [docs/diagrams.md](docs/diagrams.md) |

---

## License

MIT
