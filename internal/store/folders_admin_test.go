package store

import "testing"

func TestRenameFolders_movesRowsStateAndFiles(t *testing.T) {
	s, _ := open(t)
	if err := s.AddMessages("a", "Old", envs(1, 2)); err != nil {
		t.Fatal(err)
	}
	if err := s.SetUIDValidity("a", "Old", 7); err != nil {
		t.Fatal(err)
	}
	if err := s.PutBody("a", "Old", "1", []byte("Subject: hi\r\n\r\nbody")); err != nil {
		t.Fatal(err)
	}
	if err := s.RenameFolders("a", map[string]string{"Old": "New"}); err != nil {
		t.Fatal(err)
	}
	if got, ok := s.Envelopes("a", "New"); !ok || len(got) != 2 {
		t.Fatalf("New = %d rows (known %v), want 2", len(got), ok)
	}
	if got, _ := s.Envelopes("a", "Old"); len(got) != 0 {
		t.Fatalf("Old still has %d rows", len(got))
	}
	if _, ok := s.Body("a", "New", "1"); !ok {
		t.Fatal("body not found under New")
	}
	if v, _, err := s.FolderState("a", "New"); err != nil || v != 7 {
		t.Fatalf("uidvalidity = %d, %v; want 7", v, err)
	}
}

func TestRenameFolders_childrenInOneCall(t *testing.T) {
	s, _ := open(t)
	_ = s.AddMessages("a", "A", envs(1))
	_ = s.AddMessages("a", "A/x", envs(2))
	if err := s.RenameFolders("a", map[string]string{"A": "B", "A/x": "B/x"}); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"B", "B/x"} {
		if got, _ := s.Envelopes("a", f); len(got) != 1 {
			t.Errorf("%s = %d rows, want 1", f, len(got))
		}
	}
}

func TestRenameFolders_unknownSkipped(t *testing.T) {
	s, _ := open(t)
	if err := s.RenameFolders("a", map[string]string{"Nope": "X"}); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Envelopes("a", "X"); ok {
		t.Fatal("X was created")
	}
}

func TestDropFolder_removesRows(t *testing.T) {
	s, _ := open(t)
	_ = s.AddMessages("a", "P", envs(1, 2))
	if err := s.DropFolder("a", "P"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.Envelopes("a", "P"); ok {
		t.Fatal("P still known")
	}
	if err := s.DropFolder("a", ""); err == nil {
		t.Fatal(`DropFolder("") must be refused`)
	}
}

func TestCountAlsoIn(t *testing.T) {
	s, _ := open(t)
	_ = s.AddMessages("a", "P", envs(1, 2, 3))
	_ = s.AddMessages("a", "INBOX", envs(2, 3, 4))
	if got := s.CountAlsoIn("a", "P", "INBOX"); got != 2 {
		t.Fatalf("CountAlsoIn = %d, want 2", got)
	}
}
