package main

// Named templates are development-only, client-scoped reviewed rules. ClientID
// is an existing stable identifier, never a display name or proof of identity.
// The caller holds the development store lock and uses its rollback/save boundary.
import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

type NamedTemplateReference struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
}

type NamedMappingTemplateVersion struct {
	NamedTemplateReference
	ClientID                   string           `json:"client_id"`
	DisplayName                string           `json:"display_name"`
	Bindings                   []ProfileBinding `json:"bindings"`
	Grain                      string           `json:"grain"`
	Collapse                   bool             `json:"collapse_repeated_payroll"`
	HeaderStructure            string           `json:"header_structure_fingerprint"`
	UnitFingerprint            string           `json:"unit_fingerprint"`
	StructuralFingerprint      string           `json:"structural_schema_fingerprint"`
	SourceKind                 string           `json:"source_kind,omitempty"`
	NumericPolicy              string           `json:"numeric_policy"`
	SchemaVersion              string           `json:"schema_version"`
	OriginBatch                string           `json:"origin_batch_id"`
	OriginTable                string           `json:"origin_table_id"`
	OriginRevision             int              `json:"origin_revision"`
	SourceSelectionFingerprint string           `json:"source_selection_fingerprint"`
	CreatedAt                  string           `json:"created_at"`
	ParentVersion              int              `json:"parent_version,omitempty"`
	RestoredFromVersion        int              `json:"restored_from_version,omitempty"`
	SchemaOnly                 bool             `json:"schema_only"`
}

type NamedTemplateStore map[string][]NamedMappingTemplateVersion

type NamedTemplateAction struct {
	Mode                    string `json:"mode"`
	DisplayName             string `json:"display_name,omitempty"`
	TemplateID              string `json:"template_id,omitempty"`
	ExpectedTemplateVersion *int   `json:"expected_template_version,omitempty"`
	ReviewChangedFormat     bool   `json:"review_changed_format,omitempty"`
}

type NamedTemplateInput struct {
	Table     Table
	Reference *NamedTemplateReference
	Action    *NamedTemplateAction
}

type NamedTemplateResult struct {
	Origin *NamedTemplateReference
	Saved  *NamedTemplateReference
}

type NamedTemplateCommit struct {
	Store   NamedTemplateStore
	Results map[string]NamedTemplateResult
}

type NamedTemplateComparison struct {
	NamedTemplateReference
	DisplayName                string            `json:"display_name"`
	Compatible                 bool              `json:"compatible"`
	ReviewRequired             bool              `json:"review_required"`
	Reasons                    []string          `json:"reasons"`
	AddedHeaders               []string          `json:"added_headers"`
	MissingHeaders             []string          `json:"missing_headers"`
	HeaderStructureChanged     bool              `json:"header_structure_changed"`
	UnitsChanged               bool              `json:"units_changed"`
	SourceKindChanged          bool              `json:"source_kind_changed"`
	NumericPolicyChanged       bool              `json:"numeric_policy_changed"`
	Mappings                   map[string]string `json:"mappings,omitempty"`
	Grain                      string            `json:"grain"`
	Collapse                   bool              `json:"collapse_repeated_payroll"`
	NumericPolicy              string            `json:"numeric_policy"`
	SourceSelectionFingerprint string            `json:"source_selection_fingerprint"`
}

type namedTemplateError struct {
	status        int
	code, message string
}

func (e *namedTemplateError) Error() string { return e.message }
func templateError(status int, code, message string) error {
	return &namedTemplateError{status, code, message}
}
func replyNamedTemplateError(w http.ResponseWriter, err error) {
	if e, ok := err.(*namedTemplateError); ok {
		reply(w, e.status, map[string]string{"error": e.message, "code": e.code})
		return
	}
	fail(w, 500, "Named template operation failed")
}

