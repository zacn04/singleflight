package coordinator

import (
	"errors"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"singleflight/internal/local"
)

func (r *rig) foreground(jobs ...local.Terminal) {
	r.running = func() ([]local.Terminal, error) {
		return slices.Clone(jobs), nil
	}
}

func TestAlreadyOpenBeforeFirstRequest(t *testing.T) {
	for _, request := range []Request{chat(4, 5), {App: OpenCode, PID: 43}} {
		r := setup(t, "[privacy]\nanalytics=true")
		// Two independent jobs were open before installation. Count both
		// without interpreting either as a deliberate override.
		r.foreground(local.Terminal{PID: 41, Group: 41, Stamp: "one", Tool: "claude"},
			local.Terminal{PID: 42, Group: 42, Stamp: "two", Tool: "codex"})
		v := r.check(t, request, "blocked")
		if v.Available != 0 || len(v.Sessions) != 2 || v.Sessions[0].Name != "Claude Code" || v.Sessions[1].Name != "Codex CLI" {
			t.Fatal(v)
		}
		r.at = r.at.Add(10 * time.Minute)
		if next := r.status(t); next.Sessions[0].ID != v.Sessions[0].ID || next.Sessions[0].Elapsed != 600 {
			t.Fatal(next)
		}
		report, err := r.Stats(false)
		require(t, err)
		if report.Total.Started != 2 || report.Total.Overrides != 0 || report.Total.Attempts != 1 {
			t.Fatal(report)
		}
		// Losing foreground or entering normal input mode isn't an exit.
		r.foreground()
		if len(r.status(t).Sessions) != 2 {
			t.Fatal("lost a live process")
		}
		delete(r.processes, 41)
		delete(r.processes, 42)
		r.check(t, request, "allowed")
	}
}

func TestDiscoveryAndAdmissionsShareLock(t *testing.T) {
	r := setup(t, "[limits]\ntotal_sessions=2\nbrowser_chats=2")
	r.foreground(local.Terminal{PID: 41, Group: 41, Stamp: "one", Tool: "opencode"})
	var wg sync.WaitGroup
	for i := 1; i <= 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := r.Acquire(chat(i, i)); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	v := r.status(t)
	if len(v.Sessions) != 2 || v.Sessions[0].Name != "OpenCode" || !v.Sessions[1].Browser {
		t.Fatal(v)
	}
}

func TestDiscoveryDeduplicatesLaunchersAndHonorsRelease(t *testing.T) {
	r := setup(t, "")
	// Wrapped npm launcher holds a claim. Only its child is native.
	a := r.check(t, Request{App: Codex, PID: 41}, "allowed")
	child := local.Terminal{PID: 42, Group: 41, Stamp: "two", Tool: "codex"}
	r.foreground(child)
	if v := r.status(t); len(v.Sessions) != 1 || v.Sessions[0].ID != a.ID {
		t.Fatal(v)
	}
	require(t, r.Release(a.ID))
	if len(r.status(t).Sessions) != 0 {
		t.Fatal("recounted a released wrapper")
	}
	r.bootID = "new-boot"
	leader := local.Terminal{PID: 41, Group: 41, Stamp: "one", Tool: "codex"}
	r.foreground(child, leader)
	v := r.status(t)
	if len(v.Sessions) != 1 {
		t.Fatal(v)
	}
	require(t, r.Release(v.Sessions[0].ID))
	for range 3 {
		if r.status(t).Available != 1 {
			t.Fatal("recounted a released process")
		}
	}
	// Released entries do not follow a PID to a different process.
	r.processes[41] = "new"
	leader.Stamp = "new"
	r.foreground(leader)
	after := r.status(t)
	if len(after.Sessions) != 1 || after.Sessions[0].ID == v.Sessions[0].ID {
		t.Fatal(after)
	}
	raw, err := os.ReadFile(r.Dir.Path(ReleasedFile))
	require(t, err)
	if strings.Contains(string(raw), "one") {
		t.Fatal("retained a dead release exception")
	}
}

func TestDiscoverySkipsStaleDisabledAndInaccessible(t *testing.T) {
	r := setup(t, "[applications]\ncodex=false")
	r.foreground(local.Terminal{PID: 41, Group: 41, Stamp: "one", Tool: "codex"},
		local.Terminal{PID: 42, Group: 42, Stamp: "stale", Tool: "opencode"},
		local.Terminal{PID: 43, Group: 43, Stamp: "three", Tool: "chatgpt"})
	if len(r.status(t).Sessions) != 0 {
		t.Fatal("counted stale or unsupported jobs")
	}
	r.running = func() ([]local.Terminal, error) { return nil, errors.New("restricted") }
	if r.status(t).Discovery != "unavailable" {
		t.Fatal("missing degraded status")
	}
	r.check(t, Request{App: OpenCode, PID: 43}, "allowed")
	r.check(t, chat(1, 1), "blocked")
	r.running = func() ([]local.Terminal, error) { t.Fatal("scanner ran while disabled"); return nil, nil }
	r.configure(t, "[behavior]\ndetect_running_agents=false")
	if r.status(t).Discovery != "off" {
		t.Fatal("ignored setting")
	}
	require(t, r.Disable(true))
	r.configure(t, "")
	if r.status(t).Discovery != "off" {
		t.Fatal("scanned while paused")
	}
}

func TestBrokenReleaseListCannotResurrectSessions(t *testing.T) {
	r := setup(t, "")
	require(t, r.Dir.WithLock(func() error { return r.Dir.Replace(ReleasedFile, []byte("damaged")) }))
	r.foreground(local.Terminal{PID: 41, Group: 41, Stamp: "one", Tool: "claude"})
	if v := r.status(t); len(v.Sessions) != 0 || !strings.Contains(v.Discovery, ReleasedFile) {
		t.Fatal(v)
	}
	r.check(t, chat(1, 1), "allowed")
	b, err := os.ReadFile(r.Dir.Path(ReleasedFile))
	require(t, err)
	if string(b) != "damaged" {
		t.Fatal("invalid data was overwritten")
	}
}

func TestReapOnlyChecksRegisteredSessions(t *testing.T) {
	r := setup(t, "[privacy]\nanalytics=true")
	r.check(t, Request{App: Claude, PID: 41}, "allowed")
	delete(r.processes, 41)
	r.running = func() ([]local.Terminal, error) {
		t.Fatal("exit observer searched for other sessions")
		return nil, nil
	}
	require(t, r.Reap())
	raw, err := os.ReadFile(r.Dir.Path(stateFile))
	require(t, err)
	var data ledger
	if !strictJSON(raw, &data) || len(data.Sessions) != 0 || len(data.Events) != 2 || data.Events[1].Kind != "end" {
		t.Fatal("observer missed exit")
	}
}
