package whatsapp

import (
	"bytes"
	"encoding/json"
	"reflect"
	"slices"
	"text/template"
	"time"

	"go.mau.fi/whatsmeow/types"
)

// webhookFuncs are the functions templates can use besides the standard ones.
var webhookFuncs = template.FuncMap{
	// json writes any field as a JSON value, with the quotes and escapes that needs.
	"json": func(value any) (string, error) {
		var buf bytes.Buffer
		enc := json.NewEncoder(&buf)
		enc.SetEscapeHTML(false)
		err := enc.Encode(value)
		return string(bytes.TrimSpace(buf.Bytes())), err
	},
}

// WebhookPreview shows what a webhook would get.
type WebhookPreview struct {
	Body   string   `json:"body"`
	Fields []string `json:"fields"` // the template fields that this event fills in
}

// PreviewWebhook formats an example of an event with a template, or as the standard JSON
// without one.
func PreviewWebhook(text, event string) (WebhookPreview, error) {
	if !slices.Contains(WebhookEvents, event) {
		return WebhookPreview{}, InvalidIntegrations("unknown event")
	}
	p := exampleEvent(event)
	preview := WebhookPreview{Fields: []string{}}
	for field, value := range reflect.ValueOf(p).Fields() {
		if !value.IsZero() {
			preview.Fields = append(preview.Fields, field.Name)
		}
	}
	t, err := parseWebhookTemplate(text)
	if err != nil {
		return preview, InvalidIntegrations(err.Error())
	}
	var body bytes.Buffer
	if t == nil {
		enc := json.NewEncoder(&body)
		enc.SetIndent("", "  ")
		err = enc.Encode(p)
	} else {
		err = t.Execute(&body, p)
	}
	if err != nil {
		return preview, InvalidIntegrations(err.Error())
	}
	preview.Body = body.String()
	return preview, nil
}

func exampleEvent(event string) webhookPayload {
	person := types.NewJID("628111222333", types.DefaultUserServer)
	p := webhookPayload{
		Event: event, DeviceID: "628123456789", From: person.User, Chat: person.String(), Sender: person.String(),
		Time: time.Date(2026, 12, 27, 13, 0, 0, 0, time.UTC),
	}
	const id = "ABCD1234EFGH5678"
	switch event {
	case "message":
		p.MessageID, p.PushName, p.Message = id, "John", "Is the \"blue\" one still available?"
		p.QuotedID = "3EB0C767D097B7C7C030"
	case "message_sent":
		p.From, p.Sender = p.DeviceID, types.NewJID(p.DeviceID, types.DefaultUserServer).String()
		p.MessageID, p.FromMe = id, true
		p.MediaType, p.MediaMime, p.Caption = "image", "image/jpeg", "Yes, here it is"
	case "message_edited":
		p.MessageID, p.PushName, p.Message = id, "John", "Is the green one still available?"
	case "message_deleted":
		p.MessageID, p.PushName = id, "John"
	case "reaction":
		p.MessageID, p.PushName, p.Reaction = id, "John", new("👍")
	case "poll_vote":
		p.MessageID, p.PushName, p.Options = id, "John", &[]string{"Tuesday", "Friday"}
	case "receipt":
		p.MessageIDs, p.Status = []string{id}, "read"
	case "presence":
		p.Chat, p.Sender, p.Available = "", "", new(true)
	case "group":
		p.Chat, p.IsGroup = "120363000000000001@g.us", true
		p.Action, p.Participants = "member_joined", []string{"628444555666"}
	case "call":
		p.CallID, p.Status, p.Video = "A1B2C3D4", "ringing", true
	case "connection":
		p.From, p.Chat, p.Sender, p.Status = "", "", "", "logged_out"
	}
	return p
}