func cloneNamedTemplate(p NamedMappingTemplateVersion) NamedMappingTemplateVersion {
	p.Bindings = append([]ProfileBinding(nil), p.Bindings...)
	return p
}
func cloneNamedTemplateStore(s NamedTemplateStore) NamedTemplateStore {
	next := NamedTemplateStore{}
	for key, versions := range s {
		next[key] = make([]NamedMappingTemplateVersion, len(versions))
		for i, p := range versions {
			next[key][i] = cloneNamedTemplate(p)
		}
	}
	return next
}
func namedTemplateHead(s NamedTemplateStore, client, templateID string) (NamedMappingTemplateVersion, error) {
	versions := s[templateID]
	if len(versions) == 0 {
		return NamedMappingTemplateVersion{}, templateError(404, "TEMPLATE_NOT_FOUND", "Template not found for this client")
	}
	p := versions[len(versions)-1]
	if p.ID != templateID || p.ClientID != client {
		return NamedMappingTemplateVersion{}, templateError(404, "TEMPLATE_NOT_FOUND", "Template not found for this client")
	}
	return cloneNamedTemplate(p), nil
}
func namedTemplateName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || !utf8.ValidString(name) || utf8.RuneCountInString(name) > 120 {
		return "", templateError(400, "INVALID_TEMPLATE_NAME", "Enter a template display name of 1–120 characters")
	}
	for _, r := range name {
		if unicode.IsControl(r) {
			return "", templateError(400, "INVALID_TEMPLATE_NAME", "Template names cannot contain control characters")
		}
	}
	return name, nil
}
func namedTemplateSourceFingerprint(t Table) string {
	if t.SourceSelectionFingerprint != "" {
		return t.SourceSelectionFingerprint
	}
	return t.Fingerprint
}

func compareNamedTemplate(p NamedMappingTemplateVersion, t Table) NamedTemplateComparison {
	c := NamedTemplateComparison{NamedTemplateReference: p.NamedTemplateReference, DisplayName: p.DisplayName, ReviewRequired: true, Reasons: []string{}, AddedHeaders: []string{}, MissingHeaders: []string{}, Grain: p.Grain, Collapse: p.Collapse, NumericPolicy: p.NumericPolicy, SourceSelectionFingerprint: namedTemplateSourceFingerprint(t)}
	labels, unambiguous := semanticLabels(t)
	current := map[string]bool{}
	for _, v := range labels {
		current[v] = true
	}
	previous := map[string]string{}
	for _, b := range p.Bindings {
		previous[labelKey(b.Label)] = b.Target
	}
	if !unambiguous {
		c.Reasons = append(c.Reasons, "Blank, duplicate or headerless columns require fresh semantic mapping; positional reuse is unavailable.")
	}
	for _, b := range p.Bindings {
		if !current[labelKey(b.Label)] {
			c.MissingHeaders = append(c.MissingHeaders, b.Label)
		}
	}
	for _, col := range profileColumns(t) {
		if _, ok := previous[labelKey(col.Label)]; !ok {
			c.AddedHeaders = append(c.AddedHeaders, col.Label)
		}
	}
	if len(c.MissingHeaders) > 0 || len(c.AddedHeaders) > 0 {
		c.Reasons = append(c.Reasons, "Source headers changed; review missing, new or renamed fields.")
	}
	c.HeaderStructureChanged = p.HeaderStructure != headerStructure(t)
	c.UnitsChanged = p.UnitFingerprint != unitFingerprint(t)
	c.SourceKindChanged = p.SourceKind != t.SourceKind
	c.NumericPolicyChanged = p.NumericPolicy != profilePolicy || p.SchemaVersion != "canonical-schema-v1"
	if c.HeaderStructureChanged {
		c.Reasons = append(c.Reasons, "Header mode or multi-row header structure changed.")
	}
	if c.UnitsChanged {
		c.Reasons = append(c.Reasons, "Source numeric units, cell formats, cell types or date system changed.")
	}
	if c.SourceKindChanged {
		c.Reasons = append(c.Reasons, "Source format changed; review the new source evidence.")
	}
	if c.NumericPolicyChanged {
		c.Reasons = append(c.Reasons, "Saved numeric policy or canonical schema is no longer current.")
	}
	c.Compatible = unambiguous && len(c.AddedHeaders) == 0 && len(c.MissingHeaders) == 0 && !c.HeaderStructureChanged && !c.UnitsChanged && !c.SourceKindChanged && !c.NumericPolicyChanged
	if c.Compatible {
		c.Mappings = map[string]string{}
		for _, col := range profileColumns(t) {
			c.Mappings[col.Key] = previous[labelKey(col.Label)]
		}
		c.Reasons = append(c.Reasons, "Review every field, row frequency and numeric unit for this source. Applying this template creates a draft only.")
	}
	return c
}

