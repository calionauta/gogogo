// HTTP notes contract tests (red-proof).
//
// Real Turso file, real auth, real Loro DocStore, driven over HTTP.
// Contracts: paths, statuses, redirects, shared listing, op apply with
// revision tracking, stale-base 409, typing/caret relay validation.
package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/calionauta/gogogo/config"
	"github.com/calionauta/gogogo/internal/auth"
	"github.com/calionauta/gogogo/internal/collab"
	"github.com/calionauta/gogogo/internal/db"
	dbgen "github.com/calionauta/gogogo/internal/db/sqlcgen"
	"github.com/calionauta/gogogo/internal/dbschema"
	"github.com/calionauta/gogogo/internal/queue"
)

func notesFixture(t *testing.T) http.Handler {
	t.Helper()
	h := newNotesHandler(t)
	mux := http.NewServeMux()
	mux.Handle("/api/auth/", h.auth.Routes())
	mux.Handle("/", h.Routes())
	return mux
}

// newNotesHandler builds a notes handler over a real Turso file, real auth and
// a real Loro DocStore — the seam tests drive the handler directly (no HTTP),
// so they share this constructor instead of growing a second fixture.
func newNotesHandler(t *testing.T) *Handler {
	t.Helper()
	sqlDB, err := db.OpenAt(t.TempDir() + "/notes.db")
	if err != nil {
		t.Fatalf("db open: %v", err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	if merr := dbschema.Migrate(sqlDB); merr != nil {
		t.Fatalf("db migrate: %v", merr)
	}
	a, aerr := auth.New(dbgen.New(sqlDB), false)
	if aerr != nil {
		t.Fatalf("auth new: %v", aerr)
	}
	persister, perr := collab.NewTursoPersister(dbgen.New(sqlDB))
	if perr != nil {
		t.Fatalf("persister: %v", perr)
	}
	return NewHandler(dbgen.New(sqlDB), a, queue.NewSSEHub(), persister,
		collab.NewDocStore(), config.Load())
}

func notesSignup(t *testing.T, mux http.Handler, email string) *http.Cookie {
	t.Helper()
	body := `{"email":"` + email + `","password":"Correct-horse-99!"}` //betterleaks:allow
	req := httptest.NewRequestWithContext(context.Background(),
		http.MethodPost, "/api/auth/signup/credential", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("signup %s: status = %d", email, rec.Code)
	}
	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.CookieName && c.Value != "" {
			return c
		}
	}
	t.Fatalf("signup %s: no cookie", email)
	return nil
}

func TestHandlersNotesAuthGate(t *testing.T) {
	mux := notesFixture(t)
	for _, target := range []string{"/notes", "/notes/new", "/api/notes/fragment"} {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, target, nil))
		if rec.Code != http.StatusSeeOther {
			t.Errorf("anon %s: status = %d, want 303", target, rec.Code)
		}
	}
}

func TestHandlersNotesCreateOpAndRev(t *testing.T) {
	mux := notesFixture(t)
	cookie := notesSignup(t, mux, "notes@example.com")

	newRec := httptest.NewRecorder()
	newReq := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/notes/new", nil)
	newReq.AddCookie(cookie)
	mux.ServeHTTP(newRec, newReq)
	if newRec.Code != http.StatusFound {
		t.Fatalf("new status = %d, want 302", newRec.Code)
	}
	docID := strings.TrimPrefix(newRec.Header().Get("Location"), "/notes/")

	// Note page renders empty.
	pageRec := httptest.NewRecorder()
	pageReq := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/notes/"+docID, nil)
	pageReq.AddCookie(cookie)
	mux.ServeHTTP(pageRec, pageReq)
	if pageRec.Code != http.StatusOK {
		t.Fatalf("note page status = %d", pageRec.Code)
	}

	// Apply an op batch at base 0 (insert "hi" at 0).
	opRec := httptest.NewRecorder()
	opReq := httptest.NewRequestWithContext(context.Background(),
		http.MethodPost, "/api/notes/"+docID+"/op?clientID=c1",
		strings.NewReader(`{"base":0,"ops":[{"t":"ins","i":0,"s":"hi"}]}`))
	opReq.Header.Set("Content-Type", "application/json")
	opReq.AddCookie(cookie)
	mux.ServeHTTP(opRec, opReq)
	if opRec.Code != http.StatusOK {
		t.Fatalf("op status = %d (%s)", opRec.Code, opRec.Body.String())
	}
	var opBody map[string]any
	if err := json.Unmarshal(opRec.Body.Bytes(), &opBody); err != nil {
		t.Fatalf("op body: %v", err)
	}
	if opBody["text"] != "hi" || opBody["rev"] != float64(1) {
		t.Fatalf("op answer = %v, want text=hi rev=1", opBody)
	}

	// Stale base refused with authoritative state.
	staleRec := httptest.NewRecorder()
	staleReq := httptest.NewRequestWithContext(context.Background(),
		http.MethodPost, "/api/notes/"+docID+"/op?clientID=c1",
		strings.NewReader(`{"base":0,"ops":[{"t":"ins","i":2,"s":"!"}]}`))
	staleReq.Header.Set("Content-Type", "application/json")
	staleReq.AddCookie(cookie)
	mux.ServeHTTP(staleRec, staleReq)
	if staleRec.Code != http.StatusConflict {
		t.Fatalf("stale op status = %d, want 409", staleRec.Code)
	}

	// The list is SHARED: another login sees the note and its author. This
	// used to assert the opposite (owner-scoped lists), which is the
	// behaviour the collab demo replaced — a second browser must find the
	// doc without a copied URL.
	other := notesSignup(t, mux, "other@example.com")
	otherFrag := httptest.NewRecorder()
	otherReq := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/api/notes/fragment", nil)
	otherReq.AddCookie(other)
	mux.ServeHTTP(otherFrag, otherReq)
	if !strings.Contains(otherFrag.Body.String(), docID) {
		t.Fatal("shared index must list another user's note")
	}
	if !strings.Contains(otherFrag.Body.String(), "by notes@example.com") {
		t.Fatal("shared index must name the note's author")
	}
}

