package main

import (
	"context"
	"encoding/json"
	"errors"
	"interim-registers/access"
	"interim-registers/integration"
	"net/http"
	"net/http/httptest"
	"reflect"
	"sync"
	"testing"
	"time"
)

// Atomic synthetic adapter only. No caller body, URL or fixture header is used as
// production identity. Service.Stage requires an access.Principal; transition tests
// exercise the same transaction closure directly to isolate storage atomicity.
type memoryStage struct {
	mu      sync.Mutex
	binding SourceBinding
	doc     SourceStage
	fail    bool
}

func (m *memoryStage) Update(ctx context.Context, p access.Principal, job string, fn func(SourceBinding, SourceStage) (SourceStage, error)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if job != "trusted-job" {
		return errSourceStaging
	}
	next, e := fn(m.binding, m.doc)
	if e != nil {
		return e
	}
	if m.fail {
		return errors.New("commit failed")
	}
	m.doc = next
	return nil
}
func stageFixture() (SourceBinding, integration.Envelope) {
	scope := integration.Scope{ClientID: "client", EntityID: "entity", EstablishmentID: "site", Period: "2026-09"}
	b := SourceBinding{BatchID: "batch", Kind: "actual_source", Caller: integration.CallerScope{Scope: scope, ConnectorID: "fixture", EmployeeIDs: map[string]string{"external": "E001"}, Establishment: "Pune"}}
	e := integration.Envelope{Version: integration.Version, Scope: scope, ConnectorID: "fixture", SourceRevision: 1, EventID: "event1", IdempotencyKey: "key1", Mode: "full", SnapshotID: "source1", Complete: true, Columns: map[string][]string{"payroll": {"gross_wages", "currency", "money_scale"}}, Pages: []integration.Page{{Records: []integration.Record{{ExternalID: "pay1", EmployeeExternalID: "external", Revision: 1, Period: scope.Period, Domain: "payroll", Grain: "monthly", Values: map[string]string{"gross_wages": "123.45", "currency": "USD", "money_scale": "2"}}}}}}
	e.SchemaHash = integration.SchemaFingerprint(e.Columns)
	return b, e
}
func applyStage(m *memoryStage, e integration.Envelope) error {
	raw, _ := json.Marshal(e)
	return m.Update(context.Background(), access.Principal{}, "trusted-job", func(b SourceBinding, p SourceStage) (SourceStage, error) { return stageSource(b, p, e, raw) })
}
func TestSourceStageSharedMappingGateAndCurrency(t *testing.T) {
	b, e := stageFixture()
	m := &memoryStage{binding: b}
	if err := applyStage(m, e); err != nil {
		t.Fatal(err)
	}
	if len(m.doc.Batch.Tables) != 1 || m.doc.Batch.Tables[0].Approved || len(m.doc.Batch.Canonical) != 0 {
		t.Fatal("bypassed mapping")
	}
	if m.doc.Batch.Tables[0].Rows[0].Values["currency"] != "USD" {
		t.Fatal("currency lost")
	}
	found := false
	for _, f := range m.doc.Batch.Findings {
		found = found || f.Code == "MAPPING_REVIEW_REQUIRED"
	}
	if !found {
		t.Fatal("shared gate absent")
	}
	if len(m.doc.Receipts) != 1 || len(m.doc.Receipts[0].Provenance) != 1 {
		t.Fatal("lineage missing")
	}
	before, _ := json.Marshal(m.doc)
	if err := applyStage(m, e); err != nil {
		t.Fatal(err)
	}
	after, _ := json.Marshal(m.doc)
	if string(before) != string(after) {
		t.Fatal("retry changed state")
	}
	e.Mode = "delta"
	e.SourceRevision = 2
	e.EventID = "event2"
	e.IdempotencyKey = "key2"
	e.SnapshotID = "source2"
	e.Pages[0].Records[0].Revision = 2
	e.Pages[0].Records[0].Values["gross_wages"] = "222.00"
	m.fail = true
	if applyStage(m, e) == nil {
		t.Fatal("expected failure")
	}
	after, _ = json.Marshal(m.doc)
	if string(before) != string(after) {
		t.Fatal("partial commit")
	}
	m.fail = false
	if err := applyStage(m, e); err != nil {
		t.Fatal(err)
	}
	if len(m.doc.History) != 1 || len(m.doc.Receipts) != 2 || m.doc.History[0].Tables[0].Rows[0].Values["gross_wages"] != "123.45" {
		t.Fatal("correction lost original")
	}
}
func TestSourceStageRejectsScopeScenarioAndIncomplete(t *testing.T) {
	for _, kind := range []string{"scope", "scenario", "partial", "unknown", "stale"} {
		t.Run(kind, func(t *testing.T) {
			b, e := stageFixture()
			m := &memoryStage{binding: b}
			if err := applyStage(m, e); err != nil {
				t.Fatal(err)
			}
			old, _ := json.Marshal(m.doc)
			switch kind {
			case "scope":
				e.Scope.ClientID = "other"
			case "scenario":
				m.binding.Kind = "scenario"
			case "partial":
				e.Complete = false
			case "unknown":
				e.Pages[0].Records[0].EmployeeExternalID = "other"
			case "stale":
				e.EventID = "new"
				e.IdempotencyKey = "new"
			}
			if applyStage(m, e) == nil {
				t.Fatal("accepted unsafe input")
			}
			got, _ := json.Marshal(m.doc)
			if !reflect.DeepEqual(old, got) {
				t.Fatal("mutated prior")
			}
		})
	}
}
func TestSourceStageMissingDependencies(t *testing.T) {
	if _, e := NewSourceStagingService(nil); e == nil {
		t.Fatal("nil adapter")
	}
	b, _ := stageFixture()
	s, _ := NewSourceStagingService(&memoryStage{binding: b})
	if s.Stage(context.Background(), access.Principal{}, "trusted-job", nil) == nil {
		t.Fatal("unsealed identity accepted")
	}
}

