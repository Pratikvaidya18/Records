package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"interim-registers/access"
	cp "interim-registers/internal/collectionplan"
	"interim-registers/privacy"
	"interim-registers/render"
	"interim-registers/storage"
)

// Every adapter below is test-owned and synthetic. In particular, Render is a
// counted error stub: none of these tests can invoke the real renderer.
type protectedCollectionFixture struct {
	*appFixture
	app                  *Application
	crosswalk            CollectionScopeBinding
	snapshot             PrivacySnapshot
	policies             *privacy.Registry
	approval             bool
	leaseDenied, inLease bool
	resolverDenied       bool
	loads                []int64
	resolverCalls        int
	commits, puts, opens int
	outsideLease         bool
	actions              []access.Action
}

func newProtectedCollectionFixture(t *testing.T) *protectedCollectionFixture {
	t.Helper()
	f := &protectedCollectionFixture{appFixture: newAppFixture(t), approval: true}
	var batch Batch
	if err := json.Unmarshal(f.versions[0].Snapshot, &batch); err != nil {
		t.Fatal(err)
	}
	batch.Tables[0].FileName = "synthetic-source-private.csv"
	batch.Tables[0].SheetName = "Synthetic Private Source Sheet"
	batch.Tables[0].SourceID = "synthetic-source-private-id"
	batch.Tables[0].Headers = append(batch.Tables[0].Headers, "money_scale")
	batch.Tables[0].Mappings["money_scale"] = "money_scale"
	for i := range batch.Tables[0].Rows {
		batch.Tables[0].Rows[i].Values["money_scale"] = "2"
	}
	validate(&batch)
	f.setSource(t, batch)
	f.crosswalk = CollectionScopeBinding{Tenant: f.binding.Tenant, Organization: f.binding.Organization, BatchID: f.binding.BatchID, ScopePin: f.binding.Pin, SourceDigest: f.binding.SourceDigest, CrosswalkVersion: "synthetic-crosswalk-v1", SourceRevision: f.binding.SourceRevision, Rows: []CollectionRowScope{{TableID: "t", Row: 2, EntityID: "synthetic-entity", SiteID: "first"}, {TableID: "t", Row: 3, EntityID: "synthetic-entity", SiteID: "second"}}}
	f.crosswalk.PrivacyVersion = PrivacyVersionRef{ID: "synthetic-crosswalk", Revision: 1, Digest: CollectionScopeDigest(f.crosswalk)}

	raw, err := os.ReadFile("privacy/testdata/python_vectors.json")
	if err != nil {
		t.Fatal(err)
	}
	var vectors []struct{ Policy privacy.Policy }
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	if err = d.Decode(&vectors); err != nil || len(vectors) == 0 {
		t.Fatal("synthetic privacy vector unavailable", err)
	}
	policy := vectors[0].Policy
	policy["tenant"], policy["organization"] = f.binding.Tenant, f.binding.Organization
	policy["purpose"] = CollectionPlanningPurpose
	policy["fields"] = []string{"synthetic.source", "synthetic.crosswalk", "collection.field_keys", "collection.status_counts"}
	flows := policy["flows"].(map[string]any)
	flows[CollectionProjectionFlow] = flows["local"]
	f.policies, err = privacy.NewRegistry(func(string, string, time.Time) bool { return f.approval })
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.policies.Adopt(policy, f.now); err != nil {
		t.Fatal(err)
	}
	privacyContext := privacy.Context{Purpose: CollectionPlanningPurpose, Controller: "TEST-employer", Processor: "TEST-records", DecisionRef: "TEST-policy@1", Classification: "ordinary", Compartments: []string{}}
	resource := func(ref PrivacyVersionRef, fields, flows []string) PrivacyVersion {
		return PrivacyVersion{Ref: ref, Resource: privacy.Resource{ID: ref.ID, Binding: privacy.Binding{Tenant: f.binding.Tenant, Organization: f.binding.Organization}, Privacy: privacyContext, Inventory: privacy.Inventory{Categories: []string{"ordinary"}, Fields: fields, AgeClass: "adult", FlowIDs: flows}}}
	}
	source := PrivacyVersionRef{ID: "synthetic-source", Revision: f.binding.SourceRevision, Digest: f.binding.SourceDigest}
	projection := CollectionProjectionRef(f.binding)
	projected := resource(projection, append([]string(nil), collectionProjectionFields...), []string{CollectionProjectionFlow})
	projected.Dependencies = []PrivacyVersionRef{source, f.crosswalk.PrivacyVersion}
	f.snapshot = PrivacySnapshot{Binding: f.binding, Source: source, Roots: []PrivacyVersionRef{source, projection}, Versions: []PrivacyVersion{resource(source, []string{"synthetic.source"}, []string{"local"}), resource(f.crosswalk.PrivacyVersion, []string{"synthetic.crosswalk"}, []string{"local"}), projected}}
	evaluator := &privacy.Evaluator{Registry: f.policies, Clock: func() time.Time { return f.now }, Classify: func(r privacy.Resource) (privacy.Inventory, error) { return r.Inventory, nil }, Authorize: func(privacy.Actor, string, privacy.Resource, privacy.Policy, time.Time) bool { return true }, Evidence: func(string, string, time.Time) bool { return true }}
	svc, err := access.New(access.Config{Issuer: "fixture", Audience: "fixture", Adapter: f.appFixture, Directory: f.appFixture, Assurance: access.StrictAssurance{MaxAge: time.Hour}})
	if err != nil {
		t.Fatal(err)
	}
	f.app = &Application{Access: svc, DatasetAuthority: f.appFixture, Registry: f.appFixture, Fence: &PolicyCurrentFence{Authority: f, Evaluator: evaluator}, CollectionScopes: f, Repository: f, Objects: f, Clock: func() time.Time { return f.now }, Render: func(context.Context, render.Request) (render.Result, error) {
		f.renderCalls++
		return render.Result{}, errApplication
	}}
	f.rebuild(t)
	return f
}