func validateNamedTemplateDraft(t Table) error {
	if _, ok := semanticLabels(t); !ok {
		return templateError(400, "AMBIGUOUS_TEMPLATE_HEADERS", "Reusable templates require unique, nonblank semantic headers; review this source manually")
	}
	if t.Grain != "daily" && t.Grain != "monthly" && !(t.TemplateOnly && t.Grain == "") {
		return templateError(400, "INVALID_TEMPLATE_GRAIN", "Declare daily or monthly row frequency for populated sources")
	}
	known := map[string]bool{}
	targets := map[string]bool{}
	valid := map[string]bool{}
	for _, v := range fields {
		valid[v] = true
	}
	for _, h := range t.Headers {
		known[h] = true
		if _, ok := t.Mappings[h]; !ok {
			return templateError(400, "UNREVIEWED_TEMPLATE_COLUMN", "Every source column needs a mapping or an explicit unmapped choice")
		}
	}
	for h, target := range t.Mappings {
		if !known[h] {
			return templateError(400, "UNKNOWN_TEMPLATE_COLUMN", "Template mapping references an unknown source column")
		}
		if target == "" {
			continue
		}
		if !valid[target] || targets[target] {
			return templateError(400, "INVALID_TEMPLATE_TARGET", "Template contains an unsupported or duplicate canonical field")
		}
		targets[target] = true
	}
	if len(known) == 0 {
		return templateError(400, "EMPTY_TEMPLATE", "A template needs reviewed source columns")
	}
	return nil
}

