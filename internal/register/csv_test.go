package register

import (
	"bytes"
	"strings"
	"testing"
)

// TestCSVDoesNotClearAnUndeterminedGuest: a guest whose citizenship is not
// stated has an undetermined reportability, so the exported register must never
// print the reassuring "not required" in its Form III columns — that would be
// the false-negative this tool exists to prevent. The on-screen view already
// flags it; the CSV (what an inspector carries) must not read as all clear.
func TestCSVDoesNotClearAnUndeterminedGuest(t *testing.T) {
	now := baseNow()
	s := sampleStay()
	s.Name = "Unsure Person"
	s.IndianCitizen = "" // not stated
	s.OCICardholder = ""
	entries := mustApp(t, nil, Entry{Kind: KindStay, Stay: ptrStay(s)}, now)
	st := Replay(entries, now)

	var buf bytes.Buffer
	if err := WriteCSV(&buf, st.Stays); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	// The reportability column must carry the undetermined code.
	if !strings.Contains(out, RUnknown) {
		t.Fatalf("CSV does not mark the guest's reportability as unknown:\n%s", out)
	}
	// The Form III columns for this guest must not read "not required".
	line := ""
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "Unsure Person") {
			line = l
		}
	}
	if line == "" {
		t.Fatal("the undetermined guest is missing from the CSV")
	}
	if strings.Contains(line, "not required") {
		t.Fatalf("an undetermined guest's Form III reads the reassuring \"not required\":\n%s", line)
	}
	if !strings.Contains(line, "undetermined") {
		t.Fatalf("an undetermined guest's Form III is not marked undetermined:\n%s", line)
	}
}

// TestCSVStillClearsAGenuinelyNotReportableGuest: an Indian citizen who is not
// an OCI cardholder genuinely needs no Form III, so "not required" is correct
// and must be kept — the fix above must not blanket every row as undetermined.
func TestCSVStillClearsAGenuinelyNotReportableGuest(t *testing.T) {
	now := baseNow()
	entries := mustApp(t, nil, Entry{Kind: KindStay, Stay: ptrStay(sampleStay())}, now) // Indian citizen
	st := Replay(entries, now)
	var buf bytes.Buffer
	if err := WriteCSV(&buf, st.Stays); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(buf.String(), "not required") {
		t.Fatalf("a genuinely not-reportable guest lost its \"not required\" cell:\n%s", buf.String())
	}
}
