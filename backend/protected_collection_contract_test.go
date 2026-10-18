package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestProtectedCollectionUniqueRequestObjects(t *testing.T) {
	for _, raw := range []string{`{"catalog":{"id":"a","id":"b"}}`, `{"selected_packs":[{"id":"a","id":"b"}]}`, `{"a":1,"a":2}`, `{} {}`, `[`, strings.Repeat("[", 26) + "0" + strings.Repeat("]", 26)} {
		if collectionUniqueJSON([]byte(raw)) {
			t.Fatalf("ambiguous or malformed request accepted: %q", raw)
		}
	}
	if !collectionUniqueJSON([]byte(`{"catalog":{"id":"a","version":"1"},"selected_packs":[{"id":"b","version":"1"}]}`)) {
		t.Fatal("ordinary single-object request rejected")
	}
}
func TestProtectedCollectionCrosswalkDigestIsContentBoundAndOrderIndependent(t *testing.T) {
	b := CollectionScopeBinding{Tenant: "t", Organization: "o", BatchID: "b", SourceDigest: strings.Repeat("a", 64), SourceRevision: 3, CrosswalkVersion: "reviewed-1", Rows: []CollectionRowScope{{"table", 2, "entity", "site-a"}, {"table", 3, "entity", "site-b"}}}
	before, _ := json.Marshal(b)
	first := CollectionScopeDigest(b)
	b.Rows[0], b.Rows[1] = b.Rows[1], b.Rows[0]
	if CollectionScopeDigest(b) != first {
		t.Fatal("row order changed semantic crosswalk digest")
	}
	b.Rows[0].SiteID = "site-c"
	if CollectionScopeDigest(b) == first {
		t.Fatal("site binding not included in crosswalk digest")
	}
	var original CollectionScopeBinding
	if json.Unmarshal(before, &original) != nil {
		t.Fatal("fixture")
	}
	for _, field := range []string{"tenant", "organization", "batch", "source", "revision", "crosswalk"} {
		candidate := original
		switch field {
		case "tenant":
			candidate.Tenant = "other"
		case "organization":
			candidate.Organization = "other"
		case "batch":
			candidate.BatchID = "other"
		case "source":
			candidate.SourceDigest = strings.Repeat("b", 64)
		case "revision":
			candidate.SourceRevision++
		case "crosswalk":
			candidate.CrosswalkVersion = "reviewed-2"
		}
		if CollectionScopeDigest(candidate) == first {
			t.Fatalf("%s binding omitted", field)
		}
	}
}
