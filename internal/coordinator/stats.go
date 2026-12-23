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

// No session identifiers or app names enter the analytics history.
type Event struct {
	At       int64  `json:"at"`
	Kind     string `json:"event"`
	Count    int    `json:"concurrent"`
	Duration int64  `json:"duration_ms,omitempty"`
}

const eventLimit = 10000

func (t *transaction) record(kind string, at, duration int64) {
	if !t.config.Privacy.Analytics {
		return
	}
	t.Events = append(t.Events, Event{at, kind, len(t.Sessions), max(0, duration)})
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
	Peak      int    `json:"peak_concurrent"`
	Duration  int64  `json:"session_ms"`
	Focus     int64  `json:"focus_ms"`
	Short     int    `json:"under_5m"`
	Medium    int    `json:"5m_to_under_30m"`
	Long      int    `json:"30m_to_under_1h"`
	Extended  int    `json:"at_least_1h"`
}

type Report struct {
	Enabled bool     `json:"analytics_enabled"`
	Current int      `json:"current_concurrent"`
	Total   Bucket   `json:"total"`
	Daily   []Bucket `json:"daily_utc"`
	Weekly  []Bucket `json:"weekly_iso_utc"`
}

func (s Store) Stats(clear bool) (result Report, err error) {
	err = s.update(func(t *transaction) error {
		if clear {
			t.Events = nil
			t.MeasuredFocus = false
			for i := range t.Sessions {
				t.Sessions[i].Measured = false
			}
		}
		result.Enabled = t.config.Privacy.Analytics
		result.Current = len(t.Sessions)
		result.Total.Period = "total"
		days, weeks := map[string]*Bucket{}, map[string]*Bucket{}
		for _, e := range t.Events {
			result.add(days, weeks, e)
		}
		if t.MeasuredFocus {
			result.add(days, weeks, Event{t.now, "focus", result.Current, max(0, t.now-t.FocusStart)})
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
	if err := w.Write([]string{"period_utc", "started", "ended", "attempted_switches", "overrides", "peak_concurrent", "session_ms", "focus_ms", "under_5m", "5m_to_under_30m", "30m_to_under_1h", "at_least_1h", "current_concurrent"}); err != nil {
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
			if err := w.Write(append(row, current)); err != nil {
				return err
			}
		}
	}
	w.Flush()
	return w.Error()
}
