package whatsapp

import (
	"bytes"
	"context"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
)

func TestFindLink(t *testing.T) {
	for text, want := range map[string]string{
		"see https://a.id/x?y=1#q.":             "https://a.id/x?y=1#q",
		"(https://en.wikipedia.org/wiki/A_(b))": "https://en.wikipedia.org/wiki/A_(b)",
		"buka www.shop.id, ya":                  "www.shop.id",
		"*HTTPS://a.id* https://b.id":           "HTTPS://a.id",
		"budi@www.shop.id":                      "",
		"tokopedia.com v1.5.1":                  "",
		"ftp://a.id":                            "",
		"":                                      "",
	} {
		if got := findLink(text); got != want {
			t.Errorf("%q = %q, want %q", text, got, want)
		}
	}
}

func TestPublicWeb(t *testing.T) {
	for address, want := range map[string]bool{
		"8.8.8.8:443": true, "8.8.8.8:80": true, "[2606:4700::1111]:443": true,
		"8.8.8.8:8080": false, "127.0.0.1:80": false, "10.1.2.3:80": false, "172.16.0.1:443": false, "192.168.1.1:80": false,
		"169.254.169.254:80": false, "100.100.100.200:80": false, "0.0.0.0:80": false, "224.0.0.1:80": false, "255.255.255.255:80": false,
		"[::1]:80": false, "[::]:80": false, "[::ffff:127.0.0.1]:80": false, "[::ffff:10.0.0.1]:80": false, "[fe80::1%eth0]:80": false,
		"[fd00::1]:80": false, "[64:ff9b::7f00:1]:80": false, "[2002:7f00:1::]:80": false,
	} {
		if got := publicWeb(netip.MustParseAddrPort(address)); got != want {
			t.Errorf("%s = %v, want %v", address, got, want)
		}
	}
}

func TestReadPage(t *testing.T) {
	title, description, picture := readPage(strings.NewReader(`<html><head><title>Plain &amp; simple</title>
		<meta name="description" content="Plain"><meta property="og:description" content=" Nice
		 shoes "><meta content="/a.png" property="OG:image"></head><body><svg><title>Icon</title></svg>`))
	if title != "Plain & simple" || description != "Nice shoes" || picture != "/a.png" {
		t.Errorf("page = %q, %q, %q", title, description, picture)
	}
}

func TestSmallPicture(t *testing.T) {
	var big, tall bytes.Buffer
	png.Encode(&big, image.NewGray(image.Rect(0, 0, 800, 400)))
	png.Encode(&tall, image.NewGray(image.Rect(0, 0, 1, 1000)))
	for want, data := range map[image.Point][]byte{{X: 192, Y: 96}: big.Bytes(), {X: 1, Y: 192}: tall.Bytes()} {
		small, err := smallPicture(data)
		if err != nil {
			t.Fatal(err)
		}
		size, kind, err := image.DecodeConfig(bytes.NewReader(small))
		if err != nil || kind != "jpeg" || size.Width != want.X || size.Height != want.Y {
			t.Errorf("%v became a %s of %d x %d, %v", want, kind, size.Width, size.Height, err)
		}
	}
	var huge bytes.Buffer
	png.Encode(&huge, image.NewGray(image.Rect(0, 0, 4000, 4000)))
	for _, data := range [][]byte{huge.Bytes(), []byte("<svg>"), nil} {
		if _, err := smallPicture(data); err == nil {
			t.Error("a bad picture was accepted")
		}
	}
}

