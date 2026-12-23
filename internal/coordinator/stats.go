package coordinator

import (
	"cmp"
	"encoding/csv"
	"fmt"
	"io"
	"slices"
	"strconv"
	"time"
)

// Summaries never carry app names. Only the second opt-in permits the
// fixed app and action enums below. No session IDs or free-form content.
type Event struct {
	At       int64  `json:"at"`
	Kind     string `json:"event"`
	Count    int    `json:"concurrent"`
	Duration int64  `json:"duration_ms,omitempty"`
	Action   string `json:"action,omitempty"`
	Target   App    `json:"target,omitempty"`
	Active   App    `json:"active,omitempty"`
}

const eventLimit = 10000

func (t *transaction) attempt(r Request) {
	action := "launch"
	switch {
	case r.newChat:
		action = "new_chat"
	case r.App.Mac():
		action = "window"
	case r.App.Browser() || r.Owner != "":
		action = "chat"
	}
	t.record(Event{Kind: "switch", At: t.now, Target: r.App, Action: action})
}

func (t *transaction) record(e Event) {
	if !t.config.Privacy.Analytics {
		return
	}
	e.Count = len(t.Sessions)
	if !t.config.activity() {
		e.Action, e.Target = "", ""
	} else if e.Kind != "focus" {
		if e.Action == "" {
			e.Action = e.Kind
		}
		if e.Count == 1 && (e.Kind == "switch" || e.Kind == "park") {
			e.Active = t.Sessions[0].App
		}
	}
	t.Events = append(t.Events, e)
	if len(t.Events) > eventLimit {
		t.Events = t.Events[len(t.Events)-eventLimit:]
	}
}

type Bucket struct {
	Period    string `json:"period"`
	Started   int    `json:"started"`
	Ended     int    `json:"ended"`
	Attempts  int    `json:"attempted_switches"`
	Overrides int    `json:"overrides"`
	Parked    int    `json:"parked"`
	Peak      int    `json:"peak_concurrent"`
	Duration  int64  `json:"session_ms"`
	Focus     int64  `json:"focus_ms"`
	Short     int    `json:"under_5m"`
	Medium    int    `json:"5m_to_under_30m"`
	Long      int    `json:"30m_to_under_1h"`
	Extended  int    `json:"at_least_1h"`
}

type Report struct {
	Enabled  bool     `json:"analytics_enabled"`
	Detailed bool     `json:"activity_enabled"`
	Current  int      `json:"current_concurrent"`
	Total    Bucket   `json:"total"`
	Daily    []Bucket `json:"daily_utc"`
	Weekly   []Bucket `json:"weekly_iso_utc"`
	Actions  []Action `json:"actions,omitempty"`
}

func (s Store) Stats(clear bool) (result Report, err error) {
	return s.report(clear, 0)
}

// Aggregate exports stay aggregate even when the user enables Activity.
func (s Store) report(clear bool, rows int) (result Report, err error) {
	err = s.check(func(t *transaction) error {
		if clear {
			t.Events = nil
			t.MeasuredFocus = false
			for i := range t.Sessions {
				t.Sessions[i].Measured = false
			}
		}
		result.Enabled = t.config.Privacy.Analytics
		result.Detailed = t.config.activity()
		result.Current = len(t.Sessions)
		result.Total.Period = "total"
		days, weeks := map[string]*Bucket{}, map[string]*Bucket{}
		for _, e := range t.Events {
			result.add(days, weeks, e)
		}
		if t.MeasuredFocus {
			result.add(days, weeks, Event{At: t.now, Kind: "focus", Count: result.Current, Duration: max(0, t.now-t.FocusStart)})
		}
		for i := len(t.Events) - 1; i >= 0 && len(result.Actions) < rows; i-- {
			if e := t.Events[i]; e.Action != "" {
				a := Action{e.At, e.Action, e.Target.Name(), e.Active.Name(), e.Count}
				if a.Label() != "" {
					result.Actions = append(result.Actions, a)
				}
			}
		}
		result.Daily = sorted(days)
		result.Weekly = sorted(weeks)
		return nil
	})
	return
}

func sorted(values map[string]*Bucket) []Bucket {
	rows := make([]Bucket, 0, len(values))
	for _, v := range values {
		rows = append(rows, *v)
	}
	slices.SortFunc(rows, func(a, b Bucket) int { return cmp.Compare(a.Period, b.Period) })
	return rows
}

func bucket(m map[string]*Bucket, k string) *Bucket {
	if m[k] == nil {
		m[k] = &Bucket{Period: k}
	}
	return m[k]
}

func (r *Report) add(days, weeks map[string]*Bucket, e Event) {
	// Split focus intervals at midnight. Completed session durations, unlike
	// focus time, are attributed to the day of exit for histogram consistency.
	at := e.At
	if e.Kind == "focus" {
		at = e.At - min(e.Duration, 30*86400000)
	}
	for {
		date := time.UnixMilli(at).UTC()
		y, w := date.ISOWeek()
		next := min(e.At, date.Truncate(24*time.Hour).Add(24*time.Hour).UnixMilli())
		for _, b := range []*Bucket{&r.Total, bucket(days, date.Format(time.DateOnly)), bucket(weeks, fmt.Sprintf("%04d-W%02d", y, w))} {
			if e.Kind != "focus" {
				b.Peak = max(b.Peak, e.Count)
			}
			switch e.Kind {
			case "start":
				b.Started++
			case "switch":
				b.Attempts++
			case "override":
				b.Overrides++
			case "park":
				b.Parked++
			case "end":
				b.Ended++
				b.Duration += e.Duration
				switch {
				case e.Duration < 300000:
					b.Short++
				case e.Duration < 1800000:
					b.Medium++
				case e.Duration < 3600000:
					b.Long++
				default:
					b.Extended++
				}
			case "focus":
				b.Focus += next - at
			}
		}
		if next >= e.At || next <= at {
			break
		}
		at = next
	}
}

func (r Report) CSV(out io.Writer) error {
	w := csv.NewWriter(out)
	if err := w.Write([]string{"period_utc", "started", "ended", "attempted_switches", "overrides", "peak_concurrent", "session_ms", "focus_ms", "under_5m", "5m_to_under_30m", "30m_to_under_1h", "at_least_1h", "current_concurrent", "parked"}); err != nil {
		return err
	}
	for _, rows := range [][]Bucket{{r.Total}, r.Daily, r.Weekly} {
		for _, b := range rows {
			row := []string{b.Period}
			for _, n := range []int64{int64(b.Started), int64(b.Ended), int64(b.Attempts), int64(b.Overrides), int64(b.Peak), b.Duration, b.Focus, int64(b.Short), int64(b.Medium), int64(b.Long), int64(b.Extended)} {
				row = append(row, strconv.FormatInt(n, 10))
			}
			current := ""
			if b.Period == "total" {
				current = strconv.Itoa(r.Current)
			}
			if err := w.Write(append(row, current, strconv.Itoa(b.Parked))); err != nil {
				return err
			}
		}
	}
	w.Flush()
	return w.Error()
}
