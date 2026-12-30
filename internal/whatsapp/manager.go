package whatsapp

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strings"
	"sync"
	"text/template"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"

	"github.com/google/uuid"
	"github.com/matramdans/relix/config"
	"github.com/matramdans/relix/internal/ai"
	"github.com/matramdans/relix/internal/chatwoot"
	"github.com/matramdans/relix/internal/n8n"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/appstate"
	"go.mau.fi/whatsmeow/proto/waCommon"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/store/sqlstore"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	waLog "go.mau.fi/whatsmeow/util/log"
	"google.golang.org/protobuf/proto"
)

type DeviceInfo struct {
	ID         string `json:"id"`
	Label      string `json:"label,omitempty"`
	Phone      string `json:"phone,omitempty"`
	Connected  bool   `json:"connected"`
	LoggedIn   bool   `json:"logged_in"`
	QRPending  bool   `json:"qr_pending"`
	WebhookURL string `json:"webhook_url,omitempty"`
}

func (d *device) info() DeviceInfo {
	d.qrMu.RLock()
	qr := d.latestQR
	d.qrMu.RUnlock()

	phone := ""
	if d.wac.Store.ID != nil {
		phone = d.wac.Store.ID.User
	}
	return DeviceInfo{
		ID:         d.id,
		Label:      d.label,
		Phone:      phone,
		Connected:  d.wac.IsConnected(),
		LoggedIn:   d.wac.IsLoggedIn(),
		QRPending:  qr != "",
		WebhookURL: d.webhookURL,
	}
}

// Manager holds all WhatsApp device connections.
// Linked devices are keyed by phone number; pending (pre-scan) by UUID.
type Manager struct {
	mu              sync.RWMutex
	linked          map[string]*device // phone -> device
	pending         map[string]*device // uuid -> device
	container       *sqlstore.Container
	webhookURL      string             // global default
	webhookSecret   string             // HMAC-SHA256 signing secret (optional)
	webhookTemplate *template.Template // nil = use default JSON
	webhookEvents   map[string]bool    // nil = all event types forwarded
	db              *sql.DB            // Relix's own tables
	history         history
	vault           *vault // encrypts stored messages
	Hub             *Hub
	aiMu            sync.RWMutex // guards the fields below, up to aiStatus
	ai              AISettings
	aiSaved         bool // saved through the API, not from relix.yaml
	aiReplier       *ai.Replier
	aiStatus        AIStatus
	aiSaveMu        sync.Mutex // one settings change at a time
	aiConfig        AISettings // from relix.yaml
	dbDriver        string // "sqlite" or "pgx"
	chatwootClient  *chatwoot.Client
	n8nClient       *n8n.Client
}

// rewrite replaces ? placeholders with $1, $2, … for PostgreSQL.
// For SQLite the query is returned unchanged.
func (m *Manager) rewrite(query string) string { return rewrite(m.dbDriver, query) }

func rewrite(driver, query string) string {
	if driver != "pgx" {
		return query
	}
	n := 0
	var b strings.Builder
	for _, c := range query {
		if c == '?' {
			n++
			fmt.Fprintf(&b, "$%d", n)
		} else {
			b.WriteRune(c)
		}
	}
	return b.String()
}

// sqliteWait makes a connection wait for a locked database instead of failing at once.
// whatsmeow and Relix write to the same file through separate connections.
const sqliteWait = "_pragma=busy_timeout(5000)"

// databaseSource returns the driver and connection string for the configured database.
func databaseSource(cfg config.DatabaseConfig) (driver, dsn string) {
	driver, dsn = cfg.Driver, cfg.DSN
	if driver == "" {
		driver = "sqlite"
	}
	if driver == "sqlite" {
		if dsn == "" {
			dsn = "relix.db"
		}
		dsn = "file:" + dsn + "?" + sqliteWait
	}
	if driver == "postgres" {
		driver = "pgx" // the name the PostgreSQL driver registers
	}
	return driver, dsn
}

func NewManager(ctx context.Context, dbCfg config.DatabaseConfig, webhookURL, webhookSecret, webhookTemplateStr string, webhookEvents []string, aiCfg config.AIConfig, chatwootCfg config.ChatwootConfig, n8nCfg config.N8nConfig) (*Manager, error) {
	driver, dsn := databaseSource(dbCfg)

	// whatsmeow needs foreign keys on.
	containerDSN := dsn
	if driver == "sqlite" {
		containerDSN += "&_foreign_keys=on"
	}
	container, err := sqlstore.New(ctx, driver, containerDSN, waLog.Noop)
	if err != nil {
		return nil, err
	}

	// Separate connection for Relix's own tables. Deleted messages are overwritten, not just unlinked.
	if driver == "sqlite" {
		dsn += "&_pragma=secure_delete(1)"
	}
	db, err := sql.Open(driver, dsn)
	if err != nil {
		container.Close()
		return nil, err
	}

	// CREATE TABLE statements differ between dialects.
	timeType := "DATETIME"
	if driver == "pgx" {
		timeType = "TIMESTAMPTZ"
	}
	createWebhooks := `CREATE TABLE IF NOT EXISTS relix_device_webhooks (phone TEXT PRIMARY KEY, webhook_url TEXT NOT NULL)`

	var createScheduled string
	if driver == "pgx" {
		createScheduled = `CREATE TABLE IF NOT EXISTS relix_scheduled_messages (
			id           TEXT PRIMARY KEY,
			device_id    TEXT NOT NULL,
			phone        TEXT NOT NULL,
			message      TEXT NOT NULL,
			scheduled_at TIMESTAMPTZ NOT NULL,
			created_at   TIMESTAMPTZ NOT NULL DEFAULT NOW(),
			sent_at      TIMESTAMPTZ,
			status       TEXT NOT NULL DEFAULT 'pending'
		)`
	} else {
		createScheduled = `CREATE TABLE IF NOT EXISTS relix_scheduled_messages (
			id           TEXT PRIMARY KEY,
			device_id    TEXT NOT NULL,
			phone        TEXT NOT NULL,
			message      TEXT NOT NULL,
			scheduled_at DATETIME NOT NULL,
			created_at   DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
			sent_at      DATETIME,
			status       TEXT NOT NULL DEFAULT 'pending'
		)`
	}

	if _, err = db.ExecContext(ctx, createWebhooks); err != nil {
		db.Close()
		container.Close()
		return nil, err
	}
	if _, err = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS relix_device_labels (phone TEXT PRIMARY KEY, label TEXT NOT NULL)`); err != nil {
		db.Close()
		container.Close()
		return nil, err
	}
	if _, err = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS relix_settings (name TEXT PRIMARY KEY, value TEXT NOT NULL)`); err != nil {
		db.Close()
		container.Close()
		return nil, err
	}
	if _, err = db.ExecContext(ctx, createScheduled); err != nil {
		db.Close()
		container.Close()
		return nil, err
	}
	if _, err = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS relix_device_proxy (
		device_id  TEXT PRIMARY KEY,
		proxy_url  TEXT NOT NULL,
		updated_at `+timeType+` NOT NULL
	)`); err != nil {
		db.Close()
		return nil, err
	}
	if _, err = db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS relix_device_keys (
		key        TEXT PRIMARY KEY,
		device_id  TEXT NOT NULL,
		label      TEXT NOT NULL DEFAULT '',
		created_at `+timeType+` NOT NULL
	)`); err != nil {
		db.Close()
		return nil, err
	}

	var createQueue string
	if driver == "pgx" {
		createQueue = `CREATE TABLE IF NOT EXISTS relix_message_queue (
			id          TEXT PRIMARY KEY,
			device_id   TEXT NOT NULL,
			phone       TEXT NOT NULL,
			message     TEXT NOT NULL,
			status      TEXT NOT NULL DEFAULT 'pending',
			retry_count INTEGER NOT NULL DEFAULT 0,
			max_retries INTEGER NOT NULL DEFAULT 5,
			created_at  TIMESTAMPTZ NOT NULL,
			next_retry  TIMESTAMPTZ NOT NULL,
			sent_at     TIMESTAMPTZ,
			error       TEXT
		)`
	} else {
		createQueue = `CREATE TABLE IF NOT EXISTS relix_message_queue (
			id          TEXT PRIMARY KEY,
			device_id   TEXT NOT NULL,
			phone       TEXT NOT NULL,
			message     TEXT NOT NULL,
			status      TEXT NOT NULL DEFAULT 'pending',
			retry_count INTEGER NOT NULL DEFAULT 0,
			max_retries INTEGER NOT NULL DEFAULT 5,
			created_at  DATETIME NOT NULL,
			next_retry  DATETIME NOT NULL,
			sent_at     DATETIME,
			error       TEXT
		)`
	}
	if _, err = db.ExecContext(ctx, createQueue); err != nil {
		db.Close()
		container.Close()
		return nil, err
	}

	var webhookTmpl *template.Template
	if webhookTemplateStr != "" {
		t, err := template.New("webhook").Parse(webhookTemplateStr)
		if err != nil {
			slog.Warn("webhook_template parse failed, using default JSON", "err", err)
		} else {
			webhookTmpl = t
		}
	}

	var evtMap map[string]bool
	if len(webhookEvents) > 0 {
		evtMap = make(map[string]bool, len(webhookEvents))
		for _, e := range webhookEvents {
			evtMap[e] = true
		}
	}

	var chatwootClient *chatwoot.Client
	if chatwootCfg.URL != "" {
		chatwootClient = chatwoot.New(chatwootCfg.URL, chatwootCfg.APIKey, chatwootCfg.AccountID, chatwootCfg.InboxID)
		slog.Info("chatwoot integration enabled", "url", chatwootCfg.URL)
	}

	var n8nClient *n8n.Client
	if n8nCfg.WebhookURL != "" {
		n8nClient = n8n.New(n8nCfg.WebhookURL, n8nCfg.APIKey)
		slog.Info("n8n integration enabled", "webhook_url", n8nCfg.WebhookURL)
	}

	m := &Manager{
		linked:          make(map[string]*device),
		pending:         make(map[string]*device),
		container:       container,
		webhookURL:      webhookURL,
		webhookSecret:   webhookSecret,
		webhookTemplate: webhookTmpl,
		webhookEvents:   evtMap,
		db:              db,
		Hub:             newHub(),
		dbDriver:        driver,
		chatwootClient:  chatwootClient,
		n8nClient:       n8nClient,
	}
	if err := m.initAI(ctx, aiCfg); err != nil {
		db.Close()
		container.Close()
		return nil, err
	}
	if err := m.initHistory(ctx, dbCfg); err != nil {
		db.Close()
		container.Close()
		return nil, err
	}
	m.startScheduler(ctx)
	m.startQueueProcessor(ctx)
	return m, nil
}

