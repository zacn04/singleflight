package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"singleflight/internal/local"
)

// Resolve from the installed binary, never from the active project or PATH.
// Launch Services brings an existing window forward for the default profile.
func openDesktop(d local.Dir) error {
	if runtime.GOOS != "darwin" {
		return errors.New("the optional window requires macOS 13 or later. Use singleflight status or singleflight ideas")
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	for _, dir := range []string{
		filepath.Join(filepath.Dir(exe), "..", "dist"),
		filepath.Join(home, "Applications"),
		"/Applications",
	} {
		bundle := filepath.Join(dir, "singleflight.app")
		file, err := os.Lstat(filepath.Join(bundle, "Contents", "MacOS", "Singleflight"))
		if err != nil || !file.Mode().IsRegular() || file.Mode().Perm()&0111 == 0 {
			continue
		}
		args := []string{"--env", "SINGLEFLIGHT_HOME=" + string(d), "--env", "SINGLEFLIGHT_CLI=" + exe}
		if !d.Standard() {
			args = append(args, "-n")
		}
		cmd := exec.Command("/usr/bin/open", append(args, bundle)...)
		cmd.Stderr = os.Stderr
		return cmd.Run()
	}
	return errors.New("build the Mac window with make ui in the singleflight checkout, or put singleflight.app in ~/Applications")
}
