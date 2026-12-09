package store

import (
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"github.com/zhecho/m9s/internal/mail"
)

// contactsSchema is the address list the To: prompt completes from: one row
// per address, compared case-insensitively.
const contactsSchema = `
CREATE TABLE IF NOT EXISTS contacts (
	email     TEXT    PRIMARY KEY,         -- lower case: one row per address
	name      TEXT    NOT NULL DEFAULT '', -- the newest non-empty display name
	last_seen INTEGER NOT NULL DEFAULT 0   -- unix seconds of the newest message with it
);`

// Contact is one address of the list: someone who wrote to you, or someone
// you wrote to.
type Contact struct {
	Email    string // lower case
	Name     string // "" when no message gave one
	LastSeen time.Time
}

// String is the address as a To: header entry: "Name <email>" or the email.
func (c Contact) String() string {
	return mail.Address{Name: c.Name, Email: c.Email}.String()
}

// SetSelfAddresses sets every account's own address. Mail from one of them
// is mail you sent: its To and Cc go in the list, not its From; and your own
// addresses are never listed.
func (s *Store) SetSelfAddresses(addrs []string) {
	if s == nil {
		return
	}
	self := make(map[string]bool, len(addrs))
	for _, a := range addrs {
		if a = normEmail(a); a != "" {
			self[a] = true
		}
	}
	s.self.Store(&self)
}

// Contacts returns the address list, most recently seen first. It is a copy
// held in memory: no disk is read.
func (s *Store) Contacts() []Contact {
	if s == nil {
		return nil
	}
	list := s.contacts.Load()
	if list == nil {
		return nil
	}
	return append([]Contact(nil), (*list)...)
}

// FillContacts builds the list from the index when it is empty: the first
// start after the list was added, or after the index was rebuilt.
func (s *Store) FillContacts() error {
	if s == nil || len(s.Contacts()) > 0 {
		return nil
	}
	return s.RebuildContacts()
}

// RebuildContacts makes the list again from every message in the index, of
// every account.
func (s *Store) RebuildContacts() error {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	rows, err := s.db.Query("SELECT data FROM messages")
	if err != nil {
		return wrap(err)
	}
	found := map[string]Contact{}
	for rows.Next() {
		var data string
		if err := rows.Scan(&data); err != nil {
			rows.Close()
			return wrap(err)
		}
		var env mail.Envelope
		if json.Unmarshal([]byte(data), &env) != nil {
			continue // an unreadable row has no addresses to give
		}
		for _, c := range s.contactsOf(&env) {
			found[c.Email] = mergeContact(found[c.Email], c)
		}
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return wrap(err)
	}

	tx, err := s.db.Begin()
	if err != nil {
		return wrap(err)
	}
	defer tx.Rollback() // no-op after Commit
	if _, err := tx.Exec("DELETE FROM contacts"); err != nil {
		return wrap(err)
	}
	for _, c := range found {
		if err := putContact(tx, c); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return wrap(err)
	}
	s.contactsDirty = true
	return s.loadContactsLocked()
}

// contactsOf are the addresses env gives the list: To and Cc of mail you
// sent, else its From. Your own addresses and blank ones are left out.
func (s *Store) contactsOf(env *mail.Envelope) []Contact {
	self := map[string]bool{}
	if p := s.self.Load(); p != nil {
		self = *p
	}
	sent := false
	for _, a := range env.From {
		if self[normEmail(a.Email)] {
			sent = true
		}
	}
	from := env.From
	if sent {
		from = append(append([]mail.Address(nil), env.To...), env.CC...)
	}
	var seen time.Time
	if !env.Date.IsZero() {
		seen = env.Date.UTC().Truncate(time.Second)
	}
	var out []Contact
	for _, a := range from {
		email := normEmail(a.Email)
		if email == "" || self[email] {
			continue
		}
		out = append(out, Contact{Email: email, Name: strings.TrimSpace(a.Name), LastSeen: seen})
	}
	return out
}

// mergeContact is what the list keeps when an address is seen again: the
// newest time, and the newest name that is not empty.
func mergeContact(old, c Contact) Contact {
	if old.Email == "" {
		return c
	}
	out := old
	if c.Name != "" && (old.Name == "" || !c.LastSeen.Before(old.LastSeen)) {
		out.Name = c.Name
	}
	if c.LastSeen.After(old.LastSeen) {
		out.LastSeen = c.LastSeen
	}
	return out
}

// addContacts lists the addresses of a message just added to the index.
func (s *Store) addContacts(tx *sql.Tx, env *mail.Envelope) error {
	for _, c := range s.contactsOf(env) {
		if err := putContact(tx, c); err != nil {
			return err
		}
		s.contactsDirty = true
	}
	return nil
}

// putContact adds c, or merges it into the row of its address as
// mergeContact does: an address is never listed twice.
func putContact(tx *sql.Tx, c Contact) error {
	var seen int64
	if !c.LastSeen.IsZero() {
		seen = c.LastSeen.Unix()
	}
	_, err := tx.Exec(`INSERT INTO contacts (email, name, last_seen) VALUES (?, ?, ?)
		ON CONFLICT (email) DO UPDATE SET
			name = CASE WHEN excluded.name <> '' AND (contacts.name = '' OR excluded.last_seen >= contacts.last_seen)
				THEN excluded.name ELSE contacts.name END,
			last_seen = max(contacts.last_seen, excluded.last_seen)`,
		c.Email, c.Name, seen)
	return wrap(err)
}

// loadContactsLocked reads the list into memory after it changed. The
// caller holds s.mu.
func (s *Store) loadContactsLocked() error {
	if !s.contactsDirty {
		return nil
	}
	rows, err := s.db.Query("SELECT email, name, last_seen FROM contacts ORDER BY last_seen DESC, email")
	if err != nil {
		return wrap(err)
	}
	defer rows.Close()
	list := []Contact{}
	for rows.Next() {
		var c Contact
		var seen int64
		if err := rows.Scan(&c.Email, &c.Name, &seen); err != nil {
			return wrap(err)
		}
		if seen != 0 {
			c.LastSeen = time.Unix(seen, 0).UTC()
		}
		list = append(list, c)
	}
	if err := rows.Err(); err != nil {
		return wrap(err)
	}
	s.contactsDirty = false
	s.contacts.Store(&list)
	return nil
}

func normEmail(a string) string { return strings.ToLower(strings.TrimSpace(a)) }
