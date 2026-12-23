package coordinator

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
)

const threadOwner = "thread:"

// A launch has an unpublished random salt and a process fingerprint. Neither
// the salt nor a vendor's session ID has to go in the ledger. The public,
// short slot ID doubles as a per-launch pseudonym once the tool reports an ID.
// This keeps reservation, promotion and override in a single atomic file.
func (a session) fingerprint(salt string) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s/%s/%d/%s", salt, a.App, a.PID, a.Process)))
	return hex.EncodeToString(sum[:16])
}

func (a session) launch() string {
	salt := token(16)
	return string(a.App) + ":" + a.ID + ":" + salt + ":" + a.fingerprint(salt)
}

func threadKey(launch, id string) string {
	sum := sha256.Sum256([]byte(launch + "\x00" + id))
	return hex.EncodeToString(sum[:])
}

// Thread binds the first root to the launch reservation. Only OpenCode can
// reserve an empty draft before it has a native ID. A return to an admitted
// root must win over promotion, even with a draft open in another tab.
func (s Store) Thread(app App, launch, id string) (v View, err error) {
	parts := strings.Split(launch, ":")
	if len(parts) != 4 || parts[0] != string(app) || app.Browser() || app.Mac() || app.Name() == "" ||
		len(parts[1]) != 12 || !validToken(parts[2]) || !validToken(parts[3]) ||
		(id == "" && app != OpenCode) || len(id) > 512 {
		return View{}, errors.New("invalid tool session metadata")
	}
	key := threadKey(launch, id)
	dest, draft := key[:12], threadKey(launch, "")[:12]
	err = s.check(func(t *transaction) error {
		v.State = "released"
		anchor, vacant := -1, -1
		for i, a := range t.Sessions {
			if a.App != app || a.fingerprint(parts[2]) != parts[3] {
				if a.ID == dest {
					return errors.New("session identifier conflict")
				}
				continue
			}
			if a.ID == dest {
				v = t.admitted(a)
				return nil
			}
			if anchor < 0 {
				anchor = i
			}
			if a.ID == parts[1] || a.ID == draft {
				vacant = i
			}
		}
		// The process exited, all its slots were released, or enforcement
		// was disabled. A late event must never recreate that launch.
		if anchor < 0 {
			return nil
		}
		if vacant >= 0 {
			t.forgetAttempt(key)
			t.Sessions[vacant].ID = dest
			v = t.admitted(t.Sessions[vacant])
			return nil
		}
		a := t.Sessions[anchor]
		v = t.view(app)
		if v.Available == 0 {
			t.confirm(key, Request{App: app, Owner: threadOwner + a.ID}, &v)
			return nil
		}
		a.ID, a.Extra = dest, false
		v = t.start(a, key)
		return nil
	})
	return
}

// OverrideThread is an explicit, one-use, local CLI action. It cannot admit
// browsers, confirm launcher tickets, send a prompt or affect another process.
func (s Store) OverrideThread(code string) (v View, err error) {
	missing := errors.New("no pending conversation for that code, try the switch again")
	if len(code) != 12 {
		return View{}, missing
	}
	err = s.check(func(t *transaction) error {
		var found *pending
		for i, p := range t.Pending {
			if strings.HasPrefix(p.Owner, threadOwner) && validToken(p.Token) && strings.HasPrefix(p.Token, code) {
				if found != nil || len(p.Binding) != 64 {
					return missing
				}
				found = &t.Pending[i]
			}
		}
		if found == nil {
			return missing
		}
		p := *found
		if _, e := hex.DecodeString(p.Binding); e != nil {
			return missing
		}
		var anchor session
		for _, a := range t.Sessions {
			if a.ID == p.Binding[:12] {
				return missing
			}
			if !a.App.Browser() && threadOwner+a.ID == p.Owner {
				anchor = a
			}
		}
		if anchor.ID == "" {
			return missing
		}
		v = t.view(anchor.App)
		if !t.confirm(p.Binding, Request{App: anchor.App, Ticket: p.Token, Owner: p.Owner}, &v) {
			return fmt.Errorf("override available in %ds", v.Wait)
		}
		anchor.ID, anchor.Extra = p.Binding[:12], v.Available == 0
		v = t.start(anchor, p.Binding)
		return nil
	})
	return
}
