package store

import (
	"slices"
	"testing"

	"github.com/zhecho/m9s/internal/mail"
)

func ruleEnv(id string, sortKey int64, messageID string) *mail.Envelope {
	return &mail.Envelope{ID: id, SortKey: sortKey, MessageID: messageID, Subject: "s" + id}
}

func idsOf(envs []*mail.Envelope) []string {
	var out []string
	for _, e := range envs {
		out = append(out, e.ID)
	}
	return out
}

func TestRulesBaseline_notTakenOnEmptyInbox(t *testing.T) {
	s, _ := open(t)
	if _, ok, err := s.TakeRulesBaseline("a"); ok || err != nil {
		t.Fatalf("ok %v err %v; want no baseline on an empty Inbox", ok, err)
	}
	if _, ok := s.RulesBaseline("a"); ok {
		t.Fatal("baseline recorded")
	}
}

func TestRulesBaseline_takenOnceFromNewest(t *testing.T) {
	s, _ := open(t)
	_ = s.AddMessages("a", "INBOX", []*mail.Envelope{ruleEnv("1", 10, "m1"), ruleEnv("2", 20, "m2")})
	if b, ok, err := s.TakeRulesBaseline("a"); !ok || err != nil || b != 20 {
		t.Fatalf("baseline %d ok %v err %v; want 20", b, ok, err)
	}
	_ = s.AddMessages("a", "INBOX", []*mail.Envelope{ruleEnv("3", 30, "m3")})
	if b, _, _ := s.TakeRulesBaseline("a"); b != 20 {
		t.Fatalf("baseline moved to %d", b)
	}
	if b, ok := s.RulesBaseline("a"); !ok || b != 20 {
		t.Fatalf("RulesBaseline = %d %v", b, ok)
	}
}

func TestRulesCandidates_aboveBaselineNotSeen(t *testing.T) {
	s, _ := open(t)
	_ = s.AddMessages("a", "INBOX", []*mail.Envelope{ruleEnv("1", 20, "m1")})
	_, _, _ = s.TakeRulesBaseline("a")
	_ = s.AddMessages("a", "INBOX", []*mail.Envelope{ruleEnv("0", 15, "m0"), ruleEnv("3", 30, "m3"), ruleEnv("4", 40, "m4")})
	if err := s.MarkRulesSeen("a", []string{RulesKey(ruleEnv("3", 30, "m3"))}); err != nil {
		t.Fatal(err)
	}
	got, err := s.RulesCandidates("a")
	if err != nil || !slices.Equal(idsOf(got), []string{"4"}) {
		t.Fatalf("candidates = %v, %v; want [4]", idsOf(got), err)
	}
}

func TestRulesCandidates_oldestFirst(t *testing.T) {
	s, _ := open(t)
	_ = s.AddMessages("a", "INBOX", []*mail.Envelope{ruleEnv("1", 1, "m1")})
	_, _, _ = s.TakeRulesBaseline("a")
	_ = s.AddMessages("a", "INBOX", []*mail.Envelope{ruleEnv("3", 3, "m3"), ruleEnv("2", 2, "m2")})
	got, _ := s.RulesCandidates("a")
	if !slices.Equal(idsOf(got), []string{"2", "3"}) {
		t.Fatalf("candidates = %v, want oldest first", idsOf(got))
	}
}

func TestRulesCandidates_olderPagesAfterBaselineIgnored(t *testing.T) {
	s, _ := open(t)
	_ = s.AddMessages("a", "INBOX", []*mail.Envelope{ruleEnv("1", 20, "m1")})
	_, _, _ = s.TakeRulesBaseline("a")
	_ = s.AddMessages("a", "INBOX", []*mail.Envelope{ruleEnv("5", 5, "m5")}) // an older page of the first listing
	if got, _ := s.RulesCandidates("a"); len(got) != 0 {
		t.Fatalf("candidates = %v, want none", idsOf(got))
	}
}

func TestRulesKey_fallsBackToID(t *testing.T) {
	if k := RulesKey(&mail.Envelope{ID: "7", MessageID: "x@y"}); k != "mid:x@y" {
		t.Fatalf("key = %q", k)
	}
	if k := RulesKey(&mail.Envelope{ID: "7"}); k != "id:7" {
		t.Fatalf("key = %q", k)
	}
	// A Message-ID chosen to look like another message's fallback key
	// cannot take its place.
	if RulesKey(&mail.Envelope{ID: "8", MessageID: "id:7"}) == RulesKey(&mail.Envelope{ID: "7"}) {
		t.Fatal("a Message-ID collides with a fallback key")
	}
}

