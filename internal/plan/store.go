package plan

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Store is the on-disk plan: a single JSON file in the user's own
// data folder. The roster it holds never leaves the machine.
type Store struct {
	Path string // full path of the JSON data file
}

type fileFormat struct {
	Version int   `json:"version"`
	Plan    *Plan `json:"plan"`
}

// DataDir returns HataBan's data directory, honouring
// HATABAN_DATA_DIR, then the platform convention via
// os.UserConfigDir (%APPDATA%\HataBan on Windows,
// ~/Library/Application Support/HataBan on macOS,
// $XDG_CONFIG_HOME/HataBan or ~/.config/HataBan elsewhere).
func DataDir() (string, error) {
	if d := os.Getenv("HATABAN_DATA_DIR"); d != "" {
		return d, nil
	}
	base, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(base, "HataBan"), nil
}

// OpenStore resolves the store location and ensures it exists.
func OpenStore() (*Store, error) {
	dir, err := DataDir()
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	return &Store{Path: filepath.Join(dir, "hataban.json")}, nil
}

// Load reads the plan. A missing file is an empty plan, not an error.
func (s *Store) Load() (*Plan, error) {
	raw, err := os.ReadFile(s.Path)
	if errors.Is(err, fs.ErrNotExist) {
		p := &Plan{}
		p.Normalize()
		return p, nil
	}
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return nil, errors.New("data file is corrupted: file is empty")
	}
	var f *fileFormat
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, fmt.Errorf("data file is corrupted: %w", err)
	}
	if err := rejectStoredNullJSON(raw); err != nil {
		return nil, fmt.Errorf("data file is corrupted: %w", err)
	}
	if f == nil || f.Plan == nil {
		return nil, errors.New("data file is corrupted: plan is missing")
	}
	if entries := len(f.Plan.Assignments) + len(f.Plan.Unassigned); entries > MaxDutyEntries {
		return nil, fmt.Errorf("data file is corrupted: 当番表のエントリは%d件までです（%d件入力されています）", MaxDutyEntries, entries)
	}
	// A file written by a newer HataBan may carry plan fields this
	// version does not know. Loading it anyway and re-saving would
	// silently drop them and rewrite the file as version 1, so refuse
	// versions newer than the one Save writes. Version 0 means the
	// field is absent (a file from before versioning) and is accepted.
	if f.Version < 0 || f.Version > 1 {
		return nil, fmt.Errorf("data file is corrupted: unsupported format version %d (this HataBan understands version 1)", f.Version)
	}
	f.Plan.Normalize()
	if err := ValidateRosterBounds(f.Plan.Households, f.Plan.Spots); err != nil {
		return nil, fmt.Errorf("data file is corrupted: %w", err)
	}
	if err := f.Plan.Validate(); err != nil {
		return nil, fmt.Errorf("data file is corrupted: %w", err)
	}
	if err := validateDutyTable(f.Plan); err != nil {
		return nil, fmt.Errorf("data file is corrupted: %w", err)
	}
	return f.Plan, nil
}

// MaxReasonRunes bounds unassigned-slot reasons. The longest reason
// Generate produces embeds a spot name in
// "地点「%s」を担当できる世帯が登録されていません"; spot names are already
// capped at MaxTextRunes and the fixed text around one is 22 runes, so
// valid generated reasons never exceed this derived limit.
const MaxReasonRunes = MaxTextRunes + 22

func validateDutyTable(p *Plan) error {
	type slot struct {
		date string
		spot string
	}
	type householdDay struct {
		date      string
		household string
	}
	seen := map[slot]bool{}
	assignedSpots := map[householdDay]string{}
	for i, a := range p.Assignments {
		if _, err := ParseDate(a.Date); err != nil {
			return fmt.Errorf("割り当て %d 件目の日付 %q の形式が不正です", i+1, a.Date)
		}
		if strings.TrimSpace(a.Spot) == "" {
			return fmt.Errorf("割り当て %d 件目の地点が空です", i+1)
		}
		if n := utf8.RuneCountInString(a.Spot); n > MaxTextRunes {
			return fmt.Errorf("割り当て %d 件目の地点は%d文字までです（%d文字）", i+1, MaxTextRunes, n)
		}
		if strings.TrimSpace(a.Household) == "" {
			return fmt.Errorf("割り当て %d 件目の世帯が空です", i+1)
		}
		if n := utf8.RuneCountInString(a.Household); n > MaxTextRunes {
			return fmt.Errorf("割り当て %d 件目の世帯は%d文字までです（%d文字）", i+1, MaxTextRunes, n)
		}
		key := slot{date: a.Date, spot: strings.TrimSpace(a.Spot)}
		if seen[key] {
			return fmt.Errorf("日付 %q・地点 %q の枠が重複しています", a.Date, a.Spot)
		}
		seen[key] = true
		dayKey := householdDay{date: a.Date, household: strings.TrimSpace(a.Household)}
		if firstSpot, ok := assignedSpots[dayKey]; ok {
			return fmt.Errorf("世帯 %q が %q に地点 %q と %q の両方へ割り当てられています（同日の担当は1地点までです）", a.Household, a.Date, firstSpot, a.Spot)
		}
		assignedSpots[dayKey] = a.Spot
	}
	for i, u := range p.Unassigned {
		if _, err := ParseDate(u.Date); err != nil {
			return fmt.Errorf("未割り当て %d 件目の日付 %q の形式が不正です", i+1, u.Date)
		}
		if strings.TrimSpace(u.Spot) == "" {
			return fmt.Errorf("未割り当て %d 件目の地点が空です", i+1)
		}
		if n := utf8.RuneCountInString(u.Spot); n > MaxTextRunes {
			return fmt.Errorf("未割り当て %d 件目の地点は%d文字までです（%d文字）", i+1, MaxTextRunes, n)
		}
		if n := utf8.RuneCountInString(u.Reason); n > MaxReasonRunes {
			return fmt.Errorf("未割り当て %d 件目の理由は%d文字までです（%d文字）", i+1, MaxReasonRunes, n)
		}
		key := slot{date: u.Date, spot: strings.TrimSpace(u.Spot)}
		if seen[key] {
			return fmt.Errorf("日付 %q・地点 %q の枠が重複しています", u.Date, u.Spot)
		}
		seen[key] = true
	}
	return nil
}

// validateWritable applies every plan-level rule Load enforces, in
// the same order, so Save can never write a file Load would refuse.
// The messages match the ones the load side and the HTTP handlers
// already show, without the "data file is corrupted" prefix: on the
// save side nothing is corrupted yet, the plan simply may not be
// stored as it stands.
func validateWritable(p *Plan) error {
	if p == nil {
		return errors.New("保存する当番表がありません")
	}
	if entries := len(p.Assignments) + len(p.Unassigned); entries > MaxDutyEntries {
		return fmt.Errorf("当番表のエントリは%d件までです（%d件入力されています）", MaxDutyEntries, entries)
	}
	if err := ValidateRosterBounds(p.Households, p.Spots); err != nil {
		return err
	}
	if err := p.Validate(); err != nil {
		return err
	}
	return validateDutyTable(p)
}

// Save writes the plan atomically (temp file + rename), so a crash or
// a power cut mid-write can never truncate the roster or the table.
// A plan Load would reject is refused before anything is written, so
// the file on disk always stays readable.
func (s *Store) Save(p *Plan) error {
	if err := validateWritable(p); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(fileFormat{Version: 1, Plan: p}, "", "  ")
	if err != nil {
		return err
	}
	tmp := s.Path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.Path)
}
