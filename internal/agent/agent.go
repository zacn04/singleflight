// Package agent classifies only explicitly supported interactive tools.
package agent

import (
	_ "embed"
	"path/filepath"
	"slices"
	"strings"

	"singleflight/internal/coordinator"
)

//go:embed integration.zsh
var Shell string

func Identify(path string) coordinator.App {
	switch filepath.Base(path) {
	case "claude":
		return coordinator.Claude
	case "opencode", "opencode2":
		return coordinator.OpenCode
	case "codex":
		return coordinator.Codex
	}
	return ""
}

var utilities = map[coordinator.App]string{
	coordinator.Claude:   "auth accept-program auto-mode daemon doctor import install update upgrade mcp plugin plugins setup-token config gateway status version help list logs ps stop kill rm purge remote-control rc respawn self-hosted-agent-proxy self-hosted-runner ultrareview",
	coordinator.OpenCode: "run auth models mcp serve web acp upgrade update uninstall generate stats export import session debug db agent providers service github completion help plugin pair reload api machine",
	coordinator.Codex:    "exec e review login logout mcp mcp-server app-server exec-server completion sandbox debug apply a cloud features execpolicy app update archive unarchive delete help doctor plugin queue remote-control migrate-rollouts migrate-nfs-db",
}
var valueFlags = map[coordinator.App]string{
	coordinator.Claude:   "--model --agent --permission-mode --settings --effort --add-dir --plugin-dir --mcp-config --output-format --input-format --system-prompt --append-system-prompt",
	coordinator.OpenCode: "--model -m --session -s --agent --prompt -p --log-level --port --hostname --server",
	coordinator.Codex:    "--model -m --config -c --cd -C --image -i --sandbox -s --profile -p --ask-for-approval -a --add-dir --remote --enable --disable --local-provider",
}

func contains(words, word string) bool {
	return slices.Contains(strings.Fields(words), word)
}

// Interactive intentionally errs on the side of admission for unknown
// flags. Never serialize or log arguments, which may include prompts.
func Interactive(app coordinator.App, args []string) bool {
	seen := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		switch arg {
		case "-h", "--help", "-V", "-v", "--version":
			return false
		case "-p", "--print", "--background", "--bg", "--init-only":
			if app == coordinator.Claude {
				return false
			}
		case "--json":
			if app == coordinator.Claude && len(args) > 0 && args[0] == "agents" {
				return false
			}
		}
		if app == coordinator.Claude && strings.HasPrefix(arg, "--print=") {
			return false
		}
		if app == coordinator.OpenCode && (arg == "--completions" || strings.HasPrefix(arg, "--completions=")) {
			return false
		}
		if contains(valueFlags[app], arg) {
			i++
			continue
		}
		if !seen && !strings.HasPrefix(arg, "-") {
			if contains(utilities[app], arg) {
				return false
			}
			seen = true
		}
	}
	return true
}
