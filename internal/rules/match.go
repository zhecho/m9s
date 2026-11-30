package rules

import (
	"mime"
	"slices"
	"strings"
	"time"

	"github.com/emersion/go-message/charset"

	"github.com/zhecho/m9s/internal/mail"
)

// envelopeFields are the headers the stored envelope holds.
var envelopeFields = []string{"from", "to", "cc", "subject", "date", "message-id", "in-reply-to"}

// envelopeValue is header (lower case) as the envelope holds it.
func envelopeValue(env *mail.Envelope, header string) string {
	addrs := func(list []mail.Address) string {
		parts := make([]string, len(list))
		for i, a := range list {
			if a.Name == "" {
				parts[i] = a.Email
			} else {
				parts[i] = a.Name + " <" + a.Email + ">"
			}
		}
		return strings.Join(parts, ", ")
	}
	switch header {
	case "from":
		return addrs(env.From)
	case "to":
		return addrs(env.To)
	case "cc":
		return addrs(env.CC)
	case "subject":
		return env.Subject
	case "date":
		if env.Date.IsZero() {
			return ""
		}
		return env.Date.Format(time.RFC1123Z)
	case "message-id":
		if env.MessageID == "" {
			return ""
		}
		return "<" + env.MessageID + ">"
	case "in-reply-to":
		ids := make([]string, len(env.InReplyTo))
		for i, id := range env.InReplyTo {
			ids[i] = "<" + id + ">"
		}
		return strings.Join(ids, " ")
	}
	return ""
}

var wordDecoder = &mime.WordDecoder{CharsetReader: charset.Reader}

// decoded is a header value with its encoded words decoded; one that
// cannot be decoded is kept as written.
func decoded(v string) string {
	if out, err := wordDecoder.DecodeHeader(v); err == nil {
		return out
	}
	return v
}

// headerValues are the decoded values of header (lower case) in msg,
// every field of that name.
func headerValues(msg *mail.Message, header string) []string {
	var out []string
	for _, f := range msg.Headers {
		if strings.EqualFold(f.Key, header) {
			out = append(out, decoded(f.Value()))
		}
	}
	return out
}

// envelopeMatch reports whether re matches one of the envelope's fields.
func (c cond) envelopeMatch(env *mail.Envelope, fields []string) bool {
	for _, h := range fields {
		if v := envelopeValue(env, h); v != "" && c.re.MatchString(v) {
			return true
		}
	}
	return false
}

// otherHeadersMatch reports whether re matches a header of msg not held by
// the envelope; all is every such header, else only those listed.
func (c cond) otherHeadersMatch(msg *mail.Message, all bool) bool {
	for _, f := range msg.Headers {
		key := strings.ToLower(f.Key)
		if slices.Contains(envelopeFields, key) || (!all && !slices.Contains(c.headers, key)) {
			continue
		}
		if c.re.MatchString(decoded(f.Value())) {
			return true
		}
	}
	return false
}

// test answers one condition: envelope fields from env, the rest from msg
// (unknown while msg is nil).
func (c cond) test(env *mail.Envelope, msg *mail.Message) tri {
	switch c.kind {
	case inHeaders:
		var fromEnv []string
		needsMsg := false
		for _, h := range c.headers {
			if slices.Contains(envelopeFields, h) {
				fromEnv = append(fromEnv, h)
			} else {
				needsMsg = true
			}
		}
		if c.envelopeMatch(env, fromEnv) {
			return yes
		}
		if !needsMsg {
			return no
		}
		if msg == nil {
			return unknown
		}
		return boolTri(c.otherHeadersMatch(msg, false))
	case inAllHeaders, inAny:
		if c.envelopeMatch(env, envelopeFields) {
			return yes
		}
		if msg == nil {
			return unknown
		}
		if c.otherHeadersMatch(msg, true) {
			return yes
		}
		return boolTri(c.kind == inAny && c.re.MatchString(msg.PlainText()))
	case inBody:
		if msg == nil {
			return unknown
		}
		return boolTri(c.re.MatchString(msg.PlainText()))
	}
	return no
}

func boolTri(b bool) tri {
	if b {
		return yes
	}
	return no
}
