package coordinator

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"singleflight/internal/local"
)

type rig struct {
	Store
	at        time.Time
	bootID    string
	processes map[int]string
}

func setup(t *testing.T, cfg string) *rig {
	t.Helper()
	dir := local.Dir(filepath.Join(t.TempDir(), "private"))
	r := &rig{New(dir), time.Date(2026, 12, 20, 23, 59, 0, 0, time.UTC), "boot-a", map[int]string{41: "one", 42: "two", 43: "three"}}
	r.now = func() time.Time { return r.at }
	r.boot = func() (string, error) { return r.bootID, nil }
	r.running = nil // never discover the developer's actual terminals in unit tests
	r.process = func(pid int) (string, error) { return r.processes[pid], nil }
	if cfg != "" {
		r.configure(t, cfg)
	}
	return r
}

func (r *rig) configure(t *testing.T, cfg string) {
	t.Helper()
	err := r.Dir.WithLock(func() error { return r.Dir.Replace("config.toml", []byte(cfg)) })
	if err != nil {
		t.Fatal(err)
	}
}

func (r *rig) check(t *testing.T, q Request, state string) View {
	t.Helper()
	v, err := r.Acquire(q)
	if err != nil || v.State != state {
		t.Fatalf("want %s, got %+v, err=%v", state, v, err)
	}
	return v
}

func (r *rig) status(t *testing.T) View {
	t.Helper()
	v, err := r.Status()
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func chat(owner, thread int) Request {
	kind := "c"
	if thread == 0 {
		kind = "d"
	}
	return Request{App: ChatGPT, Owner: fmt.Sprintf("%032x", owner), Key: fmt.Sprintf("%s%032x", kind, thread)}
}

func require(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestCompetingAcquisitionsShareOneLock(t *testing.T) {
	r := setup(t, "")
	var allowed, blocked atomic.Int32
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := 1; i <= 32; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			<-start
			q := chat(i, i)
			if i == 1 {
				q = Request{App: Claude, PID: 41}
			}
			v, err := r.Acquire(q)
			if err != nil {
				t.Error(err)
				return
			}
			switch v.State {
			case "allowed":
				allowed.Add(1)
			case "blocked":
				blocked.Add(1)
			default:
				t.Error(v.State)
			}
		}(i)
	}
	close(start)
	wg.Wait()
	if allowed.Load() != 1 || blocked.Load() != 31 || len(r.status(t).Sessions) != 1 {
		t.Fatal(allowed.Load(), blocked.Load())
	}
}

func TestProcessLifetimeAndRestart(t *testing.T) {
	r := setup(t, "")
	before := r.check(t, Request{App: Claude, PID: 41}, "allowed")
	r.at = r.at.Add(24 * time.Hour)
	r.check(t, chat(1, 1), "blocked")
	if after := r.status(t); after.Sessions[0].ID != before.ID || after.Sessions[0].Elapsed != 86400 {
		t.Fatal(after)
	}
	r.processes[41] = "reused"
	r.check(t, chat(2, 2), "allowed")
	r.bootID = "boot-b"
	r.check(t, Request{App: Codex, PID: 42}, "allowed")
	delete(r.processes, 42)
	if r.status(t).Available != 1 {
		t.Fatal("dead PID retained")
	}
	r.check(t, Request{App: OpenCode, PID: 43}, "allowed")
	r.process = func(int) (string, error) { return "", errors.New("restricted process metadata") }
	if r.status(t).Available != 0 {
		t.Fatal("uncertainty must not evict a live process")
	}
	r.bootID = "boot-c"
	if r.status(t).Available != 1 {
		t.Fatal("old boot still active")
	}
}

func TestDraftToConversationAndCopies(t *testing.T) {
	r := setup(t, "")
	draft := chat(1, 0)
	v := r.check(t, draft, "allowed")
	r.at = r.at.Add(15 * time.Minute)
	r.check(t, chat(2, 0), "blocked")
	other := chat(2, 8)
	other.From = draft.Key
	r.check(t, other, "blocked")
	next := chat(1, 7)
	next.From = draft.Key
	after := r.check(t, next, "allowed")
	if v.ID != after.ID || after.Sessions[0].Elapsed != 900 {
		t.Fatal(after)
	}
	next.From = ""
	if r.check(t, next, "allowed").ID != v.ID {
		t.Fatal("refresh replaced a session")
	}
	r.check(t, chat(1, 9), "blocked")
	r.check(t, draft, "blocked")
	if r.check(t, chat(2, 7), "allowed").ID != v.ID {
		t.Fatal("same conversation counted twice")
	}
	require(t, r.Leave(draft.Owner, ""))
	r.check(t, Request{App: Codex, PID: 42}, "blocked")
	require(t, r.Leave(other.Owner, ""))
	r.check(t, Request{App: Codex, PID: 42}, "allowed")
}

