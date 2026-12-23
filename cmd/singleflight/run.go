package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"singleflight/internal/agent"
	"singleflight/internal/coordinator"
	"singleflight/internal/install"
	"singleflight/internal/local"
)

const blocked = 75

func run(s coordinator.Store, args []string) (int, error) {
	if len(args) < 2 || args[0] != "--" {
		return 2, errors.New("usage: singleflight run -- claude|opencode|codex [arguments...]")
	}
	args = args[1:]
	app := agent.Identify(args[0])
	if app == "" {
		return 2, errors.New("supported agents are claude, opencode and codex")
	}
	path, err := exec.LookPath(args[0])
	if err != nil {
		if errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist) {
			return 127, err
		}
		return 126, err
	}
	var id, launch string
	env := slices.DeleteFunc(os.Environ(), func(e string) bool { return strings.HasPrefix(e, runMarker+"=") })
	if agent.Interactive(app, args[1:]) {
		request := coordinator.Request{App: app, PID: os.Getpid()}
		for {
			v, e := s.Acquire(request)
			if e != nil {
				return 1, fmt.Errorf("coordinator unavailable (%w)\nRun singleflight doctor or use command %s directly in zsh", e, appCommand(app))
			}
			if v.State != "blocked" {
				id, launch = v.ID, v.Launch
				if id != "" && v.Analytics {
					startObserver(s, id)
				}
				break
			}
			if !intervene(s, v, app) {
				if v.Ticket != "" {
					_ = s.Cancel(v.Ticket)
				}
				return blocked, nil
			}
			request.Ticket = v.Ticket
		}
	}
	if launch != "" {
		exe, _ := os.Executable()
		file, e := install.SessionIntegration(s.Dir, app, exe)
		if e != nil {
			fmt.Fprintln(os.Stderr, "singleflight: launch guard only.", e)
		} else if file != "" {
			var active bool
			args, active = invocation(app, file, args)
			if active {
				env = append(env, runMarker+"="+launch)
			} else {
				fmt.Fprintln(os.Stderr, "singleflight: launch guard only for these options.")
			}
		}
	}
	// No proxy, pipe, parent process, signal handler or pseudo-terminal.
	err = syscall.Exec(path, args, env)
	if id != "" {
		_ = s.Release(id)
	}
	return 126, err
}

func appCommand(a coordinator.App) string {
	if a == coordinator.Claude {
		return "claude"
	}
	return string(a)
}

func duration(seconds int64) string {
	if seconds < 60 {
		return fmt.Sprintf("%ds", seconds)
	}
	if seconds < 3600 {
		return fmt.Sprintf("%dm %02ds", seconds/60, seconds%60)
	}
	return fmt.Sprintf("%dh %02dm", seconds/3600, (seconds%3600)/60)
}

func renderIntervention(out io.Writer, v coordinator.View, app coordinator.App) {
	fmt.Fprintln(out, "\nYou already have something in flight.")
	fmt.Fprintln(out)
	if len(v.Sessions) == 1 {
		item := v.Sessions[0]
		fmt.Fprintf(out, "  %-18s%s\n", "Active session", item.Name)
		fmt.Fprintf(out, "  %-18s%s\n", "Duration", duration(item.Elapsed))
	} else {
		for i, item := range v.Sessions {
			label := ""
			if i == 0 {
				label = "Active sessions"
			}
			fmt.Fprintf(out, "  %-18s%-14s  %s\n", label, item.Name, duration(item.Elapsed))
		}
	}
	fmt.Fprintf(out, "  %-18s%d/%d\n", "Available slots", v.Available, v.Total)
	if v.Reason == "category" {
		fmt.Fprintln(out, "  Coding agent limit reached.")
	}
	if v.Focus > 0 {
		fmt.Fprintf(out, "  Focus ends in %s.\n", duration(v.Focus))
	}
	fmt.Fprintln(out, "\nWhile you wait")
	fmt.Fprintln(out, "  • Predict the result.")
	fmt.Fprintln(out, "  • Review the implementation.")
	fmt.Fprintln(out, "  • Write down your next hypothesis.")
	fmt.Fprintln(out, "  • Derive the solution independently.")
	fmt.Fprintln(out, "  • Take a break.")
	fmt.Fprintf(out, "\n%s hasn’t started. Your existing work is still running.\n", app.Name())
}

func readLine(prompt string) string {
	fmt.Fprint(os.Stderr, prompt)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil {
		return ""
	}
	return strings.TrimSpace(line)
}

func intervene(s coordinator.Store, v coordinator.View, app coordinator.App) bool {
	out := os.Stderr
	until := time.Now().Add(time.Duration(v.Wait) * time.Second)
	renderIntervention(out, v, app)
	if !local.IsTTY(0) || !local.IsTTY(2) {
		fmt.Fprintln(out, "Return to your session or use singleflight park \"idea\".")
		return false
	}
	fmt.Fprint(out, "\n[Enter] Return   [p] Save idea for later")
	if v.Ticket != "" {
		fmt.Fprint(out, "   [o] Override")
		if v.Wait > 0 {
			fmt.Fprintf(out, " after %s", duration(v.Wait))
		}
	}
	switch strings.ToLower(readLine("\n› ")) {
	case "p":
		if idea := readLine("Idea › "); idea != "" {
			if _, err := s.Ideas("park", idea); err != nil {
				fmt.Fprintf(out, "Not saved. %v\n", err)
			} else {
				fmt.Fprintln(out, "Saved locally. Review with singleflight ideas.")
			}
		}
	case "o":
		if v.Ticket == "" {
			return false
		}
		if time.Until(until) > 0 {
			fmt.Fprintln(out, "Press Ctrl-C to cancel.")
			for left := time.Until(until); left > 0; left = time.Until(until) {
				fmt.Fprintf(out, "\rOverride available in %-10s", duration(int64((left+time.Second-1)/time.Second)))
				time.Sleep(min(left, time.Second))
			}
			fmt.Fprintln(out)
		}
		question := fmt.Sprintf("Start %s as an extra session? [y/N] ", app.Name())
		return strings.EqualFold(readLine(question), "y")
	}
	return false
}

// An opt-in observer measures exit time even if the next invocation is days
// away. Admission and recovery never depend on this best-effort observer.
func startObserver(s coordinator.Store, id string) {
	exe, err := os.Executable()
	if err != nil {
		return
	}
	stamp, err := local.Process(os.Getpid())
	if err != nil {
		return
	}
	cmd := exec.Command(exe, "_observe", id, strconv.Itoa(os.Getpid()), stamp)
	cmd.Env = []string{"SINGLEFLIGHT_HOME=" + string(s.Dir)}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if cmd.Start() == nil {
		_ = cmd.Process.Release()
	}
}

func observe(s coordinator.Store, args []string) {
	if len(args) != 3 || len(args[0]) != 12 || args[2] == "" {
		return
	}
	pid, err := strconv.Atoi(args[1])
	if err != nil || pid <= 0 || pid != os.Getppid() {
		return
	}
	for {
		if _, err = os.Stat(s.Dir.Path("state.json")); err != nil {
			return
		}
		stamp, err := local.Process(pid)
		if err != nil {
			return
		}
		if stamp != args[2] {
			// Status reaps only processes confirmed dead under the transaction lock.
			_, _ = s.Status()
			return
		}
		time.Sleep(time.Second)
	}
}
