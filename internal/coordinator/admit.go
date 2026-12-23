package coordinator

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Request never includes arguments, paths, conversation IDs or page text.
// PID is supplied only by the CLI. Browser identifiers are per-profile
// pseudonyms, separate from public session IDs shown by status.
type Request struct {
	App        App
	PID        int
	Key, Owner string
	From       string
	Ticket     string
	Renew      bool
	newChat    bool // desktop shortcut, as distinct from selecting another tab
}

type Item struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Browser bool   `json:"browser"`
	Elapsed int64  `json:"seconds"`
	Extra   bool   `json:"override,omitempty"`
	Desktop bool   `json:"desktop,omitempty"`
}

type View struct {
	State     string `json:"state"`
	Sessions  []Item `json:"sessions"`
	ID        string `json:"id,omitempty"`
	Total     int    `json:"total"`
	Available int    `json:"available"`
	Focus     int64  `json:"focus_seconds,omitempty"`
	Reason    string `json:"reason,omitempty"`
	Ticket    string `json:"ticket,omitempty"`
	Wait      int64  `json:"wait_seconds,omitempty"`
	Analytics bool   `json:"analytics"`
	Launch    string `json:"-"` // local handoff to an opt-in interactive tool
	Discovery string `json:"-"` // local diagnostics only
	Idle      int    `json:"idle_seconds,omitempty"`
}

func (t *transaction) view(app App) View {
	total := t.config.Limits.Total
	if t.FocusEnd > t.now {
		total = 1
	}
	v := View{State: "ready", Total: total, Available: max(0, total-len(t.Sessions)), Sessions: []Item{}, Analytics: t.config.Privacy.Analytics}
	v.Discovery = t.discovery
	if t.Disabled {
		v.State = "disabled"
	}
	v.Focus = max(0, t.FocusEnd-t.now+999) / 1000
	count := 0
	for _, a := range t.Sessions {
		if a.App.chat() == app.chat() {
			count++
		}
		v.Sessions = append(v.Sessions, Item{a.ID, a.App.Name(), a.App.Browser(), max(0, t.now-a.Since) / 1000, a.Extra, a.App.Mac()})
	}
	if app != "" {
		limit := t.config.Limits.Agents
		if app.chat() {
			limit = t.config.Limits.Chats
		}
		if v.Available == 0 {
			v.Reason = "total"
		}
		if count >= limit && v.Available > 0 {
			v.Reason = "category"
			v.Total = limit
		}
		v.Available = min(v.Available, max(0, limit-count))
	}
	return v
}

func (s Store) Status() (v View, err error) {
	err = s.check(func(t *transaction) error { v = t.view(""); return nil })
	return
}

func validToken(v string) bool {
	if len(v) != 32 {
		return false
	}
	_, err := hex.DecodeString(v)
	return err == nil
}

func validKey(k string) bool {
	return len(k) == 33 && (k[0] == 'd' || k[0] == 'c') && validToken(k[1:])
}

func (r Request) valid() bool {
	if r.App.Name() == "" || r.App.Mac() || (r.Ticket != "" && !validToken(r.Ticket)) {
		return false
	}
	if !r.App.Browser() {
		return r.PID > 0 && r.Owner == "" && r.Key == "" && r.From == "" && !r.Renew
	}
	return r.PID == 0 && validToken(r.Owner) && validKey(r.Key) &&
		(r.From == "" || (validKey(r.From) && r.From[0] == 'd' && r.Key[0] == 'c')) &&
		(!r.Renew || (r.From == "" && r.Ticket == ""))
}

func (s Store) Acquire(r Request) (v View, err error) {
	if !r.valid() {
		return View{}, errors.New("invalid session request")
	}
	err = s.check(func(t *transaction) error {
		if t.Disabled || !t.config.Enabled(r.App) {
			v.State = "disabled"
			return nil
		}
		var stamp string
		if r.App.Browser() {
			if id := t.attach(r); id != "" {
				v = t.view(r.App)
				v.State = "allowed"
				v.ID = id
				return nil
			}
			// Heartbeats cannot reserve a slot or undo a deliberate release.
			if r.Renew {
				v.State = "released"
				return nil
			}
		} else {
			var e error
			stamp, e = s.process(r.PID)
			if stamp == "" || e != nil {
				return errors.New("cannot identify the current process")
			}
		}
		v = t.view(r.App)
		binding := sha256.Sum256([]byte(fmt.Sprintf("%s/%d/%s/%s/%s", r.App, r.PID, stamp, r.Owner, r.Key)))
		key := hex.EncodeToString(binding[:])
		extra := v.Available == 0
		if extra && !t.confirm(key, r, &v) {
			return nil
		}
		a := session{ID: token(6), App: r.App, PID: r.PID, Process: stamp, Key: r.Key, Extra: extra}
		if r.App.Browser() {
			a.Holders = map[string]int64{r.Owner: t.now}
		}
		v = t.start(a, key)
		if !r.App.Browser() {
			v.Launch = a.launch()
		}
		return nil
	})
	return
}

