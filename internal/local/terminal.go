package local

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/unix"
)

// Terminal is a foreground TUI, not a command line. Group lets the caller
// recognize an existing reservation held by a launcher such as Node.
type Terminal struct {
	PID, Group  int
	Stamp, Tool string
}

// Only use kernel executable names. Never request argv, environ, terminal
// text or the current directory. A numeric name on its own is ambiguous.
func terminalTool(name string) string {
	switch name {
	case "claude":
		return "claude"
	case "codex", "codex-aarch64-ap", "codex-x86_64-app", "codex-aarch64-u", "codex-x86_64-un":
		return "codex"
	case "opencode", "opencode2", "opencode.exe":
		return "opencode"
	}
	if strings.Count(name, ".") != 2 || strings.Trim(name, "0123456789.") != "" ||
		strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".") || strings.Contains(name, "..") {
		return ""
	}
	// The native Claude installer runs ~/.local/share/claude/versions/X.Y.Z.
	// An older, still running version may no longer be the current symlink.
	home, err := os.UserHomeDir()
	if err == nil {
		info, err := os.Lstat(filepath.Join(home, ".local", "share", "claude", "versions", name))
		if err == nil && info.Mode().IsRegular() && info.Mode().Perm()&0111 != 0 {
			return "claude"
		}
	}
	return ""
}

// Inspect terminal mode only. An ordinary command (including print/exec
// mode) normally leaves line editing enabled. Never read or change the tty.
func interactiveTerminal(dev uint64) bool {
	path := fmt.Sprintf(terminalPath, unix.Minor(dev))
	fd, err := unix.Open(path, unix.O_RDONLY|unix.O_NOCTTY|unix.O_CLOEXEC|unix.O_NOFOLLOW|unix.O_NONBLOCK, 0)
	if err != nil {
		return false
	}
	defer unix.Close(fd)
	var st unix.Stat_t
	if unix.Fstat(fd, &st) != nil || st.Mode&unix.S_IFMT != unix.S_IFCHR ||
		int(st.Uid) != os.Geteuid() || uint64(st.Rdev) != dev {
		return false
	}
	mode, err := unix.IoctlGetTermios(fd, terminalMode)
	return err == nil && mode.Lflag&(unix.ICANON|unix.ECHO) == 0
}
