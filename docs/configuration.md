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
