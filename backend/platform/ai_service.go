// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// The AI service (/svc/ai/v1, contract in backend/aisvc and its OpenAPI
// file; D-026): the implementation of each operation. The shared service
// host serves it to every module (ai_svc_host.go), and Records' own screens
// call it through that host with the signed-in user as the caller.
//
// The caller is carried in the context: tenant scoping, capabilities, rate
// limits and the audit entry follow the user (or, for another module, its
// service account and tenant). Every response says whether a person must
// confirm it.

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"interim-registers/aiclient"
	"interim-registers/aisvc"
)

type aiCallerKey struct{}

func aiWithCaller(ctx context.Context, a *authCtx) context.Context {
	return context.WithValue(ctx, aiCallerKey{}, a)
}

func aiCaller(ctx context.Context) *authCtx {
	a, _ := ctx.Value(aiCallerKey{}).(*authCtx)
	return a
}

// aiService is the AI service Records itself calls: through the shared
// service host (UseAIService, ai_svc_host.go) when it is wired, as every
// other module does; in process only where no host is wired (unit tests).
func (s *Server) aiService() aisvc.Service {
	if c, ok := aiSvcClients.Load(s); ok {
		return aiRecordsClient{c: c.(*aisvc.Client)}
	}
	return aiLocal{s: s}
}

// aiLocal is the in-process implementation.
type aiLocal struct{ s *Server }

var _ aisvc.Service = aiLocal{}

func aiSvcErr(e *apiError) error {
	if e == nil {
		return nil
	}
	return &aisvc.Error{Status: e.Status, Code: e.Code, Msg: e.Msg}
}

// gate checks the caller and the feature and counts the request.
func (l aiLocal) gate(ctx context.Context, feature string) (*authCtx, aiState, error) {
	a := aiCaller(ctx)
	if a == nil {
		return nil, aiState{}, &aisvc.Error{Status: http.StatusUnauthorized, Code: "unauthorized", Msg: "no caller"}
	}
	st, e := l.s.aiGate(a, feature)
	return a, st, aiSvcErr(e)
}

func aiCitationsOf(src []aiSource) []aisvc.Citation {
	out := make([]aisvc.Citation, 0, len(src))
	for _, x := range src {
		out = append(out, aisvc.Citation{ID: x.ID, Kind: x.Kind, Title: x.Title, Ref: x.Ref, Href: x.Href})
	}
	return out
}

// ---------- grounded Q&A ----------

func (l aiLocal) Ask(ctx context.Context, r aisvc.AskRequest) (aisvc.Response[aisvc.Answer], error) {
	var out aisvc.Response[aisvc.Answer]
	q := strings.TrimSpace(r.Question)
	if n := utf8.RuneCountInString(q); n < 3 || n > aiMaxQuestion {
		return out, &aisvc.Error{Status: http.StatusBadRequest, Code: "bad_question", Msg: fmt.Sprintf("ask in 3 to %d characters", aiMaxQuestion)}
	}
	if r.Period != "" && !validPeriod(r.Period) {
		return out, &aisvc.Error{Status: http.StatusBadRequest, Code: "invalid_period", Msg: "period must be YYYY-MM"}
	}
	a, st, err := l.gate(ctx, "assistant")
	if err != nil {
		return out, err
	}
	res := l.s.aiAnswer(ctx, st.Client, a, q, r.Period)
	out = aisvc.Response[aisvc.Answer]{Result: aisvc.Answer{Answer: res.Answer, Tools: res.Tools, Notes: res.Notes, Sources: aiCitationsOf(res.Sources)},
		Status: res.Status, Citations: aiCitationsOf(res.Citations), NeedsHumanConfirmation: true, Label: res.Label, Model: res.Model, LatencyMS: res.LatencyMS,
		Reasons: []string{"Answered only from the cited Records sources; numbers must appear in a cited source."}}
	if res.Status == "answered" {
		out.Status, out.Confidence = "ok", 0.6
	}
	return out, nil
}