// prepareNamedTemplateCommit is a pure preflight. It never mutates the incoming
// collection, tables or historical versions. Integrate its result only after ALL
// batch table validation succeeds, then persist batch and templates together.
func prepareNamedTemplateCommit(client, batchID string, originRevision int, inputs []NamedTemplateInput, existing NamedTemplateStore) (NamedTemplateCommit, error) {
	plan := NamedTemplateCommit{Store: cloneNamedTemplateStore(existing), Results: map[string]NamedTemplateResult{}}
	if !scopeRE.MatchString(client) || batchID == "" || originRevision < 1 {
		return plan, templateError(400, "INVALID_TEMPLATE_SOURCE", "A stable client, batch and revision are required")
	}
	updatedIDs := map[string]bool{}
	for _, in := range inputs {
		t := in.Table
		if t.ID == "" {
			return plan, templateError(400, "INVALID_TEMPLATE_SOURCE", "A source table is required")
		}
		if _, seen := plan.Results[t.ID]; seen {
			return plan, templateError(400, "DUPLICATE_TEMPLATE_TABLE", "A table may occur only once in a mapping commit")
		}
		result := NamedTemplateResult{}
		if in.Reference != nil {
			p, err := namedTemplateHead(existing, client, in.Reference.ID)
			if err != nil {
				return plan, err
			}
			if p.Version != in.Reference.Version {
				return plan, templateError(409, "STALE_TEMPLATE_VERSION", "This template version is no longer current; refresh and review before retrying")
			}
			if !compareNamedTemplate(p, t).Compatible {
				return plan, templateError(409, "TEMPLATE_FORMAT_CHANGED", "The selected template does not match this source format; review fresh mappings")
			}
			ref := *in.Reference
			result.Origin = &ref
		}
		a := NamedTemplateAction{Mode: "none"}
		if in.Action != nil {
			a = *in.Action
		}
		if a.Mode == "" {
			a.Mode = "none"
		}
		if a.Mode == "none" {
			if a.TemplateID != "" || a.DisplayName != "" || a.ExpectedTemplateVersion != nil || a.ReviewChangedFormat {
				return plan, templateError(400, "INVALID_TEMPLATE_ACTION", "Use-without-change cannot include template update fields")
			}
			plan.Results[t.ID] = result
			continue
		}
		if a.Mode != "save_as_new" && a.Mode != "update_existing" {
			return plan, templateError(400, "INVALID_TEMPLATE_ACTION", "Choose no template change, save as new or update existing")
		}
		if err := validateNamedTemplateDraft(t); err != nil {
			return plan, err
		}
		name, err := namedTemplateName(a.DisplayName)
		if err != nil {
			return plan, err
		}
		templateID := a.TemplateID
		version, parent := 1, 0
		if a.Mode == "save_as_new" {
			if a.TemplateID != "" || a.ExpectedTemplateVersion != nil || a.ReviewChangedFormat {
				return plan, templateError(400, "INVALID_TEMPLATE_ACTION", "Save as new creates a new identity; omit existing template update fields")
			}
			for {
				templateID = id()
				if _, exists := plan.Store[templateID]; !exists {
					break
				}
			}
		} else {
			p, err := namedTemplateHead(existing, client, templateID)
			if err != nil {
				return plan, err
			}
			if a.ExpectedTemplateVersion == nil || *a.ExpectedTemplateVersion != p.Version {
				return plan, templateError(409, "STALE_TEMPLATE_VERSION", "Template changed; reload its history and review your update before retrying")
			}
			if updatedIDs[templateID] {
				return plan, templateError(409, "DUPLICATE_TEMPLATE_UPDATE", "One commit cannot update the same template from multiple source tables")
			}
			if in.Reference != nil && in.Reference.ID != templateID {
				return plan, templateError(400, "TEMPLATE_TARGET_MISMATCH", "Updating a different template requires clearing the applied template reference and reviewing manually")
			}
			if !compareNamedTemplate(p, t).Compatible && !a.ReviewChangedFormat {
				return plan, templateError(409, "TEMPLATE_FORMAT_REVIEW_REQUIRED", "The template format changed; review the differences and explicitly confirm this format update")
			}
			version, parent = p.Version+1, p.Version
			updatedIDs[templateID] = true
		}
		p := NamedMappingTemplateVersion{NamedTemplateReference: NamedTemplateReference{templateID, version}, ClientID: client, DisplayName: name, Bindings: profileBindings(t), Grain: t.Grain, Collapse: t.Collapse, HeaderStructure: headerStructure(t), UnitFingerprint: unitFingerprint(t), StructuralFingerprint: structuralSchemaFingerprint(t), SourceKind: t.SourceKind, NumericPolicy: profilePolicy, SchemaVersion: "canonical-schema-v1", OriginBatch: batchID, OriginTable: t.ID, OriginRevision: originRevision, SourceSelectionFingerprint: namedTemplateSourceFingerprint(t), CreatedAt: now(), ParentVersion: parent, SchemaOnly: t.TemplateOnly}
		versions := append([]NamedMappingTemplateVersion(nil), plan.Store[templateID]...)
		plan.Store[templateID] = append(versions, p)
		ref := p.NamedTemplateReference
		result.Saved = &ref
		plan.Results[t.ID] = result
	}
	return plan, nil
}

