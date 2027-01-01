package server

import (
	"strings"

	"github.com/matramdans/relix/internal/version"
)

func buildOpenAPISpec() map[string]any {
	idParam := map[string]any{
		"name":        "id",
		"in":          "path",
		"required":    true,
		"description": "Device ID (phone number after pairing, UUID before)",
		"schema":      map[string]any{"type": "string"},
		"example":     "628123456789",
	}

	const stickerExample = "9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08"
	chatParam := map[string]any{
		"name":        "jid",
		"in":          "path",
		"required":    true,
		"description": "Phone number or JID of the chat",
		"schema":      map[string]any{"type": "string"},
		"example":     "628987654321",
	}
	skillParam := map[string]any{
		"name": "skill", "in": "path", "required": true,
		"schema":  map[string]any{"type": "string"},
		"example": "5f0c2b1e-8a7d-4c3e-9b6f-1a2b3c4d5e6f",
	}
	skillBody := map[string]any{"name": "Returns", "instructions": "Shoes can be returned within 7 days if they weren't worn outside.", "all_chats": true}
	skillExample := map[string]any{"id": skillParam["example"]}
	for k, v := range skillBody {
		skillExample[k] = v
	}
	chatAIExample := map[string]any{"reply": "always", "instructions": "This is a reseller. Give the reseller price.", "skills": []any{skillParam["example"]}}
	messageExample := map[string]any{
		"id": "3EB0C767D26A1B2E4F", "chat": "628987654321@s.whatsapp.net",
		"sender": "628987654321@s.whatsapp.net", "sender_name": "Budi", "from_me": false,
		"type": "text", "text": "Is size 42 still available?", "time": "2026-01-15T09:00:00Z",
	}

	spec := map[string]any{
		"openapi": "3.1.0",
		"info": map[string]any{
			"title":       "Relix API",
			"description": "Self-hosted WhatsApp gateway built on [whatsmeow](https://github.com/tulir/whatsmeow). Every endpoint except `/health` needs an API key, as `X-API-Key: <key>` or `Authorization: Bearer <key>`.",
			"version":     version.Version,
		},
		"components": map[string]any{
			"securitySchemes": map[string]any{
				"ApiKeyAuth": map[string]any{
					"type": "apiKey",
					"in":   "header",
					"name": "X-API-Key",
				},
			},
		},
		"security": []any{
			map[string]any{"ApiKeyAuth": []any{}},
		},
		"tags": []any{
			map[string]any{"name": "System", "description": "Health, metrics, WebSocket, MCP"},
			map[string]any{"name": "Devices", "description": "Device lifecycle management"},
			map[string]any{"name": "Send", "description": "Outbound messaging"},
			map[string]any{"name": "Broadcasts", "description": "Personal messages to many people, in the background"},
			map[string]any{"name": "Messages", "description": "Message actions (read, revoke, react, edit, pin, star, download)"},
			map[string]any{"name": "History", "description": "Stored chats and messages"},
			map[string]any{"name": "AI", "description": "Automatic replies"},
			map[string]any{"name": "Integrations", "description": "Where incoming messages are forwarded to"},
			map[string]any{"name": "Users", "description": "Contact & profile operations"},
			map[string]any{"name": "Groups", "description": "Group management & admin"},
			map[string]any{"name": "Scheduled", "description": "Scheduled and repeating messages"},
			map[string]any{"name": "Queue", "description": "Persistent send queue with retry"},
			map[string]any{"name": "Newsletter", "description": "WhatsApp newsletter (channel) management"},
			map[string]any{"name": "Proxy", "description": "Per-device proxy settings"},
			map[string]any{"name": "Keys", "description": "Per-device API key management"},
		},
		"paths": map[string]any{
			// ── System ──────────────────────────────────────────────────────
			"/health": map[string]any{
				"get": map[string]any{
					"tags":    []any{"System"},
					"summary": "Health check",
					"security": []any{},
					"responses": map[string]any{
						"200": resp(`{"status":"ok"}`),
						"503": map[string]any{"description": "The database doesn't answer"},
					},
				},
			},
			"/api/health": map[string]any{
				"get": map[string]any{
					"tags":        []any{"System"},
					"summary":     "See how Relix and everything it talks to is doing",
					"description": "Each part is `ok`, `warning`, `error` or `off` (not set up). `status` is the worst of them. Counts start with the server.",
					"responses": map[string]any{"200": resp(map[string]any{
						"status": "warning", "version": "1.6.7", "started_at": "2026-01-12T08:00:00Z", "memory": 48234496, "memory_of": "process",
						"database": map[string]any{"status": "ok", "type": "sqlite", "latency_ms": 0.4, "size": 12582912, "disk_free": 53687091200},
						"numbers": []any{map[string]any{"id": "6281234567890", "label": "Shop", "status": "ok", "connection": "connected", "since": "2026-01-15T07:12:00Z", "drops": 1}},
						"outbox":   map[string]any{"status": "ok", "queued": 0, "queue_failed": 0, "scheduled_overdue": 0, "scheduled_failed": 0, "broadcasts": 1, "broadcasts_paused": 0},
						"webhook":  map[string]any{"status": "warning", "done": 120, "last_done_at": "2026-01-15T08:30:00Z", "last_error": "the server answered 404 Not Found", "last_error_at": "2026-01-15T09:00:00Z"},
						"chatwoot": map[string]any{"status": "off", "done": 0},
						"n8n":      map[string]any{"status": "off", "done": 0},
						"ai":       map[string]any{"status": "ok", "done": 12, "last_done_at": "2026-01-15T09:00:00Z"},
					})},
				},
			},
			"/api/updates": map[string]any{
				"get": map[string]any{
					"tags":        []any{"System"},
					"summary":     "See whether a newer version of Relix exists",
					"description": "Relix asks GitHub once a day. `supported` is `false` for builds that aren't a release, which never ask. `latest`, `url` and `checked_at` are left out until GitHub has answered.",
					"responses":   map[string]any{"200": resp(map[string]any{"current": "1.4.0", "supported": true, "enabled": true, "available": true, "latest": "1.5.0", "url": "https://github.com/ramdadev/relix/releases/tag/v1.5.0", "checked_at": "2026-01-15T08:00:00Z"})},
				},
				"put": map[string]any{
					"tags":        []any{"System"},
					"summary":     "Turn looking for new versions on or off",
					"requestBody": jsonBody(map[string]any{"enabled": true}),
					"responses":   map[string]any{"200": resp(map[string]any{"current": "1.4.0", "supported": true, "enabled": true, "available": true, "latest": "1.5.0", "url": "https://github.com/ramdadev/relix/releases/tag/v1.5.0", "checked_at": "2026-01-15T08:00:00Z"})},
				},
			},
			"/api/updates/check": map[string]any{
				"post": map[string]any{
					"tags":        []any{"System"},
					"summary":     "Look for a new version now",
					"description": "Asks GitHub right away, also when the daily check is off.",
					"responses": map[string]any{
						"200": resp(map[string]any{"current": "1.4.0", "supported": true, "enabled": true, "available": true, "latest": "1.5.0", "url": "https://github.com/ramdadev/relix/releases/tag/v1.5.0", "checked_at": "2026-01-15T08:00:00Z"}),
						"409": map[string]any{"description": "This build isn't a release"},
						"502": map[string]any{"description": "GitHub didn't answer"},
					},
				},
			},
			"/api/updates/install": map[string]any{
				"post": map[string]any{
					"tags":        []any{"System"},
					"summary":     "Install the new version and restart",
					"description": "Downloads the release from GitHub, checks it, replaces the program and restarts with the same options. The program before stays next to it, with `.old` added to its name. Not possible when `install_problem` in `/api/updates` says why.",
					"requestBody": jsonBody(map[string]any{"version": "1.5.0"}),
					"responses": map[string]any{
						"200": resp(map[string]any{"installed": "1.5.0", "restarting": true}),
						"409": map[string]any{"description": "That isn't the available version"},
					},
				},
			},
			"/metrics": map[string]any{
				"get": map[string]any{
					"tags":    []any{"System"},
					"summary": "Prometheus metrics",
					"responses": map[string]any{
						"200": map[string]any{
							"description": "Prometheus text format",
							"content": map[string]any{
								"text/plain": map[string]any{"schema": map[string]any{"type": "string"}},
							},
						},
					},
				},
			},
			"/ws": map[string]any{
				"get": map[string]any{
					"tags":    []any{"System"},
					"summary": "WebSocket — real-time events for all devices",
					"description": "Browsers can't set X-API-Key here; offer the subprotocols `relix` and `key.<base64url API key>` instead.",
					"responses": map[string]any{
						"101": map[string]any{"description": "Switching Protocols"},
					},
				},
			},
			"/mcp": map[string]any{
				"post": map[string]any{
					"tags":    []any{"System"},
					"summary": "MCP server — JSON-RPC 2.0 endpoint for AI agents",
					"description": "Accepts the global key or a key for one number, as `X-API-Key` or `Authorization: Bearer`. Add `?readonly=true` for tools that change nothing, or `?only=chats,sending` for some groups of tools.",
					"requestBody": jsonBody(map[string]any{
						"jsonrpc": "2.0", "id": 1, "method": "tools/list", "params": map[string]any{},
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"jsonrpc": "2.0", "id": 1, "result": map[string]any{"tools": []any{}}}),
					},
				},
			},
			"/openapi.json": map[string]any{
				"get": map[string]any{
					"tags":    []any{"System"},
					"summary": "OpenAPI 3.1 spec",
					"responses": map[string]any{
						"200": map[string]any{"description": "OpenAPI spec JSON"},
					},
				},
			},
			"/docs": map[string]any{
				"get": map[string]any{
					"tags":    []any{"System"},
					"summary": "Swagger UI — interactive API docs",
					"responses": map[string]any{
						"200": map[string]any{
							"description": "HTML page",
							"content":     map[string]any{"text/html": map[string]any{}},
						},
					},
				},
			},

			// ── Devices ─────────────────────────────────────────────────────
			"/api/devices": map[string]any{
				"get": map[string]any{
					"tags":    []any{"Devices"},
					"summary": "List all devices",
					"responses": map[string]any{
						"200": resp([]any{map[string]any{
							"id": "628123456789", "label": "Online store", "phone": "628123456789",
							"connected": true, "logged_in": true, "qr_pending": false,
							"webhook_url": "https://app.com/webhook/number-a", "webhook_default": false, "linked_at": "2026-01-15T09:00:00Z",
						}}),
					},
				},
				"post": map[string]any{
					"tags":    []any{"Devices"},
					"summary": "Add a new device (QR scan flow)",
					"requestBody": jsonBody(map[string]any{
						"webhook_url": "https://app.com/webhook/number-a", "label": "Online store",
					}),
					"responses": map[string]any{
						"201": resp(map[string]any{"device_id": "550e8400-e29b-41d4-a716-446655440000"}),
					},
				},
			},
			"/api/devices/pair": map[string]any{
				"post": map[string]any{
					"tags":    []any{"Devices"},
					"summary": "Add a new device (pairing code, no QR needed)",
					"requestBody": jsonBody(map[string]any{
						"phone": "628123456789", "webhook_url": "https://app.com/webhook/number-a", "label": "Online store",
					}),
					"responses": map[string]any{
						"201": resp(map[string]any{"device_id": "uuid-xxx", "code": "ABCD-1234"}),
					},
				},
			},
			"/api/devices/{id}": map[string]any{
				"delete": map[string]any{
					"tags":       []any{"Devices"},
					"summary":    "Remove a device (logout + delete session)",
					"parameters": []any{idParam},
					"responses": map[string]any{
						"204": map[string]any{"description": "No Content"},
					},
				},
			},
			"/api/devices/{id}/webhook": map[string]any{
				"put": map[string]any{
					"tags":        []any{"Devices"},
					"summary":     "Set the webhook URL of a device (empty string for the one in Integrations)",
					"parameters":  []any{idParam},
					"requestBody": jsonBody(map[string]any{"webhook_url": "https://app.com/webhook/number-a"}),
					"responses": map[string]any{
						"200": resp(map[string]any{
							"device_id": "628123456789", "webhook_url": "https://app.com/webhook/number-a", "webhook_default": false,
						}),
					},
				},
			},
			"/api/devices/{id}/label": map[string]any{
				"put": map[string]any{
					"tags":        []any{"Devices"},
					"summary":     "Set or clear the label of a device (empty string to clear)",
					"parameters":  []any{idParam},
					"requestBody": jsonBody(map[string]any{"label": "Online store"}),
					"responses": map[string]any{
						"200": resp(map[string]any{"device_id": "628123456789", "label": "Online store"}),
					},
				},
			},
			"/api/devices/{id}/qr": map[string]any{
				"get": map[string]any{
					"tags":       []any{"Devices"},
					"summary":    "Get QR code PNG for linking",
					"parameters": []any{idParam},
					"responses": map[string]any{
						"200": map[string]any{
							"description": "PNG image",
							"content":     map[string]any{"image/png": map[string]any{}},
						},
						"409": map[string]any{"description": "Already logged in"},
						"503": map[string]any{"description": "QR not ready yet — retry"},
					},
				},
			},
			"/api/devices/{id}/status": map[string]any{
				"get": map[string]any{
					"tags":       []any{"Devices"},
					"summary":    "Get device connection status",
					"parameters": []any{idParam},
					"responses": map[string]any{
						"200": resp(map[string]any{
							"id": "628123456789", "label": "Online store", "phone": "628123456789",
							"connected": true, "logged_in": true, "qr_pending": false,
						}),
					},
				},
			},
			"/api/devices/{id}/reconnect": map[string]any{
				"post": map[string]any{
					"tags":       []any{"Devices"},
					"summary":    "Trigger manual reconnect",
					"parameters": []any{idParam},
					"responses": map[string]any{
						"200": resp(map[string]any{"status": "reconnecting"}),
					},
				},
			},

			// ── Send ────────────────────────────────────────────────────────
			"/api/devices/{id}/send": map[string]any{
				"post": map[string]any{
					"tags":       []any{"Send"},
					"summary":    "Send a text message (optionally as a reply)",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"phone": "628987654321", "message": "Hello from Relix!",
						"quoted_id": "", "quoted_sender": "",
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"status": "sent", "message_id": "ABCD1234EFGH5678"}),
					},
				},
			},
			"/api/devices/{id}/send/media": map[string]any{
				"post": map[string]any{
					"tags":       []any{"Send"},
					"summary":    "Send media (image/audio/video/document) via URL or file upload",
					"parameters": []any{idParam},
					"requestBody": map[string]any{
						"content": map[string]any{
							"application/json": map[string]any{
								"schema": map[string]any{"type": "object"},
								"example": map[string]any{
									"phone": "628987654321", "url": "https://example.com/photo.jpg", "caption": "Look at this",
								},
							},
							"multipart/form-data": map[string]any{
								"schema": map[string]any{
									"type": "object",
									"properties": map[string]any{
										"phone":   map[string]any{"type": "string"},
										"caption": map[string]any{"type": "string"},
										"file":    map[string]any{"type": "string", "format": "binary"},
									},
								},
							},
						},
					},
					"responses": map[string]any{
						"200": resp(map[string]any{"status": "sent", "message_id": "ABCD1234EFGH5678"}),
					},
				},
			},
			"/api/devices/{id}/send/image": map[string]any{
				"post": map[string]any{
					"tags":       []any{"Send"},
					"summary":    "Send an image (URL or file upload)",
					"parameters": []any{idParam},
					"requestBody": map[string]any{
						"content": map[string]any{
							"application/json": map[string]any{
								"schema":  map[string]any{"type": "object"},
								"example": map[string]any{"phone": "628987654321", "url": "https://example.com/photo.jpg", "caption": "Look at this"},
							},
							"multipart/form-data": map[string]any{
								"schema": map[string]any{
									"type": "object",
									"properties": map[string]any{
										"phone":   map[string]any{"type": "string"},
										"caption": map[string]any{"type": "string"},
										"file":    map[string]any{"type": "string", "format": "binary"},
									},
								},
							},
						},
					},
					"responses": map[string]any{"200": resp(map[string]any{"status": "sent", "message_id": "ABCD1234EFGH5678"})},
				},
			},
			"/api/devices/{id}/send/video": map[string]any{
				"post": map[string]any{
					"tags":       []any{"Send"},
					"summary":    "Send a video (URL or file upload)",
					"parameters": []any{idParam},
					"requestBody": map[string]any{
						"content": map[string]any{
							"application/json": map[string]any{
								"schema":  map[string]any{"type": "object"},
								"example": map[string]any{"phone": "628987654321", "url": "https://example.com/clip.mp4", "caption": "Check this out"},
							},
							"multipart/form-data": map[string]any{
								"schema": map[string]any{
									"type": "object",
									"properties": map[string]any{
										"phone":   map[string]any{"type": "string"},
										"caption": map[string]any{"type": "string"},
										"file":    map[string]any{"type": "string", "format": "binary"},
									},
								},
							},
						},
					},
					"responses": map[string]any{"200": resp(map[string]any{"status": "sent", "message_id": "ABCD1234EFGH5678"})},
				},
			},
			"/api/devices/{id}/send/audio": map[string]any{
				"post": map[string]any{
					"tags":       []any{"Send"},
					"summary":    "Send audio or voice note (URL or file upload); set ptt=true for voice note",
					"parameters": []any{idParam},
					"requestBody": map[string]any{
						"content": map[string]any{
							"application/json": map[string]any{
								"schema":  map[string]any{"type": "object"},
								"example": map[string]any{"phone": "628987654321", "url": "https://example.com/audio.ogg", "ptt": true},
							},
							"multipart/form-data": map[string]any{
								"schema": map[string]any{
									"type": "object",
									"properties": map[string]any{
										"phone": map[string]any{"type": "string"},
										"ptt":   map[string]any{"type": "string", "enum": []any{"true", "false"}, "description": "Send as voice note"},
										"file":  map[string]any{"type": "string", "format": "binary"},
									},
								},
							},
						},
					},
					"responses": map[string]any{"200": resp(map[string]any{"status": "sent", "message_id": "ABCD1234EFGH5678"})},
				},
			},
			"/api/devices/{id}/send/document": map[string]any{
				"post": map[string]any{
					"tags":       []any{"Send"},
					"summary":    "Send a document/file with an explicit filename (URL or file upload)",
					"parameters": []any{idParam},
					"requestBody": map[string]any{
						"content": map[string]any{
							"application/json": map[string]any{
								"schema":  map[string]any{"type": "object"},
								"example": map[string]any{"phone": "628987654321", "url": "https://example.com/report.pdf", "filename": "report.pdf", "caption": "Monthly report"},
							},
							"multipart/form-data": map[string]any{
								"schema": map[string]any{
									"type": "object",
									"properties": map[string]any{
										"phone":    map[string]any{"type": "string"},
										"filename": map[string]any{"type": "string", "description": "Override the displayed filename"},
										"caption":  map[string]any{"type": "string"},
										"file":     map[string]any{"type": "string", "format": "binary"},
									},
								},
							},
						},
					},
					"responses": map[string]any{"200": resp(map[string]any{"status": "sent", "message_id": "ABCD1234EFGH5678"})},
				},
			},
			"/api/devices/{id}/send/sticker": map[string]any{
				"post": map[string]any{
					"tags":       []any{"Send"},
					"summary":    "Send a sticker (via URL or file upload)",
					"description": "To send a favorite or recently used sticker, pass its ID from `GET /api/devices/{id}/stickers` as `sticker_id` instead of `url`.",
					"parameters": []any{idParam},
					"requestBody": withUpload(jsonBody(map[string]any{
						"phone": "628987654321", "url": "https://example.com/sticker.webp",
					}), map[string]any{
						"phone": map[string]any{"type": "string"},
						"file":  map[string]any{"type": "string", "format": "binary"},
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"status": "sent", "message_id": "ABCD1234EFGH5678"}),
					},
				},
			},
			"/api/devices/{id}/send/location": map[string]any{
				"post": map[string]any{
					"tags":       []any{"Send"},
					"summary":    "Send a GPS location",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"phone": "628987654321", "latitude": -6.2088, "longitude": 106.8456,
						"name": "Jakarta, Indonesia", "address": "Jakarta, Indonesia",
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"status": "sent", "message_id": "ABCD1234EFGH5678"}),
					},
				},
			},
			"/api/devices/{id}/send/contact": map[string]any{
				"post": map[string]any{
					"tags":       []any{"Send"},
					"summary":    "Send a contact card (vCard)",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"phone": "628987654321", "contact_name": "John Doe", "contact_phone": "628111222333",
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"status": "sent", "message_id": "ABCD1234EFGH5678"}),
					},
				},
			},
			"/api/devices/{id}/send/poll": map[string]any{
				"post": map[string]any{
					"tags":       []any{"Send"},
					"summary":    "Send a poll (up to 12 options)",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"phone": "628987654321", "question": "Which day works best?",
						"options": []any{"Monday", "Tuesday", "Wednesday"}, "selectable_count": 1,
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"status": "sent", "message_id": "ABCD1234EFGH5678"}),
					},
				},
			},
			"/api/devices/{id}/send/presence": map[string]any{
				"post": map[string]any{
					"tags":       []any{"Send"},
					"summary":    "Set typing indicator (composing / paused)",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"phone": "628987654321", "action": "composing",
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"status": "ok"}),
					},
				},
			},
			"/api/devices/{id}/send/mention": map[string]any{
				"post": map[string]any{
					"tags":       []any{"Send"},
					"summary":    "Send a group message with @mentions",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"group_jid": "120363000000000001@g.us",
						"message":   "Hey @6281234567890, please check this.",
						"mentions":  []any{"6281234567890", "6289876543210"},
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"sent": true}),
					},
				},
			},
			"/api/devices/{id}/send/forward": map[string]any{
				"post": map[string]any{
					"tags":       []any{"Send"},
					"summary":    "Forward a message Relix still has to another recipient",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"message_id": "ABCDEF1234567890", "to": "6289876543210",
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"forwarded": true}),
					},
				},
			},
			"/api/devices/{id}/send/buttons": map[string]any{
				"post": map[string]any{
					"tags":       []any{"Send"},
					"summary":    "Send interactive buttons message (experimental)",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"phone": "6281234567890", "body": "Choose an option:", "footer": "Relix Bot",
						"buttons": []any{
							map[string]any{"id": "btn1", "text": "Option 1"},
							map[string]any{"id": "btn2", "text": "Option 2"},
						},
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"sent": true, "note": "buttons are experimental and may not display on all WhatsApp versions"}),
					},
				},
			},
			"/api/devices/{id}/send/blast": map[string]any{
				"post": map[string]any{
					"tags":       []any{"Send"},
					"summary":    "Send the same message to a few recipients and wait for the result; use broadcasts for longer lists",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"phones":   []any{"6281234567890", "6289876543210"},
						"message":  "Hello everyone!",
						"delay_ms": 500,
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"results": []any{
							map[string]any{"phone": "6281234567890", "success": true},
							map[string]any{"phone": "6289876543210", "success": true},
						}}),
					},
				},
			},
			"/api/devices/{id}/broadcasts": map[string]any{
				"get": map[string]any{
					"tags":       []any{"Broadcasts"},
					"summary":    "List the broadcasts of a number, the newest first",
					"parameters": []any{idParam},
					"responses":  map[string]any{"200": resp(map[string]any{"broadcasts": []any{broadcastExample}})},
				},
				"post": map[string]any{
					"tags":    []any{"Broadcasts"},
					"summary": "Start a broadcast, which runs in the background",
					"description": "Give `recipients` with `values` for tags such as `{name}` in the message, or just `phones`. " +
						"The other settings are optional. `url` is a file to send along; to upload one, send a form with the JSON in `data` and the file in `file`.",
					"parameters": []any{idParam},
					"requestBody": withUpload(jsonBody(map[string]any{
						"name": "October orders", "message": "Hi {name}, order {order} is on its way.",
						"recipients": []any{map[string]any{"phone": "6281234567890", "values": map[string]any{"name": "Maya", "order": "A-102"}}},
						"phones":     []any{}, "url": "", "filename": "",
						"min_delay": 5, "max_delay": 15, "daily_limit": 200,
						"send_from": "08:00", "send_until": "20:00", "time_zone": "Asia/Jakarta",
					}), map[string]any{
						"data": map[string]any{"type": "string", "description": "The same JSON as above, without url"},
						"file": map[string]any{"type": "string", "format": "binary"},
					}),
					"responses": map[string]any{"201": resp(broadcastExample)},
				},
			},
			"/api/devices/{id}/broadcasts/{broadcast}": map[string]any{
				"get": map[string]any{
					"tags":       []any{"Broadcasts"},
					"summary":    "Get a broadcast and its progress",
					"parameters": []any{idParam, broadcastParam},
					"responses":  map[string]any{"200": resp(broadcastExample)},
				},
				"delete": map[string]any{
					"tags":       []any{"Broadcasts"},
					"summary":    "Delete a broadcast that has ended, with its report",
					"parameters": []any{idParam, broadcastParam},
					"responses":  map[string]any{"200": resp(map[string]any{"deleted": true})},
				},
			},
			"/api/devices/{id}/broadcasts/{broadcast}/recipients": map[string]any{
				"get": map[string]any{
					"tags":    []any{"Broadcasts"},
					"summary": "See what happened to each message",
					"parameters": []any{idParam, broadcastParam,
						map[string]any{"name": "status", "in": "query", "description": "Only these", "schema": map[string]any{"type": "string", "enum": []any{"pending", "sent", "delivered", "read", "failed", "skipped"}}},
						map[string]any{"name": "limit", "in": "query", "description": "How many to return, 100 when left out, at most 1000", "schema": map[string]any{"type": "integer"}},
						map[string]any{"name": "offset", "in": "query", "description": "How many to skip", "schema": map[string]any{"type": "integer"}},
					},
					"responses": map[string]any{"200": resp(map[string]any{"recipients": []any{map[string]any{
						"position": 1, "phone": "6281234567890", "values": map[string]any{"name": "Maya", "order": "A-102"},
						"status": "read", "message_id": "ABCD1234EFGH5678", "sent_at": "2026-01-15T09:00:00Z",
					}}})},
				},
			},
			"/api/devices/{id}/broadcasts/{broadcast}/report": map[string]any{
				"get": map[string]any{
					"tags":       []any{"Broadcasts"},
					"summary":    "Download the report as a CSV file",
					"parameters": []any{idParam, broadcastParam},
					"responses": map[string]any{"200": map[string]any{
						"description": "The report",
						"content":     map[string]any{"text/csv": map[string]any{"schema": map[string]any{"type": "string"}}},
					}},
				},
			},
			"/api/devices/{id}/broadcasts/{broadcast}/{action}": map[string]any{
				"post": map[string]any{
					"tags":    []any{"Broadcasts"},
					"summary": "Pause, resume or cancel a broadcast",
					"parameters": []any{idParam, broadcastParam, map[string]any{
						"name": "action", "in": "path", "required": true,
						"schema": map[string]any{"type": "string", "enum": []any{"pause", "resume", "cancel"}},
					}},
					"responses": map[string]any{"200": resp(broadcastExample)},
				},
			},
			"/api/devices/{id}/send/status/text": statusPath("Post a text WhatsApp Status (Story)", jsonBody(map[string]any{
				"text": "Hello world!", "background_color": 4278215167,
			}), idParam),
			"/api/devices/{id}/send/status/image": statusPath("Post a photo WhatsApp Status (Story), as a file or from a link", withUpload(jsonBody(map[string]any{
				"url": "https://example.com/image.jpg", "caption": "Morning view",
			}), statusForm("caption")), idParam),
			"/api/devices/{id}/send/status/video": statusPath("Post an MP4 video WhatsApp Status (Story), as a file or from a link", withUpload(jsonBody(map[string]any{
				"url": "https://example.com/video.mp4", "caption": "Our new store",
			}), statusForm("caption")), idParam),
			"/api/devices/{id}/send/status/audio": statusPath("Post a voice WhatsApp Status (Story): an OGG file with Opus audio, or a link to one", withUpload(jsonBody(map[string]any{
				"url": "https://example.com/voice.ogg", "background_color": 4278215167,
			}), statusForm("background_color")), idParam),
			"/api/devices/{id}/statuses/audience": map[string]any{
				"get": map[string]any{
					"tags":        []any{"Send"},
					"summary":     "See who gets your WhatsApp Statuses",
					"description": "The setting on the phone: `contacts` (all saved contacts), `blacklist` (all except some) or `whitelist` (only some), and how many people that is.",
					"parameters":  []any{idParam},
					"responses":   map[string]any{"200": resp(map[string]any{"setting": "contacts", "recipients": 41})},
				},
			},
			"/api/devices/{id}/statuses": map[string]any{
				"get": map[string]any{
					"tags":        []any{"Send"},
					"summary":     "List your own WhatsApp Statuses",
					"description": "The ones people can still see, the newest first, posted through Relix or on the phone. Download a photo or video with its `id` from the message download endpoint.",
					"parameters":  []any{idParam},
					"responses": map[string]any{"200": resp(map[string]any{"statuses": []any{map[string]any{
						"id": "ABCD1234EFGH5678", "type": "text", "text": "Hello world!", "background_color": 4278215167,
						"time": "2026-01-15T09:00:00Z", "expires_at": "2026-01-16T09:00:00Z",
					}}})},
				},
			},
			"/api/devices/{id}/statuses/{status}": map[string]any{
				"delete": map[string]any{
					"tags":    []any{"Send"},
					"summary": "Delete one of your WhatsApp Statuses for everyone",
					"parameters": []any{idParam, map[string]any{
						"name": "status", "in": "path", "required": true,
						"description": "ID of the status",
						"schema":      map[string]any{"type": "string"},
					}},
					"responses": map[string]any{"200": resp(map[string]any{"deleted": true})},
				},
			},

			// ── Messages ────────────────────────────────────────────────────
			"/api/devices/{id}/message/read": map[string]any{
				"post": map[string]any{
					"tags":       []any{"Messages"},
					"summary":    "Mark a message as read",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"phone": "628987654321", "message_id": "ABCD1234EFGH5678", "sender": "628987654321",
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"status": "ok"}),
					},
				},
			},
			"/api/devices/{id}/message/revoke": map[string]any{
				"post": map[string]any{
					"tags":       []any{"Messages"},
					"summary":    "Delete a message for everyone (revoke)",
					"description": "Deletes your own message. Add `sender` to delete someone else's as a group admin.",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"phone": "628987654321", "message_id": "ABCD1234EFGH5678",
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"status": "revoked"}),
					},
				},
			},
			"/api/devices/{id}/message/react": map[string]any{
				"post": map[string]any{
					"tags":       []any{"Messages"},
					"summary":    "React to a message with an emoji (empty string to remove)",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"phone": "628987654321", "message_id": "ABCD1234EFGH5678",
						"sender": "628987654321", "emoji": "👍",
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"status": "sent"}),
					},
				},
			},
			"/api/devices/{id}/message/edit": map[string]any{
				"post": map[string]any{
					"tags":       []any{"Messages"},
					"summary":    "Edit the text of a previously sent message",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"phone": "628987654321", "message_id": "ABCD1234EFGH5678", "new_text": "Updated message text",
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"status": "sent"}),
					},
				},
			},
			"/api/devices/{id}/message/pin": map[string]any{
				"post": map[string]any{
					"tags":       []any{"Messages"},
					"summary":    "Pin or unpin a message in a chat",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"phone": "6281234567890", "message_id": "ABCDEF1234567890", "pinned": true, "duration": 86400,
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"pinned": true}),
					},
				},
			},
			"/api/devices/{id}/message/star": map[string]any{
				"post": map[string]any{
					"tags":       []any{"Messages"},
					"summary":    "Star or unstar a message",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"phone": "6281234567890", "message_id": "ABCDEF1234567890", "starred": true,
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"starred": true}),
					},
				},
			},
			"/api/devices/{id}/message/{msg_id}/link-image": map[string]any{
				"get": map[string]any{
					"tags":        []any{"Messages"},
					"summary":     "Get the picture of a link preview",
					"description": "For messages whose `link` has `has_image`. The sender's app made the picture.",
					"parameters": []any{idParam, map[string]any{
						"name": "msg_id", "in": "path", "required": true,
						"description": "Message ID from the message history",
						"schema":      map[string]any{"type": "string"},
					}},
					"responses": map[string]any{
						"200": map[string]any{
							"description": "A small JPEG or PNG",
							"content":     map[string]any{"image/jpeg": map[string]any{}},
						},
						"404": map[string]any{"description": "No picture"},
					},
				},
			},
			"/api/devices/{id}/message/{msg_id}/download": map[string]any{
				"get": map[string]any{
					"tags":    []any{"Messages"},
					"summary": "Download the photo, video, audio or file of a message",
					"parameters": []any{idParam, map[string]any{
						"name": "msg_id", "in": "path", "required": true,
						"description": "Message ID from a webhook or the message history",
						"schema":      map[string]any{"type": "string"},
					}},
					"responses": map[string]any{
						"200": map[string]any{
							"description": "Raw media file bytes",
							"content": map[string]any{
								"application/octet-stream": map[string]any{},
							},
						},
						"404": map[string]any{"description": "Message not found"},
					},
				},
			},
			"/api/devices/{id}/message/{msg_id}/info": map[string]any{
				"get": map[string]any{
					"tags":        []any{"Messages"},
					"summary":     "See who received and read a message, and when",
					"description": "For messages sent from this number. `receipts` has the other person, or everyone who was in the group when the message was sent. The times are kept for 30 days, and are missing when they aren't known.",
					"parameters": []any{idParam, map[string]any{
						"name": "msg_id", "in": "path", "required": true,
						"description": "ID of a message from this number",
						"schema":      map[string]any{"type": "string"},
					}},
					"responses": map[string]any{
						"200": resp(map[string]any{
							"id": "ABCD1234EFGH5678", "chat": "120363000000000000@g.us", "status": "delivered", "time": "2026-01-01T09:00:00Z",
							"receipts": []any{
								map[string]any{"jid": "628987654321@s.whatsapp.net", "name": "Budi", "status": "read", "delivered_at": "2026-01-01T09:00:02Z", "read_at": "2026-01-01T09:05:00Z"},
								map[string]any{"jid": "628555000111@s.whatsapp.net", "name": "Sari", "status": "delivered", "delivered_at": "2026-01-01T09:01:00Z"},
							},
						}),
						"404": map[string]any{"description": "No such message from this number"},
					},
				},
			},

			// ── Users ───────────────────────────────────────────────────────
			"/api/devices/{id}/user/avatar": map[string]any{
				"get": map[string]any{
					"tags":    []any{"Users"},
					"summary": "Get profile picture URL (own account if phone omitted)",
					"description": "`phone` can also be the ID of a group. `url` is empty if there is no picture or it is hidden from this number.",
					"parameters": []any{idParam, map[string]any{
						"name": "phone", "in": "query", "required": false,
						"schema":  map[string]any{"type": "string"},
						"example": "628987654321",
					}, map[string]any{
						"name": "preview", "in": "query", "required": false,
						"schema":      map[string]any{"type": "boolean"},
						"description": "Get the small picture, which Relix remembers for up to 6 hours",
					}},
					"responses": map[string]any{
						"200": resp(map[string]any{"url": "https://pps.whatsapp.net/v/..."}),
					},
				},
				"put": map[string]any{
					"tags":    []any{"Users"},
					"summary": "Set own profile photo (multipart, URL, or base64 JSON)",
					"parameters": []any{idParam},
					"requestBody": map[string]any{
						"content": map[string]any{
							"application/json": map[string]any{
								"schema": map[string]any{"type": "object"},
								"example": map[string]any{"url": "https://example.com/photo.jpg"},
							},
							"multipart/form-data": map[string]any{
								"schema": map[string]any{
									"type": "object",
									"properties": map[string]any{
										"file": map[string]any{"type": "string", "format": "binary"},
									},
								},
							},
						},
					},
					"responses": map[string]any{
						"200": resp(map[string]any{"updated": true}),
					},
				},
			},
			"/api/devices/{id}/user/about": map[string]any{
				"put": map[string]any{
					"tags":        []any{"Users"},
					"summary":     "Set the About / bio text for own account",
					"parameters":  []any{idParam},
					"requestBody": jsonBody(map[string]any{"text": "Available for messages"}),
					"responses": map[string]any{
						"200": resp(map[string]any{"updated": true}),
					},
				},
			},
			"/api/devices/{id}/user/check": map[string]any{
				"post": map[string]any{
					"tags":        []any{"Users"},
					"summary":     "Check if phone numbers are registered on WhatsApp",
					"parameters":  []any{idParam},
					"requestBody": jsonBody(map[string]any{"phones": []any{"628111222333", "628444555666"}}),
					"responses": map[string]any{
						"200": resp([]any{
							map[string]any{"phone": "628111222333", "is_on_whatsapp": true, "jid": "628111222333@s.whatsapp.net"},
							map[string]any{"phone": "628444555666", "is_on_whatsapp": false, "jid": ""},
						}),
					},
				},
			},
			"/api/devices/{id}/user/info": map[string]any{
				"post": map[string]any{
					"tags":        []any{"Users"},
					"summary":     "Get contact info (profile picture URL)",
					"parameters":  []any{idParam},
					"requestBody": jsonBody(map[string]any{"phone": "628987654321"}),
					"responses": map[string]any{
						"200": resp([]any{
							map[string]any{"phone": "628987654321", "picture_url": "https://..."},
						}),
					},
				},
			},
			"/api/devices/{id}/user/block": map[string]any{
				"post": map[string]any{
					"tags":        []any{"Users"},
					"summary":     "Block or unblock a contact",
					"parameters":  []any{idParam},
					"requestBody": jsonBody(map[string]any{"phone": "628987654321", "action": "block"}), // action: "block" or "unblock"
					"responses": map[string]any{
						"200": resp(map[string]any{"status": "ok"}),
					},
				},
			},
			"/api/devices/{id}/user/presence/subscribe": map[string]any{
				"post": map[string]any{
					"tags":        []any{"Users"},
					"summary":     "Subscribe to online/offline presence updates for a contact",
					"parameters":  []any{idParam},
					"requestBody": jsonBody(map[string]any{"phone": "628987654321"}),
					"responses": map[string]any{
						"200": resp(map[string]any{"status": "subscribed"}),
					},
				},
			},
			"/api/devices/{id}/user/blocklist": map[string]any{
				"get": map[string]any{
					"tags":       []any{"Users"},
					"summary":    "List all blocked contacts for a device",
					"parameters": []any{idParam},
					"responses": map[string]any{
						"200": resp(map[string]any{"blocked": []any{"628987654321", "628111222333"}}),
					},
				},
			},
			"/api/devices/{id}/user/privacy": map[string]any{
				"get": map[string]any{
					"tags":       []any{"Users"},
					"summary":    "Get current privacy settings",
					"parameters": []any{idParam},
					"responses": map[string]any{
						"200": resp(map[string]any{
							"last_seen":     "contacts",
							"profile":       "contacts",
							"status":        "contacts",
							"online":        "all",
							"read_receipts": "all",
							"group_add":     "contacts",
							"call_add":      "all",
							"messages":      "all",
						}),
					},
				},
				"put": map[string]any{
					"tags":       []any{"Users"},
					"summary":    "Update privacy settings (only provided fields are changed)",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"last_seen":     "contacts", // all | contacts | contact_blacklist | none
						"profile":       "contacts", // all | contacts | contact_blacklist | none
						"status":        "contacts", // all | contacts | contact_blacklist | none
						"online":        "all",      // all | match_last_seen
						"read_receipts": "all",      // all | none
						"group_add":     "contacts", // all | contacts | contact_blacklist | none
						"call_add":      "all",      // all | known
						"messages":      "all",      // all | contacts
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{
							"last_seen":     "contacts",
							"profile":       "contacts",
							"status":        "contacts",
							"online":        "all",
							"read_receipts": "all",
							"group_add":     "contacts",
							"call_add":      "all",
							"messages":      "all",
						}),
					},
				},
			},

			// ── Groups ──────────────────────────────────────────────────────
			"/api/devices/{id}/group": map[string]any{
				"get": map[string]any{
					"tags":    []any{"Groups"},
					"summary": "Get group info",
					"parameters": []any{idParam, map[string]any{
						"name": "jid", "in": "query", "required": true,
						"schema":  map[string]any{"type": "string"},
						"example": "120363000000000001@g.us",
					}},
					"responses": map[string]any{
						"200": resp(map[string]any{
							"JID": "120363000000000001@g.us", "Name": "My Group",
							"OwnerJID": "628123456789@s.whatsapp.net",
							"Participants": []any{
								map[string]any{"JID": "628123456789@s.whatsapp.net", "PhoneNumber": "628123456789@s.whatsapp.net", "IsAdmin": true, "Name": "Sari", "Labels": []any{}},
								map[string]any{"JID": "628987654321@s.whatsapp.net", "PhoneNumber": "628987654321@s.whatsapp.net", "IsAdmin": false, "Name": "Budi", "Labels": []any{}},
							},
						}),
					},
				},
				"post": map[string]any{
					"tags":    []any{"Groups"},
					"summary": "Create a new group",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"name": "My New Group", "participants": []any{"628987654321", "628111222333"},
					}),
					"responses": map[string]any{
						"201": resp(map[string]any{"JID": "120363000000000001@g.us", "Name": "My New Group"}),
					},
				},
			},
			"/api/devices/{id}/group/list": map[string]any{
				"get": map[string]any{
					"tags":       []any{"Groups"},
					"summary":    "List all groups the device is a member of",
					"parameters": []any{idParam},
					"responses": map[string]any{
						"200": resp(map[string]any{"groups": []any{
							map[string]any{"jid": "120363000000000001@g.us", "name": "My Group"},
						}}),
					},
				},
			},
			"/api/devices/{id}/group/participants": map[string]any{
				"post": map[string]any{
					"tags":    []any{"Groups"},
					"summary": "Add, remove, promote, or demote group participants",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"jid": "120363000000000001@g.us", "action": "add", // action: add|remove|promote|demote
						"participants": []any{"628444555666"},
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"status": "ok"}),
					},
				},
			},
			"/api/devices/{id}/group/join": map[string]any{
				"post": map[string]any{
					"tags":        []any{"Groups"},
					"summary":     "Join a group via invite link",
					"parameters":  []any{idParam},
					"requestBody": jsonBody(map[string]any{"link": "https://chat.whatsapp.com/XXXXXXXXXXXXXXXXXX"}),
					"responses": map[string]any{
						"200": resp(map[string]any{"jid": "120363000000000001@g.us"}),
					},
				},
			},
			"/api/devices/{id}/group/leave": map[string]any{
				"post": map[string]any{
					"tags":        []any{"Groups"},
					"summary":     "Leave a group",
					"parameters":  []any{idParam},
					"requestBody": jsonBody(map[string]any{"jid": "120363000000000001@g.us"}),
					"responses": map[string]any{
						"200": resp(map[string]any{"status": "ok"}),
					},
				},
			},
			"/api/devices/{id}/group/name": map[string]any{
				"put": map[string]any{
					"tags":    []any{"Groups"},
					"summary": "Rename a group",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"group_jid": "120363000000000001@g.us", "name": "New Group Name",
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"updated": true}),
					},
				},
			},
			"/api/devices/{id}/group/description": map[string]any{
				"put": map[string]any{
					"tags":    []any{"Groups"},
					"summary": "Set group description / topic",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"group_jid": "120363000000000001@g.us", "description": "Project updates only.",
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"updated": true}),
					},
				},
			},
			"/api/devices/{id}/group/icon": map[string]any{
				"put": map[string]any{
					"tags":    []any{"Groups"},
					"summary": "Set group photo (multipart, URL, or base64 JSON)",
					"parameters": []any{idParam, map[string]any{
						"name": "group_jid", "in": "query", "required": true,
						"schema":  map[string]any{"type": "string"},
						"example": "120363000000000001@g.us",
					}},
					"requestBody": withUpload(jsonBody(map[string]any{"url": "https://example.com/icon.jpg"}), map[string]any{
						"file": map[string]any{"type": "string", "format": "binary"},
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"updated": true}),
					},
				},
			},
			"/api/devices/{id}/group/settings": map[string]any{
				"put": map[string]any{
					"tags":    []any{"Groups"},
					"summary": "Set announce-only or locked mode for a group",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"group_jid": "120363000000000001@g.us", "announce": true, "locked": false,
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"updated": true}),
					},
				},
			},
			"/api/devices/{id}/group/invite-link": map[string]any{
				"get": map[string]any{
					"tags":    []any{"Groups"},
					"summary": "Get (or revoke+regenerate) group invite link",
					"parameters": []any{idParam,
						map[string]any{
							"name": "group_jid", "in": "query", "required": true,
							"schema":  map[string]any{"type": "string"},
							"example": "120363000000000001@g.us",
						},
						map[string]any{
							"name": "reset", "in": "query", "required": false,
							"description": "Set to true to revoke current link and get a new one",
							"schema":      map[string]any{"type": "boolean"},
						},
					},
					"responses": map[string]any{
						"200": resp(map[string]any{"link": "https://chat.whatsapp.com/XXXXXXXXXXXXXXXXXX"}),
					},
				},
			},

			// ── Scheduled ───────────────────────────────────────────────────
			"/api/devices/{id}/scheduled": map[string]any{
				"post": map[string]any{
					"tags":    []any{"Scheduled"},
					"summary": "Schedule a message for future delivery",
					"description": "When the number is offline at that time, it is sent as soon as it is back, up to 24 hours late. After that, or when WhatsApp refuses it, `status` is `failed` and `error` says why.",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"phone": "6281234567890", "message": "Don't forget our meeting!",
						"scheduled_at": "2026-01-15T09:00:00Z",
					}),
					"responses": map[string]any{
						"201": resp(map[string]any{
							"id": "550e8400-e29b-41d4-a716-446655440000",
							"device_id": "628123456789", "phone": "6281234567890",
							"message": "Don't forget our meeting!", "status": "pending",
							"scheduled_at": "2026-01-15T09:00:00Z",
						}),
					},
				},
				"get": map[string]any{
					"tags":       []any{"Scheduled"},
					"summary":    "List all scheduled messages for a device",
					"parameters": []any{idParam},
					"responses": map[string]any{
						"200": resp(map[string]any{"scheduled": []any{}}),
					},
				},
			},
			"/api/scheduled/{id}": map[string]any{
				"delete": map[string]any{
					"tags":    []any{"Scheduled"},
					"summary": "Cancel a pending scheduled message",
					"parameters": []any{map[string]any{
						"name": "id", "in": "path", "required": true,
						"description": "Scheduled message ID",
						"schema":      map[string]any{"type": "string"},
					}},
					"responses": map[string]any{
						"200": resp(map[string]any{"cancelled": true}),
					},
				},
			},

			"/api/devices/{id}/repeating": map[string]any{
				"post": map[string]any{
					"tags":        []any{"Scheduled"},
					"summary":     "Repeat a message daily, weekly or monthly",
					"description": "`weekly` needs `weekdays`, `monthly` needs `day` (1 to 31; shorter months use their last day). Without `time_zone`, the time is that of the server. It never ends unless you set `end_date`, the last day, or `max_sent`, the number of messages.",
					"parameters":  []any{idParam},
					"requestBody": jsonBody(repeatingRequest),
					"responses":   map[string]any{"201": resp(repeatingExample), "400": map[string]any{"description": "Something is missing or it would never be sent"}},
				},
				"get": map[string]any{
					"tags":       []any{"Scheduled"},
					"summary":    "List repeating messages",
					"parameters": []any{idParam},
					"responses":  map[string]any{"200": resp(map[string]any{"repeating": []any{repeatingExample}})},
				},
			},
			"/api/devices/{id}/repeating/preview": map[string]any{
				"post": map[string]any{
					"tags":        []any{"Scheduled"},
					"summary":     "See the next 3 times of a rule, without saving it",
					"parameters":  []any{idParam},
					"requestBody": jsonBody(map[string]any{"repeat": "monthly", "day": 31, "time": "09:00", "time_zone": "Asia/Jakarta"}),
					"responses":   map[string]any{"200": resp(map[string]any{"next": []any{"2026-01-31T02:00:00Z", "2026-02-28T02:00:00Z", "2026-03-31T02:00:00Z"}})},
				},
			},
			"/api/devices/{id}/repeating/{repeating}": map[string]any{
				"get": map[string]any{
					"tags":       []any{"Scheduled"},
					"summary":    "Get a repeating message",
					"parameters": []any{idParam, repeatingParam},
					"responses":  map[string]any{"200": resp(repeatingExample)},
				},
				"put": map[string]any{
					"tags":        []any{"Scheduled"},
					"summary":     "Change a repeating message",
					"description": "Send everything, not only what changes. One that had finished starts again; a paused one stays paused.",
					"parameters":  []any{idParam, repeatingParam},
					"requestBody": jsonBody(repeatingRequest),
					"responses":   map[string]any{"200": resp(repeatingExample)},
				},
				"delete": map[string]any{
					"tags":       []any{"Scheduled"},
					"summary":    "Delete a repeating message and its history",
					"parameters": []any{idParam, repeatingParam},
					"responses":  map[string]any{"200": resp(map[string]any{"deleted": true})},
				},
			},
			"/api/devices/{id}/repeating/{repeating}/runs": map[string]any{
				"get": map[string]any{
					"tags":        []any{"Scheduled"},
					"summary":     "See how each time went",
					"description": "The last 100, newest first. `status` is `sent`, `failed` or `skipped`, and `error` says why.",
					"parameters":  []any{idParam, repeatingParam},
					"responses":   map[string]any{"200": resp(map[string]any{"runs": []any{map[string]any{"due_at": "2026-01-12T02:00:00Z", "status": "sent", "done_at": "2026-01-12T02:00:11Z"}}})},
				},
			},
			"/api/devices/{id}/repeating/{repeating}/{action}": map[string]any{
				"post": map[string]any{
					"tags":    []any{"Scheduled"},
					"summary": "Pause, resume or skip the next time",
					"parameters": []any{idParam, repeatingParam, map[string]any{
						"name": "action", "in": "path", "required": true,
						"schema": map[string]any{"type": "string", "enum": []any{"pause", "resume", "skip"}},
					}},
					"responses": map[string]any{"200": resp(repeatingExample), "409": map[string]any{"description": "It isn't active, or not paused"}},
				},
			},

			// ── Queue ────────────────────────────────────────────────────────
			"/api/devices/{id}/queue": map[string]any{
				"post": map[string]any{
					"tags":        []any{"Queue"},
					"summary":     "Enqueue a message for persistent delivery with retry",
					"parameters":  []any{idParam},
					"requestBody": jsonBody(map[string]any{"phone": "628987654321", "message": "Hello from the queue!"}),
					"responses": map[string]any{
						"201": resp(map[string]any{
							"id": "550e8400-e29b-41d4-a716-446655440000",
							"device_id": "628123456789", "phone": "628987654321",
							"message": "Hello from the queue!", "status": "pending",
							"retry_count": 0, "max_retries": 5,
							"created_at": "2026-01-15T09:00:00Z", "next_retry": "2026-01-15T09:00:00Z",
						}),
					},
				},
				"get": map[string]any{
					"tags":       []any{"Queue"},
					"summary":    "List all queued messages for a device",
					"parameters": []any{idParam},
					"responses": map[string]any{
						"200": resp(map[string]any{"queued": []any{}}),
					},
				},
			},
			"/api/queue/{id}": map[string]any{
				"delete": map[string]any{
					"tags":    []any{"Queue"},
					"summary": "Cancel a pending queued message",
					"parameters": []any{map[string]any{
						"name": "id", "in": "path", "required": true,
						"description": "Queue entry ID",
						"schema":      map[string]any{"type": "string"},
					}},
					"responses": map[string]any{
						"200": resp(map[string]any{"cancelled": true}),
					},
				},
			},

			// ── Newsletter ───────────────────────────────────────────────────
			"/api/devices/{id}/newsletter": map[string]any{
				"get": map[string]any{
					"tags":       []any{"Newsletter"},
					"summary":    "List subscribed newsletters (WhatsApp channels)",
					"parameters": []any{idParam},
					"responses": map[string]any{
						"200": resp(map[string]any{"newsletters": []any{}}),
					},
				},
			},
			"/api/devices/{id}/newsletter/{jid}": map[string]any{
				"get": map[string]any{
					"tags":    []any{"Newsletter"},
					"summary": "Get info about a specific newsletter",
					"parameters": []any{idParam, map[string]any{
						"name": "jid", "in": "path", "required": true,
						"schema":  map[string]any{"type": "string"},
						"example": "120363000000000001@newsletter",
					}},
					"responses": map[string]any{
						"200": resp(map[string]any{}),
					},
				},
			},
			"/api/devices/{id}/newsletter/follow": map[string]any{
				"post": map[string]any{
					"tags":    []any{"Newsletter"},
					"summary": "Follow or unfollow a newsletter",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"jid": "120363000000000001@newsletter", "follow": true,
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"status": "ok"}),
					},
				},
			},
			"/api/devices/{id}/newsletter/mute": map[string]any{
				"post": map[string]any{
					"tags":    []any{"Newsletter"},
					"summary": "Mute or unmute a newsletter",
					"parameters": []any{idParam},
					"requestBody": jsonBody(map[string]any{
						"jid": "120363000000000001@newsletter", "muted": true,
					}),
					"responses": map[string]any{
						"200": resp(map[string]any{"status": "ok"}),
					},
				},
			},

			// ── Proxy ────────────────────────────────────────────────────────
			"/api/devices/{id}/proxy": map[string]any{
				"get": map[string]any{
					"tags":       []any{"Proxy"},
					"summary":    "Get proxy settings for a device",
					"parameters": []any{idParam},
					"responses": map[string]any{
						"200": resp(map[string]any{
							"device_id": "628123456789", "proxy_url": "http://user:pass@proxy.example.com:8080",
						}),
					},
				},
				"put": map[string]any{
					"tags":        []any{"Proxy"},
					"summary":     "Set or clear the proxy for a device (empty string to clear)",
					"parameters":  []any{idParam},
					"requestBody": jsonBody(map[string]any{"proxy_url": "http://user:pass@proxy.example.com:8080"}),
					"responses": map[string]any{
						"200": resp(map[string]any{"status": "ok"}),
					},
				},
			},

			// ── Keys ─────────────────────────────────────────────────────────
			"/api/devices/{id}/keys": map[string]any{
				"post": map[string]any{
					"tags":        []any{"Keys"},
					"summary":     "Create a device-scoped API key (global key required)",
					"parameters":  []any{idParam},
					"requestBody": jsonBody(map[string]any{"label": "my-service"}),
					"responses": map[string]any{
						"201": resp(map[string]any{
							"key": "abc123...", "device_id": "628123456789", "label": "my-service",
						}),
					},
				},
				"get": map[string]any{
					"tags":       []any{"Keys"},
					"summary":    "List all API keys for a device (global key required)",
					"parameters": []any{idParam},
					"responses": map[string]any{
						"200": resp(map[string]any{"keys": []any{}}),
					},
				},
			},
			// ── AI ──────────────────────────────────────────────────────────
			"/api/devices/{id}/chats": map[string]any{
				"get": map[string]any{
					"tags":        []any{"History"},
					"summary":     "List the chats, the most recent first",
					"description": "`name` comes from the contacts of the linked phone. Status updates and channels are not listed.",
					"parameters":  []any{idParam},
					"responses": map[string]any{"200": resp(map[string]any{"chats": []any{map[string]any{
						"chat": "628987654321@s.whatsapp.net", "name": "Budi", "custom_name": "", "labels": []any{labelExample}, "pinned": true, "archived": false, "muted": false, "unread": 1, "last_message": messageExample,
					}}})},
				},
			},
			"/api/devices/{id}/stickers": map[string]any{
				"get": map[string]any{
					"tags":        []any{"Messages"},
					"summary":     "List the favorite and recently used stickers",
					"description": "`favorites` are the ones on the phone, and `recent` the last 60 sent from this number. The first request reads the favorites from WhatsApp; while `loading` is true, ask again in a moment for the rest.",
					"parameters":  []any{idParam},
					"responses":   map[string]any{"200": resp(map[string]any{"favorites": []any{stickerExample}, "recent": []any{stickerExample}, "loading": false})},
				},
			},
			"/api/devices/{id}/stickers/{sticker}": map[string]any{
				"get": map[string]any{
					"tags":    []any{"Messages"},
					"summary": "Get the file of a sticker",
					"parameters": []any{idParam, map[string]any{
						"name": "sticker", "in": "path", "required": true,
						"description": "The ID from the list of stickers",
						"schema":      map[string]any{"type": "string"},
					}},
					"responses": map[string]any{
						"200": map[string]any{
							"description": "The sticker as WebP",
							"content":     map[string]any{"image/webp": map[string]any{}},
						},
					},
				},
			},
			"/api/devices/{id}/contacts": map[string]any{
				"get": map[string]any{
					"tags":        []any{"Users"},
					"summary":     "List the contacts",
					"description": "The people in the phone's address book (`saved`) and those named or labelled in Relix, by name. To add or rename someone in Relix, use `PUT /api/devices/{id}/chats/{jid}`.",
					"parameters": []any{idParam, map[string]any{
						"name": "all", "in": "query", "required": false,
						"description": "Also people who aren't saved but whose WhatsApp name is known, such as group members",
						"schema":      map[string]any{"type": "boolean"},
					}},
					"responses": map[string]any{"200": resp(map[string]any{"contacts": []any{map[string]any{
						"jid": "628987654321@s.whatsapp.net", "phone": "628987654321", "name": "Budi (reseller)", "custom_name": "Budi (reseller)", "labels": []any{labelExample}, "saved": true,
					}}})},
				},
			},
			"/api/devices/{id}/chats/{jid}": map[string]any{
				"put": map[string]any{
					"tags":        []any{"History"},
					"summary":     "Name, label, pin or archive a chat",
					"description": "`name` and `labels` exist only in Relix. `pinned` and `archived` also change on the phone, so the number has to be connected. The other person sees none of it. Fields you leave out keep their value. `labels` is the full list of label IDs. An empty `name` brings back the name from WhatsApp. Archiving a chat unpins it, and pinning takes it out of the archive. WhatsApp allows 3 pinned chats, or 20 with WhatsApp Plus.",
					"parameters":  []any{idParam, chatParam},
					"requestBody": jsonBody(map[string]any{"name": "Budi (reseller)", "labels": []any{labelExample["id"]}, "pinned": true, "archived": false}),
					"responses":   map[string]any{"200": resp(map[string]any{"custom_name": "Budi (reseller)", "labels": []any{labelExample}, "pinned": true, "archived": false, "muted": false})},
				},
				"delete": map[string]any{
					"tags":        []any{"History"},
					"summary":     "Delete a chat",
					"description": "Deletes the whole chat in Relix and on this number's own WhatsApp, so the number has to be connected. The other person keeps their messages. The name and labels in Relix stay. This can't be undone.",
					"parameters":  []any{idParam, chatParam},
					"responses":   map[string]any{"200": resp(`{"status":"ok"}`)},
				},
			},
			"/api/labels": map[string]any{
				"get": map[string]any{
					"tags":      []any{"History"},
					"summary":   "List the labels for chats",
					"responses": map[string]any{"200": resp(map[string]any{"labels": []any{labelExample}})},
				},
				"post": map[string]any{
					"tags":        []any{"History"},
					"summary":     "Create a label",
					"description": "`color` is blue, teal, green, yellow, orange, pink, purple or gray.",
					"requestBody": jsonBody(map[string]any{"name": "Paid", "color": "green"}),
					"responses":   map[string]any{"200": resp(labelExample)},
				},
			},
			"/api/labels/{label}": map[string]any{
				"put": map[string]any{
					"tags":        []any{"History"},
					"summary":     "Change a label",
					"parameters":  []any{labelParam},
					"requestBody": jsonBody(map[string]any{"name": "Paid", "color": "green"}),
					"responses":   map[string]any{"200": resp(labelExample)},
				},
				"delete": map[string]any{
					"tags":       []any{"History"},
					"summary":    "Delete a label, also from the chats that have it",
					"parameters": []any{labelParam},
					"responses":  map[string]any{"200": resp(`{"status":"ok"}`)},
				},
			},
			"/api/devices/{id}/chats/{jid}/messages": map[string]any{
				"get": map[string]any{
					"tags":        []any{"History"},
					"summary":     "Read the messages of a chat",
					"description": "Returns the latest messages in the order they were sent. For the ones before that, pass the ID of the first message as `before` while `has_more` is true. `type` is text, image, video, audio, document, sticker, location, contact or poll. `status` tells how far a message from this number got: sent, delivered or read. In groups it is what every member has reached.",
					"parameters": []any{idParam, chatParam, map[string]any{
						"name": "before", "in": "query", "required": false,
						"description": "Only messages sent before the one with this ID",
						"schema":      map[string]any{"type": "string"},
					}, map[string]any{
						"name": "limit", "in": "query", "required": false,
						"description": "1 to 200, 50 when left out",
						"schema":      map[string]any{"type": "integer"},
					}},
					"responses": map[string]any{"200": resp(map[string]any{"messages": []any{messageExample}, "has_more": false})},
				},
			},
			"/api/devices/{id}/chats/{jid}/read": map[string]any{
				"post": map[string]any{
					"tags":        []any{"History"},
					"summary":     "Reset the unread count of a chat",
					"description": "Only in Relix; the sender sees nothing. Use `/message/read` to send a read receipt.",
					"parameters":  []any{idParam, chatParam},
					"responses":   map[string]any{"200": resp(`{"status":"ok"}`)},
				},
			},
			"/api/devices/{id}/chats/{jid}/history": map[string]any{
				"post": map[string]any{
					"tags":        []any{"History"},
					"summary":     "Ask the phone for older messages",
					"description": "The phone sends about 50 messages from before the oldest stored one. It answers later, and only while it is online; the WebSocket event `history` tells when. Messages older than the retention period are not stored.",
					"parameters":  []any{idParam, chatParam},
					"responses": map[string]any{
						"202": resp(`{"status":"requested"}`),
						"409": map[string]any{"description": "The chat has no stored message to look back from"},
					},
				},
			},
			"/api/stats": map[string]any{
				"get": map[string]any{
					"tags":        []any{"History"},
					"summary":     "Count sent and received messages",
					"description": "Counts the saved messages of all numbers, also those sent from the phone, without status updates. `saved` is `false` when messages are not saved; the counts then start with the server and go back a day at most.",
					"parameters": []any{map[string]any{
						"name": "since", "in": "query", "description": "Count from this time on, midnight on the server when left out",
						"schema": map[string]any{"type": "string", "format": "date-time"},
					}},
					"responses": map[string]any{
						"200": resp(map[string]any{"since": "2026-01-15T00:00:00+07:00", "sent": 42, "received": 87, "saved": true}),
						"400": map[string]any{"description": "`since` is not a time"},
					},
				},
			},
			"/api/link-previews": map[string]any{
				"get": map[string]any{
					"tags":      []any{"Messages"},
					"summary":   "See whether sent links get a preview",
					"responses": map[string]any{"200": resp(map[string]any{"enabled": true})},
				},
				"put": map[string]any{
					"tags":        []any{"Messages"},
					"summary":     "Turn previews for sent links on or off",
					"description": "When on, Relix opens the first link of a text message you send, to show its title, description and picture. That site then sees the address of this server.",
					"requestBody": jsonBody(map[string]any{"enabled": true}),
					"responses":   map[string]any{"200": resp(map[string]any{"enabled": true})},
				},
			},
			"/api/history": map[string]any{
				"get": map[string]any{
					"tags":      []any{"History"},
					"summary":   "Get how long messages are kept",
					"responses": map[string]any{"200": resp(map[string]any{"save": true, "days": 30})},
				},
				"put": map[string]any{
					"tags":        []any{"History"},
					"summary":     "Change how long messages are kept",
					"description": "Older messages are deleted at once. `days` 0 keeps them forever. `save` false deletes everything stored and keeps new messages in memory for a day at most.",
					"requestBody": jsonBody(map[string]any{"save": true, "days": 30}),
					"responses":   map[string]any{"200": resp(map[string]any{"save": true, "days": 30})},
				},
			},
			"/api/integrations": map[string]any{
				"get": map[string]any{
					"tags":        []any{"Integrations"},
					"summary":     "Get the webhook, Chatwoot and n8n settings",
					"description": "The webhook secret and the API keys are never returned. Chatwoot posts agents' answers to `chatwoot.webhook_path`; keep it secret.",
					"responses":   map[string]any{"200": resp(integrationsExample)},
				},
				"put": map[string]any{
					"tags":        []any{"Integrations"},
					"summary":     "Change the webhook, Chatwoot and n8n settings",
					"description": "Fields you leave out keep their value. An empty URL turns that part off. `webhook.events` can hold `message`, `message_sent`, `message_edited`, `message_deleted`, `reaction`, `poll_vote`, `receipt`, `presence`, `group`, `call` and `connection`; empty means `message` and `presence`. Changing the URL of Chatwoot or n8n clears its saved `api_key`, so send the new one along. `chatwoot.api_key` is the access token of a Chatwoot user, and the inbox has to be of the type API; Relix checks both when they change.",
					"requestBody": jsonBody(map[string]any{
						"webhook": map[string]any{"url": "https://app.com/webhook", "secret": "your-signing-secret", "events": []any{"message"}},
					}),
					"responses": map[string]any{"200": resp(integrationsExample)},
				},
			},
			"/api/integrations/webhook/preview": map[string]any{
				"post": map[string]any{
					"tags":        []any{"Integrations"},
					"summary":     "See what a webhook template makes of an event",
					"description": "Uses example data and sends nothing. Without a `template`, `body` is the standard JSON. `fields` are the template fields this event fills in.",
					"requestBody": jsonBody(map[string]any{"event": "message", "template": `{"text": {{json .Message}}}`}),
					"responses":   map[string]any{"200": resp(map[string]any{"body": `{"text": "Hello!"}`, "fields": []any{"Event", "MessageID", "DeviceID", "From", "Message", "Time"}})},
				},
			},
			"/api/ai": map[string]any{
				"get": map[string]any{
					"tags":        []any{"AI"},
					"summary":     "Get the AI reply settings and status",
					"description": "The API key and header values are never returned.",
					"responses":   map[string]any{"200": resp(aiExample)},
				},
				"put": map[string]any{
					"tags":        []any{"AI"},
					"summary":     "Change the AI reply settings",
					"description": "Fields you leave out keep their value. Changing `provider` or `base_url` clears the saved `api_key`, so send the new one along.",
					"requestBody": jsonBody(map[string]any{
						"system_prompt": "You answer customers of a shoe store. Keep it short and friendly.",
						"skip_groups":   true,
					}),
					"responses": map[string]any{"200": resp(aiExample)},
				},
				"delete": map[string]any{
					"tags":      []any{"AI"},
					"summary":   "Turn AI replies off and forget the settings and the key",
					"responses": map[string]any{"200": resp(aiExample)},
				},
			},
			"/api/ai/test": map[string]any{
				"post": map[string]any{
					"tags":        []any{"AI"},
					"summary":     "Try the AI without sending a WhatsApp message",
					"description": "Uses your AI provider for real. Add `settings` with any fields of `PUT /api/ai` to try them before saving.",
					"requestBody": jsonBody(map[string]any{
						"messages": []any{map[string]any{"role": "user", "content": "Hi, are you open today?"}},
					}),
					"responses": map[string]any{"200": resp(map[string]any{"reply": "Hi! Yes, we're open until 9 pm.", "ms": 850})},
				},
			},
			"/api/ai/skills": map[string]any{
				"get": map[string]any{
					"tags":      []any{"AI"},
					"summary":   "List the AI skills",
					"responses": map[string]any{"200": resp(map[string]any{"skills": []any{skillExample}})},
				},
				"post": map[string]any{
					"tags":        []any{"AI"},
					"summary":     "Create an AI skill",
					"description": "Something the AI should know or do, used in all chats with `all_chats` and otherwise only in the chats that choose it.",
					"requestBody": jsonBody(skillBody),
					"responses":   map[string]any{"200": resp(skillExample)},
				},
			},
			"/api/ai/skills/{skill}": map[string]any{
				"put": map[string]any{
					"tags":        []any{"AI"},
					"summary":     "Replace an AI skill",
					"parameters":  []any{skillParam},
					"requestBody": jsonBody(skillBody),
					"responses":   map[string]any{"200": resp(skillExample)},
				},
				"delete": map[string]any{
					"tags":       []any{"AI"},
					"summary":    "Delete an AI skill, also from the chats that use it",
					"parameters": []any{skillParam},
					"responses":  map[string]any{"200": resp(`{"status":"ok"}`)},
				},
			},
			"/api/devices/{id}/chats/{jid}/ai": map[string]any{
				"get": map[string]any{
					"tags":       []any{"AI"},
					"summary":    "Get how the AI behaves in a chat",
					"parameters": []any{idParam, chatParam},
					"responses":  map[string]any{"200": resp(chatAIExample)},
				},
				"put": map[string]any{
					"tags":        []any{"AI"},
					"summary":     "Change how the AI behaves in a chat",
					"description": "Fields you leave out keep their value. `reply` is `default`, `always` or `never`. `skills` is the full list of skill IDs, besides the skills for all chats.",
					"parameters":  []any{idParam, chatParam},
					"requestBody": jsonBody(chatAIExample),
					"responses":   map[string]any{"200": resp(chatAIExample)},
				},
			},
			"/api/keys/{key}": map[string]any{
				"delete": map[string]any{
					"tags":    []any{"Keys"},
					"summary": "Revoke a device API key (global key required)",
					"parameters": []any{map[string]any{
						"name": "key", "in": "path", "required": true,
						"description": "The API key to revoke",
						"schema":      map[string]any{"type": "string"},
					}},
					"responses": map[string]any{
						"200": resp(map[string]any{"revoked": true}),
					},
				},
			},
		},
	}
	addQuoteFields(spec["paths"].(map[string]any))
	return spec
}

