// Package local serializes access to a private, local directory.
package local

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/unix"
)

type Dir string

func Home() (Dir, error) {
	p := os.Getenv("SINGLEFLIGHT_HOME")
	if p == "" {
		h, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		p = filepath.Join(h, ".config", "singleflight")
	}
	if !filepath.IsAbs(p) || filepath.Clean(p) == "/" {
		return "", errors.New("use an absolute, dedicated SINGLEFLIGHT_HOME directory")
	}
	return Dir(filepath.Clean(p)), nil
}

func (d Dir) Path(name string) string { return filepath.Join(string(d), name) }

// MakeDirs reports the number of consecutive directories we actually
// created, leaf first. A concurrently created directory belongs to its creator.
func MakeDirs(path string) (int, error) {
	n := 0
	err := os.Mkdir(path, 0700)
	if os.IsNotExist(err) && filepath.Dir(path) != path {
		n, err = MakeDirs(filepath.Dir(path))
		if err != nil {
			return 0, err
		}
		err = os.Mkdir(path, 0700)
	}
	if err == nil {
		return n + 1, nil
	}
	if os.IsExist(err) {
		if info, e := os.Stat(path); e == nil && info.IsDir() {
			return 0, nil
		}
	}
	return 0, err
}

const ParentMarker = ".created-config-parent"
const CustomMarker = ".singleflight-root"

func (d Dir) Standard() bool {
	home, err := os.UserHomeDir()
	return err == nil && filepath.Join(home, ".config", "singleflight") == string(d)
}

// Lock the directory, not the data file. The data inode changes on every
// commit. Recheck identity to reject a concurrent uninstall/replacement.
func (d Dir) WithLock(fn func() error) error {
	created, err := MakeDirs(string(d))
	if err != nil {
		return err
	}
	fd, err := unix.Open(string(d), unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return err
	}
	defer unix.Close(fd)
	var st unix.Stat_t
	if err = unix.Fstat(fd, &st); err != nil {
		return err
	}
	if int(st.Uid) != os.Geteuid() || st.Mode&0077 != 0 {
		return fmt.Errorf("%s must be owned by you with permissions 0700", d)
	}
	deadline := time.Now().Add(1500 * time.Millisecond)
	for {
		err = unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB)
		if err == nil {
			break
		}
		if !errors.Is(err, unix.EWOULDBLOCK) && !errors.Is(err, unix.EINTR) {
			return err
		}
		if time.Now().After(deadline) {
			return errors.New("coordinator busy, retry in a moment")
		}
		time.Sleep(5 * time.Millisecond)
	}
	var current unix.Stat_t
	if err = unix.Lstat(string(d), &current); err != nil || st.Dev != current.Dev || st.Ino != current.Ino {
		return errors.New("data directory changed, retry")
	}
	if d.Standard() {
		if created > 1 {
			if err = d.Replace(ParentMarker, []byte("1\n")); err != nil {
				return err
			}
		}
	} else if _, err = os.Lstat(d.Path(CustomMarker)); os.IsNotExist(err) {
		// An override could point at an unrelated project containing config.toml.
		// Mark only an empty custom root as eligible for automatic purging.
		entries, e := os.ReadDir(string(d))
		if e != nil {
			return e
		}
		if len(entries) == 0 {
			if err = d.Replace(CustomMarker, []byte("1\n")); err != nil {
				return err
			}
		}
	}
	return fn()
}

// Read a bounded regular file without following a symlink. Missing files
// are distinct from damaged or empty ones.
func (d Dir) Read(name string, limit int64) ([]byte, error) {
	p := d.Path(name)
	fd, err := unix.Open(p, unix.O_RDONLY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if errors.Is(err, unix.ENOENT) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), p)
	defer f.Close()
	var st unix.Stat_t
	if err = unix.Fstat(fd, &st); err != nil {
		return nil, err
	}
	if st.Mode&unix.S_IFMT != unix.S_IFREG || st.Nlink != 1 || int(st.Uid) != os.Geteuid() || st.Mode&0077 != 0 {
		return nil, fmt.Errorf("%s must be a private regular file owned by you (0600)", p)
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(b)) > limit {
		return nil, fmt.Errorf("%s exceeds its size limit", p)
	}
	return b, err
}

// Replace commits a complete file or leaves its predecessor intact.
func (d Dir) Replace(name string, data []byte) error {
	f, err := os.CreateTemp(string(d), ".singleflight-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return err
	}
	if err = os.Rename(f.Name(), d.Path(name)); err != nil {
		return err
	}
	parent, err := os.Open(string(d))
	if err != nil {
		return err
	}
	defer parent.Close()
	return parent.Sync()
}
