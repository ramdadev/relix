// Package chatwoot talks to a Chatwoot inbox of the type API.
package chatwoot

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// maxFileBytes is the largest attachment that is fetched from Chatwoot.
const maxFileBytes = 50 << 20

// chatAttribute marks the conversations made here with the chat they belong to.
const chatAttribute = "relix_chat"

// Client uses the access token of a Chatwoot user. Tokens of agent bots may not manage contacts.
type Client struct {
	baseURL   string
	token     string
	accountID int
	inboxID   int
	api       *http.Client
	files     *http.Client
	contacts  sync.Map // Chat.Source -> contact ID
}

func New(baseURL, token string, accountID, inboxID int) *Client {
	return &Client{
		baseURL: baseURL, token: token, accountID: accountID, inboxID: inboxID,
		api: &http.Client{
			Timeout: time.Minute,
			// The token must not follow a redirect to another server.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		files: &http.Client{Timeout: 2 * time.Minute},
	}
}

// Error is an answer from Chatwoot that isn't a success.
type Error struct {
	Status  int
	Message string
}

func (e *Error) Error() string {
	switch {
	case e.Status == http.StatusUnauthorized:
		return "Chatwoot refused the access token. Use the one from the profile settings of a user, not from an agent bot."
	case e.Status >= 300 && e.Status < 400:
		return "Chatwoot redirects to another address. Enter that one, usually with https://."
	case e.Message == "":
		return fmt.Sprintf("Chatwoot answered with status %d", e.Status)
	}
	return fmt.Sprintf("Chatwoot answered with status %d: %s", e.Status, e.Message)
}

// Temporary reports whether trying again later can help.
func Temporary(err error) bool {
	var answer *Error
	if errors.As(err, &answer) {
		return answer.Status >= 500 || answer.Status == http.StatusTooManyRequests || answer.Status == http.StatusRequestTimeout
	}
	return err != nil
}

func hasStatus(err error, codes ...int) bool {
	var answer *Error
	if !errors.As(err, &answer) {
		return false
	}
	for _, code := range codes {
		if answer.Status == code {
			return true
		}
	}
	return false
}

// Refused reports whether Chatwoot won't take a message as it is, for example because of its file.
func Refused(err error) bool {
	return hasStatus(err, http.StatusUnprocessableEntity, http.StatusRequestEntityTooLarge, http.StatusUnsupportedMediaType)
}

func (c *Client) call(ctx context.Context, method, path, contentType string, body io.Reader, result any) error {
	req, err := http.NewRequestWithContext(ctx, method, fmt.Sprintf("%s/api/v1/accounts/%d/%s", c.baseURL, c.accountID, path), body)
	if err != nil {
		return err
	}
	req.Header.Set("api_access_token", c.token)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := c.api.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		var problem struct{ Error, Message string }
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
		_ = json.Unmarshal(data, &problem) // proxies answer with HTML
		if problem.Error == "" {
			problem.Error = problem.Message
		}
		return &Error{resp.StatusCode, problem.Error}
	}
	if result == nil {
		return nil
	}
	if err := json.NewDecoder(resp.Body).Decode(result); err != nil {
		return fmt.Errorf("reading Chatwoot's answer: %w", err)
	}
	return nil
}

func (c *Client) get(ctx context.Context, path string, result any) error {
	return c.call(ctx, http.MethodGet, path, "", nil, result)
}

func (c *Client) send(ctx context.Context, method, path string, body, result any) error {
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}
	return c.call(ctx, method, path, "application/json", bytes.NewReader(data), result)
}

// Check finds out whether the settings can work.
func (c *Client) Check(ctx context.Context) error {
	var inbox struct {
		ChannelType string `json:"channel_type"`
	}
	err := c.get(ctx, fmt.Sprintf("inboxes/%d", c.inboxID), &inbox)
	var answer *Error
	switch {
	case hasStatus(err, http.StatusNotFound):
		return errors.New("Chatwoot has no inbox with this ID in this account, or the user of the token can't open it.")
	case err != nil && !errors.As(err, &answer):
		return errors.New("Chatwoot can't be reached at this address.")
	case err != nil:
		return err
	case inbox.ChannelType != "Channel::Api":
		return errors.New("The Chatwoot inbox has to be of the type API.")
	}
	return nil
}