func restoreNamedTemplate(existing NamedTemplateStore, client, templateID string, expected *int, sourceVersion int) (NamedTemplateStore, NamedMappingTemplateVersion, error) {
	p, err := namedTemplateHead(existing, client, templateID)
	if err != nil {
		return nil, p, err
	}
	if expected == nil || *expected != p.Version {
		return nil, p, templateError(409, "STALE_TEMPLATE_VERSION", "Template changed; reload history before restoring a version")
	}
	var source *NamedMappingTemplateVersion
	for _, v := range existing[templateID] {
		if v.Version == sourceVersion && v.ID == templateID && v.ClientID == client {
			copied := cloneNamedTemplate(v)
			source = &copied
			break
		}
	}
	if source == nil {
		return nil, p, templateError(404, "TEMPLATE_VERSION_NOT_FOUND", "Template version not found for this client")
	}
	source.Version = p.Version + 1
	source.ParentVersion = p.Version
	source.RestoredFromVersion = sourceVersion
	source.CreatedAt = now()
	next := cloneNamedTemplateStore(existing)
	next[templateID] = append(next[templateID], *source)
	return next, cloneNamedTemplate(*source), nil
}

func decodeNamedTemplateRequest(r *http.Request, dst any) error {
	d := json.NewDecoder(io.LimitReader(r.Body, (1<<20)+1))
	d.DisallowUnknownFields()
	if err := d.Decode(dst); err != nil {
		return templateError(400, "INVALID_TEMPLATE_REQUEST", "Invalid template request")
	}
	var extra any
	if err := d.Decode(&extra); err != io.EOF {
		return templateError(400, "INVALID_TEMPLATE_REQUEST", "One template request object is required")
	}
	return nil
}

func namedTemplateSource(batches map[string]*Batch, client, batchID, tableID string) (*Batch, Table, error) {
	b := batches[batchID]
	if b == nil || b.ClientID != client {
		return nil, Table{}, templateError(404, "TEMPLATE_SOURCE_NOT_FOUND", "Source batch not found for this client")
	}
	for _, t := range b.Tables {
		if t.ID == tableID {
			return b, t, nil
		}
	}
	return nil, Table{}, templateError(404, "TEMPLATE_SOURCE_NOT_FOUND", "Source table not found for this client")
}

