// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"encoding/json"
	"testing"
)

// A release whose library change no longer validates must not get a
// "passed" sandbox run, since review accepts only a passed run as evidence.
func TestGovSandboxFailsOnInvalidLibraryChange(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	var list struct {
		Items []govObligationRow `json:"items"`
	}
	decodeInto(t, author.do("GET", "/gov/rr/obligations?kind=register&status=NOT_FOUND&state=Karnataka", nil), &list)
	if len(list.Items) == 0 {
		t.Fatal("no obligation to edit")
	}
	r := author.do("POST", "/gov/rr/changes", map[string]any{"kind": "obligation_edit", "payload": map[string]any{"register_key": list.Items[0].Key, "fields": map[string]string{"remarks": "x"}}})
	if r.Status != 201 {
		t.Fatalf("change: %d %s", r.Status, r.Body)
	}
	id := r.json(t)["id"].(string)
	// The register key disappears from under the draft (for example after a
	// library reload); the change no longer validates.
	if err := e.srv.repo.GovMutate(func(g *govState) error {
		c := g.Changes[id]
		c.Payload = json.RawMessage(`{"register_key":"no-such-key","fields":{"remarks":"x"}}`)
		g.Changes[id] = c
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	r = author.do("POST", "/gov/releases", map[string]any{"title": "Library edit", "change_ids": []string{id}})
	if r.Status != 201 {
		t.Fatalf("release: %d %s", r.Status, r.Body)
	}
	rel := r.json(t)["id"].(string)
	r = author.do("POST", "/gov/sandbox/runs", map[string]any{"release_id": rel})
	if r.Status != 201 {
		t.Fatalf("sandbox: %d %s", r.Status, r.Body)
	}
	if st := r.json(t)["status"]; st != "failed" {
		t.Fatalf("sandbox status %v with a failing library change, want failed", st)
	}
}