// Chat is a WhatsApp chat as it appears in Chatwoot.
type Chat struct {
	Source     string        // identifies the chat in the inbox
	Name       func() string // for a new contact
	Phone      string        // with the +, or empty
	Identifier string        // for contacts without a phone number
	// AnyConversation also uses conversations that an agent started in Chatwoot, which don't name a chat.
	AnyConversation bool
}

// Message is what goes into a conversation.
type Message struct {
	Incoming bool
	// OnlyExisting leaves the message out when the chat has no conversation yet.
	OnlyExisting bool
	Text         string
	SourceID     string // WhatsApp's ID
	QuotedSource string // the WhatsApp ID of the message this answers
	QuotedID     int    // or the ID Chatwoot has for it
	File         *File
	Voice        bool
}

type File struct {
	Name, Mime string
	Data       []byte
}

// Delivered tells where a message ended up. It is empty for one that was left out.
type Delivered struct {
	Conversation int
	New          bool // the conversation was started for this message
}

// Deliver adds a message to the conversation of its chat. again tells that an earlier attempt failed.
func (c *Client) Deliver(ctx context.Context, chat Chat, msg Message, again bool) (Delivered, error) {
	_, known := c.contacts.Load(chat.Source)
	d, err := c.deliver(ctx, chat, msg, again)
	if known && hasStatus(err, http.StatusNotFound) { // the contact was deleted or merged
		c.contacts.Delete(chat.Source)
		d, err = c.deliver(ctx, chat, msg, again)
	}
	return d, err
}

func (c *Client) deliver(ctx context.Context, chat Chat, msg Message, again bool) (Delivered, error) {
	contact, err := c.contact(ctx, chat, !msg.OnlyExisting)
	if err != nil || contact == 0 {
		return Delivered{}, err
	}
	d, err := c.conversation(ctx, contact, chat, msg)
	if err != nil || d.Conversation == 0 {
		return Delivered{}, err
	}
	if again && !d.New {
		if there, err := c.has(ctx, d.Conversation, msg.SourceID); err != nil || there {
			return d, err
		}
	}
	return d, c.post(ctx, d.Conversation, msg)
}

type contact struct {
	ID         int    `json:"id"`
	Phone      string `json:"phone_number"`
	Identifier string `json:"identifier"`
}

func (c *Client) contact(ctx context.Context, chat Chat, create bool) (int, error) {
	if id, ok := c.contacts.Load(chat.Source); ok {
		return id.(int), nil
	}
	id, err := c.findContact(ctx, chat)
	if err != nil {
		return 0, err
	}
	if id == 0 {
		if !create {
			return 0, nil
		}
		body := map[string]string{"name": chat.Name()}
		if chat.Phone != "" {
			body["phone_number"] = chat.Phone
		} else {
			body["identifier"] = chat.Identifier
		}
		var made struct {
			Payload struct{ Contact contact }
		}
		err := c.send(ctx, http.MethodPost, "contacts", body, &made)
		if id = made.Payload.Contact.ID; Refused(err) { // another chat may have been faster
			if id, _ = c.findContact(ctx, chat); id != 0 {
				err = nil
			}
		}
		if err != nil {
			return 0, err
		}
		if id == 0 {
			return 0, errors.New("Chatwoot made a contact without an ID")
		}
	}
	c.contacts.Store(chat.Source, id)
	return id, nil
}

func (c *Client) findContact(ctx context.Context, chat Chat) (int, error) {
	query := chat.Phone
	if query == "" {
		query = chat.Identifier
	}
	var found struct{ Payload []contact }
	if err := c.get(ctx, "contacts/search?q="+url.QueryEscape(query), &found); err != nil {
		return 0, err
	}
	for _, contact := range found.Payload { // the search also finds parts of numbers
		if (chat.Phone != "" && contact.Phone == chat.Phone) || (chat.Phone == "" && contact.Identifier == chat.Identifier) {
			return contact.ID, nil
		}
	}
	return 0, nil
}

