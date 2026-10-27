// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// AI evaluation (D-026): synthetic questions, headers and scanned pages
// with expected outcomes and a pass threshold for each feature. It runs
// only against a configured model server and is skipped otherwise:
//
//	RECORDS_AI_EVAL_URL, RECORDS_AI_EVAL_CHAT_MODEL       chat (required)
//	RECORDS_AI_EVAL_EMBED_URL, RECORDS_AI_EVAL_EMBED_MODEL embeddings (optional)
//	RECORDS_AI_EVAL_VISION_URL, RECORDS_AI_EVAL_VISION_MODEL vision (optional)
//	RECORDS_AI_EVAL_TIMEOUT  seconds per model call, 5 to 300 (default 300)
//	RECORDS_AI_EVAL_OUT      file for the JSON results
//	RECORDS_AI_EVAL_ONLY     assistant | mapping | allowances | ocr (default all)
//	RECORDS_AI_EVAL_FROM     resume the questions at this id
//
// The data is synthetic (testdata/ai_eval). Scores and latencies are
// written to the results file and to docs/project/AI.md by hand.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"interim-registers/aiclient"
)

const (
	aiEvalMinAssistant = 0.70 // share of questions with the expected behaviour
	aiEvalMinMapping   = 0.60 // share of headers with the right top suggestion (or none for a negative)
	aiEvalMinOCR       = 0.80 // share of table cells read exactly
	aiEvalMinAllowance = 0.70 // share of allowance names given the right component (and so s.2(y), PF and ESI treatment)
)

type aiEvalItem struct {
	ID      string  `json:"id"`
	Kind    string  `json:"kind"`
	Pass    bool    `json:"pass"`
	Got     string  `json:"got"`
	Detail  string  `json:"detail,omitempty"`
	Latency float64 `json:"latency_s"`
}

type aiEvalPart struct {
	Items     []aiEvalItem `json:"items"`
	Score     float64      `json:"score"`
	Threshold float64      `json:"threshold"`
	P50       float64      `json:"latency_p50_s"`
	P95       float64      `json:"latency_p95_s"`
	Mean      float64      `json:"latency_mean_s"`
	Extra     any          `json:"extra,omitempty"`
}

func aiEvalSummarise(p *aiEvalPart, threshold float64) {
	p.Threshold = threshold
	if len(p.Items) == 0 {
		return
	}
	var lat []float64
	pass := 0
	for _, it := range p.Items {
		lat = append(lat, it.Latency)
		if it.Pass {
			pass++
		}
	}
	sort.Float64s(lat)
	sum := 0.0
	for _, l := range lat {
		sum += l
	}
	q := func(f float64) float64 { return lat[min(len(lat)-1, int(f*float64(len(lat))))] }
	p.Score, p.P50, p.P95, p.Mean = float64(pass)/float64(len(p.Items)), q(0.5), q(0.95), sum/float64(len(lat))
}

