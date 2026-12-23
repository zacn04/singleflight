package local

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

func Boot() (string, error) { return unix.Sysctl("kern.bootsessionuuid") }

func Process(pid int) (string, error) {
	p, err := unix.SysctlKinfoProc("kern.proc.pid", pid)
	if errors.Is(err, unix.ESRCH) || (errors.Is(err, unix.EIO) && errors.Is(unix.Kill(pid, 0), unix.ESRCH)) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	// XNU proc.h: SZOMB=5. A zombie must not occupy a slot.
	if p.Proc.P_pid == 0 || p.Proc.P_stat == 5 {
		return "", nil
	}
	return processStamp(p.Proc.P_starttime), nil
}

func processStamp(t unix.Timeval) string { return fmt.Sprintf("%d.%06d", t.Sec, t.Usec) }

const terminalPath = "/dev/ttys%03d"
const terminalMode = unix.TIOCGETA

func Terminals() ([]Terminal, error) {
	procs, err := unix.SysctlKinfoProcSlice("kern.proc.uid", os.Geteuid())
	if err != nil {
		return nil, err
	}
	var found []Terminal
	for i := range procs {
		p, group := &procs[i].Proc, &procs[i].Eproc
		if p.P_pid <= 1 || p.P_stat == 5 || group.Tdev < 0 ||
			group.Pgid <= 0 || group.Pgid != group.Tpgid {
			continue
		}
		tool := terminalTool(unix.ByteSliceToString(p.P_comm[:]))
		if tool != "" && interactiveTerminal(uint64(group.Tdev)) {
			found = append(found, Terminal{int(p.P_pid), int(group.Pgid), processStamp(p.P_starttime), tool})
		}
	}
	return found, nil
}

func IsTTY(fd int) bool { _, err := unix.IoctlGetTermios(fd, terminalMode); return err == nil }
