// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Mapping assist (RUN05, D-026). For columns that no template, synonym or
// dictionary entry matches ("unresolved"), the embedding model compares
// the header's meaning with every Records field (its label, help and the
// headers the dictionaries already know for it) and proposes the closest
// fields as an "AI suggestion" with a confidence kept below every
// dictionary source. Nothing is mapped until the user picks the field;
// a picked field is a manual decision on convert, so S's learning turns it
// into an org synonym like any other (mapping_learning.go).
//
// Only header text is embedded, never the column's values; the values'
// shape (numeric or not) is checked locally to drop money and number
// fields for text columns.

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"interim-registers/aiclient"
	"interim-registers/aisvc"
)

type aiMapTargets struct {
	ids  []string    // target of each vector (a target has several)
	vecs [][]float32 // its description and the headers known for it
}

var aiMapTargetCache sync.Map // embed model@url → *aiMapTargets

// aiFieldHints describe fields whose label is only their column name.
var aiFieldHints = map[string]string{
	"employee_code": "employee code, employee number, staff id", "name": "employee name, worker name, full name",
	"father_or_spouse": "father's or husband's name", "gender": "gender, sex (male, female, transgender)",
	"dob": "date of birth", "doj": "date of joining, date of appointment", "dol": "date of leaving, date of exit, date of resignation",
	"designation": "designation, job title, post", "department": "department, division, section", "location_name": "work location, site, branch, establishment",
	"period": "wage period, salary month", "uan": "universal account number (EPF UAN)", "pf_no": "provident fund account number",
	"esi_no": "ESI insurance number (IP number)", "aadhaar_masked": "Aadhaar number (last four digits)", "bank_account_masked": "bank account number (last four digits)",
	"bank_ifsc": "bank IFSC code", "mobile": "mobile phone number", "pan": "PAN, permanent account number",
	"days_worked": "days worked, days present, attendance days", "days_payable": "paid days, payable days", "weekly_offs": "weekly off days, rest days",
	"holidays": "paid holidays, national and festival holidays", "ot_hours": "overtime hours", "ot_rate": "overtime rate per hour",
	"rate_of_wages": "rate of wages, monthly or daily wage rate", "gross": "gross wages, gross salary, total earnings",
	"total_deductions": "total deductions", "net_paid": "net wages paid, net salary, take-home pay", "payment_date": "date of payment of wages",
	"payment_mode": "mode of payment (bank transfer, cash, cheque)", "remarks": "remarks, notes", "skill_category": "skill category (unskilled, semi-skilled, skilled, highly skilled)",
	"normal_hours": "normal working hours", "contractor": "contractor's name", "address": "present address", "permanent_address": "permanent address",
}

// aiTargetTexts lists, for each Records field, a description and up to a
// dozen headers the dictionaries already know for it (English first, then
// other languages and scripts). Each text is embedded on its own; a field
// scores its best match, which suits short, varied payroll headers.
func aiTargetTexts() ([]string, []string) {
	known := map[string][]string{}
	seen := map[string]bool{}
	addKnown := func(target, label string) {
		k := target + "|" + strings.ToLower(label)
		if label == "" || seen[k] {
			return
		}
		seen[k] = true
		known[target] = append(known[target], label)
	}
	var other []recordsDictEntry
	for _, e := range recordsDict.entries {
		if e.Ambiguous || e.Target == "" || e.Confidence != "HIGH" {
			continue
		}
		if e.Lang == "en" && len(known[e.Target]) < 8 {
			addKnown(e.Target, e.Display)
		} else if e.Lang != "en" {
			other = append(other, e)
		}
	}
	perOther := map[string]int{}
	for _, e := range other {
		if perOther[e.Target] < 4 {
			perOther[e.Target]++
			addKnown(e.Target, e.Display)
		}
	}
	for k, t := range curatedAliases {
		if len(known[t]) < 14 {
			addKnown(t, k)
		}
	}
	var ids, texts []string
	for _, t := range mappingTargets() {
		if t.Group == "attendance" {
			continue // day columns d1..d31 are matched by the dictionaries
		}
		desc := t.Label
		if h := aiFieldHints[t.ID]; h != "" {
			desc += ": " + h
		}
		if t.Help != "" {
			desc += ". " + t.Help
		}
		ids, texts = append(ids, t.ID), append(texts, aiCleanData(desc, 300))
		for _, k := range known[t.ID] {
			ids, texts = append(ids, t.ID), append(texts, aiCleanData(k, 120))
		}
	}
	return ids, texts
}

