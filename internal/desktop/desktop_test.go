package desktop

import (
	"os"
	"path/filepath"
	"testing"

	"singleflight/internal/coordinator"
	"singleflight/internal/local"
)

func TestWindowRequiresAnInstallation(t *testing.T) {
	d := local.Dir(filepath.Join(t.TempDir(), "purged"))
	s := coordinator.New(d)
	for _, op := range []string{"refresh", "park", "focus", "release"} {
		out := Request(s, op, "a")
		if out.Applied || out.Notice == "" || out.Status != nil {
			t.Fatal("a closed installation accepted a request", op)
		}
	}
	if _, err := os.Stat(string(d)); !os.IsNotExist(err) {
		t.Fatal("late window activity recreated the purged directory")
	}
}

func TestWindowSeparatesWritesFromStatusFailures(t *testing.T) {
	d := local.Dir(filepath.Join(t.TempDir(), "private"))
	err := d.WithLock(func() error { return d.Replace("config.toml", []byte("[malformed")) })
	if err != nil {
		t.Fatal(err)
	}
	s := coordinator.New(d)
	saved := Request(s, "park", "An idea worth keeping")
	if !saved.Applied || saved.Status != nil || saved.Notice == "" || len(saved.Ideas) != 1 {
		t.Fatal("wrong write outcome when another read failed", saved)
	}
	for _, op := range []string{"init", "disable", "enable", "override", "run", "uninstall", "_hook", "acquire"} {
		if Request(s, op, "ignored").Applied {
			t.Fatal("unexpected operation", op)
		}
	}
	if Request(s, "delete", "missing").Applied {
		t.Fatal("missing idea deleted")
	}
	if got := Request(s, "refresh", ""); len(got.Ideas) != 1 || got.Ideas[0].Text != "An idea worth keeping" {
		t.Fatal("idea lost or duplicated")
	}
}