// ---------- header mapping ----------

func (l aiLocal) MapHeaders(ctx context.Context, r aisvc.MapHeadersRequest) (aisvc.Response[aisvc.HeaderMapping], error) {
	var out aisvc.Response[aisvc.HeaderMapping]
	if len(r.Headers) == 0 || len(r.Headers) > 500 {
		return out, &aisvc.Error{Status: http.StatusBadRequest, Code: "bad_headers", Msg: "give 1 to 500 headers"}
	}
	a, st, err := l.gate(ctx, "mapping")
	if err != nil {
		return out, err
	}
	out.Label, out.NeedsHumanConfirmation = "AI suggestion", true
	start := time.Now()
	tg := aiTargetsWait(st.Client, l.s.cfg.DataDir, 20*time.Second)
	if tg == nil {
		out.Status, out.Result.Warming = "unavailable", true
		out.Reasons = []string{"The field descriptions are being embedded for the first time on this server; try again in a few minutes."}
		return out, nil
	}
	minSim := r.MinSimilarity
	if minSim <= 0 {
		minSim = float64(l.s.settingInt("", "ai.mapping_min_similarity")) / 100
	}
	props := make([]mapProposal, len(r.Headers), len(r.Headers)+len(r.Exclude))
	for i, h := range r.Headers {
		props[i] = mapProposal{Header: aiPlainText(h, 200), Index: i, Status: "unresolved"}
		if i < len(r.Samples) {
			props[i].Samples = r.Samples[i]
		}
	}
	for _, x := range r.Exclude {
		props = append(props, mapProposal{Header: "", Index: -1, Status: "proposed", Target: x})
	}
	sg, model, err := aiSuggestColumns(ctx, st.Client, tg, props, minSim)
	outcome := "suggested"
	if err != nil {
		outcome = "unavailable"
	}
	l.s.aiAuditCall(a, "mapping", model, strings.Join(r.Headers, "\n"), fmt.Sprint(len(sg))+" suggestions", outcome, time.Since(start).Milliseconds(), "")
	if err != nil {
		return out, &aisvc.Error{Status: http.StatusServiceUnavailable, Code: "ai_unavailable", Msg: "the embedding model is not reachable"}
	}
	out.Model, out.Status, out.LatencyMS = model, "ok", time.Since(start).Milliseconds()
	out.Result.Matches = []aisvc.HeaderMatch{}
	best := 0.0
	for _, x := range sg {
		out.Result.Matches = append(out.Result.Matches, aisvc.HeaderMatch{Index: x.Index, Header: x.Header, Target: x.Target, Label: x.Label, Similarity: x.Similarity, Confidence: x.Confidence, Alternatives: x.Alternatives})
		best = max(best, x.Confidence)
	}
	out.Confidence = best
	out.Reasons = []string{aiMapRationale}
	out.Citations = []aisvc.Citation{{ID: "fields", Kind: "format", Title: "Records input template fields and header dictionaries", Href: "/records/workspace/input-templates"}}
	return out, nil
}

// ---------- allowance classification ----------