func (m *Manager) makeChatwootPostFunc() func(ctx context.Context, phone, pushName, message string) {
	if m.chatwootClient == nil {
		return nil
	}
	cl := m.chatwootClient
	return func(ctx context.Context, phone, pushName, message string) {
		if err := cl.SendMessage(ctx, phone, pushName, message); err != nil {
			slog.Warn("chatwoot delivery failed", "phone", phone, "err", err)
		}
	}
}

func (m *Manager) makeN8nPostFunc() func(ctx context.Context, from, pushName, messageID, message string, ts time.Time) {
	if m.n8nClient == nil {
		return nil
	}
	cl := m.n8nClient
	return func(ctx context.Context, from, pushName, messageID, message string, ts time.Time) {
		if err := cl.Send(ctx, from, pushName, messageID, message, ts); err != nil {
			slog.Warn("n8n delivery failed", "from", from, "err", err)
		}
	}
}

func (m *Manager) loadWebhookURLs(ctx context.Context) map[string]string {
	rows, err := m.db.QueryContext(ctx, `SELECT phone, webhook_url FROM relix_device_webhooks`)
	if err != nil {
		slog.Warn("failed to load webhook urls", "err", err)
		return nil
	}
	defer rows.Close()
	out := make(map[string]string)
	for rows.Next() {
		var phone, url string
		if err := rows.Scan(&phone, &url); err == nil {
			out[phone] = url
		}
	}
	return out
}

func (m *Manager) saveWebhookURL(phone, url string) {
	var q string
	if m.dbDriver == "pgx" {
		q = `INSERT INTO relix_device_webhooks (phone, webhook_url) VALUES ($1, $2) ON CONFLICT (phone) DO UPDATE SET webhook_url = EXCLUDED.webhook_url`
	} else {
		q = `INSERT OR REPLACE INTO relix_device_webhooks (phone, webhook_url) VALUES (?, ?)`
	}
	if _, err := m.db.Exec(q, phone, url); err != nil {
		slog.Error("failed to save webhook url", "phone", phone, "err", err)
	}
}

func (m *Manager) deleteWebhookURL(phone string) {
	m.db.Exec(m.rewrite(`DELETE FROM relix_device_webhooks WHERE phone = ?`), phone)
}

func (m *Manager) loadLabel(ctx context.Context, phone string) string {
	var label string
	err := m.db.QueryRowContext(ctx, m.rewrite(`SELECT label FROM relix_device_labels WHERE phone = ?`), phone).Scan(&label)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		slog.Warn("failed to load device label", "phone", phone, "err", err)
	}
	return label
}

func (m *Manager) saveLabel(ctx context.Context, phone, label string) error {
	if label == "" {
		_, err := m.db.ExecContext(ctx, m.rewrite(`DELETE FROM relix_device_labels WHERE phone = ?`), phone)
		return err
	}
	_, err := m.db.ExecContext(ctx, m.rewrite(`INSERT INTO relix_device_labels (phone, label) VALUES (?, ?)
		ON CONFLICT (phone) DO UPDATE SET label = excluded.label`), phone, label)
	return err
}

// linkLabel stores the label chosen while linking, or restores the one this number already had.
// The caller must hold m.mu.
func (m *Manager) linkLabel(d *device, phone string) {
	ctx := context.Background()
	if d.label == "" {
		d.label = m.loadLabel(ctx, phone)
	} else if err := m.saveLabel(ctx, phone, d.label); err != nil {
		slog.Error("failed to save device label", "phone", phone, "err", err)
	}
}

// SetDeviceLabel names a device. An empty label removes the name.
func (m *Manager) SetDeviceLabel(ctx context.Context, deviceID, label string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, ok := m.find(deviceID)
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	// A pending device has no number yet; linkLabel saves its label later.
	if _, linked := m.linked[deviceID]; linked {
		if err := m.saveLabel(ctx, deviceID, label); err != nil {
			return err
		}
	}
	d.label = label
	return nil
}

// newDevice wraps a WhatsApp session. An empty webhookURL means the global default.
func (m *Manager) newDevice(ds *store.Device, id, label, webhookURL string) *device {
	if webhookURL == "" {
		webhookURL = m.webhookURL
	}
	d := &device{
		mgr:             m,
		id:              id,
		label:           label,
		wac:             whatsmeow.NewClient(ds, waLog.Noop),
		webhookURL:      webhookURL,
		webhookSecret:   m.webhookSecret,
		webhookTemplate: m.webhookTemplate,
		webhookEvents:   m.webhookEvents,
		broadcast:       m.Hub.Broadcast,
		msgCache:        make(map[string]*events.Message),
		aiReply:         m.replyWithAI,
		chatwootPost:    m.makeChatwootPostFunc(),
		n8nPost:         m.makeN8nPostFunc(),
	}
	d.askPhone = func(ctx context.Context, oldest *types.MessageInfo) (string, error) {
		resp, err := d.wac.SendPeerMessage(ctx, d.wac.BuildHistorySyncRequest(oldest, phoneHistoryPage))
		return resp.ID, err
	}
	d.wac.AddEventHandler(d.handleEvent)
	return d
}

// ConnectAll reconnects all previously linked devices from the store.
func (m *Manager) ConnectAll(ctx context.Context) error {
	webhooks := m.loadWebhookURLs(ctx)

	devices, err := m.container.GetAllDevices(ctx)
	if err != nil {
		return err
	}
	for _, ds := range devices {
		if ds.ID == nil {
			continue
		}
		phone := ds.ID.User
		d := m.newDevice(ds, phone, m.loadLabel(ctx, phone), webhooks[phone])
		// Apply per-device proxy if configured
		if proxyURL, _ := m.GetDeviceProxy(ctx, phone); proxyURL != "" {
			if err := d.wac.SetProxyAddress(proxyURL); err != nil {
				slog.Warn("failed to set proxy for device", "phone", phone, "err", err)
			}
		}
		if err := d.wac.Connect(); err != nil {
			slog.Warn("failed to reconnect device", "phone", phone, "err", err)
		} else {
			metricDevicesConnected.Inc()
		}
		m.linked[phone] = d
	}
	return nil
}

func (m *Manager) DisconnectAll() {
	m.mu.RLock()
	for _, d := range m.linked {
		d.wac.Disconnect()
		metricDevicesConnected.Dec()
	}
	for _, d := range m.pending {
		d.wac.Disconnect()
	}
	m.mu.RUnlock()
	m.db.Close()
}

func (m *Manager) Devices() []DeviceInfo {
	m.mu.RLock()
	defer m.mu.RUnlock()
	out := make([]DeviceInfo, 0, len(m.linked)+len(m.pending))
	for _, d := range m.linked {
		out = append(out, d.info())
	}
	for _, d := range m.pending {
		out = append(out, d.info())
	}
	return out
}

// AddDevice starts a new QR scan flow. webhookURL overrides the global default for this device.
func (m *Manager) AddDevice(ctx context.Context, webhookURL, label string) (string, error) {
	id := uuid.New().String()
	d := m.newDevice(m.container.NewDevice(), id, label, webhookURL)
	wac := d.wac

	// The QR session must outlive the HTTP request that started it.
	qrChan, err := wac.GetQRChannel(context.WithoutCancel(ctx))
	if err != nil {
		return "", err
	}
	if err := wac.Connect(); err != nil {
		return "", err
	}

	go func() {
		for evt := range qrChan {
			switch evt.Event {
			case "code":
				d.qrMu.Lock()
				d.latestQR = evt.Code
				d.qrMu.Unlock()
			case "success":
				d.qrMu.Lock()
				d.latestQR = ""
				d.qrMu.Unlock()

				m.mu.Lock()
				delete(m.pending, id)
				phone := wac.Store.ID.User
				d.id = phone
				m.linkLabel(d, phone)
				m.linked[phone] = d
				m.mu.Unlock()

				m.saveWebhookURL(phone, d.webhookURL)
				metricDevicesConnected.Inc()
				slog.Info("device linked", "phone", phone)
			}
		}
		d.qrMu.Lock()
		d.latestQR = ""
		d.qrMu.Unlock()
	}()

	m.mu.Lock()
	m.pending[id] = d
	m.mu.Unlock()

	return id, nil
}

