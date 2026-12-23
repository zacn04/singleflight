// Package coordinator owns the common admission policy for both interfaces.
package coordinator

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"time"

	"singleflight/internal/local"
)

const stateFile = "state.json"
const maxState = 16 << 20

// Keys and holders are opaque browser-generated tokens. Process identity
// survives exec and excludes a recycled PID. Times on disk are Unix ms.
type session struct {
	ID       string           `json:"id"`
	App      App              `json:"app"`
	Since    int64            `json:"since"`
	PID      int              `json:"pid,omitempty"`
	Process  string           `json:"process,omitempty"`
	Key      string           `json:"key,omitempty"`
	Holders  map[string]int64 `json:"holders,omitempty"`
	Extra    bool             `json:"override,omitempty"`
	Measured bool             `json:"measured,omitempty"`
}

type pending struct {
	Owner   string `json:"owner,omitempty"`
	Token   string `json:"token"`
	Binding string `json:"binding"`
	At      int64  `json:"at"`
}

type ledger struct {
	Version       int       `json:"version"`
	Boot          string    `json:"boot"`
	Disabled      bool      `json:"disabled,omitempty"`
	Sessions      []session `json:"sessions,omitempty"`
	Pending       []pending `json:"pending,omitempty"`
	FocusStart    int64     `json:"focus_start,omitempty"`
	FocusEnd      int64     `json:"focus_end,omitempty"`
	MeasuredFocus bool      `json:"measured_focus,omitempty"`
	Events        []Event   `json:"events,omitempty"`
}

type Store struct {
	Dir local.Dir
	// Clock and OS lookups are replaceable in deterministic policy tests.
	now     func() time.Time
	boot    func() (string, error)
	process func(int) (string, error)
	running func() ([]local.Terminal, error)
}

func New(d local.Dir) Store {
	s := Store{Dir: d, now: time.Now, boot: local.Boot, process: local.Process}
	if os.Getenv("SINGLEFLIGHT_NO_DISCOVERY") != "1" {
		s.running = local.Terminals
	}
	return s
}

func token(n int) string {
	b := make([]byte, n)
	rand.Read(b)
	return hex.EncodeToString(b)
}

type transaction struct {
	*ledger
	config    Config
	now       int64
	discovery string
}

// Refuse rather than rewriting a newer or malformed data format and
// silently dropping fields, especially in the user-editable ideas list.
func strictJSON(raw []byte, dst any) bool {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	return d.Decode(dst) == nil && d.Decode(new(any)) == io.EOF
}

func (l ledger) valid() bool {
	if l.Version != 1 || len(l.Boot) != 24 {
		return false
	}
	ids := make(map[string]bool, len(l.Sessions))
	for _, a := range l.Sessions {
		if len(a.ID) != 12 || ids[a.ID] || a.App.Name() == "" || a.Since <= 0 {
			return false
		}
		if _, err := hex.DecodeString(a.ID); err != nil {
			return false
		}
		ids[a.ID] = true
		if a.App.Browser() {
			if a.PID != 0 || a.Process != "" || !validKey(a.Key) || len(a.Holders) == 0 {
				return false
			}
			for owner, seen := range a.Holders {
				if !validToken(owner) || seen <= 0 {
					return false
				}
			}
		} else if a.PID < 1 || a.Process == "" || a.Key != "" || len(a.Holders) > 0 {
			return false
		}
	}
	return true
}

func (s Store) update(fn func(*transaction) error) error {
	return s.Dir.WithLock(func() error {
		config, err := ReadConfig(s.Dir)
		if err != nil {
			return err
		}
		boot, err := s.boot()
		if err != nil {
			return fmt.Errorf("read system boot identity: %w", err)
		}
		sum := sha256.Sum256([]byte(boot))
		boot = hex.EncodeToString(sum[:12])
		raw, err := s.Dir.Read(stateFile, maxState)
		if err != nil {
			return err
		}
		var data ledger
		if raw == nil {
			data.Version = 1
			data.Boot = boot
		} else if !strictJSON(raw, &data) || !data.valid() {
			return errors.New("cannot read state.json, preserve it and see recovery in the README")
		}
		t := &transaction{ledger: &data, config: config, now: s.now().UnixMilli()}
		if data.Boot != boot {
			// A prior boot cannot own a live browser or process. Do not invent
			// durations for sessions whose end we missed.
			data.Boot = boot
			data.Sessions = nil
			data.Pending = nil
		}
		t.sweep(s.process)
		if err = fn(t); err != nil {
			return err
		}
		out, err := json.MarshalIndent(&data, "", "  ")
		if err != nil {
			return err
		}
		out = append(out, '\n')
		if len(out) > maxState {
			return errors.New("state size limit reached, see singleflight stats --clear")
		}
		if bytes.Equal(out, raw) {
			return nil
		}
		return s.Dir.Replace(stateFile, out)
	})
}

