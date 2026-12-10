package main

// This optional protected route is a synthetic read-only integration. All scope,
// crosswalk and privacy implementations remain injected; none is production wiring.
import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"reflect"
	"sort"
	"strings"

	"interim-registers/access"
	cp "interim-registers/internal/collectionplan"
	"interim-registers/storage"
)

const CollectionPlanningPurpose = "synthetic_collection_planning"
const CollectionProjectionVersion = "collection-field-status-counts-v1"
const CollectionProjectionFlow = "collection_private_http_response"

var collectionProjectionFields = []string{"collection.field_keys", "collection.status_counts"}

// Each physical source row must have exactly one authoritative entity/site
// crosswalk entry. Source establishment labels are never membership or site proof.
type CollectionRowScope struct {
	TableID  string `json:"table_id"`
	Row      int    `json:"row"`
	EntityID string `json:"entity_id"`
	SiteID   string `json:"site_id"`
}
type CollectionScopeBinding struct {
	Tenant, Organization, BatchID, ScopePin, SourceDigest, CrosswalkVersion string
	SourceRevision                                                          int64
	Rows                                                                    []CollectionRowScope
	PrivacyVersion                                                          PrivacyVersionRef
}

// ResolveCollection must resolve the complete crosswalk under the SAME current
// lease as the supplied binding, from trusted retained source evidence. It may
// neither trust request claims nor infer canonical IDs from uploaded labels.
type CollectionScopeResolver interface {
	ResolveCollection(context.Context, access.Principal, ScopeBinding) (CollectionScopeBinding, error)
}

// CollectionScopeDigest defines the content binding required by PrivacyVersion.
// A scope/policy pin is checked separately; no selected identity/provider is implied.
func CollectionScopeDigest(b CollectionScopeBinding) string {
	rows := append([]CollectionRowScope(nil), b.Rows...)
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].TableID != rows[j].TableID {
			return rows[i].TableID < rows[j].TableID
		}
		return rows[i].Row < rows[j].Row
	})
	raw, _ := json.Marshal(struct {
		Tenant, Organization, BatchID, SourceDigest, CrosswalkVersion string
		SourceRevision                                                int64
		Rows                                                          []CollectionRowScope
	}{b.Tenant, b.Organization, b.BatchID, b.SourceDigest, b.CrosswalkVersion, b.SourceRevision, rows})
	return hash(raw)
}
func CollectionProjectionRef(b ScopeBinding) PrivacyVersionRef {
	raw, _ := json.Marshal(struct{ Version, Purpose, ScopePin, SourceDigest string }{CollectionProjectionVersion, CollectionPlanningPurpose, b.Pin, b.SourceDigest})
	return PrivacyVersionRef{ID: "collection-projection:" + b.BatchID, Revision: b.SourceRevision, Digest: hash(raw)}
}

type protectedCollectionRequest struct {
	Catalog                   cp.Pin   `json:"catalog"`
	SelectedPacks             []cp.Pin `json:"selected_packs"`
	ExpectedSourceRevision    *int64   `json:"expected_source_revision"`
	ExpectedBatchRevision     *int     `json:"expected_batch_revision"`
	ExpectedValidationVersion *int     `json:"expected_validation_version"`
}
type collectionStatusCounts struct {
	Confirmed  int `json:"confirmed"`
	Missing    int `json:"missing"`
	Invalid    int `json:"invalid"`
	Unmapped   int `json:"unmapped"`
	Unverified int `json:"unverified"`
	Cached     int `json:"cached"`
}
type protectedCollectionField struct {
	FieldID      string                 `json:"field_id"`
	StatusCounts collectionStatusCounts `json:"status_counts"`
}
type protectedCollectionProjection struct {
	Schema                string                     `json:"schema"`
	TestOnly              bool                       `json:"test_only"`
	LegallyQualified      bool                       `json:"legally_qualified"`
	Generatable           bool                       `json:"generatable"`
	PopulationComplete    bool                       `json:"population_complete"`
	LegalDenominatorKnown bool                       `json:"legal_denominator_known"`
	Catalog               cp.Pin                     `json:"catalog"`
	Fields                []protectedCollectionField `json:"fields"`
}

type collectionPrivacyKey struct{}
type collectionPrivacyRequirement struct {
	verified   bool
	projection PrivacyVersionRef
	versions   map[PrivacyVersionRef]PrivacyVersion
}