func (l aiLocal) ClassifyAllowance(ctx context.Context, r aisvc.AllowanceRequest) (aisvc.Response[aisvc.Allowance], error) {
	var out aisvc.Response[aisvc.Allowance]
	name, ok := cleanText(r.Name, 120)
	if !ok || strings.TrimSpace(name) == "" {
		return out, &aisvc.Error{Status: http.StatusBadRequest, Code: "bad_name", Msg: "give the component's name (at most 120 characters)"}
	}
	if r.Key != "" {
		if _, ok := earningLabels[r.Key]; !ok {
			return out, &aisvc.Error{Status: http.StatusBadRequest, Code: "unknown_component", Msg: "unknown earning component " + r.Key}
		}
	}
	a, st, err := l.gate(ctx, "classify")
	if err != nil {
		return out, err
	}
	var pat *aiPayPattern
	if r.Pattern != nil {
		p := aiPayPattern(*r.Pattern)
		pat = &p
	}
	start := time.Now()
	sg, model, cerr := l.s.aiClassify(ctx, st.Client, a, name, r.Key, pat)
	outcome := "suggested"
	if cerr != nil {
		outcome = "unavailable"
	}
	l.s.aiAuditCall(a, "classify", model, name, sg.Component+" "+sg.S2Y.Class+" "+sg.S2Y.Clause, outcome, time.Since(start).Milliseconds(), r.Key)
	if cerr != nil {
		return out, &aisvc.Error{Status: http.StatusServiceUnavailable, Code: "ai_unavailable", Msg: "the AI model is not reachable; decide the classification yourself"}
	}
	t := func(x aiTreatment) aisvc.Treatment { return aisvc.Treatment(x) }
	out = aisvc.Response[aisvc.Allowance]{Result: aisvc.Allowance{Name: sg.Name, Component: sg.Component, ComponentKey: sg.ComponentKey, Label: sg.Label,
		S2Y: t(sg.S2Y), PF: t(sg.PF), ESI: t(sg.ESI), Basis: sg.Basis, Alternatives: sg.Alternatives},
		Status: "ok", Confidence: sg.Confidence, Reasons: sg.Reasoning, NeedsHumanConfirmation: true, Label: "AI suggestion", Model: model, LatencyMS: time.Since(start).Milliseconds(),
		Citations: []aisvc.Citation{{ID: "s2y", Kind: "statute", Title: sg.S2Y.Cite}, {ID: "pf", Kind: "statute", Title: sg.PF.Cite}, {ID: "esi", Kind: "statute", Title: sg.ESI.Cite}}}
	return out, nil
}

// ---------- summaries ----------

const aiSummarySystem = `You write plain-language summaries for %s.
Use ONLY the facts given. ` + aiDataRule + `
- Do not add any number, amount, date, law or penalty that is not in the facts. Do not compute anything.
- summary: one short paragraph (at most %d words) on the overall position and what to do first.
- paragraphs: for each fact you mention, one or two plain sentences, with "fact_id" set to its id.
- Plain words for a non-lawyer, no markdown, not legal advice.
Reply with JSON only.`

