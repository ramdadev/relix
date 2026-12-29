# Changelog

The notes under a version become its GitHub release.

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
