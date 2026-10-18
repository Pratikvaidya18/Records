package storage

import (
	"bytes"
	"testing"
)

func TestLegacyPlanPreservesSource(t *testing.T) {
	b := []byte(`{"batches":{"b":{"id":"b","client_id":"c","revision":7,"history":[1]}},"profiles":{"p":{}},"artifacts":{"a":{"xlsx":"YQ=="}}}`)
	original := append([]byte(nil), b...)
	p, e := PlanLegacy(bytes.NewReader(b))
	if e != nil {
		t.Fatal(e)
	}
	if len(p.Batches) != 1 || p.Batches[0].LegacyRevision != 7 || p.ProfileCount != 1 || p.ArtifactCount != 1 || len(p.SHA256) != 64 {
		t.Fatal(p)
	}
	if !bytes.Equal(b, original) {
		t.Fatal("fixture changed")
	}
	if !bytes.Contains(p.Batches[0].Snapshot, []byte(`"history":[1]`)) {
		t.Fatal("history lost")
	}
}
func TestLegacyRejectsAmbiguousScope(t *testing.T) {
	if _, e := PlanLegacy(bytes.NewBufferString(`{"batches":{"b":{"id":"b"}}}`)); e == nil {
		t.Fatal("missing client accepted")
	}
}
