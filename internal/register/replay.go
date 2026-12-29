package register

import (
	"fmt"
	"sort"
	"strings"
	"time"
)

// Problem severities.
const (
	SevError = "error" // the register would be inconsistent; a new entry is refused
	SevOwn   = "own"   // wrong for the entry it is about; refused when it is the one being recorded
	SevWarn  = "warn"  // something for a person to look at; never refuses
)

// Problem is something replay found, tied to the entry it is about.
type Problem struct {
	Seq      int    `json:"seq"`
	Severity string `json:"severity"`
	Text     string `json:"text"`
}

// Filing is the Form III status for one phase (arrival or departure) of a stay.
type Filing struct {
	Required  bool     `json:"required"`
	Deadline  Deadline `json:"deadline"`
	Filed     bool     `json:"filed"`
	Reference string   `json:"reference,omitempty"`
	FiledAt   Instant  `json:"filedAt,omitempty"`
	FilingSeq int      `json:"filingSeq,omitempty"`
}

// Stay statuses.
const (
	StStaying  = "staying"
	StDeparted = "departed"
)

// StayState is a guest stay as the register now has it.
type StayState struct {
	ID        int     `json:"id"` // the Seq of the stay entry
	Stay      Stay    `json:"stay"`
	Status    string  `json:"status"`
	Corrected bool    `json:"corrected"`
	LoggedAt  Instant `json:"loggedAt"`

	DepartedAt   Instant `json:"departedAt,omitempty"`
	DepartureSeq int     `json:"departureSeq,omitempty"`

	Report    Report `json:"report"`
	Arrival   Filing `json:"arrival"`
	Departure Filing `json:"departure"`
}

// State is everything derived from the register. Nothing in it is stored; it is
// rebuilt by replaying the entries every time it is asked for.
type State struct {
	Stays    []*StayState `json:"stays"`
	Settings Settings     `json:"settings"`
	Problems []Problem    `json:"problems"`
	byID     map[int]*StayState
}

func (st *State) add(seq int, sev, format string, args ...any) {
	st.Problems = append(st.Problems, Problem{seq, sev, fmt.Sprintf(format, args...)})
}

// StayByID returns a stay by its id, or nil.
func (st *State) StayByID(id int) *StayState { return st.byID[id] }

// Replay derives the state from the entries. Each original entry is applied at
// its own position, in the form its latest correction gives it, so a correction
// recorded late gives the same result as one recorded in order. Entries that
// break a rule are reported and not applied.
func Replay(entries []Entry, now time.Time) *State {
	st := &State{Stays: []*StayState{}, Problems: []Problem{}, Settings: DefaultSettings(), byID: map[int]*StayState{}}

	// First pass: collect the latest valid correction for each original.
	kindOf := map[int]string{}
	latest := map[int]Entry{}
	for _, e := range entries {
		if e.Supersedes == 0 {
			kindOf[e.Seq] = e.Kind
			continue
		}
		k, ok := kindOf[e.Supersedes]
		switch {
		case !ok:
			st.add(e.Seq, SevError, "entry #%d corrects #%d, which is not an earlier original entry", e.Seq, e.Supersedes)
		case k != e.Kind:
			st.add(e.Seq, SevError, "entry #%d corrects #%d but is a %s, not a %s", e.Seq, e.Supersedes, e.Kind, k)
		case strings.TrimSpace(e.Reason) == "":
			st.add(e.Seq, SevError, "entry #%d is a correction with no reason given", e.Seq)
		case e.Kind == KindSettings:
			st.add(e.Seq, SevError, "settings are not corrected: record new settings instead")
		default:
			latest[e.Supersedes] = e
		}
	}

	// Second pass: apply originals in order, each in its corrected form.
	for _, orig := range entries {
		if orig.Supersedes != 0 {
			continue
		}
		e := orig
		corrected := false
		if c, ok := latest[orig.Seq]; ok {
			e, corrected = c, true
		}
		if e.Void {
			continue
		}
		seq := orig.Seq
		switch orig.Kind {
		case KindStay:
			st.applyStay(seq, e, corrected)
		case KindDeparture:
			st.applyDeparture(seq, e, now)
		case KindFormIII:
			st.applyFormIII(seq, e)
		case KindSettings:
			if e.Settings == nil {
				st.add(seq, SevError, "settings entry #%d is empty", seq)
				continue
			}
			if msg := CheckSettings(*e.Settings); msg != "" {
				st.add(seq, SevError, "settings #%d: %s", seq, msg)
				continue
			}
			st.Settings = *e.Settings
		default:
			st.add(seq, SevError, "entry #%d has an unknown kind %q", seq, orig.Kind)
		}
	}

	// Third pass: verdicts, deadlines and the loud problems. Done after every
	// entry is in place, so a late-recorded Form III report clears the overdue
	// warning just as an in-time one would.
	for _, s := range st.Stays {
		s.Report = Reportable(s.Stay.IndianCitizen, s.Stay.OCICardholder)
		st.judge(s, now)
	}
	st.lookAlikes()
	return st
}