func (l aiLocal) Summarise(ctx context.Context, r aisvc.SummaryRequest) (aisvc.Response[aisvc.Summary], error) {
	var out aisvc.Response[aisvc.Summary]
	if len(r.Facts) == 0 || len(r.Facts) > 40 {
		return out, &aisvc.Error{Status: http.StatusBadRequest, Code: "bad_facts", Msg: "give 1 to 40 facts"}
	}
	a, st, err := l.gate(ctx, "advisory")
	if err != nil {
		return out, err
	}
	words := r.MaxWords
	if words <= 0 || words > 200 {
		words = 80
	}
	reader := r.Audience
	if reader == "" {
		reader = "a compliance reader"
	}
	ids := make([]string, len(r.Facts))
	for i, f := range r.Facts {
		ids[i] = f.ID
	}
	fb, _ := json.Marshal(r.Facts)
	schema, _ := json.Marshal(map[string]any{"type": "object", "additionalProperties": false, "required": []string{"summary", "paragraphs"},
		"properties": map[string]any{
			"summary": map[string]any{"type": "string"},
			"paragraphs": map[string]any{"type": "array", "maxItems": len(ids), "items": map[string]any{"type": "object", "additionalProperties": false,
				"required": []string{"fact_id", "text"}, "properties": map[string]any{"fact_id": map[string]any{"type": "string", "enum": ids}, "text": map[string]any{"type": "string"}}}},
		}})
	system := fmt.Sprintf(aiSummarySystem, aiCleanData(reader, 80), words)
	user := "<source id=\"facts\">\n" + aiCleanData(r.Context+"\n"+string(fb), 8000) + "\n</source>"
	start := time.Now()
	res, cerr := st.Client.Chat(ctx, aiclient.ChatRequest{Messages: []aiclient.Message{{Role: "system", Content: system}, {Role: "user", Content: user}},
		MaxTokens: 700, Temperature: 0.2, Schema: schema, SchemaName: "summary"})
	ms := time.Since(start).Milliseconds()
	var got struct {
		Summary    string `json:"summary"`
		Paragraphs []struct {
			FactID string `json:"fact_id"`
			Text   string `json:"text"`
		} `json:"paragraphs"`
	}
	out = aisvc.Response[aisvc.Summary]{Label: aiDraftLabel, NeedsHumanConfirmation: true, Model: res.Model, LatencyMS: ms, Status: "ok", Confidence: 0.5}
	switch {
	case cerr != nil:
		out.Status, out.Reasons = "unavailable", []string{"the AI model did not answer (" + aiErrText(cerr) + ")"}
	case json.Unmarshal([]byte(res.Text), &got) != nil || strings.TrimSpace(got.Summary) == "":
		out.Status, out.Reasons = "rejected", []string{"the draft was unusable"}
	default:
		out.Result.Summary = aiPlainText(got.Summary, 900)
		all := out.Result.Summary
		cited := map[string]bool{}
		for _, p := range got.Paragraphs {
			if !contains(ids, p.FactID) {
				continue
			}
			t := aiPlainText(p.Text, 400)
			all += "\n" + t
			cited[p.FactID] = true
			out.Result.Paragraphs = append(out.Result.Paragraphs, aisvc.SummaryParagraph{FactID: p.FactID, Text: t})
		}
		if bad := aiUngrounded(all, r.Context, string(fb)); len(bad) > 0 {
			out.Status, out.Result = "ungrounded", aisvc.Summary{}
			out.Reasons = []string{"the draft quoted figures that are not in the facts (" + strings.Join(bad, ", ") + "), so it was discarded"}
		} else {
			out.Reasons = []string{"Drafted only from the facts given; numbers checked against them."}
			for _, f := range r.Facts {
				if cited[f.ID] {
					out.Citations = append(out.Citations, f.Citation)
				}
			}
		}
	}
	l.s.aiAuditCall(a, "advisory", res.Model, system+"\n"+user, res.Text, out.Status, ms, "")
	return out, nil
}

// ---------- vision extraction ----------

func (l aiLocal) Extract(ctx context.Context, r aisvc.ExtractRequest) (aisvc.Response[aisvc.Table], error) {
	var out aisvc.Response[aisvc.Table]
	mime, e := ocrSniff(r.Image)
	if e != nil {
		return out, aiSvcErr(e)
	}
	a, st, err := l.gate(ctx, "ocr")
	if err != nil {
		return out, err
	}
	start := time.Now()
	res, cerr := st.Client.Vision(ctx, ocrVisionPrompt+"\nReply with JSON only.", r.Image, mime, 2048, ocrVisionSchema)
	tbl, perr := ocrParseVision(res.Text)
	outcome := "read"
	switch {
	case cerr != nil:
		outcome = "unavailable"
	case perr != nil:
		outcome = "unusable"
	}
	l.s.aiAuditCall(a, "ocr", res.Model, ocrVisionPrompt+"\nimage_sha256="+aiHash(string(r.Image)), res.Text, outcome, time.Since(start).Milliseconds(), "")
	if cerr != nil || perr != nil {
		return out, &aisvc.Error{Status: http.StatusServiceUnavailable, Code: "ocr_failed", Msg: "the page could not be read; type or export the data"}
	}
	cv := func(c ocrCell) aisvc.Cell { return aisvc.Cell(c) }
	t := aisvc.Table{Notes: tbl.Notes}
	if res.Truncated {
		t.Notes = append(t.Notes, "The page was longer than the model's answer limit: the last rows may be missing.")
	}
	for _, h := range tbl.Headers {
		t.Headers = append(t.Headers, cv(h))
	}
	for _, row := range tbl.Rows {
		var cells []aisvc.Cell
		for _, c := range row {
			cells = append(cells, cv(c))
		}
		t.Rows = append(t.Rows, cells)
	}
	out = aisvc.Response[aisvc.Table]{Result: t, Status: "ok", Confidence: -1, NeedsHumanConfirmation: true, Label: ocrLabel, Model: res.Model, LatencyMS: time.Since(start).Milliseconds(),
		Reasons: []string{"Read by the self-hosted vision model; every value needs confirmation against the page."}}
	return out, nil
}

