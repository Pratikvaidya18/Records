// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// MySpace assistant, AI fallback (HOME01, D-014 → D-026). The browser's
// rule-based intents stay the first path; only a question they do not
// recognise comes here, and only when AI is on for the organisation.
//
//  1. Tools: the question selects read-only tools from the fixed list
//     (ai_tools.go) by keyword; when no keyword matches, the model picks
//     from the same list with its output constrained to the tool names.
//  2. Retrieval: help pages, rule catalogue and coverage (ai_corpus.go).
//  3. Answer: the model answers only from those sources, fenced as data,
//     with its output constrained to {status, answer, citations}.
//  4. Checks: citations must name given sources and every number must
//     appear in a cited source; otherwise the answer is withheld and the
//     sources are listed instead. Out-of-scope questions are refused.
//
// The answer is a draft: it is labelled, cites its sources and changes
// nothing. Each model call is audited by hash (ai_guard.go).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"

	"interim-registers/aiclient"
	"interim-registers/aisvc"
)

const (
	aiAnswerLabel   = "AI answer: drafted by a self-hosted model from the Records sources cited. Check them before relying on it; it is not legal advice."
	aiRefusal       = "I can only help with Records and your workspace: registers, returns, checks, uploads, settings and the labour-law data Records keeps. Try one of the suggestions, or ask Karma for help."
	aiNotInSources  = "I could not find this in Records' help, rule catalogue or your workspace data, so I will not guess."
	aiUngroundedMsg = "I could not give an answer I can back with Records' sources. These sources match your question; open them to check:"
	aiMaxQuestion   = 500
	aiSourceBudget  = 1800 // characters of source text per prompt (keeps CPU latency bounded)
)

var aiPeriodRe = regexp.MustCompile(`\b(20\d\d)-(0[1-9]|1[0-2])\b`)
var aiMonthRe = regexp.MustCompile(`(?i)\b(jan|feb|mar|apr|may|jun|jul|aug|sep|sept|oct|nov|dec)[a-z]*\.?\s+(20\d\d)\b`)

// aiPeriodOf finds a wage period written as 2026-10 or "October 2026".
func aiPeriodOf(q string) string {
	if m := aiPeriodRe.FindStringSubmatch(q); m != nil {
		return m[1] + "-" + m[2]
	}
	if m := aiMonthRe.FindStringSubmatch(q); m != nil {
		months := map[string]string{"jan": "01", "feb": "02", "mar": "03", "apr": "04", "may": "05", "jun": "06", "jul": "07", "aug": "08", "sep": "09", "sept": "09", "oct": "10", "nov": "11", "dec": "12"}
		return m[2] + "-" + months[strings.ToLower(m[1])]
	}
	return ""
}

// aiKeywordTools selects tools from the words of the question.
var aiKeywordTools = []struct {
	tool  string
	words []string
}{
	{"my_calendar", []string{"due", "deadline", "overdue", "calendar", "pending return", "file by", "this month", "next month", "upcoming"}},
	{"my_findings", []string{"finding", "error", "issue", "problem", "fail", "wrong", "my data", "my check", "validation result", "blocked", "blocking"}},
	{"statutory_parameters", []string{"ceiling", "rate", "minimum wage", "contribution", "threshold", "limit", "how much", "percent", "%", "wage cap"}},
	{"penalty_reference", []string{"penalty", "fine", "punish", "prosecut", "consequence", "late fee"}},
	{"regime", []string{"labour code", "old law", "regime", "which law", "codes apply"}},
}

func aiToolsFor(q string) []string {
	lq := strings.ToLower(q)
	var out []string
	for _, k := range aiKeywordTools {
		for _, w := range k.words {
			if strings.Contains(lq, w) {
				out = append(out, k.tool)
				break
			}
		}
	}
	return out
}

func aiToolNames() []string {
	out := make([]string, len(aiTools))
	for i, t := range aiTools {
		out[i] = t.Name
	}
	return out
}

