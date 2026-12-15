package plan

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"
)

func dutyFieldCapCases() []struct {
	name    string
	plan    *Plan
	wantErr string
} {
	return []struct {
		name    string
		plan    *Plan
		wantErr string
	}{
		{
			name: "assignment spot over limit",
			plan: &Plan{Assignments: []Assignment{
				{Date: "2026-04-08", Spot: strings.Repeat("地", MaxTextRunes+1), Household: "山田"},
			}},
			wantErr: fmt.Sprintf("割り当て 1 件目の地点は%d文字までです（%d文字）", MaxTextRunes, MaxTextRunes+1),
		},
		{
			name: "assignment household over limit",
			plan: &Plan{Assignments: []Assignment{
				{Date: "2026-04-08", Spot: "北門", Household: strings.Repeat("世", MaxTextRunes+1)},
			}},
			wantErr: fmt.Sprintf("割り当て 1 件目の世帯は%d文字までです（%d文字）", MaxTextRunes, MaxTextRunes+1),
		},
		{
			name: "unassigned spot over limit",
			plan: &Plan{Unassigned: []Unassigned{
				{Date: "2026-04-08", Spot: strings.Repeat("地", MaxTextRunes+1), Reason: "割り当て不可"},
			}},
			wantErr: fmt.Sprintf("未割り当て 1 件目の地点は%d文字までです（%d文字）", MaxTextRunes, MaxTextRunes+1),
		},
		{
			name: "unassigned reason over limit",
			plan: &Plan{Unassigned: []Unassigned{
				{Date: "2026-04-08", Spot: "北門", Reason: strings.Repeat("理", MaxTextRunes+23)},
			}},
			wantErr: fmt.Sprintf("未割り当て 1 件目の理由は%d文字までです（%d文字）", MaxTextRunes+22, MaxTextRunes+23),
		},
	}
}

func TestStoreLoadRejectsOverlongDutyTableFields(t *testing.T) {
	for _, tc := range dutyFieldCapCases() {
		t.Run(tc.name, func(t *testing.T) {
			st := writeStorePlan(t, tc.plan)
			if _, err := st.Load(); err == nil {
				t.Fatal("Load must reject an overlong duty-table field")
			} else if !strings.HasPrefix(err.Error(), "data file is corrupted: ") ||
				!strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %q, want corruption error containing %q", err, tc.wantErr)
			}
		})
	}
}

func TestStoreLoadAcceptsDutyTableFieldsAtLimit(t *testing.T) {
	maxText := strings.Repeat("地", MaxTextRunes)
	maxHousehold := strings.Repeat("世", MaxTextRunes)
	maxReason := strings.Repeat("理", MaxTextRunes+22)
	textLengthReason := strings.Repeat("理", MaxTextRunes)
	p := &Plan{
		Assignments: []Assignment{
			{Date: "2026-04-08", Spot: maxText, Household: maxHousehold},
		},
		Unassigned: []Unassigned{
			{Date: "2026-04-09", Spot: maxText, Reason: maxReason},
			{Date: "2026-04-10", Spot: maxText, Reason: textLengthReason},
		},
	}
	st := writeStorePlan(t, p)
	got, err := st.Load()
	if err != nil {
		t.Fatalf("Load must accept duty-table fields exactly at their limits: %v", err)
	}
	if len(got.Assignments) != 1 || len(got.Unassigned) != 2 {
		t.Fatalf("loaded table counts = %d assignments, %d unassigned; want 1 and 2", len(got.Assignments), len(got.Unassigned))
	}
	if got.Assignments[0].Spot != maxText || got.Assignments[0].Household != maxHousehold ||
		got.Unassigned[0].Spot != maxText || got.Unassigned[0].Reason != maxReason ||
		got.Unassigned[1].Reason != textLengthReason {
		t.Fatalf("loaded table changed the boundary-length values: %+v", got)
	}
}

func TestStoreSaveRejectsOverlongDutyTableFields(t *testing.T) {
	for _, tc := range dutyFieldCapCases() {
		t.Run(tc.name, func(t *testing.T) {
			st := &Store{Path: filepath.Join(t.TempDir(), "hataban.json")}
			tc.plan.Normalize()
			err := st.Save(tc.plan)
			if err == nil {
				t.Fatal("Save must reject an overlong duty-table field")
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %q, want %q", err, tc.wantErr)
			}
			if _, statErr := os.Stat(st.Path); !os.IsNotExist(statErr) {
				t.Fatalf("a refused Save must not write the data file (stat err = %v)", statErr)
			}
		})
	}
}

func TestGeneratedLongestReasonSurvivesSaveLoad(t *testing.T) {
	longSpot := strings.Repeat("地", MaxTextRunes)
	p := &Plan{
		Households: []Household{{Name: "山田", Spots: []string{"別地点"}}},
		Spots:      []string{longSpot, "別地点"},
		Settings:   Settings{Start: "2026-04-08", End: "2026-04-08"},
	}
	p.Normalize()
	assignments, unassigned, err := Generate(p)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(assignments) != 1 || len(unassigned) != 1 {
		t.Fatalf("Generate counts = %d assignments, %d unassigned; want 1 each", len(assignments), len(unassigned))
	}
	wantReason := fmt.Sprintf("地点「%s」を担当できる世帯が登録されていません", longSpot)
	if unassigned[0].Spot != longSpot || unassigned[0].Reason != wantReason {
		t.Fatalf("generated unassigned slot = %+v, want the long spot with the embedded-spot reason", unassigned[0])
	}
	if n := utf8.RuneCountInString(unassigned[0].Reason); n != MaxTextRunes+22 {
		t.Fatalf("generated reason length = %d runes, want %d", n, MaxTextRunes+22)
	}

	p.Assignments = assignments
	p.Unassigned = unassigned
	st := &Store{Path: filepath.Join(t.TempDir(), "hataban.json")}
	if err := st.Save(p); err != nil {
		t.Fatalf("Save must accept the longest generated reason: %v", err)
	}
	got, err := st.Load()
	if err != nil {
		t.Fatalf("Load must accept the longest generated reason: %v", err)
	}
	if len(got.Unassigned) != 1 || got.Unassigned[0].Reason != wantReason {
		t.Fatalf("loaded unassigned slots = %+v, want the generated reason unchanged", got.Unassigned)
	}
}