// JSON duplicate keys are rejected at every nesting level before typed decoding.
func collectionUniqueJSON(raw []byte) bool {
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var value func(int) bool
	value = func(depth int) bool {
		if depth > 24 {
			return false
		}
		token, err := d.Token()
		if err != nil {
			return false
		}
		delimiter, ok := token.(json.Delim)
		if !ok {
			return true
		}
		switch delimiter {
		case '{':
			seen := map[string]bool{}
			for d.More() {
				key, err := d.Token()
				name, ok := key.(string)
				if err != nil || !ok || seen[name] {
					return false
				}
				seen[name] = true
				if !value(depth + 1) {
					return false
				}
			}
			end, err := d.Token()
			return err == nil && end == json.Delim('}')
		case '[':
			for d.More() {
				if !value(depth + 1) {
					return false
				}
			}
			end, err := d.Token()
			return err == nil && end == json.Delim(']')
		default:
			return false
		}
	}
	if !value(0) {
		return false
	}
	_, err := d.Token()
	return err == io.EOF
}
func (a *Application) serveCollectionPlan(w http.ResponseWriter, r *http.Request, p access.Principal, batchID string) {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 16<<10))
	var req protectedCollectionRequest
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if err != nil || !collectionUniqueJSON(raw) || d.Decode(&req) != nil || req.ExpectedSourceRevision == nil || *req.ExpectedSourceRevision < 1 || req.ExpectedBatchRevision == nil || *req.ExpectedBatchRevision < 1 || req.ExpectedValidationVersion == nil || *req.ExpectedValidationVersion < 0 {
		http.Error(w, "Invalid protected collection request", http.StatusBadRequest)
		return
	}
	cat := syntheticCollectionCatalog()
	available := map[cp.Pin]bool{}
	for _, pack := range cat.Packs {
		available[pack.Pin] = true
	}
	seen := map[cp.Pin]bool{}
	if req.Catalog != cat.Pin || len(req.SelectedPacks) == 0 || len(req.SelectedPacks) > len(cat.Packs) {
		http.Error(w, "Current synthetic catalog and pack selection required", http.StatusConflict)
		return
	}
	for _, pin := range req.SelectedPacks {
		if !available[pin] || seen[pin] {
			http.Error(w, "Current synthetic catalog and pack selection required", http.StatusConflict)
			return
		}
		seen[pin] = true
	}
	sort.Slice(req.SelectedPacks, func(i, j int) bool { return req.SelectedPacks[i].ID < req.SelectedPacks[j].ID })
	b, err := a.Registry.Resolve(r.Context(), p, batchID)
	if err != nil || b.BatchID != batchID || a.CollectionScopes == nil {
		http.Error(w, "Private operation denied or unavailable", http.StatusForbidden)
		return
	}
	requirement := &collectionPrivacyRequirement{}
	ctx := context.WithValue(r.Context(), collectionPrivacyKey{}, requirement)
	written := false
	err = a.current(ctx, p, access.Read, b, "", func(ctx context.Context, _ storage.Scope) error {
		if !requirement.verified {
			return errApplication
		}
		if *req.ExpectedSourceRevision != b.SourceRevision {
			return storage.ErrConflict
		}
		// SourceRevision selects the immutable source version, not the latest review
		// commit. The exact bytes must agree with the registry's current source pin.
		version, e := a.Repository.Load(ctx, b.BatchID, b.SourceRevision)
		if e != nil {
			return e
		}
		if version.Revision != b.SourceRevision || hash(version.Snapshot) != b.SourceDigest {
			return storage.ErrConflict
		}
		var batch Batch
		if json.Unmarshal(version.Snapshot, &batch) != nil || batch.ID != b.BatchID || batch.ClientID != b.Organization || !validPeriod(batch.Period) || !collectionSourceRowsWithinLimit(&batch) {
			return errApplication
		}
		if batch.Revision != *req.ExpectedBatchRevision || batch.ValidationVersion != *req.ExpectedValidationVersion {
			return storage.ErrConflict
		}
		resolverBinding := b
		resolverBinding.Sites = append([]string(nil), b.Sites...)
		resolved, e := a.CollectionScopes.ResolveCollection(ctx, p, resolverBinding)
		if e != nil {
			return errApplication
		}
		targets, e := validateCollectionScope(b, &batch, resolved, requirement)
		if e != nil {
			return e
		}
		request, _, e := assembleCollectionRequest(b.Organization, collectionPublicRequest{Catalog: req.Catalog, SelectedPacks: req.SelectedPacks, Period: batch.Period}, &batch)
		if e != nil {
			return errApplication
		}
		remap := func(target cp.Target) (cp.Target, error) {
			s, ok := targets[target.Scope.EstablishmentID]
			if !ok {
				return cp.Target{}, errApplication
			}
			target.Scope = s
			return target, nil
		}
		for i := range request.Targets {
			request.Targets[i], e = remap(request.Targets[i])
			if e != nil {
				return e
			}
		}
		for i := range request.Fields {
			request.Fields[i].Key.Target, e = remap(request.Fields[i].Key.Target)
			if e != nil {
				return e
			}
		}
		for i := range request.Populations {
			request.Populations[i].Target, e = remap(request.Populations[i].Target)
			if e != nil {
				return e
			}
		}
		for i := range request.Assessments {
			request.Assessments[i].Target, e = remap(request.Assessments[i].Target)
			if e != nil {
				return e
			}
		}
		// Preserve internal snapshot semantics across selection, source and policy
		// changes. No source values, record identifiers or this hash are disclosed.
		pin, e := json.Marshal(struct {
			Request    cp.Request
			Binding    ScopeBinding
			Crosswalk  PrivacyVersionRef
			Projection string
		}{request, b, resolved.PrivacyVersion, CollectionProjectionVersion})
		if e != nil {
			return errApplication
		}
		request.SnapshotID = hash(pin)
		plan, e := cp.Build(request)
		if e != nil {
			return errApplication
		}
		projection, e := projectCollectionCounts(plan, request)
		if e != nil {
			return e
		}
		encoded, e := json.Marshal(projection)
		if e != nil || len(encoded) > 64<<10 || ctx.Err() != nil {
			return errApplication
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		written = true
		_, e = w.Write(append(encoded, '\n'))
		return e // disclosure remains INSIDE the lease
	})
	if err != nil && !written {
		status := 403
		if errors.Is(err, storage.ErrConflict) {
			status = 409
		}
		http.Error(w, "Private operation denied or unavailable", status)
	}
}

