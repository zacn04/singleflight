package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"singleflight/internal/local"
)

func TestBrowserSetupRejectsUntrustedSelectorsAndCustomProfiles(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	d := local.Dir(filepath.Join(home, ".config", "singleflight"))
	for _, bad := range []string{"", "safari", "../chrome", "chrome --disable-extensions", "/tmp/browser"} {
		if got := ConnectBrowser(d, bad); got.Folder != "" || got.Notice == "" {
			t.Fatal(bad, got)
		}
	}
	if got := ConnectBrowser(local.Dir(filepath.Join(home, "custom")), "chrome"); got.Folder != "" || got.Notice == "" {
		t.Fatal("shared host pointed at an ambiguous profile", got)
	}
	if contents, err := os.ReadDir(home); err != nil || len(contents) != 0 {
		t.Fatal("unexpected writes", contents, err)
	}
}

func TestExtensionNeedsAllFiles(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"manifest.json", "worker.js", "content.js"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("fixture"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if extensionBuilt(dir) {
		t.Fatal("accepted an incomplete extension")
	}
}