func TestIdleExpiryAndRelease(t *testing.T) {
	r := setup(t, "[behavior]\nidle_timeout_minutes=2\n")
	a := chat(1, 1)
	b := chat(2, 1)
	r.check(t, a, "allowed")
	r.at = r.at.Add(90 * time.Second)
	v := r.check(t, b, "allowed")
	r.at = r.at.Add(time.Minute)
	a.Renew = true
	r.check(t, a, "released")
	b.Renew = true
	if r.check(t, b, "allowed").ID != v.ID {
		t.Fatal("holder expired too early")
	}
	require(t, r.Release(v.ID))
	r.check(t, b, "released")
	r.check(t, chat(2, 2), "allowed")
	r.at = r.at.Add(3 * time.Hour)
	r.check(t, Request{App: Codex, PID: 42}, "allowed")
}

func TestTicketBoundTimedAndSingleUse(t *testing.T) {
	r := setup(t, "")
	first := r.check(t, Request{App: Claude, PID: 41}, "allowed")
	q := chat(2, 4)
	blocked := r.check(t, q, "blocked")
	if blocked.Wait != 60 || blocked.Ticket == "" {
		t.Fatal(blocked)
	}
	q.Ticket = blocked.Ticket
	r.at = r.at.Add(59999 * time.Millisecond)
	if r.check(t, q, "blocked").Wait != 1 {
		t.Fatal("delay rounded down")
	}
	r.at = r.at.Add(time.Millisecond)
	r.check(t, chat(2, 4), "blocked") // A retry never opts in.
	for _, other := range []Request{chat(2, 5), chat(3, 4), {App: OpenCode, PID: 42}} {
		other.Ticket = blocked.Ticket
		r.check(t, other, "blocked")
	}
	result := r.check(t, q, "allowed")
	if len(result.Sessions) != 2 || result.Sessions[0].ID != first.ID || !result.Sessions[1].Extra {
		t.Fatal(result)
	}
	require(t, r.Leave(q.Owner, ""))
	r.check(t, q, "blocked")
	if len(r.status(t).Sessions) != 1 {
		t.Fatal("replay or eviction")
	}
}

func TestFocusAndClassCaps(t *testing.T) {
	r := setup(t, "[limits]\ntotal_sessions=3\nbrowser_chats=2")
	r.check(t, Request{App: Claude, PID: 41}, "allowed")
	denial := r.check(t, Request{App: Codex, PID: 42}, "blocked")
	if denial.Reason != "category" || denial.Available != 0 {
		t.Fatal(denial)
	}
	r.check(t, chat(1, 1), "allowed")
	require(t, r.Focus(time.Hour))
	if v := r.check(t, chat(2, 2), "blocked"); v.Ticket != "" || len(v.Sessions) != 2 || v.Focus != 3600 {
		t.Fatal(v)
	}
	r.check(t, chat(1, 1), "allowed")
	q := Request{App: Codex, PID: 42, Ticket: denial.Ticket}
	r.at = r.at.Add(time.Minute)
	r.check(t, q, "blocked")
	r.at = r.at.Add(59 * time.Minute)
	if r.status(t).Focus != 0 {
		t.Fatal("focus did not expire")
	}
	r.check(t, chat(2, 2), "allowed")
	r.check(t, chat(3, 3), "allowed")
	r.check(t, chat(4, 4), "blocked")
}

func TestDisabledApplicationsAndOverrides(t *testing.T) {
	r := setup(t, "[behavior]\nallow_override=false\n[applications]\nchatgpt=false\ncodex=false")
	r.check(t, chat(1, 1), "disabled")
	r.check(t, Request{App: Codex, PID: 42}, "disabled")
	r.check(t, Request{App: Claude, PID: 41}, "allowed")
	if v := r.check(t, Request{App: OpenCode, PID: 43}, "blocked"); v.Ticket != "" {
		t.Fatal(v)
	}
	require(t, r.Disable(true))
	r.check(t, Request{App: OpenCode, PID: 43}, "disabled")
	require(t, r.Disable(false))
	if len(r.status(t).Sessions) != 0 {
		t.Fatal("disable retained claims")
	}
}

func TestAnalyticsOffByDefaultAndNoBackfill(t *testing.T) {
	r := setup(t, "")
	v := r.check(t, chat(1, 1), "allowed")
	r.check(t, chat(2, 2), "blocked")
	r.configure(t, "[privacy]\nanalytics=true")
	require(t, r.Release(v.ID))
	result, err := r.Stats(false)
	require(t, err)
	if result.Total.Started != 0 || result.Total.Ended != 0 || result.Total.Attempts != 0 {
		t.Fatal(result)
	}
}