// addQuoteFields documents replying for everything that can be sent as a reply.
func addQuoteFields(paths map[string]any) {
	for _, kind := range []string{"media", "image", "video", "audio", "document", "sticker", "location", "contact", "poll", "mention"} {
		post := paths["/api/devices/{id}/send/"+kind].(map[string]any)["post"].(map[string]any)
		text, _ := post["description"].(string)
		post["description"] = strings.TrimSpace(text + " To reply to a message, add its ID as `quoted_id` and its sender as `quoted_sender`.")
		for contentType, content := range post["requestBody"].(map[string]any)["content"].(map[string]any) {
			if contentType == "application/json" {
				example := content.(map[string]any)["example"].(map[string]any)
				example["quoted_id"], example["quoted_sender"] = "", ""
				continue
			}
			fields := content.(map[string]any)["schema"].(map[string]any)["properties"].(map[string]any)
			fields["quoted_id"], fields["quoted_sender"] = map[string]any{"type": "string"}, map[string]any{"type": "string"}
		}
	}
}


// resp builds a 200 OK response object with a JSON example.
func resp(example any) map[string]any {
	return map[string]any{
		"description": "OK",
		"content": map[string]any{
			"application/json": map[string]any{
				"schema":  map[string]any{"type": "object"},
				"example": example,
			},
		},
	}
}

