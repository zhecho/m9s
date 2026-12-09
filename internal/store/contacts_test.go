package store

import (
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/zhecho/m9s/internal/mail"
)

func mailFrom(id string, at time.Time, from mail.Address, to, cc []mail.Address) *mail.Envelope {
	return &mail.Envelope{ID: id, SortKey: at.Unix(), Subject: "s " + id, Date: at,
		From: []mail.Address{from}, To: to, CC: cc}
}

var day = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)

func emailsOf(list []Contact) []string {
	out := []string{}
	for _, c := range list {
		out = append(out, c.Email)
	}
	return out
}

func sameList(t *testing.T, got []Contact, want ...string) {
	t.Helper()
	g := emailsOf(got)
	if len(g) != len(want) {
		t.Fatalf("contacts = %v, want %v", g, want)
	}
	for i := range g {
		if g[i] != want[i] {
			t.Fatalf("contacts = %v, want %v", g, want)
		}
	}
}

func TestContacts_receivedAddsFrom(t *testing.T) {
	s, _ := open(t)
	s.SetSelfAddresses([]string{"Me@Home.io"})
	must(t, s.PutEnvelopes("a", "INBOX", []*mail.Envelope{
		mailFrom("1", day, mail.Address{Name: "Ann", Email: "ann@x.io"},
			[]mail.Address{{Email: "me@home.io"}, {Email: "list@x.io"}}, []mail.Address{{Email: "cc@x.io"}}),
	}))
	got := s.Contacts()
	sameList(t, got, "ann@x.io")
	if got[0].Name != "Ann" || !got[0].LastSeen.Equal(day) {
		t.Errorf("contact = %+v", got[0])
	}
	if got[0].String() != "Ann <ann@x.io>" {
		t.Errorf("String() = %q", got[0].String())
	}
}

func TestContacts_sentAddsToAndCc(t *testing.T) {
	s, _ := open(t)
	s.SetSelfAddresses([]string{"me@home.io"})
	must(t, s.PutEnvelopes("a", "Sent", []*mail.Envelope{
		mailFrom("1", day, mail.Address{Email: "ME@home.io"},
			[]mail.Address{{Name: "Bob", Email: "bob@y.io"}, {Email: "me@home.io"}}, []mail.Address{{Email: "carl@z.io"}}),
	}))
	got := s.Contacts()
	if len(got) != 2 {
		t.Fatalf("contacts = %v, want bob and carl", emailsOf(got))
	}
	for _, c := range got {
		if c.Email != "bob@y.io" && c.Email != "carl@z.io" {
			t.Errorf("unexpected contact %q", c.Email)
		}
	}
}

func TestContacts_uniqueIgnoringCase(t *testing.T) {
	s, _ := open(t)
	must(t, s.PutEnvelopes("a", "INBOX", []*mail.Envelope{
		mailFrom("1", day, mail.Address{Name: "Old", Email: "Bob@X.io"}, nil, nil),
	}))
	must(t, s.PutEnvelopes("b", "INBOX", []*mail.Envelope{
		mailFrom("7", day.Add(time.Hour), mail.Address{Name: "Bob New", Email: "bob@x.io"}, nil, nil),
		mailFrom("8", day.Add(-time.Hour), mail.Address{Name: "Older", Email: "BOB@x.io"}, nil, nil),
	}))
	got := s.Contacts()
	sameList(t, got, "bob@x.io")
	if got[0].Name != "Bob New" || !got[0].LastSeen.Equal(day.Add(time.Hour)) {
		t.Errorf("contact = %+v, want the newest name and time", got[0])
	}
	var rows int
	must(t, s.db.QueryRow("SELECT count(*) FROM contacts").Scan(&rows))
	if rows != 1 {
		t.Errorf("contacts rows = %d, want 1", rows)
	}
}

func TestContacts_updateOfKnownRowAddsNothing(t *testing.T) {
	s, _ := open(t)
	must(t, s.PutEnvelopes("a", "INBOX", []*mail.Envelope{
		mailFrom("1", day, mail.Address{Name: "Ann", Email: "ann@x.io"}, nil, nil),
	}))
	// The same message listed again — say with another sender, as a broken
	// server might — is an update: the list does not change.
	must(t, s.PutEnvelopes("a", "INBOX", []*mail.Envelope{
		mailFrom("1", day.Add(time.Hour), mail.Address{Name: "Zed", Email: "zed@x.io"}, nil, nil),
	}))
	got := s.Contacts()
	sameList(t, got, "ann@x.io")
	if !got[0].LastSeen.Equal(day) {
		t.Errorf("last seen moved: %v", got[0].LastSeen)
	}
}