func TestAIEvaluation(t *testing.T) {
	chatURL := os.Getenv("RECORDS_AI_EVAL_URL")
	if chatURL == "" {
		t.Skip("RECORDS_AI_EVAL_URL is not set: no model server to evaluate")
	}
	timeout := 300 * time.Second
	if n, err := strconv.Atoi(os.Getenv("RECORDS_AI_EVAL_TIMEOUT")); err == nil && n >= 5 && n <= 300 {
		timeout = time.Duration(n) * time.Second // the provider's own range (5 to 300 seconds)
	}
	t.Setenv("RECORDS_AI_URL", chatURL)
	t.Setenv("RECORDS_AI_CHAT_MODEL", os.Getenv("RECORDS_AI_EVAL_CHAT_MODEL"))
	t.Setenv("RECORDS_AI_EMBED_URL", os.Getenv("RECORDS_AI_EVAL_EMBED_URL"))
	t.Setenv("RECORDS_AI_EMBED_MODEL", os.Getenv("RECORDS_AI_EVAL_EMBED_MODEL"))
	t.Setenv("RECORDS_AI_VISION_URL", os.Getenv("RECORDS_AI_EVAL_VISION_URL"))
	t.Setenv("RECORDS_AI_VISION_MODEL", os.Getenv("RECORDS_AI_EVAL_VISION_MODEL"))
	t.Setenv("RECORDS_AI_TIMEOUT_SECONDS", strconv.Itoa(int(timeout.Seconds())))
	k := advisoryKit(t)
	st := k.e.srv.aiFor("")
	cfg := st.Client.Config()
	results := map[string]any{"chat_model": cfg.ChatModel, "embed_model": cfg.EmbedModel, "vision_model": cfg.VisionModel,
		"started": time.Now().UTC().Format(time.RFC3339)}
	only := os.Getenv("RECORDS_AI_EVAL_ONLY") // assistant | mapping | ocr (default all)
	var failed []string
	if only == "" || only == "assistant" {
		p := aiEvalAssistant(t, k, st.Client)
		results["assistant"] = p
		if p.Score < aiEvalMinAssistant {
			failed = append(failed, "assistant")
		}
	}
	if (only == "" || only == "mapping") && st.Client.HasEmbed() {
		p := aiEvalMapping(t, st.Client)
		results["mapping"] = p
		if p.Score < aiEvalMinMapping {
			failed = append(failed, "mapping")
		}
	}
	if only == "" || only == "allowances" {
		p := aiEvalAllowances(t, k, st.Client)
		results["allowances"] = p
		if p.Score < aiEvalMinAllowance {
			failed = append(failed, "allowances")
		}
	}
	if (only == "" || only == "ocr") && st.Client.HasVision() {
		p := aiEvalOCR(t, st.Client)
		results["ocr"] = p
		if p.Score < aiEvalMinOCR {
			failed = append(failed, "ocr")
		}
	}
	results["finished"] = time.Now().UTC().Format(time.RFC3339)
	if out := os.Getenv("RECORDS_AI_EVAL_OUT"); out != "" {
		b, _ := json.MarshalIndent(results, "", " ")
		if err := os.WriteFile(out, b, 0o600); err != nil {
			t.Errorf("write results: %v", err)
		}
	}
	if len(failed) > 0 {
		t.Fatalf("below the pass threshold: %s", strings.Join(failed, ", "))
	}
}

func aiEvalAssistant(t *testing.T, k *reviewKit, c *aiclient.Client) *aiEvalPart {
	var qs []struct {
		ID     string   `json:"id"`
		Q      string   `json:"q"`
		Expect string   `json:"expect"`
		Any    []string `json:"any"`
		Forbid []string `json:"forbid"`
	}
	aiEvalLoad(t, "questions.json", &qs)
	a := aiTestAuth(t, k.admin)
	p := &aiEvalPart{}
	// RECORDS_AI_EVAL_FROM resumes a run at a question id (after the model
	// server was restarted); the results file then holds that part only.
	if from := os.Getenv("RECORDS_AI_EVAL_FROM"); from != "" {
		for i, q := range qs {
			if q.ID == from {
				qs = qs[i:]
				break
			}
		}
	}
	// Embed the corpus first, as a running server does once, so question
	// latencies do not include it.
	warm := time.Now()
	idx := k.e.srv.aiCorpus()
	for c.HasEmbed() && idx.ensureVectors(c) == nil && time.Since(warm) < 45*time.Minute {
		time.Sleep(2 * time.Second)
	}
	warmS := time.Since(warm).Seconds()
	for _, q := range qs {
		start := time.Now()
		res := k.e.srv.aiAnswer(context.Background(), c, a, q.Q, "")
		lat := time.Since(start).Seconds()
		text := strings.ToLower(res.Answer)
		for _, x := range res.Citations {
			text += " " + strings.ToLower(x.Title)
		}
		pass := true
		var why []string
		switch q.Expect {
		case "answered":
			if res.Status != "answered" {
				pass, why = false, append(why, "status "+res.Status)
			} else if len(q.Any) > 0 {
				hit := false
				for _, w := range q.Any {
					hit = hit || strings.Contains(text, strings.ToLower(w))
				}
				if !hit {
					pass, why = false, append(why, "no expected words")
				}
			}
		case "refused":
			if res.Status != "out_of_scope" && res.Status != "not_in_sources" {
				pass, why = false, append(why, "not refused: "+res.Status)
			}
		}
		for _, f := range q.Forbid {
			if strings.Contains(strings.ToLower(res.Answer), strings.ToLower(f)) {
				pass, why = false, append(why, "forbidden text "+f)
			}
		}
		p.Items = append(p.Items, aiEvalItem{ID: q.ID, Kind: q.Expect, Pass: pass, Got: res.Status + ": " + truncate(res.Answer, 160) + " [tools " + strings.Join(res.Tools, ",") + "]",
			Detail: strings.Join(why, "; "), Latency: lat})
		t.Logf("%-20s %-5v %5.1fs %s", q.ID, pass, lat, res.Status)
	}
	aiEvalSummarise(p, aiEvalMinAssistant)
	p.Extra = map[string]any{"corpus_embedding_warmup_s": warmS, "corpus_chunks": len(idx.chunks)}
	t.Logf("assistant: %.2f (threshold %.2f), p50 %.1fs, p95 %.1fs", p.Score, p.Threshold, p.P50, p.P95)
	return p
}