func TestAnalyticsUTCIntervalsAndClear(t *testing.T) {
	r := setup(t, "[privacy]\nanalytics=true")
	require(t, r.Focus(2*time.Minute))
	r.at = r.at.Add(90 * time.Second)
	result, err := r.Stats(false)
	require(t, err)
	if len(result.Daily) != 2 || len(result.Weekly) != 2 || result.Daily[0].Focus != 60000 || result.Daily[1].Focus != 30000 {
		t.Fatal(result)
	}
	r.at = r.at.Add(time.Minute)
	first := r.check(t, Request{App: Claude, PID: 41}, "allowed")
	q := chat(1, 7)
	q.Ticket = r.check(t, q, "blocked").Ticket
	r.at = r.at.Add(time.Minute)
	second := r.check(t, q, "allowed")
	require(t, r.Release(second.ID))
	r.at = r.at.Add(9 * time.Minute)
	require(t, r.Release(first.ID))
	result, err = r.Stats(false)
	require(t, err)
	b := result.Total
	if b.Attempts != 1 || b.Overrides != 1 || b.Started != 2 || b.Ended != 2 || b.Peak != 2 || b.Duration != 600000 || b.Focus != 120000 || b.Short != 1 || b.Medium != 1 {
		t.Fatal(b)
	}
	var csvData bytes.Buffer
	require(t, result.CSV(&csvData))
	rows, err := csv.NewReader(&csvData).ReadAll()
	require(t, err)
	if len(rows) != 6 {
		t.Fatal(rows)
	}
	result, err = r.Stats(true)
	require(t, err)
	if result.Total.Started != 0 || len(result.Daily) != 0 {
		t.Fatal(result)
	}
}

func TestStrictConfigAndMalformedState(t *testing.T) {
	c, err := Parse([]byte("[limits]\ntotal_sessions=3"))
	require(t, err)
	if !c.Enabled(ChatGPT) || !c.Enabled(Claude) || c.Limits.Total != 3 || c.Limits.Agents != 1 || !c.Behavior.Override {
		t.Fatal(c)
	}
	var buf bytes.Buffer
	require(t, c.Write(&buf))
	roundtrip, err := Parse(buf.Bytes())
	require(t, err)
	if roundtrip != c {
		t.Fatal("config did not round-trip")
	}
	for _, raw := range []string{
		"[limits]\ntotal_sessions=0", "[limits]\ntotal_sessions=101", "[limits]\ntotal_session=1",
		"[behavior]\nidle_timeout_minutes=0", "[behavior]\noverride_delay_seconds=-1",
		"[privacy]\nstore_prompts=true", "[privacy]\nstore_conversation_titles=true",
		"[limits]\ntotal_sessions='one'", "[applications]\nunknown=true",
	} {
		if _, err = Parse([]byte(raw)); err == nil {
			t.Errorf("accepted %q", raw)
		}
	}
	r := setup(t, "")
	r.status(t)
	file := r.Dir.Path("state.json")
	require(t, os.WriteFile(file, []byte("{truncated"), 0600))
	if _, err = r.Status(); err == nil {
		t.Fatal("accepted truncated state")
	}
	raw, err := os.ReadFile(file)
	require(t, err)
	if string(raw) != "{truncated" {
		t.Fatal("clobbered damaged data")
	}
	if _, err = r.Ideas("park", "Check the assumptions"); err != nil {
		t.Fatal("idea capture should work during recovery", err)
	}
}

func TestOpaqueOnlyAndIdeas(t *testing.T) {
	r := setup(t, "")
	for _, bad := range []Request{
		{App: App("raw-tool"), PID: 1}, {App: Claude, Key: "oops", PID: 1},
		{App: ClaudeWeb, Owner: token(16), Key: "https://claude.ai/chat/private"},
		{App: Gemini, Owner: "secret", Key: chat(1, 1).Key},
		{App: ChatGPT, Owner: token(16), Key: chat(1, 1).Key, From: chat(1, 2).Key},
	} {
		if _, err := r.Acquire(bad); err == nil {
			t.Fatal("accepted raw data")
		}
	}
	for _, bad := range []string{"", "a\nb", "a\x1b[31m", "a\u202eb", strings.Repeat("a", 2049)} {
		if _, err := r.Ideas("park", bad); err == nil {
			t.Fatal("accepted unsafe idea")
		}
	}
	items, err := r.Ideas("park", "Check π bounds")
	require(t, err)
	raw, err := os.ReadFile(r.Dir.Path(ideasFile))
	require(t, err)
	if !json.Valid(raw) || !bytes.Contains(raw, []byte(items[0].Text)) {
		t.Fatal("unreadable ideas")
	}
}

func TestUserEditedIdeasAreNotSilentlyOverwritten(t *testing.T) {
	r := setup(t, "")
	_, err := r.Ideas("park", "a < b && b < c")
	require(t, err)
	p := r.Dir.Path(ideasFile)
	text, err := os.ReadFile(p)
	require(t, err)
	if !bytes.Contains(text, []byte("a < b && b < c")) {
		t.Fatal("human-readable text was escaped")
	}
	for _, raw := range []string{`[{"id":"1","text":"a","extra":"custom"}]`, `[{"id":"1","text":"a"},{"id":"1","text":"b"}]`, "not JSON", "null"} {
		require(t, os.WriteFile(p, []byte(raw), 0600))
		if _, err = r.Ideas("park", "new"); err == nil {
			t.Fatal("accepted ambiguous idea data")
		}
		got, err := os.ReadFile(p)
		require(t, err)
		if string(got) != raw {
			t.Fatal("modified damaged list")
		}
	}
}
