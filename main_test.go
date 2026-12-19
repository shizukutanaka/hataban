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

func requestSettings(s plan.Settings) plan.Settings {
	if s.DaysOff == nil {
		s.DaysOff = []string{}
	}
	if s.DismissalTimes == nil {
		s.DismissalTimes = map[string]string{}
	}
	return s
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

func postJSON(t *testing.T, h http.Handler, path string, v any) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return doReq(t, h, "POST", path, "127.0.0.1:8791", "", string(body))
}

func stateHouseholdCount(t *testing.T, h http.Handler) int {
	t.Helper()
	rec := doReq(t, h, "GET", "/api/state", "127.0.0.1:8791", "", "")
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
	return len(resp.Plan.Households)
}

func TestImportRejectsTooManyRowsWithoutPartialSave(t *testing.T) {
	h := testHandler(t)
	var b strings.Builder
	for i := 0; i < 1001; i++ {
		b.WriteString("世帯")
		b.WriteString(string(rune('A' + i%26)))
		b.WriteString(strings.Repeat("y", i/26))
		b.WriteByte('\n')
	}
	rec := postJSON(t, h, "/api/import", map[string]string{"text": b.String()})
	if rec.Code != 400 {
		t.Fatalf("import got %d, want 400 for 1001 rows: %.120s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "1000") {
		t.Fatalf("import error = %q, want row limit", rec.Body.String())
	}
	if got := stateHouseholdCount(t, h); got != 0 {
		t.Fatalf("households after rejected import = %d, want 0 (no partial import)", got)
	}
}

func TestImportRejectsRosterGrowthBeyondLimitWithoutPartialSave(t *testing.T) {
	h := testHandler(t)
	households := make([]plan.Household, 0, 999)
	for i := 0; i < 999; i++ {
		households = append(households, plan.Household{Name: strings.Repeat("x", 1) + strings.Repeat("y", i/26) + string(rune('A'+i%26)), Spots: []string{}, Unavailable: []int{}})
	}
	rec := postJSON(t, h, "/api/save", map[string]any{"households": households, "spots": []string{}, "settings": requestSettings(plan.Settings{})})
	if rec.Code != 200 {
		t.Fatalf("seed save got %d, want 200: %s", rec.Code, rec.Body.String())
	}
	rec = postJSON(t, h, "/api/import", map[string]string{"text": "新規1\n新規2"})
	if rec.Code != 400 {
		t.Fatalf("import got %d, want 400 when the combined roster exceeds the limit: %.120s", rec.Code, rec.Body.String())
	}
	if got := stateHouseholdCount(t, h); got != 999 {
		t.Fatalf("households after rejected import = %d, want the original 999", got)
	}
}

func TestGenerateRejectsOverLimitTableWithoutSaving(t *testing.T) {
	h := testHandler(t)
	spots := make([]string, 0, plan.MaxSpots)
	for i := 0; i < plan.MaxSpots; i++ {
		spots = append(spots, "地点"+strings.Repeat("x", i/26)+string(rune('A'+i%26)))
	}
	households := make([]plan.Household, 0, 10)
	for i := 0; i < 10; i++ {
		households = append(households, plan.Household{Name: "世帯" + string(rune('A'+i)), Spots: []string{}, Unavailable: []int{}})
	}
	// About eleven years of school days across MaxSpots spots would
	// produce roughly 271,000 entries, beyond the load-side cap.
	rec := postJSON(t, h, "/api/save", map[string]any{
		"households": households,
		"spots":      spots,
		"settings":   requestSettings(plan.Settings{Start: "2026-04-01", End: "2037-03-31"}),
	})
	if rec.Code != 200 {
		t.Fatalf("seed save got %d, want 200: %s", rec.Code, rec.Body.String())
	}
	rec = postJSON(t, h, "/api/generate", map[string]any{})
	if rec.Code != 400 {
		t.Fatalf("generate got %d, want 400 for a table over the entry limit: %.160s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), "100000") {
		t.Fatalf("generate error = %q, want the entry limit", rec.Body.String())
	}
	// The store must still serve the seeded state: nothing of the
	// refused table may have been written.
	rec = doReq(t, h, "GET", "/api/state", "127.0.0.1:8791", "", "")
	if rec.Code != 200 {
		t.Fatalf("state after refused generate got %d, want 200: %.160s", rec.Code, rec.Body.String())
	}
	var state struct {
		Plan struct {
			Assignments []plan.Assignment `json:"assignments"`
		} `json:"plan"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
		t.Fatalf("state response not JSON: %v", err)
	}
	if len(state.Plan.Assignments) != 0 {
		t.Fatalf("assignments after refused generate = %d, want 0 (nothing saved)", len(state.Plan.Assignments))
	}
}

func TestSaveAndImportRejectOverlongNames(t *testing.T) {
	longName := strings.Repeat("あ", 201)
	t.Run("save", func(t *testing.T) {
		h := testHandler(t)
		rec := postJSON(t, h, "/api/save", map[string]any{
			"households": []plan.Household{{Name: longName, Spots: []string{}, Unavailable: []int{}}},
			"spots":      []string{},
			"settings":   requestSettings(plan.Settings{}),
		})
		if rec.Code != 400 {
			t.Fatalf("save got %d, want 400 for a 201-character household name: %.120s", rec.Code, rec.Body.String())
		}
		if got := stateHouseholdCount(t, h); got != 0 {
			t.Fatalf("households after rejected save = %d, want 0", got)
		}
	})
	t.Run("import", func(t *testing.T) {
		h := testHandler(t)
		rec := postJSON(t, h, "/api/import", map[string]string{"text": longName})
		if rec.Code != 400 {
			t.Fatalf("import got %d, want 400 for a 201-character household name: %.120s", rec.Code, rec.Body.String())
		}
		if got := stateHouseholdCount(t, h); got != 0 {
			t.Fatalf("households after rejected import = %d, want 0", got)
		}
	})
}

func TestSaveRejectsTooManySpotsAndOverlongSpotNames(t *testing.T) {
	t.Run("too many spots", func(t *testing.T) {
		h := testHandler(t)
		spots := make([]string, 0, 101)
		for i := 0; i < 101; i++ {
			spots = append(spots, string(rune('A'+i%26))+strings.Repeat("x", i/26))
		}
		rec := postJSON(t, h, "/api/save", map[string]any{"households": []plan.Household{}, "spots": spots, "settings": requestSettings(plan.Settings{})})
		if rec.Code != 400 {
			t.Fatalf("save got %d, want 400 for 101 spots: %.120s", rec.Code, rec.Body.String())
		}
	})
	t.Run("overlong spot name", func(t *testing.T) {
		h := testHandler(t)
		rec := postJSON(t, h, "/api/save", map[string]any{"households": []plan.Household{}, "spots": []string{strings.Repeat("地", 201)}, "settings": requestSettings(plan.Settings{})})
		if rec.Code != 400 {
			t.Fatalf("save got %d, want 400 for a 201-character spot name: %.120s", rec.Code, rec.Body.String())
		}
	})
}

func TestImportAcceptsRosterAtSizeBounds(t *testing.T) {
	h := testHandler(t)
	var b strings.Builder
	b.WriteString(strings.Repeat("あ", 200))
	b.WriteByte('\n')
	for i := 1; i < 1000; i++ {
		b.WriteString("世帯")
		b.WriteString(string(rune('A' + i%26)))
		b.WriteString(strings.Repeat("y", i/26))
		b.WriteByte('\n')
	}
	rec := postJSON(t, h, "/api/import", map[string]string{"text": b.String()})
	if rec.Code != 200 {
		t.Fatalf("import got %d, want 200 at the size bounds: %.160s", rec.Code, rec.Body.String())
	}
	if got := stateHouseholdCount(t, h); got != 1000 {
		t.Fatalf("households at size bound = %d, want 1000", got)
	}
}

// reassignSeedHandler returns a handler whose store already holds a
// filled slot: 田中 on duty at 正門前 on 2026-04-01, with 山田 free to
// take it over.
func reassignSeedHandler(t *testing.T) http.Handler {
	t.Helper()
	path := filepath.Join(t.TempDir(), "hataban.json")
	seed := `{"version":1,"plan":{` +
		`"households":[` +
		`{"name":"田中","group":"","spots":[],"unavailable":[]},` +
		`{"name":"山田","group":"","spots":[],"unavailable":[]}` +
		`],` +
		`"spots":["正門前"],` +
		`"settings":{"start":"2026-04-01","end":"2026-04-30","days_off":[],"dismissal_times":{}},` +
		`"assignments":[{"date":"2026-04-01","spot":"正門前","household":"田中"}],` +
		`"unassigned":[]` +
		`}}`
	if err := os.WriteFile(path, []byte(seed), 0o644); err != nil {
		t.Fatal(err)
	}
	return (&server{store: &plan.Store{Path: path}}).routes()
}

func assignedHousehold(t *testing.T, h http.Handler) string {
	t.Helper()
	rec := doReq(t, h, "GET", "/api/state", "127.0.0.1:8791", "", "")
	if rec.Code != 200 {
		t.Fatalf("state got %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Plan struct {
			Assignments []plan.Assignment `json:"assignments"`
		} `json:"plan"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("state response not JSON: %v", err)
	}
	if len(resp.Plan.Assignments) != 1 {
		t.Fatalf("assignments = %+v, want exactly one", resp.Plan.Assignments)
	}
	return resp.Plan.Assignments[0].Household
}

func TestReassignRejectsTrailingGarbageWithoutSaving(t *testing.T) {
	h := reassignSeedHandler(t)
	body := `{"date":"2026-04-01","spot":"正門前","household":"山田"} GARBAGE {"x":1}`
	rec := doReq(t, h, "POST", "/api/reassign", "127.0.0.1:8791", "", body)
	if rec.Code != 400 {
		t.Fatalf("reassign got %d, want 400 for trailing garbage: %s", rec.Code, rec.Body.String())
	}
	if got := assignedHousehold(t, h); got != "田中" {
		t.Fatalf("household after rejected reassign = %q, want 田中 (unchanged)", got)
	}
}

func TestReassignRejectsSecondJSONValueWithoutSaving(t *testing.T) {
	h := reassignSeedHandler(t)
	body := `{"date":"2026-04-01","spot":"正門前","household":"山田"} {"household":"佐藤"}`
	rec := doReq(t, h, "POST", "/api/reassign", "127.0.0.1:8791", "", body)
	if rec.Code != 400 {
		t.Fatalf("reassign got %d, want 400 for a second JSON value: %s", rec.Code, rec.Body.String())
	}
	if got := assignedHousehold(t, h); got != "田中" {
		t.Fatalf("household after rejected reassign = %q, want 田中 (unchanged)", got)
	}
}

func TestReassignAcceptsValidRequest(t *testing.T) {
	h := reassignSeedHandler(t)
	body := `{"date":"2026-04-01","spot":"正門前","household":"山田"}`
	rec := doReq(t, h, "POST", "/api/reassign", "127.0.0.1:8791", "", body)
	if rec.Code != 200 {
		t.Fatalf("reassign got %d, want 200: %s", rec.Code, rec.Body.String())
	}
	if got := assignedHousehold(t, h); got != "山田" {
		t.Fatalf("household after reassign = %q, want 山田", got)
	}
}

func TestOversizedJSONBodyIsRejectedClearly(t *testing.T) {
	h := testHandler(t)
	body := `{"text":"` + strings.Repeat("a", 1<<20) + `"}`
	rec := doReq(t, h, "POST", "/api/import", "127.0.0.1:8791", "", body)
	if rec.Code != 400 {
		t.Fatalf("import got %d, want 400 for an over-1MiB body", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "大きすぎます") {
		t.Fatalf("import error = %q, want a clear size-limit error", rec.Body.String())
	}
	if got := stateHouseholdCount(t, h); got != 0 {
		t.Fatalf("households after rejected oversized body = %d, want 0", got)
	}
}
