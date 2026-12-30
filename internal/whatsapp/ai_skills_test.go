package whatsapp

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/matramdans/relix/config"
	"go.mau.fi/whatsmeow/types"
)

func TestAISkills(t *testing.T) {
	testAISkills(t, newAIManager(t, filepath.Join(t.TempDir(), "relix.db"), config.AIConfig{}))
}

func testAISkills(t *testing.T, m *Manager) {
	ctx := t.Context()
	saved := m.AISettings()
	defer m.UpdateAISettings(ctx, func(s *AISettings) { *s = saved })
	url, requests := fakeAI(t)
	if err := m.UpdateAISettings(ctx, func(s *AISettings) {
		s.Enabled, s.Provider, s.Model, s.BaseURL, s.SkipGroups, s.SystemPrompt = true, "openai", "test", url, true, "GENERAL"
	}); err != nil {
		t.Fatal(err)
	}
	d := linkedDevice(m)

	skill := func(name, instructions string, all bool) AISkill {
		t.Helper()
		s, err := m.SaveAISkill(ctx, AISkill{Name: name, Instructions: instructions, AllChats: all})
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	skill("Hours", "OPEN9", true)
	prices := skill("Prices", "CHEAP", false)
	change := func(chat types.JID, c ChatAI) {
		t.Helper()
		if _, err := m.UpdateChatAI(ctx, ownNumber, chat.String(), func(o *ChatAI) { *o = c }); err != nil {
			t.Fatal(err)
		}
	}
	// prompt returns the system prompt for a message, or "" when it got no reply.
	prompt := func(chat, sender types.JID) string {
		t.Helper()
		before := len(*requests)
		if _, err := m.aiAnswer(ctx, d, chat, sender, "S", "hi"); err != nil {
			t.Fatal(err)
		}
		if len(*requests) == before {
			return ""
		}
		return (*requests)[before].Messages[0].Content
	}
	// check wants the parts in this order, and none of the others.
	check := func(chat types.JID, parts ...string) {
		t.Helper()
		got := prompt(chat, budi)
		at := 0
		for _, part := range parts {
			i := strings.Index(got[at:], part)
			if i < 0 {
				t.Fatalf("prompt = %q; want %v", got, parts)
			}
			at += i
		}
		for _, part := range []string{"GENERAL", "OPEN9", "CHEAP", "RESELLER"} {
			if strings.Contains(got, part) != strings.Contains(strings.Join(parts, " "), part) {
				t.Errorf("prompt = %q; want only %v", got, parts)
			}
		}
	}

	check(budi, "GENERAL", "OPEN9")
	change(budi, ChatAI{Reply: AIReplyDefault, Instructions: "RESELLER", Skills: []string{prices.ID, prices.ID}})
	check(budi, "GENERAL", "OPEN9", "CHEAP", "RESELLER")
	check(sari, "GENERAL", "OPEN9")
	if c, err := m.ChatAI(ctx, ownNumber, budi.User); err != nil || len(c.Skills) != 1 || c.Instructions != "RESELLER" {
		t.Errorf("by phone number = %+v, %v", c, err)
	}

	check(group) // the settings skip groups
	change(group, ChatAI{Reply: AIReplyAlways})
	check(group, "GENERAL", "OPEN9")
	change(sari, ChatAI{Reply: AIReplyNever})
	check(sari)
	m.replyWithAI(d, sari, sari, "S", "hi")
	if len(d.waiting) != 0 {
		t.Errorf("a chat without AI waits for a reply: %v", d.waiting)
	}
	change(sari, ChatAI{Reply: AIReplyDefault})
	if err := m.UpdateAISettings(ctx, func(s *AISettings) { s.DisabledDevices = []string{d.id} }); err != nil {
		t.Fatal(err)
	}
	check(group) // "always" doesn't switch the number on

	rows, err := m.db.Query(`SELECT data FROM relix_ai_skills UNION ALL SELECT data FROM relix_ai_chats`)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil || strings.Contains(data, "instructions") {
			t.Errorf("stored %q, %v; want it encrypted", data, err)
		}
		n++
	}
	rows.Close()
	if n != 4 { // two skills, Budi and the group; Sari is back to the default
		t.Errorf("%d rows", n)
	}

	if err := m.DeleteAISkill(ctx, prices.ID); err != nil {
		t.Fatal(err)
	}
	if c, err := m.ChatAI(ctx, ownNumber, budi.String()); err != nil || len(c.Skills) != 0 || c.Instructions != "RESELLER" {
		t.Errorf("without the deleted skill = %+v, %v", c, err)
	}
	if err := m.DeleteAISkill(ctx, prices.ID); err != ErrSkillNotFound {
		t.Errorf("deleting twice = %v", err)
	}
	for name, s := range map[string]AISkill{
		"no name": {Instructions: "x"}, "no text": {Name: "x"}, "taken": {Name: "hours", Instructions: "x"},
		"too long": {Name: "x", Instructions: strings.Repeat("é", maxInstructions+1)},
	} {
		if _, err := m.SaveAISkill(ctx, s); err == nil {
			t.Errorf("%s: saved", name)
		}
	}
	if _, err := m.UpdateChatAI(ctx, ownNumber, "1@newsletter", func(c *ChatAI) { c.Reply = AIReplyAlways }); err == nil {
		t.Error("a channel got AI settings")
	}
}
