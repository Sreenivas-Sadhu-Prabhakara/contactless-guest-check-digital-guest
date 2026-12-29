package register

import (
	"fmt"
	"strings"
	"time"
)

// Two kinds of moment live in this tool and they must never be confused.
//
//   - A Date is a calendar day a person asserts: the day a guest expects to
//     leave, the day an inspector asks about. It has no time and no zone.
//   - An Instant is a point in time with a zone offset: the moment a guest
//     actually arrived, from which the 24-hour Form III clock runs. A deadline
//     worked out from a day instead of a moment would be up to a day wrong, and
//     a day is the whole of the window.
//
// RecordedAt (the machine clock when an entry was written) is a third thing
// again, kept separate from both, so a report deadline can never be worked out
// from when somebody got round to typing the entry in.

// Date is a calendar day, "YYYY-MM-DD".
type Date = string

// Instant is a moment in time in RFC 3339 form, e.g. "2026-12-29T14:30:00+05:30".
type Instant = string

const (
	isoDate    = "2006-01-02"
	isoInstant = time.RFC3339
)

// Today is the machine's local calendar day.
func Today(now time.Time) Date { return now.Format(isoDate) }

// CheckDate validates a typed calendar day. Blank is the zero value "", which
// is a meaningful "not given". A day after today's date is refused for the
// fields where it would be nonsense (the caller decides which).
func CheckDate(raw string) (Date, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	t, err := time.Parse(isoDate, s)
	if err != nil {
		return "", fmt.Errorf("date %q is not in YYYY-MM-DD form", raw)
	}
	// time.Parse normalises an impossible day instead of refusing it, so format
	// it back and compare.
	if t.Format(isoDate) != s {
		return "", fmt.Errorf("%q is not a real date", raw)
	}
	return s, nil
}

// CheckInstant validates a typed moment. Blank is refused: a moment that drives
// a legal deadline must be given, not guessed.
func CheckInstant(raw string) (Instant, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("a time is required")
	}
	t, err := time.Parse(isoInstant, s)
	if err != nil {
		// An <input type="datetime-local"> sends "2006-01-02T15:04" with no
		// zone; accept it in the machine's local zone rather than refusing a
		// moment a browser legitimately produced.
		t, err = time.ParseInLocation("2006-01-02T15:04", s, time.Local)
		if err != nil {
			t, err = time.ParseInLocation("2006-01-02T15:04:05", s, time.Local)
		}
		if err != nil {
			return "", fmt.Errorf("time %q is not a date and time", raw)
		}
	}
	return t.Format(isoInstant), nil
}

// ParseInstant reads an Instant back to a time.Time. A blank or unparseable
// value is reported, never silently treated as the zero time.
func ParseInstant(s Instant) (time.Time, bool) {
	if strings.TrimSpace(s) == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(isoInstant, s)
	if err != nil {
		return time.Time{}, false
	}
	return t, true
}

// Deadline is a report deadline worked out from an arrival or departure moment.
type Deadline struct {
	From      Instant `json:"from"`      // the moment the clock runs from
	Due       Instant `json:"due"`       // from + the window
	Known     bool    `json:"known"`     // false when From could not be read
	Overdue   bool    `json:"overdue"`   // now is past Due
	MinutesTo int64   `json:"minutesTo"` // minutes from now until Due; negative when overdue
}

// DeadlineFrom works out when a report is due: the moment plus a whole number
// of hours, judged against now. An unreadable moment yields Known=false rather
// than a reassuring deadline far in the future.
func DeadlineFrom(from Instant, hours int, now time.Time) Deadline {
	t, ok := ParseInstant(from)
	if !ok {
		return Deadline{From: from, Known: false}
	}
	due := t.Add(time.Duration(hours) * time.Hour)
	mins := int64(due.Sub(now) / time.Minute)
	return Deadline{
		From:      from,
		Due:       due.Format(isoInstant),
		Known:     true,
		Overdue:   now.After(due),
		MinutesTo: mins,
	}
}

// DaysBetween counts whole days from calendar day a to b.
func DaysBetween(a, b Date) int {
	ta, e1 := time.Parse(isoDate, a)
	tb, e2 := time.Parse(isoDate, b)
	if e1 != nil || e2 != nil {
		return 0
	}
	return int(tb.Sub(ta).Hours() / 24)
}

// DayOf is the calendar day an instant falls on, in its own zone. Used to place
// an arrival on the register's day view.
func DayOf(inst Instant) Date {
	t, ok := ParseInstant(inst)
	if !ok {
		return ""
	}
	return t.Format(isoDate)
}
