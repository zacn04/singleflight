package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"singleflight/internal/coordinator"
	"singleflight/internal/install"
	"singleflight/internal/local"
)

func initialize(s coordinator.Store, browser string) error {
	d := s.Dir
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if err = install.Init(d, browser, exe); err != nil {
		return err
	}
	fmt.Println("Configuration  ", d.Path("config.toml"))
	if browser != "" {
		p, _ := install.Path(browser)
		fmt.Println("Native host    ", p)
		fmt.Println("Load dist/extension as an unpacked extension in your browser.")
	}
	v, err := s.Status()
	if err != nil {
		return err
	}
	if v.Discovery == "on" {
		fmt.Println("Open terminals   Automatic detection on.")
	} else if v.Discovery != "off" {
		fmt.Println("Open terminals   Discovery unavailable. Run singleflight doctor.")
	}
	if len(v.Sessions) > 0 {
		fmt.Printf("Already active   %d · see singleflight status\n", len(v.Sessions))
	}
	fmt.Println(`Optional for this zsh session: eval "$(singleflight shell zsh)"`)
	return nil
}

func printStatus(s coordinator.Store, format string) error {
	v, err := s.Status()
	if err != nil {
		return err
	}
	if format == "--json" {
		return json.NewEncoder(os.Stdout).Encode(v)
	}
	if v.State == "disabled" {
		fmt.Println("singleflight is disabled. Run singleflight enable to resume.")
		return nil
	}
	if v.Discovery != "on" && v.Discovery != "off" {
		fmt.Fprintln(os.Stderr, "singleflight: could not check already-open terminals. Run singleflight doctor.")
	}
	fmt.Printf("%d/%d slots available\n", v.Available, v.Total)
	if v.Focus > 0 {
		fmt.Printf("Focus ends in %s\n", duration(v.Focus))
	}
	for _, item := range v.Sessions {
		note := ""
		if item.Extra {
			note = "  override"
		}
		fmt.Printf("  %s   %-15s %s%s\n", item.ID, item.Name, duration(item.Elapsed), note)
	}
	return nil
}

func editIdeas(s coordinator.Store, action, id string) error {
	items, err := s.Ideas(action, id)
	if err != nil {
		return err
	}
	if action != "list" {
		fmt.Println("Updated idea", id)
		return nil
	}
	if len(items) == 0 {
		fmt.Println("No saved ideas. Use singleflight park \"idea\".")
	}
	for _, item := range items {
		flag := " "
		if item.Done {
			flag = "x"
		}
		fmt.Printf("[%s]  %s   %s\n", flag, item.ID, item.Text)
	}
	return nil
}

func printStats(s coordinator.Store, format string) error {
	r, err := s.Stats(format == "--clear")
	if err != nil {
		return err
	}
	switch format {
	case "--clear":
		fmt.Println("Local usage history cleared.")
	case "--json":
		return json.NewEncoder(os.Stdout).Encode(r)
	case "--csv":
		return r.CSV(os.Stdout)
	default:
		if !r.Enabled {
			fmt.Println("Analytics off. Set analytics = true under [privacy] to record locally.")
			if len(r.Daily) == 0 {
				return nil
			}
			fmt.Println("Showing retained history.")
		}
		b := r.Total
		fmt.Printf("Active now       %d\nPeak concurrent  %d\nSwitch attempts  %d\nOverrides        %d\nSessions ended   %d\nSession time     %s\nFocus time       %s\n", r.Current, b.Peak, b.Attempts, b.Overrides, b.Ended, duration(b.Duration/1000), duration(b.Focus/1000))
		fmt.Printf("Durations        <5m %d   5–30m %d   30–60m %d   ≥1h %d\n", b.Short, b.Medium, b.Long, b.Extended)
		if len(r.Daily) > 0 {
			fmt.Println("Use --json or --csv for daily and weekly totals (UTC).")
		}
	}
	return nil
}

func printActivity(s coordinator.Store, option string) error {
	mode, limit := option, 20
	if option == "--json" || option == "--csv" {
		mode, limit = "", 0
	}
	r, err := s.Activity(mode, limit)
	if err != nil {
		return err
	}
	switch option {
	case "--json":
		if r.Actions == nil {
			r.Actions = []coordinator.Action{}
		}
		return json.NewEncoder(os.Stdout).Encode(r.Actions)
	case "--csv":
		return r.ActionCSV(os.Stdout)
	}
	switch {
	case r.Detailed:
		fmt.Println("Local Activity on. Saving app and action labels on this device.")
	case r.Enabled:
		fmt.Println("Summaries only. No new app or action labels are saved.")
	default:
		fmt.Println("Local analytics off. Use singleflight activity on to record app and action labels.")
	}
	if option == "" && len(r.Actions) > 0 {
		fmt.Println("Recent saved activity")
		for _, a := range r.Actions {
			line := a.Label()
			if a.Target != "" {
				line += " · " + a.Target
			}
			if a.Active != "" {
				line += "  (during " + a.Active + ")"
			}
			fmt.Printf("%s  %s\n", time.UnixMilli(a.At).Local().Format("Jan 02 15:04"), line)
		}
	}
	if len(r.Daily) > 0 {
		fmt.Println("Use singleflight stats --clear to erase saved history.")
	}
	return nil
}

func doctor(s coordinator.Store) error {
	d := s.Dir
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	fmt.Println("Binary         ", filepath.Clean(exe))
	fmt.Println("Local files    ", d)
	v, err := s.Status()
	if err != nil {
		return err
	}
	if stamp, err := local.Process(os.Getpid()); err != nil || stamp == "" {
		return errors.New("cannot identify process start time")
	}
	fmt.Printf("Coordinator     %s · %d active\n", v.State, len(v.Sessions))
	fmt.Printf("Open terminals  %s\n", v.Discovery)
	if v.Discovery != "on" && v.Discovery != "off" {
		fmt.Println("Automatic discovery is unavailable. Wrapped launches still work.")
	}
	paths, err := install.Inspect(d, exe)
	if err != nil {
		return err
	}
	if len(paths) == 0 {
		fmt.Println("Browser         not registered (optional)")
	}
	for _, p := range paths {
		fmt.Println("Registered     ", p)
	}
	fmt.Println("Use the extension popup to check the live connection.")
	return sessionStatus(s, exe)
}
