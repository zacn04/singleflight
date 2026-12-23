// Package install manages user-scoped native host manifests. It never edits
// a shell startup file, browser preference, or managed configuration.
package install

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"golang.org/x/sys/unix"

	"singleflight/internal/coordinator"
	"singleflight/internal/local"
	"singleflight/internal/native"
)

const receiptFile = "hosts.json"

type receipt struct {
	Binary  string `json:"binary"`
	Created int    `json:"created_directories"`
}

type receipts map[string]receipt

// A symlink on PATH can name the same installed executable as the native
// manifest. Keep the original verified path in the receipt in that case.
func sameExecutable(a, b string) bool {
	if a == b {
		return true
	}
	left, e1 := os.Stat(a)
	right, e2 := os.Stat(b)
	return e1 == nil && e2 == nil && left.Mode().IsRegular() && os.SameFile(left, right)
}

func Path(browser string) (string, error) {
	h, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	var dir string
	if runtime.GOOS == "darwin" {
		dir = map[string]string{"chrome": "Google/Chrome", "chromium": "Chromium", "chrome-for-testing": "Google/ChromeForTesting"}[browser]
		h = filepath.Join(h, "Library", "Application Support")
	} else {
		dir = map[string]string{"chrome": "google-chrome", "chromium": "chromium", "chrome-for-testing": "google-chrome-for-testing"}[browser]
		if x := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(x) {
			h = x
		} else {
			h = filepath.Join(h, ".config")
		}
	}
	if dir == "" {
		return "", errors.New("choose chrome, chromium or chrome-for-testing")
	}
	return filepath.Join(h, dir, "NativeMessagingHosts", native.Name+".json"), nil
}

func manifest(exe string) []byte {
	b, _ := json.MarshalIndent(map[string]any{
		"name": native.Name, "description": "singleflight local session coordinator",
		"path": exe, "type": "stdio", "allowed_origins": []string{native.Origin},
	}, "", "  ")
	return append(b, '\n')
}

func load(d local.Dir) (receipts, error) {
	raw, err := d.Read(receiptFile, 65536)
	if err != nil {
		return nil, err
	}
	r := receipts{}
	if raw != nil && (json.Unmarshal(raw, &r) != nil || r == nil) {
		return nil, errors.New("invalid hosts.json, preserve it and check browser installation")
	}
	return r, nil
}

