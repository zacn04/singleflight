package local

import (
	"os"
	"path/filepath"
	"testing"
)

func TestTerminalNames(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for name, want := range map[string]string{
		"claude": "claude", "opencode": "opencode", "opencode2": "opencode", "opencode.exe": "opencode",
		"codex": "codex", "codex-aarch64-ap": "codex", "codex-x86_64-un": "codex",
		"codex-helper": "", "opencode20": "", "node": "", "bun": "", "ssh": "", "vim": "", "2.3.4": "",
	} {
		if got := terminalTool(name); got != want {
			t.Errorf("%q identified as %q, want %q", name, got, want)
		}
	}
}

func TestVersionedClaudeRequiresMatchingInstalledExecutable(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".local", "share", "claude", "versions", "2.3.4")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if terminalTool("2.3.4") != "" {
		t.Fatal("matched a non-executable")
	}
	if err := os.Chmod(path, 0700); err != nil {
		t.Fatal(err)
	}
	if terminalTool("2.3.4") != "claude" || terminalTool("2.3.40") != "" {
		t.Fatal("incorrect version match")
	}
}