func (t *transaction) forgetAttempt(binding string) {
	t.Pending = slices.DeleteFunc(t.Pending, func(p pending) bool { return p.Binding == binding })
}

func (t *transaction) start(a session, binding string) View {
	t.forgetAttempt(binding)
	t.count(a)
	return t.admitted(a)
}

func (t *transaction) count(a session) {
	a.Since, a.Measured = t.now, t.config.Privacy.Analytics
	t.Sessions = append(t.Sessions, a)
	t.record(Event{Kind: "start", At: t.now, Target: a.App})
	if a.Extra {
		t.record(Event{Kind: "override", At: t.now, Target: a.App})
	}
}

func (t *transaction) admitted(a session) View {
	v := t.view(a.App)
	v.State, v.ID, v.Reason = "allowed", a.ID, ""
	return v
}

// Resolve an existing conversation before testing capacity. Promotion is a
// one-way rename of an owned draft, never a way to rename an existing chat.
func (t *transaction) attach(r Request) string {
	target, source := -1, -1
	for i, a := range t.Sessions {
		if a.App != r.App {
			continue
		}
		_, owns := a.Holders[r.Owner]
		if a.Key == r.Key && (owns || (!r.Renew && strings.HasPrefix(a.Key, "c"))) {
			target = i
		}
		if a.Key == r.From && owns && len(a.Holders) == 1 {
			source = i
		}
	}
	if target < 0 && source >= 0 {
		t.Sessions[source].Key = r.Key
		target = source
	} else if source >= 0 && target >= 0 {
		t.end(source, t.now)
		if target > source {
			target--
		}
	}
	if target < 0 {
		return ""
	}
	a := &t.Sessions[target]
	a.Holders[r.Owner] = t.now
	return a.ID
}

// Each delay is timed here, bound to the requesting tab and destination
// (or process instance), limited to one successful admission and never
// transferable to another client. A normal retry cannot confirm a ticket.
func (t *transaction) confirm(key string, r Request, v *View) bool {
	v.State = "blocked"
	if !t.config.Behavior.Override || t.FocusEnd != 0 {
		t.attempt(r)
		return false
	}
	var p pending
	for _, attempt := range t.Pending {
		if attempt.Binding == key {
			p = attempt
			break
		}
	}
	if p.Token == "" {
		p = pending{Token: token(16), Binding: key, Owner: r.Owner, At: t.now}
		if len(t.Pending) >= 128 {
			t.Pending = t.Pending[1:]
		}
		t.Pending = append(t.Pending, p)
		t.attempt(r)
	}
	v.Ticket = p.Token
	v.Wait = max(0, p.At+int64(t.config.Behavior.Delay)*1000-t.now+999) / 1000
	return r.Ticket == p.Token && v.Wait == 0
}

// Cancel drops an unused terminal ticket on a normal return. A crash or
// interrupted countdown is covered by the bounded ticket lifetime.
func (s Store) Cancel(ticket string) error {
	return s.update(func(t *transaction) error {
		t.Pending = slices.DeleteFunc(t.Pending, func(p pending) bool { return p.Token == ticket && p.Owner == "" })
		return nil
	})
}

// Leave detaches one tab only. Supplying no key means the tab has closed.
// It never releases a terminal session or another tab's copy.
func (s Store) Leave(owner, key string) error {
	if !validToken(owner) || (key != "" && !validKey(key)) {
		return errors.New("invalid tab")
	}
	return s.update(func(t *transaction) error {
		t.Pending = slices.DeleteFunc(t.Pending, func(p pending) bool { return p.Owner == owner })
		for i := len(t.Sessions) - 1; i >= 0; i-- {
			a := &t.Sessions[i]
			if !a.App.Browser() || (key != "" && a.Key != key) {
				continue
			}
			delete(a.Holders, owner)
			if len(a.Holders) == 0 {
				t.end(i, t.now)
			}
		}
		return nil
	})
}
