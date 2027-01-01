package server

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
)

// Arguments that many tools share.
var (
	mcpDeviceID  = mcpParam{name: "device_id", kind: "string", field: "id", description: "The WhatsApp number to use, from list_devices. Only needed when several are linked"}
	mcpPhone     = mcpParam{name: "phone", kind: "string", required: true, description: "The chat: a phone number with country code (628123456789) or a group JID (…@g.us)"}
	mcpChat      = mcpParam{name: "phone", kind: "string", required: true, field: "jid", description: mcpPhone.description}
	mcpGroup     = mcpParam{name: "group_jid", kind: "string", required: true, description: "The group, such as 120363000000000001@g.us, from list_groups"}
	mcpMessage   = mcpParam{name: "message_id", kind: "string", required: true, description: "The id of the message, from read_chat"}
	mcpChannel   = mcpParam{name: "channel_jid", kind: "string", required: true, field: "jid", description: "The channel, such as 120363000000000001@newsletter, from list_channels"}
	mcpBroadcast = mcpParam{name: "broadcast_id", kind: "string", required: true, field: "broadcast", description: "The id of the broadcast, from list_broadcasts"}
	mcpRepeating = mcpParam{name: "repeating_id", kind: "string", required: true, field: "repeating", description: "The id of the repeating message, from list_repeating"}
	mcpSender    = mcpParam{name: "sender", kind: "string", description: "Who wrote that message. Needed in groups"}
)

func need(name, kind, description string) mcpParam {
	return mcpParam{name: name, kind: kind, description: description, required: true}
}

func may(name, kind, description string) mcpParam {
	return mcpParam{name: name, kind: kind, description: description}
}

func (p mcpParam) as(field string) mcpParam        { p.field = field; return p }
func (p mcpParam) oneOf(values ...string) mcpParam { p.enum = values; return p }
func (p mcpParam) formerly(name string) mcpParam   { p.alias = name; return p }
func (p mcpParam) onlyHere() mcpParam              { p.local = true; return p }

// What a tool does to WhatsApp or Relix. Clients use it to decide when to ask the user.
type mcpEffect int

const (
	reads    mcpEffect = iota // changes nothing
	adds                      // sends or creates something; twice does it twice
	sets                      // changes a value; twice is the same as once
	destroys                  // deletes or takes something away
)

func tool(effect mcpEffect, name, title, description, route string, params ...mcpParam) *mcpTool {
	properties, required := map[string]any{}, []string{}
	for _, p := range params {
		properties[p.name] = p.schema()
		if p.required {
			required = append(required, p.name)
		}
	}
	schema := map[string]any{"type": "object", "properties": properties, "additionalProperties": false}
	if len(required) > 0 {
		schema["required"] = required
	}
	annotations := map[string]any{"title": title, "readOnlyHint": effect == reads, "openWorldHint": true}
	if effect != reads {
		annotations["destructiveHint"] = effect == destroys
		annotations["idempotentHint"] = effect == sets || effect == destroys
	}
	return &mcpTool{
		Name: name, Title: title, Description: description, InputSchema: schema, Annotations: annotations,
		readOnly: effect == reads, route: route, params: params,
	}
}

func (t *mcpTool) with(change func(t *mcpTool)) *mcpTool { change(t); return t }

// toolGroup names tools that belong together, for /mcp?only=….
func toolGroup(name string, tools ...*mcpTool) []*mcpTool {
	for _, t := range tools {
		t.group = name
	}
	return tools
}

func needsGlobalKey(t *mcpTool) { t.global = true }

