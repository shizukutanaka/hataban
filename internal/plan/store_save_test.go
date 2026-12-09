package plan

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The save side must refuse anything Load would refuse, so a plan
// that was saved can always be loaded back. These tests pin the
// invariant "Save succeeds ⇒ Load succeeds" at the boundaries Load
// enforces: the duty-entry cap, the roster bounds and the duty-table
// rules. Before the save-side checks existed, each of the rejected
// plans below could be written and then never opened again.

func saveTarget(t *testing.T) *Store {
	t.Helper()
	return &Store{Path: filepath.Join(t.TempDir(), "hataban.json")}
}

func unassignedEntries(n int) []Unassigned {
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	out := make([]Unassigned, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, Unassigned{
			Date:   base.AddDate(0, 0, i).Format("2006-01-02"),
			Spot:   fmt.Sprintf("未割地点%d", i),
			Reason: "テスト",
		})
	}
	return out
}

func TestStoreSaveRejectsEntriesOverLimit(t *testing.T) {
	st := saveTarget(t)
	p := &Plan{Unassigned: unassignedEntries(MaxDutyEntries + 1)}
	p.Normalize()
	err := st.Save(p)
	if err == nil {
		t.Fatal("Save must refuse a duty table over MaxDutyEntries")
	}
	if !strings.Contains(err.Error(), fmt.Sprintf("%d件まで", MaxDutyEntries)) {
		t.Fatalf("error = %q, want the duty entry limit", err)
	}
	if _, statErr := os.Stat(st.Path); !os.IsNotExist(statErr) {
		t.Fatalf("a refused Save must not write the data file (stat err = %v)", statErr)
	}
}

func TestStoreSaveAcceptsExactlyMaxEntries(t *testing.T) {
	st := saveTarget(t)
	half := MaxDutyEntries / 2
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	p := &Plan{
		Households: []Household{{Name: "世帯A"}},
		Spots:      []string{"地点1"},
		Unassigned: unassignedEntries(half),
	}
	for i := 0; i < half; i++ {
		p.Assignments = append(p.Assignments, Assignment{
			Date:      base.AddDate(0, 0, i).Format("2006-01-02"),
			Spot:      "地点1",
			Household: "世帯A",
		})
	}
	p.Normalize()
	if err := st.Save(p); err != nil {
		t.Fatalf("Save at exactly MaxDutyEntries must succeed: %v", err)
	}
	got, err := st.Load()
	if err != nil {
		t.Fatalf("a saved plan must always load back: %v", err)
	}
	if len(got.Assignments) != half || len(got.Unassigned) != half {
		t.Fatalf("round trip counts = %d assignments, %d unassigned; want %d each",
			len(got.Assignments), len(got.Unassigned), half)
	}
}

func TestStoreSaveRejectsRosterOverLimit(t *testing.T) {
	st := saveTarget(t)
	p := &Plan{}
	for i := 0; i < MaxHouseholds+1; i++ {
		p.Households = append(p.Households, Household{Name: fmt.Sprintf("世帯%d", i)})
	}
	p.Normalize()
	err := st.Save(p)
	if err == nil {
		t.Fatal("Save must refuse a roster over MaxHouseholds")
	}
	if !strings.Contains(err.Error(), fmt.Sprintf("%d件まで", MaxHouseholds)) {
		t.Fatalf("error = %q, want the household limit", err)
	}
	if _, statErr := os.Stat(st.Path); !os.IsNotExist(statErr) {
		t.Fatalf("a refused Save must not write the data file (stat err = %v)", statErr)
	}
}

func TestStoreSaveRejectsInvalidDutyTable(t *testing.T) {
	st := saveTarget(t)
	p := &Plan{
		Households: []Household{{Name: "世帯A"}},
		Spots:      []string{"地点1"},
		Assignments: []Assignment{
			{Date: "2026-04-01", Spot: "地点1", Household: "世帯A"},
			{Date: "2026-04-01", Spot: "地点1", Household: "世帯A"},
		},
	}
	p.Normalize()
	err := st.Save(p)
	if err == nil {
		t.Fatal("Save must refuse a duty table with a duplicated slot")
	}
	if !strings.Contains(err.Error(), "重複") {
		t.Fatalf("error = %q, want the duplicate slot error", err)
	}
	if _, statErr := os.Stat(st.Path); !os.IsNotExist(statErr) {
		t.Fatalf("a refused Save must not write the data file (stat err = %v)", statErr)
	}
}

func TestStoreSaveRejectionKeepsExistingFile(t *testing.T) {
	st := saveTarget(t)
	good := &Plan{Households: []Household{{Name: "山田"}}}
	good.Normalize()
	if err := st.Save(good); err != nil {
		t.Fatalf("seed Save: %v", err)
	}
	bad := &Plan{Unassigned: unassignedEntries(MaxDutyEntries + 1)}
	bad.Normalize()
	if err := st.Save(bad); err == nil {
		t.Fatal("Save must refuse the over-limit plan")
	}
	got, err := st.Load()
	if err != nil {
		t.Fatalf("the previously saved plan must still load after a refused Save: %v", err)
	}
	if len(got.Households) != 1 || got.Households[0].Name != "山田" {
		t.Fatalf("loaded households = %v, want the original roster", got.Households)
	}
}

func TestStoreSaveLoadRoundTrip(t *testing.T) {
	st := saveTarget(t)
	p := &Plan{
		Households: []Household{{Name: "山田"}, {Name: "佐藤"}},
		Spots:      []string{"校門", "横断歩道"},
		Settings:   Settings{Start: "2026-04-01", End: "2026-04-30"},
	}
	p.Normalize()
	assignments, unassigned, err := Generate(p)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	p.Assignments = assignments
	p.Unassigned = unassigned
	if err := st.Save(p); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := st.Load()
	if err != nil {
		t.Fatalf("Load after Save: %v", err)
	}
	if len(got.Households) != 2 || len(got.Spots) != 2 ||
		len(got.Assignments) != len(assignments) || len(got.Unassigned) != len(unassigned) {
		t.Fatalf("round trip mismatch: households %d, spots %d, assignments %d, unassigned %d",
			len(got.Households), len(got.Spots), len(got.Assignments), len(got.Unassigned))
	}
}

func TestGenerateRejectsTableOverLimit(t *testing.T) {
	p := &Plan{}
	for i := 0; i < MaxSpots; i++ {
		p.Spots = append(p.Spots, fmt.Sprintf("地点%d", i+1))
	}
	for i := 0; i < 10; i++ {
		p.Households = append(p.Households, Household{Name: fmt.Sprintf("世帯%d", i+1)})
	}
	// About eleven years of school days across MaxSpots spots is
	// roughly 271,000 entries, far beyond what Load accepts.
	p.Settings = Settings{Start: "2026-04-01", End: "2037-03-31"}
	p.Normalize()
	_, _, err := Generate(p)
	if err == nil {
		t.Fatal("Generate must refuse a duty table over MaxDutyEntries")
	}
	if !strings.Contains(err.Error(), fmt.Sprintf("%d件まで", MaxDutyEntries)) {
		t.Fatalf("error = %q, want the duty entry limit", err)
	}
}
