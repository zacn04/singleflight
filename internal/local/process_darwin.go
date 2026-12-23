package local

import (
	"errors"
	"fmt"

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
	t := p.Proc.P_starttime
	return fmt.Sprintf("%d.%06d", t.Sec, t.Usec), nil
}

func IsTTY(fd int) bool { _, err := unix.IoctlGetTermios(fd, unix.TIOCGETA); return err == nil }