func Init(d local.Dir, browser, exe string) error {
	if browser != "" {
		if _, err := Path(browser); err != nil {
			return err
		}
		if !filepath.IsAbs(exe) {
			return errors.New("expected an absolute executable path")
		}
	}
	return d.WithLock(func() error {
		raw, err := d.Read("config.toml", 65536)
		if err != nil {
			return err
		}
		if raw == nil {
			if err = d.Replace("config.toml", coordinator.Example); err != nil {
				return err
			}
		}
		if _, err = coordinator.Parse(raw); err != nil {
			return err
		}
		if browser == "" {
			return nil
		}
		file, _ := Path(browser)
		r, err := load(d)
		if err != nil {
			return err
		}
		if registered, ok := r[browser]; ok {
			if !sameExecutable(registered.Binary, exe) {
				return errors.New("binary path changed, uninstall the previous registration first")
			}
			if err = verify(file, registered); !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		parent := filepath.Dir(file)
		created, err := local.MakeDirs(parent)
		if err != nil {
			return err
		}
		st, err := os.Lstat(parent)
		if err != nil || !st.IsDir() {
			return errors.New("expected a native host directory, no symlinks")
		}
		// Exclusive creation protects an existing user or organization manifest.
		f, err := os.OpenFile(file, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if err != nil {
			return fmt.Errorf("refusing to replace a native host registration: %w", err)
		}
		if _, err = f.Write(manifest(exe)); err == nil {
			err = f.Sync()
		}
		if e := f.Close(); err == nil {
			err = e
		}
		if err == nil {
			r[browser] = receipt{exe, max(created, r[browser].Created)}
			data, _ := json.MarshalIndent(r, "", "  ")
			err = d.Replace(receiptFile, append(data, '\n'))
		}
		if err != nil {
			os.Remove(file)
		}
		return err
	})
}

func verify(path string, r receipt) error {
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	expected := manifest(r.Binary)
	if st.Mode().IsRegular() && st.Size() == int64(len(expected)) {
		data, e := os.ReadFile(path)
		if e == nil && bytes.Equal(data, expected) {
			return nil
		}
	}
	return fmt.Errorf("registration changed, leaving %s untouched", path)
}

func Inspect(d local.Dir, exe string) ([]string, error) {
	var lines []string
	err := d.WithLock(func() error {
		r, err := load(d)
		if err != nil {
			return err
		}
		for browser, entry := range r {
			file, err := Path(browser)
			if err != nil {
				return err
			}
			if err = verify(file, entry); err != nil {
				return err
			}
			if !sameExecutable(entry.Binary, exe) {
				return errors.New("native host points to a different singleflight binary")
			}
			lines = append(lines, file)
		}
		return nil
	})
	return lines, err
}

// Uninstall removes only registrations we created and can still verify.
// Purge has a fixed allowlist, even for a caller-supplied data directory.
func Uninstall(d local.Dir, purge bool) error {
	if _, err := os.Lstat(string(d)); os.IsNotExist(err) {
		return nil
	}
	return d.WithLock(func() error {
		if purge && !d.Standard() {
			marker, e := d.Read(local.CustomMarker, 16)
			if e != nil || string(marker) != "1\n" {
				return errors.New("unrecognized custom directory, leaving files untouched. Inspect SINGLEFLIGHT_HOME before deleting anything")
			}
		}
		r, err := load(d)
		if err != nil {
			return err
		}
		for browser, entry := range r {
			file, err := Path(browser)
			if err != nil {
				return err
			}
			if err = verify(file, entry); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		if err = removeIntegrations(d, ""); err != nil {
			return err
		}
		var directories []string
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		for browser, entry := range r {
			file, _ := Path(browser)
			if err = os.Remove(file); err != nil && !os.IsNotExist(err) {
				return err
			}
			// Only derive paths from known browser names, never from receipt
			// strings. Don't climb above a profile root even for a corrupt count.
			candidate := filepath.Dir(file)
			depth := 2
			if runtime.GOOS == "darwin" {
				depth = 5
			}
			for range min(depth, entry.Created) {
				if candidate == home || candidate == "/" || candidate == os.Getenv("XDG_CONFIG_HOME") {
					break
				}
				directories = append(directories, candidate)
				candidate = filepath.Dir(candidate)
			}
		}
		// Shared parents (e.g. Google/) must follow their children. Rmdir
		// cannot remove a file, symlink or nonempty browser profile.
		slices.SortFunc(directories, func(a, b string) int { return strings.Compare(b, a) })
		for _, path := range directories {
			_ = unix.Rmdir(path)
		}
		names := []string{receiptFile}
		removeParent := false
		if purge {
			if d.Standard() {
				b, e := d.Read(local.ParentMarker, 16)
				if e != nil {
					return e
				}
				if string(b) == "1\n" {
					removeParent = true
					names = append(names, local.ParentMarker)
				}
			}
			if !d.Standard() {
				names = append(names, local.CustomMarker)
			}
			names = append(names, "state.json", "ideas.json", "config.toml", coordinator.ReleasedFile)
		}
		for _, name := range names {
			file := d.Path(name)
			info, e := os.Lstat(file)
			if os.IsNotExist(e) {
				continue
			}
			if e != nil {
				return e
			}
			if !info.Mode().IsRegular() {
				return fmt.Errorf("leaving unexpected file %s untouched", file)
			}
			if err = os.Remove(file); err != nil {
				return err
			}
		}
		if purge {
			entries, e := os.ReadDir(string(d))
			if e != nil {
				return e
			}
			if len(entries) == 0 {
				if err = unix.Rmdir(string(d)); err != nil {
					return err
				}
				if removeParent {
					_ = unix.Rmdir(filepath.Dir(string(d)))
				}
			}
		}
		return nil
	})
}