// ---------- documents against the library ----------

func aiFormatChunks(s *Server) []aiChunk {
	var out []aiChunk
	for _, e := range s.lib.All() {
		var cols []string
		for _, c := range e.Columns {
			cols = append(cols, c.Label)
		}
		out = append(out, aiChunk{ID: e.ID, Kind: e.Kind, Title: strings.TrimSpace(e.FormCode + " " + e.Title), Ref: e.Act, Href: e.State,
			Text: strings.Join(e.TitleLines, " ") + " " + strings.Join(cols, "; ")})
	}
	return out
}

func (l aiLocal) ClassifyDocument(ctx context.Context, r aisvc.ClassifyDocumentRequest) (aisvc.Response[aisvc.DocumentType], error) {
	var out aisvc.Response[aisvc.DocumentType]
	text := strings.TrimSpace(r.Title + " " + r.Text + " " + strings.Join(r.Headers, " "))
	if text == "" || utf8.RuneCountInString(text) > 20000 {
		return out, &aisvc.Error{Status: http.StatusBadRequest, Code: "bad_document", Msg: "give a title, text or headers (at most 20,000 characters)"}
	}
	a, st, err := l.gate(ctx, "documents")
	if err != nil {
		return out, err
	}
	start := time.Now()
	if len(r.Types) > 0 {
		return aiClassifyAmongTypes(ctx, l.s, a, st.Client, r, text, start)
	}
	idx := aiFormatIndexFor(l.s)
	order, top := idx.lexicalScored(text)
	out.Result.Candidates = []aisvc.DocumentCandidate{}
	for i, k := range order {
		if i == 5 {
			break
		}
		c := idx.chunks[k]
		out.Result.Candidates = append(out.Result.Candidates, aisvc.DocumentCandidate{Type: c.Kind, FormatID: c.ID, Title: c.Title, Act: c.Ref, State: c.Href})
	}
	out.Status, out.Label, out.NeedsHumanConfirmation = "ok", "AI suggestion", true
	if len(out.Result.Candidates) == 0 || top < aiLexicalStrong {
		out.Status = "not_in_sources"
		out.Reasons = []string{"No format in the register and returns library matches this document closely."}
	} else {
		out.Result.Best = out.Result.Candidates[0]
		out.Confidence = aiRound(min(0.9, top/(top+8)))
		out.Reasons = []string{"Matched on the title and column headings of the library formats (" + fmt.Sprint(len(idx.chunks)) + " formats searched)."}
		out.Citations = []aisvc.Citation{{ID: out.Result.Best.FormatID, Kind: "format", Title: out.Result.Best.Title, Ref: out.Result.Best.Act, Href: "/records/workspace/library/" + out.Result.Best.FormatID}}
	}
	out.LatencyMS = time.Since(start).Milliseconds()
	l.s.aiAuditCall(a, "documents", "bm25", text, out.Result.Best.FormatID, out.Status, out.LatencyMS, "")
	return out, nil
}

func aiFormatIndexFor(s *Server) *aiIndex {
	if x, ok := aiIndexes.Load(aiFormatKey{s}); ok {
		return x.(*aiIndex)
	}
	x, _ := aiIndexes.LoadOrStore(aiFormatKey{s}, aiBuildIndex(aiFormatChunks(s)))
	return x.(*aiIndex)
}

