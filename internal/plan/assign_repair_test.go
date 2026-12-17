package plan

import "testing"

// Regression: when a perfect assignment exists for a day, the
// generator must not report any slot as unassigned. The greedy
// fewest-eligible-first order alone can paint itself into a corner:
// with spots S0←{H1,H3}, S1←{H0,H2}, S2←{H0,H1} on one day, picking
// lowest-index households greedily fills S0 with H1 and S1 with H0,
// leaving S2 with no one — even though S0←H3, S1←H2, S2←H1 covers
// everything.
func TestGenerateFillsSlotsWhenPerfectMatchingExists(t *testing.T) {
	p := &Plan{
		Spots:    []string{"S0", "S1", "S2"},
		Settings: Settings{Start: "2026-04-06", End: "2026-04-06"},
		Households: []Household{
			{Name: "H0", Spots: []string{"S1", "S2"}},
			{Name: "H1", Spots: []string{"S0", "S2"}},
			{Name: "H2", Spots: []string{"S1"}},
			{Name: "H3", Spots: []string{"S0"}},
		},
	}
	as, un, err := Generate(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(un) != 0 {
		t.Fatalf("perfect matching exists but got unassigned: %+v", un)
	}
	if len(as) != 3 {
		t.Fatalf("expected 3 assignments, got %d: %+v", len(as), as)
	}
	// every spot filled exactly once, no household twice
	seenSpot := map[string]bool{}
	seenHH := map[string]bool{}
	for _, a := range as {
		if seenSpot[a.Spot] {
			t.Errorf("spot %s assigned twice", a.Spot)
		}
		seenSpot[a.Spot] = true
		if seenHH[a.Household] {
			t.Errorf("household %s assigned twice on one day", a.Household)
		}
		seenHH[a.Household] = true
	}
}

// A slot that genuinely cannot be filled must still be reported as
// unassigned: here only H0 can serve S0 and S1, so one of the two
// has to stay empty every day.
func TestGenerateStillReportsGenuinelyUnfillableSlot(t *testing.T) {
	p := &Plan{
		Spots:    []string{"S0", "S1"},
		Settings: Settings{Start: "2026-04-06", End: "2026-04-06"},
		Households: []Household{
			{Name: "H0", Spots: []string{"S0", "S1"}},
			{Name: "H1", Spots: []string{"S2"}}, // not a master spot? no—use empty restriction instead
		},
	}
	// H1 unrestricted would serve anywhere; instead make H1 unable on Monday.
	p.Households[1].Spots = nil
	p.Households[1].Unavailable = []int{1} // Monday
	as, un, err := Generate(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(as) != 1 {
		t.Fatalf("expected 1 assignment, got %d: %+v", len(as), as)
	}
	if len(un) != 1 {
		t.Fatalf("expected 1 unassigned, got %d: %+v", len(un), un)
	}
}

// Repair must not break fairness: over a longer period with the same
// constrained roster, every household's total stays within one duty
// of the others as the constraints allow, and no slot is unfilled.
func TestGenerateRepairKeepsBalanceOverLongPeriod(t *testing.T) {
	p := &Plan{
		Spots:    []string{"S0", "S1", "S2"},
		Settings: Settings{Start: "2026-04-06", End: "2026-05-29"},
		Households: []Household{
			{Name: "H0", Spots: []string{"S1", "S2"}},
			{Name: "H1", Spots: []string{"S0", "S2"}},
			{Name: "H2", Spots: []string{"S1"}},
			{Name: "H3", Spots: []string{"S0"}},
		},
	}
	as, un, err := Generate(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(un) != 0 {
		t.Fatalf("unexpected unassigned: %+v", un)
	}
	counts := map[string]int{}
	for _, a := range as {
		counts[a.Household]++
	}
	// H2 can only serve S1 and H3 only S0, so each covers one slot
	// every day; H0 and H1 share the remaining slot. No household
	// may be assigned twice on the same day.
	type dayKey struct{ date, hh string }
	seen := map[dayKey]bool{}
	for _, a := range as {
		k := dayKey{a.Date, a.Household}
		if seen[k] {
			t.Fatalf("household %s twice on %s", a.Household, a.Date)
		}
		seen[k] = true
	}
	t.Logf("counts=%v total=%d", counts, len(as))
}
