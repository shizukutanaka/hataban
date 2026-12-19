package plan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStoreLoadRejectsNullThatWouldBecomeAZeroValue(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{name: "null version", raw: `{"version":null,"plan":{"households":[],"spots":[],"settings":{},"assignments":[],"unassigned":[]}}`},
		{name: "null settings object", raw: `{"version":1,"plan":{"households":[],"spots":[],"settings":null,"assignments":[],"unassigned":[]}}`},
		{name: "null scalar field", raw: `{"version":1,"plan":{"households":[{"name":"田中","group":null,"spots":[],"unavailable":[]}],"spots":[],"settings":{},"assignments":[],"unassigned":[]}}`},
		{name: "null weekday element", raw: `{"version":1,"plan":{"households":[{"name":"田中","group":"","spots":[],"unavailable":[null]}],"spots":[],"settings":{},"assignments":[],"unassigned":[]}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := writeStoreData(t, []byte(tc.raw))
			if _, err := st.Load(); err == nil {
				t.Fatal("Load must reject explicit null instead of silently treating it as a zero value")
			} else if !strings.HasPrefix(err.Error(), "data file is corrupted: ") ||
				!strings.Contains(err.Error(), "null") {
				t.Fatalf("error = %q, want corruption error mentioning null", err)
			}
		})
	}
}

func TestStoreLoadAcceptsNullEmptyCollections(t *testing.T) {
	st := &Store{Path: filepath.Join(t.TempDir(), "hataban.json")}
	p := &Plan{Settings: Settings{Start: "2026-04-01", End: "2026-04-30"}}
	if err := st.Save(p); err != nil {
		t.Fatalf("Save of an empty non-normalized plan: %v", err)
	}
	raw, err := os.ReadFile(st.Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"households": null`, `"spots": null`, `"days_off": null`, `"assignments": null`, `"unassigned": null`} {
		if !strings.Contains(string(raw), want) {
			t.Fatalf("saved JSON does not contain %s: %s", want, raw)
		}
	}
	got, err := st.Load()
	if err != nil {
		t.Fatalf("Load must accept null empty collections, got %v", err)
	}
	if got.Households == nil || got.Spots == nil || got.Settings.DaysOff == nil ||
		got.Settings.DismissalTimes == nil || got.Assignments == nil || got.Unassigned == nil {
		t.Fatalf("collections after Load = %+v, want null collections normalized to non-nil empty values", got)
	}
}

func TestStoreLoadAcceptsLegacyNullHouseholdCollections(t *testing.T) {
	raw := `{"version":0,"plan":{"households":[{"name":"田中","group":"1班","spots":null,"unavailable":null}],"spots":["正門前"],"settings":{"start":"2026-04-01","end":"2026-04-30","days_off":[]},"assignments":[],"unassigned":[]}}`
	st := writeStoreData(t, []byte(raw))
	got, err := st.Load()
	if err != nil {
		t.Fatalf("Load must accept legacy null roster collections, got %v", err)
	}
	if len(got.Households) != 1 || len(got.Households[0].Spots) != 0 || len(got.Households[0].Unavailable) != 0 {
		t.Fatalf("legacy household = %+v, want null collections normalized to empty", got.Households)
	}
}