type aiFormatKey struct{ s *Server }

func (l aiLocal) CheckFormat(ctx context.Context, r aisvc.CheckFormatRequest) (aisvc.Response[aisvc.FormatCheck], error) {
	var out aisvc.Response[aisvc.FormatCheck]
	e, ok := l.s.lib.Get(r.FormatID)
	if !ok {
		return out, &aisvc.Error{Status: http.StatusNotFound, Code: "unknown_format", Msg: "no such format in the library"}
	}
	if len(r.Headers) == 0 || len(r.Headers) > 500 {
		return out, &aisvc.Error{Status: http.StatusBadRequest, Code: "bad_headers", Msg: "give 1 to 500 headers"}
	}
	a, st, err := l.gate(ctx, "documents")
	if err != nil {
		return out, err
	}
	start := time.Now()
	labels := []string{}
	var cols []aiFmtCol
	for _, c := range e.Columns {
		if c.Repeat != "" {
			continue // day columns 1..31 are checked as a block by the register checks
		}
		cols = append(cols, aiFmtCol{c.Label, c.Number})
		labels = append(labels, c.Label)
	}
	sim := aiPairSimilarity(ctx, st.Client, labels, r.Headers)
	used := map[int]bool{}
	fc := aisvc.FormatCheck{FormatID: e.ID, Title: strings.TrimSpace(e.FormCode + " " + e.Title), Matched: []aisvc.FormatColumn{}, Missing: []aisvc.FormatColumn{}, Extra: []string{}}
	for i, c := range cols {
		bj, bs := -1, 0.0
		for j := range r.Headers {
			if !used[j] && sim[i][j] > bs {
				bj, bs = j, sim[i][j]
			}
		}
		col := aisvc.FormatColumn{Label: c.label, Number: c.number, Similarity: aiRound(bs)}
		if bj >= 0 && bs >= 0.6 {
			used[bj] = true
			col.MatchedTo = r.Headers[bj]
			fc.Matched = append(fc.Matched, col)
		} else {
			fc.Missing = append(fc.Missing, col)
		}
	}
	for j, h := range r.Headers {
		if !used[j] {
			fc.Extra = append(fc.Extra, h)
		}
	}
	if len(cols) > 0 {
		fc.Coverage = aiRound(float64(len(fc.Matched)) / float64(len(cols)))
	}
	fc.Conforming = len(fc.Missing) == 0
	model := "lexical"
	if st.Client.HasEmbed() {
		model = st.Client.Config().EmbedModel
	}
	out = aisvc.Response[aisvc.FormatCheck]{Result: fc, Status: "ok", Confidence: fc.Coverage, NeedsHumanConfirmation: true, Label: "AI suggestion", Model: model,
		Reasons:   []string{fmt.Sprintf("%d of %d columns of the format were found among the headings.", len(fc.Matched), len(cols))},
		Citations: []aisvc.Citation{{ID: e.ID, Kind: "format", Title: fc.Title, Ref: e.Act + " " + e.RuleRef, Href: "/records/workspace/library/" + e.ID}}, LatencyMS: time.Since(start).Milliseconds()}
	l.s.aiAuditCall(a, "documents", model, strings.Join(r.Headers, "\n"), e.ID, "checked", out.LatencyMS, e.ID)
	return out, nil
}

type aiFmtCol struct{ label, number string }