// parseJID parses a phone number or full JID string into a types.JID.
// Supports @g.us (groups), @s.whatsapp.net and @lid (users); bare numbers default to user server.
func parseJID(input string) types.JID {
	if strings.HasSuffix(input, "@g.us") {
		return types.NewJID(strings.TrimSuffix(input, "@g.us"), types.GroupServer)
	}
	if strings.HasSuffix(input, "@s.whatsapp.net") {
		return types.NewJID(strings.TrimSuffix(input, "@s.whatsapp.net"), types.DefaultUserServer)
	}
	if strings.HasSuffix(input, "@lid") {
		return types.NewJID(strings.TrimSuffix(input, "@lid"), types.HiddenUserServer)
	}
	return types.NewJID(input, types.DefaultUserServer)
}

// messageAddress returns the chat and sender a message has to be referenced by, and whether
// someone else wrote it. Known messages keep the address they arrived with, which can be a
// hidden ID (LID) even though the API reports phone numbers. Others use the caller's values.
func (d *device) messageAddress(messageID, chat, sender string) (chatJID, senderJID types.JID, received bool) {
	if evt := d.lookup(messageID); evt != nil {
		return evt.Info.Chat.ToNonAD(), evt.Info.Sender.ToNonAD(), !evt.Info.IsFromMe
	}
	if sender != "" {
		senderJID = parseJID(sender)
	}
	return parseJID(chat), senderJID, false
}

func (m *Manager) find(id string) (*device, bool) {
	if d, ok := m.linked[id]; ok {
		return d, true
	}
	if d, ok := m.pending[id]; ok {
		return d, true
	}
	return nil, false
}

func (m *Manager) GetQR(id string) string {
	m.mu.RLock()
	d, ok := m.find(id)
	m.mu.RUnlock()
	if !ok {
		return ""
	}
	d.qrMu.RLock()
	defer d.qrMu.RUnlock()
	return d.latestQR
}

func (m *Manager) DeviceStatus(id string) (DeviceInfo, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	d, ok := m.find(id)
	if !ok {
		return DeviceInfo{}, false
	}
	return d.info(), true
}

// SendText sends a text message. If quotedID is set, the message is sent as a reply.
func (m *Manager) SendText(ctx context.Context, deviceID, phone, text, quotedID, quotedSender string) (string, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("device %q not found", deviceID)
	}

	jid := parseJID(phone)

	if quotedID != "" {
		_, senderJID, _ := d.messageAddress(quotedID, phone, quotedSender)

		// Look up the original message to populate the quoted preview.
		var quotedMsg *waE2E.Message
		if orig := d.lookup(quotedID); orig != nil {
			// Extract just the text so WhatsApp renders the preview correctly.
			if t := orig.Message.GetConversation(); t != "" {
				quotedMsg = &waE2E.Message{Conversation: proto.String(t)}
			} else if etm := orig.Message.GetExtendedTextMessage(); etm != nil && etm.Text != nil {
				quotedMsg = &waE2E.Message{Conversation: proto.String(etm.GetText())}
			} else {
				quotedMsg = orig.Message
			}
		} else {
			quotedMsg = &waE2E.Message{Conversation: proto.String("")}
		}

		resp, err := d.send(ctx, jid, &waE2E.Message{
			ExtendedTextMessage: &waE2E.ExtendedTextMessage{
				Text: proto.String(text),
				ContextInfo: &waE2E.ContextInfo{
					StanzaID:      proto.String(quotedID),
					Participant:   proto.String(senderJID.String()),
					QuotedMessage: quotedMsg,
				},
			},
		})
		if err == nil {
			metricMessagesSent.WithLabelValues(deviceID).Inc()
		}
		return resp.ID, err
	}

	resp, err := d.send(ctx, jid, &waE2E.Message{
		Conversation: proto.String(text),
	})
	if err == nil {
		metricMessagesSent.WithLabelValues(deviceID).Inc()
	}
	return resp.ID, err
}

// MarkRead marks a message as read.
func (m *Manager) MarkRead(ctx context.Context, deviceID, phone, messageID, senderPhone string) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}

	chatJID, senderJID, _ := d.messageAddress(messageID, phone, senderPhone)

	if err := d.wac.MarkRead(ctx, []types.MessageID{messageID}, time.Now(), chatJID, senderJID); err != nil {
		return err
	}
	return m.MarkChatRead(ctx, deviceID, d.phoneJID(chatJID, types.EmptyJID).String())
}

// PhoneCheck is the result of checking whether a phone number is on WhatsApp.
type PhoneCheck struct {
	Phone  string `json:"phone"`
	IsOnWA bool   `json:"is_on_whatsapp"`
	JID    string `json:"jid,omitempty"`
}

// CheckPhones checks whether one or more phone numbers are registered on WhatsApp.
func (m *Manager) CheckPhones(ctx context.Context, deviceID string, phones []string) ([]PhoneCheck, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("device %q not found", deviceID)
	}

	resp, err := d.wac.IsOnWhatsApp(ctx, phones)
	if err != nil {
		return nil, err
	}

	out := make([]PhoneCheck, 0, len(resp))
	for _, r := range resp {
		out = append(out, PhoneCheck{
			Phone:  r.Query,
			IsOnWA: r.IsIn,
			JID:    r.JID.String(),
		})
	}
	return out, nil
}

const maxMediaBytes = 50 << 20 // 50 MB

// SendMedia downloads media from a URL then sends it.
func (m *Manager) SendMedia(ctx context.Context, deviceID, phone, mediaURL, caption string) (string, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("device %q not found", deviceID)
	}

	resp, err := http.Get(mediaURL)
	if err != nil {
		return "", fmt.Errorf("download: %w", err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxMediaBytes+1))
	if err != nil {
		return "", fmt.Errorf("read body: %w", err)
	}
	if int64(len(data)) > maxMediaBytes {
		return "", fmt.Errorf("media too large (max 50 MB)")
	}

	mimeType := strings.Split(resp.Header.Get("Content-Type"), ";")[0]
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}

	filename := path.Base(mediaURL)
	if filename == "" || filename == "." || filename == "/" {
		filename = ""
	}

	return m.uploadAndSend(ctx, d, phone, data, mimeType, filename, caption)
}

// SendMediaData sends media from raw bytes, for direct file uploads.
func (m *Manager) SendMediaData(ctx context.Context, deviceID, phone string, data []byte, mimeType, filename, caption string) (string, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("device %q not found", deviceID)
	}
	return m.uploadAndSend(ctx, d, phone, data, mimeType, filename, caption)
}

// SendAudio downloads audio from a URL and sends it.
// Set ptt=true to send as a voice note (push-to-talk).
func (m *Manager) SendAudio(ctx context.Context, deviceID, phone, audioURL string, ptt bool) (string, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("device %q not found", deviceID)
	}
	resp, err := http.Get(audioURL)
	if err != nil {
		return "", fmt.Errorf("download: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxMediaBytes+1))
	if err != nil {
		return "", fmt.Errorf("read body: %w", err)
	}
	if int64(len(data)) > maxMediaBytes {
		return "", fmt.Errorf("media too large (max 50 MB)")
	}
	mimeType := strings.Split(resp.Header.Get("Content-Type"), ";")[0]
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}
	return m.uploadAndSendAudio(ctx, d, phone, data, mimeType, ptt)
}

// SendAudioData sends audio from raw bytes.
// Set ptt=true to send as a voice note (push-to-talk).
func (m *Manager) SendAudioData(ctx context.Context, deviceID, phone string, data []byte, mimeType string, ptt bool) (string, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("device %q not found", deviceID)
	}
	return m.uploadAndSendAudio(ctx, d, phone, data, mimeType, ptt)
}

func (m *Manager) uploadAndSendAudio(ctx context.Context, d *device, phone string, data []byte, mimeType string, ptt bool) (string, error) {
	jid := parseJID(phone)
	up, err := d.wac.Upload(ctx, data, whatsmeow.MediaAudio)
	if err != nil {
		return "", fmt.Errorf("upload: %w", err)
	}
	resp, err := d.send(ctx, jid, &waE2E.Message{
		AudioMessage: &waE2E.AudioMessage{
			URL:           proto.String(up.URL),
			DirectPath:    proto.String(up.DirectPath),
			MediaKey:      up.MediaKey,
			FileEncSHA256: up.FileEncSHA256,
			FileSHA256:    up.FileSHA256,
			FileLength:    proto.Uint64(up.FileLength),
			Mimetype:      proto.String(mimeType),
			PTT:           proto.Bool(ptt),
		},
	})
	if err == nil {
		metricMessagesSent.WithLabelValues(d.id).Inc()
	}
	return resp.ID, err
}

