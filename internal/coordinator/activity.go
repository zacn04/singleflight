package coordinator

import (
	"encoding/csv"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func (c Config) activity() bool { return c.Privacy.Analytics && c.Privacy.Activity }

// Action is a display/export projection. Never expose the session ledger,
// pending tickets or arbitrary user-supplied strings to a history viewer.
type Action struct {
	At     int64  `json:"at"`
	Kind   string `json:"action"`
	Target string `json:"target"`
	Active string `json:"active"`
	Count  int    `json:"concurrent"`
}

func (a Action) Label() string {
	switch a.Kind {
	case "launch":
		return "Tried to launch"
	case "chat":
		return "Tried another chat"
	case "window":
		return "Tried a window or tab"
	case "new_chat":
		return "Tried a new chat"
	case "park":
		return "Saved an idea"
	case "start":
		return "Session counted"
	case "end":
		return "Session ended"
	case "override":
		return "Override used"
	}
	return ""
}

func (r Report) ActionCSV(out io.Writer) error {
	w := csv.NewWriter(out)
	if err := w.Write([]string{"time_utc", "action", "target", "active", "concurrent"}); err != nil {
		return err
	}
	for _, a := range r.Actions {
		if err := w.Write([]string{time.UnixMilli(a.At).UTC().Format(time.RFC3339Nano), a.Kind,
			a.Target, a.Active, strconv.Itoa(a.Count)}); err != nil {
			return err
		}
	}
	w.Flush()
	return w.Error()
}

// Activity is a local CLI/window operation. Turning it off leaves the
// retained records available to inspect and clear. Never infer consent
// for details from a user's previous choice to enable summary analytics.
func (s Store) Activity(mode string, limit int) (Report, error) {
	switch mode {
	case "", "clear":
	case "on", "summary", "off":
		err := s.Dir.WithLock(func() error {
			raw, err := s.Dir.Read("config.toml", 65536)
			if err != nil {
				return err
			}
			if raw == nil {
				return errors.New("run singleflight init before changing local analytics")
			}
			updated, err := editPrivacy(raw, mode != "off", mode == "on")
			if err != nil {
				return err
			}
			return s.Dir.Replace("config.toml", updated)
		})
		if err != nil {
			return Report{}, err
		}
	default:
		return Report{}, errors.New("choose on, summary or off")
	}
	if limit < 1 || limit > eventLimit {
		limit = eventLimit
	}
	return s.report(mode == "clear", limit)
}

var privacyHeader = regexp.MustCompile(`^\[\s*privacy\s*\]$`)
var privacyKey = regexp.MustCompile(`^(\s*)(analytics|activity)(\s*=\s*)(true|false)(\s*(?:#.*)?)$`)

// Edit only plain booleans under [privacy]. Preserve user comments,
// formatting and unrelated settings. For exotic valid TOML the user can
// still edit by hand. Parse the result and verify the complete diff first.
func editPrivacy(raw []byte, analytics, details bool) ([]byte, error) {
	want, err := Parse(raw)
	if err != nil {
		return nil, err
	}
	want.Privacy.Analytics, want.Privacy.Activity = analytics, details
	value := map[string]bool{"analytics": analytics, "activity": details}
	eol := "\n"
	if strings.Contains(string(raw), "\r\n") {
		eol = "\r\n"
	}
	lines := strings.Split(string(raw), eol)
	header, inside := -1, false
	for i, line := range lines {
		code, _, _ := strings.Cut(line, "#")
		code = strings.TrimSpace(code)
		if strings.HasPrefix(code, "[") {
			inside = privacyHeader.MatchString(code)
			if inside {
				header = i
			}
			continue
		}
		if !inside {
			continue
		}
		if m := privacyKey.FindStringSubmatch(line); m != nil {
			lines[i] = m[1] + m[2] + m[3] + strconv.FormatBool(value[m[2]]) + m[5]
			delete(value, m[2])
		}
	}
	if header < 0 {
		if lines[len(lines)-1] != "" {
			lines = append(lines, "")
		}
		header = len(lines) - 1
		lines[header] = "[privacy]"
		lines = append(lines, "")
	}
	var missing []string
	for _, key := range []string{"analytics", "activity"} {
		if v, ok := value[key]; ok {
			missing = append(missing, key+" = "+strconv.FormatBool(v))
		}
	}
	lines = append(lines[:header+1], append(missing, lines[header+1:]...)...)
	out := []byte(strings.Join(lines, eol))
	got, err := Parse(out)
	if err != nil || got != want || len(out) > 65536 {
		return nil, errors.New("edit analytics and activity under [privacy] in config.toml by hand")
	}
	return out, nil
}
