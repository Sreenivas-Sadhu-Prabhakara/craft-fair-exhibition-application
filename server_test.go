package main

import (
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sreenivas-sadhu-prabhakara/craft-fair-exhibition-application/internal/fairs"
)

func testServer(t *testing.T) (*Server, *Store) {
	t.Helper()
	store, err := OpenStore(filepath.Join(t.TempDir(), "fairs-data.json"))
	if err != nil {
		t.Fatal(err)
	}
	ui, err := fs.Sub(webFiles, "web")
	if err != nil {
		t.Fatal(err)
	}
	return NewServer(store, ui, true), store
}

func ask(s *Server, method, path, body string, change ...func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, "http://127.0.0.1"+path, strings.NewReader(body))
	for _, c := range change {
		c(r)
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, r)
	return w
}

const newFair = `{"name":"Haat","jury":"none","status":"applied","stallFee":"1,250.50"}`

func TestSaveReloadAndConflict(t *testing.T) {
	s, store := testServer(t)
	if w := ask(s, "PUT", "/api/fair", newFair); w.Code != 400 || !strings.Contains(w.Body.String(), "currency") {
		t.Fatalf("no currency: %d %s", w.Code, w.Body)
	}
	if w := ask(s, "PUT", "/api/currency", `{"currency":"INR"}`); w.Code != 200 {
		t.Fatal(w.Body)
	}
	if w := ask(s, "PUT", "/api/fair", newFair); w.Code != 200 || !strings.Contains(w.Body.String(), `"stallFee":"1250.50"`) {
		t.Fatal(w.Body)
	}
	info, err := os.Stat(store.Path())
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("data file mode: %v %v", info.Mode(), err)
	}
	again, err := OpenStore(store.Path())
	if err != nil {
		t.Fatal(err)
	}
	again.Read(func(b *fairs.Book) {
		if len(b.Fairs) != 1 || *b.Fairs[0].StallFee != 125050 || b.Currency != "INR" {
			t.Errorf("after a restart: %+v", b)
		}
	})
	stale := `{"id":1,"rev":9,"name":"Haat","jury":"none","status":"paid"}`
	if w := ask(s, "PUT", "/api/fair", stale); w.Code != http.StatusConflict {
		t.Errorf("stale edit: %d", w.Code)
	}
	if w := ask(s, "DELETE", "/api/fair?id=1&rev=1", ""); w.Code != 200 {
		t.Errorf("delete: %d %s", w.Code, w.Body)
	}
}

func TestBadRequestsAreRefused(t *testing.T) {
	s, _ := testServer(t)
	for _, body := range []string{`{`, `{"name":"A","jury":"none","status":"applied","stallFee":12.5}`, `{"name":"A","jury":"none","status":"applied","surprise":1}`} {
		if w := ask(s, "PUT", "/api/fair", body); w.Code != 400 {
			t.Errorf("%s: %d", body, w.Code)
		}
	}
	if w := ask(s, "DELETE", "/api/fair?id=x", ""); w.Code != 400 {
		t.Errorf("delete without an id: %d", w.Code)
	}
}

func TestOtherWebsitesCannotReadOrWrite(t *testing.T) {
	s, _ := testServer(t)
	if w := ask(s, "GET", "/api/state", "", func(r *http.Request) { r.Host = "evil.example:20681" }); w.Code != http.StatusForbidden {
		t.Errorf("foreign host: %d", w.Code)
	}
	if w := ask(s, "PUT", "/api/currency", `{"currency":"INR"}`, func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }); w.Code != http.StatusForbidden {
		t.Errorf("cross-site write: %d", w.Code)
	}
	for _, host := range []string{"localhost:1", "127.0.0.1", "[::1]:8080"} {
		if w := ask(s, "GET", "/api/state", "", func(r *http.Request) { r.Host = host }); w.Code != 200 {
			t.Errorf("%s: %d", host, w.Code)
		}
	}
}

func TestDamagedFileStopsTheProgramAndIsKept(t *testing.T) {
	good := `{"id":1,"rev":1,"name":"Haat","jury":"none","status":"applied","documents":[],"history":[{"status":"applied","recorded":"2026-12-01"}]}`
	for _, content := range []string{"", "{", `{"fairs":[]}`, `{"version":2}`,
		// Parseable, but nothing this tool could have written (review): each used to open and break a page.
		`{"version":1,"nextId":2,"fairs":null}`,
		`{"version":1,"nextId":2,"fairs":[` + strings.Replace(good, `"status":"applied"`, `"status":"bogus"`, 1) + `]}`,
		`{"version":1,"nextId":2,"fairs":[` + good + `,` + good + `]}`,
		`{"version":1,"nextId":2,"fairs":[` + strings.Replace(good, `"history":[{"status":"applied","recorded":"2026-12-01"}]`, `"history":[]`, 1) + `]}`,
		`{"version":1,"nextId":2,"fairs":[` + strings.Replace(good, `"jury":"none"`, `"jury":"none","stallFee":"100"`, 1) + `]}`,
	} {
		path := filepath.Join(t.TempDir(), "fairs-data.json")
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenStore(path); err == nil {
			t.Errorf("%q was opened as an empty book", content)
		}
		if after, _ := os.ReadFile(path); string(after) != content {
			t.Errorf("%q was changed", content)
		}
	}
}

func TestAGoodFileStillOpens(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fairs-data.json")
	content := `{"version":1,"currency":"INR","nextId":2,"fairs":[{"id":1,"rev":3,"name":"Haat","jury":"none","status":"paid","starts":"2026-01-10","ends":"2026-01-10","documents":[],"stallFee":"500","history":[{"status":"paid","recorded":"2026-01-01"}],"log":{"sales":"100","goods":"0","stall":"0","travel":"0","other":"0"}}]}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenStore(path); err != nil {
		t.Fatal(err)
	}
}

func TestFailedSaveChangesNothing(t *testing.T) {
	s, store := testServer(t)
	if w := ask(s, "PUT", "/api/currency", `{"currency":"INR"}`); w.Code != 200 {
		t.Fatal(w.Body)
	}
	// A second copy of the tool writes the file behind this one's back.
	other := []byte(`{"version":1,"currency":"PHP","nextId":1,"fairs":[]}`)
	if err := os.WriteFile(store.Path(), other, 0o600); err != nil {
		t.Fatal(err)
	}
	if w := ask(s, "PUT", "/api/fair", newFair); w.Code == 200 || !strings.Contains(w.Body.String(), "NOT SAVED") {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	store.Read(func(b *fairs.Book) {
		if len(b.Fairs) != 0 {
			t.Error("the unsaved fair is shown as if it were saved")
		}
	})
	if after, _ := os.ReadFile(store.Path()); string(after) != string(other) {
		t.Error("the other copy's file was overwritten")
	}
}