// Left out on purpose: linking and removing numbers, API keys, proxies, webhooks, the AI
// provider and its key, and how long messages are kept. Those stay with the user.
var mcpTools = slices.Concat(
	toolGroup("numbers",
		tool(reads, "list_devices", "List numbers", "List the linked WhatsApp numbers and whether they are connected", "GET /api/devices").with(func(t *mcpTool) {
			t.shape = func(_ map[string]any, data any) any {
				devices, ok := data.([]any)
				if !ok { // the one number of a device key
					devices = []any{data}
				}
				for _, d := range devices {
					if device, ok := d.(map[string]any); ok {
						delete(device, "webhook_url")
						delete(device, "webhook_default")
					}
				}
				return devices
			}
		}),
		tool(sets, "reconnect_device", "Reconnect a number", "Connect a number again that is linked but offline", "POST /api/devices/{id}/reconnect", mcpDeviceID),
	),
	toolGroup("chats",
		tool(reads, "list_chats", "List chats", "List saved chats, the most recent first, with the last message, unread count, labels and whether they are pinned or archived. Groups have no name here; list_groups has them", "GET /api/devices/{id}/chats",
			mcpDeviceID,
			may("search", "string", "Only chats whose name, number or last message contains this").onlyHere(),
			may("label", "string", "Only chats with this label, by name").onlyHere(),
			may("unread_only", "boolean", "Only chats with unread messages").onlyHere(),
			may("pinned", "boolean", "true for only pinned chats, false for only the others").onlyHere(),
			may("archived", "boolean", "true for only archived chats, false for only the others").onlyHere(),
			may("limit", "integer", "How many, 20 unless given").onlyHere(),
		).with(func(t *mcpTool) { t.shape = filterChats }),
		tool(reads, "read_chat", "Read a chat", "Read the saved messages of a chat, oldest first. has_more tells whether there are earlier ones", "GET /api/devices/{id}/chats/{jid}/messages",
			mcpDeviceID, mcpChat,
			may("limit", "integer", "1 to 200, 50 unless given"),
			may("before", "string", "The id of a message, to get the ones before it"),
		),
		tool(reads, "get_media", "Open a file", "Open the photo, audio or document of a message that has media_mime. Files over 5 MB are not shown", "GET /api/devices/{id}/message/{message_id}/download", mcpDeviceID, mcpMessage),
		tool(reads, "get_message_info", "See who read a message", "See who received and read a message from this number, and when. In a group that is everyone who was in it when the message was sent", "GET /api/devices/{id}/message/{message_id}/info", mcpDeviceID, mcpMessage),
		tool(adds, "load_older_messages", "Load older messages", "Ask the phone for messages from before the oldest saved one. They arrive after some seconds; then use read_chat again", "POST /api/devices/{id}/chats/{jid}/history", mcpDeviceID, mcpChat),
		tool(sets, "mark_read", "Mark as read", "Mark a message as read. The other person can see that", "POST /api/devices/{id}/message/read", mcpDeviceID, mcpPhone, mcpMessage, mcpSender),
		tool(sets, "update_chat", "Change a chat", "Give a chat a name or labels, which only Relix shows, or pin or archive it, also on the phone. Archiving unpins a chat. WhatsApp allows 3 pinned chats", "PUT /api/devices/{id}/chats/{jid}",
			mcpDeviceID, mcpChat,
			may("name", "string", "Empty goes back to the name from WhatsApp"),
			may("labels", "strings", "The ids of all labels the chat should have, from list_labels. Replaces the current ones"),
			may("pinned", "boolean", "Pin or unpin the chat"),
			may("archived", "boolean", "Archive the chat or take it out of the archive"),
		),
		tool(destroys, "delete_chat", "Delete a chat", "Delete a whole chat in Relix and on the phone of this number. The other person keeps their messages. It can't be undone", "DELETE /api/devices/{id}/chats/{jid}", mcpDeviceID, mcpChat),
		tool(reads, "list_labels", "List labels", "List the labels for chats", "GET /api/labels").with(needsGlobalKey),
		tool(adds, "create_label", "Create a label", "Create a label for chats", "POST /api/labels",
			need("name", "string", "Up to 30 characters"), mcpColor,
		).with(needsGlobalKey),
		tool(sets, "update_label", "Change a label", "Change the name and color of a label", "PUT /api/labels/{label}",
			need("label_id", "string", "From list_labels").as("label"), need("name", "string", "Up to 30 characters"), mcpColor,
		).with(needsGlobalKey),
		tool(destroys, "delete_label", "Delete a label", "Delete a label, also from the chats that have it", "DELETE /api/labels/{label}",
			need("label_id", "string", "From list_labels").as("label"),
		).with(needsGlobalKey),
	),
	toolGroup("sending",
		tool(adds, "send_message", "Send a message", "Send a text message to a person or group", "POST /api/devices/{id}/send",
			mcpDeviceID, mcpPhone, need("message", "string", "The text"),
			may("reply_to", "string", "The id of a message to reply to").as("quoted_id"),
			may("reply_to_sender", "string", "Who wrote that message. Needed in groups").as("quoted_sender"),
		),
		tool(adds, "send_media", "Send a file", "Send a photo, video, audio file, document, voice note or sticker from a public URL", "POST /api/devices/{id}/send/media",
			mcpDeviceID, mcpPhone, need("url", "string", "Where the Relix server can download the file"),
			may("caption", "string", "Not for voice notes and stickers"),
			may("send_as", "string", "auto goes by the type of the file and is used unless given").oneOf("auto", "document", "voice_note", "sticker").onlyHere(),
			may("filename", "string", "The name to show, for documents"),
		).with(func(t *mcpTool) {
			t.change = func(args map[string]any, route string, body map[string]any) (string, error) {
				base := strings.TrimSuffix(route, "media")
				filename := body["filename"]
				delete(body, "filename")
				switch args["send_as"] {
				case "document":
					if filename != nil {
						body["filename"] = filename
					}
					return base + "document", nil
				case "voice_note":
					delete(body, "caption")
					body["ptt"] = true
					return base + "audio", nil
				case "sticker":
					delete(body, "caption")
					return base + "sticker", nil
				}
				return route, nil
			}
		}),
		tool(adds, "send_location", "Send a location", "Send a place on the map", "POST /api/devices/{id}/send/location",
			mcpDeviceID, mcpPhone, need("latitude", "number", "Such as -6.2088"), need("longitude", "number", "Such as 106.8456"),
			may("name", "string", "Name of the place"), may("address", "string", "Address of the place"),
		),
		tool(adds, "send_contact", "Send a contact", "Send someone's contact card", "POST /api/devices/{id}/send/contact",
			mcpDeviceID, mcpPhone, need("contact_name", "string", "Name on the card"), need("contact_phone", "string", "Phone number on the card"),
		),
		tool(adds, "send_poll", "Send a poll", "Send a poll", "POST /api/devices/{id}/send/poll",
			mcpDeviceID, mcpPhone, need("question", "string", "The question"), need("options", "strings", "2 to 12 answers"),
			may("selectable_count", "integer", "How many answers someone can choose"),
		),
		tool(adds, "send_mention", "Mention people", "Send a message to a group that mentions people", "POST /api/devices/{id}/send/mention",
			mcpDeviceID, mcpGroup, need("message", "string", "The text, with @628123456789 where each person is mentioned"), need("mentions", "strings", "Phone numbers of the people mentioned"),
		),
		tool(adds, "forward_message", "Forward a message", "Forward a saved message to another chat", "POST /api/devices/{id}/send/forward",
			mcpDeviceID, mcpMessage, need("to", "string", "Phone number or group JID to forward to"),
		),
		tool(adds, "send_to_many", "Send to many people", "Start a broadcast: the same text to several people, one after the other in the background with pauses. Returns at once with the id of the broadcast; follow it with get_broadcast. Only for people who expect it: mass messages can get the number banned", "POST /api/devices/{id}/broadcasts",
			mcpDeviceID, need("phones", "strings", "Phone numbers with country code"), need("message", "string", "The text. {braces} are tags for personal values, which this tool can't fill in"),
			may("name", "string", "A name for the list of broadcasts"),
			may("min_delay", "integer", "Shortest pause between messages in seconds, 5 by default"), may("max_delay", "integer", "Longest pause in seconds, 15 by default"),
		),
		tool(reads, "list_broadcasts", "List broadcasts", "List the broadcasts of a number with their progress, the newest first", "GET /api/devices/{id}/broadcasts", mcpDeviceID),
		tool(reads, "get_broadcast", "See a broadcast's results", "See what happened to each message of a broadcast: pending, sent, delivered, read, failed or skipped because the number isn't on WhatsApp", "GET /api/devices/{id}/broadcasts/{broadcast}/recipients",
			mcpDeviceID, mcpBroadcast, may("status", "string", "Only messages with this status").oneOf("pending", "sent", "delivered", "read", "failed", "skipped"),
			may("limit", "integer", "How many to return, 100 by default"), may("offset", "integer", "How many to skip"),
		),
		tool(sets, "change_broadcast", "Pause, resume or cancel a broadcast", "Pause, resume or cancel a broadcast. Cancelling is final", "POST /api/devices/{id}/broadcasts/{broadcast}/{action}",
			mcpDeviceID, mcpBroadcast, need("action", "string", "What to do").oneOf("pause", "resume", "cancel"),
		),
		tool(sets, "set_typing", "Show typing", "Show or hide the typing indicator in a chat", "POST /api/devices/{id}/send/presence",
			mcpDeviceID, mcpPhone, need("action", "string", "composing shows it, paused hides it").oneOf("composing", "paused"),
		),
		tool(adds, "post_status", "Post a status", "Post a WhatsApp status that contacts see for 24 hours: a text, a photo or video with an optional caption, or a voice recording", "POST /api/devices/{id}/send/status/text",
			mcpDeviceID, may("text", "string", "The text, or the caption of the photo or video").onlyHere(),
			may("image_url", "string", "Where the Relix server can download the photo").onlyHere(),
			may("video_url", "string", "Where the Relix server can download the video, an MP4 file").onlyHere(),
			may("audio_url", "string", "Where the Relix server can download the recording, an OGG file with Opus audio").onlyHere(),
			may("only", "strings", "Show it only to these phone numbers, which have to be contacts of the phone"),
			may("except", "strings", "Show it to all contacts except these phone numbers"),
		).with(func(t *mcpTool) {
			t.change = func(args map[string]any, route string, body map[string]any) (string, error) {
				text, _ := args["text"].(string)
				for _, kind := range []string{"image", "video", "audio"} {
					if url, _ := args[kind+"_url"].(string); url != "" {
						body["url"], body["caption"] = url, text
						return strings.TrimSuffix(route, "text") + kind, nil
					}
				}
				if text == "" {
					return "", errors.New("text, image_url, video_url or audio_url is required")
				}
				body["text"] = text
				return route, nil
			}
		}),
		tool(reads, "list_statuses", "List own statuses", "List the WhatsApp statuses this number posted that are still visible. get_media opens the photos", "GET /api/devices/{id}/statuses", mcpDeviceID),
		tool(destroys, "delete_status", "Delete a status", "Delete a WhatsApp status of this number for everyone", "DELETE /api/devices/{id}/statuses/{status_id}",
			mcpDeviceID, need("status_id", "string", "The id from list_statuses"),
		),
	),
	toolGroup("later",
		tool(adds, "schedule_message", "Schedule a message", "Send a text message at a later time", "POST /api/devices/{id}/scheduled",
			mcpDeviceID, mcpPhone, need("message", "string", "The text"), need("scheduled_at", "string", "With time zone, such as 2026-01-15T09:00:00+07:00"),
		),
		tool(reads, "list_scheduled", "List scheduled messages", "List scheduled messages and whether they were sent", "GET /api/devices/{id}/scheduled", mcpDeviceID),
		tool(destroys, "cancel_scheduled", "Cancel a scheduled message", "Cancel a scheduled message that is still pending", "DELETE /api/scheduled/{scheduled_id}",
			need("scheduled_id", "string", "From list_scheduled"),
		).with(needsGlobalKey),
		tool(adds, "repeat_message", "Repeat a message", "Send a text message again and again: every day, on some weekdays or once a month", "POST /api/devices/{id}/repeating",
			mcpDeviceID, mcpPhone, need("message", "string", "The text"),
			need("repeat", "string", "How often").oneOf("daily", "weekly", "monthly"),
			may("weekdays", "strings", "For weekly: the days, such as monday"),
			may("day", "integer", "For monthly: 1 to 31. Shorter months use their last day"),
			need("time", "string", "24-hour time such as 09:00"),
			need("time_zone", "string", "The user's time zone, such as Asia/Jakarta"),
			may("end_date", "string", "The last day, such as 2026-12-31"),
			may("max_sent", "integer", "Stop after this many messages"),
		),
		tool(reads, "list_repeating", "List repeating messages", "List repeating messages, when they go out next and how the last time went", "GET /api/devices/{id}/repeating", mcpDeviceID),
		tool(sets, "change_repeating", "Pause, resume or skip a repeating message", "Pause or resume a repeating message, or skip its next time", "POST /api/devices/{id}/repeating/{repeating}/{action}",
			mcpDeviceID, mcpRepeating, need("action", "string", "What to do").oneOf("pause", "resume", "skip"),
		).with(func(t *mcpTool) { t.Annotations["idempotentHint"] = false }), // skipping twice skips two
		tool(destroys, "delete_repeating", "Delete a repeating message", "Stop a repeating message for good and delete its history", "DELETE /api/devices/{id}/repeating/{repeating}",
			mcpDeviceID, mcpRepeating,
		),
		tool(adds, "queue_message", "Queue a message", "Send a text message that is retried when the number is offline", "POST /api/devices/{id}/queue", mcpDeviceID, mcpPhone, need("message", "string", "The text")),
		tool(reads, "list_queue", "List queued messages", "List queued messages and whether they were sent", "GET /api/devices/{id}/queue", mcpDeviceID),
		tool(destroys, "cancel_queued", "Cancel a queued message", "Cancel a queued message that is still pending", "DELETE /api/queue/{queue_id}",
			need("queue_id", "string", "From list_queue"),
		).with(needsGlobalKey),
	),
	toolGroup("messages",
		tool(sets, "react_to_message", "React", "React to a message with an emoji", "POST /api/devices/{id}/message/react",
			mcpDeviceID, mcpPhone, mcpMessage, need("emoji", "string", "One emoji, or empty to take the reaction back"), mcpSender,
		),
		tool(sets, "edit_message", "Edit a message", "Change the text of a message this number sent", "POST /api/devices/{id}/message/edit",
			mcpDeviceID, mcpPhone, mcpMessage, need("message", "string", "The new text").as("new_text"),
		),
		tool(destroys, "delete_message", "Delete for everyone", "Delete a message for everyone in the chat", "POST /api/devices/{id}/message/revoke",
			mcpDeviceID, mcpPhone, mcpMessage, may("sender", "string", "Only to delete someone else's message as a group admin: who wrote it"),
		),
		tool(sets, "star_message", "Star a message", "Star a message, or take the star away", "POST /api/devices/{id}/message/star", mcpDeviceID, mcpPhone, mcpMessage, need("starred", "boolean", "false takes the star away")),
		tool(sets, "pin_message", "Pin a message", "Pin a message in a chat for everyone, or unpin it", "POST /api/devices/{id}/message/pin",
			mcpDeviceID, mcpPhone, mcpMessage, need("pinned", "boolean", "false unpins it"), may("duration", "integer", "Seconds to keep it pinned: 86400 (used unless given), 604800 or 2592000"),
		),
	),
	toolGroup("people",
		tool(reads, "list_contacts", "List contacts", "List the people in the phone's address book and those named or labelled in Relix. update_chat adds or renames one, in Relix only", "GET /api/devices/{id}/contacts",
			mcpDeviceID,
			may("search", "string", "Only people whose name or number contains this").onlyHere(),
			may("label", "string", "Only people with this label, by name").onlyHere(),
			may("all", "boolean", "Also people who aren't saved but whose WhatsApp name is known"),
			may("limit", "integer", "How many, 50 unless given").onlyHere(),
		).with(func(t *mcpTool) { t.shape = filterContacts }),
		tool(reads, "check_phones", "Check phone numbers", "Check which phone numbers are on WhatsApp", "POST /api/devices/{id}/user/check", mcpDeviceID, need("phones", "strings", "Phone numbers with country code")),
		tool(reads, "get_contact", "Look someone up", "Get the profile picture of a person", "POST /api/devices/{id}/user/info", mcpDeviceID, need("phone", "string", "Phone number with country code")),
		tool(sets, "block_contact", "Block someone", "Block or unblock a person", "POST /api/devices/{id}/user/block", mcpDeviceID, need("phone", "string", "Phone number with country code"), need("action", "string", "What to do").oneOf("block", "unblock")),
		tool(reads, "list_blocked", "List blocked people", "List the people this number has blocked", "GET /api/devices/{id}/user/blocklist", mcpDeviceID),
	),
	toolGroup("groups",
		tool(reads, "list_groups", "List groups", "List the groups this number is in", "GET /api/devices/{id}/group/list",
			mcpDeviceID, may("search", "string", "Only groups whose name contains this").onlyHere(),
		).with(func(t *mcpTool) { t.shape = shortGroups }),
		tool(reads, "get_group_info", "Get group details", "Get the name, description, settings and members of a group", "GET /api/devices/{id}/group", mcpDeviceID, mcpGroup.as("jid").formerly("jid")),
		tool(adds, "create_group", "Create a group", "Create a group", "POST /api/devices/{id}/group",
			mcpDeviceID, need("name", "string", "Name of the group").formerly("subject"), need("participants", "strings", "Phone numbers to add"),
		),
		tool(destroys, "update_group_members", "Change group members", "Add or remove people, or make them admin or not. Needs an admin", "POST /api/devices/{id}/group/participants",
			mcpDeviceID, mcpGroup.as("jid"), need("participants", "strings", "Phone numbers"), need("action", "string", "What to do").oneOf("add", "remove", "promote", "demote"),
		),
		tool(sets, "rename_group", "Rename a group", "Change the name of a group", "PUT /api/devices/{id}/group/name", mcpDeviceID, mcpGroup, need("name", "string", "The new name")),
		tool(sets, "set_group_description", "Describe a group", "Change the description of a group", "PUT /api/devices/{id}/group/description", mcpDeviceID, mcpGroup, need("description", "string", "The new description")),
		tool(sets, "set_group_photo", "Set a group photo", "Change the photo of a group", "PUT /api/devices/{id}/group/icon", mcpDeviceID, mcpGroup.onlyHere(), need("url", "string", "Where the Relix server can download the photo")).with(func(t *mcpTool) {
			t.change = func(args map[string]any, route string, _ map[string]any) (string, error) {
				return route + "?" + queryOf("group_jid", args["group_jid"]), nil
			}
		}),
		tool(sets, "set_group_settings", "Change group settings", "Choose who can write in a group and who can change its details", "PUT /api/devices/{id}/group/settings",
			mcpDeviceID, mcpGroup, may("announce", "boolean", "true lets only admins write"), may("locked", "boolean", "true lets only admins change name, photo and description"),
		),
		tool(reads, "get_group_invite_link", "Get the invite link", "Get the invite link of a group. Needs an admin", "GET /api/devices/{id}/group/invite-link", mcpDeviceID, mcpGroup),
		tool(destroys, "reset_group_invite_link", "Replace the invite link", "Make a new invite link for a group. The old one stops working", "GET /api/devices/{id}/group/invite-link", mcpDeviceID, mcpGroup.onlyHere()).with(func(t *mcpTool) {
			t.change = func(args map[string]any, route string, _ map[string]any) (string, error) {
				return route + "?" + queryOf("group_jid", args["group_jid"]) + "&reset=true", nil
			}
		}),
		tool(adds, "join_group", "Join a group", "Join a group with its invite link", "POST /api/devices/{id}/group/join", mcpDeviceID, need("link", "string", "https://chat.whatsapp.com/…")),
		tool(destroys, "leave_group", "Leave a group", "Leave a group", "POST /api/devices/{id}/group/leave", mcpDeviceID, mcpGroup.as("jid")),
	),
	toolGroup("channels",
		tool(reads, "list_channels", "List channels", "List the channels this number follows", "GET /api/devices/{id}/newsletter", mcpDeviceID),
		tool(reads, "get_channel", "Get channel details", "Get the details of a channel", "GET /api/devices/{id}/newsletter/{jid}", mcpDeviceID, mcpChannel),
		tool(sets, "follow_channel", "Follow a channel", "Follow a channel or stop following it", "POST /api/devices/{id}/newsletter/follow", mcpDeviceID, mcpChannel, need("follow", "boolean", "false stops following")),
		tool(sets, "mute_channel", "Mute a channel", "Mute or unmute a channel", "POST /api/devices/{id}/newsletter/mute", mcpDeviceID, mcpChannel, need("muted", "boolean", "false unmutes")),
	),
	toolGroup("profile",
		tool(sets, "set_about", "Set the About text", "Change the About text of this number", "PUT /api/devices/{id}/user/about", mcpDeviceID, need("text", "string", "The new text")),
		tool(sets, "set_profile_photo", "Set the profile photo", "Change the profile photo of this number", "PUT /api/devices/{id}/user/avatar", mcpDeviceID, need("url", "string", "Where the Relix server can download the photo")),
		tool(reads, "get_privacy", "Get privacy settings", "Get who can see and do what with this number", "GET /api/devices/{id}/user/privacy", mcpDeviceID),
		tool(sets, "set_privacy", "Change privacy settings", "Change who can see and do what with this number. What is left out stays as it is", "PUT /api/devices/{id}/user/privacy",
			mcpDeviceID,
			mcpAudience("last_seen", "Who sees when it was last online", "all", "contacts", "contact_blacklist", "none"),
			mcpAudience("online", "Who sees that it is online", "all", "match_last_seen"),
			mcpAudience("profile", "Who sees the profile photo", "all", "contacts", "contact_blacklist", "none"),
			mcpAudience("status", "Who sees the About text", "all", "contacts", "contact_blacklist", "none"),
			mcpAudience("read_receipts", "Whether others see that it read their messages", "all", "none"),
			mcpAudience("group_add", "Who can add it to groups", "all", "contacts", "contact_blacklist", "none"),
			mcpAudience("call_add", "Who can call it", "all", "known"),
			mcpAudience("messages", "Who can write to it", "all", "contacts"),
		),
	),
	toolGroup("ai",
		tool(reads, "get_ai_settings", "Get AI auto-reply", "Get the settings and status of the AI that answers messages on its own", "GET /api/ai").with(needsGlobalKey),
		tool(sets, "update_ai_settings", "Change AI auto-reply", "Switch the automatic answers on or off, or change how they work. What is left out stays as it is", "PUT /api/ai",
			may("enabled", "boolean", "Whether the AI answers messages"), may("system_prompt", "string", "General instructions for every chat. Replaces the current ones"),
			may("skip_groups", "boolean", "true keeps it out of groups"), may("reply_delay", "integer", "Seconds to wait before a reply, 0 to 300"),
		).with(needsGlobalKey),
		tool(reads, "list_ai_skills", "List AI skills", "List what the auto-reply AI was taught", "GET /api/ai/skills").with(needsGlobalKey),
		tool(adds, "create_ai_skill", "Teach the AI", "Teach the auto-reply AI something. It may repeat this to anyone it answers", "POST /api/ai/skills", mcpSkill...).with(needsGlobalKey),
		tool(sets, "update_ai_skill", "Change an AI skill", "Replace what a skill says", "PUT /api/ai/skills/{skill}",
			append([]mcpParam{need("skill_id", "string", "From list_ai_skills").as("skill")}, mcpSkill...)...,
		).with(needsGlobalKey),
		tool(destroys, "delete_ai_skill", "Delete an AI skill", "Delete a skill, also from the chats that use it", "DELETE /api/ai/skills/{skill}", need("skill_id", "string", "From list_ai_skills").as("skill")).with(needsGlobalKey),
		tool(reads, "get_chat_ai", "Get AI in a chat", "Get whether the auto-reply AI answers in a chat and what it was told there", "GET /api/devices/{id}/chats/{jid}/ai", mcpDeviceID, mcpChat).with(needsGlobalKey),
		tool(sets, "set_chat_ai", "Set AI in a chat", "Choose whether the auto-reply AI answers in a chat, and what it should know there. What is left out stays as it is", "PUT /api/devices/{id}/chats/{jid}/ai",
			mcpDeviceID, mcpChat,
			may("reply", "string", "default follows the general settings; always also answers in a group they skip").oneOf("default", "always", "never"),
			may("instructions", "string", "Only for this chat. Replaces the current ones"),
			may("skills", "strings", "The ids of all extra skills to use here, from list_ai_skills"),
		).with(needsGlobalKey),
	),
)

