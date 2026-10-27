// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Retrieval corpus for the MySpace assistant's AI answers: Records' own
// help pages (aicorpus/help.v1.md), the validation rule catalogue (the
// source of docs/research/VALIDATION_RULES.md) and register coverage per
// state from the format library. These are product facts every signed-in
// user may read. A user's own findings and calendar are not in the corpus:
// they are fetched per question through the read-only tools (ai_tools.go)
// under the asking user's permissions.
//
// Search is lexical (BM25) and, once an embedding model is configured and
// the corpus has been embedded in the background, also semantic; the two
// rankings are fused by reciprocal rank. Lexical search alone keeps working
// when the embedding server is down.

import (
	"context"
	_ "embed"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"

	"interim-registers/aiclient"
	"interim-registers/compliance"
)

//go:embed aicorpus/help.v1.md
var aiHelpMarkdown string

type aiChunk struct {
	ID    string
	Kind  string // help | rule | coverage
	Title string
	Ref   string
	Href  string
	Text  string
	terms map[string]int
	n     int
}

type aiIndex struct {
	chunks []aiChunk
	df     map[string]int
	avgLen float64

	mu       sync.Mutex
	vecModel string      // embedding model the vectors belong to
	vecs     [][]float32 // per chunk, nil until embedded
	embedErr time.Time   // last failure (retry after a pause)
	running  bool
}

var aiIndexes sync.Map // *Server → *aiIndex

func (s *Server) aiCorpus() *aiIndex {
	if x, ok := aiIndexes.Load(s); ok {
		return x.(*aiIndex)
	}
	idx := aiBuildIndex(append(append(aiHelpChunks(), aiRuleChunks()...), s.aiCoverageChunks()...))
	x, _ := aiIndexes.LoadOrStore(s, idx)
	return x.(*aiIndex)
}

// aiHelpChunks parses "## slug | title | screen" sections.
func aiHelpChunks() []aiChunk {
	var out []aiChunk
	for _, sec := range strings.Split(aiHelpMarkdown, "\n## ")[1:] {
		head, body, _ := strings.Cut(sec, "\n")
		parts := strings.Split(head, "|")
		if len(parts) != 3 {
			continue
		}
		slug, title, href := strings.TrimSpace(parts[0]), strings.TrimSpace(parts[1]), strings.TrimSpace(parts[2])
		out = append(out, aiChunk{ID: "help:" + slug, Kind: "help", Title: title, Ref: "Help: " + title, Href: href, Text: strings.TrimSpace(body)})
	}
	return out
}

func aiRuleChunks() []aiChunk {
	cat := compliance.Rules()
	out := make([]aiChunk, 0, len(cat.Rules))
	for _, r := range cat.Rules {
		var b strings.Builder
		fmt.Fprintf(&b, "Rule %s: %s. %s Plan tier: %s. Severity: %s. Family: %s. Category: %s. Legal reference: %s.", r.ID, r.Title,
			strings.TrimSpace(r.Description), r.Tier, r.Severity, r.Family, r.Category, r.LegalRef)
		if r.FixHint != "" {
			b.WriteString(" How to fix: " + r.FixHint)
		}
		if r.Flags.StopRun {
			b.WriteString(" A failure stops the run for the affected location and period.")
		}
		if r.ImplementationStatus != "implemented" {
			b.WriteString(" Status: " + r.ImplementationStatus + ". " + r.StatusReason)
		}
		out = append(out, aiChunk{ID: "rule:" + r.ID, Kind: "rule", Title: r.ID + " " + r.Title, Ref: "Rule catalogue " + r.ID,
			Href: "/records/help/rules?q=" + r.ID, Text: b.String()})
	}
	return out
}