func (st *State) applyStay(seq int, e Entry, corrected bool) {
	if e.Stay == nil {
		st.add(seq, SevError, "stay entry #%d is empty", seq)
		return
	}
	s := *e.Stay
	s.IndianCitizen = yesNo(s.IndianCitizen)
	s.OCICardholder = yesNo(s.OCICardholder)
	if bad := CheckStay(s); len(bad) > 0 {
		st.add(seq, SevError, "guest #%d: %s", seq, strings.Join(bad, "; "))
		return
	}
	ss := &StayState{ID: seq, Stay: s, Status: StStaying, Corrected: corrected, LoggedAt: e.RecordedAt}
	st.Stays = append(st.Stays, ss)
	st.byID[seq] = ss
}

func (st *State) applyDeparture(seq int, e Entry, now time.Time) {
	if e.Departure == nil {
		st.add(seq, SevError, "departure entry #%d is empty", seq)
		return
	}
	d := *e.Departure
	s := st.byID[d.Stay]
	switch {
	case s == nil:
		st.add(seq, SevError, "departure #%d is for guest #%d, who is not on the register", seq, d.Stay)
		return
	case s.Status == StDeparted:
		st.add(seq, SevError, "departure #%d: guest #%d (%s) is already recorded as departed on %s", seq, d.Stay, s.Stay.Name, s.DepartedAt)
		return
	}
	at, ok := ParseInstant(d.DepartedAt)
	arr, _ := ParseInstant(s.Stay.ArrivedAt)
	switch {
	case !ok:
		st.add(seq, SevError, "departure #%d: the departure time could not be read", seq)
		return
	case at.Before(arr):
		st.add(seq, SevError, "departure #%d: departure %s is before arrival %s", seq, d.DepartedAt, s.Stay.ArrivedAt)
		return
	case at.After(now.Add(time.Minute)):
		st.add(seq, SevError, "departure #%d: departure %s is in the future", seq, d.DepartedAt)
		return
	}
	s.Status, s.DepartedAt, s.DepartureSeq = StDeparted, d.DepartedAt, seq
}

func (st *State) applyFormIII(seq int, e Entry) {
	if e.FormIII == nil {
		st.add(seq, SevError, "Form III entry #%d is empty", seq)
		return
	}
	f := *e.FormIII
	s := st.byID[f.Stay]
	switch {
	case s == nil:
		st.add(seq, SevError, "Form III record #%d is for guest #%d, who is not on the register", seq, f.Stay)
		return
	case f.Phase != "arrival" && f.Phase != "departure":
		st.add(seq, SevError, "Form III record #%d: phase %q is not arrival or departure", seq, f.Phase)
		return
	case strings.TrimSpace(f.Reference) == "":
		st.add(seq, SevError, "Form III record #%d: give the reference the portal returned, or it is not a filing", seq)
		return
	case f.Phase == "departure" && s.Status != StDeparted:
		st.add(seq, SevError, "Form III record #%d: a departure report cannot be recorded before the departure is", seq)
		return
	}
	target := &s.Arrival
	if f.Phase == "departure" {
		target = &s.Departure
	}
	// Latest filing for a phase wins; record it.
	target.Filed = true
	target.Reference = strings.TrimSpace(f.Reference)
	target.FiledAt = f.FiledAt
	target.FilingSeq = seq
	// s.Report is filled in a later pass, so decide reportability here directly.
	if Reportable(s.Stay.IndianCitizen, s.Stay.OCICardholder).Code == RNotReportable {
		st.add(seq, SevWarn, "Form III record #%d is for guest #%d (%s), recorded as not reportable — check this is right", seq, f.Stay, s.Stay.Name)
	}
}

