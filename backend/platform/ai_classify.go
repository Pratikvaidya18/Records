// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Allowance classification assist (R08.06, RUN07 facts, the s.2(y) 50%
// rule; D-026). For a pay component whose treatment is unknown, Records
// suggests:
//
//	(a) the canonical component (basic, DA, HRA, conveyance, special,
//	    overtime, bonus, leave encashment, reimbursement, other);
//	(b) its Code on Wages s.2(y) treatment with the clause;
//	(c) its PF (EPF Act wages) and ESI (ESI Act s.2(22)) treatment.
//
// The evidence, in order of weight: the employer's own past decisions (an
// organisation or client synonym that already maps the name, and that
// component's recorded classification), the name's meaning (embedding
// similarity to the known names of each component, in English, Hindi and
// other scripts, with the chat model choosing only between close
// candidates), and the pattern of the column's values in the data (fixed
// or variable, paid to all or some). The statutory treatment of each
// component, with its citation, comes from aicorpus/allowances.v1.json,
// not from the model. The result is an "AI suggestion": it changes nothing
// until a person records the decision through the classification step,
// which is then the organisation's (or client's) own decision and the
// evidence for the next suggestion.

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"interim-registers/aiclient"
	"interim-registers/aisvc"
)

//go:embed aicorpus/allowances.v1.json
var aiAllowancesJSON []byte

type aiTreatment struct {
	Treatment string `json:"treatment,omitempty"`
	Class     string `json:"class,omitempty"`
	Clause    string `json:"clause,omitempty"`
	Cite      string `json:"cite"`
}

type aiAllowanceClass struct {
	ID      string      `json:"id"`
	Label   string      `json:"label"`
	Key     string      `json:"key"`
	Aliases []string    `json:"aliases"`
	S2Y     aiTreatment `json:"s2y"`
	PF      aiTreatment `json:"pf"`
	ESI     aiTreatment `json:"esi"`
}

var aiAllowances = func() struct {
	Version string             `json:"version"`
	Note    string             `json:"note"`
	Classes []aiAllowanceClass `json:"classes"`
} {
	var d struct {
		Version string             `json:"version"`
		Note    string             `json:"note"`
		Classes []aiAllowanceClass `json:"classes"`
	}
	if err := json.Unmarshal(aiAllowancesJSON, &d); err != nil {
		panic("platform: aicorpus/allowances.v1.json: " + err.Error())
	}
	return d
}()

func aiAllowanceByID(id string) *aiAllowanceClass {
	for i := range aiAllowances.Classes {
		if aiAllowances.Classes[i].ID == id {
			return &aiAllowances.Classes[i]
		}
	}
	return nil
}

// aiAllowanceForKey is the canonical class of a Records earning key.
var aiAllowanceForKey = map[string]string{"basic": "basic", "da": "da", "hra": "hra", "conveyance": "conveyance", "special": "special",
	"ot_wages": "overtime", "bonus": "bonus", "leave_encashment": "leave_encashment", "washing_allowance": "reimbursement",
	"medical_allowance": "reimbursement", "other_allowance": "other", "incentive": "other"}

// ---------- vectors ----------

type aiAllowVecs struct {
	ids  []string
	vecs [][]float32
}

var aiAllowCache sync.Map // embed model@url → *aiAllowVecs

func aiAllowanceVectors(ctx context.Context, c *aiclient.Client) (*aiAllowVecs, error) {
	cfg := c.Config()
	key := cfg.EmbedModel + "@" + cfg.EmbedURL
	if x, ok := aiAllowCache.Load(key); ok {
		return x.(*aiAllowVecs), nil
	}
	var ids, texts []string
	for _, cl := range aiAllowances.Classes {
		ids, texts = append(ids, cl.ID), append(texts, cl.Label)
		for _, a := range cl.Aliases {
			ids, texts = append(ids, cl.ID), append(texts, a)
		}
	}
	v, err := c.Embed(ctx, texts)
	if err != nil {
		return nil, err
	}
	x, _ := aiAllowCache.LoadOrStore(key, &aiAllowVecs{ids: ids, vecs: v})
	return x.(*aiAllowVecs), nil
}

