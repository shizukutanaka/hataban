package plan

import (
	"strings"
	"testing"
)

func repeatedHouseholdSpots(n int) []string {
	spots := make([]string, n)
	for i := range spots {
		spots[i] = "正門前"
	}
	return spots
}

func repeatedUnavailableDays(n int) []int {
	days := make([]int, n)
	for i := range days {
		days[i] = i % 7
	}
	return days
}

func TestValidateRejectsHouseholdCollectionsOverCountLimit(t *testing.T) {
	cases := []struct {
		name      string
		household Household
		wantErr   string
	}{
		{
			name:      "spots",
			household: Household{Name: "山田", Spots: repeatedHouseholdSpots(MaxSpots + 1)},
			wantErr:   "担当地点は100件までです",
		},
		{
			name:      "unavailable days",
			household: Household{Name: "山田", Unavailable: repeatedUnavailableDays(8)},
			wantErr:   "不可曜日は7件までです",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := samplePlan()
			p.Households[0] = tc.household
			err := ValidateRosterBounds(p.Households, p.Spots)
			if err == nil {
				t.Fatal("ValidateRosterBounds must reject a per-household collection over its count limit")
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %q, want %q", err, tc.wantErr)
			}
		})
	}
}

func TestValidateAcceptsHouseholdCollectionsAtCountLimit(t *testing.T) {
	p := samplePlan()
	p.Households[0].Spots = repeatedHouseholdSpots(MaxSpots)
	p.Households[0].Unavailable = repeatedUnavailableDays(7)
	if err := ValidateRosterBounds(p.Households, p.Spots); err != nil {
		t.Fatalf("ValidateRosterBounds must accept per-household collections at their count limits: %v", err)
	}
}

func TestStoreLoadRejectsHouseholdCollectionsOverCountLimit(t *testing.T) {
	cases := []struct {
		name      string
		household Household
		wantErr   string
	}{
		{
			name:      "spots",
			household: Household{Name: "山田", Spots: repeatedHouseholdSpots(MaxSpots + 1)},
			wantErr:   "担当地点は100件までです",
		},
		{
			name:      "unavailable days",
			household: Household{Name: "山田", Unavailable: repeatedUnavailableDays(8)},
			wantErr:   "不可曜日は7件までです",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := writeStorePlan(t, &Plan{
				Households: []Household{tc.household},
				Spots:      []string{"正門前"},
			})
			if _, err := st.Load(); err == nil {
				t.Fatal("Load must reject per-household collections over their count limits")
			} else if !strings.HasPrefix(err.Error(), "data file is corrupted: ") ||
				!strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %q, want corruption error containing %q", err, tc.wantErr)
			}
		})
	}
}