func TestResetInboxClearsBaseline(t *testing.T) {
	s, _ := open(t)
	_ = s.AddMessages("a", "INBOX", []*mail.Envelope{ruleEnv("1", 20, "m1")})
	_, _, _ = s.TakeRulesBaseline("a")
	if err := s.ResetFolder("a", "INBOX", 9); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.RulesBaseline("a"); ok {
		t.Fatal("baseline kept after INBOX was renumbered")
	}
}

func TestOnAdded_calledAfterAddMessages(t *testing.T) {
	s, _ := open(t)
	var got []string
	s.SetOnAdded(func(account, folder string) { got = append(got, account+"/"+folder) })
	_ = s.AddMessages("a", "INBOX", []*mail.Envelope{ruleEnv("1", 1, "m1")})
	_ = s.PutEnvelopes("a", "Work", []*mail.Envelope{ruleEnv("2", 2, "m2")})
	_ = s.AddMessages("a", "INBOX", nil) // nothing stored: no call
	if !slices.Equal(got, []string{"a/INBOX", "a/Work"}) {
		t.Fatalf("calls = %v", got)
	}
}

func seenAll(t *testing.T, s *Store, envs ...*mail.Envelope) {
	t.Helper()
	var keys []string
	for _, e := range envs {
		keys = append(keys, RulesKeys(e)...)
	}
	if err := s.MarkRulesSeen("a", keys); err != nil {
		t.Fatal(err)
	}
}

// Review I3: a second copy with the same Message-ID (the list copy of a
// reply you were Cc'd on) is sorted, while the first copy is still there.
func TestRulesCandidates_secondCopySameMessageID(t *testing.T) {
	s, _ := open(t)
	_ = s.AddMessages("a", "INBOX", []*mail.Envelope{ruleEnv("1", 10, "m1")})
	_, _, _ = s.TakeRulesBaseline("a")
	direct := ruleEnv("2", 20, "reply@x")
	_ = s.AddMessages("a", "INBOX", []*mail.Envelope{direct})
	seenAll(t, s, direct)
	_ = s.AddMessages("a", "INBOX", []*mail.Envelope{ruleEnv("3", 30, "reply@x")})
	got, _ := s.RulesCandidates("a")
	if !slices.Equal(idsOf(got), []string{"3"}) {
		t.Fatalf("candidates = %v, want the second copy", idsOf(got))
	}
}

// Review I4: mail there before the baseline, moved out and back (IMAP: a
// new UID), is not sorted.
func TestRulesCandidates_preBaselineMovedBack(t *testing.T) {
	s, _ := open(t)
	_ = s.AddMessages("a", "INBOX", []*mail.Envelope{ruleEnv("1", 10, "m1")})
	_, _, _ = s.TakeRulesBaseline("a")
	_ = s.RemoveMessages("a", "INBOX", []string{"1"})
	_ = s.AddMessages("a", "INBOX", []*mail.Envelope{ruleEnv("50", 50, "m1")})
	if got, _ := s.RulesCandidates("a"); len(got) != 0 {
		t.Fatalf("candidates = %v, want none", idsOf(got))
	}
}

// Review I4: an older page stored after the baseline counts as there before.
func TestRulesCandidates_olderPageMovedBack(t *testing.T) {
	s, _ := open(t)
	_ = s.AddMessages("a", "INBOX", []*mail.Envelope{ruleEnv("20", 20, "m20")})
	_, _, _ = s.TakeRulesBaseline("a")
	_ = s.AddMessages("a", "INBOX", []*mail.Envelope{ruleEnv("5", 5, "m5")})
	_ = s.RemoveMessages("a", "INBOX", []string{"5"})
	_ = s.AddMessages("a", "INBOX", []*mail.Envelope{ruleEnv("60", 60, "m5")})
	if got, _ := s.RulesCandidates("a"); len(got) != 0 {
		t.Fatalf("candidates = %v, want none", idsOf(got))
	}
}
