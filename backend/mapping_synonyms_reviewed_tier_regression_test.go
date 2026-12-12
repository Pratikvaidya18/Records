package main

import (
	"reflect"
	"testing"
)

func TestIndependentSynonymReviewedSharedAndLocalConflict(t *testing.T) {
	setupIntake(t)
	b, in := synonymFixture(t, "qa-client-a")
	b.Tables[0].SourceColumns[0].Label = "Basic Pay"
	b.Tables[0].Mappings["column_1"] = "gross_wages"
	in.ExpectedTarget = "gross_wages"
	in.ShareCandidate = true
	in.GenericLabelReviewed = true
	p := commitSynonym(t, b, in)
	next, _, err := reviewSharedSynonym(store.MappingSynonyms, p.SharedCandidate.ID, 1, "reviewed", "Synthetic reviewer", "Reviewed generic source definition", true)
	if err != nil {
		t.Fatal(err)
	}
	store.MappingSynonyms = next
	table := b.Tables[0]
	table.Mappings = map[string]string{}
	got := synonymResolveFixture(t, "qa-client-b", table, in.Context)
	if got.Status != "conflict" || got.Target != "" || !reflect.DeepEqual(got.CandidateTargets, []string{"basic_wages", "gross_wages"}) {
		t.Fatalf("same-tier reviewed conflict silently selected: status=%s target=%s candidates=%v alternatives=%v", got.Status, got.Target, got.CandidateTargets, got.Alternatives)
	}
}
