package main

import (
	"fmt"
	"sort"
	"strings"
)

// Profiles contain reviewed labels and rules, never source rows or samples.
// The local client namespace is not production authentication.
const profilePolicy = "strict-decimal-v1/no-currency-transform"

type ProfileBinding struct {
	Label      string `json:"label"`
	Position   int    `json:"position"`
	Occurrence int    `json:"occurrence"`
	Target     string `json:"target"`
}
type MappingProfileVersion struct {
	HeaderStructure       string           `json:"header_structure_fingerprint"`
	ID                    string           `json:"id"`
	Version               int              `json:"version"`
	ClientID              string           `json:"client_id"`
	UnitFingerprint       string           `json:"unit_fingerprint"`
	StructuralFingerprint string           `json:"structural_schema_fingerprint"`
	Bindings              []ProfileBinding `json:"bindings"`
	Grain                 string           `json:"grain"`
	Collapse              bool             `json:"collapse_repeated_payroll"`
	NumericPolicy         string           `json:"numeric_policy"`
	OriginBatch           string           `json:"origin_batch_id"`
	OriginTable           string           `json:"origin_table_id"`
	OriginRevision        int              `json:"origin_revision"`
	CreatedAt             string           `json:"created_at"`
}
type ProfileReference struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
}
type ProfileSuggestion struct {
	ProfileReference
	Mappings       map[string]string `json:"mappings"`
	Grain          string            `json:"grain"`
	Collapse       bool              `json:"collapse_repeated_payroll"`
	NumericPolicy  string            `json:"numeric_policy"`
	ReviewRequired bool              `json:"review_required"`
}

func labelKey(s string) string { return strings.ToLower(strings.TrimSpace(s)) }
func profileColumns(t Table) []SourceColumn {
	if len(t.SourceColumns) > 0 {
		return t.SourceColumns
	}
	out := []SourceColumn{}
	for i, h := range t.Headers {
		out = append(out, SourceColumn{Key: h, Label: h, Column: i + 1})
	}
	return out
}
func profileBindings(t Table) []ProfileBinding {
	out := []ProfileBinding{}
	seen := map[string]int{}
	for _, c := range profileColumns(t) {
		k := labelKey(c.Label)
		seen[k]++
		out = append(out, ProfileBinding{Label: c.Label, Position: c.Column, Occurrence: seen[k], Target: t.Mappings[c.Key]})
	}
	return out
}
func structuralSchemaFingerprint(t Table) string {
	return digest(struct {
		Version         string
		HeaderStructure string
		Bindings        []ProfileBinding
		Grain           string
		Collapse        bool
		NumericPolicy   string
		Units           string
	}{"structural-schema-v3", headerStructure(t), profileBindings(t), t.Grain, t.Collapse, profilePolicy, unitFingerprint(t)})
}
func semanticLabels(t Table) ([]string, bool) {
	if t.SourceSelection != nil && t.SourceSelection.HeaderMode == "none" {
		return nil, false
	}
	labels := []string{}
	seen := map[string]bool{}
	for _, c := range profileColumns(t) {
		k := labelKey(c.Label)
		if k == "" || seen[k] {
			return nil, false
		}
		seen[k] = true
		labels = append(labels, k)
	}
	sort.Strings(labels)
	return labels, true
}
func profileFamily(client string, t Table) string {
	labels, ok := semanticLabels(t)
	if !ok {
		return ""
	}
	return digest(struct {
		Client          string
		Labels          []string
		HeaderStructure string
	}{client, labels, headerStructure(t)})
}
func suggestSavedProfiles(client string, t *Table) {
	t.SourceSelectionFingerprint = t.Fingerprint
	t.StructuralFingerprint = structuralSchemaFingerprint(*t)
	t.ProfileSuggestions = nil
	family := profileFamily(client, *t)
	if family == "" {
		t.ProfileReviewReasons = []string{"Blank or duplicate original headers require explicit mapping; positional IDs cannot identify semantics."}
		return
	}
	versions := store.MappingProfiles[family]
	if len(versions) == 0 {
		t.ProfileReviewReasons = changedProfileReasons(client, *t)
		return
	}
	p := versions[len(versions)-1]
	if p.HeaderStructure != headerStructure(*t) || p.UnitFingerprint != unitFingerprint(*t) {
		t.ProfileReviewReasons = []string{"Source formats or numeric units changed; review fresh mappings. No saved mapping is suggested."}
		return
	}
	if p.ClientID != client {
		return
	}
	if p.NumericPolicy != profilePolicy {
		t.ProfileReviewReasons = []string{"Saved mapping numeric policy changed; review fresh mappings. No saved mapping or generic fallback is suggested."}
		return
	}
	mappings := map[string]string{}
	byLabel := map[string]string{}
	for _, b := range p.Bindings {
		byLabel[labelKey(b.Label)] = b.Target
	}
	for _, c := range profileColumns(*t) {
		mappings[c.Key] = byLabel[labelKey(c.Label)]
	}
	t.ProfileSuggestions = []ProfileSuggestion{{ProfileReference: ProfileReference{p.ID, p.Version}, Mappings: mappings, Grain: p.Grain, Collapse: p.Collapse, NumericPolicy: p.NumericPolicy, ReviewRequired: true}}
	// Populate only suggestions; no approved mappings, grain or transform is activated.
	t.ProfileReviewReasons = []string{"Review saved mappings, row grain, domains and numeric units for this import. Currency symbols, grouping or rounding need a separately approved supported transform; none is applied."}
}
func validateProfileReference(client string, t Table, ref *ProfileReference) error {
	if ref == nil {
		return nil
	}
	family := profileFamily(client, t)
	versions := store.MappingProfiles[family]
	if len(versions) == 0 {
		return fmt.Errorf("profile is unavailable for this client and reviewed headers")
	}
	p := versions[len(versions)-1]
	if p.HeaderStructure != headerStructure(t) || p.UnitFingerprint != unitFingerprint(t) || p.ClientID != client || p.ID != ref.ID || p.Version != ref.Version || p.NumericPolicy != profilePolicy {
		return fmt.Errorf("stale or incompatible profile version; reload suggestions and review")
	}
	return nil
}
func saveMappingProfile(b *Batch, t *Table) {
	if t.SourceSelectionFingerprint == "" {
		t.SourceSelectionFingerprint = t.Fingerprint
	}
	family := profileFamily(b.ClientID, *t)
	t.StructuralFingerprint = structuralSchemaFingerprint(*t)
	if family == "" {
		return
	} // Ambiguous headers are never reusable by position.
	if store.MappingProfiles == nil {
		store.MappingProfiles = map[string][]MappingProfileVersion{}
	}
	versions := store.MappingProfiles[family]
	p := MappingProfileVersion{HeaderStructure: headerStructure(*t), UnitFingerprint: unitFingerprint(*t), ID: family, Version: len(versions) + 1, ClientID: b.ClientID, StructuralFingerprint: t.StructuralFingerprint, Bindings: profileBindings(*t), Grain: t.Grain, Collapse: t.Collapse, NumericPolicy: profilePolicy, OriginBatch: b.ID, OriginTable: t.ID, OriginRevision: b.Revision, CreatedAt: now()}
	store.MappingProfiles[family] = append(versions, p)
	t.SavedProfile = &ProfileReference{p.ID, p.Version}
}

