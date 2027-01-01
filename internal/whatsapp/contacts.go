package whatsapp

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"go.mau.fi/whatsmeow/types"
)

// Contact is a person a number knows, from the phone's address book or added in Relix.
type Contact struct {
	JID   string `json:"jid"`
	Phone string `json:"phone"`
	Name  string `json:"name,omitempty"` // the custom name, or else the one from WhatsApp
	ChatInfo
	Saved bool `json:"saved"` // in the phone's address book
}

// Contacts lists the people in the phone's address book and those named or labelled in Relix, by
// name. With all it includes everyone whose name WhatsApp passed on, such as members of groups.
func (m *Manager) Contacts(ctx context.Context, deviceID string, all bool) ([]Contact, error) {
	m.mu.RLock()
	d, ok := m.find(deviceID)
	m.mu.RUnlock()
	if !ok {
		return nil, fmt.Errorf("device %q not found", deviceID)
	}
	known, err := d.knownContacts(ctx, all)
	if err != nil {
		return nil, err
	}
	infos, err := m.chatInfos(ctx, deviceID)
	if err != nil {
		return nil, err
	}
	for chat := range infos {
		if jid := parseJID(chat); jid.Server == types.DefaultUserServer {
			if _, ok := known[jid]; !ok {
				known[jid] = types.ContactInfo{}
			}
		}
	}
	contacts := []Contact{}
	for jid, info := range known {
		c := Contact{JID: jid.String(), Phone: jid.User, ChatInfo: infos[jid.String()], Saved: inAddressBook(info)}
		if c.Labels == nil {
			c.Labels = []Label{}
		}
		if c.Name = cmp.Or(c.ChatInfo.Name, whatsappName(info)); c.Name == "" && len(c.Labels) == 0 {
			continue
		}
		contacts = append(contacts, c)
	}
	slices.SortFunc(contacts, func(a, b Contact) int {
		return cmp.Or(
			cmp.Compare(strings.ToLower(cmp.Or(a.Name, a.Phone)), strings.ToLower(cmp.Or(b.Name, b.Phone))),
			cmp.Compare(a.Phone, b.Phone),
		)
	})
	return contacts, nil
}

// knownContacts returns what WhatsApp synced, by phone number. Hidden IDs without a known number
// are left out, and so is the number itself.
func (d *device) knownContacts(ctx context.Context, all bool) (map[types.JID]types.ContactInfo, error) {
	known := map[types.JID]types.ContactInfo{}
	if d.wac == nil || d.wac.Store.Contacts == nil {
		return known, nil
	}
	stored, err := d.wac.Store.Contacts.GetAllContacts(ctx)
	if err != nil {
		return nil, err
	}
	hidden := map[types.JID]types.ContactInfo{}
	for jid, info := range stored {
		if !all && !inAddressBook(info) {
			continue
		}
		switch jid.Server {
		case types.DefaultUserServer:
			known[jid.ToNonAD()] = info
		case types.HiddenUserServer:
			hidden[jid.ToNonAD()] = info
		}
	}
	for lid, info := range hidden {
		jid, err := d.wac.Store.LIDs.GetPNForLID(ctx, lid)
		if err != nil {
			return nil, err
		}
		if jid.IsEmpty() {
			continue
		}
		jid = jid.ToNonAD()
		known[jid] = mergeContacts(known[jid], info)
	}
	if own := d.wac.Store.ID; own != nil {
		delete(known, own.ToNonAD())
	}
	return known, nil
}

// mergeContacts combines what is known about one person under the number and the hidden ID. Each
// can have only part of the names.
func mergeContacts(a, b types.ContactInfo) types.ContactInfo {
	return types.ContactInfo{
		FullName:     cmp.Or(a.FullName, b.FullName),
		FirstName:    cmp.Or(a.FirstName, b.FirstName),
		BusinessName: cmp.Or(a.BusinessName, b.BusinessName),
		PushName:     cmp.Or(a.PushName, b.PushName),
	}
}

func inAddressBook(info types.ContactInfo) bool { return info.FullName != "" || info.FirstName != "" }

// whatsappName is what the phone's address book, or else the person, calls this contact.
func whatsappName(info types.ContactInfo) string {
	return cmp.Or(info.FullName, info.FirstName, info.BusinessName, info.PushName)
}
