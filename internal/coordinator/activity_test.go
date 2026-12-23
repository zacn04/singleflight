package coordinator

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestActivityIsAnIndependentOptIn(t *testing.T) {
	for _, cfg := range []string{"[privacy]\nactivity = true", "[privacy]\nanalytics = true", string(Example)} {
		r := setup(t, cfg)
		first := r.check(t, Request{App: Claude, PID: 41}, "allowed")
		r.check(t, chat(1, 1), "blocked")
		_, err := r.Ideas("park", "PRIVATE")
		require(t, err)
		require(t, r.Release(first.ID))
		report, err := r.Activity("", 40)
		require(t, err)
		if report.Detailed || len(report.Actions) > 0 || report.Total.Parked != 0 {
			t.Fatal(report)
		}
		if report.Enabled != (report.Total.Attempts == 1) {
			t.Fatal("inconsistent summaries", report)
		}
		raw, err := r.Dir.Read(stateFile, maxState)
		require(t, err)
		for _, subject := range []string{"PRIVATE", "chatgpt", "claude_code", `"action"`, `"active"`, `"target"`} {
			if bytes.Contains(raw, []byte(subject)) {
				t.Fatalf("%q in analytics history", subject)
			}
		}
	}
}

func TestActivityContextAndExportsContainOnlyMetadata(t *testing.T) {
	r := setup(t, "[behavior]\noverride_delay_seconds=0\n")
	_, err := r.Activity("on", 0)
	require(t, err)
	_, err = r.Ideas("park", "outside")
	require(t, err)
	first := r.check(t, Request{App: Claude, PID: 41}, "allowed")
	current := r.thread(t, Claude, first.Launch, "PRIVATE one", "allowed")
	r.thread(t, Claude, first.Launch, "PRIVATE two", "blocked")
	r.check(t, Request{App: OpenCode, PID: 42}, "blocked")
	q := chat(2, 1)
	q.Ticket = r.check(t, q, "blocked").Ticket
	r.check(t, chat(2, 1), "blocked")
	key := token(16)
	r.window(t, MacOpenCode, key, "create", "", "blocked")
	r.window(t, MacChatGPT, token(16), "acquire", "", "blocked")
	saved, err := r.Ideas("park", "PRIVATE idea https://example.invalid")
	require(t, err)
	if _, err = r.Ideas("park", ""); err == nil {
		t.Fatal("empty idea")
	}
	r.at = r.at.Add(time.Minute)
	added := r.check(t, q, "allowed")
	r.check(t, Request{App: Codex, PID: 43}, "blocked")
	report, err := r.Activity("", 0)
	require(t, err)
	if !report.Detailed || report.Total.Attempts != 6 || report.Total.Overrides != 1 ||
		report.Total.Parked != 1 || report.Total.Started != 2 || len(report.Actions) != 10 {
		t.Fatal(report)
	}
	if report.Actions[0].Active != "" || report.Actions[0].Count != 2 {
		t.Fatal("attributed multiple active apps to one", report.Actions)
	}
	want := []string{"launch", "override", "start", "park", "window", "new_chat", "chat", "launch", "chat", "start"}
	for i, a := range report.Actions {
		if a.Kind != want[i] || a.Label() == "" {
			t.Fatal(i, a)
		}
		if i >= 3 && i <= 8 && a.Active != "Claude Code" {
			t.Fatal("missing context", a)
		}
	}
	if report.Actions[3].Target != "" || report.Actions[5].Target != "OpenCode for Mac" ||
		report.Actions[6].Target != "ChatGPT" || report.Actions[7].Target != "OpenCode" {
		t.Fatal(report.Actions)
	}
	export, err := json.Marshal(report.Actions)
	require(t, err)
	var csvFile bytes.Buffer
	require(t, report.ActionCSV(&csvFile))
	rows, err := csv.NewReader(bytes.NewReader(csvFile.Bytes())).ReadAll()
	require(t, err)
	if len(rows) != 11 || rows[1][1] != "launch" || rows[1][2] != "Codex CLI" || rows[1][3] != "" || rows[1][4] != "2" {
		t.Fatal(rows)
	}
	for _, private := range []string{"PRIVATE", "outside", "https", q.Key, q.Owner, q.Ticket, key, current.ID, first.Launch, added.ID, saved[1].ID} {
		if strings.Contains(string(export)+csvFile.String(), private) {
			t.Fatal("private value in export")
		}
	}
	aggregate, err := r.Stats(false)
	require(t, err)
	if len(aggregate.Actions) > 0 || aggregate.Total != report.Total {
		t.Fatal("aggregate included personal activity", aggregate)
	}
	limit, err := r.Activity("", 2)
	require(t, err)
	if len(limit.Actions) != 2 || limit.Total != report.Total {
		t.Fatal("row limit changed counts", limit)
	}
	report, err = r.Activity("off", 0)
	require(t, err)
	if report.Enabled || report.Detailed || len(report.Actions) != 10 {
		t.Fatal("turning off lost history", report)
	}
	require(t, r.Release(current.ID))
	_, err = r.Ideas("park", "PRIVATE after off")
	require(t, err)
	report, err = r.Activity("summary", 0)
	require(t, err)
	if !report.Enabled || report.Detailed || len(report.Actions) != 10 {
		t.Fatal(report)
	}
	require(t, r.Release(added.ID))
	report, err = r.Activity("", 0)
	require(t, err)
	if report.Total.Ended != 0 {
		t.Fatal("backfilled a duration after consent was withdrawn")
	}
	report, err = r.Activity("clear", 0)
	require(t, err)
	if !report.Enabled || len(report.Actions) != 0 || len(report.Daily) != 0 {
		t.Fatal(report)
	}
	items, err := r.Ideas("list", "")
	require(t, err)
	if len(items) != 3 {
		t.Fatal("clearing history affected the parking lot")
	}
}

func TestActivityConfigEditsAreScopedAndReversible(t *testing.T) {
	for _, raw := range []string{string(Example), "", "[limits]\ntotal_sessions=9 # keep", "[ privacy ] # local\r\n analytics  = false  # keep\r\nactivity=false\r\n[applications]\r\ncodex=false\r\n"} {
		r := setup(t, "")
		r.configure(t, raw)
		old, err := Parse([]byte(raw))
		require(t, err)
		for _, mode := range []string{"on", "summary", "off", "on"} {
			_, err := r.Activity(mode, 40)
			require(t, err)
			data, err := r.Dir.Read("config.toml", 65536)
			require(t, err)
			if strings.Contains(raw, "# keep") && !strings.Contains(string(data), "# keep") {
				t.Fatal("lost comment", string(data))
			}
			c, err := Parse(data)
			require(t, err)
			old.Privacy.Analytics = mode != "off"
			old.Privacy.Activity = mode == "on"
			if c != old {
				t.Fatal("unrelated setting changed", c, old)
			}
			st, err := os.Stat(r.Dir.Path("config.toml"))
			require(t, err)
			if st.Mode().Perm() != 0600 {
				t.Fatal("config too open", st.Mode())
			}
		}
	}
	for _, raw := range []string{"'privacy'.analytics = true\n", "[privacy]\n\"analytics\"=false\n", "[privacy]\nunknown=true\n", "[broken"} {
		r := setup(t, raw)
		if _, err := r.Activity("on", 40); err == nil {
			t.Fatal("unsupported config edited", raw)
		}
		data, err := r.Dir.Read("config.toml", 65536)
		require(t, err)
		if string(data) != raw {
			t.Fatal("unsupported config was modified")
		}
	}
}
