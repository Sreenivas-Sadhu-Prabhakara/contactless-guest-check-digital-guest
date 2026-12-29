package register

import (
	"testing"
	"time"
)

func mustApp(t *testing.T, entries []Entry, cand Entry, now time.Time) []Entry {
	t.Helper()
	e, _, err := Append(entries, cand, now)
	if err != nil {
		t.Fatalf("append %s refused: %v", cand.Kind, err)
	}
	return append(entries, e)
}

func foreignStay() Stay {
	s := sampleStay()
	s.Name = "Lena Fischer"
	s.Nationality = "Germany"
	s.IndianCitizen = "no"
	s.IDType = "Passport"
	s.IDNumber = "C01X23456"
	s.ArrivedAt = "2026-12-29T09:00:00Z"
	return s
}

// TestDeadlineRunsFromArrivalNotRecordingTime: the 24-hour clock must run from
// when the guest arrived, not from when the entry was typed.
func TestDeadlineRunsFromArrivalNotRecordingTime(t *testing.T) {
	// Arrived 09:00; recorded three hours later. Deadline must be 09:00 + 24h.
	recorded := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	entries := mustApp(t, nil, Entry{Kind: KindStay, Stay: ptrStay(foreignStay())}, recorded)
	st := Replay(entries, recorded)
	g := st.Stays[0]
	if !g.Arrival.Required {
		t.Fatal("a foreign guest's arrival report was not marked required")
	}
	wantDue, _ := time.Parse(time.RFC3339, "2026-12-30T09:00:00Z")
	gotDue, _ := ParseInstant(g.Arrival.Deadline.Due)
	if !gotDue.Equal(wantDue) {
		t.Fatalf("deadline due %s, want %s (it was worked out from the recording time, not the arrival)", g.Arrival.Deadline.Due, wantDue.Format(time.RFC3339))
	}
	if g.Arrival.Deadline.Overdue {
		t.Fatal("the deadline shows overdue when there are still hours to go")
	}
}

// TestDeadlineGoesOverdue: a day later the same report is overdue.
func TestDeadlineGoesOverdue(t *testing.T) {
	recorded := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	entries := mustApp(t, nil, Entry{Kind: KindStay, Stay: ptrStay(foreignStay())}, recorded)
	later := time.Date(2026, 12, 31, 10, 0, 0, 0, time.UTC)
	g := Replay(entries, later).Stays[0]
	if !g.Arrival.Deadline.Overdue {
		t.Fatal("a report past its deadline was not reported overdue")
	}
}

// TestPreparedIsNotFiled: a reportable guest with no Form III record is NOT
// filed; recording the portal reference marks it filed, and never before.
func TestPreparedIsNotFiled(t *testing.T) {
	now := baseNow()
	entries := mustApp(t, nil, Entry{Kind: KindStay, Stay: ptrStay(foreignStay())}, now)
	g := Replay(entries, now).Stays[0]
	if g.Arrival.Filed {
		t.Fatal("a guest with no Form III record was shown as filed — the exact false-reassurance this tool must not give")
	}
	// Record the portal reference.
	entries = mustApp(t, entries, Entry{Kind: KindFormIII, FormIII: &FormIII{Stay: 1, Phase: "arrival", Reference: "FRRO/2026/12345", FiledAt: now.Format(time.RFC3339)}}, now)
	g = Replay(entries, now).Stays[0]
	if !g.Arrival.Filed || g.Arrival.Reference != "FRRO/2026/12345" {
		t.Fatalf("recording the portal reference did not mark the arrival report filed: %+v", g.Arrival)
	}
}

// TestFormIIIWithoutReferenceRefused: a filing with no reference is not a filing.
func TestFormIIIWithoutReferenceRefused(t *testing.T) {
	now := baseNow()
	entries := mustApp(t, nil, Entry{Kind: KindStay, Stay: ptrStay(foreignStay())}, now)
	if _, _, err := Append(entries, Entry{Kind: KindFormIII, FormIII: &FormIII{Stay: 1, Phase: "arrival", Reference: "  "}}, now); err == nil {
		t.Fatal("a Form III record with no portal reference was accepted")
	}
}