// aiCoverageChunks summarise the format library per state: how many
// register and return formats it holds for each Act and regime.
func (s *Server) aiCoverageChunks() []aiChunk {
	type key struct{ state, act, regime string }
	count := map[key]int{}
	states := map[string]bool{}
	for _, e := range s.lib.All() {
		st := e.State
		if st == "" {
			st = "Central"
		}
		states[st] = true
		count[key{st, e.Act, e.Regime}]++
	}
	names := make([]string, 0, len(states))
	for st := range states {
		names = append(names, st)
	}
	sort.Strings(names)
	var out []aiChunk
	for _, st := range names {
		var lines []string
		total := 0
		for k, n := range count {
			if k.state == st {
				regime := k.regime
				if regime == "" {
					regime = "any period"
				}
				lines = append(lines, fmt.Sprintf("%s (%s): %d formats", k.act, strings.ReplaceAll(regime, "_", " "), n))
				total += n
			}
		}
		sort.Strings(lines)
		out = append(out, aiChunk{ID: "coverage:" + strings.ToLower(strings.ReplaceAll(st, " ", "_")), Kind: "coverage", Title: "Coverage: " + st,
			Ref: "Coverage " + st, Href: "/records/coverage",
			Text: fmt.Sprintf("Register and return formats in the Records library for %s: %d in total. %s.", st, total, strings.Join(lines, "; "))})
	}
	return out
}

// ---------- lexical index ----------

var aiStop = map[string]bool{}

func init() {
	for _, w := range strings.Fields("a an and are as at be by can do does for from has have how i in is it its me my of on or our please show tell that the their there this to us was we what when where which who why will with you your") {
		aiStop[w] = true
	}
}

// aiExpand adds the long names of common statutory abbreviations, so "PF"
// finds rules written as "provident fund" and the reverse.
var aiExpand = map[string][]string{
	"pf": {"provident", "epf"}, "epf": {"provident", "pf"}, "esi": {"esic", "insurance"}, "esic": {"esi"},
	"pt": {"professional", "tax"}, "lwf": {"welfare", "labour"}, "mw": {"minimum", "wages"}, "ot": {"overtime"},
	"clra": {"contract", "labour"}, "bocw": {"building", "construction"}, "ismw": {"migrant"}, "s&e": {"shops", "establishments"},
	"minimum": {"min"}, "due": {"calendar", "deadline"}, "deadline": {"due"}, "salary": {"wages", "pay"}, "wage": {"wages"}, "pay": {"wages"},
}

func aiTokens(s string) []string {
	var out []string
	for _, f := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.Is(unicode.Mn, r) && !unicode.Is(unicode.Mc, r)
	}) {
		if aiStop[f] || len([]rune(f)) < 2 && !unicode.IsDigit([]rune(f)[0]) {
			continue
		}
		if len(f) > 4 && strings.HasSuffix(f, "s") && !strings.HasSuffix(f, "ss") {
			f = strings.TrimSuffix(f, "s")
		}
		out = append(out, f)
	}
	return out
}

func aiBuildIndex(chunks []aiChunk) *aiIndex {
	idx := &aiIndex{chunks: chunks, df: map[string]int{}}
	total := 0
	for i := range idx.chunks {
		c := &idx.chunks[i]
		c.terms = map[string]int{}
		for _, t := range aiTokens(c.Title + " " + c.Title + " " + c.Text) {
			c.terms[t]++
			c.n++
		}
		for t := range c.terms {
			idx.df[t]++
		}
		total += c.n
	}
	if len(chunks) > 0 {
		idx.avgLen = float64(total) / float64(len(chunks))
	}
	return idx
}

// lexical ranks chunks by BM25 for query (best first; zero scores dropped).
func (idx *aiIndex) lexical(query string) []int {
	order, _ := idx.lexicalScored(query)
	return order
}

