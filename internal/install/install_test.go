package install

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"singleflight/internal/local"
)

func fakeHome(t *testing.T) local.Dir {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	return local.Dir(filepath.Join(home, ".config", "singleflight"))
}

func TestInstallIsScopedReversibleAndIdempotent(t *testing.T) {
	d := fakeHome(t)
	exe := filepath.Join(t.TempDir(), "binary with spaces")
	for _, browser := range []string{"chrome", "chromium", "chrome-for-testing"} {
		for range 2 {
			if err := Init(d, browser, exe); err != nil {
				t.Fatal(err)
			}
		}
	}
	paths, err := Inspect(d, exe)
	if err != nil || len(paths) != 3 {
		t.Fatal(paths, err)
	}
	if err = os.WriteFile(d.Path("keep.me"), []byte("custom"), 0600); err != nil {
		t.Fatal(err)
	}
	if err = Uninstall(d, true); err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		if _, err = os.Stat(p); !os.IsNotExist(err) {
			t.Fatal("manifest remained")
		}
	}
	files, err := os.ReadDir(string(d))
	if err != nil || len(files) != 1 || files[0].Name() != "keep.me" {
		t.Fatal(files, err)
	}
}

func TestRefuseUnknownBrowserOrPreexistingManifest(t *testing.T) {
	d := fakeHome(t)
	if Init(d, "../../other", "/bin/singleflight") == nil {
		t.Fatal("path injection")
	}
	p, err := Path("chrome")
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(filepath.Dir(p), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(p, []byte("custom"), 0600); err != nil {
		t.Fatal(err)
	}
	if Init(d, "chrome", "/bin/singleflight") == nil {
		t.Fatal("existing registration overwritten")
	}
	if err = Uninstall(d, true); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(p)
	if err != nil || string(raw) != "custom" {
		t.Fatal("foreign file modified")
	}
}

func TestPurgeRestoresDirectoryTree(t *testing.T) {
	for _, existing := range []bool{false, true} {
		d := fakeHome(t)
		if existing {
			path, _ := Path("chrome")
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Dir(string(d)), 0700); err != nil {
				t.Fatal(err)
			}
		}
		names := func() string {
			var files []string
			err := filepath.WalkDir(os.Getenv("HOME"), func(path string, entry os.DirEntry, err error) error {
				files = append(files, path)
				return err
			})
			if err != nil {
				t.Fatal(err)
			}
			return strings.Join(files, "\n")
		}
		before := names()
		for _, browser := range []string{"chrome", "chrome-for-testing", "chromium"} {
			if err := Init(d, browser, "/bin/singleflight"); err != nil {
				t.Fatal(err)
			}
		}
		if err := Uninstall(d, true); err != nil {
			t.Fatal(err)
		}
		if after := names(); after != before {
			t.Fatalf("before:\n%s\nafter:\n%s", before, after)
		}
	}
}

func TestBinaryAliasDoesNotChangeRegistration(t *testing.T) {
	d := fakeHome(t)
	bin := filepath.Join(t.TempDir(), "singleflight")
	link := filepath.Join(t.TempDir(), "singleflight")
	if err := os.WriteFile(bin, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(bin, link); err != nil {
		t.Fatal(err)
	}
	if err := Init(d, "chrome", bin); err != nil {
		t.Fatal(err)
	}
	if err := Init(d, "chrome", link); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(d, link); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "copy")
	if err := os.WriteFile(other, []byte("fixture"), 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := Inspect(d, other); err == nil {
		t.Fatal("distinct executable hidden by alias handling")
	}
	entries, err := load(d)
	if err != nil || entries["chrome"].Binary != bin {
		t.Fatal("original registration changed")
	}
}

func TestCustomDirectoryPurgeGuard(t *testing.T) {
	d := local.Dir(filepath.Join(t.TempDir(), "project"))
	if err := os.Mkdir(string(d), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(d.Path("config.toml"), []byte("project settings"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Uninstall(d, true); err == nil {
		t.Fatal("unrecognized project was purged")
	}
	b, err := os.ReadFile(d.Path("config.toml"))
	if err != nil || string(b) != "project settings" {
		t.Fatal("unrelated configuration changed")
	}
	fresh := local.Dir(filepath.Join(t.TempDir(), "custom"))
	if err := Init(fresh, "", ""); err != nil {
		t.Fatal(err)
	}
	if err := Uninstall(fresh, true); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(string(fresh)); !os.IsNotExist(err) {
		t.Fatal("custom files remained")
	}
}