// aiPlanSchema constrains the planner to the fixed tool list.
func aiPlanSchema() json.RawMessage {
	s := map[string]any{
		"type": "object", "additionalProperties": false, "required": []string{"in_scope", "tools"},
		"properties": map[string]any{
			"in_scope": map[string]any{"type": "boolean"},
			"tools":    map[string]any{"type": "array", "maxItems": 2, "items": map[string]any{"type": "string", "enum": aiToolNames()}},
		},
	}
	b, _ := json.Marshal(s)
	return b
}

func aiAnswerSchema(ids []string) json.RawMessage {
	s := map[string]any{
		"type": "object", "additionalProperties": false, "required": []string{"answer", "citations", "status"},
		// The answer comes first so the model writes it before judging it.
		"properties": map[string]any{
			"answer":    map[string]any{"type": "string"}, // no maxLength: llama.cpp expands it into a huge grammar; the text is cut after
			"citations": map[string]any{"type": "array", "maxItems": 4, "items": map[string]any{"type": "string", "enum": ids}},
			"status":    map[string]any{"type": "string", "enum": []string{"answered", "not_in_sources", "out_of_scope"}},
		},
	}
	b, _ := json.Marshal(s)
	return b
}

const aiPlanSystem = `You route questions for Records, an Indian labour-law registers and returns product. In scope: Records' screens and features, the user's own workspace data (uploads, checks, findings, registers, returns, due dates, reminders, signing, settings), and Indian labour-law registers, returns, rates and penalties as Records keeps them. Out of scope: anything else (general knowledge, coding, personal advice, other products). Choose at most two tools that would supply facts for the answer:
%s
Reply with JSON only.`

const aiAnswerSystem = `You are the Records assistant. Answer the user's question using ONLY the sources below.
Rules:
- ` + aiDataRule + `
- Quote numbers, dates and amounts exactly as they appear in a source. Never calculate, estimate or convert a statutory amount.
- If a source states the answer, write it and set status "answered". Only if no source contains it, set status "not_in_sources". If the question is not about Records, the user's workspace or Indian labour-law registers, wages and returns, set status "out_of_scope".
- Cite every source you used by its id in citations. Do not give legal advice.
- At most 90 words, plain sentences, no markdown.
Reply with JSON only.

%s`

type aiAskResult struct {
	Status    string           `json:"status"` // answered | not_in_sources | out_of_scope | ungrounded
	Answer    string           `json:"answer"`
	Citations []aiSource       `json:"citations"`
	Sources   []aiSource       `json:"sources,omitempty"` // listed when the answer is withheld
	Label     string           `json:"label"`
	Model     string           `json:"model"`
	LatencyMS int64            `json:"latency_ms"`
	Tools     []string         `json:"tools_used"`
	Notes     []string         `json:"tool_notes,omitempty"`
	Timing    map[string]int64 `json:"timing_ms"`
}