// jsonBody builds a requestBody with a JSON content type and example.
func jsonBody(example any) map[string]any {
	return map[string]any{
		"required": true,
		"content": map[string]any{
			"application/json": map[string]any{
				"schema":  map[string]any{"type": "object"},
				"example": example,
			},
		},
	}
}

// withUpload adds a multipart form with the given fields to a jsonBody.
func statusPath(summary string, body, id map[string]any) map[string]any {
	return map[string]any{"post": map[string]any{
		"tags":        []any{"Send"},
		"summary":     summary,
		"description": "Everyone the phone shares statuses with can see it. `only` limits it to these phone numbers, and `except` leaves these out; use at most one. They have to be saved contacts of the phone.",
		"parameters":  []any{id},
		"requestBody": body,
		"responses": map[string]any{"200": map[string]any{
			"description": "OK",
			"content":     map[string]any{"application/json": map[string]any{"example": map[string]any{"sent": true, "message_id": "ABCD1234EFGH5678"}}},
		}},
	}}
}

// statusForm is the upload form of a status, with one field besides the file and the audience.
func statusForm(field string) map[string]any {
	return map[string]any{
		"file":   map[string]any{"type": "string", "format": "binary"},
		field:    map[string]any{"type": "string"},
		"only":   map[string]any{"type": "string", "description": "Phone numbers, separated by commas"},
		"except": map[string]any{"type": "string", "description": "Phone numbers, separated by commas"},
	}
}