func TestContacts_skipsEmptyAndSelf(t *testing.T) {
	s, _ := open(t)
	s.SetSelfAddresses([]string{"me@home.io"})
	must(t, s.PutEnvelopes("a", "INBOX", []*mail.Envelope{
		{ID: "1", SortKey: 1, Date: day},                                               // no From at all
		mailFrom("2", day, mail.Address{Name: "Nobody"}, nil, nil),                     // no email
		mailFrom("3", day, mail.Address{Email: "  "}, nil, nil),                        // blank email
		mailFrom("4", day, mail.Address{Email: "me@home.io"}, nil, nil),                // sent by me, to nobody
		mailFrom("5", day, mail.Address{Email: "me@home.io"}, []mail.Address{{}}, nil), // empty recipient
	}))
	if got := s.Contacts(); len(got) != 0 {
		t.Errorf("contacts = %v, want none", emailsOf(got))
	}
}

func TestContacts_newestFirst(t *testing.T) {
	s, _ := open(t)
	must(t, s.PutEnvelopes("a", "INBOX", []*mail.Envelope{
		mailFrom("1", day, mail.Address{Email: "old@x.io"}, nil, nil),
		mailFrom("2", day.Add(2*time.Hour), mail.Address{Email: "new@x.io"}, nil, nil),
		mailFrom("3", day.Add(time.Hour), mail.Address{Email: "mid@x.io"}, nil, nil),
	}))
	sameList(t, s.Contacts(), "new@x.io", "mid@x.io", "old@x.io")
}

func TestContacts_rebuildFromIndex(t *testing.T) {
	s, _ := open(t)
	must(t, s.PutEnvelopes("a", "INBOX", []*mail.Envelope{
		mailFrom("1", day, mail.Address{Email: "ann@x.io"}, nil, nil),
		mailFrom("2", day.Add(time.Hour), mail.Address{Email: "me@home.io"}, []mail.Address{{Email: "bob@y.io"}}, nil),
	}))
	// Learning the self address later: the rebuild sorts mail into sent and
	// received again, and drops what is no longer in the index.
	s.SetSelfAddresses([]string{"me@home.io"})
	must(t, s.RemoveMessages("a", "INBOX", []string{"1"}))
	must(t, s.RebuildContacts())
	sameList(t, s.Contacts(), "bob@y.io")
}

func TestContacts_survivesReopen(t *testing.T) {
	s, dir := open(t)
	must(t, s.PutEnvelopes("a", "INBOX", []*mail.Envelope{
		mailFrom("1", day, mail.Address{Name: "Ann", Email: "ann@x.io"}, nil, nil),
	}))
	s.Close()
	s2, err := Open(dir)
	must(t, err)
	defer s2.Close()
	sameList(t, s2.Contacts(), "ann@x.io")
}

func TestContacts_v7IndexKeepsMessagesAndFillsTheList(t *testing.T) {
	s, dir := open(t)
	must(t, s.PutEnvelopes("a", "INBOX", []*mail.Envelope{
		mailFrom("1", day, mail.Address{Email: "ann@x.io"}, nil, nil),
	}))
	s.Close()
	db, err := sql.Open("sqlite", "file:"+filepath.Join(dir, "index.db"))
	must(t, err)
	_, err = db.Exec("DROP TABLE contacts; PRAGMA user_version = 7;")
	must(t, err)
	db.Close()

	s2, err := Open(dir)
	must(t, err)
	defer s2.Close()
	if list, ok := s2.Envelopes("a", "INBOX"); !ok || len(list) != 1 {
		t.Fatalf("messages after the v7 upgrade = %d (ok %v), want 1", len(list), ok)
	}
	if got := s2.Contacts(); len(got) != 0 {
		t.Fatalf("contacts before FillContacts = %v", emailsOf(got))
	}
	must(t, s2.FillContacts())
	sameList(t, s2.Contacts(), "ann@x.io")
}

func TestContacts_nilStore(t *testing.T) {
	var s *Store
	s.SetSelfAddresses([]string{"x@y.z"})
	if s.Contacts() != nil || s.RebuildContacts() != nil {
		t.Error("a nil store holds no contacts")
	}
}
