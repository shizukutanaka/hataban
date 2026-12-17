package plan

import (
	"strings"
	"testing"
	"time"
)

func repeatedDaysOff(n int) []string {
	days := make([]string, n)
	for i := range days {
		days[i] = "2026-04-10"
	}
	return days
}

func dismissalTimesForDays(n int) map[string]string {
	times := make(map[string]string, n)
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < n; i++ {
		times[base.AddDate(0, 0, i).Format("2006-01-02")] = "15:04"
	}
	return times
}

func TestValidateRejectsDaysOffOverCountLimit(t *testing.T) {
	p := samplePlan()
	p.Settings.DaysOff = repeatedDaysOff(MaxPeriodDays + 1)
	err := p.Validate()
	if err == nil {
		t.Fatal("Validate must reject days off over the count limit")
	}
	if !strings.Contains(err.Error(), "休業日は7320件までです") ||
		!strings.Contains(err.Error(), "7321件入力されています") {
		t.Fatalf("error = %q, want the days-off count and limit", err)
	}
}

func TestValidateRejectsDismissalTimesOverCountLimit(t *testing.T) {
	p := samplePlan()
	p.Settings.DismissalTimes = dismissalTimesForDays(MaxPeriodDays + 1)
	err := p.Validate()
	if err == nil {
		t.Fatal("Validate must reject dismissal times over the count limit")
	}
	if !strings.Contains(err.Error(), "下校時刻は7320件までです") ||
		!strings.Contains(err.Error(), "7321件入力されています") {
		t.Fatalf("error = %q, want the dismissal-time count and limit", err)
	}
}

func TestValidateAcceptsSettingsCollectionsAtCountLimit(t *testing.T) {
	p := samplePlan()
	p.Settings.DaysOff = repeatedDaysOff(MaxPeriodDays)
	p.Settings.DismissalTimes = dismissalTimesForDays(MaxPeriodDays)
	if err := p.Validate(); err != nil {
		t.Fatalf("Validate must accept both settings collections at the count limit: %v", err)
	}
}

func TestStoreLoadRejectsSettingsCollectionsOverCountLimit(t *testing.T) {
	cases := []struct {
		name     string
		settings Settings
		wantErr  string
	}{
		{
			name:     "days off",
			settings: Settings{DaysOff: repeatedDaysOff(MaxPeriodDays + 1)},
			wantErr:  "休業日は7320件までです",
		},
		{
			name:     "dismissal times",
			settings: Settings{DismissalTimes: dismissalTimesForDays(MaxPeriodDays + 1)},
			wantErr:  "下校時刻は7320件までです",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := writeStorePlan(t, &Plan{Settings: tc.settings})
			if _, err := st.Load(); err == nil {
				t.Fatal("Load must reject settings collections over the count limit")
			} else if !strings.HasPrefix(err.Error(), "data file is corrupted: ") ||
				!strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %q, want corruption error containing %q", err, tc.wantErr)
			}
		})
	}
}
