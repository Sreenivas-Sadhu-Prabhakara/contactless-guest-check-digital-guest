package register

import (
	"encoding/json"
	"testing"
	"time"
)

// A register that calls itself tamper-evident must actually detect tampering.
// These tests prove the hash chain finds a changed byte, a removed entry and a
// reordered one, and that the format tag keeps old entries verifying.

func baseNow() time.Time { return time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC) }

func sampleStay() Stay {
	return Stay{
		Name: "Asha Rao", Address: "12 MG Road, Mysuru", Nationality: "India",
		IndianCitizen: "yes", OCICardholder: "no", IDType: "Aadhaar", IDNumber: "XXXX-1234",
		Purpose: "Tourism", ArrivedAt: "2026-12-29T09:00:00Z",
	}
}

func seal2() []Entry {
	now := baseNow()
	e1, _, err := Append(nil, Entry{Kind: KindStay, Stay: ptrStay(sampleStay())}, now)
	if err != nil {
		panic(err)
	}
	s2 := sampleStay()
	s2.Name = "Ben Costa"
	s2.IDNumber = "XXXX-9999"
	e2, _, err := Append([]Entry{e1}, Entry{Kind: KindStay, Stay: ptrStay(s2)}, now)
	if err != nil {
		panic(err)
	}
	return []Entry{e1, e2}
}

func ptrStay(s Stay) *Stay { return &s }

func TestVerifyAcceptsAnIntactChain(t *testing.T) {
	if br := Verify(seal2()); br != nil {
		t.Fatalf("an intact chain was reported broken at #%d: %s", br.Seq, br.Why)
	}
}

func TestVerifyCatchesAChangedEntry(t *testing.T) {
	entries := seal2()
	// Round-trip through JSON as the file would, then change a saved byte.
	raw, _ := json.Marshal(entries)
	var back []Entry
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	back[0].Stay.Name = "Someone Else" // the exact attack: edit a saved record
	br := Verify(back)
	if br == nil {
		t.Fatal("a changed guest name was not detected")
	}
	if br.Index != 0 {
		t.Fatalf("the break was reported at index %d, not 0", br.Index)
	}
}

func TestVerifyCatchesARemovedEntry(t *testing.T) {
	entries := seal2()
	br := Verify(entries[1:]) // drop the first entry
	if br == nil {
		t.Fatal("removing the first entry was not detected")
	}
}

func TestVerifyCatchesAReorder(t *testing.T) {
	entries := seal2()
	swapped := []Entry{entries[1], entries[0]}
	if Verify(swapped) == nil {
		t.Fatal("reordering the entries was not detected")
	}
}

func TestVerifyRejectsAnUnknownFormatTag(t *testing.T) {
	entries := seal2()
	entries[1].Format = "guest-register-entry-v2"
	br := Verify(entries)
	if br == nil || br.Index != 1 {
		t.Fatalf("an unknown format tag was not reported at the right entry: %+v", br)
	}
}

func TestHashIsStableForTheSameContent(t *testing.T) {
	s := sampleStay()
	e := Entry{Format: EntryFormat, Seq: 1, RecordedAt: "2026-12-29T12:00:00Z", Kind: KindStay, Stay: &s}
	if HashOf(e) != HashOf(e) {
		t.Fatal("HashOf is not deterministic for the same entry")
	}
}
