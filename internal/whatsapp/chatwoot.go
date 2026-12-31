package whatsapp

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"mime"
	"net/http"
	"path"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/matramdans/relix/internal/chatwoot"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
)

// chatwootRetryDelays are the waits between attempts to copy a message. Later messages of the
// same chat wait too, so they stay in order.
var chatwootRetryDelays = []time.Duration{2 * time.Second, 15 * time.Second, time.Minute, 5 * time.Minute}

const (
	chatwootTimeout  = 5 * time.Minute // for one message, with its file
	chatwootRemember = 5000            // messages from agents that are remembered
)

// ErrChatwootToken means that a request to the webhook doesn't come from the Chatwoot in the settings.
var ErrChatwootToken = errors.New("unknown address")

// ChatwootStatus tells what happened since the server started.
type ChatwootStatus struct {
	Copied        int        `json:"copied"`  // messages that went to Chatwoot
	Replies       int        `json:"replies"` // messages from agents that went to WhatsApp
	LastWebhookAt *time.Time `json:"last_webhook_at,omitempty"`
	LastError     string     `json:"last_error,omitempty"` // cleared by the next message that works
	LastErrorAt   *time.Time `json:"last_error_at,omitempty"`
}

// agentMessage is a message in Chatwoot that an agent wrote.
type agentMessage struct{ conversation, id int }

// chatwootBridge is what has to be remembered between messages. It starts empty after a restart.
type chatwootBridge struct {
	mu     sync.Mutex
	lanes  map[string][]func() // work that is done one after the other, by chat and direction
	status ChatwootStatus
	taken  map[int]bool            // agents' messages that were sent or are waiting; false = failed
	sent   map[string]agentMessage // WhatsApp ID -> agent's message
	order  []func()                // forgets the oldest of the two above
}

// enqueue runs a job after the ones that are waiting in the same lane.
func (b *chatwootBridge) enqueue(lane string, job func()) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.lanes == nil {
		b.lanes = map[string][]func(){}
	}
	jobs, running := b.lanes[lane]
	b.lanes[lane] = append(jobs, job)
	if running {
		return
	}
	go func() {
		for {
			b.mu.Lock()
			jobs := b.lanes[lane]
			if len(jobs) == 0 {
				delete(b.lanes, lane)
				b.mu.Unlock()
				return
			}
			b.lanes[lane] = jobs[1:]
			b.mu.Unlock()
			jobs[0]()
		}
	}()
}

func (b *chatwootBridge) update(change func(*ChatwootStatus)) {
	b.mu.Lock()
	defer b.mu.Unlock()
	change(&b.status)
}

func (b *chatwootBridge) failed(err error) {
	now := time.Now()
	b.update(func(s *ChatwootStatus) { s.LastError, s.LastErrorAt = err.Error(), &now })
}

// remember keeps a value until many newer ones have come. The caller must hold b.mu.
func (b *chatwootBridge) remember(forget func()) {
	b.order = append(b.order, forget)
	if len(b.order) > chatwootRemember {
		b.order[0]()
		b.order = b.order[1:]
	}
}

// take reports whether an agent's message still has to be sent. Chatwoot can tell about it twice.
func (b *chatwootBridge) take(id int, retry bool) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.taken == nil {
		b.taken = map[int]bool{}
	}
	fine, known := b.taken[id]
	if (retry && fine) || known != retry {
		return false
	}
	b.taken[id] = true
	if !known {
		b.remember(func() { delete(b.taken, id) })
	}
	return true
}

func (b *chatwootBridge) sentAs(whatsAppID string, msg agentMessage) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.sent == nil {
		b.sent = map[string]agentMessage{}
	}
	b.sent[whatsAppID] = msg
	b.remember(func() { delete(b.sent, whatsAppID) })
}

func (b *chatwootBridge) agentMessage(whatsAppID string) (agentMessage, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	msg, ok := b.sent[whatsAppID]
	return msg, ok
}

func (m *Manager) ChatwootStatus() ChatwootStatus {
	m.chatwoot.mu.Lock()
	defer m.chatwoot.mu.Unlock()
	return m.chatwoot.status
}

