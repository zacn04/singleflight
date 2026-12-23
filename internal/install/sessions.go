package install

import (
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
	"singleflight/internal/coordinator"
	"singleflight/internal/local"
)

const sessionFile = "integrations.json"

//go:embed opencode.ts
var tuiPlugin string

type integration struct {
	Binary  string `json:"binary"`
	File    string `json:"file"`
	Digest  string `json:"sha256"`
	Created int    `json:"created_directories"`
}

type integrations map[coordinator.App]integration

func sessionPath(d local.Dir, app coordinator.App) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	switch app {
	case coordinator.Claude:
		return d.Path("claude-hooks.json"), nil
	case coordinator.OpenCode:
		base := os.Getenv("XDG_CONFIG_HOME")
		if base == "" {
			base = filepath.Join(home, ".config")
		}
		if filepath.IsAbs(base) {
			return filepath.Join(base, "opencode", "plugins", "singleflight", "tui.ts"), nil
		}
	case coordinator.Codex:
		base := os.Getenv("CODEX_HOME")
		if base == "" {
			base = filepath.Join(home, ".codex")
		}
		if filepath.IsAbs(base) {
			return filepath.Join(base, "hooks.json"), nil
		}
	}
	return "", errors.New("expected a supported tool and an absolute configuration directory")
}

func sessionContent(app coordinator.App, exe string) []byte {
	if app == coordinator.OpenCode {
		path, _ := json.Marshal(exe)
		return []byte(strings.Replace(tuiPlugin, "__SINGLEFLIGHT_BINARY__", string(path), 1))
	}
	handler := map[string]any{"type": "command", "timeout": 4}
	if app == coordinator.Claude {
		// Exec form. This file is passed only to the wrapped invocation.
		handler["command"] = exe
		handler["args"] = []string{"_hook", "claude"}
	} else {
		// Codex uses a shell and a user-scoped registration. Check the marker
		// before launching anything. No event values are interpolated.
		quoted := "'" + strings.ReplaceAll(exe, "'", "'\\''") + "'"
		handler["command"] = `if [ -n "$SINGLEFLIGHT_RUN" ]; then exec ` + quoted + ` _hook codex; fi`
	}
	group := []any{map[string]any{"hooks": []any{handler}}}
	hooks := map[string]any{"SessionStart": group, "UserPromptSubmit": group}
	if app == coordinator.Claude {
		hooks["UserPromptExpansion"] = group
	}
	b, _ := json.MarshalIndent(map[string]any{"hooks": hooks}, "", "  ")
	return append(b, '\n')
}

func readIntegrations(d local.Dir) (integrations, error) {
	b, err := d.Read(sessionFile, 65536)
	if err != nil {
		return nil, err
	}
	r := integrations{}
	if b != nil && (json.Unmarshal(b, &r) != nil || r == nil) {
		return nil, errors.New("invalid integrations.json, check the installed session hooks")
	}
	return r, nil
}

func saveIntegrations(d local.Dir, r integrations) error {
	if len(r) == 0 {
		if err := os.Remove(d.Path(sessionFile)); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	data, _ := json.MarshalIndent(r, "", "  ")
	return d.Replace(sessionFile, append(data, '\n'))
}

func checkIntegration(d local.Dir, app coordinator.App, i integration, removing bool) error {
	file, err := sessionPath(d, app)
	if err != nil || file != i.File {
		return fmt.Errorf("%s profile changed, use the original profile to remove its integration", app.Name())
	}
	b, err := local.Dir(filepath.Dir(file)).Read(filepath.Base(file), 65536)
	if err != nil {
		return err
	}
	if b == nil && removing {
		return nil
	}
	if b == nil || fmt.Sprintf("%x", sha256.Sum256(b)) != i.Digest {
		return fmt.Errorf("missing or changed integration, leaving %s untouched", file)
	}
	return nil
}

// SessionIntegration returns the verified file for this binary, or "" if
// the user hasn't enabled this adapter.
func SessionIntegration(d local.Dir, app coordinator.App, exe string) (string, error) {
	r, err := readIntegrations(d)
	if err != nil {
		return "", err
	}
	i, ok := r[app]
	if !ok {
		return "", nil
	}
	if err = checkIntegration(d, app, i, false); err != nil {
		return "", err
	}
	if !sameExecutable(exe, i.Binary) || fmt.Sprintf("%x", sha256.Sum256(sessionContent(app, i.Binary))) != i.Digest {
		return "", errors.New("integration version changed, disable and re-enable it")
	}
	return i.File, nil
}

// ConfigureSession never merges into, replaces or deletes a user's settings.
func ConfigureSession(d local.Dir, app coordinator.App, exe string, enable bool) error {
	file, err := sessionPath(d, app)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(exe) || strings.ContainsAny(exe, "\x00\r\n") || strings.Contains(exe, "$"+"{") {
		return errors.New("use a plain absolute executable path")
	}
	return d.WithLock(func() error {
		r, err := readIntegrations(d)
		if err != nil {
			return err
		}
		if _, ok := r[app]; ok {
			if enable {
				_, err = SessionIntegration(d, app, exe)
				return err
			}
			return removeIntegrations(d, app)
		}
		if !enable {
			return nil
		}
		parent := filepath.Dir(file)
		created, err := local.MakeDirs(parent)
		if err != nil {
			return err
		}
		st, err := os.Lstat(parent)
		if err != nil || !st.IsDir() || st.Mode()&0022 != 0 {
			return errors.New("expected a configuration directory without symlinks or shared write access")
		}
		body := sessionContent(app, exe)
		f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return fmt.Errorf("cannot create session integration without replacing a file: %w", err)
		}
		if _, err = f.Write(body); err == nil {
			err = f.Sync()
		}
		if e := f.Close(); err == nil {
			err = e
		}
		if err == nil {
			r[app] = integration{exe, file, fmt.Sprintf("%x", sha256.Sum256(body)), created}
			err = saveIntegrations(d, r)
		}
		if err != nil {
			_ = os.Remove(file)
		}
		return err
	})
}

// Called while holding the same lock as installation. Verify every file
// before removing any. A different profile cannot redirect a receipt.
func removeIntegrations(d local.Dir, only coordinator.App) error {
	r, err := readIntegrations(d)
	if err != nil || len(r) == 0 {
		return err
	}
	for app, i := range r {
		if only == "" || only == app {
			if err := checkIntegration(d, app, i, true); err != nil {
				return err
			}
		}
	}
	for app, i := range r {
		if only != "" && only != app {
			continue
		}
		file, _ := sessionPath(d, app)
		if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
			return err
		}
		dir := filepath.Dir(file)
		depth := map[coordinator.App]int{coordinator.OpenCode: 3, coordinator.Codex: 1}[app]
		for range min(depth, i.Created) {
			_ = unix.Rmdir(dir)
			dir = filepath.Dir(dir)
		}
		delete(r, app)
	}
	return saveIntegrations(d, r)
}
