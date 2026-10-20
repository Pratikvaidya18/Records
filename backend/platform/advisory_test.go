// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"interim-registers/compliance"
	"interim-registers/render"
)

// advisoryKit is a review kit on the real compliance engine (so the demo
// data yields findings), on the Premium plan.
func advisoryKit(t *testing.T) *reviewKit {
	t.Helper()
	k := advisoryKitFree(t)
	h := map[string]string{"X-CSRF-Token": k.admin.csrf, "Idempotency-Key": "adv-kit"}
	if r := k.admin.raw("POST", "/checkout", strings.NewReader(`{"plan_id":"premium","tier":"premium","months":1,"headcount":30}`), "application/json", h); r.Status != 201 {
		t.Fatalf("checkout %d %s", r.Status, r.Body)
	}
	return k
}

func advisoryKitFree(t *testing.T) *reviewKit {
	t.Helper()
	eng, err := compliance.New()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	clock := &testClock{t: time.Date(2026, 10, 18, 9, 0, 0, 0, time.UTC)}
	srv, err := NewServer(Config{DataDir: dir, Clock: clock.Now, TestModePayments: true}, newFakeLib(), &fakeRenderer{}, eng)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.SeedDemo(); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	e := &testEnv{t: t, srv: srv, http: hs, clock: clock, dir: dir}
	t.Cleanup(func() { hs.Close(); srv.Close() })
	k := &reviewKit{e: e}
	k.admin = e.login(personaEmail("company_admin"), DemoPassword)
	k.audit = e.login(personaEmail("auditor"), DemoPassword)
	list := k.admin.do("GET", "/datasets", nil).json(t)["datasets"].([]any)
	if len(list) == 0 {
		t.Fatal("demo dataset missing")
	}
	k.ds = list[0].(map[string]any)["id"].(string)
	return k
}

func advisoryGet(t *testing.T, k *reviewKit, audience string) *advisoryReport {
	t.Helper()
	r := k.audit.do("GET", "/advisory?dataset_id="+k.ds+"&period=2026-08&audience="+audience, nil)
	if r.Status != 200 {
		t.Fatalf("%s: %d %s", audience, r.Status, r.Body)
	}
	var rep advisoryReport
	if err := json.Unmarshal(r.Body, &rep); err != nil {
		t.Fatal(err)
	}
	return &rep
}

// TestAdvisoryEveryFindingIsComplete: in every version each paragraph has a
// citation, a recommendation, do's and don'ts and a penalty reference (or
// says none is on file), and the report ends with next steps.
func TestAdvisoryEveryFindingIsComplete(t *testing.T) {
	k := advisoryKit(t)
	for _, aud := range []string{"payroll", "compliance", "management"} {
		rep := advisoryGet(t, k, aud)
		if rep.Audience != aud || rep.Footer != "Advisory, not legal advice; verify with your adviser" || rep.Version != advisoryVersion ||
			len(rep.SnapshotHash) != 64 || rep.GeneratedAt.IsZero() || rep.Brand != "ComplyMgmt.ai Records" {
			t.Fatalf("%s: header %+v", aud, rep.Footer)
		}
		if len(rep.Groups) == 0 {
			t.Fatalf("%s: demo data gave no findings", aud)
		}
		for _, g := range rep.Groups {
			for _, p := range g.Paras {
				advisoryCheckPara(t, aud, p)
			}
		}
		if len(rep.NextSteps) == 0 || len(rep.Footnotes) == 0 {
			t.Fatalf("%s: no next steps or footnotes", aud)
		}
		for _, s := range rep.NextSteps {
			if s.Owner == "" || s.Due == "" || s.Action == "" {
				t.Fatalf("%s: next step incomplete %+v", aud, s)
			}
		}
		if rep.Summary.RAG == "" || len(rep.Summary.Heat.Rows) == 0 || len(rep.Summary.TopRisks) == 0 {
			t.Fatalf("%s: summary %+v", aud, rep.Summary)
		}
	}
}

func advisoryCheckPara(t *testing.T, aud string, p advisoryPara) {
	t.Helper()
	c := p.Provision.Citation
	switch {
	case c.LegalRef == "" || c.Source == "" || c.Link == "" || p.Provision.Act == "" || p.Provision.Footnote == 0:
		t.Fatalf("%s %s: citation %+v", aud, p.No, p.Provision)
	case p.Tier == "" || p.Category == "" || p.RAG == "" || p.Severity == "" || p.Likelihood == "":
		t.Fatalf("%s %s: rating %+v", aud, p.No, p)
	case p.Recommendation == "":
		t.Fatalf("%s %s: no recommendation", aud, p.No)
	case len(p.Dos) < 2 || len(p.Dos) > 4 || len(p.Donts) < 2 || len(p.Donts) > 4:
		t.Fatalf("%s %s: do's %d don'ts %d", aud, p.No, len(p.Dos), len(p.Donts))
	case p.Risk.Exposure == "" || (len(p.Risk.PenaltyIDs) == 0) != p.Risk.NoPenalty:
		t.Fatalf("%s %s: risk %+v", aud, p.No, p.Risk)
	case p.Risk.NoPenalty && !strings.Contains(p.Risk.Exposure, "No penalty provision on file"):
		t.Fatalf("%s %s: missing no-penalty wording", aud, p.No)
	case !p.Risk.NoPenalty && !strings.Contains(p.Risk.Exposure, "verify with your adviser"):
		t.Fatalf("%s %s: exposure without verify label", aud, p.No)
	case p.Owner == "" || p.Due == "":
		t.Fatalf("%s %s: owner/date", aud, p.No)
	}
}

