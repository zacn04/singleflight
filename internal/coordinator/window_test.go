package coordinator

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func (r *rig) window(t *testing.T, app App, key, op, ticket, state string) View {
	t.Helper()
	v, err := r.Window(app, 41, key, op, ticket)
	require(t, err)
	if v.State != state {
		t.Fatalf("want %s for %s, got %+v", state, op, v)
	}
	return v
}

func TestDesktopSharedLimitLifecycle(t *testing.T) {
	r := setup(t, "[behavior]\nidle_timeout_minutes=7\n[privacy]\nanalytics=true")
	a, b := token(16), token(16)
	first := r.window(t, MacOpenCode, a, "acquire", "", "allowed")
	if first.Idle != 420 || !first.Sessions[0].Desktop || first.Sessions[0].Browser || first.Available != 0 {
		t.Fatal(first)
	}
	for _, op := range []string{"renew", "acquire"} {
		v := r.window(t, MacOpenCode, a, op, "", "allowed")
		if v.ID != first.ID || len(v.Sessions) != 1 {
			t.Fatal("double charge", v)
		}
	}
	r.check(t, chat(1, 1), "blocked")
	r.check(t, Request{App: OpenCode, PID: 42}, "blocked")
	blocked := r.window(t, MacOpenCode, b, "create", "", "blocked")
	if blocked.Wait != 60 {
		t.Fatal(blocked)
	}
	for range 12 {
		v := r.window(t, MacOpenCode, b, "inspect", "", "ready")
		if v.Available != 0 || v.Ticket != "" {
			t.Fatal(v)
		}
	}
	r.window(t, MacOpenCode, b, "create", blocked.Ticket, "blocked")
	r.at = r.at.Add(time.Minute)
	r.window(t, MacClaude, b, "acquire", blocked.Ticket, "blocked")
	r.window(t, MacOpenCode, token(16), "acquire", blocked.Ticket, "blocked")
	v := r.window(t, MacOpenCode, b, "create", blocked.Ticket, "allowed")
	if len(v.Sessions) != 2 || v.Sessions[0].ID != first.ID || !v.Sessions[1].Extra {
		t.Fatal(v)
	}
	report, err := r.Stats(false)
	require(t, err)
	if report.Total.Attempts != 5 || report.Total.Overrides != 1 {
		t.Fatal(report)
	}
	r.window(t, MacOpenCode, b, "leave", "", "ok")
	r.window(t, MacOpenCode, b, "create", blocked.Ticket, "blocked")
	require(t, r.Release(first.ID))
	r.window(t, MacOpenCode, a, "renew", "", "released")
	if len(r.status(t).Sessions) != 0 {
		t.Fatal("a renewal undid a deliberate release")
	}
	r.window(t, MacChatGPT, a, "acquire", "", "allowed")
	r.processes[41] = "recycled"
	r.check(t, chat(1, 1), "allowed")
	raw, err := os.ReadFile(r.Dir.Path(stateFile))
	require(t, err)
	var l ledger
	require(t, json.Unmarshal(raw, &l))
	if len(l.Sessions) != 1 || l.Sessions[0].App != ChatGPT || strings.Contains(string(raw), "recycled") {
		t.Fatal("observer crash left an orphan or misidentified a PID")
	}
}

func TestDesktopCategoriesAndBoundary(t *testing.T) {
	r := setup(t, "[limits]\ntotal_sessions=4\n[applications]\nclaude_web=false")
	r.window(t, MacClaude, token(16), "acquire", "", "disabled")
	r.window(t, MacChatGPT, token(16), "acquire", "", "allowed")
	if r.check(t, chat(1, 1), "blocked").Reason != "category" {
		t.Fatal("desktop chat outside chat limit")
	}
	r.window(t, MacOpenCode, token(16), "acquire", "", "allowed")
	if r.check(t, Request{App: Codex, PID: 42}, "blocked").Reason != "category" {
		t.Fatal("OpenCode outside agent limit")
	}
	require(t, r.Focus(time.Hour))
	if r.window(t, MacOpenCode, token(16), "create", "", "blocked").Ticket != "" {
		t.Fatal("focus mode allowed a desktop override")
	}
	if _, err := r.Acquire(Request{App: MacOpenCode, PID: 41}); err == nil {
		t.Fatal("accepted desktop through generic acquisition")
	}
	for _, bad := range []struct {
		app             App
		key, op, ticket string
	}{
		{OpenCode, token(16), "acquire", ""}, {ChatGPT, token(16), "renew", ""}, {MacClaude, "title", "acquire", ""},
		{MacOpenCode, token(16), "run", ""}, {MacOpenCode, token(16), "renew", token(16)},
	} {
		if _, err := r.Window(bad.app, 41, bad.key, bad.op, bad.ticket); err == nil {
			t.Fatal("unsafe desktop request", bad)
		}
	}
	require(t, r.Disable(true))
	if len(r.status(t).Sessions) != 0 {
		t.Fatal("disable retained claims")
	}
	r.window(t, MacOpenCode, token(16), "acquire", "", "disabled")
}

func TestRaceBetweenDesktopTerminalAndBrowser(t *testing.T) {
	r := setup(t, "")
	start := make(chan struct{})
	answers := make(chan string, 3)
	send := func(v View, err error) {
		if err != nil {
			t.Error(err)
		}
		answers <- v.State
	}
	go func() { <-start; send(r.Window(MacOpenCode, 41, token(16), "acquire", "")) }()
	go func() { <-start; send(r.Acquire(Request{App: Claude, PID: 42})) }()
	go func() { <-start; send(r.Acquire(chat(1, 1))) }()
	close(start)
	counts := map[string]int{}
	for range 3 {
		counts[<-answers]++
	}
	if counts["allowed"] != 1 || counts["blocked"] != 2 || len(r.status(t).Sessions) != 1 {
		t.Fatal(counts)
	}
}
