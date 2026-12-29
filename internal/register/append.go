package register

import (
	"errors"
	"strings"
	"time"
)

// Append records one new entry after entries. It numbers it, stamps it with the
// machine clock, snapshots the reporting windows in force into a new stay (so a
// later settings change cannot move a past deadline), seals it into the hash
// chain, and replays the register with it. If that brings a NEW error — or a
// new problem about the entry itself — nothing is recorded and the error says
// why. Other new problems come back as warnings to show.
func Append(entries []Entry, cand Entry, now time.Time) (Entry, []Problem, error) {
	before := Replay(entries, now)

	cand.Format = EntryFormat
	cand.Seq = len(entries) + 1
	cand.RecordedAt = now.Format(isoInstant)
	cand.Reason = strings.TrimSpace(cand.Reason)

	if cand.Supersedes < 0 {
		return Entry{}, nil, errors.New("a correction must name the entry it corrects")
	}
	if cand.Supersedes == 0 && (cand.Void || cand.Reason != "") {
		return Entry{}, nil, errors.New("only a correction can void an entry or carry a reason")
	}
	if cand.Void && cand.Supersedes == 0 {
		return Entry{}, nil, errors.New("say which entry is being voided")
	}

	// Snapshot the governing windows onto a stay so a later change cannot
	// rewrite the deadline it was judged against. A new stay takes the windows
	// in force now; a correction keeps the ORIGINAL stay's windows, so a
	// correction can never quietly relax a past deadline.
	if cand.Kind == KindStay && cand.Stay != nil && !cand.Void {
		if cand.Supersedes == 0 {
			cand.Stay.ArrivalWindow = before.Settings.ArrivalWindow
			cand.Stay.DepartWindow = before.Settings.DepartWindow
		} else if orig := findStay(entries, cand.Supersedes); orig != nil {
			cand.Stay.ArrivalWindow = orig.ArrivalWindow
			cand.Stay.DepartWindow = orig.DepartWindow
		}
	}

	prev := ""
	if len(entries) > 0 {
		prev = entries[len(entries)-1].Hash
	}
	cand = Seal(cand, prev)

	next := append(append([]Entry{}, entries...), cand)
	after := Replay(next, now)

	old := map[Problem]bool{}
	for _, p := range before.Problems {
		old[p] = true
	}
	own := cand.Seq
	if cand.Supersedes != 0 {
		own = cand.Supersedes
	}
	var refuse []string
	var warn []Problem
	for _, p := range after.Problems {
		if old[p] {
			continue
		}
		if p.Severity == SevError || (p.Severity == SevOwn && (p.Seq == own || p.Seq == cand.Seq)) {
			refuse = append(refuse, p.Text)
			continue
		}
		warn = append(warn, p)
	}
	if len(refuse) > 0 {
		return Entry{}, nil, errors.New("not recorded: " + strings.Join(refuse, "; "))
	}
	return cand, warn, nil
}

// findStay returns the stay payload of the original entry with the given seq.
func findStay(entries []Entry, seq int) *Stay {
	for _, e := range entries {
		if e.Seq == seq && e.Kind == KindStay && e.Stay != nil {
			return e.Stay
		}
	}
	return nil
}
