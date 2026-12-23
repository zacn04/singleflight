package coordinator

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func (r *rig) thread(t *testing.T, app App, launch, id, want string) View {
	t.Helper()
	v, err := r.Thread(app, launch, id)
	if err != nil || v.State != want {
		t.Fatalf("want %s, got %+v, err=%v", want, v, err)
	}
	return v
}

func TestConversationBindingIsPrivateAndKeepsTheLaunchClock(t *testing.T) {
	for _, app := range []App{OpenCode, Claude, Codex} {
		t.Run(string(app), func(t *testing.T) {
			r := setup(t, "[privacy]\nanalytics = true")
			launch := r.check(t, Request{App: app, PID: 41}, "allowed")
			if launch.Launch == "" {
				t.Fatal("missing handoff")
			}
			r.at = r.at.Add(25 * time.Minute)
			a := r.thread(t, app, launch.Launch, "private-session-one", "allowed")
			b := r.thread(t, app, launch.Launch, "private-session-two", "blocked")
			c := r.thread(t, app, launch.Launch, "private-session-one", "allowed")
			if a.ID != c.ID || b.Wait != 60 || c.Sessions[0].Elapsed != 1500 || len(c.Sessions) != 1 {
				t.Fatal(a, b, c)
			}
			r.check(t, chat(1, 1), "blocked")
			v, e := r.Stats(false)
			require(t, e)
			if v.Total.Started != 1 || v.Total.Attempts != 2 {
				t.Fatal(v)
			}
			raw, e := os.ReadFile(r.Dir.Path("state.json"))
			require(t, e)
			public, e := json.Marshal(launch)
			require(t, e)
			for _, secret := range []string{"private-session", strings.Split(launch.Launch, ":")[2]} {
				if strings.Contains(string(raw)+string(public), secret) {
					t.Fatal("sensitive field escaped")
				}
			}
			// Successful explicit release leaves the process alone.
			require(t, r.Release(a.ID))
			r.thread(t, app, launch.Launch, "late-event", "released")
			if r.status(t).Available != 1 || r.processes[41] != "one" {
				t.Fatal("release affected work or reattached")
			}
		})
	}
}

func TestSimultaneousThreadEventsPromoteOnlyOnce(t *testing.T) {
	r := setup(t, "")
	launch := r.check(t, Request{App: Claude, PID: 41}, "allowed").Launch
	var wg sync.WaitGroup
	var wins atomic.Int32
	start := make(chan struct{})
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			v, err := r.Thread(Claude, launch, fmt.Sprint(i))
			if err != nil || (v.State != "allowed" && v.State != "blocked") {
				t.Error(v, err)
			} else if v.State == "allowed" {
				wins.Add(1)
			}
		}()
	}
	close(start)
	wg.Wait()
	if wins.Load() != 1 || len(r.status(t).Sessions) != 1 {
		t.Fatal(wins.Load())
	}
}

func TestDraftPromotionAndCategoryLimit(t *testing.T) {
	r := setup(t, "[limits]\ntotal_sessions=3\ncoding_agents=2")
	launch := r.check(t, Request{App: OpenCode, PID: 41}, "allowed").Launch
	a := r.thread(t, OpenCode, launch, "original", "allowed")
	draft := r.thread(t, OpenCode, launch, "", "allowed")
	if len(draft.Sessions) != 2 || a.ID != r.thread(t, OpenCode, launch, "original", "allowed").ID {
		t.Fatal("returning to a must not consume the blank draft")
	}
	r.at = r.at.Add(time.Minute)
	b := r.thread(t, OpenCode, launch, "second", "allowed")
	if b.ID == a.ID || len(b.Sessions) != 2 || b.Sessions[1].Elapsed != 60 {
		t.Fatal(b)
	}
	denied := r.thread(t, OpenCode, launch, "", "blocked")
	if denied.Reason != "category" {
		t.Fatal(denied)
	}
	r.check(t, chat(1, 1), "allowed")
	require(t, r.Release(a.ID))
	r.thread(t, OpenCode, launch, "second", "allowed")
	r.thread(t, OpenCode, launch, "third", "allowed")
	if len(r.status(t).Sessions) != 3 {
		t.Fatal("incorrect count")
	}
	delete(r.processes, 41)
	if left := r.status(t).Sessions; len(left) != 1 || !left[0].Browser {
		t.Fatal("crash left stale conversations", left)
	}
	r.thread(t, OpenCode, launch, "late", "released")
}