func withUpload(body, fields map[string]any) map[string]any {
	body["content"].(map[string]any)["multipart/form-data"] = map[string]any{
		"schema": map[string]any{"type": "object", "properties": fields},
	}
	return body
}

var broadcastParam = map[string]any{
	"name": "broadcast", "in": "path", "required": true,
	"description": "ID of the broadcast",
	"schema":      map[string]any{"type": "string"},
}

var broadcastExample = map[string]any{
	"id": "7d3c1c1e-55b3-4c0f-9f0b-6a2f4e1c9a11", "name": "October orders",
	"message": "Hi {name}, order {order} is on its way.", "status": "running",
	"settings": map[string]any{
		"min_delay": 5, "max_delay": 15, "daily_limit": 200,
		"send_from": "08:00", "send_until": "20:00", "time_zone": "Asia/Jakarta",
	},
	"total": 120, "counts": map[string]any{"pending": 75, "sent": 10, "delivered": 15, "read": 18, "failed": 0, "skipped": 2},
	"next_at": "2026-01-15T09:00:12Z", "created_at": "2026-01-15T08:45:00Z",
}

var labelExample = map[string]any{"id": "0b8f6f6e-6c0f-4c55-9a55-0f7c2f1f6f10", "name": "Paid", "color": "green"}

