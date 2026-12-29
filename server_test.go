package main

import (
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func testServer(t *testing.T) *Server {
	t.Helper()
	path := filepath.Join(t.TempDir(), "register.json")
	store, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	srv := NewServer(store, fs.FS(os.DirFS("web")))
	srv.now = func() time.Time { return time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC) }
	return srv
}

func do(t *testing.T, srv *Server, method, url, ct, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, url, strings.NewReader(body))
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	return rec
}

// TestSelfCheckInThenDeskVerify is the whole contactless flow: a guest submits a
// draft, which is NOT yet a register entry, and the desk commits it into the
// append-only register.
func TestSelfCheckInThenDeskVerify(t *testing.T) {
	srv := testServer(t)
	draftBody := `{"stay":{"Name":"Lena Fischer","Address":"Berlin","Nationality":"Germany","IndianCitizen":"no","OCICardholder":"no","IDType":"Passport","IDNumber":"C01X23456","Purpose":"Tourism","ArrivedAt":"2026-12-29T09:00:00Z"}}`
	rec := do(t, srv, "POST", "/api/draft", "application/json", draftBody)
	if rec.Code != 200 {
		t.Fatalf("self check-in draft rejected: %d %s", rec.Code, rec.Body)
	}
	var dr struct {
		Draft struct{ ID int } `json:"draft"`
	}
	json.Unmarshal(rec.Body.Bytes(), &dr)
	if dr.Draft.ID == 0 {
		t.Fatal("draft got no id")
	}

	// Before the desk verifies, the register has no entry.
	if n := entriesCount(t, srv); n != 0 {
		t.Fatalf("a self-submitted draft became a register entry before the desk verified it (%d entries)", n)
	}

	// The desk commits it.
	commit := `{"draft":` + itoa(dr.Draft.ID) + `,"verifiedBy":"Front desk - Ravi","stay":{"Name":"Lena Fischer","Address":"Berlin","Nationality":"Germany","IndianCitizen":"no","OCICardholder":"no","IDType":"Passport","IDNumber":"C01X23456","Purpose":"Tourism","ArrivedAt":"2026-12-29T09:00:00Z"}}`
	rec = do(t, srv, "POST", "/api/draft/commit", "application/json", commit)
	if rec.Code != 200 {
		t.Fatalf("commit rejected: %d %s", rec.Code, rec.Body)
	}
	if n := entriesCount(t, srv); n != 1 {
		t.Fatalf("after commit the register should have 1 entry, has %d", n)
	}
}

func TestCommitNeedsAVerifier(t *testing.T) {
	srv := testServer(t)
	do(t, srv, "POST", "/api/draft", "application/json", `{"stay":{"Name":"X","Address":"Y","IndianCitizen":"yes","OCICardholder":"no","IDType":"Aadhaar","IDNumber":"1","Purpose":"Visit","ArrivedAt":"2026-12-29T09:00:00Z"}}`)
	rec := do(t, srv, "POST", "/api/draft/commit", "application/json", `{"draft":1,"verifiedBy":"","stay":{"Name":"X","Address":"Y","IndianCitizen":"yes","OCICardholder":"no","IDType":"Aadhaar","IDNumber":"1","Purpose":"Visit","ArrivedAt":"2026-12-29T09:00:00Z"}}`)
	if rec.Code == 200 {
		t.Fatal("a check-in was committed with no desk verifier named")
	}
}

func TestSearchByDateFindsAStayingGuest(t *testing.T) {
	srv := testServer(t)
	// A guest who arrived earlier and is still here.
	do(t, srv, "POST", "/api/entry", "application/json",
		`{"kind":"stay","stay":{"Name":"Asha Rao","Address":"Mysuru","Nationality":"India","IndianCitizen":"yes","OCICardholder":"no","IDType":"Aadhaar","IDNumber":"9999","Purpose":"Tourism","ArrivedAt":"2026-12-20T14:00:00Z"}}`)
	rec := do(t, srv, "GET", "/api/search?date=2026-12-29", "", "")
	if rec.Code != 200 {
		t.Fatalf("search failed: %d %s", rec.Code, rec.Body)
	}
	var out struct {
		Stays []json.RawMessage `json:"stays"`
	}
	json.Unmarshal(rec.Body.Bytes(), &out)
	if len(out.Stays) != 1 {
		t.Fatalf("date search missed a guest present that day: %d found", len(out.Stays))
	}
}

func TestCSVExportIsCSV(t *testing.T) {
	srv := testServer(t)
	do(t, srv, "POST", "/api/entry", "application/json",
		`{"kind":"stay","stay":{"Name":"Asha Rao","Address":"Mysuru","Nationality":"India","IndianCitizen":"yes","OCICardholder":"no","IDType":"Aadhaar","IDNumber":"9999","Purpose":"Tourism","ArrivedAt":"2026-12-29T09:00:00Z"}}`)
	rec := do(t, srv, "GET", "/api/register.csv", "", "")
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("csv export not served as csv: %d %s", rec.Code, rec.Header().Get("Content-Type"))
	}
	if !strings.Contains(rec.Body.String(), "Asha Rao") {
		t.Fatal("the exported csv does not contain the guest")
	}
}

func TestQRReturnsSVG(t *testing.T) {
	srv := testServer(t)
	rec := do(t, srv, "GET", "/api/qr?url=http%3A%2F%2F127.0.0.1%3A20736%2Fkiosk.html", "", "")
	if rec.Code != 200 || !strings.HasPrefix(rec.Body.String(), "<?xml") {
		t.Fatalf("qr did not return an SVG: %d %.40s", rec.Code, rec.Body.String())
	}
}

func TestWriteRejectsWrongContentType(t *testing.T) {
	srv := testServer(t)
	rec := do(t, srv, "POST", "/api/entry", "text/plain", `{"kind":"stay"}`)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Fatalf("a plain-text POST was not refused: %d", rec.Code)
	}
}

func entriesCount(t *testing.T, srv *Server) int {
	t.Helper()
	rec := do(t, srv, "GET", "/api/entries", "", "")
	var e []json.RawMessage
	json.Unmarshal(rec.Body.Bytes(), &e)
	return len(e)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
