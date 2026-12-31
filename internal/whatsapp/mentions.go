package whatsapp

import (
	"cmp"
	"context"
	"log/slog"
	"regexp"

	"go.mau.fi/whatsmeow/types"
)

// mentionPattern finds people tagged in a text. Apps send their number or, mostly in groups,
// a hidden ID, and leave it to the reader's app to show a name.
var mentionPattern = regexp.MustCompile(`(^|[^\pL\pN_@./-])@(\d{5,20})\b`)

// mentionNames looks up who is tagged, and remembers it for the next text.
type mentionNames struct {
	d     *device
	names map[string]string   // empty when unknown
	infos map[string]ChatInfo // names given in Relix
}

func (d *device) mentions() *mentionNames { return &mentionNames{d: d, names: map[string]string{}} }

// in returns the names of the people tagged in the texts, by what stands after the @.
func (n *mentionNames) in(ctx context.Context, texts ...string) map[string]string {
	var found map[string]string
	for _, text := range texts {
		for _, match := range mentionPattern.FindAllStringSubmatch(text, -1) {
			user := match[2]
			name, ok := n.names[user]
			if !ok {
				name = n.lookup(ctx, user)
				n.names[user] = name
			}
			if name != "" {
				if found == nil {
					found = map[string]string{}
				}
				found[user] = name
			}
		}
	}
	return found
}

// replace writes the names into a text, for readers that can't look them up.
func (n *mentionNames) replace(ctx context.Context, text string) string {
	names := n.in(ctx, text)
	return mentionPattern.ReplaceAllStringFunc(text, func(match string) string {
		parts := mentionPattern.FindStringSubmatch(match)
		return parts[1] + "@" + cmp.Or(names[parts[2]], parts[2])
	})
}

func (n *mentionNames) lookup(ctx context.Context, user string) string {
	d := n.d
	if d.mgr == nil || d.wac == nil {
		return ""
	}
	phone, hidden := types.NewJID(user, types.DefaultUserServer), types.NewJID(user, types.HiddenUserServer)
	if d.isOwn(phone) || d.isOwn(hidden) {
		return cmp.Or(d.wac.Store.PushName, "+"+d.number())
	}
	if n.infos == nil {
		infos, err := d.mgr.chatInfos(ctx, d.number())
		if err != nil {
			slog.Warn("reading the names of chats failed", "device", d.number(), "err", err)
			infos = map[string]ChatInfo{}
		}
		n.infos = infos
	}
	known := d.phoneJID(hidden, types.EmptyJID)
	if known.Server == types.DefaultUserServer {
		return cmp.Or(n.infos[known.String()].Name, d.contactName(ctx, known.String()), "+"+known.User)
	}
	for _, jid := range []types.JID{hidden, phone} {
		if name := cmp.Or(n.infos[jid.String()].Name, d.contactName(ctx, jid.String())); name != "" {
			return name
		}
	}
	return ""
}

// addMentions fills in who is tagged in messages that are about to be shown.
func (m *Manager) addMentions(ctx context.Context, deviceID string, messages ...*Message) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return
	}
	names := d.mentions()
	for _, msg := range messages {
		msg.Mentions = names.in(ctx, msg.Text, msg.Quoted)
	}
}