func TestThreadOverrideIsBoundDelayedAndSingleUse(t *testing.T) {
	r := setup(t, "[privacy]\nanalytics=true")
	launch := r.check(t, Request{App: Codex, PID: 41}, "allowed").Launch
	a := r.thread(t, Codex, launch, "first", "allowed")
	b := r.thread(t, Codex, launch, "second", "blocked")
	code := b.Ticket[:12]
	r.at = r.at.Add(59 * time.Second)
	if _, e := r.OverrideThread(code); e == nil {
		t.Fatal("early override")
	}
	r.at = r.at.Add(time.Second)
	if next := r.thread(t, Codex, launch, "second", "blocked"); next.Wait != 0 || next.Ticket != b.Ticket {
		t.Fatal("retry must not auto-admit", next)
	}
	v, e := r.OverrideThread(code)
	require(t, e)
	if len(v.Sessions) != 2 || !v.Sessions[1].Extra || v.Sessions[0].ID != a.ID || r.processes[41] != "one" {
		t.Fatal("override displaced work", v)
	}
	if _, e = r.OverrideThread(code); e == nil {
		t.Fatal("replayed code")
	}
	r.thread(t, Codex, launch, "second", "allowed")
	r.thread(t, Codex, launch, "first", "allowed")
	r.thread(t, Codex, launch, "third", "blocked")
	stats, e := r.Stats(false)
	require(t, e)
	if stats.Total.Started != 2 || stats.Total.Overrides != 1 || stats.Total.Attempts != 2 {
		t.Fatal(stats)
	}
}

func TestThreadOverridesCannotTransferOrSurviveFocusAndCrash(t *testing.T) {
	r := setup(t, "[behavior]\noverride_delay_seconds=0")
	launch := r.check(t, Request{App: OpenCode, PID: 41}, "allowed").Launch
	r.thread(t, OpenCode, launch, "a", "allowed")
	if _, e := r.Thread(Codex, launch, "child"); e == nil {
		t.Fatal("different harness used marker")
	}
	if _, e := r.Thread(ChatGPT, launch, "web"); e == nil {
		t.Fatal("browser used local handoff")
	}
	web := r.check(t, chat(2, 2), "blocked")
	cli := r.check(t, Request{App: Claude, PID: 42}, "blocked")
	for _, code := range []string{"", web.Ticket[:12], cli.Ticket[:12]} {
		if _, e := r.OverrideThread(code); e == nil {
			t.Fatal("accepted wrong kind of ticket")
		}
	}
	b := r.thread(t, OpenCode, launch, "", "blocked")
	require(t, r.Focus(time.Hour))
	if _, e := r.OverrideThread(b.Ticket[:12]); e == nil {
		t.Fatal("override in focus")
	}
	if v := r.thread(t, OpenCode, launch, "", "blocked"); v.Ticket != "" || v.Focus != 3600 {
		t.Fatal(v)
	}
	require(t, r.Focus(0))
	b = r.thread(t, OpenCode, launch, "", "blocked")
	r.processes[41] = "reused"
	if _, e := r.OverrideThread(b.Ticket[:12]); e == nil {
		t.Fatal("admitted against a dead process")
	}
	next := r.check(t, Request{App: OpenCode, PID: 41}, "allowed")
	r.thread(t, OpenCode, launch, "a", "released")
	r.thread(t, OpenCode, next.Launch, "new pid", "allowed")
	require(t, r.Disable(true))
	require(t, r.Disable(false))
	r.thread(t, OpenCode, next.Launch, "switched", "released")
}

func TestPromotingABlankRetiresTheDestinationTicket(t *testing.T) {
	r := setup(t, "[behavior]\noverride_delay_seconds=0")
	launch := r.check(t, Request{App: OpenCode, PID: 41}, "allowed").Launch
	r.thread(t, OpenCode, launch, "original", "allowed")
	switchTo := r.thread(t, OpenCode, launch, "next", "blocked")
	blank := r.thread(t, OpenCode, launch, "", "blocked")
	_, err := r.OverrideThread(blank.Ticket[:12])
	require(t, err)
	dest := r.thread(t, OpenCode, launch, "next", "allowed")
	require(t, r.Release(dest.ID))
	if _, err = r.OverrideThread(switchTo.Ticket[:12]); err == nil {
		t.Fatal("stale switch ticket revived an already admitted and released conversation")
	}
	if len(r.status(t).Sessions) != 1 {
		t.Fatal("override displaced the original")
	}
}