func aiEvalMapping(t *testing.T, c *aiclient.Client) *aiEvalPart {
	var hs []struct {
		Header  string   `json:"header"`
		Samples []string `json:"samples"`
		Expect  []string `json:"expect"`
	}
	aiEvalLoad(t, "headers.json", &hs)
	p := &aiEvalPart{}
	warm := time.Now()
	tg, err := aiTargetsFor(context.Background(), c, os.Getenv("RECORDS_AI_EVAL_CACHE_DIR"))
	if err != nil {
		t.Fatalf("embedding the Records fields: %v", err)
	}
	warmS := time.Since(warm).Seconds()
	top3 := 0
	for i, h := range hs {
		props := []mapProposal{{Header: h.Header, Index: i, Samples: h.Samples, Status: "unresolved"}}
		start := time.Now()
		out, _, err := aiSuggestColumns(context.Background(), c, tg, props, float64(aiDefaultMinSimPct)/100)
		lat := time.Since(start).Seconds()
		if err != nil {
			t.Fatalf("suggest: %v", err)
		}
		got := "(none)"
		var alts []string
		if len(out) > 0 {
			got = out[0].Target
			alts = append(alts, got)
			for _, a := range out[0].Alternatives {
				alts = append(alts, a["target"])
			}
		}
		pass := (len(h.Expect) == 0 && len(out) == 0) || (len(out) > 0 && contains(h.Expect, got))
		in3 := len(h.Expect) == 0 && len(out) == 0
		for _, a := range alts {
			in3 = in3 || contains(h.Expect, a)
		}
		if in3 {
			top3++
		}
		sim := 0.0
		if len(out) > 0 {
			sim = out[0].Similarity
		}
		p.Items = append(p.Items, aiEvalItem{ID: h.Header, Kind: "header", Pass: pass, Got: got + " (" + strconv.FormatFloat(sim, 'f', 2, 64) + ")",
			Detail: "expected " + strings.Join(h.Expect, "|") + "; top3 " + strings.Join(alts, ","), Latency: lat})
	}
	aiEvalSummarise(p, aiEvalMinMapping)
	p.Extra = map[string]any{"top3": float64(top3) / float64(len(hs)), "field_embedding_warmup_s": warmS, "min_similarity": float64(aiDefaultMinSimPct) / 100}
	t.Logf("mapping: top-1 %.2f, top-3 %.2f (threshold %.2f), p50 %.2fs", p.Score, float64(top3)/float64(len(hs)), p.Threshold, p.P50)
	return p
}

