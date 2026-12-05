package plan

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeStoreData(t *testing.T, raw []byte) *Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "hataban.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return &Store{Path: path}
}

func TestStoreLoadRejectsMissingPlan(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{name: "top-level null", raw: `null`},
		{name: "empty object", raw: `{}`},
		{name: "version only", raw: `{"version":1}`},
		{name: "null plan", raw: `{"version":1,"plan":null}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := writeStoreData(t, []byte(tc.raw))
			if _, err := st.Load(); err == nil {
				t.Fatal("Load must reject a file without a plan")
			} else if !strings.HasPrefix(err.Error(), "data file is corrupted: ") {
				t.Fatalf("error = %q, want data file corruption error", err)
			}
		})
	}
}

func TestStoreLoadValidatesPlan(t *testing.T) {
	cases := []struct {
		name    string
		plan    *Plan
		wantErr string
	}{
		{
			name: "duplicate household name",
			plan: &Plan{Households: []Household{
				{Name: "山田"},
				{Name: "山田"},
			}},
			wantErr: "世帯名",
		},
		{
			name: "unavailable weekday out of range",
			plan: &Plan{Households: []Household{
				{Name: "山田", Unavailable: []int{7}},
			}},
			wantErr: "不可曜日",
		},
		{
			name:    "invalid purpose",
			plan:    &Plan{Settings: Settings{Purpose: "festival"}},
			wantErr: "用途",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(fileFormat{Version: 1, Plan: tc.plan})
			if err != nil {
				t.Fatal(err)
			}
			st := writeStoreData(t, raw)
			if _, err := st.Load(); err == nil {
				t.Fatal("Load must reject a plan that fails validation")
			} else if !strings.HasPrefix(err.Error(), "data file is corrupted: ") ||
				!strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %q, want corruption error containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestStoreLoadRejectsUnsupportedVersion(t *testing.T) {
	const validPlan = `"plan":{"households":[{"name":"山田","group":"1班","spots":[],"unavailable":[]}],"spots":["正門前"],"settings":{"start":"2026-04-01","end":"2026-04-30","days_off":[]},"assignments":[],"unassigned":[]}`
	for _, version := range []int{999, 0, 2} {
		t.Run(fmt.Sprintf("version %d", version), func(t *testing.T) {
			raw := fmt.Sprintf(`{"version":%d,%s}`, version, validPlan)
			st := writeStoreData(t, []byte(raw))
			if _, err := st.Load(); err == nil {
				t.Fatalf("Load must reject data file version %d", version)
			} else if !strings.HasPrefix(err.Error(), "data file is corrupted: ") ||
				!strings.Contains(err.Error(), fmt.Sprintf("version %d", version)) {
				t.Fatalf("error = %q, want corruption error naming version %d", err, version)
			}
		})
	}
}

func TestStoreLoadAcceptsVersion1(t *testing.T) {
	st := writeStoreData(t, []byte(`{"version":1,"plan":{"households":[{"name":"山田","group":"1班","spots":[],"unavailable":[]}],"spots":["正門前"],"settings":{"start":"2026-04-01","end":"2026-04-30","days_off":[]},"assignments":[],"unassigned":[]}}`))
	p, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Households) != 1 || p.Households[0].Name != "山田" {
		t.Fatalf("version 1 plan mismatch: %+v", p.Households)
	}
}