func (c *Client) conversation(ctx context.Context, contact int, chat Chat, msg Message) (Delivered, error) {
	var list struct {
		Payload []struct {
			ID         int
			InboxID    int `json:"inbox_id"`
			Status     string
			Attributes map[string]any `json:"additional_attributes"`
		}
	}
	if err := c.get(ctx, fmt.Sprintf("contacts/%d/conversations", contact), &list); err != nil {
		return Delivered{}, err
	}
	for _, conversation := range list.Payload { // the latest first
		source, marked := conversation.Attributes[chatAttribute]
		if conversation.InboxID != c.inboxID || (marked && source != chat.Source) || (!marked && !chat.AnyConversation) {
			continue
		}
		// What was sent from here belongs to the last conversation, even if that is resolved.
		if !msg.Incoming || conversation.Status != "resolved" {
			return Delivered{Conversation: conversation.ID}, nil
		}
	}
	if msg.OnlyExisting {
		return Delivered{}, nil
	}
	// Chatwoot reopens the last conversation instead if the inbox is set up that way.
	var made struct{ ID int }
	err := c.send(ctx, http.MethodPost, "conversations", map[string]any{
		"source_id": chat.Source, "inbox_id": c.inboxID, "contact_id": contact,
		"additional_attributes": map[string]string{chatAttribute: chat.Source},
	}, &made)
	if err == nil && made.ID == 0 {
		err = errors.New("Chatwoot made a conversation without an ID")
	}
	for _, conversation := range list.Payload {
		if conversation.ID == made.ID {
			return Delivered{Conversation: made.ID}, err
		}
	}
	return Delivered{Conversation: made.ID, New: true}, err
}

// has looks for a message among the last ones, because a request can fail after it has worked.
func (c *Client) has(ctx context.Context, conversation int, source string) (bool, error) {
	var list struct {
		Payload []struct {
			SourceID string `json:"source_id"`
		}
	}
	if err := c.get(ctx, fmt.Sprintf("conversations/%d/messages", conversation), &list); err != nil {
		return false, err
	}
	for _, message := range list.Payload {
		if message.SourceID == source {
			return true, nil
		}
	}
	return false, nil
}

func (c *Client) post(ctx context.Context, conversation int, msg Message) error {
	path := fmt.Sprintf("conversations/%d/messages", conversation)
	kind := "outgoing"
	if msg.Incoming {
		kind = "incoming"
	}
	attributes := map[string]any{}
	if msg.QuotedID != 0 {
		attributes["in_reply_to"] = msg.QuotedID
	} else if msg.QuotedSource != "" {
		attributes["in_reply_to_external_id"] = msg.QuotedSource
	}
	if msg.File == nil {
		return c.send(ctx, http.MethodPost, path, map[string]any{
			"content": msg.Text, "message_type": kind, "source_id": msg.SourceID, "content_attributes": attributes,
		}, nil)
	}

	var body bytes.Buffer
	form := multipart.NewWriter(&body)
	extra, err := json.Marshal(attributes)
	if err != nil {
		return err
	}
	for name, value := range map[string]string{
		"content": msg.Text, "message_type": kind, "source_id": msg.SourceID,
		"content_attributes": string(extra), "is_voice_message": strconv.FormatBool(msg.Voice),
	} {
		if err := form.WriteField(name, value); err != nil {
			return err
		}
	}
	header := textproto.MIMEHeader{}
	header.Set("Content-Disposition", multipart.FileContentDisposition("attachments[]", msg.File.Name))
	header.Set("Content-Type", msg.File.Mime)
	part, err := form.CreatePart(header)
	if err != nil {
		return err
	}
	if _, err := part.Write(msg.File.Data); err != nil {
		return err
	}
	if err := form.Close(); err != nil {
		return err
	}
	return c.call(ctx, http.MethodPost, path, form.FormDataContentType(), &body, nil)
}

// SetStatus shows an agent what happened to a message: "delivered", "read", or "failed" with a reason.
func (c *Client) SetStatus(ctx context.Context, conversation, message int, status, reason string) error {
	return c.send(ctx, http.MethodPatch, fmt.Sprintf("conversations/%d/messages/%d", conversation, message),
		map[string]string{"status": status, "external_error": reason}, nil)
}

// Download fetches an attachment that an agent sent.
func (c *Client) Download(ctx context.Context, address string) (*File, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	// Chatwoot may know itself by an address that only works for browsers, or not at all.
	if strings.HasPrefix(u.Path, "/rails/active_storage/") {
		if base, err := url.Parse(c.baseURL); err == nil {
			u.Scheme, u.Host = base.Scheme, base.Host
		}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	resp, err := c.files.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &Error{Status: resp.StatusCode}
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxFileBytes {
		return nil, errors.New("the file is larger than 50 MB")
	}
	mime, _, _ := strings.Cut(resp.Header.Get("Content-Type"), ";")
	if mime == "" || mime == "application/octet-stream" {
		mime, _, _ = strings.Cut(http.DetectContentType(data), ";")
	}
	name := u.Path[strings.LastIndex(u.Path, "/")+1:]
	return &File{Name: name, Mime: mime, Data: data}, nil
}
