package main

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"strings"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/contactless-guest-check-digital-guest/internal/qr"
	"github.com/sreenivas-sadhu-prabhakara/contactless-guest-check-digital-guest/internal/register"
)

const (
	maxBodyBytes      = 1 << 20 // entries are small
	maxSignatureBytes = 1 << 20 // a signature canvas PNG is tiny
)

// Server is the local web interface and JSON API over one Store. Same origin
// only; there is no outbound request of any kind anywhere in this tool.
type Server struct {
	store *Store
	ui    fs.FS
	mux   *http.ServeMux
	now   func() time.Time
}

// NewServer builds the router.
func NewServer(store *Store, ui fs.FS) *Server {
	s := &Server{store: store, ui: ui, mux: http.NewServeMux(), now: time.Now}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/entries", s.handleEntries)
	s.mux.HandleFunc("GET /api/verify", s.handleVerify)
	s.mux.HandleFunc("GET /api/search", s.handleSearch)
	s.mux.HandleFunc("GET /api/register.csv", s.handleCSV)
	s.mux.HandleFunc("GET /api/signature", s.handleGetSignature)
	s.mux.HandleFunc("GET /api/qr", s.handleQR)
	s.mux.HandleFunc("POST /api/entry", s.handleEntry)
	s.mux.HandleFunc("POST /api/signature", s.handlePutSignature)
	s.mux.HandleFunc("POST /api/draft", s.handleDraft)
	s.mux.HandleFunc("POST /api/draft/commit", s.handleCommit)
	s.mux.HandleFunc("POST /api/draft/discard", s.handleDiscard)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// A write must carry a content type no plain cross-site form can send, so a
	// page in another tab cannot post into this register without a CORS
	// preflight the browser would block.
	if r.Method == http.MethodPost {
		ct := r.Header.Get("Content-Type")
		if !strings.HasPrefix(ct, "application/json") && ct != "image/png" && ct != "image/jpeg" {
			writeError(w, http.StatusUnsupportedMediaType, errors.New("send JSON, or a PNG or JPEG signature"))
			return
		}
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	s.mux.ServeHTTP(w, r)
}

// ---------- reads ----------

type counts struct {
	Guests       int `json:"guests"`
	Staying      int `json:"staying"`
	Departed     int `json:"departed"`
	Reportable   int `json:"reportable"`
	Unknown      int `json:"unknown"`
	ActionNeeded int `json:"actionNeeded"`
}

func (s *Server) handleState(w http.ResponseWriter, r *http.Request) {
	now := s.now()
	out := map[string]any{"today": register.Today(now), "now": now.Format(time.RFC3339), "dataFile": s.store.Path()}
	s.store.Read(func(b *Book, chain *register.ChainBreak) {
		st := register.Replay(b.Entries, now)
		var c counts
		for _, g := range st.Stays {
			c.Guests++
			if g.Status == register.StDeparted {
				c.Departed++
			} else {
				c.Staying++
			}
			switch g.Report.Code {
			case register.RReportable:
				c.Reportable++
			case register.RUnknown:
				c.Unknown++
			}
			if (g.Arrival.Required && !g.Arrival.Filed) || (g.Departure.Required && !g.Departure.Filed) {
				c.ActionNeeded++
			}
		}
		out["state"], out["counts"], out["chain"], out["entries"], out["drafts"] = st, c, chain, len(b.Entries), b.Drafts
	})
	out["rules"] = map[string]string{
		"rules2025": register.SrcRules2025, "oci": register.SrcOCI, "retention": register.SrcRetention,
		"penalty": register.SrcPenalty, "penaltyNote": register.PenaltyNote, "sarais": register.SrcSarais,
	}
	out["seeds"] = map[string]int{
		"arrivalWindowHours": register.SeedArrivalReportHours, "departureWindowHours": register.SeedDepartureReportHours,
		"retentionDays": register.SeedRetentionDays,
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleEntries(w http.ResponseWriter, r *http.Request) {
	var out []register.Entry
	s.store.Read(func(b *Book, _ *register.ChainBreak) { out = append([]register.Entry{}, b.Entries...) })
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) handleVerify(w http.ResponseWriter, r *http.Request) {
	var n int
	s.store.Read(func(b *Book, _ *register.ChainBreak) { n = len(b.Entries) })
	writeJSON(w, http.StatusOK, map[string]any{"break": s.store.VerifyFile(), "entries": n})
}

func (s *Server) handleSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	now := s.now()
	var result []*register.StayState
	var err error
	label := ""
	s.store.Read(func(b *Book, _ *register.ChainBreak) {
		st := register.Replay(b.Entries, now)
		switch {
		case strings.TrimSpace(q.Get("q")) != "":
			result = st.Find(q.Get("q"))
			label = "name or id contains " + strings.TrimSpace(q.Get("q"))
		case strings.TrimSpace(q.Get("date")) != "":
			var d register.Date
			if d, err = register.CheckDate(q.Get("date")); err != nil {
				return
			}
			result = st.On(d)
			label = "present on " + d
		default:
			from, e1 := register.CheckDate(q.Get("from"))
			to, e2 := register.CheckDate(q.Get("to"))
			if err = errJoin(e1, e2); err != nil {
				return
			}
			result = st.Range(from, to)
			label = rangeLabel(from, to)
		}
	})
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"label": label, "stays": result})
}

