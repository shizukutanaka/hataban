package main

import (
	"encoding/json"
	"testing"
)

const nullProbeValidSave = `{"households":[{"name":"田中","group":"1班","spots":["正門前"],"unavailable":[1]}],"spots":["正門前"],"settings":{"start":"2026-04-01","end":"2026-04-30","days_off":[],"purpose":"flag","dismissal_times":{}}}`

func TestSaveRejectsNullJSONWithoutWipingMasterData(t *testing.T) {
	cases := []struct {
		name string
		body string
	}{
		{name: "top-level null", body: `null`},
		{name: "null households", body: `{"households":null,"spots":["正門前"],"settings":{"start":"2026-04-01","end":"2026-04-30","days_off":[]}}`},
		{name: "null settings", body: `{"households":[{"name":"田中","group":"1班","spots":["正門前"],"unavailable":[1]}],"spots":["正門前"],"settings":null}`},
		{name: "null scalar field", body: `{"households":[{"name":"田中","group":null,"spots":["正門前"],"unavailable":[1]}],"spots":["正門前"],"settings":{"start":"2026-04-01","end":"2026-04-30","days_off":[]}}`},
		{name: "null weekday element", body: `{"households":[{"name":"田中","group":"1班","spots":["正門前"],"unavailable":[null]}],"spots":["正門前"],"settings":{"start":"2026-04-01","end":"2026-04-30","days_off":[]}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := testHandler(t)
			rec := doReq(t, h, "POST", "/api/save", "127.0.0.1:8791", "", nullProbeValidSave)
			if rec.Code != 200 {
				t.Fatalf("seed save got %d, want 200: %s", rec.Code, rec.Body.String())
			}

			rec = doReq(t, h, "POST", "/api/save", "127.0.0.1:8791", "", tc.body)
			if rec.Code != 400 {
				t.Fatalf("save with null JSON got %d, want 400: %s", rec.Code, rec.Body.String())
			}

			rec = doReq(t, h, "GET", "/api/state", "127.0.0.1:8791", "", "")
			if rec.Code != 200 {
				t.Fatalf("state got %d, want 200: %s", rec.Code, rec.Body.String())
			}
			var state struct {
				Plan struct {
					Households []struct {
						Name string `json:"name"`
					} `json:"households"`
					Settings struct {
						Start string `json:"start"`
					} `json:"settings"`
				} `json:"plan"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &state); err != nil {
				t.Fatalf("state response not JSON: %v", err)
			}
			if len(state.Plan.Households) != 1 || state.Plan.Households[0].Name != "田中" {
				t.Fatalf("households after rejected save = %+v, want the seeded roster unchanged", state.Plan.Households)
			}
			if state.Plan.Settings.Start != "2026-04-01" {
				t.Fatalf("settings.start after rejected save = %q, want the seeded period unchanged", state.Plan.Settings.Start)
			}
		})
	}
}
