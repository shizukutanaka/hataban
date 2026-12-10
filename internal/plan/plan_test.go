package plan

import (
	"bytes"
	"encoding/csv"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func mustDate(t *testing.T, s string) time.Time {
	t.Helper()
	d, err := ParseDate(s)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// SchoolDays for April 2026: 22 weekdays minus 昭和の日 (4/29) = 21.
func TestSchoolDaysApril2026(t *testing.T) {
	days, err := SchoolDays(Settings{Start: "2026-04-01", End: "2026-04-30"})
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != 21 {
		t.Fatalf("school days = %d, want 21", len(days))
	}
	for _, d := range days {
		if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
			t.Errorf("%s is a weekend", dateKey(d))
		}
		if dateKey(d) == "2026-04-29" {
			t.Error("2026-04-29 (昭和の日) must not be a school day")
		}
	}
	// An extra day off removes exactly that day.
	days2, err := SchoolDays(Settings{
		Start: "2026-04-01", End: "2026-04-30",
		DaysOff: []string{"2026-04-10"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(days2) != 20 {
		t.Fatalf("school days with a day off = %d, want 20", len(days2))
	}
}

func samplePlan() *Plan {
	names := []string{"山田", "佐藤", "鈴木", "高橋", "田中", "伊藤", "渡辺", "山本", "中村", "小林"}
	p := &Plan{Spots: []string{"正門前", "郵便局前"}}
	for _, n := range names {
		p.Households = append(p.Households, Household{Name: n, Group: "1班"})
	}
	p.Settings = Settings{Start: "2026-04-01", End: "2026-04-30"}
	return p
}

// With 10 households, 2 spots and 21 school days there are 42 slots:
// the counts must be 4 or 5 per household (difference at most 1),
// and no household may appear twice on the same day.
func TestGenerateFairAndNoSameDayDuplicate(t *testing.T) {
	p := samplePlan()
	assignments, unassigned, err := Generate(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(unassigned) != 0 {
		t.Fatalf("unassigned = %v, want none", unassigned)
	}
	if len(assignments) != 42 {
		t.Fatalf("assignments = %d, want 42", len(assignments))
	}
	p.Assignments = assignments
	min, max := 1<<30, 0
	for _, c := range p.Counts() {
		if c.Count < min {
			min = c.Count
		}
		if c.Count > max {
			max = c.Count
		}
	}
	if max-min > 1 {
		t.Errorf("count spread = %d..%d, want difference at most 1", min, max)
	}
	byDay := map[string]map[string]bool{}
	for _, a := range assignments {
		if byDay[a.Date] == nil {
			byDay[a.Date] = map[string]bool{}
		}
		if byDay[a.Date][a.Household] {
			t.Errorf("%s assigned twice on %s", a.Household, a.Date)
		}
		byDay[a.Date][a.Household] = true
	}
}

// Constraints: a household that cannot serve a spot never gets it, a
// household never serves on its unavailable weekday, and a slot with
// too few eligible households is reported with a reason.
func TestGenerateConstraints(t *testing.T) {
	p := &Plan{
		Spots: []string{"正門前", "郵便局前"},
		Households: []Household{
			{Name: "A", Spots: []string{"正門前"}},
			{Name: "B", Spots: []string{"郵便局前"}, Unavailable: []int{int(time.Monday)}},
			{Name: "C"}, // any spot, any weekday
		},
		// 2026-04-06 is a Monday; one week Mon–Fri.
		Settings: Settings{Start: "2026-04-06", End: "2026-04-10"},
	}
	assignments, _, err := Generate(p)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range assignments {
		day := mustDate(t, a.Date)
		switch a.Household {
		case "A":
			if a.Spot != "正門前" {
				t.Errorf("A assigned to %s, can only serve 正門前", a.Spot)
			}
		case "B":
			if a.Spot != "郵便局前" {
				t.Errorf("B assigned to %s, can only serve 郵便局前", a.Spot)
			}
			if day.Weekday() == time.Monday {
				t.Errorf("B assigned on Monday %s despite being unavailable", a.Date)
			}
		}
	}
}

// A spot nobody can serve must surface as Unassigned with a reason,
// not disappear.
func TestGenerateUnassignedReason(t *testing.T) {
	p := &Plan{
		Spots: []string{"正門前", "誰も行けない地点"},
		Households: []Household{
			{Name: "A", Spots: []string{"正門前"}},
			{Name: "B", Spots: []string{"正門前"}},
		},
		Settings: Settings{Start: "2026-04-06", End: "2026-04-06"},
	}
	_, unassigned, err := Generate(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(unassigned) != 1 {
		t.Fatalf("unassigned = %v, want exactly 1", unassigned)
	}
	if unassigned[0].Spot != "誰も行けない地点" || unassigned[0].Reason == "" {
		t.Errorf("unassigned = %+v, want the impossible spot with a reason", unassigned[0])
	}
}

// When every capable household is unavailable that weekday, the
// reason must say so.
func TestGenerateUnassignedWeekdayReason(t *testing.T) {
	p := &Plan{
		Spots: []string{"正門前"},
		Households: []Household{
			{Name: "A", Unavailable: []int{int(time.Monday)}},
		},
		Settings: Settings{Start: "2026-04-06", End: "2026-04-06"}, // a Monday
	}
	_, unassigned, err := Generate(p)
	if err != nil {
		t.Fatal(err)
	}
	if len(unassigned) != 1 || !strings.Contains(unassigned[0].Reason, "月曜不可") {
		t.Errorf("unassigned = %v, want one entry citing Monday unavailability", unassigned)
	}
}

func TestExportCSV(t *testing.T) {
	p := samplePlan()
	assignments, unassigned, err := Generate(p)
	if err != nil {
		t.Fatal(err)
	}
	p.Assignments, p.Unassigned = assignments, unassigned
	csv := string(ExportCSV(p))
	if !strings.HasPrefix(csv, "\ufeff日付,曜日,地点,担当世帯") {
		t.Errorf("CSV header wrong: %.40q", csv)
	}
	lines := strings.Split(strings.TrimRight(csv, "\r\n"), "\n")
	if len(lines) != 43 { // header + 42 slots
		t.Fatalf("CSV lines = %d, want 43", len(lines))
	}
	// First school day is Wednesday 2026-04-01.
	if !strings.Contains(lines[1], "2026-04-01,水,正門前,") {
		t.Errorf("first CSV row = %q", lines[1])
	}
}

func TestExportCSVPreservesEmbeddedLineBreakBytes(t *testing.T) {
	p := &Plan{
		Spots:    []string{"CR\r地点", "LF\n地点", "CRLF\r\n地点"},
		Settings: Settings{Start: "2026-04-01", End: "2026-04-01"},
		Assignments: []Assignment{
			{Date: "2026-04-01", Spot: "CR\r地点", Household: "CR\r世帯"},
			{Date: "2026-04-01", Spot: "LF\n地点", Household: "LF\n世帯"},
			{Date: "2026-04-01", Spot: "CRLF\r\n地点", Household: "CRLF\r\n世帯"},
		},
	}
	want := "\ufeff日付,曜日,地点,担当世帯\r\n" +
		"2026-04-01,水,\"CR\r地点\",\"CR\r世帯\"\r\n" +
		"2026-04-01,水,\"LF\n地点\",\"LF\n世帯\"\r\n" +
		"2026-04-01,水,\"CRLF\r\n地点\",\"CRLF\r\n世帯\"\r\n"
	if got := string(ExportCSV(p)); got != want {
		t.Errorf("CSV output mismatch\nwant: %q\ngot:  %q", want, got)
	}
}

func TestExportCSVNoFormulaInjection(t *testing.T) {
	p := &Plan{
		Spots:      []string{"=2+2", "正門前"},
		Households: []Household{{Name: "@SUM(1,2)"}, {Name: " =2+2"}, {Name: " 田中"}},
		Settings:   Settings{Start: "2026-04-01", End: "2026-04-01"},
		Assignments: []Assignment{
			{Date: "2026-04-01", Spot: "=2+2", Household: "@SUM(1,2)"},
			{Date: "2026-04-01", Spot: "正門前", Household: " =2+2"},
			{Date: "2026-04-01", Spot: "正門前", Household: " 田中"},
		},
	}
	csv := string(ExportCSV(p))
	for _, bad := range []string{",=2+2", ",@SUM(1,2)", ", =2+2"} {
		if strings.Contains(csv, bad) {
			t.Errorf("CSV contains unneutralized formula-like cell %q: %q", bad, csv)
		}
	}
	for _, want := range []string{"'=2+2", "'@SUM(1,2)", "' =2+2", "正門前", " 田中"} {
		if !strings.Contains(csv, want) {
			t.Errorf("CSV missing %q: %q", want, csv)
		}
	}
}

func TestExportCSVNeutralizesLineBreakAndFullWidthFormulaPrefixes(t *testing.T) {
	dangerous := []string{"\n=1+2", "\r\n=1+2", "＝1+2", "＋1+2", "－1+2", "＠SUM(1,2)"}
	p := &Plan{
		Spots:    append([]string{}, dangerous...),
		Settings: Settings{Start: "2026-04-01", End: "2026-04-01"},
	}
	for i, spot := range dangerous {
		p.Assignments = append(p.Assignments, Assignment{
			Date:      "2026-04-01",
			Spot:      spot,
			Household: dangerous[(i+1)%len(dangerous)],
		})
	}
	raw := bytes.TrimPrefix(ExportCSV(p), []byte{0xEF, 0xBB, 0xBF})
	rows, err := csv.NewReader(bytes.NewReader(raw)).ReadAll()
	if err != nil {
		t.Fatalf("exported CSV cannot be parsed: %v", err)
	}
	if len(rows) != len(p.Assignments)+1 {
		t.Fatalf("CSV rows = %d, want %d", len(rows), len(p.Assignments)+1)
	}
	for i, a := range p.Assignments {
		row := rows[i+1]
		if len(row) != 4 {
			t.Fatalf("CSV row %d has %d fields, want 4: %#v", i+2, len(row), row)
		}
		if !strings.HasPrefix(row[2], "'") {
			t.Errorf("CSV spot cell %d = %q, want an apostrophe-neutralized cell for %q", i+2, row[2], a.Spot)
		}
		if !strings.HasPrefix(row[3], "'") {
			t.Errorf("CSV household cell %d = %q, want an apostrophe-neutralized cell for %q", i+2, row[3], a.Household)
		}
	}
}

func TestExportICS(t *testing.T) {
	p := samplePlan()
	assignments, _, err := Generate(p)
	if err != nil {
		t.Fatal(err)
	}
	p.Assignments = assignments
	ics := string(ExportICS(p, mustDate(t, "2026-04-01")))
	if !strings.Contains(ics, "BEGIN:VCALENDAR") || !strings.Contains(ics, "END:VCALENDAR") {
		t.Error("ICS envelope missing")
	}
	if n := strings.Count(ics, "BEGIN:VEVENT"); n != 42 {
		t.Errorf("VEVENT count = %d, want 42", n)
	}
	if !strings.Contains(ics, "DTSTART;VALUE=DATE:20260401") {
		t.Error("ICS lacks the first school day event")
	}
	if !strings.Contains(ics, "SUMMARY:旗当番: 正門前 - ") {
		t.Error("ICS summary format wrong")
	}
}

func TestExportICSNoCRInjection(t *testing.T) {
	p := &Plan{
		Spots: []string{"正門前\rX-Spot: injected"},
		Assignments: []Assignment{
			{Date: "2026-04-01", Spot: "正門前\rX-Spot: injected", Household: "田中\r\nX-Injected: evil"},
			{Date: "2026-04-02", Spot: "正門前\rX-Spot: injected", Household: "佐藤\r単独"},
		},
	}
	ics := string(ExportICS(p, mustDate(t, "2026-04-01")))
	// Every CR in the output must be part of a CRLF line ending:
	// a bare CR inside a content line would let a name split the
	// SUMMARY line and inject a new property line.
	for i := 0; i < len(ics); i++ {
		if ics[i] == '\r' && (i+1 >= len(ics) || ics[i+1] != '\n') {
			t.Fatalf("bare CR at offset %d in ICS output: %q", i, ics)
		}
	}
	for _, line := range strings.Split(ics, "\r\n") {
		if strings.HasPrefix(line, "X-Injected:") || strings.HasPrefix(line, "X-Spot:") {
			t.Errorf("injected line present as its own line: %q", line)
		}
	}
	if !strings.Contains(ics, "X-Injected: evil") {
		t.Error("escaped summary content missing: injected text should survive as escaped text, not vanish")
	}
}

func TestStoreRoundTrip(t *testing.T) {
	st := &Store{Path: filepath.Join(t.TempDir(), "hataban.json")}
	p := samplePlan()
	assignments, unassigned, err := Generate(p)
	if err != nil {
		t.Fatal(err)
	}
	p.Assignments, p.Unassigned = assignments, unassigned
	if err := st.Save(p); err != nil {
		t.Fatal(err)
	}
	got, err := st.Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Households) != 10 || len(got.Spots) != 2 || len(got.Assignments) != 42 {
		t.Errorf("round trip mismatch: households=%d spots=%d assignments=%d",
			len(got.Households), len(got.Spots), len(got.Assignments))
	}
	if got.Settings.Start != "2026-04-01" || got.Households[0].Name != "山田" {
		t.Errorf("round trip content mismatch: %+v", got.Settings)
	}
	// A missing file loads as an empty plan.
	empty, err := (&Store{Path: filepath.Join(t.TempDir(), "none.json")}).Load()
	if err != nil || len(empty.Households) != 0 {
		t.Errorf("missing file: got %+v, err %v", empty, err)
	}
}

func TestParseImport(t *testing.T) {
	text := "世帯名,班,担当地点,不可曜日\n" +
		"山田,1班,正門前・郵便局前,月・水\n" +
		"佐藤\t2班\t正門前\t\n" +
		"鈴木,1班,,\n"
	households, errs := ParseImport(text)
	if len(errs) != 0 {
		t.Fatalf("errs = %v", errs)
	}
	if len(households) != 3 {
		t.Fatalf("households = %d, want 3", len(households))
	}
	y := households[0]
	if y.Group != "1班" || len(y.Spots) != 2 || len(y.Unavailable) != 2 ||
		y.Unavailable[0] != int(time.Monday) || y.Unavailable[1] != int(time.Wednesday) {
		t.Errorf("parsed 山田 = %+v", y)
	}
	if len(households[1].Spots) != 1 || households[1].Spots[0] != "正門前" {
		t.Errorf("parsed 佐藤 = %+v", households[1])
	}
	// A line without a name is an error, not silently skipped.
	_, errs = ParseImport(",1班,,\n")
	if len(errs) != 1 {
		t.Errorf("errs = %v, want 1 for the nameless line", errs)
	}
}

func TestParseImportUnreadableWeekdayColumn(t *testing.T) {
	// A 不可曜日 column with a character that is neither a weekday
	// character nor a separator cannot be read as written: the line is
	// reported and not imported, like a line without a name.
	for _, col := range []string{"abc", "Mon", "月x", "月曜日", "月・曜"} {
		households, errs := ParseImport("高橋,1班,正門前," + col + "\n")
		if len(households) != 0 {
			t.Errorf("column %q: households = %d, want 0", col, len(households))
		}
		if len(errs) != 1 || !strings.Contains(errs[0], "不可曜日") {
			t.Errorf("column %q: errs = %v, want 1 weekday error", col, errs)
		}
	}
	// Readable columns keep working: separators or none, spaces around.
	for _, col := range []string{"月・水", "月水", "月、水", " 月 "} {
		households, errs := ParseImport("高橋,1班,正門前," + col + "\n")
		if len(errs) != 0 || len(households) != 1 {
			t.Errorf("column %q: households = %d, errs = %v", col, len(households), errs)
			continue
		}
		if len(households[0].Unavailable) == 0 {
			t.Errorf("column %q: no unavailable weekdays parsed", col)
		}
	}
	// The error names its line, and readable lines around it still import.
	households, errs := ParseImport("山田,1班,正門前,月\n高橋,1班,正門前,abc\n")
	if len(households) != 1 || households[0].Name != "山田" {
		t.Errorf("households = %+v, want only 山田", households)
	}
	if len(errs) != 1 || !strings.HasPrefix(errs[0], "2行目") {
		t.Errorf("errs = %v, want one error for line 2", errs)
	}
}

func TestParseImportCRLineEndings(t *testing.T) {
	households, errs := ParseImport("山田,1班,正門前,月\r佐藤,2班,郵便局前,火\r")
	if len(errs) != 0 {
		t.Fatalf("errs = %v", errs)
	}
	if len(households) != 2 || households[0].Name != "山田" || households[1].Name != "佐藤" {
		t.Errorf("households = %+v, want 山田 and 佐藤", households)
	}
}

// Reassign must honour the same constraints as the generator.
func TestReassignValidation(t *testing.T) {
	p := &Plan{
		Spots: []string{"正門前", "郵便局前"},
		Households: []Household{
			{Name: "A", Spots: []string{"正門前"}},
			{Name: "B", Unavailable: []int{int(time.Monday)}},
			{Name: "C"},
		},
		Settings: Settings{Start: "2026-04-06", End: "2026-04-10"},
	}
	assignments, _, err := Generate(p)
	if err != nil {
		t.Fatal(err)
	}
	p.Assignments = assignments
	// 2026-04-06 is a Monday: B is unavailable that day.
	if err := p.Reassign("2026-04-06", "正門前", "B"); err == nil {
		t.Error("reassigning Monday duty to B (Monday-unavailable) must fail")
	}
	// A can only serve 正門前.
	if err := p.Reassign("2026-04-07", "郵便局前", "A"); err == nil {
		t.Error("reassigning 郵便局前 to A (cannot serve it) must fail")
	}
	// A valid change goes through.
	if err := p.Reassign("2026-04-07", "郵便局前", "C"); err != nil {
		t.Errorf("valid reassign failed: %v", err)
	}
}

// A single malformed period date must be rejected even when the
// other end is empty or valid: validation must not require both
// dates to be set before it looks at either one.
func TestValidateRejectsSingleMalformedPeriodDate(t *testing.T) {
	for _, tc := range []struct {
		name  string
		start string
		end   string
	}{
		{"bad start only", "not-a-date", ""},
		{"bad start with valid end", "2026-13-40", "2026-04-30"},
		{"impossible start", "2026-02-30", ""},
		{"bad end only", "", "not-a-date"},
		{"bad end with valid start", "2026-04-01", "2026-13-40"},
		{"impossible end", "", "2026-02-30"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := samplePlan()
			p.Settings.Start = tc.start
			p.Settings.End = tc.end
			if err := p.Validate(); err == nil {
				t.Errorf("start=%q end=%q must be rejected", tc.start, tc.end)
			}
		})
	}
}

// An unset end of the period is allowed on its own: the
// not-configured error is the job of SchoolDays/Generate.
func TestValidateAllowsPartiallyUnsetPeriod(t *testing.T) {
	for _, tc := range []struct {
		name  string
		start string
		end   string
	}{
		{"both empty", "", ""},
		{"start only", "2026-04-01", ""},
		{"end only", "", "2026-04-30"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := samplePlan()
			p.Settings.Start = tc.start
			p.Settings.End = tc.end
			if err := p.Validate(); err != nil {
				t.Errorf("start=%q end=%q must pass, got %v", tc.start, tc.end, err)
			}
		})
	}
}

// The period is bounded: SchoolDays enumerates it day by day on
// every screen load, so an end date in year 9999 (a valid date,
// accepted by the format check alone) would make every screen
// rebuild millions of days first. Twenty years is the generous cap.
func TestValidateRejectsOverlongPeriod(t *testing.T) {
	start := mustDate(t, "2026-04-01")
	for _, tc := range []struct {
		name  string
		start string
		end   string
	}{
		{"full calendar range", "0001-01-01", "9999-12-31"},
		{"one day over the cap", "2026-04-01", start.AddDate(0, 0, MaxPeriodDays).Format(dateLayout)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := samplePlan()
			p.Settings.Start = tc.start
			p.Settings.End = tc.end
			err := p.Validate()
			if err == nil {
				t.Fatalf("start=%q end=%q must be rejected as an overlong period", tc.start, tc.end)
			}
			if !strings.Contains(err.Error(), "期間は") {
				t.Fatalf("error = %q, want period-length error", err)
			}
		})
	}
}

func TestValidateAcceptsPeriodAtCap(t *testing.T) {
	start := mustDate(t, "2026-04-01")
	for _, tc := range []struct {
		name string
		end  string
	}{
		{"exactly at the cap", start.AddDate(0, 0, MaxPeriodDays-1).Format(dateLayout)},
		{"six school years", "2032-03-31"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := samplePlan()
			p.Settings.Start = "2026-04-01"
			p.Settings.End = tc.end
			if err := p.Validate(); err != nil {
				t.Errorf("end=%q must pass, got %v", tc.end, err)
			}
		})
	}
}

func TestValidateRejectsEquivalentHouseholdNames(t *testing.T) {
	cases := []struct {
		name string
		a    string
		b    string
	}{
		{name: "halfwidth and fullwidth inner space", a: "山田 花子", b: "山田　花子"},
		{name: "single and repeated whitespace", a: "山田 花子", b: "山田  花子"},
		{name: "whitespace present and omitted", a: "山田花子", b: "山田 花子"},
		{name: "halfwidth and fullwidth ASCII", a: "田中 A-1", b: "田中 Ａ-１"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := &Plan{Households: []Household{{Name: tc.a}, {Name: tc.b}}}
			if err := p.Validate(); err == nil {
				t.Fatalf("equivalent household names %q and %q must be rejected as duplicates", tc.a, tc.b)
			} else if !strings.Contains(err.Error(), "重複") {
				t.Fatalf("error = %q, want duplicate-name error", err)
			}
		})
	}
}
