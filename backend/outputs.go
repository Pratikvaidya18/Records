package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"interim-registers/render"
	"io"
	"net/http"
	"strconv"
	"strings"
)

type Output struct {
	Version            int               `json:"version"`
	SupersedesVersion  int               `json:"supersedes_version,omitempty"`
	SourceRevision     int               `json:"source_revision"`
	TemplateID         string            `json:"template_id"`
	ManifestHash       string            `json:"manifest_hash"`
	GeneratedAt        string            `json:"generated_at"`
	PreparationStatus  string            `json:"preparation_status"`
	ReviewStatus       string            `json:"review_status"`
	LegalQualification bool              `json:"legal_qualification"`
	Scope              map[string]string `json:"scope"`
	RendererManifest   map[string]any    `json:"renderer_manifest"`
	Manifest           json.RawMessage   `json:"manifest"`
	XLSXHash           string            `json:"xlsx_sha256"`
	XLSXSize           int64             `json:"xlsx_size,omitempty"`
	PDFSize            int64             `json:"pdf_size,omitempty"`
	PDFHash            string            `json:"pdf_sha256"`
	Reviews            []ReviewEvent     `json:"reviews"`
}
type ReviewEvent struct {
	Decision string `json:"decision"`
	Actor    string `json:"actor"`
	Note     string `json:"note"`
	At       string `json:"at"`
}
type ArtifactBytes struct {
	XLSX []byte `json:"xlsx"`
	PDF  []byte `json:"pdf"`
}