// TestHandlersNotesHeadlessCreate pins the create path an agent uses: POST
// /api/notes answers the new id (the browser's GET redirects instead), and the
// id is immediately writable, which only holds when the row was persisted.
func TestHandlersNotesHeadlessCreate(t *testing.T) {
	mux := notesFixture(t)
	cookie := notesSignup(t, mux, "create@example.com")

	anon := httptest.NewRecorder()
	mux.ServeHTTP(anon, httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/notes", nil))
	if anon.Code != http.StatusUnauthorized {
		t.Fatalf("anon create status = %d, want 401", anon.Code)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, "/api/notes", nil)
	req.AddCookie(cookie)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d (%s), want 201", rec.Code, rec.Body.String())
	}
	var created struct {
		DocID string `json:"docID"` //nolint:tagliatelle // the handler's public JSON key
		Path  string `json:"path"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("create body: %v", err)
	}
	if created.DocID == "" || created.Path != "/notes/"+created.DocID {
		t.Fatalf("create answer = %+v, want a docID and its page path", created)
	}

	opRec := httptest.NewRecorder()
	opReq := httptest.NewRequestWithContext(context.Background(),
		http.MethodPost, "/api/notes/"+created.DocID+"/op?clientID=c1",
		strings.NewReader(`{"base":0,"ops":[{"t":"ins","i":0,"s":"hi"}]}`))
	opReq.Header.Set("Content-Type", "application/json")
	opReq.AddCookie(cookie)
	mux.ServeHTTP(opRec, opReq)
	if opRec.Code != http.StatusOK {
		t.Fatalf("op on created note = %d (%s), want 200", opRec.Code, opRec.Body.String())
	}

	// The read path closes the loop: an agent that wrote must be able to read the
	// merged text and the revision the next edit bases itself on.
	readRec := httptest.NewRecorder()
	readReq := httptest.NewRequestWithContext(context.Background(),
		http.MethodGet, "/api/notes/"+created.DocID, nil)
	readReq.AddCookie(cookie)
	mux.ServeHTTP(readRec, readReq)
	if readRec.Code != http.StatusOK {
		t.Fatalf("read status = %d (%s), want 200", readRec.Code, readRec.Body.String())
	}
	var readBody struct {
		Text string `json:"text"`
		Rev  uint64 `json:"rev"`
	}
	if err := json.Unmarshal(readRec.Body.Bytes(), &readBody); err != nil {
		t.Fatalf("read body: %v", err)
	}
	if readBody.Text != "hi" || readBody.Rev != 1 {
		t.Fatalf("read = %+v, want text=hi rev=1", readBody)
	}
}

func TestHandlersNotesTypingCaret(t *testing.T) {
	mux := notesFixture(t)
	cookie := notesSignup(t, mux, "presence@example.com")

	for _, tc := range []struct {
		target string
		body   string
		want   int
	}{
		{"/api/notes/d1/typing", `{"typing":true}`, http.StatusOK},
		{"/api/notes/d1/typing", `nope`, http.StatusBadRequest},
		{"/api/notes/d1/caret", `{"line":3,"pos":7}`, http.StatusOK},
		{"/api/notes/d1/caret", `{"line":3,"pos":7,"start":2}`, http.StatusOK},
		{"/api/notes/d1/caret", `{"line":0,"pos":7}`, http.StatusBadRequest},
		{"/api/notes/d1/caret", `{"line":3,"pos":-1}`, http.StatusBadRequest},
		{"/api/notes/d1/caret", `{"line":3,"pos":7,"start":-1}`, http.StatusBadRequest},
		// A tab that stopped owning a caret retracts it; there is no
		// position to validate on that path.
		{"/api/notes/d1/caret", `{"gone":true}`, http.StatusOK},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequestWithContext(context.Background(),
			http.MethodPost, tc.target+"?clientID=c9", strings.NewReader(tc.body))
		req.Header.Set("Content-Type", "application/json")
		req.AddCookie(cookie)
		mux.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("POST %s %q: status = %d, want %d (body: %s)",
				tc.target, tc.body, rec.Code, tc.want, rec.Body.String())
		}
	}
}
