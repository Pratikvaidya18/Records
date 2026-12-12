package main

import (
	"encoding/json"
	"io"
	"net/http"
	"sort"
	"strings"
)

type SynonymSuggestionRequest struct {
	Grain                      string `json:"grain"`
	Collapse                   bool   `json:"collapse_repeated_payroll"`
	BatchID                    string `json:"batch_id"`
	TableID                    string `json:"table_id"`
	ExpectedRevision           int    `json:"expected_revision"`
	SourceSelectionFingerprint string `json:"source_selection_fingerprint"`
	Columns                    []struct {
		SourceKey string         `json:"source_key"`
		Context   SynonymContext `json:"context"`
	} `json:"columns"`
	DraftMappings     *map[string]string      `json:"draft_mappings,omitempty"`
	TemplateReference *NamedTemplateReference `json:"template_reference,omitempty"`
	ProfileReference  *ProfileReference       `json:"profile_reference,omitempty"`
}

func decodeSynonymRequest(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(io.LimitReader(r.Body, (1<<20)+1))
	d.DisallowUnknownFields()
	if err := d.Decode(v); err != nil {
		reply(w, 400, map[string]string{"code": "INVALID_SYNONYM_REQUEST", "error": "Invalid synonym JSON or unsupported fields"})
		return false
	}
	if err := d.Decode(&struct{}{}); err != io.EOF {
		reply(w, 400, map[string]string{"code": "INVALID_SYNONYM_REQUEST", "error": "Exactly one synonym request is required"})
		return false
	}
	return true
}
func mappingSynonymRoute(w http.ResponseWriter, r *http.Request) {
	client := r.URL.Query().Get("client_id")
	if !scopeRE.MatchString(client) {
		fail(w, 400, "Explicit development client_id required")
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) == 2 && r.Method == "GET" {
		own := []ClientSynonymVersion{}
		shared := []SharedSynonymVersion{}
		for _, vs := range store.MappingSynonyms.ClientRules {
			if len(vs) > 0 && vs[len(vs)-1].ClientID == client {
				own = append(own, vs[len(vs)-1])
			}
		}
		for _, vs := range store.MappingSynonyms.SharedRules {
			if len(vs) > 0 && (vs[len(vs)-1].Status == "candidate" || vs[len(vs)-1].Status == "reviewed") {
				shared = append(shared, vs[len(vs)-1])
			}
		}
		sort.Slice(own, func(i, j int) bool { return own[i].ID < own[j].ID })
		sort.Slice(shared, func(i, j int) bool { return shared[i].ID < shared[j].ID })
		reply(w, 200, map[string]any{"client_rules": own, "shared_suggestions": shared, "policy": synonymPolicy, "mode": "synthetic-development", "ai_status": "not_configured", "legal_classification": "not_assessed"})
		return
	}
	if len(parts) == 3 && parts[2] == "suggestions" && r.Method == "POST" {
		suggestSynonymsHTTP(w, r, client)
		return
	}
	if len(parts) == 3 && r.Method == "GET" {
		p, err := clientSynonymHead(store.MappingSynonyms, client, parts[2])
		if err != nil {
			replyNamedTemplateError(w, err)
			return
		}
		reply(w, 200, map[string]any{"id": p.ID, "current_version": p.Version, "versions": store.MappingSynonyms.ClientRules[p.ID], "mode": "synthetic-development"})
		return
	}
	if len(parts) == 4 && r.Method == "POST" && (parts[3] == "status" || parts[3] == "restore") {
		var req struct {
			ExpectedVersion int    `json:"expected_version"`
			SourceVersion   int    `json:"source_version,omitempty"`
			Status          string `json:"status,omitempty"`
			Actor           string `json:"actor"`
			Note            string `json:"note"`
			ReviewConfirmed bool   `json:"review_confirmed"`
		}
		if !decodeSynonymRequest(w, r, &req) {
			return
		}
		if (parts[3] == "status" && req.SourceVersion != 0) || (parts[3] == "restore" && (req.SourceVersion <= 0 || req.Status != "")) {
			fail(w, 400, "Choose a status change or a historical restore, not both")
			return
		}
		next, p, err := transitionClientSynonym(store.MappingSynonyms, client, parts[2], req.ExpectedVersion, req.SourceVersion, req.Status, req.Actor, req.Note, req.ReviewConfirmed)
		if err != nil {
			replyNamedTemplateError(w, err)
			return
		}
		store.MappingSynonyms = next
		if err := save(); err != nil {
			fail(w, 500, "Synonym change could not be persisted")
			return
		}
		reply(w, 200, map[string]any{"rule": p, "mapping_changed": false, "shared_suggestions_changed": false})
		return
	}
	fail(w, 404, "Synonym route not found")
}
func suggestSynonymsHTTP(w http.ResponseWriter, r *http.Request, client string) {
	var req SynonymSuggestionRequest
	if !decodeSynonymRequest(w, r, &req) {
		return
	}
	b := store.Batches[req.BatchID]
	if b == nil || b.ClientID != client {
		fail(w, 404, "Source batch not found for this client")
		return
	}
	if b.Revision != req.ExpectedRevision {
		replyNamedTemplateError(w, synonymError(409, "STALE_MAPPING_REVISION", "Source revision changed; review current mappings before requesting suggestions"))
		return
	}
	var table *Table
	for _, t := range b.Tables {
		if t.ID == req.TableID {
			copy := t
			table = &copy
			break
		}
	}
	if table == nil {
		fail(w, 404, "Source table not found for this client")
		return
	}
	t := *table
	if req.Grain != "monthly" && req.Grain != "daily" {
		fail(w, 400, "Declare daily or monthly row grain before dictionary review")
		return
	}
	t.Grain, t.Collapse = req.Grain, req.Collapse
	if req.SourceSelectionFingerprint == "" || req.SourceSelectionFingerprint != namedTemplateSourceFingerprint(t) {
		replyNamedTemplateError(w, synonymError(409, "STALE_SOURCE_SELECTION", "Source selection changed; review current source evidence"))
		return
	}
	if t.TemplateOnly || len(req.Columns) == 0 || len(req.Columns) > 100 {
		fail(w, 400, "Choose 1–100 populated-source columns for context review")
		return
	}
	draft := t.Mappings
	if req.DraftMappings != nil {
		draft = *req.DraftMappings
	}
	t.Mappings = map[string]string{}
	for k, v := range draft {
		if _, ok := synonymColumn(t, k); !ok || (v != "" && synonymTargetType(v) == "") {
			fail(w, 400, "Draft contains an unsupported source or target")
			return
		}
		t.Mappings[k] = v
	}
	templateKeys := map[string]bool{}
	if req.TemplateReference != nil {
		if req.ProfileReference != nil {
			fail(w, 400, "Choose one reviewed template or legacy profile")
			return
		}
		p, err := namedTemplateHead(store.NamedTemplates, client, req.TemplateReference.ID)
		if err != nil {
			replyNamedTemplateError(w, err)
			return
		}
		comparison := compareNamedTemplate(p, t)
		if p.Version != req.TemplateReference.Version || !comparison.Compatible {
			replyNamedTemplateError(w, synonymError(409, "STALE_TEMPLATE_VERSION", "Template changed or is incompatible; compare it again before using dictionary suggestions"))
			return
		}
		for k, v := range comparison.Mappings {
			if !hasMappingKey(t.Mappings, k) {
				t.Mappings[k] = v
				templateKeys[k] = true
			}
		}
	}
	if err := validateProfileReference(client, t, req.ProfileReference); err != nil {
		replyNamedTemplateError(w, synonymError(409, "STALE_PROFILE_VERSION", err.Error()))
		return
	}
	if req.ProfileReference != nil {
		// This explicit current reference authorizes comparison with that version,
		// rather than relying on an older persisted intake-time snapshot. Refresh
		// only this detached copy; keep the exact source pin and manual draft keys.
		fingerprint := t.SourceSelectionFingerprint
		suggestSavedProfiles(client, &t)
		t.SourceSelectionFingerprint = fingerprint
	}
	suggestMappingProposals(client, &t)
	byKey := map[string]MappingProposal{}
	for _, p := range t.MappingProposals {
		if templateKeys[p.SourceKey] {
			p.Origin = "client_template"
			p.RuleID = "client-template:" + req.TemplateReference.ID
			p.Reason = "The reviewed client template takes precedence, including its unused columns."
		}
		byKey[p.SourceKey] = p
	}
	out := []SynonymSuggestion{}
	seen := map[string]bool{}
	for _, choice := range req.Columns {
		col, ok := synonymColumn(t, choice.SourceKey)
		if !ok || seen[choice.SourceKey] || !synonymContextValid(choice.Context) {
			fail(w, 400, "Each unique column needs explicit source purpose, domain, data type, units and profile context")
			return
		}
		seen[choice.SourceKey] = true
		out = append(out, resolveSynonymSuggestion(client, t, col, choice.Context, store.MappingSynonyms, byKey[col.Key]))
	}
	// Neither a dictionary nor a shared candidate may silently collide with a
	// manual choice or another requested suggestion.
	targets := map[string]int{}
	for _, v := range t.Mappings {
		if v != "" {
			targets[v]++
		}
	}
	for _, p := range out {
		if p.Status == "suggested" && p.Target != "" {
			targets[p.Target]++
		}
	}
	for i, p := range out {
		if p.Status == "suggested" && targets[p.Target] > 1 {
			out[i].Status = "conflict"
			out[i].Target = ""
			out[i].CandidateTargets = []string{p.Target}
			out[i].Reason = "Another chosen or suggested column uses this field. Choose the authoritative source manually."
		}
	}
	reply(w, 200, map[string]any{"batch_id": b.ID, "table_id": t.ID, "batch_revision": b.Revision, "source_selection_fingerprint": namedTemplateSourceFingerprint(t), "suggestions": out, "review_required": true, "policy": synonymPolicy, "ai_status": "not_configured", "semantic_layer": synonymLayer, "legal_classification": "not_assessed"})
}

// A learning payload may not smuggle unsupported legal/policy fields through
// the legacy mapping decoder's otherwise permissive request envelope.
func (v *SynonymLearningInput) UnmarshalJSON(raw []byte) error {
	type plain SynonymLearningInput
	var decoded plain
	d := json.NewDecoder(strings.NewReader(string(raw)))
	d.DisallowUnknownFields()
	if err := d.Decode(&decoded); err != nil {
		return err
	}
	*v = SynonymLearningInput(decoded)
	return nil
}