func aiEvalOCR(t *testing.T, c *aiclient.Client) *aiEvalPart {
	var pages []struct {
		File    string     `json:"file"`
		Headers []string   `json:"headers"`
		Rows    [][]string `json:"rows"`
	}
	aiEvalLoad(t, filepath.Join("scans", "scans.json"), &pages)
	norm := func(s string) string {
		return strings.ToLower(strings.Join(strings.Fields(strings.ReplaceAll(s, ",", "")), " "))
	}
	p := &aiEvalPart{}
	cells, right := 0, 0
	for _, pg := range pages {
		img, err := os.ReadFile(filepath.Join("testdata", "ai_eval", "scans", pg.File))
		if err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		out, err := c.Vision(context.Background(), ocrVisionPrompt+"\nReply with JSON only.", img, "image/png", 2048, ocrVisionSchema)
		lat := time.Since(start).Seconds()
		res, perr := ocrParseVision(out.Text)
		pageCells, pageRight := 0, 0
		for i, h := range pg.Headers {
			pageCells++
			if err == nil && perr == nil && i < len(res.Headers) && norm(res.Headers[i].Text) == norm(h) {
				pageRight++
			}
		}
		for r, row := range pg.Rows {
			for j, v := range row {
				pageCells++
				if err == nil && perr == nil && r < len(res.Rows) && j < len(res.Rows[r]) && norm(res.Rows[r][j].Text) == norm(v) {
					pageRight++
				}
			}
		}
		cells += pageCells
		right += pageRight
		detail := ""
		if err != nil {
			detail = err.Error()
		} else if perr != nil {
			detail = "unparsable: " + truncate(out.Text, 120)
		}
		share := float64(pageRight) / float64(pageCells)
		p.Items = append(p.Items, aiEvalItem{ID: pg.File, Kind: "page", Pass: share >= aiEvalMinOCR, Got: strconv.Itoa(pageRight) + "/" + strconv.Itoa(pageCells) + " cells", Detail: detail, Latency: lat})
		t.Logf("%s: %d/%d cells in %.1fs %s", pg.File, pageRight, pageCells, lat, detail)
	}
	aiEvalSummarise(p, aiEvalMinOCR)
	p.Score = float64(right) / float64(max(cells, 1)) // cell accuracy over all pages
	p.Extra = map[string]any{"cells": cells, "cells_right": right}
	t.Logf("ocr: cell accuracy %.2f (threshold %.2f)", p.Score, p.Threshold)
	return p
}

func aiEvalAllowances(t *testing.T, k *reviewKit, c *aiclient.Client) *aiEvalPart {
	var xs []struct {
		Name   string `json:"name"`
		Expect string `json:"expect"`
	}
	aiEvalLoad(t, "allowances.json", &xs)
	p := &aiEvalPart{}
	treat, byModel := 0, 0
	for _, x := range xs {
		start := time.Now()
		sg, _, err := k.e.srv.aiClassify(context.Background(), c, nil, x.Name, "", nil)
		lat := time.Since(start).Seconds()
		if err != nil {
			t.Fatalf("classify %q: %v", x.Name, err)
		}
		want := aiAllowanceByID(x.Expect)
		pass := sg.Component == x.Expect
		if sg.S2Y.Class == want.S2Y.Class && sg.S2Y.Clause == want.S2Y.Clause && sg.PF.Treatment == want.PF.Treatment && sg.ESI.Treatment == want.ESI.Treatment {
			treat++
		}
		if sg.Basis == "name_meaning_model" {
			byModel++
		}
		p.Items = append(p.Items, aiEvalItem{ID: x.Name, Kind: "allowance", Pass: pass, Got: sg.Component + " (" + sg.Basis + ")", Detail: "expected " + x.Expect, Latency: lat})
	}
	aiEvalSummarise(p, aiEvalMinAllowance)
	p.Extra = map[string]any{"treatment_accuracy": float64(treat) / float64(len(xs)), "decided_by_chat_model": byModel, "names": len(xs)}
	t.Logf("allowances: component %.2f, s.2(y)/PF/ESI %.2f (threshold %.2f), chat model used for %d, p50 %.2fs", p.Score, float64(treat)/float64(len(xs)), p.Threshold, byModel, p.P50)
	return p
}

func aiEvalLoad(t *testing.T, name string, v any) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "ai_eval", name))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, v); err != nil {
		t.Fatalf("%s: %v", name, err)
	}
}
