package main

import (
	"encoding/json"
	"testing"
)

func TestSynonymOptionalCollapseDefaultsToNoTransform(t *testing.T) {
	for _, savedCollapse := range []bool{false, true} {
		t.Run(map[bool]string{false: "no_collapse", true: "collapse_enabled"}[savedCollapse], func(t *testing.T) {
			setupIntake(t)
			b, in := synonymFixture(t, "client-a")
			b.Tables[0].Grain = "daily"
			body := synonymMappingBody(b, in)
			body["tables"].([]any)[0].(map[string]any)["collapse_repeated_payroll"] = savedCollapse
			w := synonymHTTP(t, "PUT", "/api/batches/"+b.ID+"/mapping?client_id=client-a", body)
			if w.Code != 200 {
				t.Fatalf("save %d %s", w.Code, w.Body.String())
			}
			for _, flag := range []string{"omitted", "null", "false", "true"} {
				req := map[string]any{"batch_id": b.ID, "table_id": b.Tables[0].ID, "expected_revision": b.Revision, "source_selection_fingerprint": b.Tables[0].SourceSelectionFingerprint, "grain": "daily", "draft_mappings": map[string]string{}, "columns": []any{map[string]any{"source_key": "column_1", "context": in.Context}}}
				switch flag {
				case "null":
					req["collapse_repeated_payroll"] = nil
				case "false":
					req["collapse_repeated_payroll"] = false
				case "true":
					req["collapse_repeated_payroll"] = true
				}
				w = synonymHTTP(t, "POST", "/api/mapping-synonyms/suggestions?client_id=client-a", req)
				if w.Code != 200 {
					t.Fatalf("flag %s: %d %s", flag, w.Code, w.Body.String())
				}
				var response struct {
					Suggestions []SynonymSuggestion `json:"suggestions"`
				}
				if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
					t.Fatal(err)
				}
				wantMatch := savedCollapse == (flag == "true")
				if got := response.Suggestions[0]; (got.Status == "suggested") != wantMatch || got.Origin != "client_dictionary" {
					t.Fatalf("saved %v flag %s got %+v", savedCollapse, flag, got)
				}
			}
		})
	}
}
