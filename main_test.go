package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"hataban/internal/plan"
)

func testHandler(t *testing.T) http.Handler {
	t.Helper()
	s := &server{store: &plan.Store{Path: filepath.Join(t.TempDir(), "hataban.json")}}
	return s.routes()
}

func doReq(t *testing.T, h http.Handler, method, path, host, origin, body string) *httptest.ResponseRecorder {
	t.Helper()
	var rdr *strings.Reader
	if body != "" {
		rdr = strings.NewReader(body)
	} else {
		rdr = strings.NewReader("")
	}
	req := httptest.NewRequest(method, path, rdr)
	req.Host = host
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestGuardAllowsLocalhostGet(t *testing.T) {
	rec := doReq(t, testHandler(t), "GET", "/api/state", "127.0.0.1:8791", "", "")
	if rec.Code != 200 {
		t.Fatalf("got %d, want 200", rec.Code)
	}
}

func TestGuardRejectsForeignHost(t *testing.T) {
	rec := doReq(t, testHandler(t), "GET", "/api/state", "evil.example.com", "", "")
	if rec.Code != 403 {
		t.Fatalf("got %d, want 403", rec.Code)
	}
}

func TestGuardRejectsForeignOrigin(t *testing.T) {
	rec := doReq(t, testHandler(t), "POST", "/api/save", "127.0.0.1:8791", "http://evil.example.com", "{}")
	if rec.Code != 403 {
		t.Fatalf("got %d, want 403", rec.Code)
	}
}

func TestGuardRejectsMalformedOrigin(t *testing.T) {
	rec := doReq(t, testHandler(t), "POST", "/api/save", "127.0.0.1:8791", "http://[::1", "{}")
	if rec.Code != 403 {
		t.Fatalf("got %d, want 403", rec.Code)
	}
}

func TestGuardAllowsMatchingOrigin(t *testing.T) {
	rec := doReq(t, testHandler(t), "POST", "/api/save", "127.0.0.1:8791", "http://127.0.0.1:8791", "{}")
	if rec.Code == 403 {
		t.Fatalf("got 403 for matching origin, want non-403 (got %d)", rec.Code)
	}
}

func TestGuardAllowsMissingOrigin(t *testing.T) {
	rec := doReq(t, testHandler(t), "POST", "/api/save", "127.0.0.1:8791", "", "{}")
	if rec.Code == 403 {
		t.Fatalf("got 403 for missing origin, want non-403 (got %d)", rec.Code)
	}
}

func TestSaveRejectsEmptyDataFileWithoutOverwriting(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hataban.json")
	if err := os.WriteFile(path, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	h := (&server{store: &plan.Store{Path: path}}).routes()

	rec := doReq(t, h, "GET", "/api/state", "127.0.0.1:8791", "", "")
	if rec.Code != 500 {
		t.Errorf("state got %d, want 500 for an empty data file", rec.Code)
	}
	body := `{"households":[{"name":"田中","group":"","spots":[],"unavailable":[]}],"spots":[],"settings":{}}`
	rec = doReq(t, h, "POST", "/api/save", "127.0.0.1:8791", "", body)
	if rec.Code != 500 {
		t.Errorf("save got %d, want 500 for an empty data file", rec.Code)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) != 0 {
		t.Errorf("empty data file was overwritten with %d bytes", len(raw))
	}
}

func TestImportSkipsTrimmedDuplicate(t *testing.T) {
	h := testHandler(t)
	// Seed the roster with a name carrying a trailing space. Validate
	// judges duplicates on the trimmed name, so this passes /api/save.
	saveBody := `{"households":[{"name":"田中 ","group":"","spots":[],"unavailable":[]}],"spots":[],"settings":{}}`
	rec := doReq(t, h, "POST", "/api/save", "127.0.0.1:8791", "", saveBody)
	if rec.Code != 200 {
		t.Fatalf("save got %d, want 200: %s", rec.Code, rec.Body.String())
	}
	// Importing the trimmed-same name must skip it, not duplicate it.
	rec = doReq(t, h, "POST", "/api/import", "127.0.0.1:8791", "", `{"text":"田中"}`)
	if rec.Code != 200 {
		t.Fatalf("import got %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Imported int      `json:"imported"`
		Skipped  []string `json:"skipped"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("import response not JSON: %v", err)
	}
	if resp.Imported != 0 {
		t.Fatalf("imported = %d, want 0", resp.Imported)
	}
	if len(resp.Skipped) != 1 || resp.Skipped[0] != "田中" {
		t.Fatalf("skipped = %v, want [田中]", resp.Skipped)
	}
	// The store must still load cleanly: no self-poisoned data file.
	rec = doReq(t, h, "GET", "/api/state", "127.0.0.1:8791", "", "")
	if rec.Code != 200 {
		t.Fatalf("state got %d, want 200: %s", rec.Code, rec.Body.String())
	}
}

func TestImportRejectsUnknownHouseholdSpot(t *testing.T) {
	h := testHandler(t)
	saveBody := `{"households":[],"spots":["正門前"],"settings":{"start":"2026-04-01","end":"2026-04-01","days_off":[]}}`
	rec := doReq(t, h, "POST", "/api/save", "127.0.0.1:8791", "", saveBody)
	if rec.Code != 200 {
		t.Fatalf("save got %d, want 200: %s", rec.Code, rec.Body.String())
	}

	rec = doReq(t, h, "POST", "/api/import", "127.0.0.1:8791", "", `{"text":"山田,1班,正門前x,月"}`)
	if rec.Code != 400 {
		t.Fatalf("import got %d, want 400: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "地点一覧") {
		t.Fatalf("import error = %q, want an unknown-spot error", rec.Body.String())
	}

	rec = doReq(t, h, "GET", "/api/state", "127.0.0.1:8791", "", "")
	if rec.Code != 200 {
		t.Fatalf("state got %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Plan struct {
			Households []plan.Household `json:"households"`
		} `json:"plan"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("state response not JSON: %v", err)
	}
	if len(resp.Plan.Households) != 0 {
		t.Fatalf("households = %+v, want none saved", resp.Plan.Households)
	}
}

func TestEmbeddedResultRendererDoesNotUseDelimitedSlotKeys(t *testing.T) {
	html := string(indexHTML)
	for _, bad := range []string{
		`a.date + "|" + a.spot`,
		`u.date + "|" + u.spot`,
		`.split("|")`,
	} {
		if strings.Contains(html, bad) {
			t.Errorf("embedded result renderer uses delimiter-packed slot key %q", bad)
		}
	}
}

func TestImportResponseStateHasNoNullSlices(t *testing.T) {
	h := testHandler(t)
	rec := doReq(t, h, "POST", "/api/import", "127.0.0.1:8791", "", `{"text":"山田"}`)
	if rec.Code != 200 {
		t.Fatalf("import got %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		State struct {
			Plan struct {
				Households []struct {
					Name        string   `json:"name"`
					Spots       []string `json:"spots"`
					Unavailable []int    `json:"unavailable"`
				} `json:"households"`
			} `json:"plan"`
		} `json:"state"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("import response not JSON: %v", err)
	}
	if len(resp.State.Plan.Households) != 1 {
		t.Fatalf("households = %d, want 1", len(resp.State.Plan.Households))
	}
	got := resp.State.Plan.Households[0]
	if got.Spots == nil {
		t.Fatalf("household %q spots is null, want []", got.Name)
	}
	if got.Unavailable == nil {
		t.Fatalf("household %q unavailable is null, want []", got.Name)
	}
}

func TestSaveRejectsWhitespaceEquivalentHouseholds(t *testing.T) {
	h := testHandler(t)
	body := `{"households":[{"name":"山田 花子","group":"","spots":[],"unavailable":[]},{"name":"山田　花子","group":"","spots":[],"unavailable":[]}],"spots":[],"settings":{}}`
	rec := doReq(t, h, "POST", "/api/save", "127.0.0.1:8791", "", body)
	if rec.Code != 400 {
		t.Fatalf("save got %d, want 400 for whitespace-equivalent duplicate households: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "重複") {
		t.Fatalf("save error = %q, want duplicate-name error", rec.Body.String())
	}
}

func TestImportSkipsWhitespaceEquivalentDuplicates(t *testing.T) {
	h := testHandler(t)
	saveBody := `{"households":[{"name":"山田 花子","group":"","spots":[],"unavailable":[]}],"spots":[],"settings":{}}`
	rec := doReq(t, h, "POST", "/api/save", "127.0.0.1:8791", "", saveBody)
	if rec.Code != 200 {
		t.Fatalf("save got %d, want 200: %s", rec.Code, rec.Body.String())
	}

	rec = doReq(t, h, "POST", "/api/import", "127.0.0.1:8791", "", `{"text":"山田　花子\n山田  花子\n山田花子"}`)
	if rec.Code != 200 {
		t.Fatalf("import got %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Imported int      `json:"imported"`
		Skipped  []string `json:"skipped"`
		State    struct {
			Plan struct {
				Households []plan.Household `json:"households"`
			} `json:"plan"`
		} `json:"state"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("import response not JSON: %v", err)
	}
	if resp.Imported != 0 {
		t.Fatalf("imported = %d, want 0", resp.Imported)
	}
	if len(resp.Skipped) != 3 {
		t.Fatalf("skipped = %v, want all 3 whitespace-equivalent rows", resp.Skipped)
	}
	if len(resp.State.Plan.Households) != 1 {
		t.Fatalf("households = %+v, want only the original row", resp.State.Plan.Households)
	}
}