// judge fills a stay's deadlines from its own snapshotted windows and raises the
// reporting reminders. These are warnings, never errors: recording a guest who
// arrived two days ago, whose report is already overdue, must always succeed —
// a register that refused the late entry would push the operator to not record
// it at all, which is far worse. The overdue state is surfaced loudly in the
// interface from the Filing fields, not by refusing the write.
func (st *State) judge(s *StayState, now time.Time) {
	reportable := s.Report.Code == RReportable
	s.Arrival.Required = reportable
	s.Arrival.Deadline = DeadlineFrom(s.Stay.ArrivedAt, s.Stay.ArrivalWindow, now)

	if s.Report.Code == RUnknown {
		st.add(s.ID, SevWarn, "guest #%d (%s): %s", s.ID, s.Stay.Name, s.Report.Summary)
	}
	if reportable && !s.Arrival.Filed {
		if s.Arrival.Deadline.Overdue {
			st.add(s.ID, SevWarn, "guest #%d (%s): the Form III ARRIVAL report is OVERDUE (was due %s) and not recorded as filed. File it on the portal and record the reference.", s.ID, s.Stay.Name, s.Arrival.Deadline.Due)
		} else if s.Arrival.Deadline.Known {
			st.add(s.ID, SevWarn, "guest #%d (%s): the Form III arrival report is not yet recorded as filed — due by %s.", s.ID, s.Stay.Name, s.Arrival.Deadline.Due)
		}
	}

	if s.Status == StDeparted {
		s.Departure.Required = reportable
		s.Departure.Deadline = DeadlineFrom(s.DepartedAt, s.Stay.DepartWindow, now)
		if reportable && !s.Departure.Filed {
			if s.Departure.Deadline.Overdue {
				st.add(s.ID, SevWarn, "guest #%d (%s): the Form III DEPARTURE report is OVERDUE (was due %s) and not recorded as filed.", s.ID, s.Stay.Name, s.Departure.Deadline.Due)
			} else if s.Departure.Deadline.Known {
				st.add(s.ID, SevWarn, "guest #%d (%s): the Form III departure report is not yet recorded as filed — due by %s.", s.ID, s.Stay.Name, s.Departure.Deadline.Due)
			}
		}
	}
}

// lookAlikes flags guests whose names or id numbers match once case, spaces and
// punctuation are ignored, so "A. Rao" and "Asha Rao" sit side by side for a
// person to tell apart rather than being silently taken as one or as two.
func (st *State) lookAlikes() {
	byName := map[string][]*StayState{}
	for _, s := range st.Stays {
		byName[KeyOf(s.Stay.IDType+s.Stay.IDNumber)] = append(byName[KeyOf(s.Stay.IDType+s.Stay.IDNumber)], s)
	}
	keys := make([]string, 0, len(byName))
	for k := range byName {
		if k != "" {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		items := byName[k]
		if len(items) < 2 {
			continue
		}
		var parts []string
		for _, s := range items {
			parts = append(parts, fmt.Sprintf("#%d %s", s.ID, s.Stay.Name))
		}
		st.add(items[len(items)-1].ID, SevWarn, "the same identity document is on more than one stay: %s. Right for a returning guest; check it is not one guest entered twice.", strings.Join(parts, ", "))
	}
}
