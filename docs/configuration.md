# Configuration

Relix can be configured via **CLI flags**, **environment variables**, or a **`relix.yaml`** file in the working directory.

## CLI Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--host` | `0.0.0.0` | Server listen address |
| `--port` | `8080` | Server port |
| `--db` | `relix.db` | SQLite file path for WhatsApp sessions |
| `--api-key` | _(empty)_ | Global API key; without one, the API is open until a [dashboard password](dashboard.md#master-password) is set |
| `--webhook-url` | _(empty)_ | URL to POST incoming messages to |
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
api_key: replace-with-your-secret
webhook_url: https://your-app.com/webhook/whatsapp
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

## Webhook Event Filtering

Control which event types are forwarded to your webhook URL. Supported values: `message` and `presence`. Leave empty to forward all events.

```yaml
webhook_events:
  - message    # only forward message events; drop presence events
```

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

What people write is encrypted in the database with AES-256: the text of messages, captions, quotes, reactions, sender names, what is needed to download files, and scheduled and queued messages. Someone who only has a copy of the database can't read the chats.

**The key** is made the first time Relix starts and is kept in `relix.key`, next to the SQLite database (with PostgreSQL, in the working directory). With `--db data/shop.db` it is `data/shop.key`.

- **Back it up, but not together with the database.** Whoever has both can read the chats.
- **Without the key the messages are lost**, and Relix refuses to start, so nothing gets overwritten. Put the key back. If it is really gone, stop Relix and run `relix reset-encryption`, which deletes all saved, scheduled and queued messages. Numbers stay linked.
- **To keep the key somewhere else**, such as a secret manager, set `encryption_key` in `relix.yaml` or the `ENCRYPTION_KEY` environment variable to the contents of `relix.key`, then delete the file. Several instances on one PostgreSQL database need the same key. `openssl rand -base64 32` makes a new one for a new installation.

**What it doesn't protect:**

- Someone who controls the server, or has both files, can read everything.
- Phone numbers, group IDs, times and message types are readable in the database, and so are your contacts, the AI key, and the keys of your WhatsApp sessions. **Anyone with the database can use your linked WhatsApp accounts**, so keep protecting it.
- Webhooks, Chatwoot, n8n and the AI provider receive messages as readable text.

---

## Authentication

Once `--api-key` or a [dashboard password](dashboard.md#master-password) is set, all `/api/*` endpoints require the following header:

```
X-API-Key: <your-api-key>
```

A browser that is signed in to the dashboard can use the API and `/docs` without the header. The `/health` and `/metrics` endpoints never require authentication.

### Per-device API Keys

In addition to the global key, you can create API keys scoped to a specific device. A device-scoped key can only access endpoints for that one WhatsApp number.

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

Device keys can call any `POST /api/devices/{device_id}/...` or `GET /api/devices/{device_id}/...` endpoint. Attempts to use a device key on a different device or on global endpoints will be rejected with `403 Forbidden`.
