package local

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"
)

func Boot() (string, error) {
	b, err := os.ReadFile("/proc/sys/kernel/random/boot_id")
	return strings.TrimSpace(string(b)), err
}

func processStat(pid int) (string, []string, error) {
	b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return "", nil, err
	}
	// comm may contain whitespace and parentheses. Field 22 is starttime.
	line := string(b)
	begin, end := strings.IndexByte(line, '('), strings.LastIndexByte(line, ')')
	fields := strings.Fields(line[end+1:])
	if begin < 0 || end <= begin || len(fields) < 20 {
		return "", nil, errors.New("invalid process metadata")
	}
	return line[begin+1 : end], fields, nil
}

func Process(pid int) (string, error) {
	_, fields, err := processStat(pid)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if fields[0] == "Z" || fields[0] == "X" {
		return "", nil
	}
	return fields[19], nil
}

const terminalPath = "/dev/pts/%d"
const terminalMode = unix.TCGETS

func Terminals() ([]Terminal, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil, err
	}
	var found []Terminal
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 1 || !entry.IsDir() {
			continue
		}
		var st unix.Stat_t
		if unix.Stat("/proc/"+entry.Name(), &st) != nil || int(st.Uid) != os.Geteuid() {
			continue
		}
		name, f, err := processStat(pid)
		// Fields 5, 7 and 8 are process group, controlling tty and foreground group.
		if err != nil || f[0] == "Z" || f[0] == "X" || f[4] == "0" || f[2] != f[5] {
			continue
		}
		if tool := terminalTool(name); tool != "" {
			group, _ := strconv.Atoi(f[2])
			dev, _ := strconv.ParseUint(f[4], 10, 32)
			if group > 0 && dev != 0 && interactiveTerminal(dev) {
				found = append(found, Terminal{pid, group, f[19], tool})
			}
		}
	}
	return found, nil
}

func IsTTY(fd int) bool { _, err := unix.IoctlGetTermios(fd, terminalMode); return err == nil }
