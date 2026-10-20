// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"interim-registers/pdfdoc"
	"interim-registers/render"
	"interim-registers/signing"
)

// empDocFakePrint returns a real (plain) PDF with the planned page count, so
// the per-employee split and signing run on genuine PDF structure.
func empDocFakePrint(_ context.Context, html []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
	pages := make([][]string, len(p.Pages))
	for i := range pages {
		pages[i] = []string{fmt.Sprintf("employee page %d", i+1)}
	}
	return pdfdoc.SimplePDF(pages), render.PrintInfo{Engine: "fake", Planned: len(p.Pages)}, nil
}

func empDocTestSigner(t *testing.T) signing.Signer {
	t.Helper()
	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(42), Subject: pkix.Name{CommonName: "UAT Signatory (SYNTHETIC)"}, NotBefore: time.Now().Add(-48 * time.Hour), NotAfter: time.Now().Add(48 * time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	cert, _ := x509.ParseCertificate(der)
	return &signing.LocalSigner{Key: key, Cert: cert, Chain: []*x509.Certificate{cert}, Provider: "pem"}
}

type empDocOptionsView struct {
	Formats []struct {
		FormatID   string `json:"format_id"`
		Kind       string `json:"kind"`
		FormState  string `json:"form_state"`
		ActCode    string `json:"act_code"`
		Employees  int    `json:"employees"`
		Contractor string `json:"contractor"`
		Reason     string `json:"reason"`
	} `json:"formats"`
	Signing struct {
		Available bool   `json:"available"`
		Reason    string `json:"reason"`
	} `json:"signing"`
}

func empDocWait(t *testing.T, c *client, id string) EmpDocRun {
	t.Helper()
	var run EmpDocRun
	// generous deadline: under -race a run of Chromium-free fake renders still takes seconds
	for deadline := time.Now().Add(90 * time.Second); time.Now().Before(deadline); {
		r := c.do("GET", "/employee-docs/runs/"+id, nil)
		if r.Status != http.StatusOK {
			t.Fatalf("get run: %d %s", r.Status, r.Body)
		}
		_ = json.Unmarshal(r.Body, &run)
		if run.Status != "running" {
			return run
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("run %s did not finish", id)
	return run
}

func TestEmployeeDocsOnDemoDataGenerateSignVerify(t *testing.T) {
	empDocPrint = empDocFakePrint
	t.Cleanup(func() { empDocPrint = nil; empDocSigner = signing.FromEnv })
	t.Setenv("RECORDS_SIGN_PROVIDER", "")
	e := newEnvReal(t, &fakeRenderer{})
	c := e.client().mustRegister("empdocs-demo@example.com")
	c.sample()
	ds := c.do("GET", "/datasets", nil).json(t)["datasets"].([]any)[0].(map[string]any)["id"].(string)
	locs := c.do("GET", "/locations", nil).json(t)["locations"].([]any)
	var site string
	found := map[string]map[string]int{}
	for _, l := range locs {
		lm := l.(map[string]any)
		r := c.do("GET", "/employee-docs/options?"+url.Values{"dataset_id": {ds}, "location_id": {lm["id"].(string)}, "period": {"2026-09"}}.Encode(), nil)
		if r.Status != http.StatusOK {
			t.Fatalf("options: %d %s", r.Status, r.Body)
		}
		var v empDocOptionsView
		_ = json.Unmarshal(r.Body, &v)
		found[lm["name"].(string)] = map[string]int{}
		for _, f := range v.Formats {
			found[lm["name"].(string)][f.Kind+":"+f.FormatID] = f.Employees
			if f.Employees == 0 {
				t.Errorf("%s at %s: no employees", f.FormatID, lm["name"])
			}
			// Labour Code period (Sep 2026): no repealed old-law CLRA or MW form applies.
			if f.ActCode == "clra" || f.ActCode == "mw" {
				t.Errorf("%s at %s applies in a Labour Code period", f.FormatID, lm["name"])
			}
		}
		if v.Signing.Available || !strings.Contains(v.Signing.Reason, "No signing provider") {
			t.Errorf("signing must be off without configuration: %+v", v.Signing)
		}
		if site == "" && len(v.Formats) > 0 {
			site = lm["id"].(string)
		}
	}
	t.Logf("employee documents by location: %v", found)
	// Sep 2026: no demo state has final OSH rules, so the Central rule 6
	// letter of appointment applies at every location (D-015 interim practice).
	for name, kinds := range found {
		if kinds["appointment_letter:res-central-code-oshwc-rule-6-letter-of-appointment"] == 0 {
			t.Errorf("%s: no rule 6 letter of appointment in Sep 2026", name)
		}
	}
	if site == "" {
		t.Fatal("no employee document applies anywhere on the demo company")
	}
	// October 2025 is an old-law period: the contractor site gets every kind
	// (CLRA Form XIV card, Form XV certificate, Form O leave book, wage slip),
	// each form once although the catalogue holds some from two sources.
	var chennai string
	for _, l := range locs {
		if l.(map[string]any)["name"] == "Chennai contractor site" {
			chennai = l.(map[string]any)["id"].(string)
		}
	}
	var old empDocOptionsView
	_ = json.Unmarshal(c.do("GET", "/employee-docs/options?"+url.Values{"dataset_id": {ds}, "location_id": {chennai}, "period": {"2025-10"}}.Encode(), nil).Body, &old)
	kinds, forms := map[string]bool{}, map[string]bool{}
	for _, f := range old.Formats {
		kinds[f.Kind] = true
		if forms[f.Kind+f.ActCode+f.FormState+fmt.Sprint(f.Employees)+f.FormatID] {
			t.Errorf("duplicate %s", f.FormatID)
		}
		forms[f.Kind+f.ActCode+f.FormState+fmt.Sprint(f.Employees)+f.FormatID] = true
	}
	for _, k := range []string{"wage_slip", "employment_card", "service_certificate", "leave_card"} {
		if !kinds[k] {
			t.Errorf("contractor site, Oct 2025: no %s (%+v)", k, old.Formats)
		}
	}
	if len(old.Formats) > 6 {
		t.Errorf("duplicates not collapsed: %d formats", len(old.Formats))
	}
	site = chennai
	r := c.do("POST", "/employee-docs/runs", map[string]any{"dataset_id": ds, "location_id": site, "period": "2025-10"})
	if r.Status != http.StatusAccepted {
		t.Fatalf("create: %d %s", r.Status, r.Body)
	}
	run := empDocWait(t, c, r.json(t)["id"].(string))
	if run.Status != "done" || len(run.Versions) != 1 {
		t.Fatalf("run %+v", run)
	}
	total := 0
	for _, it := range run.Items {
		if it.Status != "done" || len(it.Files) != it.Employees || it.Employees == 0 {
			t.Errorf("item %+v", it)
		}
		total += len(it.Files)
	}
	z := c.do("GET", "/employee-docs/runs/"+run.ID+"/download.zip", nil)
	zr, err := zip.NewReader(bytes.NewReader(z.Body), int64(len(z.Body)))
	if z.Status != http.StatusOK || err != nil {
		t.Fatalf("zip %d %v", z.Status, err)
	}
	perEmployee, combined := 0, 0
	for _, f := range zr.File {
		switch {
		case strings.Contains(f.Name, "/employees/") && strings.HasSuffix(f.Name, ".pdf"):
			perEmployee++
		case strings.HasSuffix(f.Name, "/combined.pdf"):
			combined++
		}
	}
	if perEmployee != total || combined != len(run.Items) {
		t.Errorf("zip: %d employee PDFs (want %d), %d combined (want %d)", perEmployee, total, combined, len(run.Items))
	}
	// Signing is refused with the reason while no provider is configured.
	if r := c.do("POST", "/employee-docs/runs/"+run.ID+"/sign", map[string]any{}); r.Status != http.StatusConflict || !strings.Contains(string(r.Body), "signer_unavailable") {
		t.Fatalf("sign without provider: %d %s", r.Status, r.Body)
	}
	// With a throwaway test certificate: a new signed version, verified.
	empDocSigner = func() signing.Signer { return empDocTestSigner(t) }
	if r := c.do("POST", "/employee-docs/runs/"+run.ID+"/sign", map[string]any{}); r.Status != http.StatusOK {
		t.Fatalf("sign: %d %s", r.Status, r.Body)
	}
	run = empDocWait(t, c, run.ID)
	if len(run.Versions) != 2 || run.Versions[1].Kind != "signed" || run.Versions[1].Signature == nil || run.Versions[1].Signature.Documents != total+len(run.Items) {
		t.Fatalf("versions %+v", run.Versions)
	}
	for _, v := range []int{1, 2} {
		vr := c.do("GET", fmt.Sprintf("/employee-docs/runs/%s/verify?version=%d", run.ID, v), nil).json(t)
		want := 0.0
		if v == 2 {
			want = float64(total + len(run.Items))
		}
		if vr["valid"] != want || vr["signed"] != want {
			t.Errorf("version %d verification: valid %v signed %v want %v", v, vr["valid"], vr["signed"], want)
		}
	}
	// One signed file, downloaded and checked through the verification endpoint, then tampered.
	p := run.Items[0].Files[0].Path
	f := c.do("GET", "/employee-docs/runs/"+run.ID+"/file?"+url.Values{"path": {p}, "version": {"2"}}.Encode(), nil)
	if f.Status != http.StatusOK {
		t.Fatalf("file: %d %s", f.Status, f.Body)
	}
	if rep := c.empRaw("POST", "/signing/verify", "application/pdf", f.Body).json(t); rep["all_valid"] != true {
		t.Errorf("uploaded signed file: %v", rep)
	}
	bad := bytes.Replace(f.Body, []byte("employee page"), []byte("employee pagX"), 1)
	if rep := c.empRaw("POST", "/signing/verify", "application/pdf", bad).json(t); rep["all_valid"] != false {
		t.Errorf("tampered file verified: %v", rep)
	}
	// The unsigned version is kept unchanged.
	if f1 := c.do("GET", "/employee-docs/runs/"+run.ID+"/file?"+url.Values{"path": {p}, "version": {"1"}}.Encode(), nil); signing.VerifyPDF(f1.Body).Signed {
		t.Error("version 1 was overwritten by the signed files")
	}
	// Quick bundles offer the pack.
	qb := c.do("GET", "/quick-bundles?location_id.employee_docs="+site, nil).json(t)
	var card map[string]any
	for _, p := range qb["presets"].([]any) {
		if p.(map[string]any)["id"] == "employee_docs" {
			card = p.(map[string]any)
		}
	}
	if card == nil || card["summary"].(map[string]any)["available"] != true || card["summary"].(map[string]any)["documents"].(float64) < 1 {
		t.Errorf("quick preset: %v", card)
	}
}

func TestEmployeeDocsAccessAndPrintProfileSetting(t *testing.T) {
	e := newEnvReal(t, &fakeRenderer{})
	c := e.client().mustRegister("empdocs-access@example.com")
	c.sample()
	other := e.client().mustRegister("empdocs-other@example.com")
	if r := other.do("GET", "/employee-docs/runs/edr_000000000000000000000000", nil); r.Status != http.StatusNotFound {
		t.Errorf("unknown run: %d", r.Status)
	}
	if r := c.do("GET", "/employee-docs/runs/../../etc", nil); r.Status == http.StatusOK {
		t.Error("path traversal answered")
	}
	if r := c.empRaw("POST", "/signing/verify", "application/pdf", []byte("not a pdf")); r.Status != http.StatusUnprocessableEntity {
		t.Errorf("junk upload: %d", r.Status)
	}
	pr := c.do("GET", "/print/profiles", nil).json(t)
	if pr["selected"] != "standard" || len(pr["profiles"].([]any)) != 6 {
		t.Fatalf("profiles %v", pr)
	}
	if r := c.do("PUT", "/settings/print.register_profile", map[string]any{"scope": "org", "value": "bound_register_fixed", "reason": "Bound books for inspection"}); r.Status >= 300 {
		t.Fatalf("set profile: %d %s", r.Status, r.Body)
	}
	if got := e.srv.printProfileFor(c.org); got.ID != "bound_register_fixed" || got.MinPages != 24 {
		t.Errorf("profile after setting: %+v", got)
	}
}

// empRaw posts a raw body with the client's CSRF token.
func (c *client) empRaw(method, path, ctype string, body []byte) resp {
	c.e.t.Helper()
	return c.raw(method, path, bytes.NewReader(body), ctype, map[string]string{"X-CSRF-Token": c.csrf})
}
