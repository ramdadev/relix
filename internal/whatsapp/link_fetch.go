package whatsapp

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"go.mau.fi/whatsmeow/proto/waE2E"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	"golang.org/x/net/html"
	"golang.org/x/net/html/charset"
	"google.golang.org/protobuf/proto"
)

const (
	linkPreviewsKey = "link_previews"

	linkTimeout   = 5 * time.Second // for the page and its picture; the message waits this long at most
	linkMaxPage   = 1 << 20
	linkMaxImage  = 5 << 20
	linkMaxPixels = 12_000_000
	linkImageSide = 192 // pixels; the picture travels inside the message
	linkKeep      = 10 * time.Minute
	linkKeepMax   = 100
	// Says nothing about this server, but tells sites that no person is reading.
	linkUserAgent = "Mozilla/5.0 (compatible; LinkPreview/1.0)"
)

// linkFetcher makes the previews of links that are sent from here.
type linkFetcher struct {
	off    atomic.Bool
	client *http.Client
	mu     sync.Mutex
	known  map[string]fetchedLink // by address, also those without a preview
	images sync.Mutex             // one picture at a time, because they take much memory
}

type fetchedLink struct {
	title, description string
	image              []byte
	at                 time.Time
}

func newLinkClient(allowed func(netip.AddrPort) bool) *http.Client {
	dialer := &net.Dialer{
		// Checked for the address that is really connected to, so neither a redirect nor a
		// changed DNS answer gets around it.
		Control: func(_, address string, _ syscall.RawConn) error {
			to, err := netip.ParseAddrPort(address)
			if err != nil {
				return err
			}
			if !allowed(to) {
				return fmt.Errorf("%s is not a public web address", address)
			}
			return nil
		},
	}
	return &http.Client{
		// No proxy: it would connect to addresses that aren't checked here.
		Transport: &http.Transport{DialContext: dialer.DialContext, ForceAttemptHTTP2: true, MaxIdleConns: 10, IdleConnTimeout: linkTimeout},
		CheckRedirect: func(_ *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New("too many redirects")
			}
			return nil
		},
	}
}

// privateNetworks are the ones that netip doesn't tell apart from public addresses, or that can
// lead to a private one.
var privateNetworks = func() (list []netip.Prefix) {
	for _, s := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"::/96", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/23", "2001:db8::/32", "2002::/16", "fec0::/10",
	} {
		list = append(list, netip.MustParsePrefix(s))
	}
	return list
}()

// publicWeb allows websites on the internet, not this server or its network.
func publicWeb(to netip.AddrPort) bool {
	ip := to.Addr().Unmap().WithZone("")
	if (to.Port() != 80 && to.Port() != 443) || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, network := range privateNetworks {
		if network.Contains(ip) {
			return false
		}
	}
	return true
}

var linkPattern = regexp.MustCompile(`(?i)(?:^|[^\pL\pN_@./-])((?:https?://|www\.)[^\s<>"]+)`)

// findLink returns the first web address in a text, as it is written there. Without https:// or
// www. it could be a typing error, and then the message would show some unrelated site.
func findLink(text string) string {
	found := linkPattern.FindStringSubmatch(text)
	if found == nil {
		return ""
	}
	address := found[1]
	for address != "" {
		last := address[len(address)-1:]
		closes := false
		if at := strings.Index(")]}", last); at >= 0 {
			closes = strings.Count(address, last) > strings.Count(address, "([{"[at:at+1])
		}
		if shorter := strings.TrimRight(address, ".,!?;:'’”*_~…"); shorter != address {
			address = shorter
		} else if closes {
			address = address[:len(address)-1]
		} else {
			break
		}
	}
	return address
}

// LinkPreviews reports whether messages from Relix get link previews.
func (m *Manager) LinkPreviews() bool { return !m.links.off.Load() }

// SetLinkPreviews turns the previews for sent links on or off.
func (m *Manager) SetLinkPreviews(ctx context.Context, on bool) error {
	if err := m.saveSetting(ctx, linkPreviewsKey, on); err != nil {
		return err
	}
	m.links.off.Store(!on)
	return nil
}

func (m *Manager) initLinks(ctx context.Context) error {
	m.links.client = newLinkClient(publicWeb)
	on := true
	if _, err := m.loadSetting(ctx, linkPreviewsKey, &on); err != nil {
		return fmt.Errorf("load the link preview setting: %w", err)
	}
	m.links.off.Store(!on)
	return nil
}

// textWithPreview is a text message with a preview of its first link, if there is one. The app
// that sends a message has to make the preview; WhatsApp doesn't.
func (m *Manager) textWithPreview(ctx context.Context, text string) *waE2E.Message {
	address := findLink(text)
	if address == "" || !m.LinkPreviews() {
		return &waE2E.Message{Conversation: proto.String(text)}
	}
	page, ok := m.links.preview(ctx, address)
	if !ok {
		return &waE2E.Message{Conversation: proto.String(text)}
	}
	return &waE2E.Message{ExtendedTextMessage: &waE2E.ExtendedTextMessage{
		Text: proto.String(text), MatchedText: proto.String(address),
		Title: proto.String(page.title), Description: proto.String(page.description), JPEGThumbnail: page.image,
		PreviewType: waE2E.ExtendedTextMessage_NONE.Enum(),
	}}
}

