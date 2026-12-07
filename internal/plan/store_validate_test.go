package plan

import (
	"encoding/json"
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

func TestStoreLoadRejectsUnsupportedVersion(t *testing.T) {
	plan := &Plan{Households: []Household{{Name: "山田"}}}
	for _, version := range []int{2, 999, -1} {
		raw, err := json.Marshal(fileFormat{Version: version, Plan: plan})
		if err != nil {
			t.Fatal(err)
		}
		st := writeStoreData(t, raw)
		if _, err := st.Load(); err == nil {
			t.Errorf("version %d: Load must reject an unsupported format version", version)
		} else if !strings.Contains(err.Error(), "unsupported format version") {
			t.Errorf("version %d: error = %q, want unsupported format version error", version, err)
		}
	}
}

func TestStoreLoadAcceptsVersionOneAndLegacy(t *testing.T) {
	plan := &Plan{Households: []Household{{Name: "山田"}}}
	for _, version := range []int{0, 1} {
		raw, err := json.Marshal(fileFormat{Version: version, Plan: plan})
		if err != nil {
			t.Fatal(err)
		}
		st := writeStoreData(t, raw)
		got, err := st.Load()
		if err != nil {
			t.Errorf("version %d: Load must accept, got %v", version, err)
		} else if len(got.Households) != 1 || got.Households[0].Name != "山田" {
			t.Errorf("version %d: households = %+v", version, got.Households)
		}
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
