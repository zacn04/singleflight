package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"singleflight/internal/coordinator"
)

func TestInterventionFitsANarrowTerminal(t *testing.T) {
	var buf bytes.Buffer
	v := coordinator.View{Sessions: []coordinator.Item{{ID: "private-id", Name: "Claude Code", Elapsed: 1453}}, Total: 1, Wait: 60, Ticket: "private-ticket"}
	renderIntervention(&buf, v, coordinator.OpenCode)
	for _, text := range []string{"You already have something in flight.", "Claude Code", "24m 13s", "0/1", "Predict the result.", "OpenCode"} {
		if !strings.Contains(buf.String(), text) {
			t.Error("missing", text)
		}
	}
	for _, line := range strings.Split(buf.String(), "\n") {
		if len([]rune(line)) > 72 || strings.Contains(line, "private-") || strings.Contains(line, "\x1b") {
			t.Error("unexpected output", line)
		}
	}
}

func TestUsageErrorsAreSideEffectFree(t *testing.T) {
	d := filepath.Join(t.TempDir(), "state")
	t.Setenv("SINGLEFLIGHT_HOME", d)
	for _, args := range [][]string{
		{"init", "--browser", "other"}, {"run", "--", "ssh"}, {"run", "codex"}, {"status", "--wat"},
		{"ideas", "delete"}, {"focus", "0m"}, {"disable", "extra"}, {"uninstall", "--all"},
		{"stats", "--clear", "--json"}, {"release"}, {"config", "set"}, {"shell", "bash"},
	} {
		if code, err := dispatch(args); code == 0 || err == nil {
			t.Fatal("invalid command accepted", args)
		}
	}
	if _, err := os.Stat(d); !os.IsNotExist(err) {
		t.Fatal("invalid command created files")
	}
}

func TestDuration(t *testing.T) {
	for seconds, want := range map[int64]string{0: "0s", 59: "59s", 60: "1m 00s", 3599: "59m 59s", 3600: "1h 00m", 86400: "24h 00m"} {
		if got := duration(seconds); got != want {
			t.Fatalf("want %s, got %s", want, got)
		}
	}
}
