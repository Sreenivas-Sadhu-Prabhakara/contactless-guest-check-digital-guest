package register

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
)

// The register is one append-only list of entries. Nothing is edited and
// nothing is deleted: a mistake is put right by a NEW entry that names the one
// it corrects (Supersedes) and either replaces its content or voids it. A
// police-inspectable register that could be quietly edited would be worthless,
// so the only write is an append.
//
// Every entry is hash-chained to the one before — each entry's hash covers the
// previous entry's hash and its own content — so a single changed byte in the
// saved file is found by Verify, which names the entry where the chain breaks.
// That, and only that, is what lets this tool use the words "tamper-evident".

// EntryFormat is the canonical-form tag hashed into every entry. A later change
// to the entry shape gets a new tag; entries written under this one keep
// hashing as v1, so adding a field never makes an old chain read as broken.
const EntryFormat = "guest-register-entry-v1"

// Entry kinds.
const (
	KindStay      = "stay"      // a guest registration card
	KindDeparture = "departure" // a guest checked out
	KindFormIII   = "formiii"   // a Form III report was lodged on the portal
	KindSettings  = "settings"  // the hotel's own details and the editable figures
)

// Entry is one line of the register.
type Entry struct {
	Format     string  `json:"format"`
	Seq        int     `json:"seq"`        // 1, 2, 3 ... in recording order
	RecordedAt Instant `json:"recordedAt"` // when the TOOL wrote it (machine clock)
	Kind       string  `json:"kind"`
	// Supersedes is the Seq of the ORIGINAL entry this one corrects. A
	// correction of a correction still names the original; the latest wins.
	Supersedes int    `json:"supersedes,omitempty"`
	Void       bool   `json:"void,omitempty"`
	Reason     string `json:"reason,omitempty"`

	Stay      *Stay      `json:"stay,omitempty"`
	Departure *Departure `json:"departure,omitempty"`
	FormIII   *FormIII   `json:"formIII,omitempty"`
	Settings  *Settings  `json:"settings,omitempty"`

	PrevHash string `json:"prevHash"`
	Hash     string `json:"hash"`
}

// Stay is a guest registration card as logged. It carries the two time limits
// in force when it was recorded (ArrivalWindowHours, DepartureWindowHours), so
// that changing a limit in settings later can never rewrite the deadline a past
// stay was judged against.
type Stay struct {
	Name          string  `json:"name"`
	Address       string  `json:"address"`
	Nationality   string  `json:"nationality"`
	IndianCitizen string  `json:"indianCitizen"` // "yes" | "no" | "unknown"
	OCICardholder string  `json:"ociCardholder"` // "yes" | "no"
	IDType        string  `json:"idType"`
	IDNumber      string  `json:"idNumber"`
	Purpose       string  `json:"purpose"`
	Vehicle       string  `json:"vehicle,omitempty"`
	Accompanying  int     `json:"accompanying"` // people with the guest, in addition
	Room          string  `json:"room,omitempty"`
	ArrivedAt     Instant `json:"arrivedAt"`              // the moment of arrival; the Form III clock runs from here
	StayFrom      Date    `json:"stayFrom,omitempty"`     // first night (as the guest asserts)
	StayTo        Date    `json:"stayTo,omitempty"`       // expected last night; "" when open
	SignatureSHA  string  `json:"signatureSha,omitempty"` // sha256 of the on-screen signature image, if any
	Source        string  `json:"source"`                 // "desk" | "self" (guest kiosk, then desk-verified)
	VerifiedBy    string  `json:"verifiedBy"`             // the desk operator who committed it
	ArrivalWindow int     `json:"arrivalWindowHours"`     // snapshot of the figure in force
	DepartWindow  int     `json:"departureWindowHours"`   // snapshot of the figure in force
	Note          string  `json:"note,omitempty"`
}

// Departure records a guest leaving. The departure Form III clock runs from
// DepartedAt.
type Departure struct {
	Stay       int     `json:"stay"` // Seq of the stay this departs
	DepartedAt Instant `json:"departedAt"`
	Note       string  `json:"note,omitempty"`
}

// FormIII records that a Form III report was lodged on the government portal.
// The tool cannot lodge it — there is no outbound call anywhere in this tool —
// so a report counts as filed only once the operator has recorded here the
// reference the portal gave back. Until then the tool shows it as not filed.
type FormIII struct {
	Stay      int     `json:"stay"`
	Phase     string  `json:"phase"` // "arrival" | "departure"
	Reference string  `json:"reference"`
	FiledAt   Instant `json:"filedAt"`
	Note      string  `json:"note,omitempty"`
}

// Settings is the hotel's own details and the editable statutory figures. The
// latest settings entry is in force from its position onwards. A past stay
// keeps the window snapshot it was recorded with regardless.
type Settings struct {
	Hotel         string `json:"hotel"`
	Address       string `json:"address"`
	Place         string `json:"place"`     // town / district
	LicenceNo     string `json:"licenceNo"` // the hotel's own lodging licence, if any
	ArrivalWindow int    `json:"arrivalWindowHours"`
	DepartWindow  int    `json:"departureWindowHours"`
	RetentionDays int    `json:"retentionDays"`
	FormatNote    string `json:"formatNote"` // the operator's note on the local register format
}

// DefaultSettings is what applies before the hotel has said anything: the seed
// figures, every detail blank.
func DefaultSettings() Settings {
	return Settings{
		ArrivalWindow: SeedArrivalReportHours,
		DepartWindow:  SeedDepartureReportHours,
		RetentionDays: SeedRetentionDays,
	}
}

// HashOf is the entry's hash: sha256 over the previous hash and the entry's
// canonical JSON with its own Hash left empty.
func HashOf(e Entry) string {
	e.Hash = ""
	body, _ := json.Marshal(e) // the struct has no field json cannot encode
	sum := sha256.Sum256(append([]byte(e.PrevHash+"\n"), body...))
	return hex.EncodeToString(sum[:])
}

// Seal fills Format, PrevHash and Hash for an entry appended after prev.
func Seal(e Entry, prevHash string) Entry {
	if e.Format == "" {
		e.Format = EntryFormat
	}
	e.PrevHash = prevHash
	e.Hash = HashOf(e)
	return e
}

// ChainBreak says where Verify stopped.
type ChainBreak struct {
	Index int    `json:"index"` // 0-based position in the list
	Seq   int    `json:"seq"`
	Why   string `json:"why"`
}

// Verify re-walks the chain and names the first entry that does not hold. nil
// means the register is intact.
func Verify(entries []Entry) *ChainBreak {
	prev := ""
	for i, e := range entries {
		switch {
		case e.Format != EntryFormat:
			return &ChainBreak{i, e.Seq, fmt.Sprintf("unknown entry format %q (an entry from a different or newer tool, or a changed one)", e.Format)}
		case e.Seq != i+1:
			return &ChainBreak{i, e.Seq, fmt.Sprintf("entry at position %d is numbered %d (an entry was removed, added or reordered)", i+1, e.Seq)}
		case e.PrevHash != prev:
			return &ChainBreak{i, e.Seq, "it does not point at the entry before it (an entry was removed, added or reordered)"}
		case HashOf(e) != e.Hash:
			return &ChainBreak{i, e.Seq, "its content no longer matches its hash (the entry was changed after it was written)"}
		}
		prev = e.Hash
	}
	return nil
}

// ImageHash is the hex sha256 of signature-image bytes.
func ImageHash(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