// aiPairSimilarity scores each label against each header: embedding cosine
// when an embedding model is configured, else shared-word overlap.
func aiPairSimilarity(ctx context.Context, c *aiclient.Client, labels, headers []string) [][]float64 {
	out := make([][]float64, len(labels))
	if c.HasEmbed() {
		texts := make([]string, 0, len(labels)+len(headers))
		for _, x := range append(append([]string{}, labels...), headers...) {
			texts = append(texts, aiCleanData(x, 200))
		}
		if v, err := c.Embed(ctx, texts); err == nil {
			for i := range labels {
				out[i] = make([]float64, len(headers))
				for j := range headers {
					out[i][j] = aiclient.Cosine(v[i], v[len(labels)+j])
				}
			}
			return out
		}
	}
	for i, l := range labels {
		out[i] = make([]float64, len(headers))
		lt := aiQueryTerms(l)
		for j, h := range headers {
			ht := aiTokens(h)
			if len(lt) == 0 || len(ht) == 0 {
				continue
			}
			out[i][j] = float64(aiOverlap(lt, h)) / float64(max(len(aiTokens(l)), len(ht)))
		}
	}
	return out
}

// CheckCompleteness is deterministic: it needs no model and is never off.
func (l aiLocal) CheckCompleteness(ctx context.Context, r aisvc.CompletenessRequest) (aisvc.Response[aisvc.Completeness], error) {
	var out aisvc.Response[aisvc.Completeness]
	if aiCaller(ctx) == nil {
		return out, &aisvc.Error{Status: http.StatusUnauthorized, Code: "unauthorized", Msg: "no caller"}
	}
	if len(r.Rows) > 50000 || len(r.Required) > 500 {
		return out, &aisvc.Error{Status: http.StatusRequestEntityTooLarge, Code: "too_large", Msg: "at most 50,000 rows and 500 required fields"}
	}
	c := aisvc.Completeness{Rows: len(r.Rows), RowGaps: []aisvc.RowGap{}, EmptyFields: []string{}, MissingKeys: []string{}, UnexpectedKey: []string{}}
	filled := map[string]int{}
	seen := map[string]bool{}
	for i, row := range r.Rows {
		var miss []string
		for _, f := range r.Required {
			if strings.TrimSpace(row[f]) == "" {
				miss = append(miss, f)
			} else {
				filled[f]++
			}
		}
		key := ""
		if r.KeyField != "" {
			key = strings.TrimSpace(row[r.KeyField])
			seen[key] = true
		}
		if len(miss) == 0 {
			c.Complete++
		} else if len(c.RowGaps) < 1000 {
			c.RowGaps = append(c.RowGaps, aisvc.RowGap{Row: i + 1, Key: key, Missing: miss})
		}
	}
	for _, f := range r.Required {
		if filled[f] == 0 {
			c.EmptyFields = append(c.EmptyFields, f)
		}
	}
	expected := map[string]bool{}
	for _, k := range r.ExpectedKeys {
		k = strings.TrimSpace(k)
		expected[k] = true
		if !seen[k] {
			c.MissingKeys = append(c.MissingKeys, k)
		}
	}
	if len(r.ExpectedKeys) > 0 {
		for k := range seen {
			if k != "" && !expected[k] {
				c.UnexpectedKey = append(c.UnexpectedKey, k)
			}
		}
	}
	sort.Strings(c.UnexpectedKey)
	out = aisvc.Response[aisvc.Completeness]{Result: c, Status: "ok", Confidence: 1, NeedsHumanConfirmation: false, Label: "Rule-based check",
		Reasons: []string{fmt.Sprintf("%d of %d rows have every required field; %d expected keys are missing.", c.Complete, c.Rows, len(c.MissingKeys))}, Citations: []aisvc.Citation{}}
	return out, nil
}