// ---------- values pattern ----------

type aiPayPattern struct {
	Employees int     `json:"employees"`
	Paid      int     `json:"paid"`
	PaidShare float64 `json:"paid_share"`
	Fixed     bool    `json:"fixed"`   // the same amount every month for each employee paid
	Months    int     `json:"months"`  // months seen
	Summary   string  `json:"summary"` // one sentence
}

// aiPatternOf reads how an earning key is paid in a dataset: to all or
// some employees, the same amount every month or varying.
func aiPatternOf(months []monthLike, key string, employees int) *aiPayPattern {
	byEmp := map[string][]float64{}
	monthsSeen := map[string]bool{}
	for _, m := range months {
		v, ok := new(big.Rat).SetString(m.earnings[key])
		if !ok {
			continue
		}
		f, _ := v.Float64()
		if f == 0 {
			continue
		}
		byEmp[m.emp] = append(byEmp[m.emp], f)
		monthsSeen[m.period] = true
	}
	if employees == 0 || len(byEmp) == 0 {
		return nil
	}
	p := &aiPayPattern{Employees: employees, Paid: len(byEmp), Months: len(monthsSeen), Fixed: true}
	p.PaidShare = math.Round(float64(p.Paid)/float64(employees)*100) / 100
	for _, vs := range byEmp {
		for _, v := range vs[1:] {
			if math.Abs(v-vs[0]) > 0.5 {
				p.Fixed = false
			}
		}
	}
	who := "paid to all employees"
	if p.PaidShare < 0.95 {
		who = fmt.Sprintf("paid to %d of %d employees", p.Paid, employees)
	}
	how := "the same amount every month"
	if !p.Fixed {
		how = "an amount that varies from month to month"
	} else if p.Months < 2 {
		how = "one month of data, so fixed or variable is not known"
	}
	p.Summary = who + ", " + how
	return p
}

type monthLike struct {
	emp, period string
	earnings    map[string]string
}

// ---------- suggestion ----------

type aiClassSuggestion struct {
	Name         string              `json:"name"`
	Component    string              `json:"component"`
	ComponentKey string              `json:"component_key"`
	Label        string              `json:"component_label"`
	Confidence   float64             `json:"confidence"`
	S2Y          aiTreatment         `json:"s2y"`
	PF           aiTreatment         `json:"pf"`
	ESI          aiTreatment         `json:"esi"`
	Reasoning    []string            `json:"reasoning"`
	Basis        string              `json:"basis"` // past_decision | name_meaning | name_meaning_model | name_words
	Pattern      *aiPayPattern       `json:"pattern,omitempty"`
	Alternatives []map[string]string `json:"alternatives,omitempty"`
	Source       string              `json:"source"` // ai_suggestion
	Label2       string              `json:"label"`
	Note         string              `json:"note"`
}

const aiClassNote = "AI suggestion: check the reasoning and citations, then record the decision yourself in the classification step. Nothing is applied until you do. Not legal advice."

