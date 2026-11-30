package rules

import (
	"testing"

	"github.com/zhecho/m9s/internal/config"
	"github.com/zhecho/m9s/internal/mail"
)

func compile(t *testing.T, rs ...config.Rule) []*Rule {
	t.Helper()
	return Compile(rs)
}

func from(email string) *mail.Envelope {
	return &mail.Envelope{ID: "1", Subject: "Weekly digest", MessageID: "m1@x",
		From: []mail.Address{{Name: "News", Email: email}}}
}

func msgWith(env *mail.Envelope, raw string) *mail.Message {
	return mail.ParseMessage(env, []byte(raw))
}

func hdr(regex string, names ...string) config.Condition {
	return config.Condition{Headers: names, Regex: regex}
}

func name(o Outcome) string {
	if o.Rule == nil {
		return ""
	}
	return o.Rule.Name
}

func TestDecide_fromEnvelope(t *testing.T) {
	rs := compile(t, config.Rule{Name: "news", When: []config.Condition{hdr("substack", "From")}, Move: "Newsletters"})
	o := Decide(rs, from("a@substack.com"), nil)
	if name(o) != "news" || o.NeedRaw {
		t.Fatalf("outcome = %+v", o)
	}
	if o := Decide(rs, from("a@other.com"), nil); o.Rule != nil || o.NeedRaw {
		t.Fatalf("no match: outcome = %+v", o)
	}
}

func TestDecide_firstMatchWins(t *testing.T) {
	rs := compile(t,
		config.Rule{Name: "a", When: []config.Condition{hdr("x", "From")}, Move: "A"},
		config.Rule{Name: "b", When: []config.Condition{hdr("x", "From")}, Move: "B"})
	if o := Decide(rs, from("x@x.io"), nil); name(o) != "a" {
		t.Fatalf("outcome = %+v, want rule a", o)
	}
}

func TestDecide_allConditionsMustMatch(t *testing.T) {
	rs := compile(t, config.Rule{Name: "a", When: []config.Condition{hdr("x", "From"), hdr("invoice", "Subject")}, Move: "A"})
	if o := Decide(rs, from("x@x.io"), nil); o.Rule != nil {
		t.Fatalf("outcome = %+v, want no match (subject differs)", o)
	}
}

func TestDecide_listIdNeedsRaw(t *testing.T) {
	rs := compile(t, config.Rule{Name: "list", When: []config.Condition{hdr(`x\.list`, "List-Id")}, Move: "L"})
	env := from("a@b.c")
	if o := Decide(rs, env, nil); !o.NeedRaw || o.Rule != nil {
		t.Fatalf("without the message: %+v, want NeedRaw", o)
	}
	m := msgWith(env, "From: a@b.c\r\nList-Id: <x.list>\r\nSubject: s\r\n\r\nhi\r\n")
	if o := Decide(rs, env, m); name(o) != "list" {
		t.Fatalf("with the message: %+v", o)
	}
}

func TestDecide_envelopeFailureSkipsWithoutRaw(t *testing.T) {
	rs := compile(t,
		config.Rule{Name: "inv", When: []config.Condition{hdr("invoice", "Subject"), {Body: "due"}}, Move: "I"},
		config.Rule{Name: "news", When: []config.Condition{hdr("news", "From")}, Move: "N"})
	if o := Decide(rs, from("news@x.io"), nil); name(o) != "news" || o.NeedRaw {
		t.Fatalf("outcome = %+v, want news without the message", o)
	}
}

func TestDecide_blockedByEarlierUndecided(t *testing.T) {
	rs := compile(t,
		config.Rule{Name: "body", When: []config.Condition{{Body: "due"}}, Move: "B"},
		config.Rule{Name: "news", When: []config.Condition{hdr("news", "From")}, Move: "N"})
	if o := Decide(rs, from("news@x.io"), nil); !o.NeedRaw || o.Rule != nil {
		t.Fatalf("outcome = %+v, want NeedRaw (the body rule comes first)", o)
	}
}

func TestDecide_encodedHeader(t *testing.T) {
	rs := compile(t, config.Rule{Name: "tag", When: []config.Condition{hdr("été", "X-Tag")}, Move: "T"})
	env := from("a@b.c")
	m := msgWith(env, "From: a@b.c\r\nX-Tag: =?UTF-8?B?w6l0w6k=?=\r\n\r\nhi\r\n")
	if o := Decide(rs, env, m); name(o) != "tag" {
		t.Fatalf("outcome = %+v", o)
	}
}

func TestDecide_anyAndBody(t *testing.T) {
	rs := compile(t,
		config.Rule{Name: "body", When: []config.Condition{{Body: "amount due"}}, Move: "B"},
		config.Rule{Name: "any", When: []config.Condition{{Any: "casino"}}, Delete: true})
	env := from("a@b.c")
	html := "From: a@b.c\r\nSubject: s\r\nContent-Type: text/html\r\n\r\n<p>The <b>amount due</b> is 3</p>\r\n"
	if o := Decide(rs, env, msgWith(env, html)); name(o) != "body" {
		t.Fatalf("HTML body: %+v", o)
	}
	casino := "From: a@b.c\r\nX-Promo: Casino night\r\n\r\nhello\r\n"
	rs2 := compile(t, config.Rule{Name: "any", When: []config.Condition{{Any: "(?i)casino"}}, Delete: true})
	if o := Decide(rs2, env, msgWith(env, casino)); name(o) != "any" || !o.Rule.Delete {
		t.Fatalf("any on a header: %+v", o)
	}
}

func TestDecide_caseSensitiveUnlessI(t *testing.T) {
	rs := compile(t, config.Rule{Name: "a", When: []config.Condition{hdr("WEEKLY", "Subject")}, Move: "A"})
	if o := Decide(rs, from("x@x.io"), nil); o.Rule != nil {
		t.Fatal("matched without (?i)")
	}
	rs = compile(t, config.Rule{Name: "a", When: []config.Condition{hdr("(?i)WEEKLY", "subject")}, Move: "A"})
	if o := Decide(rs, from("x@x.io"), nil); name(o) != "a" {
		t.Fatal("(?i) with a lower-case header name did not match")
	}
}

func TestDecide_regexAloneTriesEnvelopeFirst(t *testing.T) {
	rs := compile(t, config.Rule{Name: "a", When: []config.Condition{{Regex: "digest"}}, Move: "A"})
	if o := Decide(rs, from("x@x.io"), nil); name(o) != "a" {
		t.Fatalf("outcome = %+v, want a match from the subject without the message", o)
	}
}
