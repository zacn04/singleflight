package coordinator

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const ideasFile = "ideas.json"
const maxIdeas = 8 << 20

type Idea struct {
	ID      string `json:"id"`
	Text    string `json:"text"`
	Created string `json:"created"`
	Done    bool   `json:"done"`
}

func cleanIdea(value string) bool {
	return value != "" && len(value) <= 2048 && utf8.ValidString(value) && !strings.ContainsFunc(value, func(r rune) bool { return unicode.IsControl(r) || unicode.In(r, unicode.Bidi_Control) })
}

// Explicit idea text is the sole user-authored free text in the data store.
// This file is intentionally independent of config and session recovery.
func (s Store) Ideas(action, value string) (items []Idea, err error) {
	err = s.Dir.WithLock(func() error {
		raw, err := s.Dir.Read(ideasFile, maxIdeas)
		if err != nil {
			return err
		}
		if raw != nil && (!strictJSON(raw, &items) || items == nil || !utf8.Valid(raw)) {
			return errors.New("preserve and repair ideas.json before editing")
		}
		seen := make(map[string]bool, len(items))
		for _, i := range items {
			if !cleanIdea(i.Text) || !cleanIdea(i.ID) || seen[i.ID] {
				return errors.New("invalid idea entry, check ideas.json")
			}
			seen[i.ID] = true
		}
		switch action {
		case "list":
			return nil
		case "park":
			value = strings.TrimSpace(value)
			if !cleanIdea(value) {
				return errors.New("use a single line of 1–2048 bytes, without control characters")
			}
			id := token(4)
			for seen[id] {
				id = token(4)
			}
			items = append(items, Idea{id, value, s.now().UTC().Format(time.RFC3339), false})
		case "done", "delete", "reopen":
			pos := slices.IndexFunc(items, func(i Idea) bool { return i.ID == value })
			if pos < 0 {
				return errors.New("idea not found, check singleflight ideas")
			}
			if action == "delete" {
				items = slices.Delete(items, pos, pos+1)
			} else {
				items[pos].Done = action == "done"
			}
		default:
			return errors.New("use ideas [done|reopen|delete ID]")
		}
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetIndent("", "  ")
		enc.SetEscapeHTML(false)
		if err := enc.Encode(items); err != nil {
			return err
		}
		if b.Len() > maxIdeas {
			return errors.New("ideas.json is full, archive or delete old ideas first")
		}
		return s.Dir.Replace(ideasFile, b.Bytes())
	})
	// A successful save never depends on the analytics ledger. Pass no
	// idea text or ID to it, and count only saves during an active session.
	if err == nil && action == "park" {
		if c, e := ReadConfig(s.Dir); e == nil && c.activity() {
			_ = s.update(func(t *transaction) error {
				if len(t.Sessions) > 0 && t.config.activity() {
					t.record(Event{At: t.now, Kind: "park"})
				}
				return nil
			})
		}
	}
	return
}