func (s *Server) handleAIClassify(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		Name      string `json:"name"`
		Key       string `json:"key"`
		DatasetID string `json:"dataset_id"`
		Period    string `json:"period"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	name, ok := cleanText(in.Name, 120)
	if !ok || strings.TrimSpace(name) == "" {
		return errf(http.StatusBadRequest, "bad_name", "give the component's name as it appears in your payroll (at most 120 characters)")
	}
	if in.Key != "" {
		if _, ok := earningLabels[in.Key]; !ok {
			return errf(http.StatusBadRequest, "unknown_component", "unknown earning component %q", in.Key)
		}
	}
	var pat *aisvc.PaymentPattern
	if in.DatasetID != "" && in.Key != "" {
		ds, locs, e := s.scopeFor(a, in.DatasetID, nil, nil)
		if e != nil {
			return e
		}
		var periods []string
		if validPeriod(in.Period) {
			periods = []string{in.Period}
		}
		sub := filterDataset(ds, locs, periods)
		ms := make([]monthLike, 0, len(sub.Months))
		for _, m := range sub.Months {
			ms = append(ms, monthLike{emp: m.EmployeeCode, period: m.Period, earnings: m.Earnings})
		}
		if p := aiPatternOf(ms, in.Key, len(sub.Employees)); p != nil {
			x := aisvc.PaymentPattern(*p)
			pat = &x
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Minute)
	defer cancel()
	// Records calls the AI service like any other module (ai_service.go).
	res, err := s.aiService().ClassifyAllowance(aiWithCaller(ctx, a), aisvc.AllowanceRequest{Name: name, Key: in.Key, Pattern: pat})
	if err != nil {
		return aiAPIErr(err)
	}
	x := res.Result
	writeJSON(w, http.StatusOK, map[string]any{"name": x.Name, "component": x.Component, "component_key": x.ComponentKey, "component_label": x.Label,
		"confidence": res.Confidence, "s2y": x.S2Y, "pf": x.PF, "esi": x.ESI, "reasoning": res.Reasons, "basis": x.Basis, "pattern": pat,
		"alternatives": x.Alternatives, "source": "ai_suggestion", "label": res.Label, "model": res.Model, "note": aiClassNote, "needs_human_confirmation": true})
	return nil
}

// aiClassify suggests a classification for name (and the earning key it is
// mapped to, if any) with the evidence available.
func (s *Server) aiClassify(ctx context.Context, c *aiclient.Client, a *authCtx, name, key string, pat *aiPayPattern) (aiClassSuggestion, string, error) {
	model := c.Config().EmbedModel
	var reasons []string
	comp, basis, conf := "", "", 0.0
	var alts []map[string]string
	// 1. the employer's own past decisions
	if a != nil {
		if syn, ok := s.scopedSynonyms(a)[mapLabel(name)]; ok && strings.HasPrefix(syn.Target, "earn_") {
			k := strings.TrimPrefix(syn.Target, "earn_")
			if id := aiAllowanceForKey[k]; id != "" {
				comp, basis, conf = id, "past_decision", 0.9
				reasons = append(reasons, fmt.Sprintf("Your organisation already maps “%s” to %s (%s synonym).", name, earningLabels[k], syn.Origin))
				key = k
			}
		}
		if key != "" {
			if d, ok := s.scopedClasses(a.Org.ID, s.clientScope(a))[key]; ok && d.Class != "" {
				reasons = append(reasons, fmt.Sprintf("You classified %s as %s%s on %s: %s", earningLabels[key], d.Class, aiClauseText(d.Clause), d.DecidedAt.Format("02-01-2006"), truncate(d.Note, 120)))
			}
		}
	}
	// 2. the name's meaning
	if comp == "" {
		var err error
		comp, conf, alts, basis, err = s.aiClassifyName(ctx, c, name, pat)
		if err != nil {
			return aiClassSuggestion{Name: name}, model, err
		}
		if basis == "name_meaning_model" {
			model = c.Config().ChatModel
		}
		reasons = append(reasons, fmt.Sprintf("The name “%s” is closest in meaning to %s.", name, aiAllowanceByID(comp).Label))
	}
	cl := aiAllowanceByID(comp)
	sg := aiClassSuggestion{Name: name, Component: cl.ID, ComponentKey: cl.Key, Label: cl.Label, Confidence: aiRound(min(conf, 0.9)),
		S2Y: cl.S2Y, PF: cl.PF, ESI: cl.ESI, Basis: basis, Pattern: pat, Alternatives: alts, Source: "ai_suggestion", Label2: "AI suggestion", Note: aiClassNote}
	// 3. the values pattern refines PF where the law turns on it
	if pat != nil {
		reasons = append(reasons, "In your data it is "+pat.Summary+".")
		if cl.PF.Treatment == "Conditional" && pat.PaidShare >= 0.95 && pat.Fixed && pat.Months >= 2 {
			sg.PF = aiTreatment{Treatment: "Include", Cite: cl.PF.Cite + ". It is paid to all, in a fixed amount, so it reads as part of basic wages."}
		}
		if (cl.ID == "special" || cl.ID == "other") && !pat.Fixed {
			reasons = append(reasons, "A varying amount suggests a performance-linked payment: check whether it is an incentive, commission (s.2(y)(i)) or overtime (s.2(y)(h)).")
		}
	}
	reasons = append(reasons, aiAllowances.Note)
	sg.Reasoning = reasons
	return sg, model, nil
}

func aiClauseText(c string) string {
	if c == "" {
		return ""
	}
	return " under clause (" + c + ")"
}

// aiClassifyName ranks the components by the meaning of name. The chat
// model decides only between close candidates, choosing from them alone.
func (s *Server) aiClassifyName(ctx context.Context, c *aiclient.Client, name string, pat *aiPayPattern) (string, float64, []map[string]string, string, error) {
	type cand struct {
		id  string
		sim float64
	}
	var cs []cand
	basis := "name_meaning"
	if c.HasEmbed() {
		av, err := aiAllowanceVectors(ctx, c)
		if err != nil {
			return "", 0, nil, "", err
		}
		qv, err := c.Embed(ctx, []string{aiCleanData(name, 120)})
		if err != nil {
			return "", 0, nil, "", err
		}
		best := map[string]float64{}
		for i, id := range av.ids {
			if sim := aiclient.Cosine(qv[0], av.vecs[i]); sim > best[id] {
				best[id] = sim
			}
		}
		for id, sim := range best {
			cs = append(cs, cand{id, sim})
		}
	} else {
		basis = "name_words"
		terms := aiQueryTerms(name)
		for _, cl := range aiAllowances.Classes {
			n := 0
			for _, al := range append([]string{cl.Label}, cl.Aliases...) {
				n = max(n, aiOverlap(terms, al))
			}
			cs = append(cs, cand{cl.ID, float64(n) / float64(max(1, len(terms)))})
		}
	}
	sort.Slice(cs, func(i, j int) bool {
		if cs[i].sim != cs[j].sim {
			return cs[i].sim > cs[j].sim
		}
		return cs[i].id < cs[j].id
	})
	top := cs[0]
	var alts []map[string]string
	for _, x := range cs[1:min(3, len(cs))] {
		alts = append(alts, map[string]string{"component": x.id, "label": aiAllowanceByID(x.id).Label, "similarity": fmt.Sprintf("%.2f", x.sim)})
	}
	if c.HasChat() && c.HasEmbed() && len(cs) > 1 && (top.sim-cs[1].sim < 0.03 || top.sim < 0.6) {
		ids := []string{}
		for _, x := range cs[:min(3, len(cs))] {
			ids = append(ids, x.id)
		}
		if pick := aiClassifyByModel(ctx, c, name, ids, pat); pick != "" {
			for _, x := range cs {
				if x.id == pick {
					top = x
				}
			}
			basis = "name_meaning_model"
		}
	}
	return top.id, top.sim * 0.9, alts, basis, nil
}

func aiClassifyByModel(ctx context.Context, c *aiclient.Client, name string, ids []string, pat *aiPayPattern) string {
	var b strings.Builder
	for _, id := range ids {
		cl := aiAllowanceByID(id)
		b.WriteString("- " + id + ": " + cl.Label + " (for example " + strings.Join(cl.Aliases[:min(4, len(cl.Aliases))], ", ") + ")\n")
	}
	hint := ""
	if pat != nil {
		hint = "\nIn the payroll it is " + pat.Summary + "."
	}
	schema, _ := json.Marshal(map[string]any{"type": "object", "additionalProperties": false, "required": []string{"component"},
		"properties": map[string]any{"component": map[string]any{"type": "string", "enum": ids}}})
	system := "You classify one Indian payroll pay component by its name. Choose the closest component from this list only:\n" + b.String() + aiDataRule + "\nReply with JSON only."
	out, err := c.Chat(ctx, aiclient.ChatRequest{Messages: []aiclient.Message{{Role: "system", Content: system},
		{Role: "user", Content: "<source id=\"name\">" + aiCleanData(name, 120) + hint + "</source>"}}, MaxTokens: 20, Schema: schema, SchemaName: "component"})
	if err != nil {
		return ""
	}
	var r struct {
		Component string `json:"component"`
	}
	if json.Unmarshal([]byte(out.Text), &r) != nil || !contains(ids, r.Component) {
		return ""
	}
	return r.Component
}
