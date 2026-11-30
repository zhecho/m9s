package store

import (
	"database/sql"
	"errors"

	"github.com/zhecho/m9s/internal/mail"
)

// rulesInbox is the folder the rules sort as mail arrives.
const rulesInbox = "INBOX"

// RulesKey is the main key the rules remember a message by: "mid:" and
// its Message-ID, else "id:" and its id. The prefixes keep a Message-ID
// from posing as an id.
func RulesKey(env *mail.Envelope) string {
	if env.MessageID != "" {
		return "mid:" + env.MessageID
	}
	return "id:" + env.ID
}

// RulesKeys are every key a message seen by the rules is recorded under:
// its id ("id:") and, when it has one, its Message-ID ("mid:"). The id
// says this very row was seen; the Message-ID recognises it moved back to
// the Inbox under a new id (IMAP gives it a new UID).
func RulesKeys(env *mail.Envelope) []string {
	keys := []string{"id:" + env.ID}
	if env.MessageID != "" {
		keys = append(keys, "mid:"+env.MessageID)
	}
	return keys
}

// RulesBaseline returns the INBOX sort key that mail up to is old (there
// before the rules first looked); ok is false when it is not taken yet.
func (s *Store) RulesBaseline(account string) (int64, bool) {
	if s == nil {
		return 0, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var b int64
	if err := s.db.QueryRow("SELECT baseline FROM rules_state WHERE account = ?", account).Scan(&b); err != nil {
		return 0, false
	}
	return b, true
}

// TakeRulesBaseline records the newest INBOX sort key as the baseline,
// once. With INBOX not stored yet it records nothing (ok false): mail is
// stored newest first, so the first rows stored are the newest there are.
func (s *Store) TakeRulesBaseline(account string) (baseline int64, ok bool, err error) {
	if s == nil {
		return 0, false, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	err = s.db.QueryRow("SELECT baseline FROM rules_state WHERE account = ?", account).Scan(&baseline)
	if err == nil {
		return baseline, true, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return 0, false, wrap(err)
	}
	var newest sql.NullInt64
	if err := s.db.QueryRow("SELECT MAX(sort_key) FROM messages WHERE account = ? AND folder = ?",
		account, rulesInbox).Scan(&newest); err != nil {
		return 0, false, wrap(err)
	}
	if !newest.Valid {
		return 0, false, nil
	}
	if _, err := s.db.Exec("INSERT INTO rules_state (account, baseline) VALUES (?, ?)", account, newest.Int64); err != nil {
		return 0, false, wrap(err)
	}
	// What is there now was there before the rules: should it leave the
	// Inbox and come back (a new UID on IMAP), it is still not theirs.
	old, err := s.queryEnvelopes(`SELECT `+envelopeColumns+` FROM messages WHERE account = ? AND folder = ?`, account, rulesInbox)
	if err != nil {
		return 0, false, wrap(err)
	}
	if err := s.markSeenLocked(account, old); err != nil {
		return 0, false, err
	}
	return newest.Int64, true, nil
}

// markSeenLocked records envs as seen; the caller holds s.mu.
func (s *Store) markSeenLocked(account string, envs []*mail.Envelope) error {
	if len(envs) == 0 {
		return nil
	}
	tx, err := s.db.Begin()
	if err != nil {
		return wrap(err)
	}
	defer tx.Rollback()
	for _, env := range envs {
		for _, k := range RulesKeys(env) {
			if _, err := tx.Exec("INSERT OR IGNORE INTO rules_seen (account, key) VALUES (?, ?)", account, k); err != nil {
				return wrap(err)
			}
		}
	}
	return wrap(tx.Commit())
}

// markOld records as seen, in the transaction that stores them, the INBOX
// rows of list at or below the baseline: an older page of the Inbox stored
// after the rules first looked.
func markOld(tx *sql.Tx, account, folder string, list []*mail.Envelope) error {
	if folder != rulesInbox || len(list) == 0 {
		return nil
	}
	var baseline int64
	switch err := tx.QueryRow("SELECT baseline FROM rules_state WHERE account = ?", account).Scan(&baseline); {
	case errors.Is(err, sql.ErrNoRows):
		return nil
	case err != nil:
		return wrap(err)
	}
	for _, env := range list {
		if env.SortKey > baseline {
			continue
		}
		for _, k := range RulesKeys(env) {
			if _, err := tx.Exec("INSERT OR IGNORE INTO rules_seen (account, key) VALUES (?, ?)", account, k); err != nil {
				return wrap(err)
			}
		}
	}
	return nil
}

// RulesCandidates are the INBOX messages above the baseline that the rules
// have not seen, oldest first: not this row (its id), and not a message
// with its Message-ID unless another copy of it is in the Inbox too (the
// list copy of a reply you were Cc'd on). None before the baseline is
// taken.
func (s *Store) RulesCandidates(account string) ([]*mail.Envelope, error) {
	if s == nil {
		return nil, nil
	}
	baseline, ok := s.RulesBaseline(account)
	if !ok {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	envs, err := s.queryEnvelopes(`SELECT `+envelopeColumns+` FROM messages WHERE account = ? AND folder = ? AND sort_key > ?
		ORDER BY sort_key, id`, account, rulesInbox, baseline)
	if err != nil {
		return nil, wrap(err)
	}
	seen := func(key string) (bool, error) {
		var n int
		err := s.db.QueryRow("SELECT COUNT(*) FROM rules_seen WHERE account = ? AND key = ?", account, key).Scan(&n)
		return n > 0, err
	}
	var out []*mail.Envelope
	for _, env := range envs {
		if byID, err := seen("id:" + env.ID); err != nil {
			return nil, wrap(err)
		} else if byID {
			continue
		}
		if env.MessageID != "" {
			byMID, err := seen("mid:" + env.MessageID)
			if err != nil {
				return nil, wrap(err)
			}
			if byMID {
				var others int
				if err := s.db.QueryRow(`SELECT COUNT(*) FROM messages WHERE account = ? AND folder = ? AND id <> ?
					AND json_extract(data, '$.MessageID') = ?`, account, rulesInbox, env.ID, env.MessageID).Scan(&others); err != nil {
					return nil, wrap(err)
				}
				if others == 0 {
					continue // moved back to the Inbox: leave it there
				}
			}
		}
		out = append(out, env)
	}
	return out, nil
}

// MarkRulesSeen records messages (by RulesKey) the rules are done with.
func (s *Store) MarkRulesSeen(account string, keys []string) error {
	if s == nil || len(keys) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.Begin()
	if err != nil {
		return wrap(err)
	}
	defer tx.Rollback()
	for _, k := range keys {
		if _, err := tx.Exec("INSERT OR IGNORE INTO rules_seen (account, key) VALUES (?, ?)", account, k); err != nil {
			return wrap(err)
		}
	}
	return wrap(tx.Commit())
}

// SetOnAdded sets fn to be called, outside the store's lock, after
// AddMessages or PutEnvelopes stored rows of a folder.
func (s *Store) SetOnAdded(fn func(account, folder string)) {
	if s == nil {
		return
	}
	s.onAdded.Store(&fn)
}

// added tells the SetOnAdded function that rows of folder were stored.
func (s *Store) added(account, folder string) {
	if fn := s.onAdded.Load(); fn != nil && *fn != nil {
		(*fn)(account, folder)
	}
}
