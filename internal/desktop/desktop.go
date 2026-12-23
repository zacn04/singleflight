// Package desktop connects the optional, local Mac window to the coordinator.
// This interface is linked into the app. It is not part of browser messaging.
package desktop

import (
	"errors"
	"os"
	"time"

	"singleflight/internal/coordinator"
)

type Snapshot struct {
	Status   *coordinator.View   `json:"status"`
	Ideas    []coordinator.Idea  `json:"ideas"`
	Activity *coordinator.Report `json:"activity,omitempty"`
	Applied  bool                `json:"applied"`
	Notice   string              `json:"notice"`
}

// Report the outcome of the write separately from the subsequent refresh.
// A committed idea must not be submitted twice if status is unavailable.
func Request(s coordinator.Store, op, value string) Snapshot {
	info, err := os.Lstat(s.Dir.Path("config.toml"))
	if err != nil || !info.Mode().IsRegular() {
		return Snapshot{Notice: "Run singleflight init in Terminal, then refresh this window."}
	}
	var out Snapshot
	switch op {
	case "refresh":
	case "activity", "activity-on", "activity-summary", "activity-off", "activity-clear":
		mode := map[string]string{"activity-on": "on", "activity-summary": "summary", "activity-off": "off", "activity-clear": "clear"}[op]
		report, e := s.Activity(mode, 40)
		if e != nil {
			return Snapshot{Notice: "Check [privacy] in config.toml and run singleflight doctor before retrying."}
		}
		// Keep the window response small. Aggregate exports live in the CLI.
		report.Daily = nil
		report.Weekly = nil
		return Snapshot{Activity: &report, Applied: mode != ""}
	case "park", "done", "reopen", "delete":
		out.Ideas, err = s.Ideas(op, value)
	case "release":
		err = s.Release(value)
	case "focus":
		span, ok := map[string]time.Duration{
			"25m": 25 * time.Minute, "60m": time.Hour, "90m": 90 * time.Minute, "off": 0,
		}[value]
		if !ok {
			err = errors.New("unknown focus duration")
		} else {
			err = s.Focus(span)
		}
	default:
		return Snapshot{Notice: "Unknown action."}
	}
	if err != nil {
		switch op {
		case "release":
			out.Notice = "That slot could not be released. Check the current sessions."
		case "park":
			out.Notice = "Idea not saved. Use one line of up to 2,048 bytes and check the ideas file."
		default:
			out.Notice = "Change not saved. Run singleflight doctor in Terminal."
		}
	} else {
		out.Applied = op != "refresh"
	}
	if status, e := s.Status(); e == nil {
		out.Status = &status
	} else if out.Notice == "" {
		out.Notice = "Session status unavailable. Run singleflight doctor in Terminal."
	}
	if out.Ideas == nil {
		ideas, e := s.Ideas("list", "")
		if e == nil {
			out.Ideas = append([]coordinator.Idea{}, ideas...)
		} else {
			out.Notice = "Parked ideas unavailable. Check ideas.json before editing."
		}
	}
	return out
}
