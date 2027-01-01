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

// mentionNames looks up people, and remembers them for the next text.
type mentionNames struct {
	d     *device
	names map[string]string   // of tagged people, by what stands after the @; empty when unknown
	known map[string]string   // of everyone, by address
	infos map[string]ChatInfo // names given in Relix
}

func (d *device) mentions() *mentionNames {
	return &mentionNames{d: d, names: map[string]string{}, known: map[string]string{}}
}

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
		return cmp.Or(n.person(ctx, types.NewJID(d.number(), types.DefaultUserServer)), "+"+d.number())
	}
	if known := d.phoneJID(hidden, types.EmptyJID); known.Server == types.DefaultUserServer {
		return cmp.Or(n.person(ctx, known), "+"+known.User)
	}
	return cmp.Or(n.person(ctx, hidden), n.person(ctx, phone))
}

// person returns what someone is called everywhere in Relix: the name given here, else the one in
// the phone's address book, else the one they chose. It is empty when none is known.
func (n *mentionNames) person(ctx context.Context, jid types.JID) string {
	jid = n.d.phoneJID(jid, types.EmptyJID)
	address := jid.String()
	name, ok := n.known[address]
	if !ok {
		name = n.info(ctx, jid).Name
		if name == "" && n.d.isOwn(jid) {
			name = n.d.wac.Store.PushName
		}
		name = cmp.Or(name, n.d.contactName(ctx, address))
		n.known[address] = name
	}
	return name
}

// info returns the name and labels that someone was given in Relix.
func (n *mentionNames) info(ctx context.Context, jid types.JID) ChatInfo {
	if n.infos == nil {
		infos, err := n.d.mgr.chatInfos(ctx, n.d.number())
		if err != nil {
			slog.Warn("reading the names of chats failed", "device", n.d.number(), "err", err)
			infos = map[string]ChatInfo{}
		}
		n.infos = infos
	}
	return n.infos[jid.String()]
}

// addNames fills in who wrote, and who is tagged in, messages that are about to be shown. The name
// that came with a message is only used for people without another one.
func (m *Manager) addNames(ctx context.Context, deviceID string, messages ...*Message) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return
	}
	names := d.mentions()
	for _, msg := range messages {
		msg.Mentions = names.in(ctx, msg.Text, msg.Quoted)
		if !msg.FromMe {
			msg.SenderName = cmp.Or(names.person(ctx, parseJID(msg.Sender)), msg.SenderName)
		}
	}
}
