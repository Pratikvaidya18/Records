package main

import (
	"strconv"
	"strings"
)

// These are bounded development proposals, not a production synonym database.
// The repository's 150 candidate rows are intentionally not activated here: most
// use a different canonical schema and require a separately reviewed crosswalk.
const mappingProposalVersion = "mapping-proposals-v1"
const mappingProposalSchema = "canonical-schema-v1"

type MappingProposal struct {
	SourceKey                  string            `json:"source_key"`
	Label                      string            `json:"label"`
	Status                     string            `json:"status"`
	Target                     string            `json:"target,omitempty"`
	CandidateTargets           []string          `json:"candidate_targets,omitempty"`
	Origin                     string            `json:"origin"`
	RuleID                     string            `json:"rule_id"`
	RuleVersion                string            `json:"rule_version"`
	Reason                     string            `json:"reason"`
	ReviewRequired             bool              `json:"review_required"`
	ProfileReference           *ProfileReference `json:"profile_reference,omitempty"`
	SourceSelectionFingerprint string            `json:"source_selection_fingerprint"`
	SchemaVersion              string            `json:"schema_version"`
}

// Normalization affects label lookup only, never raw source cells or identities.
// Do not remove arbitrary punctuation or fuzzy-match labels into financial facts.
func proposalLabel(s string) string {
	s = strings.NewReplacer("_", " ", "-", " ").Replace(strings.ToLower(strings.TrimSpace(s)))
	return strings.Join(strings.Fields(s), " ")
}

// Only explicit, narrow labels from reviewed local targets are eligible. Bare
// salary/name/day labels are deliberately absent. Each result still needs review.
var proposalAliases = map[string]string{
	"employee code":      "employee_id",
	"emp code":           "employee_id",
	"emp id":             "employee_id",
	"employee number":    "employee_id",
	"staff id":           "employee_id",
	"worker id":          "employee_id",
	"employee full name": "employee_name",
	"full name":          "employee_name",
	"worker name":        "employee_name",
	"staff name":         "employee_name",
	"basic pay":          "basic_wages",
	"basic salary":       "basic_wages",
	"gross salary":       "gross_wages",
	"gross earnings":     "gross_wages",
	"gross pay":          "gross_wages",
	"net pay":            "net_paid",
	"net salary":         "net_paid",
	"net wages paid":     "net_paid",
	"overtime pay":       "overtime_wages",
	"overtime amount":    "overtime_wages",
}

func ambiguousProposalLabel(label string) string {
	switch label {
	case "name", "employee":
		return "Identify whose full name this column contains. A generic label is not enough to choose employee name."
	case "first name", "given name", "last name", "surname", "sur name", "family name":
		return "This is a name component. Combining names requires a separately supported, reviewed transform."
	case "salary", "wage", "wages", "pay", "amount", "total earnings":
		return "Confirm whether this is basic, gross, net or another amount, including its period and units."
	case "days", "paid days", "payable days", "present days", "days present", "working days", "leave":
		return "Paid, worked, attendance and leave days have different meanings. Choose the field after reviewing the source definition."
	}
	return ""
}

