package plan

import (
	"fmt"
	"strings"
)

// ParseImport parses a pasted roster: one household per line, with
// columns separated by tabs or commas, in the order
//
//	世帯名 [, 班] [, 担当地点] [, 不可曜日]
//
// 担当地点 is a list separated by 、・/ or spaces; 不可曜日 is written
// with single weekday characters, e.g. 月・水. Lines that cannot be read
// are reported in errs instead of being silently dropped. A 不可曜日
// column holding any character that is neither a weekday character nor
// a separator makes the line unreadable: the writer meant something by
// it, and quietly keeping only the recognised part (or none of it)
// would drop an unavailability the roster relies on — 月曜日, for
// example, must not be read as 月 and 日.
func ParseImport(text string) (households []Household, errs []string) {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	weekdayByRune := map[rune]int{
		'日': 0, '月': 1, '火': 2, '水': 3, '木': 4, '金': 5, '土': 6,
	}
	for i, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var fields []string
		if strings.Contains(line, "\t") {
			fields = strings.Split(line, "\t")
		} else {
			fields = strings.Split(line, ",")
		}
		for j := range fields {
			fields[j] = strings.TrimSpace(fields[j])
		}
		// Skip a header row if one was pasted along.
		if fields[0] == "世帯名" || fields[0] == "名前" || fields[0] == "氏名" {
			continue
		}
		if fields[0] == "" {
			errs = append(errs, fmt.Sprintf("%d行目: 世帯名が空です", i+1))
			continue
		}
		h := Household{Name: fields[0]}
		if len(fields) > 1 {
			h.Group = fields[1]
		}
		if len(fields) > 2 && fields[2] != "" {
			parts := strings.FieldsFunc(fields[2], func(r rune) bool {
				return r == '、' || r == '・' || r == '/' || r == '／' ||
					r == ' ' || r == '　' || r == ','
			})
			for _, part := range parts {
				if part = strings.TrimSpace(part); part != "" {
					h.Spots = append(h.Spots, part)
				}
			}
		}
		if len(fields) > 3 && fields[3] != "" {
			seen := map[int]bool{}
			readable := true
			for _, r := range fields[3] {
				if wd, ok := weekdayByRune[r]; ok {
					if !seen[wd] {
						h.Unavailable = append(h.Unavailable, wd)
						seen[wd] = true
					}
					continue
				}
				if r == '、' || r == '・' || r == ',' || r == '/' ||
					r == '／' || r == ' ' || r == '　' || r == '\t' {
					continue // separator, as in 担当地点
				}
				readable = false
				break
			}
			if !readable {
				errs = append(errs, fmt.Sprintf("%d行目: 不可曜日「%s」が読み取れません（月・火・水・木・金・土・日の1文字で書いてください）", i+1, fields[3]))
				continue
			}
		}
		households = append(households, h)
	}
	if households == nil {
		households = []Household{}
	}
	return households, errs
}