func (s *Server) handleCSV(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	from, e1 := register.CheckDate(q.Get("from"))
	to, e2 := register.CheckDate(q.Get("to"))
	if err := errJoin(e1, e2); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	var buf bytes.Buffer
	var err error
	s.store.Read(func(b *Book, _ *register.ChainBreak) {
		st := register.Replay(b.Entries, s.now())
		err = register.WriteCSV(&buf, st.Range(from, to))
	})
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="guest-register.csv"`)
	_, _ = w.Write(buf.Bytes())
}

func (s *Server) handleGetSignature(w http.ResponseWriter, r *http.Request) {
	enc := s.store.Signature(r.URL.Query().Get("sha"))
	raw, err := base64.StdEncoding.DecodeString(enc)
	if enc == "" || err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", http.DetectContentType(raw))
	_, _ = w.Write(raw)
}

func (s *Server) handleQR(w http.ResponseWriter, r *http.Request) {
	url := strings.TrimSpace(r.URL.Query().Get("url"))
	if url == "" {
		writeError(w, http.StatusBadRequest, errors.New("no url to encode"))
		return
	}
	code, err := qr.Encode([]byte(url))
	if err != nil {
		writeError(w, http.StatusBadRequest, fmt.Errorf("that address is too long to put in a QR code: %w", err))
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	_, _ = io.WriteString(w, code.SVG("Self check-in link"))
}

// ---------- the request shapes: fields arrive as the text the person typed ----------

type stayIn struct {
	Name, Address, Nationality, IndianCitizen, OCICardholder      string
	IDType, IDNumber, Purpose, Vehicle, Room, Note                string
	Accompanying                                                  int
	ArrivedAt, StayFrom, StayTo, SignatureSHA, Source, VerifiedBy string
}
type departureIn struct {
	Stay             int
	DepartedAt, Note string
}
type formIIIIn struct {
	Stay                            int
	Phase, Reference, FiledAt, Note string
}
type settingsIn struct {
	Hotel, Address, Place, LicenceNo, FormatNote string
	ArrivalWindow, DepartWindow, RetentionDays   int
}
type entryIn struct {
	Kind       string
	Supersedes int
	Void       bool
	Reason     string
	Stay       *stayIn
	Departure  *departureIn
	FormIII    *formIIIIn
	Settings   *settingsIn
}

func (s *Server) handleEntry(w http.ResponseWriter, r *http.Request) {
	var in entryIn
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	e, err := s.build(in)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	saved, warn, err := s.store.Append(e, s.now())
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	if warn == nil {
		warn = []register.Problem{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"entry": saved, "warnings": warn})
}

// build turns the typed request into a register entry, refusing anything
// unparseable with a message that says what was typed.
func (s *Server) build(in entryIn) (register.Entry, error) {
	e := register.Entry{Kind: in.Kind, Supersedes: in.Supersedes, Void: in.Void, Reason: in.Reason}
	if in.Void {
		if in.Supersedes == 0 {
			return e, errors.New("say which entry is being voided")
		}
		return e, nil
	}
	switch in.Kind {
	case register.KindStay:
		if in.Stay == nil {
			return e, errors.New("no guest given")
		}
		st, err := stayFrom(*in.Stay)
		if err != nil {
			return e, err
		}
		e.Stay = &st
	case register.KindDeparture:
		if in.Departure == nil {
			return e, errors.New("no departure given")
		}
		at, err := register.CheckInstant(in.Departure.DepartedAt)
		if err != nil {
			return e, err
		}
		e.Departure = &register.Departure{Stay: in.Departure.Stay, DepartedAt: at, Note: strings.TrimSpace(in.Departure.Note)}
	case register.KindFormIII:
		if in.FormIII == nil {
			return e, errors.New("no Form III record given")
		}
		at := ""
		if strings.TrimSpace(in.FormIII.FiledAt) != "" {
			var err error
			if at, err = register.CheckInstant(in.FormIII.FiledAt); err != nil {
				return e, err
			}
		}
		e.FormIII = &register.FormIII{Stay: in.FormIII.Stay, Phase: strings.TrimSpace(in.FormIII.Phase),
			Reference: strings.TrimSpace(in.FormIII.Reference), FiledAt: at, Note: strings.TrimSpace(in.FormIII.Note)}
	case register.KindSettings:
		if in.Settings == nil {
			return e, errors.New("no settings given")
		}
		st := register.Settings{Hotel: strings.TrimSpace(in.Settings.Hotel), Address: strings.TrimSpace(in.Settings.Address),
			Place: strings.TrimSpace(in.Settings.Place), LicenceNo: strings.TrimSpace(in.Settings.LicenceNo),
			FormatNote: strings.TrimSpace(in.Settings.FormatNote), ArrivalWindow: in.Settings.ArrivalWindow,
			DepartWindow: in.Settings.DepartWindow, RetentionDays: in.Settings.RetentionDays}
		if msg := register.CheckSettings(st); msg != "" {
			return e, errors.New(msg)
		}
		e.Settings = &st
	default:
		return e, fmt.Errorf("%q is not a kind of entry", in.Kind)
	}
	return e, nil
}

// stayFrom builds a Stay from typed input. The window fields are left at nought;
// Append snapshots the figures in force onto the entry.
func stayFrom(in stayIn) (register.Stay, error) {
	arrived, err := register.CheckInstant(in.ArrivedAt)
	if err != nil {
		return register.Stay{}, err
	}
	from, e1 := register.CheckDate(in.StayFrom)
	to, e2 := register.CheckDate(in.StayTo)
	if err := errJoin(e1, e2); err != nil {
		return register.Stay{}, err
	}
	src := strings.TrimSpace(in.Source)
	if src != "self" {
		src = "desk"
	}
	return register.Stay{
		Name: strings.TrimSpace(in.Name), Address: strings.TrimSpace(in.Address),
		Nationality: strings.TrimSpace(in.Nationality), IndianCitizen: in.IndianCitizen, OCICardholder: in.OCICardholder,
		IDType: strings.TrimSpace(in.IDType), IDNumber: strings.TrimSpace(in.IDNumber),
		Purpose: strings.TrimSpace(in.Purpose), Vehicle: strings.TrimSpace(in.Vehicle), Room: strings.TrimSpace(in.Room),
		Accompanying: in.Accompanying, ArrivedAt: arrived, StayFrom: from, StayTo: to,
		SignatureSHA: strings.TrimSpace(in.SignatureSHA), Source: src, VerifiedBy: strings.TrimSpace(in.VerifiedBy),
		Note: strings.TrimSpace(in.Note),
	}, nil
}

func (s *Server) handlePutSignature(w http.ResponseWriter, r *http.Request) {
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxSignatureBytes+1))
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if len(raw) > maxSignatureBytes {
		writeError(w, http.StatusRequestEntityTooLarge, errors.New("the signature image is too large"))
		return
	}
	if !bytes.HasPrefix(raw, []byte("\x89PNG\r\n\x1a\n")) && !bytes.HasPrefix(raw, []byte{0xFF, 0xD8, 0xFF}) {
		writeError(w, http.StatusBadRequest, errors.New("the signature is not a PNG or JPEG image"))
		return
	}
	sha, err := s.store.PutSignature(raw)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"sha": sha})
}

type draftIn struct {
	Stay stayIn
}

func (s *Server) handleDraft(w http.ResponseWriter, r *http.Request) {
	var in draftIn
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	in.Stay.Source = "self"
	st, err := stayFrom(in.Stay)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	// A self-filled card is only a draft, so it is held loosely — but the
	// signature, if one was drawn, must really have been saved.
	if st.SignatureSHA != "" && s.store.Signature(st.SignatureSHA) == "" {
		writeError(w, http.StatusBadRequest, errors.New("the signature image was not saved: sign again"))
		return
	}
	d, err := s.store.AddDraft(st, s.now())
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"draft": d})
}

type commitIn struct {
	Draft      int
	VerifiedBy string
	Stay       stayIn
}

func (s *Server) handleCommit(w http.ResponseWriter, r *http.Request) {
	var in commitIn
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if _, ok := s.store.Draft(in.Draft); !ok {
		writeError(w, http.StatusNotFound, fmt.Errorf("draft #%d is not in the inbox", in.Draft))
		return
	}
	if strings.TrimSpace(in.VerifiedBy) == "" {
		writeError(w, http.StatusBadRequest, errors.New("say who at the desk is verifying this check-in"))
		return
	}
	in.Stay.Source = "self"
	in.Stay.VerifiedBy = in.VerifiedBy
	st, err := stayFrom(in.Stay)
	if err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if st.SignatureSHA != "" && s.store.Signature(st.SignatureSHA) == "" {
		writeError(w, http.StatusBadRequest, errors.New("the signature image was not saved: capture it again"))
		return
	}
	saved, warn, err := s.store.Append(register.Entry{Kind: register.KindStay, Stay: &st}, s.now())
	if err != nil {
		writeError(w, http.StatusConflict, err)
		return
	}
	if err := s.store.RemoveDraft(in.Draft); err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	if warn == nil {
		warn = []register.Problem{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"entry": saved, "warnings": warn})
}

type discardIn struct {
	Draft int
}

func (s *Server) handleDiscard(w http.ResponseWriter, r *http.Request) {
	var in discardIn
	if err := decodeBody(r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.RemoveDraft(in.Draft); err != nil {
		writeError(w, http.StatusNotFound, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"discarded": in.Draft})
}

// ---------- plumbing ----------

func rangeLabel(from, to register.Date) string {
	switch {
	case from == "" && to == "":
		return "the whole register"
	case from == "":
		return "up to " + to
	case to == "":
		return "from " + from
	default:
		return from + " to " + to
	}
}

func errJoin(errs ...error) error { return errors.Join(errs...) }

func decodeBody(r *http.Request, target any) error {
	d := json.NewDecoder(io.LimitReader(r.Body, maxBodyBytes))
	d.DisallowUnknownFields()
	if err := d.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
