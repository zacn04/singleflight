package coordinator

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
)

// Window is private to the optional Mac guard. The process is the observer
// itself, so a crash drops even a window whose close notification was lost.
// A random in-memory surface token binds retries without storing AX data.
func (s Store) Window(app App, pid int, key, op, ticket string) (v View, err error) {
	acquiring := op == "acquire" || op == "create"
	if !app.Mac() || pid < 1 || !validToken(key) ||
		(!acquiring && op != "renew" && op != "leave" && op != "inspect") ||
		(ticket != "" && (!acquiring || !validToken(ticket))) {
		return View{}, errors.New("invalid desktop request")
	}
	update := s.check
	if op == "leave" {
		update = s.update
	}
	err = update(func(t *transaction) error {
		if t.Disabled || !t.config.Enabled(app) {
			v.State = "disabled"
			return nil
		}
		// Check a blocked surface without creating a ticket or counting a
		// timer as another attempted switch.
		if op == "inspect" {
			v = t.view(app)
			return nil
		}
		stamp, e := s.process(pid)
		if e != nil || stamp == "" {
			return errors.New("cannot identify desktop guard")
		}
		b := sha256.Sum256([]byte(fmt.Sprintf("window/%s/%d/%s/%s", app, pid, stamp, key)))
		binding := hex.EncodeToString(b[:])
		id := binding[:12]
		for i, a := range t.Sessions {
			if a.ID != id {
				continue
			}
			if a.App != app || a.PID != pid || a.Process != stamp {
				return errors.New("session identifier conflict")
			}
			if op == "leave" {
				t.end(i, t.now)
				v.State = "ok"
			} else {
				v = t.admitted(a)
				v.Idle = t.config.Behavior.Idle * 60
			}
			return nil
		}
		if op == "leave" {
			t.forgetAttempt(binding)
			v.State = "ok"
			return nil
		}
		if op == "renew" {
			v.State = "released"
			return nil
		}
		v = t.view(app)
		extra := v.Available == 0
		v.Idle = t.config.Behavior.Idle * 60
		if extra && !t.confirm(binding, Request{App: app, Owner: key, Ticket: ticket, newChat: op == "create"}, &v) {
			return nil
		}
		v = t.start(session{ID: id, App: app, PID: pid, Process: stamp, Extra: extra}, binding)
		v.Idle = t.config.Behavior.Idle * 60
		return nil
	})
	return
}