// TestAdvisoryPrintStructure: each version lays out to printable HTML with a
// cover, contents with page numbers, the six sections, page X of Y, the
// footer and the Karma K; the management print has no employee data.
func TestAdvisoryPrintStructure(t *testing.T) {
	k := advisoryKit(t)
	orgID := k.admin.do("GET", "/me", nil).json(t)["org"].(map[string]any)["id"].(string)
	ds, err := k.e.srv.repo.Dataset(orgID, k.ds)
	if err != nil {
		t.Fatal(err)
	}
	for _, aud := range []string{"payroll", "compliance", "management"} {
		rep := advisoryGet(t, k, aud)
		doc, pages, fonts, err := advisoryHTML(rep)
		if err != nil || pages < 6 || len(fonts) == 0 {
			t.Fatalf("%s: html %v pages %d", aud, err, pages)
		}
		if err := render.CheckPrintableHTML(doc); err != nil {
			t.Fatalf("%s: not printable: %v", aud, err)
		}
		html := string(doc)
		for _, want := range []string{"Contents", "1</span><span class=\"tt\">Executive summary", "Scope, sources and limitations", "Findings by statute",
			"Penalty consequences", "Action plan and next steps", "Annexure D: Glossary", "Page 1 of ", "Page 2 of ", "verify with your adviser",
			"ComplyMgmt.ai Records", "data:image/png;base64,", "Data snapshot hash", rep.SnapshotHash, "Prepared by", "Reviewed by", "Confidentiality",
			"<sup>1</sup>", "Heat map", "aria-label=\"Findings by rating\""} {
			if !strings.Contains(html, want) {
				t.Fatalf("%s: print lacks %q", aud, want)
			}
		}
		if !regexp.MustCompile(`>[1-9][0-9]* · (Red|Amber|Green)<`).MatchString(html) {
			t.Fatalf("%s: findings-by-statute chart has no counts", aud)
		}
		if strings.Count(html, `class="pg`) != pages {
			t.Fatalf("%s: %d pages planned, %d drawn", aud, pages, strings.Count(html, `class="pg`))
		}
		js, _ := json.Marshal(rep)
		if aud == "management" {
			for _, e := range ds.Employees {
				re := regexp.MustCompile(`\b(?:` + regexp.QuoteMeta(e.Code) + `|` + regexp.QuoteMeta(e.Name) + `)\b`)
				if re.Match(doc) || re.Match(js) {
					t.Fatalf("management version leaks employee %s", e.Code)
				}
			}
		}
		if aud == "payroll" && len(rep.Annex.Exceptions) == 0 {
			t.Fatal("payroll version lacks row-level exceptions")
		}
	}
}

// TestAdvisoryXLSXAndGating: the XLSX comes with each version; the
// management workbook has no exceptions sheet; tier gating is unchanged.
func TestAdvisoryXLSXAndGating(t *testing.T) {
	k := advisoryKitFree(t)
	q := "/advisory/report.xlsx?dataset_id=" + k.ds + "&period=2026-08&audience="
	bExpect(t, k.audit.do("GET", q+"payroll", nil), 402, "")
	bExpect(t, k.audit.do("GET", "/advisory/report.pdf?dataset_id="+k.ds+"&period=2026-08", nil), 402, "")
	h := map[string]string{"X-CSRF-Token": k.admin.csrf, "Idempotency-Key": "adv-x"}
	if r := k.admin.raw("POST", "/checkout", strings.NewReader(`{"plan_id":"premium","tier":"premium","months":1,"headcount":30}`), "application/json", h); r.Status != 201 {
		t.Fatalf("checkout %d", r.Status)
	}
	for _, aud := range []string{"payroll", "management"} {
		r := k.audit.do("GET", q+aud, nil)
		if r.Status != 200 || !strings.Contains(r.Header.Get("Content-Type"), "spreadsheetml") || len(r.Body) < 2000 {
			t.Fatalf("%s xlsx %d", aud, r.Status)
		}
	}
	rep := advisoryGet(t, k, "management")
	for _, sh := range advisorySheets(rep) {
		if sh.Name == "Exceptions" {
			t.Fatal("management workbook has employee rows")
		}
	}
	for _, sh := range advisorySheets(advisoryGet(t, k, "payroll")) {
		if sh.Name == "Findings" && len(sh.Rows) < 2 {
			t.Fatal("findings sheet empty")
		}
	}
}

func TestAdvisoryAssetsPinned(t *testing.T) {
	a, err := advisoryLoadAssets()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"IBMPlexSerif", "DMSans9pt", "ManropeExtraLight"} {
		if !contains(a.pdfFonts, f) {
			t.Fatalf("font %s not allowed", f)
		}
	}
	if !strings.HasPrefix(a.watermark, "data:image/png;base64,") {
		t.Fatal("watermark missing")
	}
}