// aiTargetsFor returns the field vectors for c's embedding model, from
// memory, from the cache file under dir (keyed by model and the exact
// texts), or by embedding them now.
func aiTargetsFor(ctx context.Context, c *aiclient.Client, dir string) (*aiMapTargets, error) {
	cfg := c.Config()
	key := cfg.EmbedModel + "@" + cfg.EmbedURL
	if x, ok := aiMapTargetCache.Load(key); ok {
		return x.(*aiMapTargets), nil
	}
	ids, texts := aiTargetTexts()
	fp := aiHash(cfg.EmbedModel + "\x00" + strings.Join(ids, "\x00") + "\x00" + strings.Join(texts, "\x00"))
	file := ""
	if dir != "" {
		file = filepath.Join(dir, "ai", "field-vectors-"+fp[:24]+".json")
		if b, err := os.ReadFile(file); err == nil { // #nosec G304 -- name built from a hash under DataDir
			var v [][]float32
			if json.Unmarshal(b, &v) == nil && len(v) == len(ids) {
				x, _ := aiMapTargetCache.LoadOrStore(key, &aiMapTargets{ids: ids, vecs: v})
				return x.(*aiMapTargets), nil
			}
		}
	}
	vecs, err := c.Embed(ctx, texts)
	if err != nil {
		return nil, err
	}
	if file != "" && os.MkdirAll(filepath.Dir(file), 0o750) == nil {
		if b, err := json.Marshal(vecs); err == nil {
			_ = os.WriteFile(file, b, 0o600) // a cache: losing it only costs a re-embedding
		}
	}
	x, _ := aiMapTargetCache.LoadOrStore(key, &aiMapTargets{ids: ids, vecs: vecs})
	return x.(*aiMapTargets), nil
}

var aiMapWarming sync.Map // embed model@url → chan struct{} (closed when ready or failed)

// aiTargetsWait starts embedding the fields in the background (once per
// model) and waits up to wait for them; nil means "still warming up".
func aiTargetsWait(c *aiclient.Client, dir string, wait time.Duration) *aiMapTargets {
	cfg := c.Config()
	key := cfg.EmbedModel + "@" + cfg.EmbedURL
	if x, ok := aiMapTargetCache.Load(key); ok {
		return x.(*aiMapTargets)
	}
	ch := make(chan struct{})
	if prev, loaded := aiMapWarming.LoadOrStore(key, ch); loaded {
		ch = prev.(chan struct{})
	} else {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
			defer cancel()
			_, err := aiTargetsFor(ctx, c, dir)
			close(ch)
			if err != nil {
				aiMapWarming.Delete(key) // try again on the next request
			}
		}()
	}
	select {
	case <-ch:
	case <-time.After(wait):
		return nil
	}
	if x, ok := aiMapTargetCache.Load(key); ok {
		return x.(*aiMapTargets)
	}
	return nil
}

type aiMapSuggestion struct {
	Index        int                 `json:"index"`
	Header       string              `json:"header"`
	Target       string              `json:"target"`
	Label        string              `json:"label"`
	Similarity   float64             `json:"similarity"`
	Confidence   float64             `json:"confidence"`
	Source       string              `json:"source"` // ai_embedding
	Rationale    string              `json:"rationale"`
	Alternatives []map[string]string `json:"alternatives,omitempty"`
}

const aiMapRationale = "AI suggestion: the header means much the same as this field (self-hosted embedding model, header text only). Check meaning, units and period before you choose it; it is not applied until you do."

