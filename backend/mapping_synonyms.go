package main

// Synthetic-development source-field recognition. These records never classify
// an allowance for any law, calculate wages, infer units or authorize a run.
import (
	"fmt"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

const synonymPolicy = "reviewed-source-synonyms-v1"
const synonymLayer = "source_field_recognition"
const maxSynonymVersions = 100

type SynonymReference struct {
	ID      string `json:"id"`
	Version int    `json:"version"`
}
type SynonymContext struct {
	SourcePurpose string `json:"source_purpose"`
	Domain        string `json:"domain"`
	DataType      string `json:"data_type"`
	Unit          string `json:"unit"`
	ProfileKey    string `json:"profile_key"`
}
type ClientSynonymVersion struct {
	Grain    string `json:"grain"`
	Collapse bool   `json:"collapse_repeated_payroll"`
	SynonymReference
	ClientID                   string                  `json:"client_id"`
	Label                      string                  `json:"label"`
	Target                     string                  `json:"target"`
	Context                    SynonymContext          `json:"context"`
	Status                     string                  `json:"status"`
	SemanticLayer              string                  `json:"semantic_layer"`
	LegalClassification        string                  `json:"legal_classification"`
	SourceKind                 string                  `json:"source_kind"`
	HeaderFingerprint          string                  `json:"header_fingerprint"`
	UnitFingerprint            string                  `json:"unit_fingerprint"`
	NumericPolicy              string                  `json:"numeric_policy"`
	SchemaVersion              string                  `json:"schema_version"`
	OriginBatch                string                  `json:"origin_batch_id"`
	OriginTable                string                  `json:"origin_table_id"`
	OriginColumn               string                  `json:"origin_column_key"`
	OriginRevision             int                     `json:"origin_revision"`
	SourceSelectionFingerprint string                  `json:"source_selection_fingerprint"`
	ProfileOrigin              *ProfileReference       `json:"profile_origin,omitempty"`
	TemplateOrigin             *NamedTemplateReference `json:"template_origin,omitempty"`
	Actor                      string                  `json:"actor"`
	ActorAssurance             string                  `json:"actor_assurance"`
	Note                       string                  `json:"note"`
	CreatedAt                  string                  `json:"created_at"`
	ParentVersion              int                     `json:"parent_version,omitempty"`
	RestoredFromVersion        int                     `json:"restored_from_version,omitempty"`
	SharedCandidate            *SynonymReference       `json:"shared_candidate,omitempty"`
}

// This deliberately has no client/source/actor/unit/profile/provenance fields.
// Generic-label review is explicit; no raw values ever enter either dictionary.
type SharedSynonymVersion struct {
	SynonymReference
	Label               string `json:"label"`
	Target              string `json:"target"`
	Domain              string `json:"domain"`
	DataType            string `json:"data_type"`
	Status              string `json:"status"`
	SemanticLayer       string `json:"semantic_layer"`
	LegalClassification string `json:"legal_classification"`
	Policy              string `json:"policy"`
}
type SharedSynonymReview struct {
	Reference      SynonymReference `json:"reference"`
	Actor          string           `json:"actor"`
	ActorAssurance string           `json:"actor_assurance"`
	Note           string           `json:"note"`
	Decision       string           `json:"decision"`
	CreatedAt      string           `json:"created_at"`
}
type MappingSynonymStore struct {
	ClientRules   map[string][]ClientSynonymVersion `json:"client_rules,omitempty"`
	SharedRules   map[string][]SharedSynonymVersion `json:"shared_rules,omitempty"`
	SharedReviews []SharedSynonymReview             `json:"shared_reviews,omitempty"`
}
type SynonymLearningInput struct {
	SourceKey            string         `json:"source_key"`
	ExpectedTarget       string         `json:"expected_target"`
	Context              SynonymContext `json:"context"`
	Actor                string         `json:"actor"`
	Note                 string         `json:"note"`
	ReviewConfirmed      bool           `json:"review_confirmed"`
	RuleID               string         `json:"rule_id,omitempty"`
	ExpectedVersion      int            `json:"expected_version,omitempty"`
	ShareCandidate       bool           `json:"share_generic_candidate"`
	GenericLabelReviewed bool           `json:"generic_label_reviewed"`
}
type SynonymLearningReceipt struct {
	SourceKey string `json:"source_key"`
	SynonymReference
	Status          string            `json:"status"`
	SharedCandidate *SynonymReference `json:"shared_candidate,omitempty"`
}
type SynonymCommitInput struct {
	Table Table
	Learn []SynonymLearningInput
}
type SynonymCommit struct {
	Store   MappingSynonymStore
	Results map[string][]SynonymLearningReceipt
}
type SynonymAlternative struct {
	Target    string           `json:"target"`
	Origin    string           `json:"origin"`
	Reference SynonymReference `json:"reference"`
}
type SynonymSuggestion struct {
	MappingProposal
	DictionaryReference *SynonymReference    `json:"dictionary_reference,omitempty"`
	Alternatives        []SynonymAlternative `json:"alternatives,omitempty"`
	SemanticLayer       string               `json:"semantic_layer"`
	LegalClassification string               `json:"legal_classification"`
}

func synonymError(status int, code, message string) error {
	return templateError(status, code, message)
}
func boundedSynonymText(s string, n int) bool {
	if s != strings.TrimSpace(s) || s == "" || !utf8.ValidString(s) || utf8.RuneCountInString(s) > n {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}
func synonymContextValid(c SynonymContext) bool {
	if !boundedSynonymText(c.SourcePurpose, 120) || !boundedSynonymText(c.Unit, 80) || !boundedSynonymText(c.ProfileKey, 120) {
		return false
	}
	switch c.Domain {
	case "employment", "payroll", "attendance", "leave", "deductions", "source_metadata":
	default:
		return false
	}
	switch c.DataType {
	case "identifier", "text", "money", "quantity", "date", "period", "code", "integer":
	default:
		return false
	}
	return true
}
func synonymTargetType(target string) string {
	switch target {
	case "employee_id", "employee_register_reference":
		return "identifier"
	case "employee_name", "establishment", "designation", "remarks":
		return "text"
	case "date":
		return "date"
	case "period":
		return "period"
	case "currency":
		return "code"
	case "money_scale":
		return "integer"
	case "attendance_days", "leave_days", "days_worked":
		return "quantity"
	case "gross_wages", "daily_or_piece_rate", "basic_wages", "dearness_allowance", "overtime_wages", "other_cash_allowances", "benefit_value", "total_wages", "pf", "esi", "fines", "damage_loss_deductions", "other_deductions", "total_deductions", "net_paid":
		return "money"
	}
	return ""
}
func cloneSynonymStore(s MappingSynonymStore) MappingSynonymStore {
	out := MappingSynonymStore{ClientRules: map[string][]ClientSynonymVersion{}, SharedRules: map[string][]SharedSynonymVersion{}, SharedReviews: append([]SharedSynonymReview(nil), s.SharedReviews...)}
	for id, versions := range s.ClientRules {
		out.ClientRules[id] = append([]ClientSynonymVersion(nil), versions...)
	}
	for id, versions := range s.SharedRules {
		out.SharedRules[id] = append([]SharedSynonymVersion(nil), versions...)
	}
	return out
}
func synonymColumn(t Table, key string) (SourceColumn, bool) {
	for _, c := range profileColumns(t) {
		if c.Key == key {
			return c, true
		}
	}
	return SourceColumn{}, false
}
func synonymColumnEvidence(t Table, col SourceColumn) (string, string) {
	// Per-column structure permits reuse across independent table schemas while
	// retaining original header components, unit/type evidence and workbook epoch.
	one := t
	one.Headers = []string{col.Key}
	one.SourceColumns = []SourceColumn{col}
	return headerStructure(one), unitFingerprint(one)
}
func synonymSourceCompatible(p ClientSynonymVersion, t Table, col SourceColumn) bool {
	h, u := synonymColumnEvidence(t, col)
	return p.Grain == t.Grain && p.Collapse == t.Collapse && p.SourceKind == t.SourceKind && p.HeaderFingerprint == h && p.UnitFingerprint == u && p.NumericPolicy == profilePolicy && p.SchemaVersion == mappingProposalSchema && p.SemanticLayer == synonymLayer && p.LegalClassification == "not_assessed" && synonymTargetType(p.Target) == p.Context.DataType
}
func clientSynonymHead(s MappingSynonymStore, client, id string) (ClientSynonymVersion, error) {
	vs := s.ClientRules[id]
	if len(vs) == 0 || vs[len(vs)-1].ClientID != client || vs[len(vs)-1].ID != id {
		return ClientSynonymVersion{}, synonymError(404, "SYNONYM_NOT_FOUND", "Synonym not found for this client")
	}
	return vs[len(vs)-1], nil
}
func genericSynonymLabelSafe(label string) bool {
	if !boundedSynonymText(label, 80) || len(strings.Fields(label)) > 8 {
		return false
	}
	// This is only an additional fail-closed screen, never a PII detector. The
	// explicit reviewer declaration is required even when these checks pass.
	for _, r := range label {
		if !unicode.IsLetter(r) && !unicode.IsSpace(r) && r != '-' && r != '_' && r != '/' && r != '(' && r != ')' {
			return false
		}
	}
	return true
}
func contributeSharedCandidate(s *MappingSynonymStore, label, target string, c SynonymContext) (SynonymReference, error) {
	for _, vs := range s.SharedRules {
		if len(vs) > 0 {
			p := vs[len(vs)-1]
			if proposalLabel(p.Label) == proposalLabel(label) && p.Target == target && p.Domain == c.Domain && p.DataType == c.DataType && (p.Status == "candidate" || p.Status == "reviewed") {
				return p.SynonymReference, nil
			}
		}
	}
	if len(s.SharedRules) >= 5000 {
		return SynonymReference{}, synonymError(422, "SYNONYM_LIMIT", "Shared development candidate limit reached")
	}
	p := SharedSynonymVersion{SynonymReference: SynonymReference{id(), 1}, Label: label, Target: target, Domain: c.Domain, DataType: c.DataType, Status: "candidate", SemanticLayer: synonymLayer, LegalClassification: "not_assessed", Policy: synonymPolicy}
	s.SharedRules[p.ID] = []SharedSynonymVersion{p}
	return p.SynonymReference, nil
}

// Pure preflight. The owning mapping transaction installs the returned store
// only after every table, source revision and named-template action passed.
func prepareSynonymCommit(client, batchID string, revision int, inputs []SynonymCommitInput, current MappingSynonymStore) (SynonymCommit, error) {
	plan := SynonymCommit{Store: cloneSynonymStore(current), Results: map[string][]SynonymLearningReceipt{}}
	seenRules := map[string]bool{}
	for _, in := range inputs {
		if len(in.Learn) > 100 {
			return plan, synonymError(422, "SYNONYM_LIMIT", "At most 100 learning choices per table")
		}
		seenKeys := map[string]bool{}
		for _, req := range in.Learn {
			t := in.Table
			col, ok := synonymColumn(t, req.SourceKey)
			if !ok || seenKeys[req.SourceKey] || t.TemplateOnly || !t.Approved || (t.SourceKind != "csv" && t.SourceKind != "xlsx") || (t.SourceKind == "xlsx" && t.Formats == nil) || namedTemplateSourceFingerprint(t) == "" {
				return plan, synonymError(400, "SYNONYM_SOURCE_REVIEW_REQUIRED", "Learning requires a unique reviewed populated-source column with supported source evidence")
			}
			seenKeys[req.SourceKey] = true
			if !req.ReviewConfirmed || !boundedSynonymText(req.Actor, 120) || !boundedSynonymText(req.Note, 500) || !synonymContextValid(req.Context) {
				return plan, synonymError(400, "SYNONYM_CONTEXT_REQUIRED", "Explicit source purpose, domain, data type, unit, profile key, reviewer label and review note are required")
			}
			target := t.Mappings[req.SourceKey]
			if target == "" || target != req.ExpectedTarget || synonymTargetType(target) != req.Context.DataType {
				return plan, synonymError(409, "SYNONYM_MAPPING_CHANGED", "The reviewed target must match this saved mapping and its declared source data type")
			}
			key := proposalLabel(col.Label)
			count := 0
			for _, other := range profileColumns(t) {
				if proposalLabel(other.Label) == key {
					count++
				}
			}
			if key == "" || count != 1 || (t.SourceSelection != nil && t.SourceSelection.HeaderMode == "none") || !boundedSynonymText(col.Label, 200) {
				return plan, synonymError(422, "SYNONYM_LABEL_REVIEW_REQUIRED", "Blank, duplicate or headerless labels cannot create reusable synonyms")
			}
			var previous ClientSynonymVersion
			if req.RuleID != "" {
				var err error
				previous, err = clientSynonymHead(plan.Store, client, req.RuleID)
				if err != nil {
					return plan, err
				}
				if seenRules[req.RuleID] || req.ExpectedVersion != previous.Version {
					return plan, synonymError(409, "STALE_SYNONYM_VERSION", "Synonym changed; review its current version before retrying")
				}
				if proposalLabel(previous.Label) != key || previous.Context != req.Context {
					return plan, synonymError(409, "SYNONYM_SCOPE_CHANGED", "A correction must retain the label and context; create a distinct rule for a different source context")
				}
			} else {
				if req.ExpectedVersion != 0 {
					return plan, synonymError(400, "INVALID_SYNONYM_VERSION", "A new synonym cannot name an existing version")
				}
				count := 0
				for _, vs := range plan.Store.ClientRules {
					if len(vs) == 0 {
						continue
					}
					p := vs[len(vs)-1]
					if p.ClientID != client {
						continue
					}
					count++
					if proposalLabel(p.Label) == key && p.Context == req.Context {
						return plan, synonymError(409, "SYNONYM_ALREADY_EXISTS", "This client label and context already have a rule; review its history and explicitly correct that version")
					}
				}
				if count >= 1000 {
					return plan, synonymError(422, "SYNONYM_LIMIT", "Client development synonym limit reached")
				}
			}
			if previous.Version >= maxSynonymVersions {
				return plan, synonymError(422, "SYNONYM_LIMIT", "Synonym version limit reached")
			}
			h, u := synonymColumnEvidence(t, col)
			p := ClientSynonymVersion{SynonymReference: SynonymReference{req.RuleID, previous.Version + 1}, ClientID: client, Label: col.Label, Target: target, Context: req.Context, Status: "active", SemanticLayer: synonymLayer, LegalClassification: "not_assessed", SourceKind: t.SourceKind, Grain: t.Grain, Collapse: t.Collapse, HeaderFingerprint: h, UnitFingerprint: u, NumericPolicy: profilePolicy, SchemaVersion: mappingProposalSchema, OriginBatch: batchID, OriginTable: t.ID, OriginColumn: col.Key, OriginRevision: revision, SourceSelectionFingerprint: namedTemplateSourceFingerprint(t), ProfileOrigin: t.MappingOrigin, TemplateOrigin: t.TemplateOrigin, Actor: req.Actor, ActorAssurance: "self_entered_development_label", Note: req.Note, CreatedAt: now(), ParentVersion: previous.Version}
			if p.ID == "" {
				p.ID = id()
			}
			if req.ShareCandidate {
				if !req.GenericLabelReviewed || !genericSynonymLabelSafe(col.Label) {
					return plan, synonymError(422, "SHARED_LABEL_REVIEW_REQUIRED", "Share only after explicit review that this generic field label contains no personal, client-identifying or proprietary information")
				}
				ref, err := contributeSharedCandidate(&plan.Store, col.Label, target, req.Context)
				if err != nil {
					return plan, err
				}
				p.SharedCandidate = &ref
			}
			seenRules[p.ID] = true
			plan.Store.ClientRules[p.ID] = append(plan.Store.ClientRules[p.ID], p)
			plan.Results[t.ID] = append(plan.Results[t.ID], SynonymLearningReceipt{SourceKey: col.Key, SynonymReference: p.SynonymReference, Status: "active_client_rule", SharedCandidate: p.SharedCandidate})
		}
	}
	return plan, nil
}

func transitionClientSynonym(s MappingSynonymStore, client, id string, expected, restore int, status, actor, note string, confirmed bool) (MappingSynonymStore, ClientSynonymVersion, error) {
	current, err := clientSynonymHead(s, client, id)
	if err != nil {
		return s, ClientSynonymVersion{}, err
	}
	if current.Version != expected {
		return s, current, synonymError(409, "STALE_SYNONYM_VERSION", "Synonym changed; review history before retrying")
	}
	if !confirmed || !boundedSynonymText(actor, 120) || !boundedSynonymText(note, 500) {
		return s, current, synonymError(400, "SYNONYM_REVIEW_REQUIRED", "Explicit reviewer label, note and confirmation required")
	}
	if current.Version >= maxSynonymVersions {
		return s, current, synonymError(422, "SYNONYM_LIMIT", "Synonym version limit reached")
	}
	p := current
	if restore > 0 {
		if restore > len(s.ClientRules[id]) {
			return s, current, synonymError(400, "INVALID_SYNONYM_VERSION", "Restore version unavailable")
		}
		p = s.ClientRules[id][restore-1]
		if p.Version != restore || p.ClientID != client {
			return s, current, synonymError(400, "INVALID_SYNONYM_VERSION", "Restore version unavailable")
		}
		p.RestoredFromVersion = restore
	} else {
		if status != "disabled" && status != "revoked" {
			return s, current, synonymError(400, "INVALID_SYNONYM_STATUS", "Choose disabled or revoked; corrections require fresh mapping review")
		}
		p.Status = status
		p.RestoredFromVersion = 0
	}
	p.Version = current.Version + 1
	p.ParentVersion = current.Version
	p.Actor = actor
	p.Note = note
	p.CreatedAt = now()
	p.ActorAssurance = "self_entered_development_label"
	next := cloneSynonymStore(s)
	next.ClientRules[id] = append(next.ClientRules[id], p)
	return next, p, nil
}

// Explicit development review seam. It is never called by learning or matching.
// Production wiring must supply trusted authorization; actor strings are not it.
func reviewSharedSynonym(s MappingSynonymStore, id string, expected int, decision, actor, note string, confirmed bool) (MappingSynonymStore, SharedSynonymVersion, error) {
	vs := s.SharedRules[id]
	if len(vs) == 0 {
		return s, SharedSynonymVersion{}, synonymError(404, "SHARED_SYNONYM_NOT_FOUND", "Shared suggestion not found")
	}
	p := vs[len(vs)-1]
	if p.Version != expected {
		return s, p, synonymError(409, "STALE_SHARED_SYNONYM_VERSION", "Shared suggestion changed; review its current version")
	}
	if !confirmed || !boundedSynonymText(actor, 120) || !boundedSynonymText(note, 500) || (decision != "reviewed" && decision != "rejected") {
		return s, p, synonymError(400, "SHARED_REVIEW_REQUIRED", "Explicit reviewed/rejected decision, reviewer label, note and confirmation required")
	}
	if len(vs) >= maxSynonymVersions {
		return s, p, synonymError(422, "SYNONYM_LIMIT", "Shared version limit reached")
	}
	p.Version++
	p.Status = decision
	next := cloneSynonymStore(s)
	next.SharedRules[id] = append(next.SharedRules[id], p)
	next.SharedReviews = append(next.SharedReviews, SharedSynonymReview{Reference: p.SynonymReference, Actor: actor, ActorAssurance: "self_entered_development_label", Note: note, Decision: decision, CreatedAt: now()})
	return next, p, nil
}

func resolveSynonymSuggestion(client string, t Table, col SourceColumn, context SynonymContext, s MappingSynonymStore, base MappingProposal) SynonymSuggestion {
	out := SynonymSuggestion{MappingProposal: base, SemanticLayer: synonymLayer, LegalClassification: "not_assessed"}
	if base.Origin == "existing_mapping" || base.Origin == "client_profile" || base.Origin == "client_template" || base.RuleID == "client-profile-review" || base.RuleID == "headerless-manual-review" || base.RuleID == "blank-label-manual-review" || base.RuleID == "duplicate-label" {
		return out
	}
	out.Status = "unresolved"
	out.Target = ""
	out.Origin = "none"
	out.RuleID = "manual-confirmation-required"
	out.RuleVersion = synonymPolicy
	out.Reason = "No compatible reviewed dictionary match. AI is not configured; review the source and choose the field manually."
	key := proposalLabel(col.Label)
	var clientRules []ClientSynonymVersion
	for _, vs := range s.ClientRules {
		if len(vs) > 0 {
			p := vs[len(vs)-1]
			if p.ClientID == client && proposalLabel(p.Label) == key && p.Context == context {
				clientRules = append(clientRules, p)
			}
		}
	}
	sort.Slice(clientRules, func(i, j int) bool { return clientRules[i].ID < clientRules[j].ID })
	if len(clientRules) > 0 {
		if len(clientRules) > 1 {
			out.Status = "conflict"
			out.RuleID = "client-synonym-conflict"
			out.Reason = "Multiple client rules overlap. Review the alternatives; no winner was selected."
			for _, p := range clientRules {
				out.Alternatives = append(out.Alternatives, SynonymAlternative{p.Target, "client_dictionary", p.SynonymReference})
			}
			return out
		}
		p := clientRules[0]
		ref := p.SynonymReference
		out.DictionaryReference = &ref
		out.Origin = "client_dictionary"
		out.RuleID = "client-dictionary:" + p.ID
		out.RuleVersion = fmt.Sprint(p.Version)
		if p.Status != "active" {
			out.Reason = "This client rule is disabled or revoked. Review or correct it explicitly; lower-priority suggestions are withheld."
			return out
		}
		if !synonymSourceCompatible(p, t, col) {
			out.Reason = "The source grain, format, header structure, units or supported policy changed. Review a new client version; lower-priority suggestions are withheld."
			return out
		}
		out.Target = p.Target
		out.Status = "suggested"
		out.Reason = "A manually confirmed client dictionary rule matches this exact declared context. Review again before saving; legal treatment is not assessed."
		return out
	}
	reviewed, candidates := []SharedSynonymVersion{}, []SharedSynonymVersion{}
	for _, vs := range s.SharedRules {
		if len(vs) == 0 {
			continue
		}
		p := vs[len(vs)-1]
		if proposalLabel(p.Label) != key || p.Domain != context.Domain || p.DataType != context.DataType || p.SemanticLayer != synonymLayer || p.LegalClassification != "not_assessed" || p.Policy != synonymPolicy || synonymTargetType(p.Target) != context.DataType {
			continue
		}
		if p.Status == "reviewed" {
			reviewed = append(reviewed, p)
		} else if p.Status == "candidate" {
			candidates = append(candidates, p)
		}
	}
	all := append(append([]SharedSynonymVersion{}, reviewed...), candidates...)
	sort.Slice(all, func(i, j int) bool { return all[i].ID < all[j].ID })
	for _, p := range all {
		origin := "shared_candidate"
		if p.Status == "reviewed" {
			origin = "reviewed_shared"
		}
		out.Alternatives = append(out.Alternatives, SynonymAlternative{p.Target, origin, p.SynonymReference})
	}
	chosen := reviewed
	origin := "reviewed_shared"
	// The narrow compiled aliases are reviewed local source-recognition rules.
	localTarget := ""
	for _, field := range fields {
		if proposalLabel(field) == key {
			localTarget = field
		}
	}
	if localTarget == "" && ambiguousProposalLabel(key) == "" {
		localTarget = proposalAliases[key]
	}
	localCompatible := localTarget != "" && synonymTargetType(localTarget) == context.DataType
	if localCompatible {
		out.Alternatives = append(out.Alternatives, SynonymAlternative{Target: localTarget, Origin: "reviewed_shared", Reference: SynonymReference{ID: "compiled:" + mappingProposalVersion + ":" + localTarget, Version: 1}})
		// Persisted and compiled reviewed rules share a tier. Neither silently
		// overrides the other's reviewed source-field meaning.
		reviewedTargets := map[string]bool{localTarget: true}
		for _, p := range reviewed {
			reviewedTargets[p.Target] = true
		}
		if len(reviewedTargets) > 1 {
			out.Status, out.RuleID = "conflict", "shared-synonym-conflict"
			out.Reason = "Reviewed shared and local rules disagree about this label. Review all alternatives and choose manually."
			for target := range reviewedTargets {
				out.CandidateTargets = append(out.CandidateTargets, target)
			}
			sort.Strings(out.CandidateTargets)
			return out
		}
	}
	if len(chosen) == 0 && localCompatible {
		out.Target = localTarget
		out.Status = "suggested"
		out.RuleID = "reviewed-local:" + localTarget
		out.RuleVersion = mappingProposalVersion
		out.Origin = "reviewed_shared"
		out.Reason = "A reviewed local source-field rule suggests this target. Confirm the source definition and units; it establishes no legal allowance treatment."
		return out
	}
	if len(chosen) == 0 {
		chosen = candidates
		origin = "shared_candidate"
	}
	if len(chosen) == 0 {
		return out
	}
	sort.Slice(chosen, func(i, j int) bool { return chosen[i].ID < chosen[j].ID })
	targets := map[string]bool{}
	for _, p := range chosen {
		targets[p.Target] = true
	}
	if len(targets) > 1 {
		out.Status = "conflict"
		out.RuleID = "shared-synonym-conflict"
		out.Reason = "The shared label has conflicting field targets. Review the alternatives and choose manually."
		for target := range targets {
			out.CandidateTargets = append(out.CandidateTargets, target)
		}
		sort.Strings(out.CandidateTargets)
		return out
	}
	p := chosen[0]
	ref := p.SynonymReference
	out.DictionaryReference = &ref
	out.Status = "suggested"
	out.Target = p.Target
	out.Origin = origin
	out.RuleID = origin + ":" + p.ID
	out.RuleVersion = fmt.Sprint(p.Version)
	out.Reason = "A shared source-label suggestion matches the generic domain and type only. Confirm its meaning and units for this client; it is not a legal classification."
	if origin == "shared_candidate" {
		out.Reason = "An unreviewed shared candidate may recognize this label. It is not an approved shared rule; explicitly confirm the meaning and units or change it."
	}
	return out
}

// Labels alone cannot select a learned source-purpose/unit/profile context.
// Withhold legacy generic fallback until that context is explicitly reviewed.
func synonymLabelNeedsContext(client, label string) bool {
	key := proposalLabel(label)
	for _, versions := range store.MappingSynonyms.ClientRules {
		if len(versions) > 0 {
			p := versions[len(versions)-1]
			if p.ClientID == client && proposalLabel(p.Label) == key {
				return true
			}
		}
	}
	for _, versions := range store.MappingSynonyms.SharedRules {
		if len(versions) > 0 {
			p := versions[len(versions)-1]
			if (p.Status == "candidate" || p.Status == "reviewed") && proposalLabel(p.Label) == key {
				return true
			}
		}
	}
	return false
}