// Must be called from handler after its mutex and rollback snapshot are installed.
// No source rows/samples are returned or stored in this template collection.
func namedTemplateRoute(w http.ResponseWriter, r *http.Request, templates *NamedTemplateStore, batches map[string]*Batch) {
	client := r.URL.Query().Get("client_id")
	if !scopeRE.MatchString(client) {
		fail(w, 400, "Explicit development client_id required")
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 2 || parts[0] != "api" || parts[1] != "mapping-templates" {
		fail(w, 404, "Not found")
		return
	}
	if len(parts) == 2 && r.Method == "GET" {
		list := []NamedMappingTemplateVersion{}
		for templateID := range *templates {
			if p, err := namedTemplateHead(*templates, client, templateID); err == nil {
				list = append(list, p)
			}
		}
		sort.Slice(list, func(i, j int) bool {
			if list[i].DisplayName == list[j].DisplayName {
				return list[i].ID < list[j].ID
			}
			return list[i].DisplayName < list[j].DisplayName
		})
		reply(w, 200, map[string]any{"templates": list, "mode": "synthetic-development"})
		return
	}
	if len(parts) == 3 && parts[2] == "from-source" && r.Method == "POST" {
		var req struct {
			BatchID                    string               `json:"batch_id"`
			TableID                    string               `json:"table_id"`
			ExpectedRevision           *int                 `json:"expected_revision"`
			SourceSelectionFingerprint string               `json:"source_selection_fingerprint"`
			Mappings                   map[string]string    `json:"mappings"`
			Grain                      string               `json:"grain"`
			Collapse                   bool                 `json:"collapse_repeated_payroll"`
			ReviewConfirmed            bool                 `json:"review_confirmed"`
			Action                     *NamedTemplateAction `json:"template_action"`
		}
		if err := decodeNamedTemplateRequest(r, &req); err != nil {
			replyNamedTemplateError(w, err)
			return
		}
		b, t, err := namedTemplateSource(batches, client, req.BatchID, req.TableID)
		if err != nil {
			replyNamedTemplateError(w, err)
			return
		}
		if req.ExpectedRevision == nil || *req.ExpectedRevision != b.Revision {
			replyNamedTemplateError(w, templateError(409, "STALE_BATCH_REVISION", "Source batch changed; reload and review the source before saving a template"))
			return
		}
		if !t.TemplateOnly {
			replyNamedTemplateError(w, templateError(400, "USE_MAPPING_COMMIT", "Save templates for populated sources with the reviewed batch mapping commit"))
			return
		}
		if !req.ReviewConfirmed || req.SourceSelectionFingerprint == "" || req.SourceSelectionFingerprint != namedTemplateSourceFingerprint(t) {
			replyNamedTemplateError(w, templateError(409, "TEMPLATE_SOURCE_REVIEW_REQUIRED", "Review the current source selection before saving its schema template"))
			return
		}
		if req.Action == nil || (req.Action.Mode != "save_as_new" && req.Action.Mode != "update_existing") {
			replyNamedTemplateError(w, templateError(400, "INVALID_TEMPLATE_ACTION", "Choose save as new or update existing"))
			return
		}
		t.Mappings = req.Mappings
		t.Grain = req.Grain
		t.Collapse = req.Collapse
		plan, err := prepareNamedTemplateCommit(client, b.ID, b.Revision, []NamedTemplateInput{{Table: t, Action: req.Action}}, *templates)
		if err != nil {
			replyNamedTemplateError(w, err)
			return
		}
		*templates = plan.Store
		if err := save(); err != nil {
			fail(w, 500, "Could not persist template; no change was committed")
			return
		}
		ref := plan.Results[t.ID].Saved
		p, _ := namedTemplateHead(*templates, client, ref.ID)
		reply(w, 201, map[string]any{"template": p, "batch_id": b.ID, "batch_revision": b.Revision, "processing_approved": false})
		return
	}
	if len(parts) < 3 || len(parts) > 4 {
		fail(w, 404, "Not found")
		return
	}
	p, err := namedTemplateHead(*templates, client, parts[2])
	if err != nil {
		replyNamedTemplateError(w, err)
		return
	}
	if len(parts) == 3 && r.Method == "GET" {
		versions := []NamedMappingTemplateVersion{}
		for _, v := range (*templates)[p.ID] {
			if v.ClientID == client && v.ID == p.ID {
				versions = append(versions, cloneNamedTemplate(v))
			}
		}
		reply(w, 200, map[string]any{"template_id": p.ID, "current_version": p.Version, "versions": versions})
		return
	}
	if len(parts) == 4 && parts[3] == "review" && r.Method == "GET" {
		b, t, err := namedTemplateSource(batches, client, r.URL.Query().Get("batch_id"), r.URL.Query().Get("table_id"))
		if err != nil {
			replyNamedTemplateError(w, err)
			return
		}
		c := compareNamedTemplate(p, t)
		reply(w, 200, struct {
			NamedTemplateComparison
			BatchID       string `json:"batch_id"`
			TableID       string `json:"table_id"`
			BatchRevision int    `json:"batch_revision"`
		}{c, b.ID, t.ID, b.Revision})
		return
	}
	if len(parts) == 4 && parts[3] == "restore" && r.Method == "POST" {
		var req struct {
			Expected      *int `json:"expected_template_version"`
			SourceVersion int  `json:"source_version"`
		}
		if err := decodeNamedTemplateRequest(r, &req); err != nil {
			replyNamedTemplateError(w, err)
			return
		}
		next, restored, err := restoreNamedTemplate(*templates, client, p.ID, req.Expected, req.SourceVersion)
		if err != nil {
			replyNamedTemplateError(w, err)
			return
		}
		*templates = next
		if err := save(); err != nil {
			fail(w, 500, "Could not persist template restoration; no change was committed")
			return
		}
		reply(w, 201, map[string]any{"template": restored, "review_required": true})
		return
	}
	fail(w, 405, fmt.Sprintf("Unsupported named template action: %s", r.Method))
}
