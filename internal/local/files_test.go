package local

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestPrivateAndAtomicFiles(t *testing.T) {
	d := Dir(filepath.Join(t.TempDir(), "sf"))
	err := d.WithLock(func() error {
		if err := d.Replace("x", []byte("old")); err != nil {
			return err
		}
		before, err := os.Open(d.Path("x"))
		if err != nil {
			return err
		}
		defer before.Close()
		if err = d.Replace("x", []byte("new")); err != nil {
			return err
		}
		b := make([]byte, 3)
		if _, err = before.Read(b); err != nil || string(b) != "old" {
			t.Fatal("reader observed torn state")
		}
		current, err := d.Read("x", 3)
		if err != nil || string(current) != "new" {
			t.Fatal(current, err)
		}
		if _, err = d.Read("x", 2); err == nil {
			t.Fatal("accepted oversize file")
		}
		if err = os.Symlink(d.Path("x"), d.Path("other")); err != nil {
			return err
		}
		if _, err = d.Read("other", 8); err == nil {
			t.Fatal("followed symlink")
		}
		if err = os.Chmod(d.Path("x"), 0644); err != nil {
			return err
		}
		if _, err = d.Read("x", 3); err == nil {
			t.Fatal("read a public file")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Chmod(string(d), 0755); err != nil {
		t.Fatal(err)
	}
	if d.WithLock(func() error { return nil }) == nil {
		t.Fatal("allowed nonprivate directory")
	}
}

func TestLockTimeoutAndRecovery(t *testing.T) {
	d := Dir(filepath.Join(t.TempDir(), "sf"))
	if err := os.Mkdir(string(d), 0700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(string(d))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err = unix.Flock(int(f.Fd()), unix.LOCK_EX); err != nil {
		t.Fatal(err)
	}
	fail := errors.New("lock entered concurrently")
	start := time.Now()
	if err = d.WithLock(func() error { return fail }); err == nil || errors.Is(err, fail) {
		t.Fatal(err)
	}
	if time.Since(start) > 4*time.Second {
		t.Fatal("unbounded lock wait")
	}
	if err = f.Close(); err != nil {
		t.Fatal(err)
	}
	if err = d.WithLock(func() error { return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestSymlinkDirectoryRejected(t *testing.T) {
	p := t.TempDir()
	d := Dir(filepath.Join(p, "link"))
	if err := os.Symlink(p, string(d)); err != nil {
		t.Fatal(err)
	}
	if d.WithLock(func() error { return nil }) == nil {
		t.Fatal("followed a data-directory symlink")
	}
}
