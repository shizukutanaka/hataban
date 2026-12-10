package plan

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func writeStoreData(t *testing.T, raw []byte) *Store {
	t.Helper()
	path := filepath.Join(t.TempDir(), "hataban.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	return &Store{Path: path}
}

func TestStoreLoadRejectsOverlongPeriod(t *testing.T) {
	plan := &Plan{Settings: Settings{Start: "0001-01-01", End: "9999-12-31"}}
	raw, err := json.Marshal(fileFormat{Version: 1, Plan: plan})
	if err != nil {
		t.Fatal(err)
	}
	st := writeStoreData(t, raw)
	if _, err := st.Load(); err == nil {
		t.Fatal("Load must reject a plan whose period exceeds the cap")
	} else if !strings.HasPrefix(err.Error(), "data file is corrupted: ") ||
		!strings.Contains(err.Error(), "期間は") {
		t.Fatalf("error = %q, want corruption error mentioning the period cap", err)
	}
}

func TestStoreLoadRejectsEmptyFile(t *testing.T) {
	st := writeStoreData(t, nil)
	if _, err := st.Load(); err == nil {
		t.Fatal("Load must reject an empty data file instead of treating it as an empty plan")
	} else if !strings.HasPrefix(err.Error(), "data file is corrupted: ") ||
		!strings.Contains(err.Error(), "empty") {
		t.Fatalf("error = %q, want corruption error mentioning an empty file", err)
	}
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
			name: "duplicate household hidden by full-width space",
			plan: &Plan{Households: []Household{
				{Name: "山田 花子"},
				{Name: "山田　花子"},
			}},
			wantErr: "重複",
		},
		{
			name: "unavailable weekday out of range",
			plan: &Plan{Households: []Household{
				{Name: "山田", Unavailable: []int{7}},
			}},
			wantErr: "不可曜日",
		},
		{
			name: "household spot not in master spots",
			plan: &Plan{
				Households: []Household{{Name: "山田", Spots: []string{"正門前x"}}},
				Spots:      []string{"正門前"},
			},
			wantErr: "地点一覧",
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

func writeStorePlan(t *testing.T, p *Plan) *Store {
	t.Helper()
	raw, err := json.Marshal(fileFormat{Version: 1, Plan: p})
	if err != nil {
		t.Fatal(err)
	}
	return writeStoreData(t, raw)
}

func TestStoreLoadRejectsInvalidDutyTable(t *testing.T) {
	cases := []struct {
		name    string
		plan    *Plan
		wantErr string
	}{
		{
			name: "assignment date does not parse",
			plan: &Plan{Assignments: []Assignment{
				{Date: "2025-13-01", Spot: "北門", Household: "山田"},
			}},
			wantErr: "日付",
		},
		{
			name: "unassigned date does not parse",
			plan: &Plan{Unassigned: []Unassigned{
				{Date: "not-a-date", Spot: "北門", Reason: "割り当て不可"},
			}},
			wantErr: "日付",
		},
		{
			name: "duplicate slot in assignments",
			plan: &Plan{Assignments: []Assignment{
				{Date: "2025-01-06", Spot: "北門", Household: "山田"},
				{Date: "2025-01-06", Spot: "北門", Household: "佐藤"},
			}},
			wantErr: "重複",
		},
		{
			name: "duplicate slot in unassigned",
			plan: &Plan{Unassigned: []Unassigned{
				{Date: "2025-01-06", Spot: "北門", Reason: "割り当て不可"},
				{Date: "2025-01-06", Spot: "北門", Reason: "割り当て不可"},
			}},
			wantErr: "重複",
		},
		{
			name: "duplicate slot hidden by spot whitespace",
			plan: &Plan{Assignments: []Assignment{
				{Date: "2025-01-06", Spot: "北門", Household: "山田"},
				{Date: "2025-01-06", Spot: "北門 ", Household: "佐藤"},
			}},
			wantErr: "重複",
		},
		{
			name: "slot in both assignments and unassigned hidden by spot whitespace",
			plan: &Plan{
				Assignments: []Assignment{
					{Date: "2025-01-06", Spot: "北門", Household: "山田"},
				},
				Unassigned: []Unassigned{
					{Date: "2025-01-06", Spot: "北門\t", Reason: "割り当て不可"},
				},
			},
			wantErr: "重複",
		},
		{
			name: "slot in both assignments and unassigned",
			plan: &Plan{
				Assignments: []Assignment{
					{Date: "2025-01-06", Spot: "北門", Household: "山田"},
				},
				Unassigned: []Unassigned{
					{Date: "2025-01-06", Spot: "北門", Reason: "割り当て不可"},
				},
			},
			wantErr: "重複",
		},
		{
			name: "same household at two spots on one day",
			plan: &Plan{Assignments: []Assignment{
				{Date: "2025-01-06", Spot: "北門", Household: "山田"},
				{Date: "2025-01-06", Spot: "南門", Household: "山田"},
			}},
			wantErr: "同日",
		},
		{
			name: "same household at two spots hidden by household whitespace",
			plan: &Plan{Assignments: []Assignment{
				{Date: "2025-01-06", Spot: "北門", Household: "山田"},
				{Date: "2025-01-06", Spot: "南門", Household: "山田 "},
			}},
			wantErr: "同日",
		},
		{
			name: "blank assignment spot",
			plan: &Plan{Assignments: []Assignment{
				{Date: "2025-01-06", Spot: " \t", Household: "山田"},
			}},
			wantErr: "地点",
		},
		{
			name: "blank assignment household",
			plan: &Plan{Assignments: []Assignment{
				{Date: "2025-01-06", Spot: "北門", Household: "  "},
			}},
			wantErr: "世帯",
		},
		{
			name: "blank unassigned spot",
			plan: &Plan{Unassigned: []Unassigned{
				{Date: "2025-01-06", Spot: "", Reason: "割り当て不可"},
			}},
			wantErr: "地点",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := writeStorePlan(t, tc.plan)
			if _, err := st.Load(); err == nil {
				t.Fatal("Load must reject an invalid duty table")
			} else if !strings.HasPrefix(err.Error(), "data file is corrupted: ") ||
				!strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %q, want corruption error containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestStoreLoadAcceptsValidDutyTable(t *testing.T) {
	p := &Plan{
		Households: []Household{{Name: "山田"}},
		Spots:      []string{"北門"},
		Assignments: []Assignment{
			{Date: "2025-01-06", Spot: "北門", Household: "削除済み世帯"},
			{Date: "2025-01-07", Spot: "北門", Household: "山田"},
		},
		Unassigned: []Unassigned{
			{Date: "2025-01-08", Spot: "北門", Reason: "割り当て可能な世帯がありません"},
		},
	}
	st := writeStorePlan(t, p)
	got, err := st.Load()
	if err != nil {
		t.Fatalf("Load must accept a valid duty table, including off-roster households: %v", err)
	}
	if len(got.Assignments) != 2 || len(got.Unassigned) != 1 {
		t.Fatalf("loaded table = %+v, want 2 assignments and 1 unassigned slot", got)
	}
}

func TestStoreLoadAppliesRosterBounds(t *testing.T) {
	makeHouseholds := func(n int) []Household {
		households := make([]Household, 0, n)
		for i := 0; i < n; i++ {
			households = append(households, Household{Name: fmt.Sprintf("世帯%04d", i)})
		}
		return households
	}
	makeSpots := func(n int) []string {
		spots := make([]string, 0, n)
		for i := 0; i < n; i++ {
			spots = append(spots, fmt.Sprintf("地点%03d", i))
		}
		return spots
	}

	t.Run("households at limit", func(t *testing.T) {
		st := writeStorePlan(t, &Plan{Households: makeHouseholds(MaxHouseholds)})
		if _, err := st.Load(); err != nil {
			t.Fatalf("Load must accept %d households: %v", MaxHouseholds, err)
		}
	})
	t.Run("households over limit", func(t *testing.T) {
		st := writeStorePlan(t, &Plan{Households: makeHouseholds(MaxHouseholds + 1)})
		if _, err := st.Load(); err == nil {
			t.Fatal("Load must reject too many households")
		} else if !strings.Contains(err.Error(), "世帯は1000件までです") {
			t.Fatalf("error = %q, want household count limit", err)
		}
	})
	t.Run("spots at limit", func(t *testing.T) {
		st := writeStorePlan(t, &Plan{Spots: makeSpots(MaxSpots)})
		if _, err := st.Load(); err != nil {
			t.Fatalf("Load must accept %d spots: %v", MaxSpots, err)
		}
	})
	t.Run("spots over limit", func(t *testing.T) {
		st := writeStorePlan(t, &Plan{Spots: makeSpots(MaxSpots + 1)})
		if _, err := st.Load(); err == nil {
			t.Fatal("Load must reject too many spots")
		} else if !strings.Contains(err.Error(), "地点は100件までです") {
			t.Fatalf("error = %q, want spot count limit", err)
		}
	})
	t.Run("text over limit", func(t *testing.T) {
		st := writeStorePlan(t, &Plan{Households: []Household{{Name: strings.Repeat("あ", MaxTextRunes+1)}}})
		if _, err := st.Load(); err == nil {
			t.Fatal("Load must reject an overlong household name")
		} else if !strings.Contains(err.Error(), "200文字までです") {
			t.Fatalf("error = %q, want text length limit", err)
		}
	})
}

func TestStoreLoadRejectsAssignmentsOverDutyEntryLimit(t *testing.T) {
	assignments := make([]Assignment, 0, MaxDutyEntries+1)
	for i := 0; i < MaxDutyEntries+1; i++ {
		assignments = append(assignments, Assignment{Date: "2025-01-06", Spot: "北門", Household: "山田"})
	}
	st := writeStorePlan(t, &Plan{Assignments: assignments})
	if _, err := st.Load(); err == nil {
		t.Fatal("Load must reject assignments over the duty entry limit")
	} else if !strings.HasPrefix(err.Error(), "data file is corrupted: ") ||
		!strings.Contains(err.Error(), "当番表のエントリは100000件までです") ||
		!strings.Contains(err.Error(), "100001件入力されています") {
		t.Fatalf("error = %q, want corruption error with the entry count and limit", err)
	}
}

func TestStoreLoadRejectsCombinedDutyEntriesOverLimit(t *testing.T) {
	assignments := make([]Assignment, 0, MaxDutyEntries/2+1)
	for i := 0; i < MaxDutyEntries/2+1; i++ {
		assignments = append(assignments, Assignment{Date: "2025-01-06", Spot: "北門", Household: "山田"})
	}
	unassigned := make([]Unassigned, 0, MaxDutyEntries/2)
	for i := 0; i < MaxDutyEntries/2; i++ {
		unassigned = append(unassigned, Unassigned{Date: "2025-01-06", Spot: "北門", Reason: "割り当て不可"})
	}
	st := writeStorePlan(t, &Plan{Assignments: assignments, Unassigned: unassigned})
	if _, err := st.Load(); err == nil {
		t.Fatal("Load must reject assignments and unassigned slots whose combined count is over the limit")
	} else if !strings.HasPrefix(err.Error(), "data file is corrupted: ") ||
		!strings.Contains(err.Error(), "当番表のエントリは100000件までです") ||
		!strings.Contains(err.Error(), "100001件入力されています") {
		t.Fatalf("error = %q, want corruption error with the combined entry count and limit", err)
	}
}

func TestStoreLoadAcceptsDutyEntriesAtLimit(t *testing.T) {
	households := make([]Household, 0, MaxSpots)
	spots := make([]string, 0, MaxSpots)
	for i := 0; i < MaxSpots; i++ {
		households = append(households, Household{Name: fmt.Sprintf("世帯%03d", i)})
		spots = append(spots, fmt.Sprintf("地点%03d", i))
	}
	days := MaxDutyEntries / MaxSpots
	assignments := make([]Assignment, 0, MaxDutyEntries)
	base := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	for day := 0; day < days; day++ {
		date := base.AddDate(0, 0, day).Format("2006-01-02")
		for i, spot := range spots {
			assignments = append(assignments, Assignment{Date: date, Spot: spot, Household: households[i].Name})
		}
	}
	st := writeStorePlan(t, &Plan{Households: households, Spots: spots, Assignments: assignments})
	got, err := st.Load()
	if err != nil {
		t.Fatalf("Load must accept %d duty entries: %v", MaxDutyEntries, err)
	}
	if len(got.Assignments) != MaxDutyEntries {
		t.Fatalf("loaded assignments = %d, want %d", len(got.Assignments), MaxDutyEntries)
	}
}
