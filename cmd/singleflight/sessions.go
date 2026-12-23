package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"singleflight/internal/agent"
	"singleflight/internal/coordinator"
	"singleflight/internal/install"
)

const runMarker = "SINGLEFLIGHT_RUN"

func configureSessions(s coordinator.Store, args []string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if len(args) == 0 || len(args) == 1 && args[0] == "status" {
		return sessionStatus(s, exe)
	}
	if len(args) != 2 || (args[0] != "enable" && args[0] != "disable") || agent.Identify(args[1]) == "" {
		return errors.New("usage: singleflight sessions [status | enable|disable claude|opencode|codex]")
	}
	app, enable := agent.Identify(args[1]), args[0] == "enable"
	if err = install.ConfigureSession(s.Dir, app, exe, enable); err != nil {
		return err
	}
	fmt.Printf("%s conversation checks %sd for future wrapped launches.\n", app.Name(), args[0])
	if enable && app == coordinator.Codex {
		fmt.Println("In Codex, open /hooks to review and trust both singleflight hooks. Until then, only launches are guarded.")
	}
	return nil
}

func sessionStatus(s coordinator.Store, exe string) error {
	for _, app := range []coordinator.App{coordinator.Claude, coordinator.OpenCode, coordinator.Codex} {
		file, err := install.SessionIntegration(s.Dir, app, exe)
		if err != nil {
			return err
		}
		state := "launch only"
		if file != "" {
			state = "configured · " + file
			if app == coordinator.Codex {
				state += " (review trust in /hooks)"
			}
		}
		fmt.Printf("%-15s %s\n", app.Name(), state)
	}
	return nil
}

// Augment only opted-in, local interactive invocations. Never replace a
// caller-supplied settings file or change a remote/command-center launch.
func invocation(app coordinator.App, file string, args []string) ([]string, bool) {
	if file == "" {
		return args, false
	}
	var extra []string
	switch app {
	case coordinator.Claude:
		for _, arg := range args[1:] {
			if arg == "--" {
				break
			}
			if arg == "--bare" || arg == "--settings" || strings.HasPrefix(arg, "--settings=") {
				return args, false
			}
		}
		extra = []string{"--settings", file}
	case coordinator.Codex:
		// A shared daemon cannot reliably inherit a per-process marker.
		extra = []string{"--no-daemon"}
		for _, arg := range args[1:] {
			if arg == "--" {
				break
			}
			if arg == "--remote" || strings.HasPrefix(arg, "--remote=") || arg == "agents" {
				return args, false
			}
			if arg == "--no-daemon" {
				extra = nil
			}
		}
	}
	return slices.Insert(args, 1, extra...), true
}

// No prompt, transcript, title, path or credential fields. Unknown fields
// supplied by the vendor are skipped, never echoed or stored.
type hookEvent struct {
	ID      string `json:"session_id"`
	Name    string `json:"hook_event_name"`
	Source  string `json:"source"`
	AgentID string `json:"agent_id"`
}

type hookReply struct {
	Decision string `json:"decision,omitempty"`
	Reason   string `json:"reason,omitempty"`
	Message  string `json:"systemMessage,omitempty"`
}

func hook(s coordinator.Store, app coordinator.App, launch string, in io.Reader) hookReply {
	if app == "" || !strings.HasPrefix(launch, string(app)+":") {
		return hookReply{}
	}
	unavailable := hookReply{Message: "singleflight unavailable. Continuing locally. Run singleflight doctor."}
	var event hookEvent
	if json.NewDecoder(io.LimitReader(in, 16<<20)).Decode(&event) != nil {
		return unavailable
	}
	if app == coordinator.Claude && event.AgentID != "" {
		// A subagent or in-process teammate belongs to its interactive root.
		return hookReply{}
	}
	switch event.Name {
	case "SessionStart":
		if event.Source == "compact" {
			return hookReply{}
		}
	case "UserPromptSubmit":
	case "UserPromptExpansion":
		if app != coordinator.Claude {
			return hookReply{}
		}
	case "NewSession":
		if app != coordinator.OpenCode || event.ID != "" {
			return hookReply{}
		}
	default:
		return hookReply{}
	}
	if event.ID == "" && event.Name != "NewSession" {
		return unavailable
	}
	// Do not recreate a purged installation on a late callback.
	if _, err := os.Stat(s.Dir.Path("state.json")); err != nil {
		return unavailable
	}
	v, err := s.Thread(app, launch, event.ID)
	if err != nil {
		return unavailable
	}
	if v.State != "blocked" {
		return hookReply{}
	}
	text := "You already have something in flight."
	if len(v.Sessions) == 1 {
		a := v.Sessions[0]
		text += fmt.Sprintf(" %s · %s.", a.Name, duration(a.Elapsed))
	}
	text += fmt.Sprintf(" %d/%d slots available.\n", v.Available, v.Total)
	text += "Return to the original conversation or save an idea with singleflight park."
	if v.Focus > 0 {
		text += "\nFocus ends in " + duration(v.Focus) + "."
	}
	if len(v.Ticket) == 32 {
		when := "To override"
		if v.Wait > 0 {
			when = "To override after " + duration(v.Wait)
		}
		text += "\n" + when + ", run singleflight override " + v.Ticket[:12] + " in another terminal, then retry."
	}
	// SessionStart is advisory in Claude Code and Codex. A UI warning is
	// separate from model context. Enforce at each synchronous submission.
	if event.Name == "SessionStart" && app != coordinator.OpenCode {
		return hookReply{Message: text}
	}
	return hookReply{Decision: "block", Reason: text}
}

func respondToHook(s coordinator.Store, args []string) {
	if len(args) != 1 {
		return
	}
	app := agent.Identify(args[0])
	reply := hook(s, app, os.Getenv(runMarker), os.Stdin)
	if app == coordinator.OpenCode || reply != (hookReply{}) {
		_ = json.NewEncoder(os.Stdout).Encode(reply)
	}
}
