package main

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestIndependentSynonymExplicitCurrentProfilePrecedesDictionary(t *testing.T) {
	for _, scenario := range []string{"new_profile", "new_profile_blank", "updated_profile_after_intake"} {
		t.Run(scenario, func(t *testing.T) {
			setupIntake(t)
			b, in := synonymFixture(t, "qa-client-a")
			commitSynonym(t, b, in)
			profile := b.Tables[0]
			profile.Mappings = map[string]string{"column_1": "basic_wages", "column_2": "employee_id"}
			if scenario == "new_profile_blank" {
				profile.Mappings["column_1"] = ""
			}
			saveMappingProfile(b, &profile)
			if scenario == "updated_profile_after_intake" {
				suggestSavedProfiles(b.ClientID, &b.Tables[0])
				profile.Mappings = map[string]string{"column_1": "net_paid", "column_2": "employee_id"}
				saveMappingProfile(b, &profile)
			}
			wanted := profile.Mappings["column_1"]
			req := map[string]any{"batch_id": b.ID, "table_id": b.Tables[0].ID, "expected_revision": b.Revision, "source_selection_fingerprint": b.Tables[0].SourceSelectionFingerprint, "grain": "monthly", "draft_mappings": map[string]string{}, "profile_reference": profile.SavedProfile, "columns": []any{map[string]any{"source_key": "column_1", "context": in.Context}}}
			before, _ := json.Marshal(store)
			w := synonymHTTP(t, "POST", "/api/mapping-synonyms/suggestions?client_id="+b.ClientID, req)
			if w.Code != 200 {
				t.Fatalf("status %d %s", w.Code, w.Body.String())
			}
			var response struct {
				Suggestions []SynonymSuggestion `json:"suggestions"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &response); err != nil {
				t.Fatal(err)
			}
			if len(response.Suggestions) != 1 {
				t.Fatal("missing result")
			}
			got := response.Suggestions[0]
			if got.Target != wanted || got.Origin != "client_profile" {
				t.Fatalf("explicit current profile not used: wanted %q, got target=%q origin=%s rule=%s", wanted, got.Target, got.Origin, got.RuleID)
			}
			after, _ := json.Marshal(store)
			if !bytes.Equal(before, after) {
				t.Fatal("read-only lookup mutated state")
			}
		})
	}
}
