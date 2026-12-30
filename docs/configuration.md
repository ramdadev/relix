# Configuration

What Relix needs to start comes from **CLI flags**, **environment variables**, or a **`relix.yaml`** file in the working directory. All of it is optional. Everything else is set in the [dashboard](dashboard.md) and applies without a restart:

| Setting | Where |
|---------|-------|
| Webhook, signing secret, events, custom format | [Integrations](webhooks.md) |
| Chatwoot, n8n | [Integrations](integrations.md) |
| Automatic replies | [AI auto-reply](integrations.md#ai-auto-reply) |
| How long messages are kept | The clock button in the inbox |

Older versions read the first three from `relix.yaml` too. Relix [moves them to the dashboard](#moving-from-an-older-relixyaml) by itself.

## CLI Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--host` | `0.0.0.0` | Server listen address |
| `--port` | `8080` | Server port |
| `--db` | `relix.db` | SQLite file path for WhatsApp sessions |
| `--api-key` | _(empty)_ | Global API key; without one, Relix [makes one](#authentication) and keeps it in a file |
| `--rate-limit` | `10` | Max requests per second (0 = disabled) |

## `relix.yaml`

Copy from the example and adjust:

```bash
cp relix.example.yaml relix.yaml
```

```yaml
host: 0.0.0.0
port: 8080
db: relix.db
# api_key: ""  # leave it out to let Relix make one
rate_limit: 10  # requests per second, 0 = disabled
```

## IP Allowlist

Restrict API access to specific IPs or CIDR ranges. Requests from any other IP receive `403 Forbidden`. Leave empty to allow all IPs.

```yaml
ip_allowlist:
  - 127.0.0.1
  - 192.168.1.0/24
  - 10.0.0.1
```

## Moving from an older `relix.yaml`

`webhook_url`, `webhook_secret`, `webhook_events`, `webhook_template`, `chatwoot`, `n8n` and `ai_reply` are now set in the dashboard. On the first start, Relix copies the values it finds there, or in the environment and `--webhook-url`, into its database. From then on it ignores them, and the log names the ones you can remove from the file.

## Database

By default Relix uses an embedded **SQLite** database (`relix.db`). For production or multi-instance deployments you can switch to **PostgreSQL**:

```yaml
database:
  driver: postgres
  dsn: "host=localhost user=relix dbname=relix password=secret sslmode=disable"
```

| `database.driver` | Description |
|-------------------|-------------|
| `sqlite` _(default)_ | Embedded, zero-config, good for single-node |
| `postgres` | PostgreSQL — suitable for high-volume or clustered deployments |

The `db` key / `--db` flag is still supported for backward compatibility and acts as the SQLite file path when `database.dsn` is not set.

## Message history

Relix saves chats in its database for 30 days. Change that in the dashboard (the clock button in the inbox) or through the [API](api.md#message-history):

```bash
# Keep messages for 90 days; 0 keeps them forever
curl -X PUT http://localhost:8080/api/history \
  -H "X-API-Key: your-key" -H "Content-Type: application/json" \
  -d '{"days": 90}'

# Don't save messages, and delete what was saved
curl -X PUT http://localhost:8080/api/history \
  -H "X-API-Key: your-key" -H "Content-Type: application/json" \
  -d '{"save": false}'
```

- **A per-device API key can read the chats of its number.** The global key and the dashboard can read all of them.
- With saving off, messages stay in memory for a day at most, so the inbox and the AI keep working until the next restart.

### Encryption

What people write is encrypted in the database with AES-256: the text of messages, captions, quotes, reactions, sender names, names you give to chats, AI skills and AI instructions per chat, the messages, values and files of broadcasts, what is needed to download files, and scheduled, repeating and queued messages. Someone who only has a copy of the database can't read the chats.

**The key** is made the first time Relix starts and is kept in `relix.key`, next to the SQLite database (with PostgreSQL, in the working directory). With `--db data/shop.db` it is `data/shop.key`.

- **Back it up, but not together with the database.** Whoever has both can read the chats.
- **Without the key the messages are lost**, and Relix refuses to start, so nothing gets overwritten. Put the key back. If it is really gone, stop Relix and run `relix reset-encryption`, which deletes all broadcasts and all saved, scheduled, repeating and queued messages, the names you gave to chats, AI skills and AI instructions per chat. Numbers stay linked.
- **To keep the key somewhere else**, such as a secret manager, set `encryption_key` in `relix.yaml` or the `ENCRYPTION_KEY` environment variable to the contents of `relix.key`, then delete the file. Several instances on one PostgreSQL database need the same key. `openssl rand -base64 32` makes a new one for a new installation.

**What it doesn't protect:**

- Someone who controls the server, or has both files, can read everything.
- Phone numbers, group IDs, times, message types and labels are readable in the database, and so are the contacts from your phone, the AI key, the keys and signing secret under Integrations, and the keys of your WhatsApp sessions. **Anyone with the database can use your linked WhatsApp accounts**, so keep protecting it.
- Webhooks, Chatwoot, n8n and the AI provider receive messages as readable text.

---

## Authentication

Every request needs an API key, from the first start on. Only `/health` and the dashboard's own sign-in page work without one. Send the key in one of these headers:

```
X-API-Key: <your-api-key>
Authorization: Bearer <your-api-key>
```

A browser that is signed in to the [dashboard](dashboard.md#master-password) can use the API and `/docs` without the header.

### Global API key

If you don't set `api_key`, Relix makes a random key on the first start and keeps it in `relix-api.key`, next to the SQLite database (with PostgreSQL, in the working directory). With `--db data/shop.db` it is `data/shop-api.key`. The key is shown once if you start Relix in a terminal; logs only name the file.

- **To choose your own**, set `api_key` in `relix.yaml`, the `API_KEY` environment variable or `--api-key`. Relix then ignores the file. Use at least 16 random characters, for example from `openssl rand -hex 24`. Relix doesn't start with the example keys from this documentation.
- **To replace the key that Relix made**, delete `relix-api.key` and restart. Keys for one number keep working.
- **Several instances** on one PostgreSQL database each make their own key, so set the same `api_key` for all of them.

### Per-device API Keys

In addition to the global key, you can create API keys scoped to a specific device. A device-scoped key can only access endpoints for that one WhatsApp number, and the [MCP server](mcp.md) for that number.

| Key type | Access |
|----------|--------|
| Global (`--api-key`) | Full access — all devices and management endpoints |
| Device key | Restricted — only endpoints for the specific `{device_id}` the key was created for |

**Create a key for a device** (in the dashboard under **Device settings**, or with the global key):

```bash
curl -X POST http://localhost:8080/api/devices/{device_id}/keys \
  -H "X-API-Key: <global-key>" \
  -H "Content-Type: application/json" \
  -d '{"label": "my-service"}'
# Response: {"key": "abc123...", "device_id": "...", "label": "my-service"}
```

**List keys for a device:**

```bash
curl http://localhost:8080/api/devices/{device_id}/keys \
  -H "X-API-Key: <global-key>"
```

**Revoke a key:**

```bash
curl -X DELETE http://localhost:8080/api/keys/{key} \
  -H "X-API-Key: <global-key>"
# Response: {"revoked": true}
```

Device keys can call any `POST /api/devices/{device_id}/...` or `GET /api/devices/{device_id}/...` endpoint, so they can also read the chats and contacts of that number. Attempts to use a device key on a different device or on global endpoints will be rejected with `403 Forbidden`.