func (t *transaction) sweep(process func(int) (string, error)) {
	if t.FocusEnd != 0 && t.FocusEnd <= t.now {
		t.stopFocus(t.FocusEnd)
	}
	if !t.config.Privacy.Analytics {
		t.MeasuredFocus = false
	}
	t.Pending = slices.DeleteFunc(t.Pending, func(p pending) bool {
		return t.Disabled || !t.config.Behavior.Override || t.FocusEnd != 0 ||
			p.At > t.now || t.now-p.At > int64(t.config.Behavior.Delay+600)*1000
	})
	ttl := int64(t.config.Behavior.Idle) * 60000
	for i := len(t.Sessions) - 1; i >= 0; i-- {
		a := &t.Sessions[i]
		if !t.config.Privacy.Analytics {
			a.Measured = false
		}
		if !t.config.Enabled(a.App) || t.Disabled {
			t.end(i, t.now)
			continue
		}
		if a.App.Browser() {
			var last int64
			for h, seen := range a.Holders {
				if seen > t.now {
					seen = t.now
					a.Holders[h] = seen
				}
				last = max(last, seen)
				if t.now-seen >= ttl {
					delete(a.Holders, h)
				}
			}
			if len(a.Holders) == 0 {
				t.end(i, min(last+ttl, t.now))
			}
		} else if current, err := process(a.PID); err == nil && current != a.Process {
			t.end(i, t.now)
		}
	}
}

// Reap lets the optional exit observer finish accounting without looking
// for unrelated work or importing a process into an isolated profile.
func (s Store) Reap() error {
	return s.update(func(*transaction) error { return nil })
}

func (t *transaction) end(i int, at int64) {
	a := t.Sessions[i]
	t.Sessions = slices.Delete(t.Sessions, i, i+1)
	if !a.App.Browser() {
		t.Pending = slices.DeleteFunc(t.Pending, func(p pending) bool { return p.Owner == threadOwner+a.ID })
	}
	if a.Measured {
		t.record(Event{Kind: "end", At: at, Duration: max(0, at-a.Since), Target: a.App})
	}
}

func (t *transaction) stopFocus(at int64) {
	if t.MeasuredFocus {
		t.record(Event{Kind: "focus", At: at, Duration: max(0, at-t.FocusStart)})
	}
	t.FocusEnd = 0
	t.FocusStart = 0
	t.MeasuredFocus = false
}

func (s Store) Focus(d time.Duration) error {
	if d < 0 || d > 30*24*time.Hour {
		return errors.New("choose a focus duration up to 30 days")
	}
	return s.update(func(t *transaction) error {
		if d > 0 && t.Disabled {
			return errors.New("run singleflight enable first")
		}
		t.stopFocus(t.now)
		if d > 0 {
			t.FocusStart = t.now
			t.FocusEnd = t.now + d.Milliseconds()
			t.MeasuredFocus = t.config.Privacy.Analytics
			t.Pending = nil
		}
		return nil
	})
}

func (s Store) Disable(disable bool) error {
	return s.update(func(t *transaction) error {
		if disable {
			for len(t.Sessions) > 0 {
				t.end(len(t.Sessions)-1, t.now)
			}
			t.Pending = nil
			t.stopFocus(t.now)
		}
		t.Disabled = disable
		return nil
	})
}

func (s Store) Release(id string) error {
	return s.update(func(t *transaction) error {
		for i, a := range t.Sessions {
			if a.ID == id {
				// Remember the process before freeing its final slot. A later
				// discovery pass must respect a deliberate release.
				if a.PID != 0 && !a.App.Mac() && t.config.Behavior.Detect && s.running != nil {
					if _, err := s.releases(t.Boot, &a); err != nil {
						return err
					}
				}
				t.end(i, t.now)
				return nil
			}
		}
		return errors.New("unknown session, check singleflight status")
	})
}