func (s *Server) handleAIMappingSuggest(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	ms, e := s.mappingSessionFor(a, p["id"])
	if e != nil {
		return e
	}
	view, e := s.mappingView(a, ms, "")
	if e != nil {
		return e
	}
	props, _ := view["columns"].([]mapProposal)
	req := aisvc.MapHeadersRequest{}
	var idx []int
	for _, p := range props {
		switch p.Status {
		case "unresolved":
			req.Headers, req.Samples, idx = append(req.Headers, p.Header), append(req.Samples, p.Samples), append(idx, p.Index)
		case "proposed":
			if !summableTargets[p.Target] {
				req.Exclude = append(req.Exclude, p.Target)
			}
		}
	}
	if len(req.Headers) == 0 {
		writeJSON(w, http.StatusOK, map[string]any{"suggestions": []aiMapSuggestion{}, "label": "AI suggestion", "note": ""})
		return nil
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()
	// Records calls the AI service like any other module (ai_service.go).
	res, err := s.aiService().MapHeaders(aiWithCaller(ctx, a), req)
	if err != nil {
		return aiAPIErr(err)
	}
	if res.Result.Warming {
		writeJSON(w, http.StatusOK, map[string]any{"suggestions": []aiMapSuggestion{}, "warming": true, "label": "AI suggestion",
			"note": "AI suggestions are being prepared for the first time on this server; try again in a few minutes. Choose the fields yourself meanwhile."})
		return nil
	}
	out := []aiMapSuggestion{}
	for _, m := range res.Result.Matches {
		out = append(out, aiMapSuggestion{Index: idx[m.Index], Header: m.Header, Target: m.Target, Label: m.Label, Similarity: m.Similarity, Confidence: m.Confidence,
			Source: "ai_embedding", Rationale: aiMapRationale, Alternatives: m.Alternatives})
	}
	writeJSON(w, http.StatusOK, map[string]any{"suggestions": out, "model": res.Model, "needs_human_confirmation": true,
		"label": "AI suggestion", "note": "Suggestions for columns the dictionaries did not match. None is applied until you choose it; your choice is learned as an organisation synonym when you convert."})
	return nil
}

// aiSuggestColumns proposes fields for the unresolved columns of props.
func aiSuggestColumns(ctx context.Context, c *aiclient.Client, tg *aiMapTargets, props []mapProposal, minSim float64) ([]aiMapSuggestion, string, error) {
	model := c.Config().EmbedModel
	taken := map[string]bool{}
	var open []mapProposal
	for _, p := range props {
		switch p.Status {
		case "proposed":
			if !summableTargets[p.Target] {
				taken[p.Target] = true
			}
		case "unresolved":
			open = append(open, p)
		}
	}
	out := []aiMapSuggestion{}
	if len(open) == 0 {
		return out, model, nil
	}
	texts := make([]string, len(open))
	for i, p := range open {
		texts[i] = aiCleanData(p.Header, 120)
	}
	hv, err := c.Embed(ctx, texts)
	if err != nil {
		return nil, model, err
	}
	for i, p := range open {
		numeric := aiNumericShare(p.Samples)
		type cand struct {
			id  string
			sim float64
		}
		best := map[string]float64{}
		for j, id := range tg.ids {
			t := targetIndex[id]
			if taken[id] {
				continue
			}
			if (t.Kind == "money" || t.Kind == "number") && len(p.Samples) > 0 && numeric < 0.6 {
				continue // a text column cannot hold an amount or a count
			}
			if sim := aiclient.Cosine(hv[i], tg.vecs[j]); sim >= minSim && sim > best[id] {
				best[id] = sim
			}
		}
		var cs []cand
		for id, sim := range best {
			cs = append(cs, cand{id, sim})
		}
		if len(cs) == 0 {
			continue
		}
		sort.Slice(cs, func(a, b int) bool {
			if cs[a].sim != cs[b].sim {
				return cs[a].sim > cs[b].sim
			}
			return cs[a].id < cs[b].id
		})
		top := cs[0]
		sg := aiMapSuggestion{Index: p.Index, Header: p.Header, Target: top.id, Label: targetIndex[top.id].Label, Similarity: aiRound(top.sim),
			Confidence: aiRound(min(0.55, top.sim*0.6)), Source: "ai_embedding", Rationale: aiMapRationale}
		for _, x := range cs[1:min(len(cs), 3)] {
			sg.Alternatives = append(sg.Alternatives, map[string]string{"target": x.id, "label": targetIndex[x.id].Label, "similarity": strconv.FormatFloat(aiRound(x.sim), 'f', 2, 64)})
		}
		out = append(out, sg)
	}
	return out, model, nil
}

func aiRound(f float64) float64 { return float64(int(f*100+0.5)) / 100 }

// aiNumericShare is the share of sample values that read as numbers.
func aiNumericShare(samples []string) float64 {
	if len(samples) == 0 {
		return 0
	}
	n := 0
	for _, v := range samples {
		v = strings.NewReplacer(",", "", "₹", "", "Rs.", "", "Rs", "", " ", "").Replace(strings.TrimSpace(v))
		if _, err := strconv.ParseFloat(v, 64); err == nil {
			n++
		}
	}
	return float64(n) / float64(len(samples))
}