var labelParam = map[string]any{
	"name": "label", "in": "path", "required": true,
	"description": "ID of the label",
	"schema":      map[string]any{"type": "string"},
}

var aiExample = map[string]any{
	"enabled": true, "provider": "anthropic", "model": "claude-haiku-5-5", "api_key_set": true,
	"base_url": "", "headers": []any{}, "system_prompt": "Reply concisely and helpfully.",
	"max_tokens": 4096, "skip_groups": true, "max_history": 20, "history_ttl": 3600, "reply_delay": 3,
	"disabled_devices": []any{},
	"status": map[string]any{"replies": 12, "last_reply_at": "2026-01-15T09:00:00Z"},
}

var integrationsExample = map[string]any{
	"webhook":  map[string]any{"url": "https://app.com/webhook", "secret_set": true, "events": []any{"message"}, "template": ""},
	"chatwoot": map[string]any{"url": "https://chatwoot.example.com", "api_key_set": true, "account_id": 1, "inbox_id": 1,
		"skip_groups": false, "pause_ai": true, "webhook_path": "/api/chatwoot/webhook/your-secret-token",
		"status": map[string]any{"copied": 12, "replies": 3, "last_webhook_at": "2026-01-15T09:00:00Z"}},
	"n8n":      map[string]any{"webhook_url": "", "api_key_set": false},
}

var repeatingRequest = map[string]any{"phone": "6281234567890", "message": "Good morning, team!", "repeat": "weekly", "weekdays": []any{"monday", "friday"}, "day": 1, "max_sent": 20, "time": "09:00", "time_zone": "Asia/Jakarta", "end_date": "2026-12-31"}

var repeatingExample = map[string]any{"id": "7c0d8f4e-5a0b-4f0e-9d53-1f8c3f3c2b10", "phone": "6281234567890", "message": "Good morning, team!", "repeat": "weekly", "weekdays": []any{"monday", "friday"}, "time": "09:00", "time_zone": "Asia/Jakarta", "end_date": "2026-12-31", "status": "active", "sent": 4, "next": []any{"2026-01-16T02:00:00Z", "2026-01-19T02:00:00Z", "2026-01-23T02:00:00Z"}, "last_run": map[string]any{"due_at": "2026-01-12T02:00:00Z", "status": "sent", "done_at": "2026-01-12T02:00:11Z"}, "created_at": "2025-12-28T08:00:00Z"}

var repeatingParam = map[string]any{
	"name": "repeating", "in": "path", "required": true, "description": "Repeating message ID",
	"schema": map[string]any{"type": "string"},
}
