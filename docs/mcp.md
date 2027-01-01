# MCP Server (Model Context Protocol)

Relix has a built-in MCP server, so AI apps such as Claude, Cursor and VS Code can read your chats, send messages and manage groups for you.

- **Address:** `http://localhost:8080/mcp` (Streamable HTTP)
- **Key:** your API key, as `X-API-Key: <key>` or `Authorization: Bearer <key>`
- **Protocol:** `2026-07-28`, and `2024-11-05` to `2025-11-25` for older apps

## Connect an app

**Claude Code**

```bash
claude mcp add --transport http relix http://localhost:8080/mcp --header "X-API-Key: your-secret-key"
```

**Claude Desktop** starts MCP servers as programs, so it needs [mcp-remote](https://www.npmjs.com/package/mcp-remote) (and Node.js) in between. Add this to `claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "relix": {
      "command": "npx",
      "args": ["-y", "mcp-remote", "http://localhost:8080/mcp", "--header", "Authorization:${RELIX_AUTH}"],
      "env": { "RELIX_AUTH": "Bearer your-secret-key" }
    }
  }
}
```

**Cursor** (`~/.cursor/mcp.json`)

```json
{
  "mcpServers": {
    "relix": {
      "url": "http://localhost:8080/mcp",
      "headers": { "X-API-Key": "your-secret-key" }
    }
  }
}
```

Other apps that support Streamable HTTP need the same address and header.

## Limit what an app can do

Messages come from other people, and someone could write one that tries to talk your AI into something. Relix tells the AI to treat messages as information only, and marks which tools change or delete something so that your app can ask you first. That lowers the risk, but doesn't remove it. Give an app only what it needs:

| To allow | Use |
|----------|-----|
| One number only | A [key for that number](configuration.md#per-device-api-keys) instead of the global key |
| Reading, but not sending or changing anything | `http://localhost:8080/mcp?readonly=true` |
| Some groups of tools | `http://localhost:8080/mcp?only=chats,sending`, with the names below. Also helps with apps that limit the number of tools |

These can be combined. Someone who has the key can leave out `readonly` and `only`, so a key for one number is the only one of these that protects against the app itself.

Linking and removing numbers, API keys, proxies, webhooks, the AI provider and its key, and how long messages are kept can't be changed through MCP.

## Tools

`device_id` can be left out when only one number is linked, or with a key for one number. Tools marked with * need the global key.

| Group | Tools |
|-------|-------|
| `numbers` | `list_devices`, `reconnect_device` |
| `chats` | `list_chats`, `read_chat`, `get_media`, `get_message_info`, `load_older_messages`, `mark_read`, `update_chat`, `delete_chat`, `list_labels`*, `create_label`*, `update_label`*, `delete_label`* |
| `sending` | `send_message`, `send_media`, `send_location`, `send_contact`, `send_poll`, `send_mention`, `forward_message`, `send_to_many`, `list_broadcasts`, `get_broadcast`, `change_broadcast`, `set_typing`, `post_status`, `list_statuses`, `delete_status` |
| `later` | `schedule_message`, `list_scheduled`, `cancel_scheduled`*, `repeat_message`, `list_repeating`, `change_repeating`, `delete_repeating`, `queue_message`, `list_queue`, `cancel_queued`* |
| `messages` | `react_to_message`, `edit_message`, `delete_message`, `star_message`, `pin_message` |
| `people` | `list_contacts`, `check_phones`, `get_contact`, `block_contact`, `list_blocked` |
| `groups` | `list_groups`, `get_group_info`, `create_group`, `update_group_members`, `rename_group`, `set_group_description`, `set_group_photo`, `set_group_settings`, `get_group_invite_link`, `reset_group_invite_link`, `join_group`, `leave_group` |
| `channels` | `list_channels`, `get_channel`, `follow_channel`, `mute_channel` |
| `profile` | `set_about`, `set_profile_photo`, `get_privacy`, `set_privacy` |
| `ai` | `get_ai_settings`*, `update_ai_settings`*, `list_ai_skills`*, `create_ai_skill`*, `update_ai_skill`*, `delete_ai_skill`*, `get_chat_ai`*, `set_chat_ai`* |

- `list_chats` can search, and filter by label, unread, pinned or archived. `update_chat` also pins and archives, which changes the phone too. `list_contacts` can search and filter by label; `update_chat` adds a contact.
- `get_media` hands photos, voice notes and documents up to 5 MB to the AI. What it can do with them depends on the app.
- `send_media` takes a public URL that the Relix server downloads.
- What a tool returns goes to the AI provider of your app, including the chats it reads.

## Example Call

```bash
curl -s -X POST http://localhost:8080/mcp \
  -H "X-API-Key: your-secret-key" \
  -H "Content-Type: application/json" \
  -d '{
    "jsonrpc": "2.0",
    "id": 1,
    "method": "tools/call",
    "params": { "name": "list_chats", "arguments": { "unread_only": true } }
  }'
```

The answer is in `result.content`. When a tool fails, `result.isError` is `true` and the text says why.
