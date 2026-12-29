package register

import "sort"

// A police inspection asks two kinds of question: everyone present on a given
// day, and a named guest. Both are answered here, and both have a trap.
//
// The day question is the dangerous one. A guest who checked in a week ago and
// is still here is present TODAY, even though their arrival date is not today —
// so matching on the arrival day alone would hide exactly the guest an
// inspector is standing in front of. Presence is judged by the whole interval a
// guest was on the premises, not by the check-in date.
//
// The name question folds case, spaces and punctuation, so "A. Rao" finds "a
// rao", and a partial name still matches.

// presence returns the first and last day a stay covers. The last day is "" for
// a guest who has not been recorded as departed — present from arrival onwards,
// with no known end.
func presence(s *StayState) (from, to Date) {
	from = DayOf(s.Stay.ArrivedAt)
	if from == "" {
		from = s.Stay.StayFrom
	}
	if s.Status == StDeparted {
		to = DayOf(s.DepartedAt)
	}
	return from, to
}

// presentOn reports whether a stay covers the calendar day d.
func presentOn(s *StayState, d Date) bool {
	from, to := presence(s)
	if from == "" || from > d {
		return false
	}
	return to == "" || to >= d
}

// overlaps reports whether a stay covers any day in [from, to].
func overlaps(s *StayState, from, to Date) bool {
	sf, stay := presence(s)
	if sf == "" {
		return false
	}
	if to != "" && sf > to {
		return false
	}
	if from != "" && stay != "" && stay < from {
		return false
	}
	return true
}

// On returns every stay present on the day d, worst-reporting first then by id.
func (st *State) On(d Date) []*StayState {
	var out []*StayState
	for _, s := range st.Stays {
		if presentOn(s, d) {
			out = append(out, s)
		}
	}
	return ordered(out)
}

// Range returns every stay overlapping [from, to]. A blank bound is open.
func (st *State) Range(from, to Date) []*StayState {
	var out []*StayState
	for _, s := range st.Stays {
		if overlaps(s, from, to) {
			out = append(out, s)
		}
	}
	return ordered(out)
}

// Find returns every stay whose name or id number contains the query, folded.
func (st *State) Find(query string) []*StayState {
	var out []*StayState
	for _, s := range st.Stays {
		if Contains(s.Stay.Name, query) || Contains(s.Stay.IDNumber, query) {
			out = append(out, s)
		}
	}
	return ordered(out)
}

func ordered(in []*StayState) []*StayState {
	sort.SliceStable(in, func(i, j int) bool { return in[i].ID < in[j].ID })
	if in == nil {
		return []*StayState{}
	}
	return in
}
