package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"interim-registers/access"
	"interim-registers/render"
	"interim-registers/storage"
)

// Application is an unwired, synthetic-only private preparation and optional
// collection-read slice. It has no production identity adapter, intake,
// publication, entitlement, or payment route.
type Application struct {
	Access           *access.Service
	DatasetAuthority DatasetAcceptanceAuthority
	Registry         ScopeRegistry
	Fence            CurrentFence
	Repository       VersionRepository
	Objects          storage.PrivateObjects
	Clock            func() time.Time
	Render           func(context.Context, render.Request) (render.Result, error)
	// Optional: nil leaves the protected collection-plan route denied. No live
	// identity, crosswalk or privacy integration is selected by this interface.
	CollectionScopes CollectionScopeResolver
}

// ScopeBinding is authoritative registry data, never decoded from a request.
// Pin must bind scope, source/mapping revision, policy/decision, purpose, complete
// inventory including transitive restricted dependencies, and renderer dependencies.
type ScopeBinding struct {
	Tenant, Organization, BatchID, Pin, SourceDigest string
	Sites                                            []string
	SourceRevision                                   int64
	Synthetic                                        bool
}
type ScopeRegistry interface {
	Resolve(context.Context, access.Principal, string) (ScopeBinding, error)
}

// CurrentFence must deny unknown/expired decisions and hold currentness across fn,
// including privacy, mandates, source/scope revisions and authorization revocation.
// A lookup followed by fn is NOT an implementation. Disclosure is bounded to one
// fully buffered artifact written inside the fence. Production coordination remains
// unimplemented; local test locks prove only this contract.
type CurrentFence interface {
	WithCurrent(context.Context, access.Principal, access.Action, ScopeBinding, func() error) error
}
type VersionRepository interface {
	Load(context.Context, string, int64) (storage.Version, error)
	Commit(context.Context, storage.Change) (int64, error)
}

var _ VersionRepository = (*storage.Repository)(nil)
var errApplication = errors.New("private operation denied or unavailable")

func NewHandler(a *Application) (http.Handler, error) {
	if a == nil || a.Access == nil || a.DatasetAuthority == nil || a.Registry == nil || a.Fence == nil || a.Repository == nil || a.Objects == nil || a.Clock == nil || a.Render == nil {
		return nil, errApplication
	}
	// Copy dependencies so changing the configuration struct cannot switch handlers.
	c := *a
	return http.HandlerFunc(c.serveHTTP), nil
}
func (a *Application) current(ctx context.Context, p access.Principal, action access.Action, b ScopeBinding, maker string, effect func(context.Context, storage.Scope) error) error {
	if !b.Synthetic || b.Tenant == "" || b.Organization == "" || b.BatchID == "" || b.Pin == "" || b.SourceDigest == "" || b.SourceRevision < 1 {
		return errApplication
	}
	return a.Fence.WithCurrent(ctx, p, action, b, func() error {
		sites := b.Sites
		if len(sites) == 0 {
			sites = []string{""}
		}
		for _, site := range sites {
			if err := a.Access.Authorize(ctx, p, action, access.Resource{Scope: access.Scope{Tenant: b.Tenant, Organization: b.Organization, Site: site}, CreatedBy: maker}, a.Clock()); err != nil {
				return err
			}
		}
		s := storage.Scope{Tenant: b.Tenant, Client: b.Organization, Actor: p.Subject(), OrganizationWide: len(b.Sites) == 0, AllowedSites: append([]string(nil), b.Sites...)}
		return effect(context.WithValue(context.WithValue(ctx, applicationBindingKey{}, b), applicationScopeKey{}, s), s)
	})
}
func (a *Application) serveHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	p, err := a.Access.Authenticate(r.Context(), r, a.Clock())
	if err != nil {
		http.Error(w, "Access denied", http.StatusUnauthorized)
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) != 4 || parts[0] != "api" || parts[1] != "batches" || r.URL.RawQuery != "" {
		http.Error(w, "Unsupported protected route", http.StatusNotFound)
		return
	}
	operation := parts[3]
	if operation == "collection-plan" && r.Method == "POST" {
		a.serveCollectionPlan(w, r, p, parts[2])
		return
	}
	if !(((operation == "prepare" || operation == "review" || operation == "accept-dataset") && r.Method == "POST") || ((operation == "preview.pdf" || operation == "dataset") && r.Method == "GET")) {
		http.Error(w, "Unsupported protected route", http.StatusNotFound)
		return
	}
	// No client-provided scope, actor, paid, approval, policy, or warning acknowledgement.
	if raw, e := io.ReadAll(io.LimitReader(r.Body, 2)); e != nil || len(raw) != 0 {
		http.Error(w, "Request body not supported", http.StatusBadRequest)
		return
	}
	b, err := a.Registry.Resolve(r.Context(), p, parts[2])
	if err != nil || b.BatchID != parts[2] {
		http.Error(w, "Access denied", http.StatusForbidden)
		return
	}
	if operation == "dataset" || operation == "accept-dataset" {
		err = a.dataset(r.Context(), p, b, operation == "accept-dataset", r.Header.Get("If-Match"), w)
	} else if operation == "prepare" {
		err = a.prepare(r.Context(), p, b, w)
	} else if operation == "review" {
		err = a.review(r.Context(), p, b, r.Header.Get("If-Match"), w)
	} else {
		err = a.preview(r.Context(), p, b, w)
	}
	if err != nil {
		status := 403
		if errors.Is(err, storage.ErrConflict) {
			status = 409
		}
		http.Error(w, "Private operation denied or unavailable", status)
	}
}

