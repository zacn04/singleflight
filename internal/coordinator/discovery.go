package coordinator

import (
	"encoding/json"
	"errors"
	"slices"

	"singleflight/internal/local"
)

// The session snapshot stays compatible with already-running Mac helpers.
// Release exceptions are private and use the same directory lock.
// A failed snapshot commit still leaves the original claim.
const ReleasedFile = "released.json"

type exceptions struct {
	Boot      string         `json:"boot"`
	Processes map[int]string `json:"processes"`
}

func (s Store) releases(boot string, add *session) (map[int]string, error) {
	const limit = 512 << 10
	raw, err := s.Dir.Read(ReleasedFile, limit)
	if err != nil {
		return nil, err
	}
	var e exceptions
	if raw != nil && (!strictJSON(raw, &e) || len(e.Boot) != 24 || e.Processes == nil) {
		return nil, errors.New("cannot read released.json, preserve it and see the recovery guide")
	}
	changed := false
	if e.Boot != boot {
		e = exceptions{boot, map[int]string{}}
		changed = raw != nil
	}
	for pid, stamp := range e.Processes {
		if pid <= 0 || stamp == "" {
			return nil, errors.New("invalid process in released.json")
		}
		if current, err := s.process(pid); err == nil && current != stamp {
			delete(e.Processes, pid)
			changed = true
		}
	}
	if add != nil && e.Processes[add.PID] != add.Process {
		e.Processes[add.PID] = add.Process
		changed = true
	}
	if changed {
		data, err := json.MarshalIndent(e, "", "  ")
		if err != nil || len(data) >= limit {
			return nil, errors.New("could not save the released process list")
		}
		if err = s.Dir.Replace(ReleasedFile, append(data, '\n')); err != nil {
			return nil, err
		}
	}
	return e.Processes, nil
}

// Reconcile and decide under the same lock. Already-running work counts
// even when it exceeds the limit, but isn't an override or a switch.
func (s Store) check(fn func(*transaction) error) error {
	return s.update(func(t *transaction) error {
		c := t.config
		t.discovery = "off"
		if s.running != nil && !t.Disabled && c.Behavior.Detect && (c.Enabled(Claude) || c.Enabled(Codex) || c.Enabled(OpenCode)) {
			t.discovery = s.discover(t)
		}
		return fn(t)
	})
}

func (s Store) discover(t *transaction) string {
	ignored, err := s.releases(t.Boot, nil)
	if err != nil {
		return "check released.json"
	}
	found, err := s.running()
	if err != nil {
		return "unavailable"
	}
	// A recognized group leader wins over helpers in the same foreground job.
	slices.SortStableFunc(found, func(a, b local.Terminal) int {
		if (a.Group == a.PID) == (b.Group == b.PID) {
			return 0
		}
		if a.Group == a.PID {
			return -1
		}
		return 1
	})
	claimed := make(map[int]bool)
	for _, a := range t.Sessions {
		if a.PID > 0 {
			claimed[a.PID] = true
		}
	}
	for _, p := range found {
		if claimed[p.PID] || (p.Stamp != "" && ignored[p.PID] == p.Stamp) {
			claimed[p.Group] = true
		}
	}
	for _, p := range found {
		if p.PID <= 1 || p.Group <= 0 || p.Stamp == "" || claimed[p.Group] || ignored[p.Group] != "" {
			continue
		}
		app := App(p.Tool)
		if p.Tool == "claude" {
			app = Claude
		}
		if app.Browser() || app.Mac() || !t.config.Enabled(app) {
			continue
		}
		// The process can exit between enumeration and the decision.
		if current, err := s.process(p.PID); err != nil || current != p.Stamp {
			continue
		}
		t.count(session{ID: token(6), App: app, PID: p.PID, Process: p.Stamp})
		claimed[p.Group] = true
	}
	return "on"
}