var mcpColor = need("color", "string", "Color of the label").oneOf("blue", "teal", "green", "yellow", "orange", "pink", "purple", "gray")

var mcpSkill = []mcpParam{
	need("name", "string", "Such as Returns"),
	need("instructions", "string", "What the AI should know or do"),
	need("all_chats", "boolean", "true uses it everywhere, false only in chats that choose it with set_chat_ai"),
}

func mcpAudience(name, description string, values ...string) mcpParam {
	return may(name, "string", description).oneOf(values...)
}

func contains(text any, search string) bool {
	s, _ := text.(string)
	return strings.Contains(strings.ToLower(s), strings.ToLower(search))
}

func filterChats(args map[string]any, data any) any {
	result, _ := data.(map[string]any)
	all, _ := result["chats"].([]any)
	search, _ := args["search"].(string)
	label, _ := args["label"].(string)
	limit := 20
	if n, ok := args["limit"].(float64); ok && n >= 1 {
		limit = int(min(n, 1000))
	}
	chats, matches := []any{}, 0
	for _, item := range all {
		chat, _ := item.(map[string]any)
		last, _ := chat["last_message"].(map[string]any)
		if search != "" && !contains(chat["name"], search) && !contains(chat["chat"], search) && !contains(last["text"], search) {
			continue
		}
		if args["unread_only"] == true && chat["unread"] == json.Number("0") {
			continue
		}
		if !matchesFlag(args, chat, "pinned") || !matchesFlag(args, chat, "archived") {
			continue
		}
		if label != "" && !hasLabel(chat, label) {
			continue
		}
		if matches++; len(chats) < limit {
			chats = append(chats, chat)
		}
	}
	return map[string]any{"chats": chats, "total": matches}
}