func (m *Manager) initChatwoot(ctx context.Context) error {
	// Chats where the AI leaves the answers to an agent.
	_, err := m.db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS relix_chatwoot_agents (
		device_id TEXT NOT NULL,
		chat      TEXT NOT NULL,
		PRIMARY KEY (device_id, chat)
	)`)
	return err
}

func newChatwootToken() string { return strings.ToLower(rand.Text()) }

// --- From WhatsApp to Chatwoot ---

type fromChatwoot struct{}

// toChatwoot copies a message to its conversation, in the background. byHand is for messages that a
// person wrote on the phone: those may start a conversation, while a broadcast shouldn't start hundreds.
func (d *device) toChatwoot(evt *events.Message, byHand bool) {
	settings := d.integrations()
	if settings.chatwoot == nil || d.mgr == nil {
		return
	}
	chat, ok := d.chatAddress(&evt.Info)
	if !ok || chat == types.StatusBroadcastJID || d.isOwn(chat) || (chat.Server == types.GroupServer && settings.Chatwoot.SkipGroups) {
		return
	}
	kind, text, _, _ := describe(evt.Message)
	if kind == "" || (kind == "text" && text == "") || evt.Info.ID == "" {
		return
	}
	source := d.number() + "/" + chat.String()
	d.mgr.chatwoot.enqueue("in "+source, func() {
		for attempt := 0; ; attempt++ {
			err := d.copyToChatwoot(chat, source, evt, byHand, attempt)
			if err == nil {
				return
			}
			d.mgr.chatwoot.failed(err)
			if !chatwoot.Temporary(err) || attempt >= len(chatwootRetryDelays) {
				slog.Warn("copying a message to Chatwoot failed", "device", d.number(), "id", evt.Info.ID, "err", err)
				return
			}
			time.Sleep(chatwootRetryDelays[attempt])
		}
	})
}

func (d *device) copyToChatwoot(chat types.JID, source string, evt *events.Message, byHand bool, attempt int) error {
	client := d.integrations().chatwoot // it can be turned off or changed while a message waits
	if client == nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), chatwootTimeout)
	defer cancel()

	to := chatwoot.Chat{Source: source, AnyConversation: chat.Server != types.GroupServer && d.mgr.onlyNumber() == d.number()}
	switch chat.Server {
	case types.GroupServer:
		to.Identifier = chat.String()
		to.Name = func() string { return d.groupName(ctx, chat) }
	case types.DefaultUserServer:
		to.Phone = "+" + chat.User
		to.Name = func() string { return d.personName(ctx, chat, evt) }
	default: // a hidden ID whose number is unknown
		to.Identifier = chat.String()
		to.Name = func() string { return d.personName(ctx, chat, evt) }
	}

	kind, text, mimeType, reply := describe(evt.Message)
	msg := chatwoot.Message{
		Incoming:     !evt.Info.IsFromMe,
		OnlyExisting: evt.Info.IsFromMe && !byHand,
		SourceID:     evt.Info.ID,
		QuotedSource: reply.GetStanzaID(),
	}
	if quoted, ok := d.mgr.chatwoot.agentMessage(msg.QuotedSource); ok {
		msg.QuotedID = quoted.id
	}
	note := ""
	switch kind {
	case "image", "video", "audio", "document", "sticker":
		if kind == "document" {
			text = evt.Message.GetDocumentMessage().GetCaption()
		}
		if evt.IsViewOnce {
			note = "[View once: open it on the phone]"
			break
		}
		if fileSize(evt.Message) > maxMediaBytes {
			note = "[The file is too large to copy: open it on the phone]"
			break
		}
		data, err := d.download(ctx, evt.Message)
		gone := errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith403) || errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith404) || errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith410)
		if err != nil && !gone && attempt < len(chatwootRetryDelays) {
			return fmt.Errorf("download from WhatsApp: %w", err)
		}
		if err != nil {
			note = "[The file could not be copied: open it on the phone]"
			break
		}
		msg.File = &chatwoot.File{Name: fileName(evt.Message, kind, mimeType), Mime: bareMime(mimeType), Data: data}
		msg.Voice = evt.Message.GetAudioMessage().GetPTT()
	case "location":
		if l := evt.Message.GetLocationMessage(); l != nil {
			text = joinLines(text, fmt.Sprintf("https://maps.google.com/?q=%f,%f", l.GetDegreesLatitude(), l.GetDegreesLongitude()))
		}
	}
	text = chatwoot.FromWhatsApp(d.mentions().replace(ctx, text))
	prefix := ""
	if chat.Server == types.GroupServer && !evt.Info.IsFromMe {
		sender := d.senderAddress(&evt.Info)
		prefix = "**" + d.personName(ctx, sender, evt) + "**"
	}
	msg.Text = joinLines(prefix, note, text)

	result, err := client.Deliver(ctx, to, msg, attempt > 0)
	if msg.File != nil && chatwoot.Refused(err) { // a kind or size of file that this Chatwoot doesn't take
		msg.File = nil
		msg.Text = joinLines(prefix, "[Chatwoot doesn't accept this file: open it on the phone]", text)
		result, err = client.Deliver(ctx, to, msg, attempt > 0)
	}
	if err != nil {
		return err
	}
	if result.Conversation != 0 {
		d.mgr.chatwoot.update(func(s *ChatwootStatus) { s.Copied++; s.LastError, s.LastErrorAt = "", nil })
	}
	if result.New { // the last one was resolved or deleted
		d.mgr.setAgentAnswers(ctx, d.number(), chat, false)
	}
	return nil
}

// receiptToChatwoot shows agents that their message arrived or was read. In groups that would
// need everyone's receipts, so it is left out there.
func (d *device) receiptToChatwoot(v *events.Receipt) {
	status := ""
	switch v.Type {
	case types.ReceiptTypeDelivered:
		status = "delivered"
	case types.ReceiptTypeRead:
		status = "read"
	}
	if status == "" || v.IsFromMe || v.IsGroup || d.mgr == nil {
		return
	}
	for _, id := range v.MessageIDs {
		msg, ok := d.mgr.chatwoot.agentMessage(id)
		client := d.integrations().chatwoot
		if !ok || client == nil {
			continue
		}
		d.mgr.chatwoot.enqueue(fmt.Sprint("status ", msg.id), func() {
			if err := client.SetStatus(context.Background(), msg.conversation, msg.id, status, ""); err != nil {
				slog.Warn("updating a message in Chatwoot failed", "err", err)
			}
		})
	}
}

func (d *device) personName(ctx context.Context, jid types.JID, evt *events.Message) string {
	name := d.contactName(ctx, jid.String())
	if name == "" && !evt.Info.IsFromMe {
		name = evt.Info.PushName
	}
	if name == "" && jid.Server == types.DefaultUserServer {
		name = "+" + jid.User
	}
	return cmp.Or(name, jid.User)
}

func (d *device) groupName(ctx context.Context, chat types.JID) string {
	if info, err := d.wac.GetGroupInfo(ctx, chat); err == nil && info.Name != "" {
		return info.Name
	}
	return "Group " + chat.User
}

func fileSize(msg *waE2E.Message) uint64 {
	return max(msg.GetImageMessage().GetFileLength(), msg.GetVideoMessage().GetFileLength(), msg.GetPtvMessage().GetFileLength(),
		msg.GetAudioMessage().GetFileLength(), msg.GetDocumentMessage().GetFileLength(), msg.GetStickerMessage().GetFileLength())
}

func bareMime(mimeType string) string {
	bare, _, _ := strings.Cut(mimeType, ";")
	return cmp.Or(strings.TrimSpace(bare), "application/octet-stream")
}

// commonExtensions are for types with several, where the system's first choice is an odd one.
var commonExtensions = map[string]string{
	"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp", "video/mp4": ".mp4",
	"audio/ogg": ".ogg", "audio/mpeg": ".mp3", "audio/mp4": ".m4a", "application/pdf": ".pdf",
}

func fileName(msg *waE2E.Message, kind, mimeType string) string {
	if name := msg.GetDocumentMessage().GetFileName(); name != "" {
		return path.Base(strings.ReplaceAll(name, `\`, "/"))
	}
	extension := commonExtensions[bareMime(mimeType)]
	if extension == "" {
		if all, _ := mime.ExtensionsByType(bareMime(mimeType)); len(all) > 0 {
			extension = all[0]
		}
	}
	return kind + extension
}

// --- From Chatwoot to WhatsApp ---

type chatwootEvent struct {
	Event       string
	ID          int `json:"id"` // of the message
	Content     string
	MessageType string `json:"message_type"`
	Private     bool
	Status      string
	SourceID    string `json:"source_id"`
	Attributes  struct {
		QuotedSource string `json:"in_reply_to_external_id"`
	} `json:"content_attributes"`
	Attachments []struct {
		URL  string `json:"data_url"`
		Type string `json:"file_type"`
	}
	Account struct{ ID int }
	Inbox   struct{ ID int }
	Sender  struct{ Type string }

	Conversation         chatwootConversation // of a message
	chatwootConversation                      // events about a conversation
}

type chatwootConversation struct {
	ID           int `json:"id"`
	InboxID      int `json:"inbox_id"`
	ContactInbox struct {
		SourceID string `json:"source_id"`
	} `json:"contact_inbox"`
	Meta struct {
		Sender struct {
			Phone string `json:"phone_number"`
		}
	}
}

// ChatwootWebhook handles what Chatwoot tells about the inbox. It returns before a message is
// sent, because Chatwoot waits only a few seconds; the agent sees it when sending fails.
func (m *Manager) ChatwootWebhook(token string, body []byte) error {
	settings := m.integrations.Load()
	if settings.chatwoot == nil || subtle.ConstantTimeCompare([]byte(token), []byte(settings.Chatwoot.WebhookToken)) != 1 {
		return ErrChatwootToken
	}
	var evt chatwootEvent
	if err := json.Unmarshal(body, &evt); err != nil {
		return err
	}
	now := time.Now()
	m.chatwoot.update(func(s *ChatwootStatus) { s.LastWebhookAt = &now })
	if evt.Account.ID != settings.Chatwoot.AccountID {
		return nil
	}

	switch evt.Event {
	case "conversation_status_changed":
		if evt.InboxID == settings.Chatwoot.InboxID && evt.Status == "resolved" {
			if d, chat, err := m.chatwootChat(evt.chatwootConversation); err == nil {
				m.setAgentAnswers(context.Background(), d.number(), chat, false)
			}
		}
	case "message_created", "message_updated":
		// Messages that Relix put there have a source. "template" is what Chatwoot answers by itself.
		if evt.Inbox.ID != settings.Chatwoot.InboxID || evt.Private || evt.SourceID != "" || (evt.MessageType != "outgoing" && evt.MessageType != "template") {
			return nil
		}
		// An agent who tries a failed message again sets it back to "sent".
		retry := evt.Event == "message_updated"
		if (retry && evt.Status != "sent") || !m.chatwoot.take(evt.ID, retry) {
			return nil
		}
		m.chatwoot.enqueue(fmt.Sprint("out ", evt.Conversation.ID), func() { m.sendFromChatwoot(settings.chatwoot, evt) })
	}
	return nil
}

// onlyNumber returns the linked number if there is just one.
func (m *Manager) onlyNumber() string {
	m.mu.RLock()
	defer m.mu.RUnlock()
	if len(m.linked) == 1 {
		for _, d := range m.linked {
			return d.number()
		}
	}
	return ""
}

// chatwootChat returns the chat a conversation belongs to, and the number it is with.
func (m *Manager) chatwootChat(c chatwootConversation) (*device, types.JID, error) {
	number, chat, ours := strings.Cut(c.ContactInbox.SourceID, "/")
	if !ours { // an agent started it in Chatwoot
		m.mu.RLock()
		none := len(m.linked) == 0
		m.mu.RUnlock()
		if none {
			return nil, types.EmptyJID, errors.New("No WhatsApp number is linked to Relix.")
		}
		if number = m.onlyNumber(); number == "" {
			return nil, types.EmptyJID, errors.New("Relix has several numbers. Start this chat on WhatsApp or in Relix, so it knows which one to use.")
		}
		if chat = strings.TrimPrefix(c.Meta.Sender.Phone, "+"); chat == "" {
			return nil, types.EmptyJID, errors.New("This contact has no phone number.")
		}
	}
	m.mu.RLock()
	d, ok := m.linked[number]
	m.mu.RUnlock()
	if !ok {
		return nil, types.EmptyJID, errors.New("This WhatsApp number is no longer linked to Relix.")
	}
	return d, parseJID(chat), nil
}

func (m *Manager) sendFromChatwoot(client *chatwoot.Client, evt chatwootEvent) {
	ctx, cancel := context.WithTimeout(context.WithValue(context.Background(), fromChatwoot{}, true), chatwootTimeout)
	defer cancel()
	err := m.sendAgentMessage(ctx, client, evt)
	if err == nil {
		m.chatwoot.update(func(s *ChatwootStatus) { s.Replies++; s.LastError, s.LastErrorAt = "", nil })
		return
	}
	if errors.Is(err, whatsmeow.ErrNotLoggedIn) || errors.Is(err, whatsmeow.ErrNotConnected) {
		err = errors.New("This WhatsApp number is not connected to Relix.")
	}
	slog.Warn("sending a message from Chatwoot failed", "id", evt.ID, "err", err)
	m.chatwoot.failed(err)
	m.chatwoot.mu.Lock()
	m.chatwoot.taken[evt.ID] = false
	m.chatwoot.mu.Unlock()
	if err := client.SetStatus(context.Background(), evt.Conversation.ID, evt.ID, "failed", err.Error()); err != nil {
		slog.Warn("telling Chatwoot about it failed too", "id", evt.ID, "err", err)
	}
}

func (m *Manager) sendAgentMessage(ctx context.Context, client *chatwoot.Client, evt chatwootEvent) error {
	d, chat, err := m.chatwootChat(evt.Conversation)
	if err != nil {
		return err
	}
	if evt.MessageType == "outgoing" && evt.Sender.Type == "user" {
		m.setAgentAnswers(ctx, d.number(), chat, true)
	}
	sent := func(id string, err error) error {
		if err == nil {
			m.chatwoot.sentAs(id, agentMessage{evt.Conversation.ID, evt.ID})
		}
		return err
	}
	to, text := chat.String(), chatwoot.ToWhatsApp(evt.Content)

	files := make([]*chatwoot.File, 0, len(evt.Attachments)) // all of them before anything is sent
	for _, attachment := range evt.Attachments {
		if attachment.URL == "" {
			return errors.New("WhatsApp can't show this kind of attachment.")
		}
		file, err := client.Download(ctx, attachment.URL)
		if err != nil {
			return fmt.Errorf("fetching the file from Chatwoot: %w", err)
		}
		files = append(files, file)
	}
	// The first file that can have a caption takes the text.
	captioned := slices.IndexFunc(files, func(f *chatwoot.File) bool { return !strings.HasPrefix(f.Mime, "audio/") })
	if text != "" && (captioned < 0 || evt.Attributes.QuotedSource != "") {
		if err := sent(m.SendText(ctx, d.id, to, text, evt.Attributes.QuotedSource, "")); err != nil {
			return err
		}
		text = ""
	}
	for i, file := range files {
		caption := ""
		if i == captioned {
			caption = text
		}
		if err := sent(m.sendFile(ctx, d, to, file, caption)); err != nil {
			return err
		}
	}
	return nil
}

// sendFile sends photos and videos the way WhatsApp can show them, and other files as documents.
func (m *Manager) sendFile(ctx context.Context, d *device, to string, file *chatwoot.File, caption string) (string, error) {
	if file.Mime == "audio/x-m4a" {
		file.Mime = "audio/mp4"
	}
	switch file.Mime {
	case "image/jpeg", "image/png", "video/mp4", "video/3gpp", "audio/mpeg", "audio/mp4", "audio/aac", "audio/amr":
		return m.uploadAndSend(ctx, d, to, file.Data, file.Mime, file.Name, caption)
	case "audio/ogg", "audio/opus", "application/ogg": // what WhatsApp's own voice messages are
		return m.uploadAndSendAudio(ctx, d, to, file.Data, "audio/ogg; codecs=opus", true)
	}
	return m.uploadAndSendDocument(ctx, d, to, file.Data, cmp.Or(file.Mime, http.DetectContentType(file.Data)), file.Name, caption)
}

// --- Who answers, the AI or an agent ---

// setAgentAnswers keeps the AI out of a chat, or lets it back in.
func (m *Manager) setAgentAnswers(ctx context.Context, deviceID string, chat types.JID, on bool) {
	query := `DELETE FROM relix_chatwoot_agents WHERE device_id = ? AND chat = ?`
	if on {
		query = `INSERT INTO relix_chatwoot_agents (device_id, chat) VALUES (?, ?) ON CONFLICT DO NOTHING`
	}
	if _, err := m.db.ExecContext(context.WithoutCancel(ctx), m.rewrite(query), deviceID, chat.String()); err != nil {
		slog.Warn("remembering who answers a chat failed", "device", deviceID, "err", err)
	}
}

// agentAnswers reports whether an agent has taken over a chat from the AI.
func (m *Manager) agentAnswers(ctx context.Context, deviceID string, chat types.JID) bool {
	settings := m.integrations.Load()
	if settings == nil || settings.chatwoot == nil || !settings.Chatwoot.PauseAI {
		return false
	}
	var count int
	if err := m.db.QueryRowContext(ctx, m.rewrite(`SELECT COUNT(*) FROM relix_chatwoot_agents WHERE device_id = ? AND chat = ?`), deviceID, chat.String()).Scan(&count); err != nil {
		slog.Warn("reading who answers a chat failed", "device", deviceID, "err", err)
	}
	return count > 0
}
