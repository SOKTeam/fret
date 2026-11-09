package queue

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Possible actions of a schedule window.
const (
	ActionClose = "close" // dock closed: no departure, running transfers go back to the queue
	ActionLimit = "limit" // reduced gauge during the window
	ActionNight = "night" // night slot: Overnight packages may leave
)

// Window is a window of the dock hours.
type Window struct {
	Days       []int  `json:"days"`       // ISO weekdays: 1 = Monday … 7 = Sunday
	Start      string `json:"start"`      // "HH:MM"
	End        string `json:"end"`        // "HH:MM"; before or equal to Start: the window runs past midnight
	Action     string `json:"action"`     // close | limit | night
	SpeedLimit int64  `json:"speedLimit"` // for limit, bytes/s
}

// Effective is the dock state at a given time, once the dock hours are applied.
type Effective struct {
	Open       bool  `json:"open"`       // files may leave
	SpeedLimit int64 `json:"speedLimit"` // gauge in force, 0 = unlimited
	Night      bool  `json:"night"`      // Overnight packages may leave
	Scheduled  bool  `json:"scheduled"`  // a schedule window applies right now
}

func parseClock(s string) (int, error) {
	h, m, ok := strings.Cut(strings.TrimSpace(s), ":")
	if !ok {
		return 0, fmt.Errorf("invalid time %q (expected HH:MM)", s)
	}
	hh, err1 := strconv.Atoi(h)
	mm, err2 := strconv.Atoi(m)
	if err1 != nil || err2 != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 {
		return 0, fmt.Errorf("invalid time %q (expected HH:MM)", s)
	}
	return hh*60 + mm, nil
}

// validate checks a window.
func (w Window) validate() error {
	if len(w.Days) == 0 {
		return &SettingsError{"every schedule window needs at least one day"}
	}
	for _, d := range w.Days {
		if d < 1 || d > 7 {
			return &SettingsError{"invalid day in a schedule window (1 = Monday … 7 = Sunday)"}
		}
	}
	if _, err := parseClock(w.Start); err != nil {
		return &SettingsError{err.Error()}
	}
	if _, err := parseClock(w.End); err != nil {
		return &SettingsError{err.Error()}
	}
	switch w.Action {
	case ActionClose, ActionNight:
	case ActionLimit:
		if w.SpeedLimit < 64<<10 {
			return &SettingsError{"a window gauge must be at least 64 kB/s"}
		}
	default:
		return &SettingsError{"unknown action in a schedule window"}
	}
	return nil
}

// isoDay returns the ISO weekday (1 = Monday … 7 = Sunday).
func isoDay(t time.Time) int {
	d := int(t.Weekday())
	if d == 0 {
		return 7
	}
	return d
}

// active reports whether the window applies at time t (local time).
func (w Window) active(t time.Time) bool {
	start, err1 := parseClock(w.Start)
	end, err2 := parseClock(w.End)
	if err1 != nil || err2 != nil {
		return false
	}
	now := t.Hour()*60 + t.Minute()
	today := slices.Contains(w.Days, isoDay(t))
	if end > start {
		return today && now >= start && now < end
	}
	// Window running past midnight (or 24 h if start == end): its end belongs to the day after the given day.
	yesterday := slices.Contains(w.Days, isoDay(t.AddDate(0, 0, -1)))
	return (today && now >= start) || (yesterday && now < end)
}

// Evaluate applies the dock hours to the settings at time t.
func (s Settings) Evaluate(t time.Time) Effective {
	e := Effective{Open: s.Open, SpeedLimit: s.SpeedLimit, Night: true}
	hasNight := false
	night := false
	for _, w := range s.Schedule {
		if w.Action == ActionNight {
			hasNight = true
		}
		if !w.active(t) {
			continue
		}
		e.Scheduled = true
		switch w.Action {
		case ActionClose:
			e.Open = false
		case ActionLimit:
			if e.SpeedLimit == 0 || w.SpeedLimit < e.SpeedLimit {
				e.SpeedLimit = w.SpeedLimit
			}
		case ActionNight:
			night = true
		}
	}
	// Without any night slot, "Overnight" only means "after all the others".
	if hasNight {
		e.Night = night
	}
	return e
}