// Called after source confirmation and compatible client-profile lookup. It
// writes proposal metadata only. Existing mappings (including empty bindings),
// source rows, grain, numeric policy and approval are never changed.
func suggestMappingProposals(client string, t *Table) {
	columns := profileColumns(*t)
	counts := map[string]int{}
	for _, c := range columns {
		counts[proposalLabel(c.Label)]++
	}
	canonical := map[string]string{}
	for _, f := range fields {
		canonical[proposalLabel(f)] = f
	}
	fingerprint := t.SourceSelectionFingerprint
	if fingerprint == "" {
		fingerprint = t.Fingerprint
	}
	var profile *ProfileSuggestion
	profileBlocked := false
	if len(t.ProfileSuggestions) == 1 {
		p := &t.ProfileSuggestions[0]
		if validateProfileReference(client, *t, &p.ProfileReference) == nil {
			profile = p
		} else {
			profileBlocked = true
		}
	} else if len(t.ProfileSuggestions) > 1 || len(t.ProfileReviewReasons) > 0 {
		// A detected drift must not be disguised by fresh generic suggestions.
		profileBlocked = true
	}
	proposals := make([]MappingProposal, 0, len(columns))
	for _, c := range columns {
		p := MappingProposal{SourceKey: c.Key, Label: c.Label, Status: "unresolved", Origin: "none", RuleID: "no-qualified-match", RuleVersion: mappingProposalVersion, Reason: "No qualified local mapping was found. Choose a supported field or explicitly leave this column unused.", ReviewRequired: true, SourceSelectionFingerprint: fingerprint, SchemaVersion: mappingProposalSchema}
		key := proposalLabel(c.Label)
		switch {
		case hasMappingKey(t.Mappings, c.Key):
			p.Target, p.Status, p.Origin, p.RuleID = t.Mappings[c.Key], "existing_mapping", "existing_mapping", "preserve-existing-binding"
			p.Reason = "The existing mapping is preserved. Suggestions cannot replace a reviewed choice."
			if p.Target == "" {
				p.Status, p.Reason = "preserved_blank", "The existing blank binding is preserved conservatively; no fallback fills it."
			}
		case profile != nil:
			ref := profile.ProfileReference
			p.ProfileReference, p.Origin, p.RuleID, p.RuleVersion = &ref, "client_profile", "client-profile", strconv.Itoa(ref.Version)
			p.Target, p.Status = profile.Mappings[c.Key], "client_profile"
			p.Reason = "A compatible saved client mapping takes precedence. Use the saved mapping control, then review its fields, row frequency and units."
			if p.Target == "" {
				p.Status, p.Reason = "preserved_blank", "The saved client mapping leaves this column unused. That blank is preserved; no global fallback fills it."
			}
		case t.SourceSelection != nil && t.SourceSelection.HeaderMode == "none":
			p.RuleID, p.Reason = "headerless-manual-review", "Headerless columns require explicit semantic mapping. Data values are never treated as labels."
		case key == "":
			p.RuleID, p.Reason = "blank-label-manual-review", "A blank source label requires explicit semantic mapping."
		case counts[key] > 1:
			p.Status, p.RuleID, p.Reason = "ambiguous", "duplicate-label", "Repeated source labels require positional review; no mapping is inferred from column order."
		case profileBlocked:
			p.RuleID, p.Reason = "client-profile-review", "Saved client mappings are stale or structurally incompatible. Review the recorded profile reasons; generic fallback has been withheld."
		case synonymLabelNeedsContext(client, c.Label):
			p.RuleID, p.Reason = "dictionary-context-required", "A dictionary entry exists for this label. Review source purpose, domain, data type, units and profile context in the learning controls before requesting a suggestion."
		case ambiguousProposalLabel(key) != "":
			p.Status, p.RuleID, p.Reason = "ambiguous", "ambiguous-label", ambiguousProposalLabel(key)
		case canonical[key] != "":
			p.Target, p.Status, p.Origin, p.RuleID = canonical[key], "suggested", "canonical_label", "canonical:"+canonical[key]
			p.Reason = "The label matches a supported canonical field. Review its meaning, row frequency and units before saving."
		case proposalAliases[key] != "" && canonical[proposalLabel(proposalAliases[key])] != "":
			p.Target, p.Status, p.Origin, p.RuleID = proposalAliases[key], "suggested", "global_alias", "alias:"+strings.ReplaceAll(key, " ", "-")
			p.Reason = "A narrowly curated local alias suggests this field. Review its meaning, row frequency and units before saving."
		}
		proposals = append(proposals, p)
	}
	// Collisions are visible before submission, and no duplicate choice is picked
	// by source-column order. Existing reviewed bindings remain untouched.
	byTarget := map[string][]int{}
	for i, p := range proposals {
		if p.Target != "" {
			byTarget[p.Target] = append(byTarget[p.Target], i)
		}
	}
	for target, indexes := range byTarget {
		if len(indexes) < 2 {
			continue
		}
		for _, i := range indexes {
			if proposals[i].Status == "suggested" {
				proposals[i].Status, proposals[i].Target = "conflict", ""
				proposals[i].CandidateTargets = []string{target}
				proposals[i].Reason = "Multiple columns point to " + target + ". Choose the authoritative column; no collision is resolved automatically."
			}
		}
	}
	t.MappingProposals = proposals
}

func hasMappingKey(m map[string]string, key string) bool {
	_, ok := m[key]
	return ok
}