func (f *protectedCollectionFixture) rebuild(t *testing.T) {
	t.Helper()
	var err error
	f.handler, err = NewHandler(f.app)
	if err != nil {
		t.Fatal(err)
	}
}
func (f *protectedCollectionFixture) setSource(t *testing.T, b Batch) {
	t.Helper()
	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	f.versions = []storage.Version{{Revision: 1, Snapshot: raw}}
	f.binding.SourceDigest = hash(raw)
}
func (f *protectedCollectionFixture) WithPrivacySnapshot(_ context.Context, p access.Principal, action access.Action, _ ScopeBinding, fn func(PrivacySnapshot) error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.leaseDenied || f.revoked || p.Subject() == "" {
		return errApplication
	}
	f.actions = append(f.actions, action)
	f.inLease = true
	defer func() { f.inLease = false }()
	return fn(f.snapshot)
}
func (f *protectedCollectionFixture) ResolveCollection(ctx context.Context, p access.Principal, b ScopeBinding) (CollectionScopeBinding, error) {
	f.resolverCalls++
	if !f.inLease || p.Subject() == "" || !reflect.DeepEqual(b, f.binding) {
		// The storage bridge additionally proves this is a sealed application context.
		f.outsideLease = !f.inLease
		return CollectionScopeBinding{}, errApplication
	}
	if _, err := (ApplicationStorageAuthenticator{}).Authenticate(ctx); err != nil || !f.inLease || f.resolverDenied {
		return CollectionScopeBinding{}, errApplication
	}
	return f.crosswalk, nil
}
func (f *protectedCollectionFixture) Load(ctx context.Context, id string, revision int64) (storage.Version, error) {
	f.loads = append(f.loads, revision)
	f.outsideLease = f.outsideLease || !f.inLease
	return f.appFixture.Load(ctx, id, revision)
}
func (f *protectedCollectionFixture) Commit(context.Context, storage.Change) (int64, error) {
	f.commits++
	return 0, errApplication
}
func (f *protectedCollectionFixture) PutIfAbsent(context.Context, storage.Scope, string, string, int64, io.Reader) error {
	f.puts++
	return errApplication
}
func (f *protectedCollectionFixture) Open(context.Context, storage.Scope, string) (io.ReadCloser, error) {
	f.opens++
	return nil, errApplication
}
func (f *protectedCollectionFixture) selection(t *testing.T, packs ...string) protectedCollectionRequest {
	t.Helper()
	var b Batch
	if err := json.Unmarshal(f.versions[0].Snapshot, &b); err != nil {
		t.Fatal(err)
	}
	revision, source, validation := b.Revision, f.binding.SourceRevision, b.ValidationVersion
	req := protectedCollectionRequest{Catalog: syntheticCollectionCatalog().Pin, ExpectedSourceRevision: &source, ExpectedBatchRevision: &revision, ExpectedValidationVersion: &validation}
	if len(packs) == 0 {
		packs = []string{"synthetic-combined"}
	}
	for _, pack := range packs {
		req.SelectedPacks = append(req.SelectedPacks, cp.Pin{ID: pack, Version: "1.0.0"})
	}
	return req
}
func collectionTestJSON(t *testing.T, value any) string {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
func (f *protectedCollectionFixture) call(t *testing.T, user string, req protectedCollectionRequest) *httptest.ResponseRecorder {
	t.Helper()
	return f.request("POST", "/api/batches/synthetic-b/collection-plan", user, collectionTestJSON(t, req), "")
}
func (f *protectedCollectionFixture) assertReadOnly(t *testing.T, before string) {
	t.Helper()
	if before != collectionTestJSON(t, f.versions) || f.commits != 0 || f.puts != 0 || f.opens != 0 || f.renderCalls != 0 || len(f.objects) != 0 || f.outsideLease {
		t.Fatalf("collection was not a sealed, read-only operation: commits=%d puts=%d opens=%d render=%d outside_lease=%v", f.commits, f.puts, f.opens, f.renderCalls, f.outsideLease)
	}
}

// This recorder proves the successful JSON write occurs before releasing the
// authoritative fixture lease, rather than after a successful privacy lookup.
type protectedCollectionRecorder struct {
	*httptest.ResponseRecorder
	fixture      *protectedCollectionFixture
	outsideLease bool
}

func (w *protectedCollectionRecorder) Write(p []byte) (int, error) {
	w.outsideLease = w.outsideLease || !w.fixture.inLease
	return w.ResponseRecorder.Write(p)
}

func TestProtectedCollectionCountsOnlyAndReadOnly(t *testing.T) {
	f := newProtectedCollectionFixture(t)
	before := collectionTestJSON(t, f.versions)
	r := httptest.NewRequest("POST", "/api/batches/synthetic-b/collection-plan", strings.NewReader(collectionTestJSON(t, f.selection(t))))
	r.AddCookie(&http.Cookie{Name: "fixture-session", Value: "reviewer"})
	w := &protectedCollectionRecorder{ResponseRecorder: httptest.NewRecorder(), fixture: f}
	f.handler.ServeHTTP(w, r)
	if w.Code != 200 || w.outsideLease {
		t.Fatalf("collection %d outside_lease=%v: %s", w.Code, w.outsideLease, w.Body)
	}
	if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("Content-Type") != "application/json" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing private response headers", w.Header())
	}
	var out protectedCollectionProjection
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if out.Schema != CollectionProjectionVersion || !out.TestOnly || out.LegallyQualified || out.Generatable || out.PopulationComplete || out.Catalog != syntheticCollectionCatalog().Pin || out.LegalDenominatorKnown {
		t.Fatal("projection overstated authority", out)
	}
	if len(out.Fields) != 9 {
		t.Fatalf("incorrect two-site field/status summary: %+v", out)
	}
	keys := []string{}
	for _, field := range out.Fields {
		keys = append(keys, field.FieldID)
		want := collectionStatusCounts{Confirmed: 2}
		if field.FieldID == "leave_days" {
			want = collectionStatusCounts{Unmapped: 2}
		}
		if field.StatusCounts != want {
			t.Errorf("field %s counts %+v; want %+v", field.FieldID, field.StatusCounts, want)
		}
	}
	if !sort.StringsAreSorted(keys) {
		t.Fatal("field projection is not deterministic")
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	allowed := []string{"schema", "test_only", "legally_qualified", "generatable", "population_complete", "catalog", "fields", "legal_denominator_known"}
	if len(raw) != len(allowed) {
		t.Fatal("nonallowlisted response property", raw)
	}
	for _, key := range allowed {
		if _, ok := raw[key]; !ok {
			t.Fatal("missing projection property", key)
		}
	}
	var projectedFields []map[string]json.RawMessage
	if err := json.Unmarshal(raw["fields"], &projectedFields); err != nil {
		t.Fatal(err)
	}
	for _, field := range projectedFields {
		if len(field) != 2 || field["field_id"] == nil || field["status_counts"] == nil {
			t.Fatal("nonallowlisted field projection", field)
		}
		var counts map[string]int
		if err := json.Unmarshal(field["status_counts"], &counts); err != nil || len(counts) != 6 {
			t.Fatal("nonallowlisted status projection", field)
		}
		for _, status := range []string{"confirmed", "missing", "invalid", "unmapped", "unverified", "cached"} {
			if _, ok := counts[status]; !ok {
				t.Fatal("missing allowlisted status", status)
			}
		}
	}
	for _, private := range []string{"synthetic-1", "synthetic-2", "Synthetic Person", "demo-site", "second-site", "synthetic-entity", "synthetic-b", "synthetic-source-private", "Synthetic Private Source Sheet", "scope-policy-source-v1", `"first"`, `"second"`, `"tenant"`, `"org"`, `"2026-09"`, f.binding.SourceDigest, f.crosswalk.PrivacyVersion.Digest, `"source"`, `"sources"`, `"record_key"`, `"table_id"`, `"rows"`, `"snapshot_id"`, `"100"`, `"200"`} {
		if strings.Contains(w.Body.String(), private) {
			t.Errorf("source/scope metadata leaked: %q", private)
		}
	}
	if !reflect.DeepEqual(f.loads, []int64{1}) || f.resolverCalls != 1 || !reflect.DeepEqual(f.actions, []access.Action{access.Read}) {
		t.Fatalf("incorrect protected access: loads=%v resolver=%d actions=%v", f.loads, f.resolverCalls, f.actions)
	}
	f.assertReadOnly(t, before)
	if repeat := f.call(t, "maker", f.selection(t)); repeat.Code != 200 || repeat.Body.String() != w.Body.String() {
		t.Fatalf("repeated plan changed: %d %s", repeat.Code, repeat.Body)
	}
	f.assertReadOnly(t, before)
}

func TestProtectedCollectionRejectsAuthorityAndMalformedBodies(t *testing.T) {
	for _, key := range []string{"tenant", "organization", "client_id", "batch_id", "period", "actor", "scope", "site_ids", "entity_id", "purchased_packs", "assessments", "fields", "universe", "privacy", "approval", "synthetic", "expected_snapshot_id"} {
		t.Run(key, func(t *testing.T) {
			f := newProtectedCollectionFixture(t)
			before := collectionTestJSON(t, f.versions)
			body := strings.TrimSuffix(collectionTestJSON(t, f.selection(t)), "}") + `,"` + key + `":"client-claim"}`
			w := f.request("POST", "/api/batches/synthetic-b/collection-plan", "maker", body, "")
			if w.Code != 400 || len(f.loads) != 0 || f.resolverCalls != 0 {
				t.Fatalf("accepted client authority %s: %d %s", key, w.Code, w.Body)
			}
			f.assertReadOnly(t, before)
		})
	}
	for _, kind := range []string{"empty", "null", "array", "malformed", "trailing", "oversize", "duplicate", "nested-duplicate", "missing-source", "missing-batch", "missing-validation", "zero-source", "zero-batch", "negative-validation"} {
		t.Run(kind, func(t *testing.T) {
			f := newProtectedCollectionFixture(t)
			req := f.selection(t)
			switch kind {
			case "missing-source":
				req.ExpectedSourceRevision = nil
			case "missing-batch":
				req.ExpectedBatchRevision = nil
			case "missing-validation":
				req.ExpectedValidationVersion = nil
			case "zero-source":
				*req.ExpectedSourceRevision = 0
			case "zero-batch":
				*req.ExpectedBatchRevision = 0
			case "negative-validation":
				*req.ExpectedValidationVersion = -1
			}
			body := collectionTestJSON(t, req)
			switch kind {
			case "empty":
				body = ""
			case "null":
				body = "null"
			case "array":
				body = "[]"
			case "malformed":
				body = "{"
			case "trailing":
				body += " {}"
			case "oversize":
				body = strings.Repeat(" ", 16<<10) + body
			case "duplicate":
				body = strings.TrimSuffix(body, "}") + `,"expected_source_revision":1}`
			case "nested-duplicate":
				body = strings.Replace(body, `"id":"synthetic-input-catalog"`, `"id":"synthetic-input-catalog","id":"synthetic-input-catalog"`, 1)
			}
			before := collectionTestJSON(t, f.versions)
			w := f.request("POST", "/api/batches/synthetic-b/collection-plan", "maker", body, "")
			if w.Code != 400 || len(f.loads) != 0 {
				t.Fatalf("invalid body %s: %d %s", kind, w.Code, w.Body)
			}
			f.assertReadOnly(t, before)
		})
	}
}

func TestProtectedCollectionRejectsStaleSelections(t *testing.T) {
	for _, kind := range []string{"catalog", "pack", "duplicate-pack", "empty-packs", "source", "batch", "validation"} {
		t.Run(kind, func(t *testing.T) {
			f := newProtectedCollectionFixture(t)
			req := f.selection(t)
			switch kind {
			case "catalog":
				req.Catalog.Version = "old"
			case "pack":
				req.SelectedPacks[0].Version = "old"
			case "duplicate-pack":
				req.SelectedPacks = append(req.SelectedPacks, req.SelectedPacks[0])
			case "empty-packs":
				req.SelectedPacks = nil
			case "source":
				*req.ExpectedSourceRevision++
			case "batch":
				*req.ExpectedBatchRevision++
			case "validation":
				*req.ExpectedValidationVersion++
			}
			before := collectionTestJSON(t, f.versions)
			if w := f.call(t, "maker", req); w.Code != 409 {
				t.Fatalf("stale %s accepted: %d %s", kind, w.Code, w.Body)
			}
			f.assertReadOnly(t, before)
		})
	}
}

func TestProtectedCollectionRequiresTrustedAllSiteAuthority(t *testing.T) {
	for _, kind := range []string{"anonymous", "subset", "foreign", "billing", "revoked-session", "revoked-site", "expired-site", "nonsynthetic", "missing-resolver", "resolver-denied", "legacy-fence", "lease-denied", "unknown-batch"} {
		t.Run(kind, func(t *testing.T) {
			f := newProtectedCollectionFixture(t)
			user, path, want := "maker", "/api/batches/synthetic-b/collection-plan", 403
			switch kind {
			case "anonymous":
				user, want = "", 401
			case "subset", "foreign", "billing":
				user = kind
			case "revoked-session":
				f.revoked, want = true, 401
			case "revoked-site":
				f.grants["maker"][1].Revoked = true
			case "expired-site":
				f.grants["maker"][1].ExpiresAt = f.now
			case "nonsynthetic":
				f.binding.Synthetic = false
				f.snapshot.Binding = f.binding
			case "missing-resolver":
				f.app.CollectionScopes = nil
				f.rebuild(t)
			case "resolver-denied":
				f.resolverDenied = true
			case "legacy-fence":
				f.app.Fence = f.appFixture
				f.rebuild(t)
			case "lease-denied":
				f.leaseDenied = true
			case "unknown-batch":
				path = "/api/batches/unregistered/collection-plan"
			}
			before := collectionTestJSON(t, f.versions)
			w := f.request("POST", path, user, collectionTestJSON(t, f.selection(t)), "")
			if w.Code != want || strings.Contains(w.Body.String(), `"fields"`) {
				t.Fatalf("authority %s accepted: %d %s", kind, w.Code, w.Body)
			}
			f.assertReadOnly(t, before)
		})
	}
}

func TestProtectedCollectionRequiresCompletePinnedCrosswalk(t *testing.T) {
	for _, kind := range []string{"tenant", "organization", "batch", "scope-pin", "source-digest", "source-revision", "version", "missing-row", "extra-row", "duplicate-row", "unknown-site", "missing-entity", "missing-site", "two-labels-one-scope", "stale-privacy-ref"} {
		t.Run(kind, func(t *testing.T) {
			f := newProtectedCollectionFixture(t)
			switch kind {
			case "tenant":
				f.crosswalk.Tenant = "other"
			case "organization":
				f.crosswalk.Organization = "other"
			case "batch":
				f.crosswalk.BatchID = "other"
			case "scope-pin":
				f.crosswalk.ScopePin = "stale"
			case "source-digest":
				f.crosswalk.SourceDigest = strings.Repeat("a", 64)
			case "source-revision":
				f.crosswalk.SourceRevision++
			case "version":
				f.crosswalk.CrosswalkVersion = ""
			case "missing-row":
				f.crosswalk.Rows = f.crosswalk.Rows[:1]
			case "extra-row":
				f.crosswalk.Rows = append(f.crosswalk.Rows, CollectionRowScope{TableID: "t", Row: 4, EntityID: "synthetic-entity", SiteID: "second"})
			case "duplicate-row":
				f.crosswalk.Rows = append(f.crosswalk.Rows, f.crosswalk.Rows[0])
			case "unknown-site":
				f.crosswalk.Rows[1].SiteID = "ungranted-site"
			case "missing-entity":
				f.crosswalk.Rows[0].EntityID = ""
			case "missing-site":
				f.crosswalk.Rows[0].SiteID = ""
			case "two-labels-one-scope":
				f.crosswalk.Rows[1].SiteID = "first"
			case "stale-privacy-ref":
				f.crosswalk.CrosswalkVersion = "synthetic-crosswalk-v2"
			}
			// Except for the stale-ref case, the synthetic policy knows the exact
			// crosswalk. Denial must be coverage/pin validation, not a bad digest.
			if kind != "stale-privacy-ref" {
				f.crosswalk.PrivacyVersion.Digest = CollectionScopeDigest(f.crosswalk)
				f.snapshot.Versions[1].Ref = f.crosswalk.PrivacyVersion
				f.snapshot.Versions[2].Dependencies[1] = f.crosswalk.PrivacyVersion
			}
			before := collectionTestJSON(t, f.versions)
			if w := f.call(t, "maker", f.selection(t)); w.Code != 403 || f.resolverCalls != 1 {
				t.Fatalf("crosswalk %s accepted: %d %s", kind, w.Code, w.Body)
			}
			f.assertReadOnly(t, before)
		})
	}
}

func TestProtectedCollectionRequiresCurrentPurposeProjectionAndLineage(t *testing.T) {
	for _, kind := range []string{"preparation-purpose", "source-only", "projection-not-root", "projection-fields", "projection-extra-field", "projection-flow", "source-not-dependent", "crosswalk-not-dependent", "projection-pin", "binding-pin", "approval", "revoked-policy"} {
		t.Run(kind, func(t *testing.T) {
			f := newProtectedCollectionFixture(t)
			source, crosswalk, projection := f.snapshot.Versions[0].Ref, f.snapshot.Versions[1].Ref, f.snapshot.Versions[2].Ref
			switch kind {
			case "preparation-purpose":
				for i := range f.snapshot.Versions {
					f.snapshot.Versions[i].Resource.Privacy.Purpose = "records_preparation"
				}
			case "source-only":
				f.snapshot.Roots = []PrivacyVersionRef{source}
				f.snapshot.Versions = f.snapshot.Versions[:1]
			case "projection-not-root":
				f.snapshot.Roots = []PrivacyVersionRef{source}
				f.snapshot.Versions[0].Dependencies = []PrivacyVersionRef{projection}
				f.snapshot.Versions[2].Dependencies = []PrivacyVersionRef{crosswalk}
			case "projection-fields":
				f.snapshot.Versions[2].Resource.Inventory.Fields = []string{"collection.field_keys"}
			case "projection-extra-field":
				f.snapshot.Versions[2].Resource.Inventory.Fields = append(f.snapshot.Versions[2].Resource.Inventory.Fields, "synthetic.source")
			case "projection-flow":
				f.snapshot.Versions[2].Resource.Inventory.FlowIDs = []string{"local"}
			case "source-not-dependent":
				f.snapshot.Versions[2].Dependencies = []PrivacyVersionRef{crosswalk}
			case "crosswalk-not-dependent":
				f.snapshot.Roots = append(f.snapshot.Roots, crosswalk)
				f.snapshot.Versions[2].Dependencies = []PrivacyVersionRef{source}
			case "projection-pin":
				f.snapshot.Versions[2].Ref.Digest = strings.Repeat("b", 64)
				f.snapshot.Roots[1] = f.snapshot.Versions[2].Ref
			case "binding-pin":
				f.snapshot.Binding.Pin = "stale-policy-pin"
			case "approval":
				f.approval = false
			case "revoked-policy":
				f.policies.Revoke(f.binding.Tenant, f.binding.Organization, "TEST-policy@1")
			}
			before := collectionTestJSON(t, f.versions)
			if w := f.call(t, "maker", f.selection(t)); w.Code != 403 || strings.Contains(w.Body.String(), `"fields"`) {
				t.Fatalf("privacy %s accepted: %d %s", kind, w.Code, w.Body)
			}
			f.assertReadOnly(t, before)
		})
	}
}

func TestProtectedCollectionUsesPinnedSourceNotLatestReview(t *testing.T) {
	f := newProtectedCollectionFixture(t)
	original := f.call(t, "maker", f.selection(t))
	if original.Code != 200 {
		t.Fatal(original.Code, original.Body)
	}
	latest := cloneVersion(f.versions[0])
	latest.Revision = 2
	latest.Documents = []storage.Document{{Kind: "review", ID: "commit", Payload: json.RawMessage(`{"actor":"maker","detail":{"operation":"synthetic-review"}}`)}}
	f.versions = append(f.versions, latest)
	before := collectionTestJSON(t, f.versions)
	f.loads = nil
	w := f.call(t, "maker", f.selection(t))
	if w.Code != 200 || w.Body.String() != original.Body.String() || !reflect.DeepEqual(f.loads, []int64{1}) {
		t.Fatalf("read wrong source revision: %d loads=%v %s", w.Code, f.loads, w.Body)
	}
	f.assertReadOnly(t, before)
}

func TestProtectedCollectionExistingRoutesRemainSeparate(t *testing.T) {
	for _, path := range []string{"/api/collection/plan", "/api/collection/catalog", "/api/collection/template.csv", "/api/collection/missing.csv", "/api/collection/responses", "/api/batches/synthetic-b/collection-plan?client_id=org", "/api/batches/synthetic-b/template.csv", "/api/batches/synthetic-b/missing.csv", "/api/batches/synthetic-b/download.pdf"} {
		f := newProtectedCollectionFixture(t)
		before := collectionTestJSON(t, f.versions)
		if w := f.request("POST", path, "maker", collectionTestJSON(t, f.selection(t)), ""); w.Code != 404 {
			t.Fatalf("unsupported route %s: %d %s", path, w.Code, w.Body)
		}
		f.assertReadOnly(t, before)
	}
	f := newProtectedCollectionFixture(t)
	if w := f.request("GET", "/api/batches/synthetic-b/collection-plan", "maker", "", ""); w.Code != 404 {
		t.Fatal("GET exposed collection plan", w.Code)
	}
	// Original handlers need no CollectionScopes dependency and keep their empty
	// body contract. The existing fixture's renderer is also a synthetic stub.
	legacy := newAppFixture(t)
	if w := legacy.request("GET", "/api/batches/synthetic-b/dataset", "maker", "", ""); w.Code != 200 {
		t.Fatalf("existing dataset route changed: %d %s", w.Code, w.Body)
	}
	for _, op := range []string{"prepare", "review", "accept-dataset"} {
		if w := legacy.request("POST", "/api/batches/synthetic-b/"+op, "maker", `{}`, ""); w.Code != 400 {
			t.Fatal("existing empty-body contract changed", op, w.Code)
		}
	}
	if legacy.renderCalls != 0 {
		t.Fatal("existing-route checks invoked rendering")
	}
}

// Publish a different, fully pinned synthetic source fixture. This changes only
// test-owned ordinary data; it does not alter retained files or restricted evidence.
func (f *protectedCollectionFixture) repinSource(t *testing.T, change func(*Batch)) {
	t.Helper()
	var batch Batch
	if err := json.Unmarshal(f.versions[0].Snapshot, &batch); err != nil {
		t.Fatal(err)
	}
	change(&batch)
	f.setSource(t, batch)
	f.crosswalk.SourceDigest = f.binding.SourceDigest
	f.crosswalk.PrivacyVersion.Digest = CollectionScopeDigest(f.crosswalk)
	f.snapshot.Binding = f.binding
	f.snapshot.Source.Digest = f.binding.SourceDigest
	f.snapshot.Versions[0].Ref = f.snapshot.Source
	f.snapshot.Versions[1].Ref = f.crosswalk.PrivacyVersion
	f.snapshot.Versions[2].Ref = CollectionProjectionRef(f.binding)
	f.snapshot.Versions[2].Dependencies = []PrivacyVersionRef{f.snapshot.Source, f.crosswalk.PrivacyVersion}
	f.snapshot.Roots = []PrivacyVersionRef{f.snapshot.Source, f.snapshot.Versions[2].Ref}
}

func TestProtectedCollectionRejectsInvalidRegisteredSourceScope(t *testing.T) {
	for _, kind := range []string{"empty-period", "invalid-period", "source-client", "source-batch", "one-label-two-scopes", "duplicate-source-row", "duplicate-table", "empty-sites", "duplicate-sites"} {
		t.Run(kind, func(t *testing.T) {
			f := newProtectedCollectionFixture(t)
			f.repinSource(t, func(batch *Batch) {
				switch kind {
				case "empty-period":
					batch.Period = ""
				case "invalid-period":
					batch.Period = "2026-13"
				case "source-client":
					batch.ClientID = "other-organization"
				case "source-batch":
					batch.ID = "other-batch"
				case "one-label-two-scopes":
					batch.Tables[0].Rows[1].Values["establishment"] = batch.Tables[0].Rows[0].Values["establishment"]
				case "duplicate-source-row":
					batch.Tables[0].Rows = append(batch.Tables[0].Rows, batch.Tables[0].Rows[0])
				case "duplicate-table":
					batch.Tables = append(batch.Tables, batch.Tables[0])
				case "empty-sites":
					f.binding.Sites = nil
				case "duplicate-sites":
					f.binding.Sites = []string{"first", "first", "second"}
				}
			})
			before := collectionTestJSON(t, f.versions)
			if w := f.call(t, "maker", f.selection(t)); w.Code != 403 {
				t.Fatalf("registered source %s accepted: %d %s", kind, w.Code, w.Body)
			}
			f.assertReadOnly(t, before)
		})
	}
}

func TestProtectedCollectionMixedFieldStatesAndSelection(t *testing.T) {
	f := newProtectedCollectionFixture(t)
	f.repinSource(t, func(batch *Batch) {
		batch.Tables[0].Rows[0].Values["employee_name"] = ""
		batch.Tables[0].Rows[1].Values["gross_wages"] = "synthetic-invalid-amount"
		validate(batch)
	})
	before := collectionTestJSON(t, f.versions)
	w := f.call(t, "maker", f.selection(t, "synthetic-payroll", "synthetic-attendance"))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	var out protectedCollectionProjection
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Fields) != 8 {
		t.Fatalf("selected pack union not deduplicated: %+v", out.Fields)
	}
	for _, field := range out.Fields {
		want := collectionStatusCounts{Confirmed: 2}
		switch field.FieldID {
		case "employee_name":
			want = collectionStatusCounts{Confirmed: 1, Missing: 1}
		case "gross_wages":
			want = collectionStatusCounts{Confirmed: 1, Invalid: 1}
		}
		if field.StatusCounts != want {
			t.Errorf("field %s counts %+v; want %+v", field.FieldID, field.StatusCounts, want)
		}
	}
	if reversed := f.call(t, "maker", f.selection(t, "synthetic-attendance", "synthetic-payroll")); reversed.Code != 200 || reversed.Body.String() != w.Body.String() {
		t.Fatalf("pack order changed projection: %d %s", reversed.Code, reversed.Body)
	}
	f.assertReadOnly(t, before)
}