// aiClassifyAmongTypes picks one of the caller's own document types: the
// words the document shares with each type's description (BM25) and, with
// an embedding model, the closeness of their meaning. Confidence stays
// below 0.9 so a sure rule-based answer is never overridden.
func aiClassifyAmongTypes(ctx context.Context, s *Server, a *authCtx, c *aiclient.Client, r aisvc.ClassifyDocumentRequest, text string, start time.Time) (aisvc.Response[aisvc.DocumentType], error) {
	out := aisvc.Response[aisvc.DocumentType]{Label: "AI suggestion", NeedsHumanConfirmation: true, Status: "ok", Citations: []aisvc.Citation{}}
	if len(r.Types) > 100 {
		return out, &aisvc.Error{Status: http.StatusBadRequest, Code: "bad_types", Msg: "at most 100 types"}
	}
	chunks := make([]aiChunk, len(r.Types))
	for i, t := range r.Types {
		chunks[i] = aiChunk{ID: t.ID, Title: strings.ReplaceAll(t.ID, "_", " "), Text: aiCleanData(t.Description, 600)}
	}
	idx := aiBuildIndex(chunks)
	order, _ := idx.lexicalScored(text)
	lex := map[string]float64{}
	for rank, i := range order {
		lex[chunks[i].ID] = 1 / float64(1+rank)
	}
	sem := map[string]float64{}
	model := "bm25"
	if c.HasEmbed() {
		texts := []string{aiCleanData(text, 2000)}
		for _, ch := range chunks {
			texts = append(texts, ch.Title+": "+ch.Text)
		}
		v, err := c.Embed(ctx, texts)
		if err != nil {
			// the model is configured but not answering: callers keep their own rules
			return out, &aisvc.Error{Status: http.StatusServiceUnavailable, Code: "ai_unavailable", Msg: "the embedding model is not reachable"}
		}
		model = c.Config().EmbedModel
		for i, ch := range chunks {
			sem[ch.ID] = aiclient.Cosine(v[0], v[i+1])
		}
	}
	scores := make([]aisvc.TypeScore, 0, len(chunks))
	for _, ch := range chunks {
		sc := 0.5 * lex[ch.ID]
		if len(sem) > 0 {
			sc = 0.4*lex[ch.ID] + 0.6*max(0, (sem[ch.ID]-0.3)/0.5)
		}
		scores = append(scores, aisvc.TypeScore{ID: ch.ID, Score: aiRound(min(sc, 1))})
	}
	sort.SliceStable(scores, func(i, j int) bool { return scores[i].Score > scores[j].Score })
	out.Result.TypeScores, out.Result.Candidates = scores, []aisvc.DocumentCandidate{}
	if len(scores) == 0 || scores[0].Score < 0.2 {
		out.Status, out.Reasons = "not_in_sources", []string{"The document matches none of the types closely."}
	} else {
		best := scores[0]
		margin := best.Score
		if len(scores) > 1 {
			margin = best.Score - scores[1].Score
		}
		out.Result.Type = best.ID
		out.Confidence = aiRound(min(0.85, 0.4+0.5*best.Score*min(1, 2*margin+0.3)))
		var shared []string
		terms := aiQueryTerms(text)
		seen := map[string]bool{}
		for _, t := range aiTokens(r.Types[aiTypeIndex(r.Types, best.ID)].Description + " " + best.ID) {
			if terms[t] && !seen[t] && len(shared) < 6 {
				seen[t] = true
				shared = append(shared, t)
			}
		}
		out.Reasons = []string{"Closest of the " + fmt.Sprint(len(scores)) + " document types: " + best.ID + "."}
		if len(shared) > 0 {
			out.Reasons = append(out.Reasons, "Words in its title and headings that describe this type: "+strings.Join(shared, ", ")+".")
		}
		if len(sem) > 0 {
			out.Reasons = append(out.Reasons, fmt.Sprintf("Meaning similarity %.2f (embedding model %s).", sem[best.ID], model))
		}
		out.Reasons = append(out.Reasons, "A suggestion only: the uploader's own label wins.")
	}
	out.Model, out.LatencyMS = model, time.Since(start).Milliseconds()
	s.aiAuditCall(a, "documents", model, text, out.Result.Type, out.Status, out.LatencyMS, "")
	return out, nil
}

func aiTypeIndex(ts []aisvc.TypeOption, id string) int {
	for i, t := range ts {
		if t.ID == id {
			return i
		}
	}
	return 0
}