// TestLateGuestStillRecorded: a guest whose report is already overdue must
// still be recordable — refusing the entry would be worse than being late.
func TestLateGuestStillRecorded(t *testing.T) {
	s := foreignStay()
	s.ArrivedAt = "2026-12-20T09:00:00Z" // nine days before 'now'
	now := baseNow()
	entries, _, err := Append(nil, Entry{Kind: KindStay, Stay: &s}, now)
	_ = entries
	if err != nil {
		t.Fatalf("a late (overdue) foreign guest could not be recorded: %v", err)
	}
}

// TestCorrectionIsAppendOnlyAndReplayOrderIndependent: a correction is a new
// entry; whether it is recorded before or after a later departure, the derived
// state is the same (trap: a stored running total vs replay).
func TestCorrectionIsAppendOnlyAndReplayOrderIndependent(t *testing.T) {
	now := baseNow()
	build := func(correctionFirst bool) *StayState {
		entries := mustApp(t, nil, Entry{Kind: KindStay, Stay: ptrStay(foreignStay())}, now)
		correction := Entry{Kind: KindStay, Supersedes: 1, Reason: "guest is actually an Indian citizen", Stay: ptrStay(func() Stay {
			s := foreignStay()
			s.IndianCitizen = "yes"
			s.Nationality = "India"
			s.IDType = "Aadhaar"
			s.IDNumber = "XXXX-1234"
			return s
		}())}
		departure := Entry{Kind: KindDeparture, Departure: &Departure{Stay: 1, DepartedAt: "2026-12-29T11:00:00Z"}}
		if correctionFirst {
			entries = mustApp(t, entries, correction, now)
			entries = mustApp(t, entries, departure, now)
		} else {
			entries = mustApp(t, entries, departure, now)
			entries = mustApp(t, entries, correction, now)
		}
		return Replay(entries, now).Stays[0]
	}
	a := build(true)
	b := build(false)
	if a.Report.Code != b.Report.Code || a.Report.Code != RNotReportable {
		t.Fatalf("replay order changed the verdict: correction-first %q, departure-first %q", a.Report.Code, b.Report.Code)
	}
	if a.Status != b.Status || a.Status != StDeparted {
		t.Fatalf("replay order changed the status: %q vs %q", a.Status, b.Status)
	}
	if !a.Corrected || !b.Corrected {
		t.Fatal("the corrected stay is not marked corrected")
	}
}

// TestVoidRemovesFromDerivedState: a voided stay is not in the register view.
func TestVoidRemovesFromDerivedState(t *testing.T) {
	now := baseNow()
	entries := mustApp(t, nil, Entry{Kind: KindStay, Stay: ptrStay(foreignStay())}, now)
	entries = mustApp(t, entries, Entry{Kind: KindStay, Supersedes: 1, Void: true, Reason: "guest never arrived"}, now)
	if n := len(Replay(entries, now).Stays); n != 0 {
		t.Fatalf("a voided stay still appears in the register view (%d stays)", n)
	}
	if len(entries) != 2 {
		t.Fatal("voiding deleted an entry instead of appending one — the register is not append-only")
	}
}

// TestWindowSnapshotSurvivesASettingsChange: changing the reporting window in
// settings must not move a past stay's deadline (trap 15: the governing value
// is snapshotted into the hashed entry).
func TestWindowSnapshotSurvivesASettingsChange(t *testing.T) {
	now := baseNow()
	var entries []Entry
	entries = mustApp(t, entries, Entry{Kind: KindSettings, Settings: &Settings{ArrivalWindow: 24, DepartWindow: 24, RetentionDays: 365}}, now)
	entries = mustApp(t, entries, Entry{Kind: KindStay, Stay: ptrStay(foreignStay())}, now)
	// Later, someone relaxes the window to 72 hours.
	entries = mustApp(t, entries, Entry{Kind: KindSettings, Settings: &Settings{ArrivalWindow: 72, DepartWindow: 72, RetentionDays: 365}}, now)
	g := Replay(entries, now).Stays[0]
	if g.Stay.ArrivalWindow != 24 {
		t.Fatalf("the stay's window was rewritten to %d; a later settings change relaxed a past deadline", g.Stay.ArrivalWindow)
	}
	wantDue, _ := time.Parse(time.RFC3339, "2026-12-30T09:00:00Z")
	gotDue, _ := ParseInstant(g.Arrival.Deadline.Due)
	if !gotDue.Equal(wantDue) {
		t.Fatalf("deadline moved to %s after the settings change; want the original %s", g.Arrival.Deadline.Due, wantDue.Format(time.RFC3339))
	}
}