// linkSite is a website for tests; /page has a preview.
func linkSite(t *testing.T) (address string, visits *atomic.Int32) {
	visits = &atomic.Int32{}
	mux := http.NewServeMux()
	page := func(w http.ResponseWriter, _ *http.Request) {
		visits.Add(1)
		w.Header().Set("Content-Type", "text/html; charset=iso-8859-1")
		io.WriteString(w, "<title>x</title><meta property=og:title content='Caf\xe9'><meta property=og:description content=Coffee><meta property=og:image content=/p.png>")
	}
	mux.HandleFunc("/page", page)
	mux.HandleFunc("/moved", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/page", http.StatusFound) })
	mux.HandleFunc("/loop", func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/loop", http.StatusFound) })
	mux.HandleFunc("/file", func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("Content-Type", "application/pdf") })
	mux.HandleFunc("/untitled", func(w http.ResponseWriter, _ *http.Request) { io.WriteString(w, "<html><p>Hi") })
	mux.HandleFunc("/p.png", func(w http.ResponseWriter, _ *http.Request) { png.Encode(w, image.NewGray(image.Rect(0, 0, 10, 10))) })
	site := httptest.NewServer(mux)
	t.Cleanup(site.Close)
	return site.URL, visits
}

func testSentLinks(t *testing.T, m *Manager) {
	ctx := t.Context()
	d := linkedDevice(m)
	defer delete(m.linked, ownNumber)
	site, visits := linkSite(t)
	var last *waE2E.Message
	d.transmit = func(_ context.Context, _ types.JID, msg *waE2E.Message) (whatsmeow.SendResponse, error) {
		last = msg
		return whatsmeow.SendResponse{ID: "SL1", Timestamp: time.Now()}, nil
	}
	const to = "628555004"
	defer m.deleteMessages(ctx, ownNumber, `chat = ?`, to+"@s.whatsapp.net")
	send := func(text, quoted string) *waE2E.ExtendedTextMessage {
		t.Helper()
		if _, err := m.SendText(ctx, ownNumber, to, text, quoted, ""); err != nil {
			t.Fatal(err)
		}
		if last.GetConversation()+last.GetExtendedTextMessage().GetText() != text {
			t.Errorf("the text became %v", last)
		}
		return last.GetExtendedTextMessage()
	}

	// The test site is on this computer, which is refused.
	if got := send("see "+site+"/page", ""); got != nil || visits.Load() != 0 {
		t.Errorf("a page on this server was opened: %v", got)
	}
	safe := m.links.client
	m.links.client, m.links.known = newLinkClient(func(netip.AddrPort) bool { return true }), nil
	defer func() { m.links.client, m.links.known = safe, nil }()

	for _, path := range []string{"/loop", "/file", "/untitled", "/missing"} {
		if got := send("see "+site+path, ""); got != nil {
			t.Errorf("%s has a preview: %v", path, got)
		}
	}
	for _, quoted := range []string{"", "Q1"} {
		got := send("see "+site+"/page.", quoted)
		if got.GetTitle() != "Café" || got.GetDescription() != "Coffee" || got.GetMatchedText() != site+"/page" || linkImageType(got) != "image/jpeg" || got.GetContextInfo().GetStanzaID() != quoted {
			t.Errorf("message = %v", got)
		}
	}
	if visits.Load() != 1 {
		t.Errorf("the page was opened %d times", visits.Load())
	}
	if got := send(site+"/moved", ""); got.GetTitle() != "Café" || got.GetMatchedText() != site+"/moved" {
		t.Errorf("after a redirect = %v", got)
	}
	messages, _, err := m.ChatMessages(ctx, ownNumber, to+"@s.whatsapp.net", "", 10)
	if err != nil || len(messages) == 0 || messages[len(messages)-1].Text == "" {
		t.Errorf("stored = %+v, %v", messages, err)
	}

	// The AI may only show links from its instructions.
	before := m.AISettings()
	defer func() { m.aiMu.Lock(); m.ai = before; m.aiMu.Unlock() }()
	m.aiMu.Lock()
	m.ai.SystemPrompt = "Our shop: " + site + "/page"
	m.aiMu.Unlock()
	chat := types.NewJID(to, types.DefaultUserServer)
	if !m.ownLink(ctx, d, chat, site+"/page") || m.ownLink(ctx, d, chat, "https://evil.example") || m.ownLink(ctx, d, chat, "") {
		t.Error("links from the instructions aren't told apart")
	}

	if err := m.SetLinkPreviews(ctx, false); err != nil {
		t.Fatal(err)
	}
	if got := send("see "+site+"/page", ""); got != nil {
		t.Errorf("switched off = %v", got)
	}
	m.links.off.Store(false)
	if err := m.initLinks(ctx); err != nil || m.LinkPreviews() {
		t.Errorf("after a restart: on = %v, %v", m.LinkPreviews(), err)
	}
	if err := m.SetLinkPreviews(ctx, true); err != nil {
		t.Fatal(err)
	}
}