// SendDocument downloads a file from a URL and sends it as a document.
// If filename is empty it is derived from the URL path.
func (m *Manager) SendDocument(ctx context.Context, deviceID, phone, docURL, filename, caption string) (string, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("device %q not found", deviceID)
	}
	resp, err := http.Get(docURL)
	if err != nil {
		return "", fmt.Errorf("download: %w", err)
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxMediaBytes+1))
	if err != nil {
		return "", fmt.Errorf("read body: %w", err)
	}
	if int64(len(data)) > maxMediaBytes {
		return "", fmt.Errorf("media too large (max 50 MB)")
	}
	mimeType := strings.Split(resp.Header.Get("Content-Type"), ";")[0]
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}
	if filename == "" {
		filename = path.Base(docURL)
		if filename == "." || filename == "/" {
			filename = "file"
		}
	}
	return m.uploadAndSendDocument(ctx, d, phone, data, mimeType, filename, caption)
}

// SendDocumentData sends a document from raw bytes.
func (m *Manager) SendDocumentData(ctx context.Context, deviceID, phone string, data []byte, mimeType, filename, caption string) (string, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("device %q not found", deviceID)
	}
	return m.uploadAndSendDocument(ctx, d, phone, data, mimeType, filename, caption)
}

func (m *Manager) uploadAndSendDocument(ctx context.Context, d *device, phone string, data []byte, mimeType, filename, caption string) (string, error) {
	jid := parseJID(phone)
	if filename == "" {
		if exts, _ := mime.ExtensionsByType(mimeType); len(exts) > 0 {
			filename = "file" + exts[0]
		} else {
			filename = "file"
		}
	}
	up, err := d.wac.Upload(ctx, data, whatsmeow.MediaDocument)
	if err != nil {
		return "", fmt.Errorf("upload: %w", err)
	}
	resp, err := d.send(ctx, jid, &waE2E.Message{
		DocumentMessage: &waE2E.DocumentMessage{
			URL:           proto.String(up.URL),
			DirectPath:    proto.String(up.DirectPath),
			MediaKey:      up.MediaKey,
			FileEncSHA256: up.FileEncSHA256,
			FileSHA256:    up.FileSHA256,
			FileLength:    proto.Uint64(up.FileLength),
			Mimetype:      proto.String(mimeType),
			FileName:      proto.String(filename),
			Caption:       proto.String(caption),
		},
	})
	if err == nil {
		metricMessagesSent.WithLabelValues(d.id).Inc()
	}
	return resp.ID, err
}

func (m *Manager) uploadAndSend(ctx context.Context, d *device, phone string, data []byte, mimeType, filename, caption string) (string, error) {
	jid := parseJID(phone)

	if strings.HasPrefix(mimeType, "image/") {
		up, err := d.wac.Upload(ctx, data, whatsmeow.MediaImage)
		if err != nil {
			return "", fmt.Errorf("upload: %w", err)
		}
		resp, err := d.send(ctx, jid, &waE2E.Message{
			ImageMessage: &waE2E.ImageMessage{
				URL:           proto.String(up.URL),
				DirectPath:    proto.String(up.DirectPath),
				MediaKey:      up.MediaKey,
				FileEncSHA256: up.FileEncSHA256,
				FileSHA256:    up.FileSHA256,
				FileLength:    proto.Uint64(up.FileLength),
				Mimetype:      proto.String(mimeType),
				Caption:       proto.String(caption),
			},
		})
		if err == nil {
			metricMessagesSent.WithLabelValues(d.id).Inc()
		}
		return resp.ID, err
	}

	if strings.HasPrefix(mimeType, "video/") {
		up, err := d.wac.Upload(ctx, data, whatsmeow.MediaVideo)
		if err != nil {
			return "", fmt.Errorf("upload: %w", err)
		}
		resp, err := d.send(ctx, jid, &waE2E.Message{
			VideoMessage: &waE2E.VideoMessage{
				URL:           proto.String(up.URL),
				DirectPath:    proto.String(up.DirectPath),
				MediaKey:      up.MediaKey,
				FileEncSHA256: up.FileEncSHA256,
				FileSHA256:    up.FileSHA256,
				FileLength:    proto.Uint64(up.FileLength),
				Mimetype:      proto.String(mimeType),
				Caption:       proto.String(caption),
			},
		})
		return resp.ID, err
	}

	if strings.HasPrefix(mimeType, "audio/") {
		up, err := d.wac.Upload(ctx, data, whatsmeow.MediaAudio)
		if err != nil {
			return "", fmt.Errorf("upload: %w", err)
		}
		resp, err := d.send(ctx, jid, &waE2E.Message{
			AudioMessage: &waE2E.AudioMessage{
				URL:           proto.String(up.URL),
				DirectPath:    proto.String(up.DirectPath),
				MediaKey:      up.MediaKey,
				FileEncSHA256: up.FileEncSHA256,
				FileSHA256:    up.FileSHA256,
				FileLength:    proto.Uint64(up.FileLength),
				Mimetype:      proto.String(mimeType),
				PTT:           proto.Bool(false),
			},
		})
		if err == nil {
			metricMessagesSent.WithLabelValues(d.id).Inc()
		}
		return resp.ID, err
	}

	if filename == "" {
		if exts, _ := mime.ExtensionsByType(mimeType); len(exts) > 0 {
			filename = "file" + exts[0]
		} else {
			filename = "file"
		}
	}

	up, err := d.wac.Upload(ctx, data, whatsmeow.MediaDocument)
	if err != nil {
		return "", fmt.Errorf("upload: %w", err)
	}
	resp, err := d.send(ctx, jid, &waE2E.Message{
		DocumentMessage: &waE2E.DocumentMessage{
			URL:           proto.String(up.URL),
			DirectPath:    proto.String(up.DirectPath),
			MediaKey:      up.MediaKey,
			FileEncSHA256: up.FileEncSHA256,
			FileSHA256:    up.FileSHA256,
			FileLength:    proto.Uint64(up.FileLength),
			Mimetype:      proto.String(mimeType),
			FileName:      proto.String(filename),
			Caption:       proto.String(caption),
		},
	})
	if err == nil {
		metricMessagesSent.WithLabelValues(d.id).Inc()
	}
	return resp.ID, err
}

// SendSticker sends a sticker (webp) to the given phone.
func (m *Manager) SendSticker(ctx context.Context, deviceID, phone string, data []byte) (string, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("device %q not found", deviceID)
	}
	jid := parseJID(phone)
	up, err := d.wac.Upload(ctx, data, whatsmeow.MediaImage)
	if err != nil {
		return "", fmt.Errorf("upload: %w", err)
	}
	resp, err := d.send(ctx, jid, &waE2E.Message{
		StickerMessage: &waE2E.StickerMessage{
			URL:           proto.String(up.URL),
			DirectPath:    proto.String(up.DirectPath),
			MediaKey:      up.MediaKey,
			FileEncSHA256: up.FileEncSHA256,
			FileSHA256:    up.FileSHA256,
			FileLength:    proto.Uint64(up.FileLength),
			Mimetype:      proto.String("image/webp"),
		},
	})
	return resp.ID, err
}

// SendLocation sends a location message.
func (m *Manager) SendLocation(ctx context.Context, deviceID, phone string, lat, lng float64, name, address string) (string, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("device %q not found", deviceID)
	}
	jid := parseJID(phone)
	resp, err := d.send(ctx, jid, &waE2E.Message{
		LocationMessage: &waE2E.LocationMessage{
			DegreesLatitude:  proto.Float64(lat),
			DegreesLongitude: proto.Float64(lng),
			Name:             proto.String(name),
			Address:          proto.String(address),
		},
	})
	return resp.ID, err
}

// SendContact sends a contact vCard message.
func (m *Manager) SendContact(ctx context.Context, deviceID, phone, contactName, contactPhone string) (string, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("device %q not found", deviceID)
	}
	jid := parseJID(phone)
	vcard := "BEGIN:VCARD\r\nVERSION:3.0\r\nFN:" + contactName +
		"\r\nTEL;type=CELL;type=VOICE;waid=" + contactPhone + ":+" + contactPhone +
		"\r\nEND:VCARD"
	resp, err := d.send(ctx, jid, &waE2E.Message{
		ContactMessage: &waE2E.ContactMessage{
			DisplayName: proto.String(contactName),
			Vcard:       proto.String(vcard),
		},
	})
	return resp.ID, err
}

// SendPoll sends a poll message.
func (m *Manager) SendPoll(ctx context.Context, deviceID, phone, question string, options []string, selectableCount uint32) (string, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("device %q not found", deviceID)
	}
	jid := parseJID(phone)
	opts := make([]*waE2E.PollCreationMessage_Option, len(options))
	for i, o := range options {
		opts[i] = &waE2E.PollCreationMessage_Option{OptionName: proto.String(o)}
	}
	resp, err := d.send(ctx, jid, &waE2E.Message{
		PollCreationMessage: &waE2E.PollCreationMessage{
			Name:                   proto.String(question),
			Options:                opts,
			SelectableOptionsCount: proto.Uint32(selectableCount),
		},
	})
	return resp.ID, err
}

