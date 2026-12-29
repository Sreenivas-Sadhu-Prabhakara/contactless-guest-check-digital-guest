package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/contactless-guest-check-digital-guest/internal/register"
)

func now() time.Time { return time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC) }

func aStay() register.Stay {
	return register.Stay{
		Name: "Lena Fischer", Address: "Berlin", Nationality: "Germany",
		IndianCitizen: "no", OCICardholder: "no", IDType: "Passport", IDNumber: "C01X23456",
		Purpose: "Tourism", ArrivedAt: "2026-12-29T09:00:00Z",
	}
}

func TestEmptyDataFileIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a cut-off, empty data file opened as a new register")
	}
}

func TestDamagedDataFileIsRefused(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	if err := os.WriteFile(path, []byte(`{"entries":[{"seq":1`), 0o600); err != nil { // truncated JSON
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err == nil {
		t.Fatal("a truncated data file opened without complaint")
	}
}

func TestAppendPersistsAndReloads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Append(register.Entry{Kind: register.KindStay, Stay: ptr(aStay())}, now()); err != nil {
		t.Fatal(err)
	}
	// Reopen from disk; the entry must still be there and the chain intact.
	s2, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if br := s2.VerifyFile(); br != nil {
		t.Fatalf("a freshly written register verified as broken: %s", br.Why)
	}
	var n int
	s2.Read(func(b *Book, _ *register.ChainBreak) { n = len(b.Entries) })
	if n != 1 {
		t.Fatalf("expected 1 entry after reload, got %d", n)
	}
}

func TestTamperedFileIsCaughtOnOpenAndBlocksAppend(t *testing.T) {
	path := filepath.Join(t.TempDir(), "register.json")
	s, _ := OpenStore(path)
	if _, _, err := s.Append(register.Entry{Kind: register.KindStay, Stay: ptr(aStay())}, now()); err != nil {
		t.Fatal(err)
	}
	// Edit the saved file directly, as an attacker fixing a record would.
	raw, _ := os.ReadFile(path)
	var b Book
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	b.Entries[0].Stay.Name = "Someone Else"
	edited, _ := json.Marshal(b)
	if err := os.WriteFile(path, edited, 0o600); err != nil {
		t.Fatal(err)
	}

	s2, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	broken := false
	s2.Read(func(_ *Book, chain *register.ChainBreak) { broken = chain != nil })
	if !broken {
		t.Fatal("an edited register was opened as if intact")
	}
	// A broken chain must block any further append.
	if _, _, err := s2.Append(register.Entry{Kind: register.KindStay, Stay: ptr(aStay())}, now()); err == nil {
		t.Fatal("an append was allowed onto a broken chain, which would bury the tampering")
	}
}

func ptr(s register.Stay) *register.Stay { return &s }
