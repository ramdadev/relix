# MCP Server (Model Context Protocol)

Relix exposes a built-in MCP server so AI agents (Claude Desktop, Cursor, Continue, etc.) can use it as a tool.

**Endpoint:** `POST /mcp`  
**Auth:** `X-API-Key` header required

## Claude Desktop Configuration

Add to `claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "relix": {
      "command": "curl",
      "args": [
        "-s", "-X", "POST",
        "-H", "Content-Type: application/json",
        "-H", "X-API-Key: your-secret-key",
        "--data-binary", "@-",
        "http://localhost:8080/mcp"
      ]
    }
  }
}
```

Or use any MCP client that supports the Streamable HTTP transport.

## Available Tools

| Tool | Description |
|------|-------------|
| `list_devices` | List all connected WhatsApp devices |
| `send_message` | Send a text message to a phone number or group |
| `send_media` | Send an image, audio, or document via URL |
| `check_phones` | Check if phone numbers are registered on WhatsApp |
| `get_group_info` | Get metadata for a WhatsApp group |
| `create_group` | Create a new WhatsApp group |
| `send_location` | Send a GPS location message |

## Example Call

```bash
curl -s -X POST http://localhost:8080/mcp \
  -H "X-API-Key: your-secret-key" \
  -H "Content-Type: application/json" \
  -d '{
    "jsonrpc": "2.0",
    "id": 1,
    "method": "tools/list",
    "params": {}
  }'
```