// preview returns what a page says about itself, or false when it says nothing.
func (f *linkFetcher) preview(ctx context.Context, address string) (fetchedLink, bool) {
	f.mu.Lock()
	page, ok := f.known[address]
	f.mu.Unlock()
	if !ok || time.Since(page.at) > linkKeep {
		short, cancel := context.WithTimeout(ctx, linkTimeout)
		defer cancel()
		var err error
		if page, err = f.fetch(short, address); err != nil {
			// The address may be private, and it is part of the error.
			var failed *url.Error
			if errors.As(err, &failed) {
				err = failed.Err
			}
			slog.Info("sending a link without a preview", "reason", err)
		}
		if ctx.Err() != nil { // says nothing about the page
			return page, page.title != ""
		}
		page.at = time.Now()
		f.mu.Lock()
		if f.known == nil || len(f.known) >= linkKeepMax {
			f.known = map[string]fetchedLink{}
		}
		f.known[address] = page
		f.mu.Unlock()
	}
	return page, page.title != ""
}

func (f *linkFetcher) fetch(ctx context.Context, address string) (page fetchedLink, err error) {
	if !strings.Contains(address, "://") {
		address = "https://" + address
	}
	target, err := url.Parse(address)
	if err != nil {
		return page, errors.New("the address is not valid")
	}
	if target.User != nil {
		return page, errors.New("the address holds a user name")
	}
	resp, err := f.get(ctx, target, "text/html,application/xhtml+xml")
	if err != nil {
		return page, err
	}
	defer resp.Body.Close()
	kind := resp.Header.Get("Content-Type")
	if !strings.Contains(kind, "html") {
		return page, errors.New("it is not a web page")
	}
	body, err := charset.NewReader(io.LimitReader(resp.Body, linkMaxPage), kind)
	if err != nil {
		return page, err
	}
	title, description, picture := readPage(body)
	if title == "" {
		return page, errors.New("the page has no title")
	}
	page.title, page.description = shortText(title), shortText(description)
	if picture == "" {
		return page, nil
	}
	// A picture that doesn't work leaves the rest of the preview as it is.
	if source, err := resp.Request.URL.Parse(picture); err == nil {
		if page.image, err = f.picture(ctx, source); err != nil {
			slog.Debug("a link preview has no picture", "err", err)
		}
	}
	return page, nil
}

func (f *linkFetcher) get(ctx context.Context, target *url.URL, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", linkUserAgent)
	req.Header.Set("Accept", accept)
	resp, err := f.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("the site answered with status %d", resp.StatusCode)
	}
	return resp, nil
}

// readPage finds the title, description and picture that a page wants in previews.
func readPage(r io.Reader) (title, description, picture string) {
	found := map[string]string{}
	pages := html.NewTokenizer(r)
	for {
		switch pages.Next() {
		case html.ErrorToken: // also the end of what is read of a long page
			first := func(names ...string) string {
				for _, name := range names {
					if s := strings.Join(strings.Fields(found[name]), " "); s != "" {
						return s
					}
				}
				return ""
			}
			return first("og:title", "twitter:title", "<title>"), first("og:description", "twitter:description", "description"),
				first("og:image:secure_url", "og:image", "og:image:url", "twitter:image", "twitter:image:src")
		case html.StartTagToken, html.SelfClosingTagToken:
			token := pages.Token()
			switch token.Data {
			case "title":
				if found["<title>"] == "" && pages.Next() == html.TextToken {
					found["<title>"] = pages.Token().Data
				}
			case "meta":
				name, content := "", ""
				for _, a := range token.Attr {
					switch a.Key {
					case "property", "name":
						name = cmp.Or(name, strings.ToLower(strings.TrimSpace(a.Val)))
					case "content":
						content = a.Val
					}
				}
				if found[name] == "" {
					found[name] = content
				}
			}
		}
	}
}

// picture downloads a picture and makes it small enough to travel inside a message.
func (f *linkFetcher) picture(ctx context.Context, source *url.URL) ([]byte, error) {
	resp, err := f.get(ctx, source, "image/jpeg,image/png,image/webp,image/gif")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, linkMaxImage+1))
	if err != nil {
		return nil, err
	}
	if len(data) > linkMaxImage {
		return nil, errors.New("the picture is too large")
	}
	f.images.Lock()
	defer f.images.Unlock()
	return smallPicture(data)
}

func smallPicture(data []byte) ([]byte, error) {
	size, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if size.Width < 1 || size.Height < 1 || size.Width > linkMaxPixels/size.Height {
		return nil, errors.New("the picture has too many pixels")
	}
	full, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	width, height := size.Width, size.Height
	if longest := max(width, height); longest > linkImageSide {
		width, height = max(1, width*linkImageSide/longest), max(1, height*linkImageSide/longest)
	}
	small := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(small, small.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src) // JPEG can't be transparent
	draw.ApproxBiLinear.Scale(small, small.Bounds(), full, full.Bounds(), draw.Over, nil)
	var out bytes.Buffer
	if err := jpeg.Encode(&out, small, &jpeg.Options{Quality: 80}); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func shortText(s string) string {
	if letters := []rune(s); len(letters) > maxLinkText {
		return string(letters[:maxLinkText]) + "…"
	}
	return s
}