func (s *Server) handleAIAsk(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		Question string `json:"question"`
		Period   string `json:"period"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	in.Question = strings.TrimSpace(in.Question)
	if n := utf8.RuneCountInString(in.Question); n < 3 || n > aiMaxQuestion || !utf8.ValidString(in.Question) {
		return errf(http.StatusBadRequest, "bad_question", "ask in 3 to %d characters", aiMaxQuestion)
	}
	if in.Period != "" && !validPeriod(in.Period) {
		return errf(http.StatusBadRequest, "invalid_period", "period must be YYYY-MM")
	}
	// Records calls the AI service like any other module (ai_service.go).
	sr, err := s.aiService().Ask(aiWithCaller(r.Context(), a), aisvc.AskRequest{Question: in.Question, Period: in.Period})
	if err != nil {
		return aiAPIErr(err)
	}
	status := sr.Status
	if status == "ok" {
		status = "answered"
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": status, "answer": sr.Result.Answer, "citations": sr.Citations, "sources": sr.Result.Sources,
		"label": sr.Label, "model": sr.Model, "latency_ms": sr.LatencyMS, "tools_used": sr.Result.Tools, "tool_notes": sr.Result.Notes,
		"needs_human_confirmation": sr.NeedsHumanConfirmation})
	return nil
}

// aiAPIErr turns an AI service refusal into the API error the screens read.
func aiAPIErr(err error) *apiError {
	var ae *aisvc.Error
	if errors.As(err, &ae) {
		ex := map[string]any{}
		if ae.Code == "ai_off" {
			ex["fallback"] = "rule_based"
		}
		return &apiError{Status: ae.Status, Code: ae.Code, Msg: ae.Msg, Extra: ex}
	}
	return &apiError{Status: http.StatusServiceUnavailable, Code: "ai_unavailable", Msg: "the AI service is not reachable; the rule-based answer still works", Extra: map[string]any{"fallback": "rule_based"}}
}

// aiAnswer runs tools, retrieval and the answer step for one question.
func (s *Server) aiAnswer(ctx context.Context, c *aiclient.Client, a *authCtx, question, period string) aiAskResult {
	start := time.Now()
	res := aiAskResult{Label: aiAnswerLabel, Model: c.Config().ChatModel, Citations: []aiSource{}, Tools: []string{}, Timing: map[string]int64{}}
	if period == "" {
		period = aiPeriodOf(question)
	}
	// 1. tools
	tools := aiToolsFor(question)
	if len(tools) == 0 {
		t0 := time.Now()
		prompt := fmt.Sprintf(aiPlanSystem, aiToolList())
		out, err := c.Chat(ctx, aiclient.ChatRequest{Messages: []aiclient.Message{{Role: "system", Content: prompt}, {Role: "user", Content: aiCleanData(question, aiMaxQuestion)}},
			MaxTokens: 60, Schema: aiPlanSchema(), SchemaName: "plan"})
		res.Timing["plan"] = time.Since(t0).Milliseconds()
		var plan struct {
			InScope bool     `json:"in_scope"`
			Tools   []string `json:"tools"`
		}
		outcome := "planned"
		if err != nil || json.Unmarshal([]byte(out.Text), &plan) != nil {
			outcome = "plan_failed"
			plan.InScope = true // the answer step and retrieval still decide
		}
		s.aiAuditCall(a, "assistant", out.Model, prompt+"\n"+question, out.Text, outcome, res.Timing["plan"], "plan")
		// A small model refuses too readily: its "out of scope" stands
		// only when Records' own sources do not match the question either.
		if !plan.InScope {
			if _, strong := s.aiSearch(ctx, c, question, 1); !strong {
				res.Status, res.Answer = "out_of_scope", aiRefusal
				res.LatencyMS = time.Since(start).Milliseconds()
				return res
			}
		}
		for _, t := range plan.Tools {
			if aiToolByName(t) != nil && !contains(tools, t) {
				tools = append(tools, t)
			}
		}
	}
	t0 := time.Now()
	var src []aiSource
	for _, name := range tools {
		t := aiToolByName(name)
		got, note := t.run(s, ctx, a, aiToolQuery{Question: question, Period: period})
		res.Tools = append(res.Tools, name)
		if note != "" {
			res.Notes = append(res.Notes, name+": "+note)
		}
		src = append(src, got...)
	}
	res.Timing["tools"] = time.Since(t0).Milliseconds()
	// 2. retrieval
	t0 = time.Now()
	chunks, strong := s.aiSearch(ctx, c, question, 3)
	res.Timing["retrieval"] = time.Since(t0).Milliseconds()
	for _, ch := range chunks {
		src = append(src, aiSource{Kind: ch.Kind, Title: ch.Title, Ref: ch.Ref, Href: ch.Href, Text: ch.Text})
	}
	src = aiBudget(src, aiSourceBudget)
	if len(src) == 0 || (!strong && len(res.Tools) == 0) {
		res.Status, res.Answer = "not_in_sources", aiNotInSources
		res.LatencyMS = time.Since(start).Milliseconds()
		return res
	}
	ids := make([]string, len(src))
	for i := range src {
		src[i].ID = fmt.Sprintf("S%d", i+1)
		ids[i] = src[i].ID
	}
	// 3. answer
	t0 = time.Now()
	prompt := fmt.Sprintf(aiAnswerSystem, aiFence(src))
	out, err := c.Chat(ctx, aiclient.ChatRequest{Messages: []aiclient.Message{{Role: "system", Content: prompt}, {Role: "user", Content: aiCleanData(question, aiMaxQuestion)}},
		MaxTokens: 260, Temperature: 0.1, Schema: aiAnswerSchema(ids), SchemaName: "answer"})
	res.Timing["answer"] = time.Since(t0).Milliseconds()
	if out.Model != "" {
		res.Model = out.Model
	}
	var ans struct {
		Status    string   `json:"status"`
		Answer    string   `json:"answer"`
		Citations []string `json:"citations"`
	}
	switch {
	case err != nil:
		res.Status, res.Answer, res.Sources = "unavailable", "The AI model did not answer ("+aiErrText(err)+"). These Records sources match your question:", aiPublicSources(src)
	case json.Unmarshal([]byte(out.Text), &ans) != nil:
		res.Status, res.Answer, res.Sources = "ungrounded", aiUngroundedMsg, aiPublicSources(src)
	default:
		res.Status, res.Answer = ans.Status, aiPlainText(ans.Answer, 900)
		cited := aiCited(src, ans.Citations)
		switch ans.Status {
		case "out_of_scope":
			res.Answer = aiRefusal
		case "not_in_sources":
			res.Answer = aiNotInSources
		case "answered":
			var texts []string
			for _, x := range cited {
				texts = append(texts, x.Title+" "+x.Text)
			}
			if len(cited) == 0 || len(aiUngrounded(res.Answer, append(texts, question)...)) > 0 {
				res.Status, res.Answer, res.Sources = "ungrounded", aiUngroundedMsg, aiPublicSources(src)
			} else {
				res.Citations = cited
			}
		default:
			res.Status, res.Answer, res.Sources = "ungrounded", aiUngroundedMsg, aiPublicSources(src)
		}
	}
	s.aiAuditCall(a, "assistant", res.Model, prompt+"\n"+question, out.Text, res.Status, res.Timing["answer"], "answer")
	res.LatencyMS = time.Since(start).Milliseconds()
	return res
}

func aiToolList() string {
	var b strings.Builder
	for _, t := range aiTools {
		b.WriteString("- " + t.Name + ": " + t.Desc + "\n")
	}
	return b.String()
}

// aiBudget keeps sources in order until their text reaches budget; long
// texts are cut so later sources still fit.
func aiBudget(src []aiSource, budget int) []aiSource {
	var out []aiSource
	used := 0
	for _, x := range src {
		if used >= budget {
			break
		}
		room := min(budget-used, 700)
		if r := []rune(x.Text); len(r) > room {
			x.Text = string(r[:room]) + "…"
		}
		used += utf8.RuneCountInString(x.Text)
		out = append(out, x)
	}
	return out
}

func aiCited(src []aiSource, ids []string) []aiSource {
	seen := map[string]bool{}
	var out []aiSource
	for _, id := range ids {
		for _, x := range src {
			if x.ID == id && !seen[id] {
				seen[id] = true
				out = append(out, x)
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func aiPublicSources(src []aiSource) []aiSource {
	out := make([]aiSource, len(src))
	copy(out, src)
	return out
}

func aiErrText(err error) string {
	switch {
	case err == nil:
		return ""
	case strings.Contains(err.Error(), "timed out"):
		return "it took too long"
	case strings.Contains(err.Error(), "unavailable"):
		return "the model server is not reachable"
	}
	return "unusable response"
}