// SetTyping sends a typing or paused presence to the chat.
func (m *Manager) SetTyping(ctx context.Context, deviceID, phone string, composing bool) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	jid := parseJID(phone)
	state := types.ChatPresenceComposing
	if !composing {
		state = types.ChatPresencePaused
	}
	return d.wac.SendChatPresence(ctx, jid, state, types.ChatPresenceMediaText)
}

// RevokeMessage deletes a sent message for everyone.
func (m *Manager) RevokeMessage(ctx context.Context, deviceID, phone, messageID, senderPhone string) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	chatJID := parseJID(phone)
	senderJID := types.EmptyJID // empty means the message is our own
	if senderPhone != "" {
		senderJID = parseJID(senderPhone)
	}
	_, err := d.send(ctx, chatJID, d.wac.BuildRevoke(chatJID, senderJID, messageID))
	return err
}

// ReactMessage sends an emoji reaction to a message. Empty emoji removes the reaction.
func (m *Manager) ReactMessage(ctx context.Context, deviceID, phone, messageID, senderPhone, emoji string) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	chatJID, senderJID, _ := d.messageAddress(messageID, phone, senderPhone)
	fromMe := d.isOwn(senderJID)
	_, err := d.send(ctx, chatJID, &waE2E.Message{
		ReactionMessage: &waE2E.ReactionMessage{
			Key: &waCommon.MessageKey{
				RemoteJID:   proto.String(chatJID.String()),
				FromMe:      proto.Bool(fromMe),
				ID:          proto.String(messageID),
				Participant: proto.String(senderJID.String()),
			},
			Text:              proto.String(emoji),
			SenderTimestampMS: proto.Int64(time.Now().UnixMilli()),
		},
	})
	return err
}

// EditMessage edits a previously sent text message (within 15 minutes).
func (m *Manager) EditMessage(ctx context.Context, deviceID, phone, messageID, newText string) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	chatJID := parseJID(phone)
	_, err := d.send(ctx, chatJID, d.wac.BuildEdit(chatJID, messageID, &waE2E.Message{
		Conversation: proto.String(newText),
	}))
	return err
}

// DownloadMedia downloads the file of a message Relix still has.
func (m *Manager) DownloadMedia(ctx context.Context, deviceID, messageID string) ([]byte, string, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return nil, "", fmt.Errorf("device %q not found", deviceID)
	}

	evt := d.lookup(messageID)
	if evt == nil || proto.Size(evt.Message) == 0 {
		return nil, "", fmt.Errorf("message %q not found", messageID)
	}

	data, err := d.wac.DownloadAny(ctx, evt.Message)
	if errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith403) || errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith404) || errors.Is(err, whatsmeow.ErrMediaDownloadFailedWith410) {
		return nil, "", errors.New("WhatsApp no longer has this file; open it on the phone")
	}
	if err != nil {
		return nil, "", fmt.Errorf("download: %w", err)
	}

	_, _, mimeType, _ := describe(evt.Message)
	if mimeType == "" {
		mimeType = http.DetectContentType(data)
	}

	return data, mimeType, nil
}

func (m *Manager) RemoveDevice(ctx context.Context, id string) error {
	m.mu.Lock()
	d, ok := m.find(id)
	if !ok {
		m.mu.Unlock()
		return fmt.Errorf("device %q not found", id)
	}
	delete(m.linked, id)
	delete(m.pending, id)
	m.mu.Unlock()

	m.deleteWebhookURL(id)
	if err := m.saveLabel(ctx, id, ""); err != nil {
		slog.Warn("failed to delete device label", "id", id, "err", err)
	}
	metricDevicesConnected.Dec()

	if err := d.wac.Logout(ctx); err != nil {
		slog.Warn("logout error (continuing)", "err", err)
	}
	d.wac.Disconnect()
	m.deleteMessages(context.WithoutCancel(ctx), id, "")
	return nil
}

// ReconnectDevice reconnects a disconnected device without re-scanning QR.
func (m *Manager) ReconnectDevice(ctx context.Context, deviceID string) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	if d.wac.IsConnected() {
		return nil
	}
	return d.wac.Connect()
}

// AddDeviceWithPairing starts a pairing-code login flow (no QR scan needed).
// Returns the temporary device_id and the 8-character code shown to the user.
func (m *Manager) AddDeviceWithPairing(ctx context.Context, phone, webhookURL, label string) (string, string, error) {
	id := uuid.New().String()
	d := m.newDevice(m.container.NewDevice(), id, label, webhookURL)
	wac := d.wac

	if err := wac.Connect(); err != nil {
		return "", "", err
	}

	code, err := wac.PairPhone(ctx, phone, true, whatsmeow.PairClientChrome, "Chrome (Linux)")
	if err != nil {
		wac.Disconnect()
		return "", "", err
	}

	m.mu.Lock()
	m.pending[id] = d
	m.mu.Unlock()

	go func() {
		ticker := time.NewTicker(500 * time.Millisecond)
		timeout := time.After(5 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-timeout:
				return
			case <-ticker.C:
				if wac.Store.ID != nil {
					linkedPhone := wac.Store.ID.User
					d.id = linkedPhone
					m.mu.Lock()
					delete(m.pending, id)
					m.linkLabel(d, linkedPhone)
					m.linked[linkedPhone] = d
					m.mu.Unlock()
					m.saveWebhookURL(linkedPhone, d.webhookURL)
					slog.Info("device linked via pairing code", "phone", linkedPhone)
					return
				}
			}
		}
	}()

	return id, code, nil
}

// --- Group operations ---

func (m *Manager) GetGroupInfo(ctx context.Context, deviceID, groupJID string) (*types.GroupInfo, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("device %q not found", deviceID)
	}
	return d.wac.GetGroupInfo(ctx, parseJID(groupJID))
}

func (m *Manager) CreateGroup(ctx context.Context, deviceID, subject string, participants []string) (*types.GroupInfo, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("device %q not found", deviceID)
	}
	pJIDs := make([]types.JID, len(participants))
	for i, p := range participants {
		pJIDs[i] = parseJID(p)
	}
	return d.wac.CreateGroup(ctx, whatsmeow.ReqCreateGroup{Name: subject, Participants: pJIDs})
}

func (m *Manager) UpdateGroupParticipants(ctx context.Context, deviceID, groupJID string, phones []string, action string) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	pJIDs := make([]types.JID, len(phones))
	for i, p := range phones {
		pJIDs[i] = parseJID(p)
	}
	var change whatsmeow.ParticipantChange
	switch action {
	case "add":
		change = whatsmeow.ParticipantChangeAdd
	case "remove":
		change = whatsmeow.ParticipantChangeRemove
	case "promote":
		change = whatsmeow.ParticipantChangePromote
	case "demote":
		change = whatsmeow.ParticipantChangeDemote
	default:
		return fmt.Errorf("invalid action %q; use add, remove, promote, or demote", action)
	}
	_, err := d.wac.UpdateGroupParticipants(ctx, parseJID(groupJID), pJIDs, change)
	return err
}

func (m *Manager) JoinGroupWithLink(ctx context.Context, deviceID, link string) (string, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("device %q not found", deviceID)
	}
	jid, err := d.wac.JoinGroupWithLink(ctx, link)
	if err != nil {
		return "", err
	}
	return jid.String(), nil
}

func (m *Manager) LeaveGroup(ctx context.Context, deviceID, groupJID string) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	return d.wac.LeaveGroup(ctx, parseJID(groupJID))
}

// --- User operations ---

type ContactInfo struct {
	Phone      string `json:"phone"`
	PictureURL string `json:"picture_url,omitempty"`
}

func (m *Manager) GetContactInfo(ctx context.Context, deviceID string, phones []string) ([]ContactInfo, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("device %q not found", deviceID)
	}
	out := make([]ContactInfo, 0, len(phones))
	for _, phone := range phones {
		ci := ContactInfo{Phone: phone}
		pic, err := d.wac.GetProfilePictureInfo(ctx, parseJID(phone), &whatsmeow.GetProfilePictureParams{Preview: true})
		if err == nil && pic != nil {
			ci.PictureURL = pic.URL
		}
		out = append(out, ci)
	}
	return out, nil
}

func (m *Manager) SetUserBlock(ctx context.Context, deviceID, phone string, block bool) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	action := events.BlocklistChangeActionBlock
	if !block {
		action = events.BlocklistChangeActionUnblock
	}
	_, err := d.wac.UpdateBlocklist(ctx, parseJID(phone), action, "")
	return err
}

func (m *Manager) SubscribePresence(ctx context.Context, deviceID, phone string) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	return d.wac.SubscribePresence(ctx, parseJID(phone))
}

// --- Scheduled messages ---

type ScheduledMessage struct {
	ID          string     `json:"id"`
	DeviceID    string     `json:"device_id"`
	Phone       string     `json:"phone"`
	Message     string     `json:"message"`
	ScheduledAt time.Time  `json:"scheduled_at"`
	CreatedAt   time.Time  `json:"created_at"`
	SentAt      *time.Time `json:"sent_at,omitempty"`
	Status      string     `json:"status"` // pending, sent, failed, cancelled
}

