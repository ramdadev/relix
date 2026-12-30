package whatsapp

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func TestPreviewWebhook(t *testing.T) {
	for _, event := range WebhookEvents {
		standard, err := PreviewWebhook("", event)
		if err != nil || !json.Valid([]byte(standard.Body)) || !slices.Contains(standard.Fields, "Event") {
			t.Errorf("%s: %+v, %v", event, standard, err)
		}
		// Every field works as a tag, whatever its type.
		var tags []string
		for _, field := range standard.Fields {
			tags = append(tags, `"`+field+`": {{json .`+field+`}}`)
		}
		custom, err := PreviewWebhook("{"+strings.Join(tags, ",")+"}", event)
		if err != nil || !json.Valid([]byte(custom.Body)) {
			t.Errorf("%s with all tags: %s, %v", event, custom.Body, err)
		}
	}
	if p, _ := PreviewWebhook(`{{json .Message}}`, "message"); p.Body != `"Is the \"blue\" one still available?"` {
		t.Errorf("quotes = %s", p.Body)
	}
	for _, text := range []string{"{{.Nope}}", "{{if}}", "{{json}}"} {
		if _, err := PreviewWebhook(text, "message"); err == nil {
			t.Errorf("%s was accepted", text)
		}
	}
	if _, err := PreviewWebhook("", "nope"); err == nil {
		t.Error("an unknown event was accepted")
	}
}