func matchesBatch(r *http.Request, b *Batch) bool {
	q := r.URL.Query()
	if p := q.Get("period"); p != "" && b.Period != p {
		return false
	}
	if y := q.Get("year"); y != "" && !strings.HasPrefix(b.Period, y+"-") {
		return false
	}
	if status := q.Get("status"); status != "" && b.Status != status {
		return false
	}
	if search := strings.ToLower(q.Get("search")); search != "" {
		found := strings.Contains(strings.ToLower(b.ID), search)
		for _, t := range b.Tables {
			found = found || strings.Contains(strings.ToLower(t.FileName), search)
		}
		if !found {
			return false
		}
	}
	if est := q.Get("establishment"); est != "" {
		found := false
		for _, f := range b.Canonical {
			found = found || f.Establishment == est
		}
		if !found {
			return false
		}
	}
	// Output filters must match one version, rather than unrelated versions of a batch.
	filterKeys := []string{"template_id", "review_status", "preparation_status", "version", "generated_from", "generated_to", "state", "act", "language", "legal_entity"}
	needed := false
	for _, k := range filterKeys {
		needed = needed || q.Get(k) != ""
	}
	if !needed {
		return true
	}
	for _, o := range b.Outputs {
		match := true
		for _, k := range filterKeys {
			v := q.Get(k)
			if v == "" {
				continue
			}
			switch k {
			case "template_id":
				match = match && o.TemplateID == v
			case "review_status":
				match = match && o.ReviewStatus == v
			case "preparation_status":
				match = match && o.PreparationStatus == v
			case "version":
				match = match && strconv.Itoa(o.Version) == v
			case "generated_from":
				match = match && o.GeneratedAt >= v
			case "generated_to":
				match = match && strings.SplitN(o.GeneratedAt, "T", 2)[0] <= v
			default:
				match = match && o.Scope[k] == v
			}
		}
		if match {
			return true
		}
	}
	return false
}
func outputRoute(w http.ResponseWriter, r *http.Request, b *Batch, path []string) {
	if len(path) == 0 {
		switch r.Method {
		case "GET":
			reply(w, 200, map[string]any{"outputs": b.Outputs, "output_blockers": b.OutputBlockers})
		case "POST":
			generateOutput(w, r, b)
		default:
			fail(w, 405, "Use GET or POST")
		}
		return
	}
	version, e := strconv.Atoi(path[0])
	if e != nil || version < 1 || version > len(b.Outputs) {
		fail(w, 404, "Output version not found")
		return
	}
	o := &b.Outputs[version-1]
	if o.Version != version {
		fail(w, 409, "Stored output version mismatch")
		return
	}
	if len(path) != 2 {
		fail(w, 404, "Not found")
		return
	}
	if path[1] == "review" {
		reviewOutput(w, r, b, o)
		return
	}
	if r.Method != "GET" {
		fail(w, 405, "Use GET")
		return
	}
	if !outputIntegrity(b, o) {
		fail(w, 409, "Stored artifact or manifest integrity check failed")
		return
	}
	if path[1] == "manifest" {
		reply(w, 200, o)
		return
	}
	artifact, ok := store.Artifacts[b.ID+":"+strconv.Itoa(version)]
	if !ok {
		fail(w, 409, "Stored artifact unavailable; do not regenerate this version")
		return
	}
	if path[1] == "bundle.zip" {
		bundle, digest, e := outputBundle(b, o, artifact)
		if e != nil {
			fail(w, 409, "Stored artifact integrity check failed")
			return
		}
		w.Header().Set("Content-Type", "application/zip")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="draft-%s-v%d.zip"`, b.ID, version))
		w.Header().Set("X-Artifact-SHA256", digest)
		w.Header().Set("ETag", `"`+digest+`"`)
		w.Write(bundle)
		return
	}
	var raw []byte
	var digest, format, mime string
	switch path[1] {
	case "preview.pdf", "download.pdf":
		raw = artifact.PDF
		digest = o.PDFHash
		format = "pdf"
		mime = "application/pdf"
	case "download.xlsx":
		raw = artifact.XLSX
		digest = o.XLSXHash
		format = "xlsx"
		mime = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
	default:
		fail(w, 404, "Not found")
		return
	}
	if len(raw) == 0 || hash(raw) != digest {
		fail(w, 409, "Stored artifact integrity check failed")
		return
	}
	disposition := "attachment"
	if path[1] == "preview.pdf" {
		disposition = "inline"
	}
	w.Header().Set("Content-Type", mime)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`%s; filename="draft-%s-v%d.%s"`, disposition, b.ID, version, format))
	w.Header().Set("X-Artifact-SHA256", digest)
	w.Header().Set("ETag", `"`+digest+`"`)
	w.Write(raw)
}
func generateOutput(w http.ResponseWriter, r *http.Request, b *Batch) {
	var req struct {
		TemplateID string            `json:"template_id"`
		Scope      map[string]string `json:"scope"`
		Ack        bool              `json:"acknowledge_warnings"`
	}
	if e := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&req); e != nil {
		fail(w, 400, "Invalid output request")
		return
	}
	if req.TemplateID == "" {
		req.TemplateID = render.SummaryTemplate
	}
	if req.Scope == nil {
		req.Scope = map[string]string{}
	}
	// Explicit template versions are never silently upgraded.
	if req.TemplateID == "data-quality-summary-v1" || req.TemplateID == "clra-form-xvii-draft-v1" {
		current := render.SummaryTemplate
		if req.TemplateID == "clra-form-xvii-draft-v1" {
			current = render.FormTemplate
		}
		reply(w, http.StatusConflict, map[string]any{"error": "Template version superseded; explicitly select the current draft template", "code": "TEMPLATE_VERSION_SUPERSEDED", "requested_template_id": req.TemplateID, "current_template_id": current})
		return
	}
	if req.TemplateID != render.SummaryTemplate && req.TemplateID != render.FormTemplate {
		fail(w, 400, "Unsupported draft template")
		return
	}
	for k, v := range req.Scope {
		if len(k) > 64 || len(v) > 1000 {
			fail(w, 400, "Scope metadata too long")
			return
		}
	}
	req.Scope["client_id"] = b.ClientID
	req.Scope["period"] = b.Period
	req.Scope["batch_id"] = b.ID
	raw, rows, e := preparationManifest(b, preparationRequest{req.TemplateID, req.Scope, req.Ack}, "unverified-development-request", "explicit-development-request")
	if e != nil {
		fail(w, 500, e.Error())
		return
	}
	digest := hash(raw)
	if len(b.OutputBlockers) == 0 {
		for _, o := range b.Outputs {
			if o.ManifestHash == digest {
				if !outputIntegrity(b, &o) {
					fail(w, 409, "Stored artifact or manifest integrity check failed; immutable versions cannot be regenerated")
					return
				}
				if e := save(); e != nil {
					fail(w, 500, e.Error())
					return
				}
				reply(w, 200, b)
				return
			}
		}
	}
	if len(b.OutputBlockers) > 0 {
		if e := save(); e != nil {
			fail(w, 500, e.Error())
			return
		}
		reply(w, 422, b)
		return
	}
	generated := now()
	result, e := render.Generate(r.Context(), render.Request{TemplateID: req.TemplateID, ManifestHash: digest, GeneratedAt: generated, Scope: req.Scope, Rows: rows})
	if e != nil {
		var blocked *render.BlockedError
		if errors.As(e, &blocked) {
			for _, f := range blocked.Blockers {
				finding := Finding{Code: f.Code, Field: f.Field, Row: f.Row, Message: f.Message, Severity: "error", Blocking: true, NextStep: "Supply and map the explicit required source fact, or complete scope metadata", RuleVersion: req.TemplateID}
				// Renderer rows follow b.Canonical order (see preparationManifest).
				if f.Row > 0 && f.Row <= len(b.Canonical) {
					fact := b.Canonical[f.Row-1]
					finding.EmployeeID = fact.EmployeeID
					finding.Sources = append([]string(nil), fact.Sources...)
				}
				b.OutputBlockers = append(b.OutputBlockers, finding)
			}
			if e := save(); e != nil {
				fail(w, 500, e.Error())
				return
			}
			reply(w, 422, b)
			return
		}
		fail(w, 500, "Draft rendering failed: "+e.Error())
		return
	}
	if !validRenderedArtifacts(*result) {
		fail(w, 500, "Renderer returned invalid artifact integrity")
		return
	}
	version := len(b.Outputs) + 1
	o := Output{Version: version, SupersedesVersion: version - 1, SourceRevision: b.Revision, TemplateID: req.TemplateID, ManifestHash: digest, GeneratedAt: generated, PreparationStatus: "draft_prepared", ReviewStatus: "not_reviewed", Scope: req.Scope, Manifest: raw, RendererManifest: result.Manifest, XLSXHash: result.XLSXSHA256, PDFHash: result.PDFSHA256, Reviews: []ReviewEvent{}}
	b.Outputs = append(b.Outputs, o)
	if store.Artifacts == nil {
		store.Artifacts = map[string]ArtifactBytes{}
	}
	store.Artifacts[b.ID+":"+strconv.Itoa(version)] = ArtifactBytes{result.XLSX, result.PDF}
	if e := save(); e != nil {
		fail(w, 500, e.Error())
		return
	}
	reply(w, 201, b)
}
func reviewOutput(w http.ResponseWriter, r *http.Request, b *Batch, o *Output) {
	if r.Method != "POST" {
		fail(w, 405, "Use POST")
		return
	}
	var event ReviewEvent
	if e := json.NewDecoder(io.LimitReader(r.Body, 8192)).Decode(&event); e != nil {
		fail(w, 400, "Invalid development review event")
		return
	}
	if event.Decision != "reviewed" && event.Decision != "changes_requested" {
		fail(w, 400, "Decision must be reviewed or changes_requested")
		return
	}
	if strings.TrimSpace(event.Actor) == "" || len(event.Actor) > 120 || len(event.Note) > 2000 {
		fail(w, 400, "A development reviewer label is required (120 characters maximum)")
		return
	}
	if o.SourceRevision != b.Revision || o.Version != len(b.Outputs) {
		fail(w, 409, "Only the latest output for the current source revision can be reviewed")
		return
	}
	if !outputIntegrity(b, o) {
		fail(w, 409, "Stored artifact or manifest integrity check failed")
		return
	}
	artifact, ok := store.Artifacts[b.ID+":"+strconv.Itoa(o.Version)]
	if !ok || hash(artifact.XLSX) != o.XLSXHash || hash(artifact.PDF) != o.PDFHash {
		fail(w, 409, "Stored artifact integrity check failed")
		return
	}
	event.At = now()
	o.Reviews = append(o.Reviews, event)
	o.ReviewStatus = event.Decision
	if e := save(); e != nil {
		fail(w, 500, e.Error())
		return
	}
	reply(w, 200, b)
}

func outputIntegrity(b *Batch, o *Output) bool {
	var compact bytes.Buffer
	if json.Compact(&compact, o.Manifest) != nil || hash(compact.Bytes()) != o.ManifestHash {
		return false
	}
	var pin struct {
		BatchID        string            `json:"batch_id"`
		ClientID       string            `json:"client_id"`
		SourceRevision int               `json:"source_revision"`
		TemplateID     string            `json:"template_id"`
		Scope          map[string]string `json:"scope"`
	}
	if json.Unmarshal(o.Manifest, &pin) != nil || pin.BatchID != b.ID || pin.ClientID != b.ClientID || pin.SourceRevision != o.SourceRevision || pin.TemplateID != o.TemplateID {
		return false
	}
	scopeA, _ := json.Marshal(pin.Scope)
	scopeB, _ := json.Marshal(o.Scope)
	if string(scopeA) != string(scopeB) {
		return false
	}
	a, ok := store.Artifacts[b.ID+":"+strconv.Itoa(o.Version)]
	return ok && len(a.XLSX) > 0 && len(a.PDF) > 0 && hash(a.XLSX) == o.XLSXHash && hash(a.PDF) == o.PDFHash
}