func (m *Manager) ScheduleMessage(ctx context.Context, deviceID, phone, message string, scheduledAt time.Time) (*ScheduledMessage, error) {
	id := uuid.New().String()
	now := time.Now().UTC()
	_, err := m.db.ExecContext(ctx,
		m.rewrite(`INSERT INTO relix_scheduled_messages (id, device_id, phone, message, scheduled_at, created_at, status) VALUES (?, ?, ?, ?, ?, ?, 'pending')`),
		id, deviceID, phone, m.vault.seal(message, id, "message"), scheduledAt.UTC(), now,
	)
	if err != nil {
		return nil, err
	}
	return &ScheduledMessage{
		ID: id, DeviceID: deviceID, Phone: phone, Message: message,
		ScheduledAt: scheduledAt, CreatedAt: now, Status: "pending",
	}, nil
}

func (m *Manager) ListScheduledMessages(ctx context.Context, deviceID string) ([]ScheduledMessage, error) {
	rows, err := m.db.QueryContext(ctx,
		m.rewrite(`SELECT id, device_id, phone, message, scheduled_at, created_at, sent_at, status
		 FROM relix_scheduled_messages WHERE device_id = ? ORDER BY scheduled_at ASC`), deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ScheduledMessage
	for rows.Next() {
		var s ScheduledMessage
		var sentAt sql.NullTime
		if err := rows.Scan(&s.ID, &s.DeviceID, &s.Phone, &s.Message, &s.ScheduledAt, &s.CreatedAt, &sentAt, &s.Status); err != nil {
			continue
		}
		if s.Message, err = m.vault.open(s.Message, s.ID, "message"); err != nil {
			return nil, err
		}
		if sentAt.Valid {
			t := sentAt.Time
			s.SentAt = &t
		}
		out = append(out, s)
	}
	return out, nil
}

func (m *Manager) CancelScheduledMessage(ctx context.Context, id string) error {
	res, err := m.db.ExecContext(ctx,
		m.rewrite(`UPDATE relix_scheduled_messages SET status='cancelled' WHERE id=? AND status='pending'`), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("scheduled message not found or already sent: %s", id)
	}
	return nil
}

func (m *Manager) startScheduler(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		m.processScheduled(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.processScheduled(ctx)
			}
		}
	}()
}

func (m *Manager) processScheduled(ctx context.Context) {
	rows, err := m.db.QueryContext(ctx,
		m.rewrite(`SELECT id, device_id, phone, message FROM relix_scheduled_messages
		 WHERE status='pending' AND scheduled_at <= ? LIMIT 50`),
		time.Now().UTC())
	if err != nil {
		slog.Warn("scheduler query error", "err", err)
		return
	}
	type job struct{ id, deviceID, phone, message string }
	var jobs []job
	for rows.Next() {
		var j job
		if err := rows.Scan(&j.id, &j.deviceID, &j.phone, &j.message); err == nil {
			if j.message, err = m.vault.open(j.message, j.id, "message"); err != nil {
				slog.Warn("a scheduled message is unreadable", "id", j.id, "err", err)
				continue
			}
			jobs = append(jobs, j)
		}
	}
	rows.Close()

	for _, j := range jobs {
		_, sendErr := m.SendText(ctx, j.deviceID, j.phone, j.message, "", "")
		status := "sent"
		if sendErr != nil {
			status = "failed"
			slog.Warn("scheduled send failed", "id", j.id, "err", sendErr)
		}
		now := time.Now().UTC()
		m.db.ExecContext(ctx,
			m.rewrite(`UPDATE relix_scheduled_messages SET status=?, sent_at=? WHERE id=?`),
			status, now, j.id)
	}
}

// --- Blast ---

type BlastResult struct {
	Phone   string `json:"phone"`
	Success bool   `json:"success"`
	Error   string `json:"error,omitempty"`
}

// SendBlast sends a text message to multiple recipients sequentially.
// delayMs adds a pause between sends (0 = no delay).
func (m *Manager) SendBlast(ctx context.Context, deviceID string, phones []string, message string, delayMs int) ([]BlastResult, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("device %q not found", deviceID)
	}
	if delayMs < 0 {
		delayMs = 0
	}
	results := make([]BlastResult, 0, len(phones))
	for i, phone := range phones {
		if i > 0 && delayMs > 0 {
			select {
			case <-ctx.Done():
				return results, ctx.Err()
			case <-time.After(time.Duration(delayMs) * time.Millisecond):
			}
		}
		jid := parseJID(phone)
		_, err := d.send(ctx, jid, &waE2E.Message{
			Conversation: proto.String(message),
		})
		r := BlastResult{Phone: phone, Success: err == nil}
		if err != nil {
			r.Error = err.Error()
		} else {
			metricMessagesSent.WithLabelValues(deviceID).Inc()
		}
		results = append(results, r)
	}
	return results, nil
}

// --- Star / Unstar ---

// StarMessage stars or unstars a message using whatsmeow's app-state API.
// phone is the chat JID (for group chats, the group JID; for 1:1, the contact's phone).
func (m *Manager) StarMessage(ctx context.Context, deviceID, phone, messageID string, starred bool) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	chatJID, sender, received := d.messageAddress(messageID, phone, "")
	if !received {
		sender = *d.wac.Store.ID
	}
	patch := appstate.BuildStar(chatJID, sender, types.MessageID(messageID), !received, starred)
	if err := d.wac.SendAppState(ctx, patch); err != nil {
		return err
	}
	return m.updateMessage(ctx, deviceID, messageID, `starred = ?`, []any{flag(starred)}, `revoked = 0`)
}

// --- WhatsApp Status / Story ---

// SendTextStatus posts a text status (story) visible to your contacts.
// backgroundColor is ARGB hex (e.g. 0xFF1FA9FF for blue).
func (m *Manager) SendTextStatus(ctx context.Context, deviceID, text string, backgroundColor uint32) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	_, err := d.send(ctx, types.StatusBroadcastJID, &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text:           proto.String(text),
			BackgroundArgb: proto.Uint32(backgroundColor),
			Font:           waE2E.ExtendedTextMessage_SYSTEM.Enum(),
		},
	})
	return err
}

// SendImageStatus posts an image status (story) from a public URL.
func (m *Manager) SendImageStatus(ctx context.Context, deviceID, imageURL, caption string) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	resp, err := http.Get(imageURL)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	mimeType := http.DetectContentType(data)
	uploaded, err := d.wac.Upload(ctx, data, whatsmeow.MediaImage)
	if err != nil {
		return err
	}
	_, err = d.send(ctx, types.StatusBroadcastJID, &waE2E.Message{
		ImageMessage: &waE2E.ImageMessage{
			URL:           proto.String(uploaded.URL),
			DirectPath:    proto.String(uploaded.DirectPath),
			MediaKey:      uploaded.MediaKey,
			FileEncSHA256: uploaded.FileEncSHA256,
			FileSHA256:    uploaded.FileSHA256,
			FileLength:    proto.Uint64(uint64(len(data))),
			Mimetype:      proto.String(mimeType),
			Caption:       proto.String(caption),
		},
	})
	return err
}

// --- Newsletter ---

func (m *Manager) GetNewsletterInfo(ctx context.Context, deviceID, jid string) (any, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("device %q not found", deviceID)
	}
	newsJID, err := types.ParseJID(jid)
	if err != nil {
		return nil, err
	}
	return d.wac.GetNewsletterInfo(ctx, newsJID)
}

func (m *Manager) GetSubscribedNewsletters(ctx context.Context, deviceID string) (any, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("device %q not found", deviceID)
	}
	return d.wac.GetSubscribedNewsletters(ctx)
}

func (m *Manager) FollowNewsletter(ctx context.Context, deviceID, jid string) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	newsJID, err := types.ParseJID(jid)
	if err != nil {
		return err
	}
	return d.wac.FollowNewsletter(ctx, newsJID)
}

func (m *Manager) UnfollowNewsletter(ctx context.Context, deviceID, jid string) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	newsJID, err := types.ParseJID(jid)
	if err != nil {
		return err
	}
	return d.wac.UnfollowNewsletter(ctx, newsJID)
}

func (m *Manager) ToggleNewsletterMute(ctx context.Context, deviceID, jid string, muted bool) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	newsJID, err := types.ParseJID(jid)
	if err != nil {
		return err
	}
	return d.wac.NewsletterToggleMute(ctx, newsJID, muted)
}

// --- Per-device Proxy ---

// validateProxyURL checks that the URL is parseable and uses a supported scheme (http, https, socks5).
func validateProxyURL(raw string) error {
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid proxy URL: %w", err)
	}
	switch u.Scheme {
	case "http", "https", "socks5":
	default:
		return fmt.Errorf("unsupported proxy scheme %q; use http, https, or socks5", u.Scheme)
	}
	return nil
}

// SetDeviceProxy persists a proxy URL for a device. Changes take effect on next connect.
// If the device is currently connected, SetProxyAddress is called immediately.
func (m *Manager) SetDeviceProxy(ctx context.Context, deviceID, proxyURL string) error {
	if err := validateProxyURL(proxyURL); err != nil {
		return err
	}
	_, err := m.db.ExecContext(ctx,
		m.rewrite(`INSERT INTO relix_device_proxy (device_id, proxy_url, updated_at) VALUES (?, ?, ?)
			ON CONFLICT (device_id) DO UPDATE SET proxy_url = excluded.proxy_url, updated_at = excluded.updated_at`),
		deviceID, proxyURL, time.Now().UTC(),
	)
	if err != nil {
		return err
	}
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if ok {
		d.wac.SetProxyAddress(proxyURL) //nolint:errcheck
	}
	return nil
}

