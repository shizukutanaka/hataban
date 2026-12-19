package plan

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

func RejectNullJSON(raw []byte) error {
	return rejectNullJSON(raw, false)
}

func rejectStoredNullJSON(raw []byte) error {
	return rejectNullJSON(raw, true)
}

func rejectNullJSON(raw []byte, allowEmptyCollections bool) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return err
	}
	return rejectNullAt(v, "$", allowEmptyCollections, 0)
}

const maxNullScanDepth = 64

func rejectNullAt(v any, path string, allowEmptyCollections bool, depth int) error {
	if depth > maxNullScanDepth {
		return fmt.Errorf("JSON の入れ子は%d段までです（%s）", maxNullScanDepth, path)
	}
	if v == nil {
		if allowEmptyCollections && nullCollectionPath(path) {
			return nil
		}
		return fmt.Errorf("JSON の null は受理できません（%s）", path)
	}
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if err := rejectNullAt(x[k], path+"."+k, allowEmptyCollections, depth+1); err != nil {
				return err
			}
		}
	case []any:
		for i, elem := range x {
			if err := rejectNullAt(elem, fmt.Sprintf("%s[%d]", path, i), allowEmptyCollections, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

func nullCollectionPath(path string) bool {
	field := path
	if i := strings.LastIndexByte(path, '.'); i >= 0 {
		field = path[i+1:]
	}
	switch field {
	case "households", "spots", "days_off", "dismissal_times", "assignments", "unassigned", "unavailable":
		return true
	}
	return false
}