// prepare uses the actual storage version/CAS/artifact contract. It deliberately
// does not invent candidate/acceptance tables inside arbitrary document kinds.
func (a *Application) prepare(ctx context.Context, p access.Principal, b ScopeBinding, w http.ResponseWriter) error {
	var version storage.Version
	err := a.current(ctx, p, access.Edit, b, "", func(ctx context.Context, _ storage.Scope) error {
		var e error
		version, e = a.Repository.Load(ctx, b.BatchID, 0)
		return e
	})
	if err != nil {
		return err
	}
	var batch Batch
	if json.Unmarshal(version.Snapshot, &batch) != nil || batch.ID != b.BatchID || batch.ClientID != b.Organization {
		return errApplication
	}
	if len(batch.Outputs) > 0 {
		// A retry only returns an already verified immutable result, never rerenders.
		if !preparedPinsMatch(batch.Outputs[len(batch.Outputs)-1], b) {
			return storage.ErrConflict
		}
		return a.current(ctx, p, access.Edit, b, "", func(ctx context.Context, s storage.Scope) error {
			if _, e := a.artifact(ctx, s, version, batch.Outputs[len(batch.Outputs)-1], "pdf"); e != nil {
				return e
			}
			if _, e := a.artifact(ctx, s, version, batch.Outputs[len(batch.Outputs)-1], "xlsx"); e != nil {
				return e
			}
			reply(w, 200, map[string]any{"prepared": true, "statutory_release_allowed": false, "pdf_sha256": batch.Outputs[len(batch.Outputs)-1].PDFHash})
			return nil
		})
	}
	_, datasetDigest, approvalErr := canonicalReport(version, b)
	if approvalErr != nil || !canonicalAccepted(version, b, datasetDigest) {
		return storage.ErrConflict
	}
	scope := map[string]string{"client_id": b.Organization, "batch_id": b.BatchID, "period": batch.Period}
	raw, rows, err := preparationManifest(&batch, preparationRequest{render.SummaryTemplate, scope, false}, p.Subject(), "verified-synthetic-registry")
	if err != nil || len(batch.OutputBlockers) > 0 {
		return errApplication
	}
	// The summary renderer and its manifest receive only the permitted derivative
	// projection. Raw tables, filenames and supporting medical/source fields stay out.
	allowed := map[string]bool{"employee_id": true, "employee_name": true, "establishment": true, "period": true, "gross_wages": true, "attendance_days": true, "leave_days": true, "currency": true}
	for _, row := range rows {
		for k := range row {
			if !allowed[k] {
				delete(row, k)
			}
		}
	}
	var manifest map[string]json.RawMessage
	if json.Unmarshal(raw, &manifest) != nil {
		return errApplication
	}
	delete(manifest, "tables")
	manifest["rows"], _ = json.Marshal(rows)
	manifest["source_digest"], _ = json.Marshal(b.SourceDigest)
	manifest["admission_pin"], _ = json.Marshal(b.Pin)
	manifest["synthetic"], _ = json.Marshal(true)
	manifest["dataset_report_digest"], _ = json.Marshal(datasetDigest)
	raw, err = json.Marshal(manifest)
	if err != nil {
		return err
	}
	digest := hash(raw)
	generated := a.Clock().UTC().Format(time.RFC3339Nano)
	result, err := a.Render(ctx, render.Request{TemplateID: render.SummaryTemplate, ManifestHash: digest, GeneratedAt: generated, Scope: scope, Rows: rows})
	if err != nil || !validRenderedArtifacts(result) || len(result.PDF) > 32<<20 || len(result.XLSX) > 32<<20 {
		return errApplication
	}
	o := Output{Version: 1, SourceRevision: batch.Revision, TemplateID: render.SummaryTemplate, ManifestHash: digest, GeneratedAt: generated, PreparationStatus: "synthetic_private_prepared", ReviewStatus: "not_reviewed", Scope: scope, Manifest: raw, PDFHash: result.PDFSHA256, XLSXHash: result.XLSXSHA256, PDFSize: int64(len(result.PDF)), XLSXSize: int64(len(result.XLSX)), RendererManifest: result.Manifest}
	batch.Outputs = []Output{o}
	snapshot, err := json.Marshal(batch)
	if err != nil {
		return err
	}
	return a.current(ctx, p, access.Edit, b, "", func(ctx context.Context, s storage.Scope) error {
		artifacts := []storage.Artifact{}
		for _, v := range []struct {
			kind   string
			raw    []byte
			digest string
		}{{"pdf", result.PDF, result.PDFSHA256}, {"xlsx", result.XLSX, result.XLSXSHA256}} {
			key := fmt.Sprintf("private/%s/%s/%s/%s.%s", b.Tenant, b.Organization, b.BatchID, digest, v.kind)
			if err := a.Objects.PutIfAbsent(ctx, s, key, v.digest, int64(len(v.raw)), bytes.NewReader(v.raw)); err != nil {
				return err
			}
			artifacts = append(artifacts, storage.Artifact{ID: digest + "-" + v.kind, Kind: v.kind, SHA256: v.digest, ObjectKey: key, Size: int64(len(v.raw)), Metadata: json.RawMessage(`{"synthetic":true,"statutory_release_allowed":false}`)})
		}
		next := storage.Version{Snapshot: snapshot, Artifacts: artifacts}
		for _, kind := range []string{"pdf", "xlsx"} {
			if _, err := a.artifact(ctx, s, next, o, kind); err != nil {
				return err
			}
		}
		rev, err := a.Repository.Commit(ctx, storage.Change{BatchID: b.BatchID, ExpectedRevision: version.Revision, Snapshot: snapshot, Artifacts: artifacts, Review: json.RawMessage(`{"operation":"synthetic_private_prepare","statutory_release_allowed":false}`)})
		if err != nil {
			return err
		}
		reply(w, 201, map[string]any{"prepared": true, "revision": rev, "statutory_release_allowed": false, "pdf_sha256": o.PDFHash, "artifact_set_digest": artifactSetDigest(o)})
		return nil
	})
}
func (a *Application) artifact(ctx context.Context, s storage.Scope, v storage.Version, o Output, kind string) ([]byte, error) {
	var compact bytes.Buffer
	if json.Compact(&compact, o.Manifest) != nil || hash(compact.Bytes()) != o.ManifestHash {
		return nil, errApplication
	}
	expected := o.PDFHash
	expectedSize := o.PDFSize
	if kind == "xlsx" {
		expected = o.XLSXHash
		expectedSize = o.XLSXSize
	}
	for _, obj := range v.Artifacts {
		if obj.Kind == kind && obj.SHA256 == expected && obj.ID == o.ManifestHash+"-"+kind {
			if obj.Size <= 0 || obj.Size > 32<<20 || obj.Size != expectedSize {
				return nil, errApplication
			}
			reader, err := a.Objects.Open(ctx, s, obj.ObjectKey)
			if err != nil {
				return nil, err
			}
			defer reader.Close()
			raw, err := io.ReadAll(io.LimitReader(reader, obj.Size+1))
			if err != nil || int64(len(raw)) != obj.Size || hash(raw) != expected {
				return nil, errApplication
			}
			return raw, nil
		}
	}
	return nil, errApplication
}
func (a *Application) preview(ctx context.Context, p access.Principal, b ScopeBinding, w http.ResponseWriter) error {
	return a.current(ctx, p, access.Read, b, "", func(ctx context.Context, s storage.Scope) error {
		v, err := a.Repository.Load(ctx, b.BatchID, 0)
		if err != nil {
			return err
		}
		var batch Batch
		if json.Unmarshal(v.Snapshot, &batch) != nil || batch.ID != b.BatchID || batch.ClientID != b.Organization || len(batch.Outputs) != 1 {
			return errApplication
		}
		o := batch.Outputs[0]
		var pin struct {
			AdmissionPin string `json:"admission_pin"`
			SourceDigest string `json:"source_digest"`
		}
		if json.Unmarshal(o.Manifest, &pin) != nil || pin.AdmissionPin != b.Pin || pin.SourceDigest != b.SourceDigest {
			return errApplication
		}
		raw, err := a.artifact(ctx, s, v, o, "pdf")
		if err != nil {
			return err
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("X-Artifact-SHA256", o.PDFHash)
		_, err = w.Write(raw)
		return err
	})
}

func preparedPinsMatch(o Output, b ScopeBinding) bool {
	var pin struct {
		AdmissionPin string `json:"admission_pin"`
		SourceDigest string `json:"source_digest"`
		Actor        string `json:"acknowledgement_actor"`
	}
	return json.Unmarshal(o.Manifest, &pin) == nil && pin.AdmissionPin == b.Pin && pin.SourceDigest == b.SourceDigest && pin.Actor != "" && !o.LegalQualification
}
func artifactSetDigest(o Output) string {
	type representation struct {
		Format string `json:"format"`
		SHA256 string `json:"sha256"`
		Size   int64  `json:"size"`
	}
	raw, _ := json.Marshal(struct {
		Schema          string           `json:"schema"`
		Representations []representation `json:"representations"`
	}{"synthetic-artifact-set-v1", []representation{{"pdf", o.PDFHash, o.PDFSize}, {"xlsx", o.XLSXHash, o.XLSXSize}}})
	return hash(raw)
}

// This is an authenticated immutable review event on the existing repository,
// not the future dedicated ArtifactAcceptance/publication schema.
func (a *Application) review(ctx context.Context, p access.Principal, b ScopeBinding, match string, w http.ResponseWriter) error {
	var v storage.Version
	if err := a.current(ctx, p, access.Read, b, "", func(ctx context.Context, _ storage.Scope) error {
		var e error
		v, e = a.Repository.Load(ctx, b.BatchID, 0)
		return e
	}); err != nil {
		return err
	}
	var batch Batch
	if json.Unmarshal(v.Snapshot, &batch) != nil || batch.ID != b.BatchID || batch.ClientID != b.Organization || len(batch.Outputs) != 1 {
		return errApplication
	}
	o := &batch.Outputs[0]
	if !preparedPinsMatch(*o, b) || match != `"`+artifactSetDigest(*o)+`"` {
		return errApplication
	}
	var pin struct {
		Actor string `json:"acknowledgement_actor"`
	}
	if json.Unmarshal(o.Manifest, &pin) != nil {
		return errApplication
	}
	return a.current(ctx, p, access.Approve, b, pin.Actor, func(ctx context.Context, s storage.Scope) error {
		for _, kind := range []string{"pdf", "xlsx"} {
			if _, e := a.artifact(ctx, s, v, *o, kind); e != nil {
				return e
			}
		}
		if len(o.Reviews) > 0 {
			reply(w, 200, map[string]any{"reviewed": true, "artifact_set_digest": artifactSetDigest(*o), "statutory_release_allowed": false})
			return nil
		}
		o.Reviews = append(o.Reviews, ReviewEvent{Decision: "synthetic_exact_artifacts_accepted", Actor: p.Subject(), At: a.Clock().UTC().Format(time.RFC3339Nano)})
		o.ReviewStatus = "synthetic_exact_artifacts_accepted"
		snapshot, e := json.Marshal(batch)
		if e != nil {
			return e
		}
		review, _ := json.Marshal(map[string]string{"operation": "synthetic_exact_artifacts_accepted", "artifact_set_digest": artifactSetDigest(*o), "manifest_digest": o.ManifestHash})
		_, e = a.Repository.Commit(ctx, storage.Change{BatchID: b.BatchID, ExpectedRevision: v.Revision, Snapshot: snapshot, Artifacts: v.Artifacts, Review: review})
		if e != nil {
			return e
		}
		reply(w, 201, map[string]any{"reviewed": true, "artifact_set_digest": artifactSetDigest(*o), "statutory_release_allowed": false})
		return nil
	})
}