func validateCollectionScope(b ScopeBinding, batch *Batch, c CollectionScopeBinding, privacy *collectionPrivacyRequirement) (map[string]cp.Scope, error) {
	if c.Tenant != b.Tenant || c.Organization != b.Organization || c.BatchID != b.BatchID || c.ScopePin != b.Pin || c.SourceDigest != b.SourceDigest || c.SourceRevision != b.SourceRevision || strings.TrimSpace(c.CrosswalkVersion) == "" || c.PrivacyVersion.ID == "" || c.PrivacyVersion.Revision < 1 || c.PrivacyVersion.Digest != CollectionScopeDigest(c) {
		return nil, errApplication
	}
	if !collectionPrivacyDepends(privacy, privacy.projection, c.PrivacyVersion, map[PrivacyVersionRef]bool{}) {
		return nil, errApplication
	}
	known := map[collectionSourceCell]CollectionRowScope{}
	for _, row := range c.Rows {
		key := collectionSourceCell{row.TableID, row.Row}
		if row.TableID == "" || row.Row < 1 || !scopeRE.MatchString(row.EntityID) || !scopeRE.MatchString(row.SiteID) {
			return nil, errApplication
		}
		if _, ok := known[key]; ok {
			return nil, errApplication
		}
		known[key] = row
	}
	if len(known) == 0 || len(known) > 20000 {
		return nil, errApplication
	}
	allowed := map[string]bool{}
	for _, site := range b.Sites {
		if !scopeRE.MatchString(site) || allowed[site] {
			return nil, errApplication
		}
		allowed[site] = true
	}
	if len(allowed) == 0 {
		return nil, errApplication
	}
	targets := map[string]cp.Scope{}
	canonicalLabels := map[cp.Scope]string{}
	sites := map[string]bool{}
	seen := map[collectionSourceCell]bool{}
	tableIDs := map[string]bool{}
	for _, table := range batch.Tables {
		if table.ID == "" || tableIDs[table.ID] {
			return nil, errApplication
		}
		tableIDs[table.ID] = true
		for _, row := range table.Rows {
			key := collectionSourceCell{table.ID, row.RowNumber}
			resolved, ok := known[key]
			if !ok || seen[key] || !allowed[resolved.SiteID] {
				return nil, errApplication
			}
			seen[key] = true
			sites[resolved.SiteID] = true
			label := ""
			matches := 0
			for source, field := range table.Mappings {
				if field == "establishment" {
					label = row.Values[source]
					matches++
				}
			}
			if matches != 1 || !validSourceIdentifier(label) || strings.TrimSpace(label) == "" {
				return nil, errApplication
			}
			target := cp.Scope{TenantID: b.Tenant, ClientID: b.Organization, EntityID: resolved.EntityID, EstablishmentID: resolved.SiteID}
			if previous, ok := targets[label]; ok && previous != target {
				return nil, errApplication
			}
			if previous, ok := canonicalLabels[target]; ok && previous != label {
				return nil, errApplication
			}
			targets[label] = target
			canonicalLabels[target] = label
		}
	}
	if len(seen) != len(known) || len(sites) != len(allowed) {
		return nil, errApplication
	}
	return targets, nil
}
func collectionPrivacyDepends(p *collectionPrivacyRequirement, from, want PrivacyVersionRef, seen map[PrivacyVersionRef]bool) bool {
	if seen[from] {
		return false
	}
	seen[from] = true
	v, ok := p.versions[from]
	if !ok {
		return false
	}
	if from == want {
		return true
	}
	for _, dep := range v.Dependencies {
		if collectionPrivacyDepends(p, dep, want, seen) {
			return true
		}
	}
	return false
}
func projectCollectionCounts(plan cp.Plan, request cp.Request) (protectedCollectionProjection, error) {
	out := protectedCollectionProjection{Schema: CollectionProjectionVersion, TestOnly: true, Catalog: plan.Catalog, Fields: []protectedCollectionField{}}
	selected := map[string]bool{}
	for _, column := range plan.TemplateColumns {
		if column.GrainID != "monthly" {
			return out, errApplication
		}
		selected[column.FieldID] = true
	}
	allowed := map[string]bool{}
	for _, field := range syntheticCollectionCatalog().Fields {
		allowed[field.ID] = true
	}
	counts := map[string]collectionStatusCounts{}
	for field := range selected {
		if !allowed[field] {
			return out, errApplication
		}
		counts[field] = collectionStatusCounts{}
	}
	for _, field := range request.Fields {
		if !selected[field.Key.FieldID] {
			continue
		}
		c := counts[field.Key.FieldID]
		switch field.State {
		case cp.Confirmed:
			c.Confirmed++
		case cp.Missing:
			c.Missing++
		case cp.Invalid:
			c.Invalid++
		case cp.Unmapped:
			c.Unmapped++
		case cp.Unverified:
			c.Unverified++
		case cp.Cached:
			c.Cached++
		default:
			return out, errApplication
		}
		counts[field.Key.FieldID] = c
	}
	keys := []string{}
	for field := range counts {
		keys = append(keys, field)
	}
	sort.Strings(keys)
	for _, field := range keys {
		out.Fields = append(out.Fields, protectedCollectionField{field, counts[field]})
	}
	// Uploaded source accounting is never a complete-workforce statement.
	return out, nil
}

