package install

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"singleflight/internal/coordinator"
)

var tools = []coordinator.App{coordinator.Claude, coordinator.OpenCode, coordinator.Codex}

func TestSessionInstallIsOptInAndReversible(t *testing.T) {
	d := fakeHome(t)
	t.Setenv("CODEX_HOME", "")
	exe := filepath.Join(t.TempDir(), "singleflight's test binary")
	for _, app := range tools {
		if path, e := SessionIntegration(d, app, exe); e != nil || path != "" {
			t.Fatal(path, e)
		}
		for range 2 {
			if err := ConfigureSession(d, app, exe, true); err != nil {
				t.Fatal(err)
			}
		}
		path, err := SessionIntegration(d, app, exe)
		if err != nil || path == "" {
			t.Fatal(path, err)
		}
		fi, err := os.Stat(path)
		if err != nil || fi.Mode().Perm() != 0600 {
			t.Fatal(fi, err)
		}
		body, e := os.ReadFile(path)
		if e != nil {
			t.Fatal(e)
		}
		if app == coordinator.OpenCode {
			if !strings.Contains(string(body), "SINGLEFLIGHT_RUN") || strings.Contains(string(body), "__SINGLEFLIGHT_BINARY__") || strings.Contains(string(body), "ctx.client.") {
				t.Fatal("incorrect OpenCode plugin")
			}
		} else if !json.Valid(body) || !strings.Contains(string(body), "UserPromptSubmit") || !strings.Contains(string(body), "SessionStart") {
			t.Fatal("incorrect hooks")
		}
		if _, err = SessionIntegration(d, app, exe+".other"); err == nil {
			t.Fatal("accepted a different binary")
		}
	}
	if err := ConfigureSession(d, coordinator.OpenCode, exe, false); err != nil {
		t.Fatal(err)
	}
	if path, err := SessionIntegration(d, coordinator.OpenCode, exe); err != nil || path != "" {
		t.Fatal(path, err)
	}
	if err := Uninstall(d, true); err != nil {
		t.Fatal(err)
	}
	left, err := os.ReadDir(os.Getenv("HOME"))
	if err != nil || len(left) != 0 {
		t.Fatal("fixture home not restored", left, err)
	}
}

func TestExistingOrEditedToolFilesAreNeverReplaced(t *testing.T) {
	for _, app := range tools {
		t.Run(string(app), func(t *testing.T) {
			d := fakeHome(t)
			t.Setenv("CODEX_HOME", "")
			exe := filepath.Join(t.TempDir(), "singleflight")
			file, _ := sessionPath(d, app)
			if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
				t.Fatal(err)
			}
			foreign := []byte("my own file\n")
			if err := os.WriteFile(file, foreign, 0600); err != nil {
				t.Fatal(err)
			}
			if ConfigureSession(d, app, exe, true) == nil {
				t.Fatal("registered over user file")
			}
			if data, e := os.ReadFile(file); e != nil || string(data) != string(foreign) {
				t.Fatal(e)
			}
			if e := os.Remove(file); e != nil {
				t.Fatal(e)
			}
			if e := ConfigureSession(d, app, exe, true); e != nil {
				t.Fatal(e)
			}
			if e := os.WriteFile(file, foreign, 0600); e != nil {
				t.Fatal(e)
			}
			if _, e := SessionIntegration(d, app, exe); e == nil {
				t.Fatal("trusted an edited file")
			}
			if ConfigureSession(d, app, exe, false) == nil || Uninstall(d, true) == nil {
				t.Fatal("removed user edits")
			}
			if body, e := os.ReadFile(file); e != nil || string(body) != string(foreign) {
				t.Fatal(e)
			}
		})
	}
}

func TestProfileChangeCannotRedirectHookUninstall(t *testing.T) {
	d := fakeHome(t)
	first, second := t.TempDir(), t.TempDir()
	t.Setenv("CODEX_HOME", first)
	exe := "/usr/local/bin/singleflight"
	if err := ConfigureSession(d, coordinator.Codex, exe, true); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_HOME", second)
	if err := Uninstall(d, true); err == nil {
		t.Fatal("lost receipt on changed profile")
	}
	if _, e := os.Stat(filepath.Join(first, "hooks.json")); e != nil {
		t.Fatal(e)
	}
	t.Setenv("CODEX_HOME", first)
	if err := Uninstall(d, true); err != nil {
		t.Fatal(err)
	}
}
