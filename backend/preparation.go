package main

import (
	"encoding/json"
	"interim-registers/decimal"
	"interim-registers/render"
	"strings"
)

type preparationRequest struct {
	TemplateID string
	Scope      map[string]string
	Ack        bool
}

// preparationManifest shares validation and manifest construction with the development
// path. Callers must supply an owned deep copy: validate mutates the batch.
func preparationManifest(b *Batch, req preparationRequest, actor, provenance string) (json.RawMessage, []map[string]string, error) {
	// Validation is repeated to prevent stale previews from granting output eligibility.
	validate(b)
	b.OutputBlockers = []Finding{}
	warnings := false
	for _, f := range b.Findings {
		if f.Blocking {
			b.OutputBlockers = append(b.OutputBlockers, f)
		}
		warnings = warnings || f.Severity == "warning"
	}
	if warnings && !req.Ack {
		b.OutputBlockers = append(b.OutputBlockers, Finding{Code: "WARNING_ACKNOWLEDGEMENT_REQUIRED", Severity: "warning", Blocking: true, Message: "Review and acknowledge current unresolved data-quality warnings.", NextStep: "Acknowledge the displayed warnings", RuleVersion: "dq-dev-1"})
	}
	rows := []map[string]string{}
	for _, f := range b.Canonical {
		row := map[string]string{"employee_id": f.EmployeeID, "employee_name": f.EmployeeName, "establishment": f.Establishment, "period": f.Period, "gross_wages": num(f.Gross), "attendance_days": num(f.Attendance), "leave_days": num(f.Leave)}
		for k, v := range f.ExactValues {
			row[k] = v
		}
		if f.Currency != "" {
			row["currency"] = f.Currency
		}
		for k, v := range f.FormValues {
			row[k] = v
		}
		for k, v := range row {
			if decimal.QuantityField(k) {
				row[k] = quantityDisplay(k, v)
			}
		}
		rows = append(rows, row)
	}
	for _, f := range b.Canonical {
		if f.Currency != "" && req.Scope["currency"] != "" && f.Currency != req.Scope["currency"] {
			b.OutputBlockers = append(b.OutputBlockers, Finding{Code: "CURRENCY_SCOPE_CONFLICT", Severity: "error", Blocking: true, Field: "currency", Message: "Output currency declaration conflicts with explicit source currency.", NextStep: "Correct currency scope; no conversion is approved", RuleVersion: decimal.Version})
		}
	}
	if req.TemplateID == render.FormTemplate {
		establishments := map[string]bool{}
		for _, f := range b.Canonical {
			establishments[f.Establishment] = true
		}
		if len(establishments) != 1 {
			b.OutputBlockers = append(b.OutputBlockers, Finding{Code: "FORM_ESTABLISHMENT_SCOPE", Severity: "error", Blocking: true, Field: "establishment", Message: "One draft form must contain exactly one establishment; partial-scope splitting is not implemented.", NextStep: "Import a coherent single-establishment source batch", RuleVersion: req.TemplateID})
		}
		for _, key := range []string{"wage_period_from", "wage_period_to"} {
			v := req.Scope[key]
			if v != "" && !strings.HasPrefix(v, b.Period+"-") {
				b.OutputBlockers = append(b.OutputBlockers, Finding{Code: "FORM_PERIOD_SCOPE", Severity: "error", Blocking: true, Field: key, Message: "Form wage dates must match the explicit batch reporting month.", NextStep: "Correct the form wage period", RuleVersion: req.TemplateID})
			}
		}
	}
	manifest := map[string]any{"batch_id": b.ID, "client_id": b.ClientID, "source_revision": b.Revision, "template_id": req.TemplateID, "scope": req.Scope, "rows": rows, "tables": b.Tables, "findings": b.Findings, "acknowledge_warnings": req.Ack, "acknowledgement_actor": actor, "scope_provenance": provenance, "rule_version": "dq-dev-1", "numeric_policy": decimal.Version, "currency_status": "explicit-source-INR/current-slice-only", "legal_qualification": false, "renderer_version": render.Version, "renderer_dependencies": render.DependencyHashes(), "pdf_engine": render.EngineIdentity()}
	if len(b.CollectionResponses) > 0 {
		manifest["collection_responses"] = b.CollectionResponses
	}
	raw, e := json.Marshal(manifest)
	return raw, rows, e
}

// Shared integrity boundary: neither caller can accept an incomplete renderer set.
func validRenderedArtifacts(r render.Result) bool {
	return len(r.XLSX) > 0 && len(r.PDF) > 0 && hash(r.XLSX) == r.XLSXSHA256 && hash(r.PDF) == r.PDFSHA256
}

// quantityDisplay removes only the zero padding that the exact quantity scale
// adds (26.000000 -> 26, 750.500000 -> 750.50). It never rounds: every
// significant digit of the canonical value is kept. Rates keep at least two
// decimal places because they are printed alongside money columns (D-008).
func quantityDisplay(field, v string) string {
	whole, frac, ok := strings.Cut(v, ".")
	if !ok || strings.Trim(whole, "0123456789") != "" || strings.Trim(frac, "0123456789") != "" {
		return v
	}
	frac = strings.TrimRight(frac, "0")
	if field == "daily_or_piece_rate" {
		for len(frac) < 2 {
			frac += "0"
		}
	}
	if frac == "" {
		return whole
	}
	return whole + "." + frac
}