// GetDeviceProxy returns the proxy URL for a device, or "" if none is set.
func (m *Manager) GetDeviceProxy(ctx context.Context, deviceID string) (string, error) {
	var proxyURL string
	err := m.db.QueryRowContext(ctx,
		m.rewrite(`SELECT proxy_url FROM relix_device_proxy WHERE device_id = ?`), deviceID,
	).Scan(&proxyURL)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return proxyURL, err
}

// RemoveDeviceProxy removes the proxy setting for a device.
func (m *Manager) RemoveDeviceProxy(ctx context.Context, deviceID string) error {
	_, err := m.db.ExecContext(ctx,
		m.rewrite(`DELETE FROM relix_device_proxy WHERE device_id = ?`), deviceID,
	)
	return err
}

// --- Per-device API keys ---

// DeviceKey represents an API key scoped to a specific device.
type DeviceKey struct {
	Key       string    `json:"key"`
	DeviceID  string    `json:"device_id"`
	Label     string    `json:"label"`
	CreatedAt time.Time `json:"created_at"`
}

// CreateDeviceKey generates and stores a new API key for the given device.
func (m *Manager) CreateDeviceKey(ctx context.Context, deviceID, label string) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	key := hex.EncodeToString(b)
	now := time.Now().UTC()
	_, err := m.db.ExecContext(ctx,
		m.rewrite(`INSERT INTO relix_device_keys (key, device_id, label, created_at) VALUES (?, ?, ?, ?)`),
		key, deviceID, label, now,
	)
	if err != nil {
		return "", err
	}
	return key, nil
}

// ListDeviceKeys returns all keys for a device.
func (m *Manager) ListDeviceKeys(ctx context.Context, deviceID string) ([]DeviceKey, error) {
	rows, err := m.db.QueryContext(ctx,
		m.rewrite(`SELECT key, device_id, label, created_at FROM relix_device_keys WHERE device_id = ? ORDER BY created_at ASC`),
		deviceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []DeviceKey
	for rows.Next() {
		var dk DeviceKey
		if err := rows.Scan(&dk.Key, &dk.DeviceID, &dk.Label, &dk.CreatedAt); err != nil {
			continue
		}
		out = append(out, dk)
	}
	return out, nil
}

// RevokeDeviceKey deletes a key.
func (m *Manager) RevokeDeviceKey(ctx context.Context, key string) error {
	res, err := m.db.ExecContext(ctx, m.rewrite(`DELETE FROM relix_device_keys WHERE key = ?`), key)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("key not found: %s", key)
	}
	return nil
}

// LookupDeviceKey returns the deviceID for a given key, or "" if not found.
func (m *Manager) LookupDeviceKey(ctx context.Context, key string) (string, error) {
	var deviceID string
	err := m.db.QueryRowContext(ctx, m.rewrite(`SELECT device_id FROM relix_device_keys WHERE key = ?`), key).Scan(&deviceID)
	if err == sql.ErrNoRows {
		return "", nil
	}
	return deviceID, err
}

// --- Message actions ---

// SendMention sends a text message to a group, mentioning specific participants.
func (m *Manager) SendMention(ctx context.Context, deviceID, groupJID, message string, mentions []string) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	mentionJIDs := make([]string, len(mentions))
	for i, mn := range mentions {
		if strings.HasSuffix(mn, "@s.whatsapp.net") {
			mentionJIDs[i] = mn
		} else {
			mentionJIDs[i] = mn + "@s.whatsapp.net"
		}
	}
	jid := parseJID(groupJID)
	_, err := d.send(ctx, jid, &waE2E.Message{
		ExtendedTextMessage: &waE2E.ExtendedTextMessage{
			Text: proto.String(message),
			ContextInfo: &waE2E.ContextInfo{
				MentionedJID: mentionJIDs,
			},
		},
	})
	if err == nil {
		metricMessagesSent.WithLabelValues(deviceID).Inc()
	}
	return err
}

// ForwardMessage forwards a message Relix still has to another recipient.
func (m *Manager) ForwardMessage(ctx context.Context, deviceID, messageID, to string) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}

	orig := d.lookup(messageID)
	if orig == nil || proto.Size(orig.Message) == 0 {
		return fmt.Errorf("message %q not found", messageID)
	}

	toJID := parseJID(to)

	// For text messages, use ExtendedTextMessage with forwarding context.
	if text := orig.Message.GetConversation(); text != "" {
		_, err := d.send(ctx, toJID, &waE2E.Message{
			ExtendedTextMessage: &waE2E.ExtendedTextMessage{
				Text: proto.String(text),
				ContextInfo: &waE2E.ContextInfo{
					IsForwarded:     proto.Bool(true),
					ForwardingScore: proto.Uint32(1),
				},
			},
		})
		if err == nil {
			metricMessagesSent.WithLabelValues(deviceID).Inc()
		}
		return err
	}
	if etm := orig.Message.GetExtendedTextMessage(); etm != nil && etm.Text != nil {
		_, err := d.send(ctx, toJID, &waE2E.Message{
			ExtendedTextMessage: &waE2E.ExtendedTextMessage{
				Text: proto.String(etm.GetText()),
				ContextInfo: &waE2E.ContextInfo{
					IsForwarded:     proto.Bool(true),
					ForwardingScore: proto.Uint32(1),
				},
			},
		})
		if err == nil {
			metricMessagesSent.WithLabelValues(deviceID).Inc()
		}
		return err
	}

	// For media and other message types, re-send the original message as-is.
	_, err := d.send(ctx, toJID, orig.Message)
	if err == nil {
		metricMessagesSent.WithLabelValues(deviceID).Inc()
	}
	return err
}

// PinMessage pins or unpins a message in a chat.
// durationSecs is used for pin; WhatsApp supports 86400 (1 day), 604800 (7 days), 2592000 (30 days).
func (m *Manager) PinMessage(ctx context.Context, deviceID, phone, messageID string, pinned bool, durationSecs int) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}

	chatJID, sender, _ := d.messageAddress(messageID, phone, "")

	pinType := waE2E.PinInChatMessage_PIN_FOR_ALL
	if !pinned {
		pinType = waE2E.PinInChatMessage_UNPIN_FOR_ALL
	}

	_, err := d.send(ctx, chatJID, &waE2E.Message{
		PinInChatMessage: &waE2E.PinInChatMessage{
			Key:               d.wac.BuildMessageKey(chatJID, sender, messageID),
			Type:              pinType.Enum(),
			SenderTimestampMS: proto.Int64(time.Now().UnixMilli()),
		},
		MessageContextInfo: &waE2E.MessageContextInfo{
			MessageAddOnDurationInSecs: proto.Uint32(uint32(durationSecs)),
		},
	})
	return err
}

// ButtonItem represents a single button in a buttons message.
type ButtonItem struct {
	ID   string `json:"id"`
	Text string `json:"text"`
}

// SendButtons sends a message with clickable buttons (experimental; may not display on all WhatsApp versions).
func (m *Manager) SendButtons(ctx context.Context, deviceID, phone, body, footer string, btns []ButtonItem) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}

	buttons := make([]*waE2E.ButtonsMessage_Button, len(btns))
	for i, b := range btns {
		buttons[i] = &waE2E.ButtonsMessage_Button{
			ButtonID: proto.String(b.ID),
			ButtonText: &waE2E.ButtonsMessage_Button_ButtonText{
				DisplayText: proto.String(b.Text),
			},
			Type: waE2E.ButtonsMessage_Button_RESPONSE.Enum(),
		}
	}

	jid := parseJID(phone)
	_, err := d.send(ctx, jid, &waE2E.Message{
		ButtonsMessage: &waE2E.ButtonsMessage{
			ContentText: proto.String(body),
			FooterText:  proto.String(footer),
			Buttons:     buttons,
			HeaderType:  waE2E.ButtonsMessage_EMPTY.Enum(),
		},
	})
	if err == nil {
		metricMessagesSent.WithLabelValues(deviceID).Inc()
	}
	return err
}

// --- Message Queue ---

// QueuedMessage represents a message waiting to be sent with retry support.
type QueuedMessage struct {
	ID         string     `json:"id"`
	DeviceID   string     `json:"device_id"`
	Phone      string     `json:"phone"`
	Message    string     `json:"message"`
	Status     string     `json:"status"`     // pending, sent, failed, cancelled
	RetryCount int        `json:"retry_count"`
	MaxRetries int        `json:"max_retries"`
	CreatedAt  time.Time  `json:"created_at"`
	NextRetry  time.Time  `json:"next_retry"`
	SentAt     *time.Time `json:"sent_at,omitempty"`
	Error      string     `json:"error,omitempty"`
}

