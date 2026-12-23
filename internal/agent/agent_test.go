package agent

import (
	"strings"
	"testing"
)

func TestClassification(t *testing.T) {
	for _, cmd := range []string{"claude", "claude -c", "claude --resume session", "claude attach 123", "claude agents", "claude -- -p", "codex", "codex resume --last", "codex -p named", "codex fork 123", "codex --model review", "opencode", "opencode ./run", "opencode mini", "opencode attach http://localhost"} {
		args := strings.Fields(cmd)
		if !Interactive(Identify(args[0]), args[1:]) {
			t.Error("unexpected bypass", cmd)
		}
	}
	for _, cmd := range []string{"claude -p query", "claude --print query", "claude auth status", "claude agents --json", "claude daemon status", "claude ultrareview", "claude --bg --exec task", "codex doctor", "codex plugin list", "opencode pair", "opencode api", "claude mcp list", "codex exec", "codex e", "codex --model model exec", "codex review", "codex login", "codex completion zsh", "opencode run", "opencode serve", "opencode --help", "opencode models", "claude --version"} {
		args := strings.Fields(cmd)
		if Interactive(Identify(args[0]), args[1:]) {
			t.Error("unnecessary interception", cmd)
		}
	}
	if Identify("ssh") != "" || Identify("editor") != "" || Identify("/usr/local/bin/claude") != "claude_code" {
		t.Fatal("misidentified tool")
	}
}

func TestOpenCodeEntrypointsShareClassification(t *testing.T) {
	app := Identify("/opt/tools/opencode2")
	if app != Identify("opencode") || app.Name() != "OpenCode" {
		t.Fatalf("unexpected adapter %q", app)
	}
	for _, cmd := range []string{"", "mini", "--continue", "--session mock", "attach http://localhost", "--model example mini"} {
		if !Interactive(app, strings.Fields(cmd)) {
			t.Errorf("missed interactive launch %q", cmd)
		}
	}
	for _, cmd := range []string{"--version", "--help", "models", "auth login", "service", "serve", "web", "run test", "--model example run task", "api session list", "update", "machine list"} {
		if Interactive(app, strings.Fields(cmd)) {
			t.Errorf("intercepted utility or batch command %q", cmd)
		}
	}
	if Identify("opencode20") != "" {
		t.Error("matched an unrelated executable")
	}
}

func TestToolUtilitiesStayOutsideSessionPolicy(t *testing.T) {
	for _, cmd := range []string{"claude --init-only", "claude accept-program", "claude import codex", "opencode --completions zsh", "codex exec-server", "codex migrate-rollouts", "codex migrate-nfs-db"} {
		args := strings.Fields(cmd)
		if Interactive(Identify(args[0]), args[1:]) {
			t.Errorf("intercepted utility %q", cmd)
		}
	}
	if !Interactive(Identify("opencode"), []string{"-p", "run"}) {
		t.Error("mistook an initial prompt for the batch command")
	}
}