// Called only by PolicyCurrentFence under its authoritative privacy lease. The
// collection projection must have its own exact classified inventory and flow;
// preparation-only/source-only permission cannot authorize this endpoint.
func checkCollectionPrivacy(ctx context.Context, b ScopeBinding, s PrivacySnapshot, f *PolicyCurrentFence) (*collectionPrivacyRequirement, error) {
	requirement, _ := ctx.Value(collectionPrivacyKey{}).(*collectionPrivacyRequirement)
	if requirement == nil {
		return nil, nil
	}
	if f.Evaluator.Classify == nil {
		return nil, errApplication
	}
	expected := CollectionProjectionRef(b)
	root := false
	for _, ref := range s.Roots {
		root = root || ref == expected
	}
	if !root {
		return nil, errApplication
	}
	versions := map[PrivacyVersionRef]PrivacyVersion{}
	for _, v := range s.Versions {
		if v.Resource.Privacy.Purpose != CollectionPlanningPurpose {
			return nil, errApplication
		}
		versions[v.Ref] = v
	}
	projection, ok := versions[expected]
	if !ok {
		return nil, errApplication
	}
	inventory, err := f.Evaluator.Classify(projection.Resource)
	if err != nil {
		return nil, errApplication
	}
	fields := append([]string(nil), inventory.Fields...)
	sort.Strings(fields)
	if !reflect.DeepEqual(fields, collectionProjectionFields) {
		return nil, errApplication
	}
	flow := false
	for _, id := range inventory.FlowIDs {
		flow = flow || id == CollectionProjectionFlow
	}
	if !flow {
		return nil, errApplication
	}
	requirement.projection = expected
	requirement.versions = versions
	if !collectionPrivacyDepends(requirement, expected, s.Source, map[PrivacyVersionRef]bool{}) {
		return nil, errApplication
	}
	return requirement, nil
}
