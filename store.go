package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/contactless-guest-check-digital-guest/internal/register"
)

// Draft is a guest's self-filled registration card waiting at the desk to be
// checked. It is NOT part of the register: nothing a guest typed on their own
// device is a legal entry until the desk has looked at it and committed it. A
// draft can be edited or discarded; a committed stay never can.
type Draft struct {
	ID          int              `json:"id"`
	SubmittedAt register.Instant `json:"submittedAt"`
	Stay        register.Stay    `json:"stay"`
}

// Book is the whole data file: the append-only register, the signature images
// the entries point at by hash, and the desk's inbox of unverified drafts.
type Book struct {
	Entries    []register.Entry  `json:"entries"`
	Signatures map[string]string `json:"signatures"` // sha256 hex -> base64 image bytes
	Drafts     []Draft           `json:"drafts"`
	NextDraft  int               `json:"nextDraft"`
}

// Store keeps the book in memory and in one local JSON file. Writes go to a
// temporary file beside it and are renamed over it, so a crash leaves the
// previous good file. Memory changes only after the file is saved.
type Store struct {
	mu    sync.RWMutex
	path  string
	book  Book
	chain *register.ChainBreak // result of verifying the file as opened; nil = intact
}

// OpenStore loads the data file, or starts an empty register if there is none.
// An empty, cut-off or unreadable file is refused, never opened as empty, so a
// damaged file can never masquerade as a register that happens to be blank.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, book: emptyBook()}
	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("the data file %s is empty: put your backup copy in its place, or delete the file to start a new register", absolute)
	}
	var b Book
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, fmt.Errorf("the data file %s is not valid JSON (cut off or damaged?): %w. Put your backup copy in its place", absolute, err)
	}
	if b.Entries == nil {
		return nil, fmt.Errorf("the data file %s has no register in it: it is not this tool's file", absolute)
	}
	if b.Signatures == nil {
		b.Signatures = map[string]string{}
	}
	if b.Drafts == nil {
		b.Drafts = []Draft{}
	}
	s.book = b
	s.chain = verifyBook(b)
	return s, nil
}

func emptyBook() Book {
	return Book{Entries: []register.Entry{}, Signatures: map[string]string{}, Drafts: []Draft{}}
}

// verifyBook checks the hash chain and that every signature an entry points at
// is still present and unchanged.
func verifyBook(b Book) *register.ChainBreak {
	if br := register.Verify(b.Entries); br != nil {
		return br
	}
	for i, e := range b.Entries {
		if e.Stay == nil || e.Stay.SignatureSHA == "" {
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(b.Signatures[e.Stay.SignatureSHA])
		if err != nil || len(raw) == 0 || register.ImageHash(raw) != e.Stay.SignatureSHA {
			return &register.ChainBreak{Index: i, Seq: e.Seq, Why: "the signature image this entry points at is missing or changed"}
		}
	}
	return nil
}

// VerifyFile re-reads the data file from disk and checks it, so a change made to
// the file while the tool runs is found too. nil means intact.
func (s *Store) VerifyFile() *register.ChainBreak {
	s.mu.RLock()
	defer s.mu.RUnlock()
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) && len(s.book.Entries) == 0 {
		return nil
	}
	var b Book
	if err != nil || json.Unmarshal(raw, &b) != nil {
		return &register.ChainBreak{Index: 0, Why: "the data file on disk cannot be read as a register"}
	}
	if br := verifyBook(b); br != nil {
		return br
	}
	if len(b.Entries) != len(s.book.Entries) {
		return &register.ChainBreak{Index: len(b.Entries), Why: fmt.Sprintf("the file on disk holds %d entries but this tool wrote %d", len(b.Entries), len(s.book.Entries))}
	}
	return nil
}

// Path is the data file's location.
func (s *Store) Path() string { return s.path }

// Read runs fn with the book under a read lock; fn must not keep or change it.
func (s *Store) Read(fn func(b *Book, chain *register.ChainBreak)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(&s.book, s.chain)
}

// Append records one register entry. It is refused while the chain is broken:
// appending onto a file that has been changed would bury the change under a
// fresh hash and defeat the whole point of the chain.
func (s *Store) Append(cand register.Entry, now time.Time) (register.Entry, []register.Problem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.chain != nil {
		return register.Entry{}, nil, fmt.Errorf("the register's chain is broken at entry #%d (%s): nothing more is recorded until the file is restored from a backup", s.chain.Seq, s.chain.Why)
	}
	if cand.Stay != nil && cand.Stay.SignatureSHA != "" {
		if _, ok := s.book.Signatures[cand.Stay.SignatureSHA]; !ok {
			return register.Entry{}, nil, errors.New("the signature image was not saved: capture it again")
		}
	}
	e, warn, err := register.Append(s.book.Entries, cand, now)
	if err != nil {
		return register.Entry{}, nil, err
	}
	next := s.book
	next.Entries = append(append([]register.Entry{}, s.book.Entries...), e)
	if err := s.save(next); err != nil {
		return register.Entry{}, nil, err
	}
	s.book = next
	return e, warn, nil
}

// PutSignature stores signature-image bytes under their hash and returns it.
func (s *Store) PutSignature(raw []byte) (string, error) {
	sha := register.ImageHash(raw)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.book.Signatures[sha]; ok {
		return sha, nil
	}
	sigs := make(map[string]string, len(s.book.Signatures)+1)
	for k, v := range s.book.Signatures {
		sigs[k] = v
	}
	sigs[sha] = base64.StdEncoding.EncodeToString(raw)
	next := s.book
	next.Signatures = sigs
	if err := s.save(next); err != nil {
		return "", err
	}
	s.book = next
	return sha, nil
}

// Signature returns the base64 image for a hash, or "".
func (s *Store) Signature(sha string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.book.Signatures[sha]
}

// AddDraft puts a self-filled card in the desk's inbox and returns it.
func (s *Store) AddDraft(stay register.Stay, now time.Time) (Draft, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.book
	next.NextDraft = s.book.NextDraft + 1
	d := Draft{ID: next.NextDraft, SubmittedAt: now.Format(time.RFC3339), Stay: stay}
	next.Drafts = append(append([]Draft{}, s.book.Drafts...), d)
	if err := s.save(next); err != nil {
		return Draft{}, err
	}
	s.book = next
	return d, nil
}

// RemoveDraft drops a draft from the inbox, after it is committed or discarded.
func (s *Store) RemoveDraft(id int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	kept := make([]Draft, 0, len(s.book.Drafts))
	found := false
	for _, d := range s.book.Drafts {
		if d.ID == id {
			found = true
			continue
		}
		kept = append(kept, d)
	}
	if !found {
		return fmt.Errorf("draft #%d is not in the inbox", id)
	}
	next := s.book
	next.Drafts = kept
	if err := s.save(next); err != nil {
		return err
	}
	s.book = next
	return nil
}

// Draft returns the draft with the id, or false.
func (s *Store) Draft(id int) (Draft, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, d := range s.book.Drafts {
		if d.ID == id {
			return d, true
		}
	}
	return Draft{}, false
}

func (s *Store) save(b Book) error {
	raw, err := json.MarshalIndent(b, "", " ")
	if err != nil {
		return fmt.Errorf("could not encode the register: %w", err)
	}
	raw = append(raw, '\n')
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("could not write beside %s: %w", s.path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	// A guest register holds names, addresses and identity numbers: owner-only.
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("could not set permissions on %s: %w", tmpName, err)
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("could not write %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("could not flush %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("could not close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("could not replace %s: %w", s.path, err)
	}
	return nil
}