func TestProtectedCollectionUnvalidatedSourceNeverConfirms(t *testing.T) {
	f := newProtectedCollectionFixture(t)
	f.repinSource(t, func(batch *Batch) {
		batch.ValidationVersion = 0
		batch.Status = "mapped"
		batch.Canonical = nil
		batch.Findings = nil
	})
	before := collectionTestJSON(t, f.versions)
	w := f.call(t, "maker", f.selection(t))
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	var out protectedCollectionProjection
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	for _, field := range out.Fields {
		if field.StatusCounts != (collectionStatusCounts{Unverified: 2}) {
			t.Errorf("unvalidated source field %s became confirmed: %+v", field.FieldID, field.StatusCounts)
		}
	}
	f.assertReadOnly(t, before)
}

func TestProtectedCollectionCurrentPolicyAndGrantsRechecked(t *testing.T) {
	for _, kind := range []string{"approval-withdrawn", "site-revoked", "source-pin-changed", "scope-pin-changed"} {
		t.Run(kind, func(t *testing.T) {
			f := newProtectedCollectionFixture(t)
			req := f.selection(t)
			if w := f.call(t, "maker", req); w.Code != 200 {
				t.Fatal(w.Code, w.Body)
			}
			switch kind {
			case "approval-withdrawn":
				f.approval = false
			case "site-revoked":
				f.grants["maker"][1].Revoked = true
			case "source-pin-changed":
				f.binding.SourceDigest = strings.Repeat("c", 64)
			case "scope-pin-changed":
				f.binding.Pin = "current-scope-policy-v2"
			}
			before := collectionTestJSON(t, f.versions)
			if w := f.call(t, "maker", req); w.Code != 403 || strings.Contains(w.Body.String(), `"fields"`) {
				t.Fatalf("cached authorization after %s: %d %s", kind, w.Code, w.Body)
			}
			f.assertReadOnly(t, before)
		})
	}
}

func TestProtectedCollectionRejectsStaleRepositorySourcePins(t *testing.T) {
	for _, kind := range []string{"revision", "digest"} {
		t.Run(kind, func(t *testing.T) {
			f := newProtectedCollectionFixture(t)
			req := f.selection(t)
			if kind == "revision" {
				f.versions[0].Revision = 2
			} else {
				// A new ordinary synthetic amount represents a repository version
				// that is no longer the source pin authorized by this registry.
				var changed Batch
				if err := json.Unmarshal(f.versions[0].Snapshot, &changed); err != nil {
					t.Fatal(err)
				}
				changed.Tables[0].Rows[0].Values["gross_wages"] = "101"
				f.versions[0].Snapshot = json.RawMessage(collectionTestJSON(t, changed))
			}
			before := collectionTestJSON(t, f.versions)
			if w := f.call(t, "maker", req); w.Code != 409 || f.resolverCalls != 0 {
				t.Fatalf("stale repository %s reached planning: %d %s", kind, w.Code, w.Body)
			}
			f.assertReadOnly(t, before)
		})
	}
}