// matchesFlag tells whether a chat has the value asked for, if one was.
func matchesFlag(args, chat map[string]any, name string) bool {
	want, asked := args[name].(bool)
	has, _ := chat[name].(bool)
	return !asked || has == want
}

func filterContacts(args map[string]any, data any) any {
	result, _ := data.(map[string]any)
	all, _ := result["contacts"].([]any)
	search, _ := args["search"].(string)
	label, _ := args["label"].(string)
	limit := 50
	if n, ok := args["limit"].(float64); ok && n >= 1 {
		limit = int(min(n, 1000))
	}
	contacts, matches := []any{}, 0
	for _, item := range all {
		contact, _ := item.(map[string]any)
		if search != "" && !contains(contact["name"], search) && !contains(contact["phone"], search) {
			continue
		}
		if label != "" && !hasLabel(contact, label) {
			continue
		}
		if matches++; len(contacts) < limit {
			contacts = append(contacts, contact)
		}
	}
	return map[string]any{"contacts": contacts, "total": matches}
}

func hasLabel(chat map[string]any, name string) bool {
	labels, _ := chat["labels"].([]any)
	for _, l := range labels {
		label, _ := l.(map[string]any)
		if s, _ := label["name"].(string); strings.EqualFold(s, name) {
			return true
		}
	}
	return false
}

// shortGroups leaves out the members, which can be a thousand per group.
func shortGroups(args map[string]any, data any) any {
	result, _ := data.(map[string]any)
	all, _ := result["groups"].([]any)
	search, _ := args["search"].(string)
	groups := []any{}
	for _, item := range all {
		group, _ := item.(map[string]any)
		if search != "" && !contains(group["Name"], search) {
			continue
		}
		members, _ := group["Participants"].([]any)
		groups = append(groups, map[string]any{
			"group_jid": group["JID"], "name": group["Name"], "description": group["Topic"],
			"members": len(members), "only_admins_write": group["IsAnnounce"],
		})
	}
	return map[string]any{"groups": groups}
}
