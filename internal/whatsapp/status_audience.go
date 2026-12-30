package whatsapp

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"

	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
)

// StatusAudience narrows who gets one status. It never reaches more people than the setting on
// the phone, which whatsmeow follows and can't change. At most one list may be used.
type StatusAudience struct {
	Only   []string
	Except []string
}

// StatusPrivacy is who gets a status when nothing else is chosen, as set on the phone.
type StatusPrivacy struct {
	Setting    types.StatusPrivacyType `json:"setting"` // contacts, blacklist or whitelist
	Recipients int                     `json:"recipients"`
}

// StatusPrivacy asks WhatsApp who gets the statuses of a number.
func (m *Manager) StatusPrivacy(ctx context.Context, deviceID string) (StatusPrivacy, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return StatusPrivacy{}, fmt.Errorf("device %q not found", deviceID)
	}
	settings, err := d.wac.GetStatusPrivacy(ctx)
	if err != nil {
		return StatusPrivacy{}, err
	}
	recipients, err := d.wac.DangerousInternals().GetStatusBroadcastRecipients(ctx)
	return StatusPrivacy{settings[0].Type, len(recipients)}, err
}

type audienceKey struct{}

// audience is a StatusAudience that has been checked.
type audience struct {
	chosen map[types.JID]bool // phone numbers
	only   bool               // whether chosen get the status, or everyone else
	phone  func(types.JID) types.JID
}

// people returns nil when nobody in particular was chosen.
func (a StatusAudience) people() (*audience, error) {
	if a.Only == nil && len(a.Except) == 0 {
		return nil, nil
	}
	if a.Only != nil && len(a.Except) > 0 {
		return nil, InvalidStatus("use only or except, not both")
	}
	if a.Only != nil && len(a.Only) == 0 {
		return nil, InvalidStatus("choose at least one person who can see the status")
	}
	result := &audience{chosen: map[types.JID]bool{}, only: a.Only != nil}
	for _, value := range slices.Concat(a.Only, a.Except) {
		number := strings.TrimSuffix(strings.TrimSpace(value), "@"+types.DefaultUserServer)
		number = strings.NewReplacer("+", "", " ", "", "-", "", "(", "", ")", "", ".", "").Replace(number)
		if len(number) < 7 || len(number) > 15 || number[0] == '0' || strings.Trim(number, "0123456789") != "" {
			// Skipping it could show the status to someone who was left out on purpose.
			return nil, InvalidStatus("not a phone number with country code: " + value)
		}
		result.chosen[types.NewJID(number, types.DefaultUserServer)] = true
	}
	return result, nil
}

// includes reports whether someone may get the status. People known by a hidden ID only don't,
// because they could be the ones left out.
func (a *audience) includes(jid types.JID) bool {
	phone := a.phone(jid.ToNonAD())
	return phone.Server == types.DefaultUserServer && a.chosen[phone] == a.only
}

// check compares the audience with who would get the status.
func (a *audience) check(recipients []types.JID) error {
	missing := maps.Clone(a.chosen)
	for _, jid := range recipients {
		if !a.includes(jid) {
			return InvalidStatus("the phone shares statuses with selected people only, so change that on the phone first")
		}
		delete(missing, a.phone(jid.ToNonAD()))
	}
	if len(recipients) == 0 {
		return InvalidStatus("nobody would see this status")
	}
	if a.only && len(missing) > 0 {
		numbers := []string{}
		for jid := range missing {
			numbers = append(numbers, jid.User)
		}
		slices.Sort(numbers)
		return InvalidStatus("not in the phone's contacts, or left out by its status setting: " + strings.Join(numbers, ", "))
	}
	return nil
}

// audienceContacts are the contacts of a number. While a status with an audience is sent, only
// those people are listed: whatsmeow takes the recipients of a status from here.
type audienceContacts struct{ store.ContactStore }

func (c audienceContacts) GetAllContacts(ctx context.Context) (map[types.JID]types.ContactInfo, error) {
	contacts, err := c.ContactStore.GetAllContacts(ctx)
	if a, ok := ctx.Value(audienceKey{}).(*audience); ok && err == nil {
		contacts = maps.Clone(contacts)
		maps.DeleteFunc(contacts, func(jid types.JID, _ types.ContactInfo) bool { return !a.includes(jid) })
	}
	return contacts, err
}

// limitStatuses makes audiences possible. whatsmeow replaces the contacts when a number is linked.
func (d *device) limitStatuses() {
	if contacts := d.wac.Store.Contacts; contacts != nil {
		if _, ok := contacts.(audienceContacts); !ok {
			d.wac.Store.Contacts = audienceContacts{contacts}
		}
	}
}
