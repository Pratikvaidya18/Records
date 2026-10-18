package main

import (
	"bytes"
	"encoding/json"
	"net/http/httptest"
	"sync"
	"testing"
)

func revisionFixture(t *testing.T) *Batch {
	t.Helper()
	setupIntake(t)
	in := discoverFixture(t, "Employee ID,Site,Gross\n001,Plant,10.00\n")
	if w := postConfirmation(in, "demo", confirmationFor(in, 1, 2)); w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	return store.Batches[in.BatchID]
}
func revisionPayload(b *Batch, expected any, field string) []byte {
	payload := map[string]any{"tables": []any{map[string]any{"table_id": b.Tables[0].ID, "mappings": map[string]string{"column_1": "employee_id", "column_2": "establishment", "column_3": field}, "grain": "monthly"}}, "save_profile": true}
	if expected != nil {
		payload["expected_revision"] = expected
	}
	raw, _ := json.Marshal(payload)
	return raw
}
func revisionPut(batchID string, raw []byte) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest("PUT", "/api/batches/"+batchID+"/mapping?client_id=demo", bytes.NewReader(raw)))
	return w
}
func TestManualMappingRequiresCurrentRevisionAndRejectsAtomically(t *testing.T) {
	b := revisionFixture(t)
	before, _ := json.Marshal(store)
	for _, expected := range []any{nil, b.Revision - 1, b.Revision + 1} {
		if w := revisionPut(b.ID, revisionPayload(b, expected, "gross_wages")); w.Code != 409 {
			t.Fatalf("expected %v: %d %s", expected, w.Code, w.Body.String())
		}
		after, _ := json.Marshal(store)
		if !bytes.Equal(before, after) {
			t.Fatal("rejected manual write changed batch/profile/artifacts")
		}
	}
	sourceBefore, _ := json.Marshal(struct {
		Rows        []Row
		Selection   *HeaderSelection
		Fingerprint string
	}{b.Tables[0].Rows, b.Tables[0].SourceSelection, b.Tables[0].Fingerprint})
	rev := b.Revision
	stale := revisionPayload(b, rev, "basic_wages")
	if w := revisionPut(b.ID, revisionPayload(b, rev, "gross_wages")); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	committed, _ := json.Marshal(store)
	if w := revisionPut(b.ID, stale); w.Code != 409 {
		t.Fatal("lost-update request accepted", w.Code)
	}
	after, _ := json.Marshal(store)
	if !bytes.Equal(committed, after) {
		t.Fatal("stale manual mapping changed committed state")
	}
	sourceAfter, _ := json.Marshal(struct {
		Rows        []Row
		Selection   *HeaderSelection
		Fingerprint string
	}{b.Tables[0].Rows, b.Tables[0].SourceSelection, b.Tables[0].Fingerprint})
	if !bytes.Equal(sourceBefore, sourceAfter) {
		t.Fatal("mapping altered immutable source")
	}
	p := store.MappingProfiles[b.Tables[0].SavedProfile.ID]
	if b.Revision != rev+1 || len(p) != 1 || p[0].OriginRevision != b.Revision {
		t.Fatal("incorrect revision/profile audit")
	}
}
func TestConcurrentManualMappingExactlyOneRevisionCommit(t *testing.T) {
	b := revisionFixture(t)
	rev, batchID := b.Revision, b.ID
	requests := [][]byte{revisionPayload(b, rev, "gross_wages"), revisionPayload(b, rev, "basic_wages")}
	start := make(chan struct{})
	codes := make(chan int, 2)
	var wg sync.WaitGroup
	for _, raw := range requests {
		wg.Add(1)
		go func(body []byte) { defer wg.Done(); <-start; codes <- revisionPut(batchID, body).Code }(raw)
	}
	close(start)
	wg.Wait()
	close(codes)
	count := map[int]int{}
	for code := range codes {
		count[code]++
	}
	if count[200] != 1 || count[409] != 1 {
		t.Fatalf("concurrent outcomes: %v", count)
	}
	if b.Revision != rev+1 || len(store.MappingProfiles) != 1 {
		t.Fatal("multiple revision/profile families committed")
	}
	for _, versions := range store.MappingProfiles {
		if len(versions) != 1 || versions[0].OriginRevision != rev+1 {
			t.Fatal("multiple profile versions committed")
		}
	}
}