// Only label differences are exposed, and only inside the current client namespace.
func changedProfileReasons(client string, t Table) []string {
	current, ok := semanticLabels(t)
	if !ok {
		return nil
	}
	currentSet := map[string]bool{}
	for _, v := range current {
		currentSet[v] = true
	}
	bestScore := 0
	bestID := ""
	bestExact := false
	var best MappingProfileVersion
	for key, versions := range store.MappingProfiles {
		if len(versions) == 0 {
			continue
		}
		p := versions[len(versions)-1]
		if p.ClientID != client {
			continue
		}
		score := 0
		for _, b := range p.Bindings {
			if currentSet[labelKey(b.Label)] {
				score++
			}
		}
		exact := score == len(current) && len(p.Bindings) == len(current)
		// Exclude weak partial matches before ranking: a one-label overlap must
		// not hide the exact one-column historical family on a hash tie-break.
		if score == 0 || (score < 2 && !exact) {
			continue
		}
		if (exact && !bestExact) || (exact == bestExact && (score > bestScore || (score == bestScore && key < bestID))) {
			bestScore = score
			bestID = key
			bestExact = exact
			best = p
		}
	}
	if bestScore == 0 {
		return nil
	}
	previous := map[string]bool{}
	reasons := []string{}
	if best.HeaderStructure != headerStructure(t) {
		reasons = append(reasons, "Saved header structure changed; review fresh mappings before using this source layout.")
	}
	if best.NumericPolicy != profilePolicy {
		reasons = append(reasons, "Saved mapping numeric policy changed; review fresh mappings under the current policy.")
	}
	if best.UnitFingerprint != unitFingerprint(t) {
		reasons = append(reasons, "Source formats or numeric units changed; review fresh mappings under the current source units.")
	}
	for _, b := range best.Bindings {
		k := labelKey(b.Label)
		previous[k] = true
		if !currentSet[k] {
			reasons = append(reasons, fmt.Sprintf("Saved header %q mapped to %q is missing or renamed; review its replacement.", b.Label, b.Target))
		}
	}
	for _, c := range profileColumns(t) {
		if !previous[labelKey(c.Label)] {
			reasons = append(reasons, fmt.Sprintf("New or renamed header %q needs mapping review.", c.Label))
		}
	}
	return reasons
}

// Semantic profile identity never includes source values or absolute row offsets.
// Multi-row structure binds raw components (including blanks), order and row gaps;
// reviewed display-label equality alone cannot hide changed source semantics.
func headerStructure(t Table) string {
	mode := "single"
	if t.SourceSelection != nil && t.SourceSelection.HeaderMode != "" {
		mode = t.SourceSelection.HeaderMode
	}
	if mode != "multi" {
		return digest([]string{"header-structure-v1", "canonical-schema-v1", mode})
	}
	parts := []string{}
	for _, c := range profileColumns(t) {
		components := []string{labelKey(c.Label)}
		base := 0
		if len(c.RawHeaders) > 0 {
			base = c.RawHeaders[0].Row
		}
		for _, raw := range c.RawHeaders {
			components = append(components, fmt.Sprintf("%d:%s", raw.Row-base, raw.Value))
		}
		parts = append(parts, digest(components))
	}
	sort.Strings(parts)
	return digest(struct {
		Version, Schema, Mode string
		Parts                 []string
	}{"header-structure-v1", "canonical-schema-v1", mode, parts})
}
