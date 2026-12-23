// Command singleflight coordinates interactive AI sessions on one computer.
package main

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"singleflight/internal/agent"
	"singleflight/internal/coordinator"
	"singleflight/internal/install"
	"singleflight/internal/local"
	"singleflight/internal/native"
)

const version = "0.1.0"
const usage = `singleflight   One shared limit for interactive AI sessions.

  init [--browser NAME]       Create config, optionally register the native host
  shell zsh                   Print optional functions for this shell
  run -- TOOL [ARGS...]       Launch claude, opencode or codex
  sessions [status]           Inspect optional in-tool conversation checks
  sessions enable|disable TOOL Configure checks for wrapped launches
  override CODE               Confirm one delayed in-tool switch
  status [--json]             Show active sessions and available slots
  ui                          Open the optional local Mac window
  release ID                  Stop counting a session without stopping work
  focus DURATION | off        Limit to one, without overrides (e.g. 60m)
  park ["IDEA"]               Save one idea locally or enter it privately
  ideas                       List ideas and IDs
  ideas done|reopen|delete ID  Update an idea
  stats [--json|--csv]        Summarize local usage if enabled
  stats --clear               Delete usage history
  activity [on|summary|off]   Inspect local actions or change what is saved
  activity [--json|--csv]     Export saved action details
  config [--path]             Print effective TOML or its location
  doctor                      Check local coordination and registration
  disable | enable            Pause or resume enforcement
  uninstall [--purge]         Remove registrations, optionally delete data
  --version                   Print version

Browser names are chrome, chromium and chrome-for-testing.
No startup files or browser settings are edited.`

func main() {
	code, err := dispatch(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, "singleflight:", err)
	}
	os.Exit(code)
}

func dispatch(args []string) (int, error) {
	if len(args) == 0 || (len(args) == 1 && (args[0] == "--help" || args[0] == "help" || args[0] == "-h")) {
		fmt.Println(usage)
		return 0, nil
	}
	if len(args) == 1 && (args[0] == "--version" || args[0] == "version") {
		fmt.Println("singleflight", version)
		return 0, nil
	}
	if len(args) == 2 && (args[1] == "--help" || args[1] == "-h") {
		fmt.Println(usage)
		return 0, nil
	}
	if len(args) == 2 && args[0] == "shell" && args[1] == "zsh" {
		fmt.Print(agent.Shell)
		return 0, nil
	}
	d, err := local.Home()
	if err != nil {
		return 1, err
	}
	s := coordinator.New(d)
	command, args := args[0], args[1:]
	if strings.HasPrefix(command, "chrome-extension://") {
		if err := native.Serve(s, command, os.Stdin, os.Stdout); err != nil {
			return 1, err
		}
		return 0, nil
	}
	if command == "_observe" {
		observe(s, args)
		return 0, nil
	}
	if command == "_hook" {
		respondToHook(s, args)
		return 0, nil
	}
	if command == "run" {
		return run(s, args)
	}
	err = execute(s, command, args)
	if err != nil {
		return 1, err
	}
	return 0, nil
}

func execute(s coordinator.Store, command string, args []string) error {
	d := s.Dir
	arg := ""
	if len(args) == 1 {
		arg = args[0]
	}
	switch command {
	case "init":
		if len(args) == 2 && args[0] == "--browser" && args[1] != "" {
			arg = args[1]
		} else if len(args) != 0 {
			return errors.New("usage: singleflight init [--browser NAME]")
		}
		return initialize(s, arg)
	case "sessions":
		return configureSessions(s, args)
	case "ui":
		if len(args) != 0 {
			break
		}
		return openDesktop(d)
	case "override":
		if arg == "" {
			break
		}
		v, err := s.OverrideThread(arg)
		if err != nil {
			return err
		}
		fmt.Println("Conversation admitted as", v.ID+". Retry in your tool. Existing work continues.")
		return nil
	case "status":
		if len(args) > 0 && arg != "--json" {
			break
		}
		return printStatus(s, arg)
	case "release":
		if arg == "" {
			break
		}
		if err := s.Release(arg); err != nil {
			return err
		}
		fmt.Println("Slot released. Your work is untouched.")
		return nil
	case "focus":
		if arg == "off" {
			if err := s.Focus(0); err != nil {
				return err
			}
			fmt.Println("Focus mode off.")
			return nil
		}
		span, err := time.ParseDuration(arg)
		if err != nil || span < time.Second {
			return errors.New("choose a focus duration (e.g. 60m) or off")
		}
		if err = s.Focus(span); err != nil {
			return err
		}
		fmt.Printf("Focus mode for %s. One slot, no overrides. Existing work continues.\n", duration(int64(span/time.Second)))
		return nil
	case "park":
		value := strings.Join(args, " ")
		if len(args) == 0 {
			if !local.IsTTY(0) || !local.IsTTY(2) {
				return errors.New("usage: singleflight park \"idea\"")
			}
			value = readLine("Idea › ")
			if value == "" {
				return nil
			}
		}
		items, err := s.Ideas("park", value)
		if err != nil {
			return err
		}
		fmt.Println("Saved idea", items[len(items)-1].ID)
		return nil
	case "ideas":
		action, id := "list", ""
		if len(args) == 2 && (args[0] == "done" || args[0] == "reopen" || args[0] == "delete") {
			action, id = args[0], args[1]
		} else if len(args) != 0 {
			break
		}
		return editIdeas(s, action, id)
	case "stats":
		if len(args) > 0 && arg != "--json" && arg != "--csv" && arg != "--clear" {
			break
		}
		return printStats(s, arg)
	case "activity":
		if len(args) > 1 || (len(args) == 1 && arg == "") {
			break
		}
		switch arg {
		case "", "on", "off", "summary", "--json", "--csv":
			return printActivity(s, arg)
		}
	case "config":
		if arg == "--path" {
			fmt.Println(d.Path("config.toml"))
			return nil
		}
		if len(args) > 0 {
			break
		}
		return d.WithLock(func() error {
			c, err := coordinator.ReadConfig(d)
			if err != nil {
				return err
			}
			return c.Write(os.Stdout)
		})
	case "doctor":
		if len(args) != 0 {
			break
		}
		return doctor(s)
	case "disable", "enable":
		if len(args) != 0 {
			break
		}
		if err := s.Disable(command == "disable"); err != nil {
			return err
		}
		fmt.Printf("singleflight %sd. Existing processes continue.\n", command)
		return nil
	case "uninstall":
		if len(args) > 0 && arg != "--purge" {
			break
		}
		purge := arg == "--purge"
		if !purge {
			if _, err := os.Stat(string(d)); err == nil {
				if err = s.Disable(true); err != nil {
					return err
				}
			}
		}
		if err := install.Uninstall(d, purge); err != nil {
			return err
		}
		if purge {
			fmt.Println("Registrations and known local data removed.")
		} else {
			fmt.Println("Registrations removed. Saved data retained in", d)
		}
		fmt.Println("Remove the unpacked extension and any shell line you added, then remove the binary.")
		return nil
	}
	return errors.New("unknown command or arguments, see singleflight --help")
}
