package plan

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func roundTripBoundaryPlan() *Plan {
	spots := []string{
		"正門前",
		"北門|A",
		"歩道橋,東側",
		"改行\n地点",
		"タブ\t地点",
		"引用\"地点",
		"絵文字🚸地点",
		"=数式地点",
	}
	p := &Plan{
		Spots: spots,
		Settings: Settings{
			Start:   "2026-04-01",
			End:     "2026-04-10",
			Purpose: PurposePickup,
			DismissalTimes: map[string]string{
				"2026-04-01": "14:40",
				"2026-04-03": "15:30",
				"2026-04-08": "12:10",
			},
		},
	}
	for i := 0; i < 80; i++ {
		name := fmt.Sprintf("世帯%02d", i)
		switch i {
		case 0:
			name = "田中,花子"
		case 1:
			name = "引用\"世帯"
		case 2:
			name = "絵文字🚸世帯"
		case 3:
			name = "=数式世帯"
		case 4:
			name = " 前後空白世帯 "
		}
		p.Households = append(p.Households, Household{
			Name:        name,
			Group:       fmt.Sprintf("%d班", i%5+1),
			Spots:       []string{},
			Unavailable: []int{},
		})
	}
	// Seven school days in this period x eight spots; use distinct households each day.
	dates := []string{"2026-04-01", "2026-04-02", "2026-04-03", "2026-04-06", "2026-04-07", "2026-04-08", "2026-04-09"}
	for di, date := range dates {
		for si, spot := range spots {
			p.Assignments = append(p.Assignments, Assignment{
				Date:      date,
				Spot:      spot,
				Household: p.Households[(di*len(spots)+si)%len(p.Households)].Name,
			})
		}
	}
	p.Unassigned = []Unassigned{{Date: "2026-04-10", Spot: spots[1], Reason: "probe: intentionally unfilled"}}
	p.Normalize()
	return p
}

func TestStoreAndCSVRoundTripBoundaryData(t *testing.T) {
	p := roundTripBoundaryPlan()
	st := &Store{Path: filepath.Join(t.TempDir(), "hataban.json")}
	if err := st.Save(p); err != nil {
		t.Fatal(err)
	}
	loaded, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p, loaded) {
		t.Fatalf("store round trip mismatch\nwant: %#v\ngot:  %#v", p, loaded)
	}
	t.Logf("store roundtrip exact: households=%d spots=%d assignments=%d unassigned=%d times=%d",
		len(loaded.Households), len(loaded.Spots), len(loaded.Assignments), len(loaded.Unassigned), len(loaded.Settings.DismissalTimes))

	raw := ExportCSV(loaded)
	raw = bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	rows, err := csv.NewReader(bytes.NewReader(raw)).ReadAll()
	if err != nil {
		t.Fatalf("exported CSV cannot be parsed back as CSV: %v", err)
	}
	wantRows := len(loaded.Assignments) + len(loaded.Unassigned) + 1
	if len(rows) != wantRows {
		t.Fatalf("CSV logical rows = %d, want %d", len(rows), wantRows)
	}
	type key struct{ date, spot string }
	csvSlots := map[key][]string{}
	for i, row := range rows[1:] {
		if len(row) != 5 {
			t.Fatalf("CSV row %d has %d fields, want 5: %#v", i+2, len(row), row)
		}
		csvSlots[key{row[0], row[2]}] = row
	}
	missing := 0
	mismatched := 0
	for _, a := range loaded.Assignments {
		row, ok := csvSlots[key{a.Date, neutralizeCSVCell(a.Spot)}]
		if !ok {
			missing++
			continue
		}
		if row[3] != neutralizeCSVCell(a.Household) || row[4] != loaded.Settings.DismissalTime(a.Date) {
			mismatched++
		}
	}
	for _, u := range loaded.Unassigned {
		row, ok := csvSlots[key{u.Date, neutralizeCSVCell(u.Spot)}]
		if !ok {
			missing++
			continue
		}
		if row[3] != "" || row[4] != loaded.Settings.DismissalTime(u.Date) {
			mismatched++
		}
	}
	t.Logf("csv parse roundtrip: rows=%d slots=%d missing=%d mismatched=%d", len(rows), len(csvSlots), missing, mismatched)
	if missing != 0 || mismatched != 0 {
		t.Fatalf("CSV slot fidelity failure: missing=%d mismatched=%d", missing, mismatched)
	}
	if !strings.Contains(string(raw), "'=数式地点") || !strings.Contains(string(raw), "'=数式世帯") {
		t.Fatalf("expected formula-like boundary values to be neutralized in CSV")
	}
}