// guardedStage demonstrates a current, server-bound authorization check held with
// the same memory transaction lock. No production implementation is configured.
type guardedStage struct {
	memoryStage
	auth *access.Service
	at   time.Time
}

func (m *guardedStage) Update(ctx context.Context, p access.Principal, job string, fn func(SourceBinding, SourceStage) (SourceStage, error)) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if job != "trusted-job" {
		return errSourceStaging
	}
	if e := m.auth.Authorize(ctx, p, access.Edit, access.Resource{Scope: access.Scope{Tenant: "tenant", Organization: m.binding.Caller.Scope.ClientID, Site: m.binding.Caller.Scope.EstablishmentID}}, m.at); e != nil {
		return e
	}
	next, e := fn(m.binding, m.doc)
	if e != nil {
		return e
	}
	if m.fail {
		return errSourceStaging
	}
	m.doc = next
	return nil
}
func TestSourceStagingServiceSealedPrincipalAndRevocation(t *testing.T) {
	f := newAppFixture(t)
	auth, e := access.New(access.Config{Issuer: "fixture", Audience: "fixture", Adapter: f, Directory: f, Assurance: access.StrictAssurance{MaxAge: time.Hour}})
	if e != nil {
		t.Fatal(e)
	}
	r := httptest.NewRequest("POST", "/fixture", nil)
	r.AddCookie(&http.Cookie{Name: "fixture-session", Value: "maker"})
	p, e := auth.Authenticate(context.Background(), r, f.now)
	if e != nil {
		t.Fatal(e)
	}
	b, envelope := stageFixture()
	b.Caller.Scope.ClientID = "org"
	b.Caller.Scope.EstablishmentID = "first"
	envelope.Scope = b.Caller.Scope
	tx := &guardedStage{memoryStage: memoryStage{binding: b}, auth: auth, at: f.now}
	service, _ := NewSourceStagingService(tx)
	raw, _ := json.Marshal(envelope)
	if e = service.Stage(context.Background(), p, "trusted-job", raw); e != nil {
		t.Fatal(e)
	}
	if len(tx.doc.Batch.Tables) != 1 {
		t.Fatal("service did not stage")
	}
	f.revoked = true
	if e = service.Stage(context.Background(), p, "trusted-job", raw); e == nil {
		t.Fatal("revoked principal retry accepted")
	}
}

func TestSourceStagePaginationTombstoneAndUnknownCurrency(t *testing.T) {
	b, e := stageFixture()
	delete(e.Pages[0].Records[0].Values, "currency")
	second := e.Pages[0].Records[0]
	second.ExternalID = "pay2"
	second.EmployeeExternalID = "external2"
	b.Caller.EmployeeIDs["external2"] = "E002"
	e.Pages[0].NextCursor = "page2"
	e.Pages = append(e.Pages, integration.Page{Cursor: "page2", Records: []integration.Record{second}})
	m := &memoryStage{binding: b}
	if err := applyStage(m, e); err != nil {
		t.Fatal(err)
	}
	if len(m.doc.Batch.Tables[0].Rows) != 2 || m.doc.Batch.Tables[0].Rows[0].Values["currency"] != "" {
		t.Fatal("pagination or unknown currency lost")
	}
	e.Mode = "delta"
	e.SourceRevision = 2
	e.EventID = "deleted"
	e.IdempotencyKey = "deleted"
	e.Pages = []integration.Page{{Records: []integration.Record{e.Pages[0].Records[0]}}}
	e.Pages[0].Records[0].Deleted = true
	e.Pages[0].Records[0].Revision = 2
	e.Pages[0].Records[0].Values = nil
	if err := applyStage(m, e); err != nil {
		t.Fatal(err)
	}
	if len(m.doc.Batch.Tables) != 0 || len(m.doc.Blockers) != 1 || m.doc.Batch.Status != "source_review_required" || len(m.doc.Receipts) != 2 {
		t.Fatal("tombstone bypassed review")
	}
}
func TestSourceStageConcurrentRetry(t *testing.T) {
	b, e := stageFixture()
	m := &memoryStage{binding: b}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := applyStage(m, e); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if len(m.doc.Receipts) != 1 || len(m.doc.History) != 0 {
		t.Fatal("duplicate commit")
	}
}

func TestSourceStageAllowsReviewedCrosswalkAdditionButNoRebinding(t *testing.T) {
	b, e := stageFixture()
	m := &memoryStage{binding: b}
	if err := applyStage(m, e); err != nil {
		t.Fatal(err)
	}
	m.binding.Caller.EmployeeIDs["new-external"] = "E002"
	e.Mode = "delta"
	e.SourceRevision = 2
	e.EventID = "new-employee"
	e.IdempotencyKey = "new-employee"
	e.Pages[0].Records[0].ExternalID = "pay2"
	e.Pages[0].Records[0].EmployeeExternalID = "new-external"
	if err := applyStage(m, e); err != nil {
		t.Fatal(err)
	}
	m.binding.Caller.EmployeeIDs["external"] = "E003"
	if applyStage(m, e) == nil {
		t.Fatal("existing identity rebound")
	}
}