// TestPresentOnDateUsesOverlapNotCheckinDate: an inspector asking about a day
// must see a guest who arrived earlier and is still staying.
func TestPresentOnDateUsesOverlapNotCheckinDate(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	s := foreignStay()
	s.ArrivedAt = "2026-12-20T14:00:00Z" // arrived nine days before, still here
	entries := mustApp(t, nil, Entry{Kind: KindStay, Stay: &s}, now)
	st := Replay(entries, now)

	if got := st.On("2026-12-29"); len(got) != 1 {
		t.Fatalf("a guest present on 29 Dec (arrived 20 Dec, still staying) was missed: %d found", len(got))
	}
	if got := st.On("2026-12-19"); len(got) != 0 {
		t.Fatalf("a guest showed as present the day before arrival: %d found", len(got))
	}
}

// TestDepartedGuestPresenceInterval: a departed guest is present between
// arrival and departure, and not after.
func TestDepartedGuestPresenceInterval(t *testing.T) {
	now := time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)
	s := foreignStay()
	s.ArrivedAt = "2026-12-20T14:00:00Z"
	entries := mustApp(t, nil, Entry{Kind: KindStay, Stay: &s}, now)
	entries = mustApp(t, entries, Entry{Kind: KindDeparture, Departure: &Departure{Stay: 1, DepartedAt: "2026-12-22T08:00:00Z"}}, now)
	st := Replay(entries, now)
	if len(st.On("2026-12-21")) != 1 {
		t.Fatal("a departed guest was missed on a day inside the stay")
	}
	if len(st.On("2026-12-23")) != 0 {
		t.Fatal("a departed guest showed as present after departure")
	}
}

// TestFindFoldsNameAndId: a loosely typed search still finds the guest.
func TestFindFoldsNameAndId(t *testing.T) {
	now := baseNow()
	entries := mustApp(t, nil, Entry{Kind: KindStay, Stay: ptrStay(sampleStay())}, now) // "Asha Rao"
	st := Replay(entries, now)
	for _, q := range []string{"asha", "ASHA RAO", "a.rao", "rao"} {
		if len(st.Find(q)) != 1 {
			t.Fatalf("search %q did not find the guest", q)
		}
	}
	if len(st.Find("ben")) != 0 {
		t.Fatal("search matched a name that is not on the register")
	}
}

// TestFilingForNotReportableGuestWarns: recording a Form III for an Indian
// citizen is allowed but flagged, so it is not done by mistake.
func TestFilingForNotReportableGuestWarns(t *testing.T) {
	now := baseNow()
	entries := mustApp(t, nil, Entry{Kind: KindStay, Stay: ptrStay(sampleStay())}, now) // Indian citizen
	entries = mustApp(t, entries, Entry{Kind: KindFormIII, FormIII: &FormIII{Stay: 1, Phase: "arrival", Reference: "X1"}}, now)
	warned := false
	for _, p := range Replay(entries, now).Problems {
		if p.Seq == 2 && p.Severity == SevWarn {
			warned = true
		}
	}
	if !warned {
		t.Fatal("a Form III filed for a non-reportable guest was not flagged")
	}
}

// TestDoubleDepartureRefused: a guest cannot depart twice.
func TestDoubleDepartureRefused(t *testing.T) {
	now := baseNow()
	entries := mustApp(t, nil, Entry{Kind: KindStay, Stay: ptrStay(foreignStay())}, now)
	entries = mustApp(t, entries, Entry{Kind: KindDeparture, Departure: &Departure{Stay: 1, DepartedAt: "2026-12-29T11:00:00Z"}}, now)
	if _, _, err := Append(entries, Entry{Kind: KindDeparture, Departure: &Departure{Stay: 1, DepartedAt: "2026-12-29T11:30:00Z"}}, now); err == nil {
		t.Fatal("a guest was allowed to depart twice")
	}
}
