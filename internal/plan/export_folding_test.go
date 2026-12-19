package plan

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"
)

func icsLogicalLines(t *testing.T, ics string) []string {
	t.Helper()
	physical := strings.Split(strings.TrimSuffix(ics, "\r\n"), "\r\n")
	var logical []string
	for _, line := range physical {
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			if len(logical) == 0 {
				t.Fatalf("continuation line %q has no preceding line", line)
			}
			logical[len(logical)-1] += line[1:]
			continue
		}
		logical = append(logical, line)
	}
	return logical
}

func TestExportICSFoldsLongContentLines(t *testing.T) {
	spot := "地,;\\" + strings.Repeat("地", MaxTextRunes-4)
	household := "世\n世\r\n世\r" + strings.Repeat("世", MaxTextRunes-7)
	p := &Plan{
		Spots: []string{spot},
		Assignments: []Assignment{
			{Date: "2026-04-01", Spot: spot, Household: household},
		},
	}
	ics := string(ExportICS(p, mustDate(t, "2026-04-01")))
	physical := strings.Split(strings.TrimSuffix(ics, "\r\n"), "\r\n")
	folded := false
	for _, line := range physical {
		if len(line) > 75 {
			t.Errorf("physical line is %d octets, want at most 75: %q", len(line), line)
		}
		if !utf8.ValidString(line) {
			t.Errorf("physical line is not valid UTF-8; a split landed inside a character: %q", line)
		}
		if strings.HasPrefix(line, " ") {
			folded = true
		}
	}
	if !folded {
		t.Fatal("a maximum-length summary must produce at least one continuation line")
	}

	wantSummary := "SUMMARY:" + escapeICS(fmt.Sprintf("%s: %s - %s", p.Settings.DutyLabel(), spot, household))
	logical := icsLogicalLines(t, ics)
	found := false
	for _, line := range logical {
		if line == wantSummary {
			found = true
		}
	}
	if !found {
		t.Errorf("unfolded ICS does not restore the complete escaped SUMMARY line\nwant: %q\nlogical lines: %q", wantSummary, logical)
	}
}

func TestExportICSKeepsShortLinesUnfolded(t *testing.T) {
	p := &Plan{
		Spots: []string{"正門前"},
		Assignments: []Assignment{
			{Date: "2026-04-01", Spot: "正門前", Household: "山田"},
		},
	}
	ics := string(ExportICS(p, mustDate(t, "2026-04-01")))
	for _, line := range strings.Split(strings.TrimSuffix(ics, "\r\n"), "\r\n") {
		if strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			t.Errorf("short output must not contain a folded continuation line: %q", line)
		}
	}
	want := "BEGIN:VCALENDAR\r\n" +
		"VERSION:2.0\r\n" +
		"PRODID:-//HataBan//hataban//JA\r\n" +
		"CALSCALE:GREGORIAN\r\n" +
		"BEGIN:VEVENT\r\n" +
		"UID:hataban-20260401-0@hataban.local\r\n" +
		"DTSTAMP:20260401T000000Z\r\n" +
		"DTSTART;VALUE=DATE:20260401\r\n" +
		"DTEND;VALUE=DATE:20260402\r\n" +
		"SUMMARY:旗当番: 正門前 - 山田\r\n" +
		"END:VEVENT\r\n" +
		"END:VCALENDAR\r\n"
	if ics != want {
		t.Errorf("short ICS output changed\nwant: %q\n got: %q", want, ics)
	}
}