// EnqueueMessage adds a message to the send queue for background delivery.
func (m *Manager) EnqueueMessage(ctx context.Context, deviceID, phone, message string) (*QueuedMessage, error) {
	id := uuid.New().String()
	now := time.Now().UTC()
	nextRetry := now // attempt immediately on first queue drain
	_, err := m.db.ExecContext(ctx,
		m.rewrite(`INSERT INTO relix_message_queue (id, device_id, phone, message, status, retry_count, max_retries, created_at, next_retry) VALUES (?, ?, ?, ?, 'pending', 0, 5, ?, ?)`),
		id, deviceID, phone, m.vault.seal(message, id, "message"), now, nextRetry,
	)
	if err != nil {
		return nil, err
	}
	return &QueuedMessage{
		ID: id, DeviceID: deviceID, Phone: phone, Message: message,
		Status: "pending", RetryCount: 0, MaxRetries: 5,
		CreatedAt: now, NextRetry: nextRetry,
	}, nil
}

// ListQueuedMessages returns all queued messages for a device.
func (m *Manager) ListQueuedMessages(ctx context.Context, deviceID string) ([]QueuedMessage, error) {
	rows, err := m.db.QueryContext(ctx,
		m.rewrite(`SELECT id, device_id, phone, message, status, retry_count, max_retries, created_at, next_retry, sent_at, error FROM relix_message_queue WHERE device_id = ? ORDER BY created_at ASC`),
		deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []QueuedMessage
	for rows.Next() {
		var q QueuedMessage
		var sentAt sql.NullTime
		var errStr sql.NullString
		if err := rows.Scan(&q.ID, &q.DeviceID, &q.Phone, &q.Message, &q.Status, &q.RetryCount, &q.MaxRetries, &q.CreatedAt, &q.NextRetry, &sentAt, &errStr); err != nil {
			continue
		}
		if q.Message, err = m.vault.open(q.Message, q.ID, "message"); err != nil {
			return nil, err
		}
		if sentAt.Valid {
			t := sentAt.Time
			q.SentAt = &t
		}
		if errStr.Valid {
			q.Error = errStr.String
		}
		out = append(out, q)
	}
	return out, nil
}

// CancelQueuedMessage cancels a pending queued message.
func (m *Manager) CancelQueuedMessage(ctx context.Context, id string) error {
	res, err := m.db.ExecContext(ctx,
		m.rewrite(`UPDATE relix_message_queue SET status='cancelled' WHERE id=? AND status='pending'`), id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("queued message not found or not cancellable: %s", id)
	}
	return nil
}

func (m *Manager) startQueueProcessor(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()
		m.processQueue(ctx)
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				m.processQueue(ctx)
			}
		}
	}()
}

func (m *Manager) processQueue(ctx context.Context) {
	rows, err := m.db.QueryContext(ctx,
		m.rewrite(`SELECT id, device_id, phone, message, retry_count, max_retries FROM relix_message_queue WHERE status='pending' AND next_retry <= ? AND retry_count < max_retries LIMIT 50`),
		time.Now().UTC())
	if err != nil {
		slog.Warn("queue processor query error", "err", err)
		return
	}
	type job struct {
		id, deviceID, phone, message string
		retryCount, maxRetries        int
	}
	var jobs []job
	for rows.Next() {
		var j job
		if err := rows.Scan(&j.id, &j.deviceID, &j.phone, &j.message, &j.retryCount, &j.maxRetries); err == nil {
			if j.message, err = m.vault.open(j.message, j.id, "message"); err != nil {
				slog.Warn("a queued message is unreadable", "id", j.id, "err", err)
				continue
			}
			jobs = append(jobs, j)
		}
	}
	rows.Close()

	for _, j := range jobs {
		// Skip if device is not connected; will retry on next tick.
		m.mu.RLock()
		d, ok := m.find(j.deviceID)
		m.mu.RUnlock()
		if !ok || !d.wac.IsConnected() {
			continue
		}

		_, sendErr := m.SendText(ctx, j.deviceID, j.phone, j.message, "", "")
		now := time.Now().UTC()
		if sendErr == nil {
			m.db.ExecContext(ctx,
				m.rewrite(`UPDATE relix_message_queue SET status='sent', sent_at=? WHERE id=?`),
				now, j.id)
		} else {
			newRetry := j.retryCount + 1
			// Exponential backoff: 2^retry_count * 30 seconds (30s, 60s, 120s, 240s, 480s)
			nextRetry := now.Add(time.Duration(1<<uint(j.retryCount)) * 30 * time.Second)
			status := "pending"
			if newRetry >= j.maxRetries {
				status = "failed"
			}
			m.db.ExecContext(ctx,
				m.rewrite(`UPDATE relix_message_queue SET retry_count=?, next_retry=?, status=?, error=? WHERE id=?`),
				newRetry, nextRetry, status, sendErr.Error(), j.id)
			slog.Warn("queue send failed", "id", j.id, "attempt", newRetry, "err", sendErr)
		}
	}
}

// --- Profile & settings ---

// GetProfilePicture returns the profile picture URL for a phone number, or own account if phone is "".
func (m *Manager) GetProfilePicture(ctx context.Context, deviceID, phone string) (string, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("device %q not found", deviceID)
	}
	jid := d.wac.Store.ID.ToNonAD()
	if phone != "" {
		jid = parseJID(phone)
	}
	pic, err := d.wac.GetProfilePictureInfo(ctx, jid, &whatsmeow.GetProfilePictureParams{Preview: false})
	if err != nil {
		// "no picture" is not a real error — return empty URL
		if strings.Contains(err.Error(), "no picture") || strings.Contains(err.Error(), "does not have a profile picture") {
			return "", nil
		}
		return "", err
	}
	if pic == nil {
		return "", nil
	}
	return pic.URL, nil
}

// SetProfilePhoto sets the own account's profile photo. data must be JPEG bytes.
func (m *Manager) SetProfilePhoto(ctx context.Context, deviceID string, data []byte) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	_, err := d.wac.SetGroupPhoto(ctx, d.wac.Store.ID.ToNonAD(), data)
	return err
}

// SetAbout sets the "About" (bio) text for the device's own account.
func (m *Manager) SetAbout(ctx context.Context, deviceID, text string) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	return d.wac.SetStatusMessage(ctx, types.SetStatusInput{Text: &text})
}

// GetBlocklist returns the list of blocked phone numbers for a device.
func (m *Manager) GetBlocklist(ctx context.Context, deviceID string) ([]string, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("device %q not found", deviceID)
	}
	bl, err := d.wac.GetBlocklist(ctx, "")
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(bl.Items))
	for _, item := range bl.Items {
		if item.PN.User != "" {
			out = append(out, item.PN.User)
		} else {
			out = append(out, item.LID.User)
		}
	}
	return out, nil
}

// --- Group settings ---

// GetJoinedGroups returns all groups the device is a member of.
func (m *Manager) GetJoinedGroups(ctx context.Context, deviceID string) ([]*types.GroupInfo, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("device %q not found", deviceID)
	}
	return d.wac.GetJoinedGroups(ctx)
}

// SetGroupName renames a group.
func (m *Manager) SetGroupName(ctx context.Context, deviceID, groupJID, name string) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	return d.wac.SetGroupName(ctx, parseJID(groupJID), name)
}

// SetGroupDescription sets the group's description/topic.
func (m *Manager) SetGroupDescription(ctx context.Context, deviceID, groupJID, description string) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	return d.wac.SetGroupTopic(ctx, parseJID(groupJID), "", "", description)
}

// SetGroupIcon sets the group photo. data must be JPEG bytes.
func (m *Manager) SetGroupIcon(ctx context.Context, deviceID, groupJID string, data []byte) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	_, err := d.wac.SetGroupPhoto(ctx, parseJID(groupJID), data)
	return err
}

// SetGroupAnnounce sets announce-only mode (only admins can send messages).
func (m *Manager) SetGroupAnnounce(ctx context.Context, deviceID, groupJID string, announce bool) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	return d.wac.SetGroupAnnounce(ctx, parseJID(groupJID), announce)
}

// SetGroupLocked sets whether only admins can modify group info.
func (m *Manager) SetGroupLocked(ctx context.Context, deviceID, groupJID string, locked bool) error {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return fmt.Errorf("device %q not found", deviceID)
	}
	return d.wac.SetGroupLocked(ctx, parseJID(groupJID), locked)
}

// GetGroupInviteLink returns the group's invite link. If reset is true, the old link is revoked first.
func (m *Manager) GetGroupInviteLink(ctx context.Context, deviceID, groupJID string, reset bool) (string, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return "", fmt.Errorf("device %q not found", deviceID)
	}
	return d.wac.GetGroupInviteLink(ctx, parseJID(groupJID), reset)
}

// GetPrivacySettings returns the current privacy settings for a device.
func (m *Manager) GetPrivacySettings(ctx context.Context, deviceID string) (*types.PrivacySettings, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("device %q not found", deviceID)
	}
	s, err := d.wac.TryFetchPrivacySettings(ctx, false)
	if err != nil {
		return nil, err
	}
	return s, nil
}

// SetPrivacySettings updates one or more privacy settings.
// Only non-empty keys in the map are applied.
func (m *Manager) SetPrivacySettings(ctx context.Context, deviceID string, settings map[types.PrivacySettingType]types.PrivacySetting) (*types.PrivacySettings, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("device %q not found", deviceID)
	}
	var last types.PrivacySettings
	for name, value := range settings {
		s, err := d.wac.SetPrivacySetting(ctx, name, value)
		if err != nil {
			return nil, fmt.Errorf("set %s: %w", name, err)
		}
		last = s
	}
	return &last, nil
}