// lexicalScored is lexical with the best score, which tells a real match
// (several rare query words) from noise (one common word).
func (idx *aiIndex) lexicalScored(query string) ([]int, float64) {
	var q []string
	for _, t := range aiTokens(query) {
		q = append(q, t)
		q = append(q, aiExpand[t]...)
	}
	const k1, b = 1.2, 0.75
	n := float64(len(idx.chunks))
	scores := make([]float64, len(idx.chunks))
	for _, t := range q {
		df := float64(idx.df[t])
		if df == 0 {
			continue
		}
		idf := math.Log(1 + (n-df+0.5)/(df+0.5))
		for i := range idx.chunks {
			tf := float64(idx.chunks[i].terms[t])
			if tf == 0 {
				continue
			}
			scores[i] += idf * tf * (k1 + 1) / (tf + k1*(1-b+b*float64(idx.chunks[i].n)/idx.avgLen))
		}
	}
	var order []int
	for i, sc := range scores {
		if sc > 0 {
			order = append(order, i)
		}
	}
	sort.SliceStable(order, func(i, j int) bool { return scores[order[i]] > scores[order[j]] })
	top := 0.0
	if len(order) > 0 {
		top = scores[order[0]]
	}
	return order, top
}

// aiLexicalStrong is the BM25 score above which a match is taken as real.
const aiLexicalStrong = 6.0

// ---------- semantic index ----------

// ensureVectors starts embedding the corpus in the background for model;
// it returns the vectors once they are ready, else nil.
func (idx *aiIndex) ensureVectors(c *aiclient.Client) [][]float32 {
	if !c.HasEmbed() {
		return nil
	}
	model := c.Config().EmbedModel + "@" + c.Config().EmbedURL
	idx.mu.Lock()
	defer idx.mu.Unlock()
	if idx.vecModel == model && idx.vecs != nil {
		return idx.vecs
	}
	if idx.running || time.Since(idx.embedErr) < 2*time.Minute {
		return nil
	}
	idx.running = true
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
		defer cancel()
		texts := make([]string, len(idx.chunks))
		for i, ch := range idx.chunks {
			texts[i] = aiCleanData(ch.Title+". "+ch.Text, 1500)
		}
		v, err := c.Embed(ctx, texts)
		idx.mu.Lock()
		defer idx.mu.Unlock()
		idx.running = false
		if err != nil {
			idx.embedErr = time.Now()
			return
		}
		idx.vecs, idx.vecModel = v, model
	}()
	return nil
}

// aiSearch returns up to k chunks for query, fusing the lexical and (when
// ready) semantic rankings. strong reports whether the best match is a real
// match rather than noise.
func (s *Server) aiSearch(ctx context.Context, c *aiclient.Client, query string, k int) (out []aiChunk, strong bool) {
	idx := s.aiCorpus()
	lex, top := idx.lexicalScored(query)
	fused := map[int]float64{}
	for r, i := range lex {
		if r >= 30 {
			break
		}
		fused[i] += 1 / float64(60+r)
	}
	strong = top >= aiLexicalStrong
	if vecs := idx.ensureVectors(c); vecs != nil {
		if qv, err := c.Embed(ctx, []string{aiCleanData(query, 500)}); err == nil && len(qv) == 1 {
			type sc struct {
				i int
				s float64
			}
			all := make([]sc, len(vecs))
			for i, v := range vecs {
				all[i] = sc{i, aiclient.Cosine(qv[0], v)}
			}
			sort.Slice(all, func(a, b int) bool { return all[a].s > all[b].s })
			for r := 0; r < 30 && r < len(all); r++ {
				fused[all[r].i] += 1 / float64(60+r)
			}
			strong = strong || (len(all) > 0 && all[0].s >= 0.55)
		}
	}
	order := make([]int, 0, len(fused))
	for i := range fused {
		order = append(order, i)
	}
	sort.Slice(order, func(a, b int) bool {
		if fused[order[a]] != fused[order[b]] {
			return fused[order[a]] > fused[order[b]]
		}
		return order[a] < order[b]
	})
	for _, i := range order {
		if len(out) == k {
			break
		}
		out = append(out, idx.chunks[i])
	}
	return out, strong
}
