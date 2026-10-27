// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Document Review service: the end-to-end synthetic case through the API,
// a fake external module receiving signed webhooks, an invited external
// user in MySpace, tenant isolation, and contractor compliance using the
// service through the API. All data is synthetic.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"interim-registers/compliance"
	"interim-registers/svc"
	"interim-registers/svc/catalog"
	"interim-registers/svc/contract"
	drsvc "interim-registers/svc/docreview"
	"interim-registers/workforce"
)

// drComp adds the governed ESI rates to the fake engine (ccESIRates).
type drComp struct{ fakeCompliance }

func (drComp) Parameters(string) []workforce.ParamUse {
	return []workforce.ParamUse{{Key: "esi.employee_rate", Value: "0.75"}, {Key: "esi.employer_rate", Value: "3.25"}}
}

func drCols(labels ...string) []workforce.Column {
	var out []workforce.Column
	for i, l := range labels {
		label, binding, _ := strings.Cut(l, "=")
		out = append(out, workforce.Column{Key: fmt.Sprintf("c%02d", i+1), Label: label, Binding: binding})
	}
	return out
}

// drLib holds synthetic register formats with realistic headings.
func drLib() fakeLib {
	days := []workforce.Column{}
	for d := 1; d <= 31; d++ {
		days = append(days, workforce.Column{Key: fmt.Sprintf("d%02d", d), Label: fmt.Sprint(d), Binding: fmt.Sprintf("att.day:%d", d), Repeat: "days"})
	}
	lib := newFakeLib()
	lib.entries = append(lib.entries,
		workforce.FormatEntry{ID: "dr-central-form-xvii", ActCode: "clra", State: "Central", FormCode: "Form XVII", Title: "Register of wages", Kind: "register",
			Columns: drCols("Sl. No.=calc.serial", "Employee code=emp.code", "Name of workman=emp.name", "UAN=emp.uan", "ESI number=emp.esi_no", "Category=emp.skill_category",
				"Days worked=month.days_worked", "Basic wages=earn.basic", "Gross wages=month.gross", "PF=deduct.pf", "ESI=deduct.esi", "Net amount paid=month.net_paid", "Signature")},
		workforce.FormatEntry{ID: "dr-central-form-xvi", ActCode: "clra", State: "Central", FormCode: "Form XVI", Title: "Muster roll", Kind: "register",
			Columns: append(drCols("Sl. No.=calc.serial", "Employee code=emp.code", "Name=emp.name", "Category=emp.skill_category"), days...)},
		workforce.FormatEntry{ID: "dr-central-form-xiii", ActCode: "clra", State: "Central", FormCode: "Form XIII", Title: "Register of workmen employed by contractor", Kind: "register",
			Columns: drCols("Sl. No.=calc.serial", "Employee code=emp.code", "Name=emp.name", "Father's name=emp.father_or_spouse", "Date of joining=emp.doj", "UAN=emp.uan", "ESI number=emp.esi_no", "Category=emp.skill_category")},
		workforce.FormatEntry{ID: "dr-central-form-xxiii", ActCode: "clra", State: "Central", FormCode: "Form XXIII", Title: "Register of overtime", Kind: "register",
			Columns: drCols("Employee code=emp.code", "Name=emp.name", "Overtime hours=month.ot_hours", "Overtime wages=earn.ot_wages")},
		workforce.FormatEntry{ID: "dr-central-form-xx", ActCode: "clra", State: "Central", FormCode: "Form XX", Title: "Register of deductions for damage or loss", Kind: "register",
			Columns: drCols("Employee code=emp.code", "Name=emp.name", "Damage or loss caused=deduct.damage_note", "Amount of deduction=deduct.damage")},
	)
	return lib
}

// drKit is a Records server with the services hosted in process, as
// svc_wiring.go does, and the host's HTTP address for calling modules.
type drKit struct {
	*testEnv
	host     *svc.Host
	accounts *svc.Accounts
	entKey   []byte
	svcURL   string
}

func newDREnv(t *testing.T) *drKit {
	t.Helper()
	t.Setenv("RECORDS_SVC_ALLOW_INSECURE_CALLBACKS", "1")
	clock := &testClock{t: time.Date(2026, 10, 18, 9, 0, 0, 0, time.UTC)}
	rend := &fakeRenderer{}
	srv, err := NewServer(Config{DataDir: t.TempDir(), Clock: clock.Now, TestModePayments: true}, drLib(), rend, drComp{})
	if err != nil {
		t.Fatal(err)
	}
	return drKitFor(t, &testEnv{t: t, srv: srv, rend: rend, clock: clock}, true)
}

// drKitFor hosts validation, reconciliation and docreview for e's server
// and serves the API (own=true: e has no HTTP server yet).
func drKitFor(t *testing.T, e *testEnv, own bool) *drKit {
	t.Helper()
	key, hash := svc.NewKey("sa_records_platform")
	acc, err := svc.NewAccounts([]svc.Account{{ID: "sa_records_platform", Module: "records", Scopes: []string{"validation:*", "reconciliation:*", "docreview:*"}, Tenants: []string{"*"}, KeyHash: hash, RatePerMinute: 6000}})
	if err != nil {
		t.Fatal(err)
	}
	entKey := []byte(strings.Repeat("d", 32))
	services, _ := catalog.Services(compliance.MustNew(), "all")
	services = append(services, drsvc.New(e.srv.DocReviewBackend()))
	host, err := svc.NewHost(svc.HostConfig{Accounts: acc, EntitlementKey: entKey, AllowInsecureCallbacks: true, Now: e.clock.Now}, services...)
	if err != nil {
		t.Fatal(err)
	}
	e.srv.SetServices(&svc.Client{Key: key, HTTP: svc.InProcess(host)}, entKey)
	hs := httptest.NewServer(host)
	k := &drKit{testEnv: e, host: host, accounts: acc, entKey: entKey, svcURL: hs.URL}
	if own {
		mux := http.NewServeMux()
		mux.Handle("/api/v2/", e.srv.Handler())
		e.http = httptest.NewServer(mux)
		t.Cleanup(func() { e.http.Close(); e.srv.Close() })
	}
	t.Cleanup(func() { hs.Close(); host.Close() })
	return k
}

// module is a calling module with its own service account (svc.Client).
type module struct {
	t      *testing.T
	c      *svc.Client
	tenant string
	ent    string
	secret string
}

func (k *drKit) module(name, tenant, tier string) *module {
	k.t.Helper()
	id := "sa_" + name + "_1"
	key, hash := svc.NewKey(id)
	secret := base64.StdEncoding.EncodeToString([]byte(strings.Repeat(name[:1], 32)))
	if err := k.accounts.Add(svc.Account{ID: id, Module: name, Scopes: []string{"docreview:*"}, Tenants: []string{tenant}, KeyHash: hash, WebhookSecret: secret}); err != nil {
		k.t.Fatal(err)
	}
	tok, _ := svc.SignEntitlement(k.entKey, svc.Entitlement{Tenant: tenant, Tier: tier, Issuer: "billing", Expires: k.clock.Now().Add(time.Hour)})
	return &module{t: k.t, c: &svc.Client{BaseURL: k.svcURL, Key: key}, tenant: tenant, ent: tok, secret: secret}
}

func (m *module) call(op string, in any) (map[string]any, error) {
	var out map[string]any
	err := m.c.Call(context.Background(), drsvc.Name, op, svc.CallOptions{Tenant: m.tenant, Entitlement: m.ent}, in, &out)
	return out, err
}

func (m *module) must(op string, in any) map[string]any {
	m.t.Helper()
	out, err := m.call(op, in)
	if err != nil {
		m.t.Fatalf("%s: %v", op, err)
	}
	return out
}

func drStatusOf(err error) int {
	if e, ok := err.(*svc.APIError); ok {
		return e.Status
	}
	return 0
}

func (m *module) upload(sub, label, name string, data []byte, fields map[string]string) {
	m.t.Helper()
	m.must("upload", map[string]any{"submission_id": sub, "label": label, "file_name": name, "content_base64": base64.StdEncoding.EncodeToString(data), "fields": fields})
}

func drMultipart(name string, data []byte, fields map[string]string) (*bytes.Buffer, string) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", name)
	fw.Write(data)
	for k, v := range fields {
		mw.WriteField(k, v)
	}
	mw.Close()
	return &buf, mw.FormDataContentType()
}

// drWait polls a MySpace review job until it finishes.
func drWait(t *testing.T, get func(path string) resp, jobID string) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		m := get("/jobs/" + jobID).json(t)
		switch m["status"] {
		case "done":
			return
		case "failed":
			t.Fatalf("job failed: %v", m)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("job %s did not finish", jobID)
}

// hook is the fake external module's webhook receiver.
type hook struct {
	mu     sync.Mutex
	now    func() time.Time
	secret string
	got    []map[string]any
	bad    int
}

func (h *hook) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	h.mu.Lock()
	defer h.mu.Unlock()
	key, _ := base64.StdEncoding.DecodeString(h.secret)
	if err := svc.VerifyWebhook(key, r.Header.Get(svc.HeaderSignature), body, h.now(), 5*time.Minute); err != nil {
		h.bad++
		w.WriteHeader(401)
		return
	}
	var m map[string]any
	_ = json.Unmarshal(body, &m)
	m["_event_header"] = r.Header.Get("X-Records-Event")
	h.got = append(h.got, m)
	w.WriteHeader(204)
}

func (h *hook) wait(t *testing.T, n int, match func(map[string]any) bool) []map[string]any {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		h.mu.Lock()
		var out []map[string]any
		for _, m := range h.got {
			if match == nil || match(m) {
				out = append(out, m)
			}
		}
		h.mu.Unlock()
		if len(out) >= n {
			return out
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("expected %d webhook(s), got %d (bad signatures %d)", n, len(h.got), h.bad)
	return nil
}

func drXLSX(t *testing.T, title []string, rows ...[]string) []byte {
	t.Helper()
	var all [][]string
	for _, l := range title {
		all = append(all, []string{l})
	}
	all = append(all, rows...)
	b, err := writeXLSX([]xlsxSheet{{Name: "Sheet1", Rows: all, Bold: len(title) + 1}})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// ---------- synthetic documents ----------

var drWageHead = []string{"Sl. No.", "Employee code", "Name of workman", "UAN", "ESI number", "Category", "Days worked", "Basic wages", "Gross wages", "PF", "ESI", "Net amount paid", "Signature"}

func drWageRows(withPF bool) [][]string {
	rows := [][]string{
		{"1", "E01", "Asha Rao", "100000000001", "1000000001", "Skilled", "26", "15000", "15000", "1800", "113", "13087", ""},
		{"2", "E02", "Bala Kumar", "100000000002", "1000000002", "Skilled", "26", "15000", "15000", "1800", "113", "13087", ""},
		{"3", "E03", "Chitra Nair", "100000000003", "1000000003", "Unskilled", "20", "10000", "10000", "1200", "75", "8725", ""},
		{"4", "E05", "Ghost Worker", "100000000005", "1000000005", "Unskilled", "26", "8333", "9000", "1000", "68", "7932", ""},
	}
	head := drWageHead
	if !withPF { // drop the PF column: not in the prescribed format
		head = append(append([]string{}, drWageHead[:9]...), drWageHead[10:]...)
		for i, r := range rows {
			rows[i] = append(append([]string{}, r[:9]...), r[10:]...)
		}
	}
	return append([][]string{head}, rows...)
}

func drAttendance() [][]string {
	head := []string{"Sl. No.", "Employee code", "Name", "Category"}
	for d := 1; d <= 31; d++ {
		head = append(head, fmt.Sprint(d))
	}
	row := func(n, code, name, cat string, present int) []string {
		r := []string{n, code, name, cat}
		for d := 1; d <= 31; d++ {
			v := "A"
			if d <= present {
				v = "P"
			}
			r = append(r, v)
		}
		return r
	}
	return [][]string{head, row("1", "E01", "Asha Rao", "Skilled", 26), row("2", "E02", "Bala Kumar", "Skilled", 26),
		row("3", "E03", "Chitra Nair", "Unskilled", 20), row("4", "E04", "Devi Shah", "Unskilled", 26)}
}

func drEmployees() [][]string {
	return [][]string{{"Sl. No.", "Employee code", "Name", "Father's name", "Date of joining", "UAN", "ESI number", "Category"},
		{"1", "E01", "Asha Rao", "R Rao", "2024-04-01", "100000000001", "1000000001", "Skilled"},
		{"2", "E02", "Bala Kumar", "S Kumar", "2024-04-01", "100000000002", "1000000002", "Skilled"},
		{"3", "E03", "Chitra Nair", "M Nair", "2025-01-15", "100000000003", "1000000003", "Unskilled"},
		{"4", "E04", "Devi Shah", "K Shah", "", "100000000004", "1000000004", "Unskilled"}} // date of joining blank: incomplete
}

// E01's EPF share is 1700 in the ECR against 1800 deducted: a PF mismatch.
const drECR = "100000000001#~#Asha Rao#~#15000#~#15000#~#15000#~#15000#~#1700#~#1250#~#550#~#0#~#0\n" +
	"100000000002#~#Bala Kumar#~#15000#~#15000#~#15000#~#15000#~#1800#~#1250#~#550#~#0#~#0\n" +
	"100000000003#~#Chitra Nair#~#10000#~#10000#~#10000#~#10000#~#1200#~#833#~#367#~#6#~#0\n"

const drESIC = "IP Number,IP Name,No of Days for which wages paid/payable during the month,Total Monthly Wages,Reason Code for Zero workings days,Last Working Day\n" +
	"1000000001,Asha Rao,26,15000,,\n1000000002,Bala Kumar,26,15000,,\n1000000003,Chitra Nair,20,10000,,\n"

var drPDF = []byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n")

func drChecklist() []map[string]any {
	return []map[string]any{
		{"key": "wage_register", "label": "Register of wages (Form XVII)", "doc_type": "wage_register", "format_id": "dr-central-form-xvii"},
		{"key": "muster_roll", "label": "Muster roll (Form XVI)", "doc_type": "attendance_register", "format_id": "dr-central-form-xvi"},
		{"key": "workmen", "label": "Register of workmen (Form XIII)", "doc_type": "employee_register", "format_id": "dr-central-form-xiii"},
		{"key": "pf_ecr", "label": "PF ECR file", "doc_type": "ecr"},
		{"key": "esi_file", "label": "ESIC contribution file", "doc_type": "esic_contribution"},
		{"key": "pf_challan", "label": "PF challan receipt", "doc_type": "pf_challan", "required_fields": []string{"reference", "paid_on"}},
		{"key": "esi_challan", "label": "ESI challan receipt", "doc_type": "esi_challan", "required_fields": []string{"reference", "paid_on"}},
		{"key": "clra_licence", "label": "CLRA licence", "doc_type": "licence", "required_fields": []string{"valid_to"}},
		{"key": "overtime", "label": "Register of overtime (Form XXIII)", "doc_type": "overtime_register", "format_id": "dr-central-form-xxiii"},
		{"key": "deductions", "label": "Register of deductions (Form XX)", "doc_type": "deduction_register", "format_id": "dr-central-form-xx"},
	}
}

func drStatus(m map[string]any) map[string]any { return m["status"].(map[string]any) }

func drNum(m map[string]any, k string) int { return int(m[k].(float64)) }

func drItemStatus(m map[string]any, key string) string {
	for _, x := range drStatus(m)["items"].([]any) {
		it := x.(map[string]any)
		if it["key"] == key {
			return it["status"].(string)
		}
	}
	return ""
}

func drRemarks(m map[string]any) string {
	var out []string
	for _, x := range m["remarks"].([]any) {
		out = append(out, x.(string))
	}
	return strings.Join(out, "\n")
}

// ---------- the end-to-end case ----------

func TestDocReviewEndToEnd(t *testing.T) {
	k := newDREnv(t)
	admin := k.client().mustRegister("dr.admin@example.com")
	mod := k.module("audit_tool", admin.org, "premium") // the external module, entitled to premium by billing
	h := &hook{secret: mod.secret, now: k.clock.Now}
	ext := httptest.NewServer(h) // the external module's webhook receiver
	defer ext.Close()

	// the external module opens a submission and invites the auditee
	v := mod.must("open", map[string]any{"external_ref": "AUDIT-2026-09-SYN", "title": "Synthetic vendor audit, September 2026", "period": "2026-09",
		"state": "Karnataka", "checklist": drChecklist(), "callback_url": ext.URL + "/hooks/docreview",
		"participants": []map[string]any{{"email": "vendor.syn@example.com", "name": "Synthetic vendor accountant", "initial_password": "correct horse battery"}}})
	sub := v["id"].(string)
	if v["tier"] != "premium" || v["module"] != "audit_tool" {
		t.Fatalf("open: tier %v module %v", v["tier"], v["module"])
	}

	// round 1: 8 of 10 uploaded; wage register without its PF column, overtime
	// register with the wrong columns, deductions register without its form number
	mod.upload(sub, "wage_register", "wages.xlsx", drXLSX(t, []string{"Form XVII", "Register of wages"}, drWageRows(false)...), nil)
	mod.upload(sub, "muster_roll", "muster.xlsx", drXLSX(t, []string{"Form XVI", "Muster roll"}, drAttendance()...), nil)
	mod.upload(sub, "workmen", "workmen.xlsx", drXLSX(t, []string{"Form XIII"}, drEmployees()...), nil)
	mod.upload(sub, "", "ecr_sep.txt", []byte(drECR), nil) // unlabelled: the classifier places it
	mod.upload(sub, "esi_file", "esic.csv", []byte(drESIC), nil)
	mod.upload(sub, "pf_challan", "pf-challan.pdf", drPDF, map[string]string{"reference": "SYN-TRRN-1", "paid_on": "2026-10-14"})
	mod.upload(sub, "overtime", "ot.xlsx", drXLSX(t, []string{"Form XXIII"}, []string{"Emp", "Hours"}, []string{"E01", "4"}), nil)
	deductions := drXLSX(t, []string{"Register of deductions"}, []string{"Employee code", "Name", "Damage or loss caused", "Amount of deduction"}, []string{"E02", "Bala Kumar", "Broken tool", "200"})
	mod.upload(sub, "deductions", "deductions.xlsx", deductions, nil)

	// round 1 runs as a framework job with a signed callback
	js, err := mod.c.Submit(context.Background(), drsvc.Name, "review", svc.CallOptions{Tenant: mod.tenant, Entitlement: mod.ent}, map[string]any{"submission_id": sub}, ext.URL+"/hooks/job")
	if err != nil {
		t.Fatal(err)
	}
	if js, err = mod.c.Wait(context.Background(), drsvc.Name, js.ID, svc.CallOptions{Tenant: mod.tenant}, 10*time.Millisecond); err != nil || js.Status != "succeeded" {
		t.Fatalf("review job: %v %+v", err, js)
	}
	v = mod.must("status", map[string]any{"submission_id": sub})
	st := drStatus(v)
	if drNum(st, "submitted") != 8 || drNum(st, "required") != 10 || drNum(st, "round") != 1 || drNum(st, "max_rounds") != 3 {
		t.Fatalf("round 1 counts: %v", st)
	}
	rem := drRemarks(v)
	for _, want := range []string{"8 of 10 documents submitted; 2 remaining: ESI challan receipt; CLRA licence.", "3 of 8 documents are not in the prescribed format.",
		"1 required column(s) of Form XVII (Register of wages) not found: PF", "the form number “Form XX” is not printed", "“Date of joining” is blank in 1 of 4 row(s)"} {
		if !strings.Contains(rem, want) {
			t.Errorf("round 1 remarks lack %q:\n%s", want, rem)
		}
	}
	if drItemStatus(v, "pf_ecr") != "ok" {
		t.Errorf("unlabelled ECR not placed by the classifier: %s", drItemStatus(v, "pf_ecr"))
	}
	for _, a := range v["last_round"].(map[string]any)["assignments"].([]any) {
		m := a.(map[string]any)
		if m["item_key"] == "pf_ecr" && (m["by"] != "classifier" || !strings.Contains(m["reason"].(string), "confidence")) {
			t.Errorf("classifier assignment without confidence: %v", m)
		}
	}
	rej := v["rejected"].([]any)
	if len(rej) != 3 || !strings.HasSuffix(rej[0].(map[string]any)["sample_url"].(string), "/sample.xlsx") {
		t.Fatalf("rejected with sample links: %v", rej)
	}
	// the prescribed sample format, rendered from the library
	smp := mod.must("sample", map[string]any{"submission_id": sub, "key": "overtime"})
	raw, _ := base64.StdEncoding.DecodeString(smp["content_base64"].(string))
	book, err := readXLSX(raw)
	if err != nil {
		t.Fatal(err)
	}
	var cells []string
	for _, row := range book.Sheets[book.Order[0]] {
		for _, c := range row {
			cells = append(cells, c.V)
		}
	}
	if j := strings.Join(cells, "|"); !strings.Contains(j, "Form XXIII") || !strings.Contains(j, "Overtime hours") {
		t.Fatalf("sample content: %s", j)
	}
	if p := mod.must("sample", map[string]any{"submission_id": sub, "key": "overtime", "format": "pdf"}); p["content_type"] != "application/pdf" {
		t.Fatalf("sample pdf: %v", p["content_type"])
	}

	// the invited vendor sees the card in MySpace and re-uploads there
	guest := k.login("vendor.syn@example.com", "correct horse battery")
	if me := guest.do("GET", "/me", nil).json(t); me["role"] != drGuestRole {
		t.Fatalf("guest role: %v", me["role"])
	}
	conv := string(guest.do("GET", "/myspace/conversation", nil).Body)
	if !strings.Contains(conv, `"type":"doc_review"`) || !strings.Contains(conv, sub) {
		t.Fatalf("no review card in the vendor's MySpace: %s", conv)
	}
	if l := guest.do("GET", "/docreview/submissions", nil).json(t)["submissions"].([]any); len(l) != 1 {
		t.Fatalf("guest list: %v", l)
	}
	if r := guest.do("GET", "/docreview/submissions/"+sub+"/items/overtime/sample.xlsx", nil); r.Status != 200 {
		t.Fatalf("guest sample: %d", r.Status)
	}
	gb, gct := drMultipart("wages-v2.xlsx", drXLSX(t, []string{"Form XVII", "Register of wages"}, drWageRows(true)...), map[string]string{"label": "wage_register"})
	if r := guest.raw("POST", "/docreview/submissions/"+sub+"/documents", gb, gct, map[string]string{"X-CSRF-Token": guest.csrf}); r.Status != 201 {
		t.Fatalf("guest upload: %d %s", r.Status, r.Body)
	}
	gb, gct = drMultipart("esi-challan.pdf", drPDF, map[string]string{"label": "esi_challan", "reference": "SYN-ESI-1", "paid_on": "2026-10-14"})
	if r := guest.raw("POST", "/docreview/submissions/"+sub+"/documents", gb, gct, map[string]string{"X-CSRF-Token": guest.csrf}); r.Status != 201 {
		t.Fatalf("guest upload 2: %d %s", r.Status, r.Body)
	}
	if r := guest.do("POST", "/docreview/submissions/"+sub+"/items/overtime/decision", map[string]any{"decision": "accept"}); r.Status != 403 {
		t.Fatalf("guest decided: %d", r.Status)
	}
	// round 2 started by the vendor from MySpace
	r := guest.do("POST", "/docreview/submissions/"+sub+"/review", nil)
	if r.Status != 202 {
		t.Fatalf("guest review: %d %s", r.Status, r.Body)
	}
	drWait(t, func(p string) resp { return guest.do("GET", "/docreview"+p, nil) }, r.json(t)["id"].(string))
	v = guest.do("GET", "/docreview/submissions/"+sub, nil).json(t)
	st = drStatus(v)
	if drNum(st, "round") != 2 || drItemStatus(v, "wage_register") != "ok" || drItemStatus(v, "esi_challan") != "ok" || drNum(st, "submitted") != 9 {
		t.Fatalf("round 2: %v", st)
	}
	if !strings.Contains(drRemarks(v), "9 of 10 documents submitted; 1 remaining: CLRA licence.") {
		t.Errorf("round 2 remarks:\n%s", drRemarks(v))
	}

	// round 3, synchronously: nothing more arrives
	v = mod.must("review", map[string]any{"submission_id": sub})
	st = drStatus(v)
	if st["state"] != "with_auditor" || st["compliance"] != "with_auditor" {
		t.Fatalf("round 3 state: %v %v", st["state"], st["compliance"])
	}
	for key, want := range map[string]string{"overtime": "with_auditor", "deductions": "with_auditor", "workmen": "accepted_incomplete", "clra_licence": "missing_final"} {
		if got := drItemStatus(v, key); got != want {
			t.Errorf("%s: %s, want %s", key, got, want)
		}
	}
	// a further round is refused: nothing waits for the submitter
	if _, err := mod.call("review", map[string]any{"submission_id": sub}); drStatusOf(err) != 409 {
		t.Errorf("4th round: %v", err)
	}
	// reconciliation and figures caught the ghost, the left-out employee and the PF mismatch
	rec := st["reconciliation"].(map[string]any)
	if g := fmt.Sprint(rec["ghost_employees"]); !strings.Contains(g, "E05 Ghost Worker") {
		t.Errorf("ghost not caught: %v", g)
	}
	if l := fmt.Sprint(rec["left_out_employees"]); !strings.Contains(l, "E04 Devi Shah") {
		t.Errorf("left-out not caught: %v", l)
	}
	if !strings.HasPrefix(rec["service"].(string), "svc/reconciliation/v1") {
		t.Errorf("reconciliation service not used: %v", rec["service"])
	}
	svcChecks := 0
	for _, c := range rec["checks"].([]any) {
		if strings.HasPrefix(c.(map[string]any)["id"].(string), "svc:") {
			svcChecks++
		}
	}
	if svcChecks == 0 {
		t.Errorf("no comparisons from the reconciliation service: %v", rec["checks"])
	}
	var pf map[string]any
	for _, c := range st["figures"].(map[string]any)["checks"].([]any) {
		if c.(map[string]any)["id"] == "pf_ecr" {
			pf = c.(map[string]any)
		}
	}
	if pf["status"] != "mismatch" || pf["register_total"] != "5800.00" || pf["file_total"] != "4700.00" || !strings.Contains(fmt.Sprint(pf["employees"]), "E01 Asha Rao: register 1800.00, ECR 1700.00") {
		t.Errorf("PF mismatch not caught: %v", pf)
	}
	val := st["validation"].(map[string]any)
	if val["ran"] != true || val["service"] != "svc/validation/v1" || val["tier"] != "free" || val["requested_tier"] != "premium" || !strings.Contains(val["not_on_plan"].(string), "plan is free") {
		t.Errorf("validation: %v", val)
	}

	// escalation: H tasks for the two format items, owned by the administrator
	tasks := admin.do("GET", "/tasks", nil).json(t)
	n := 0
	for _, x := range tasks["items"].([]any) {
		if strings.Contains(x.(map[string]any)["task"].(map[string]any)["title"].(string), "Document review") {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("escalation tasks: %d", n)
	}

	// the auditor decides; the review completes non-compliant
	if r := admin.do("POST", "/docreview/submissions/"+sub+"/items/overtime/decision", map[string]any{"decision": "accept", "note": "Hours and wages are present under other headings"}); r.Status != 200 {
		t.Fatalf("accept: %d %s", r.Status, r.Body)
	}
	r = admin.do("POST", "/docreview/submissions/"+sub+"/items/deductions/decision", map[string]any{"decision": "reject", "note": "Not the prescribed Form XX"})
	if r.Status != 200 {
		t.Fatalf("reject: %d %s", r.Status, r.Body)
	}
	v = r.json(t)
	st = drStatus(v)
	if st["state"] != "completed" || st["compliance"] != "non_compliant" {
		t.Fatalf("final: %v / %v", st["state"], st["compliance"])
	}
	rem = drRemarks(v)
	for _, want := range []string{"CLRA licence: not submitted", "Register of workmen (Form XIII): incomplete", "rejected by the auditor (Not the prescribed Form XX)", "Possible ghost employees", "Employees left out", "PF deductions"} {
		if !strings.Contains(rem, want) {
			t.Errorf("final remarks lack %q:\n%s", want, rem)
		}
	}
	if _, err := mod.call("upload", map[string]any{"submission_id": sub, "label": "clra_licence", "file_name": "late.pdf", "content_base64": base64.StdEncoding.EncodeToString(drPDF)}); drStatusOf(err) != 409 {
		t.Errorf("upload after completion: %v", err)
	}
	if out := mod.must("remarks", map[string]any{"submission_id": sub}); out["compliance"] != "non_compliant" || !strings.Contains(out["text"].(string), "Outcome: non-compliant") {
		t.Errorf("remarks op: %v", out)
	}

	// the audit trail: every round, decision and reason, chained
	tr := mod.must("trail", map[string]any{"submission_id": sub})
	if tr["intact"] != true {
		t.Fatalf("trail broken: %v", tr["broken_at"])
	}
	kinds := map[string]int{}
	for _, x := range tr["trail"].([]any) {
		kinds[x.(map[string]any)["kind"].(string)]++
	}
	for _, k := range []string{"submission_opened", "document_uploaded", "round_started", "format_rejected", "escalated", "incomplete", "accepted_incomplete", "missing_final", "task_created", "auditor_accept", "auditor_reject", "outcome"} {
		if kinds[k] == 0 {
			t.Errorf("trail lacks %s: %v", k, kinds)
		}
	}
	if kinds["round_started"] != 3 {
		t.Errorf("rounds in trail: %d", kinds["round_started"])
	}

	// the external module received the job callback and a signed event per round and decision
	if jobs := h.wait(t, 1, func(m map[string]any) bool { return m["_event_header"] == "" }); jobs[0]["status"] != "succeeded" {
		t.Errorf("job callback: %v", jobs[0])
	}
	got := h.wait(t, 5, func(m map[string]any) bool { return m["_event_header"] != "" })
	events := []string{}
	for _, m := range got {
		events = append(events, m["_event_header"].(string))
		if m["submission_id"] != sub || m["external_ref"] != "AUDIT-2026-09-SYN" || len(m["remarks"].([]any)) == 0 {
			t.Errorf("webhook payload: %v", m)
		}
	}
	if events[2] != "docreview.escalated" || events[len(events)-1] != "docreview.completed" {
		t.Errorf("webhook events: %v", events)
	}
	last := got[len(got)-1]["status"].(map[string]any)
	if last["compliance"] != "non_compliant" || drNum(last, "required") != 10 {
		t.Errorf("last webhook status: %v", last)
	}
	if d := mod.must("deliveries", map[string]any{"submission_id": sub})["deliveries"].([]any); len(d) != 5 {
		t.Errorf("deliveries: %d", len(d))
	}
}

// ---------- tenant isolation ----------

func TestDocReviewTenantIsolation(t *testing.T) {
	k := newDREnv(t)
	a := k.client().mustRegister("dr.a@example.com")
	b := k.client().mustRegister("dr.b@example.com")
	modA, modB := k.module("onboarding", a.org, "free"), k.module("notices", b.org, "free")
	open := func(m *module, title string, parts []map[string]any) string {
		return m.must("open", map[string]any{"title": title, "period": "2026-09", "checklist": drChecklist()[:2], "participants": parts})["id"].(string)
	}
	s1 := open(modA, "Org A first", []map[string]any{{"email": "guest.a@example.com", "name": "Guest A", "initial_password": "correct horse battery"}})
	s2 := open(modA, "Org A second", nil)
	open(modB, "Org B", nil)

	// another tenant's module cannot act for tenant A, nor find A's submission under its own tenant
	foreign := *modB
	foreign.tenant = a.org
	if _, err := foreign.call("status", map[string]any{"submission_id": s1}); drStatusOf(err) != 403 {
		t.Errorf("org B module acting for org A: %v", err)
	}
	for _, op := range []string{"status", "trail", "remarks", "review"} {
		if _, err := modB.call(op, map[string]any{"submission_id": s1}); drStatusOf(err) != 404 {
			t.Errorf("org B %s of org A's submission: %v", op, err)
		}
	}
	if _, err := modB.call("sample", map[string]any{"submission_id": s1, "key": "wage_register"}); drStatusOf(err) != 404 {
		t.Errorf("org B sample: %v", err)
	}
	if r := b.do("GET", "/docreview/submissions/"+s1, nil); r.Status != 404 {
		t.Errorf("org B user: %d", r.Status)
	}
	// a tenant that is not a Records organisation
	ghost := k.module("ghosttenant", "org_000000000000000000000000", "free")
	if _, err := ghost.call("open", map[string]any{"title": "x", "checklist": drChecklist()[:1]}); drStatusOf(err) != 404 {
		t.Errorf("unknown tenant: %v", err)
	}
	// the invited guest sees only the submission it was invited to
	g := k.login("guest.a@example.com", "correct horse battery")
	if r := g.do("GET", "/docreview/submissions/"+s2, nil); r.Status != 404 {
		t.Errorf("guest sees another submission: %d", r.Status)
	}
	if l := g.do("GET", "/docreview/submissions", nil).json(t)["submissions"].([]any); len(l) != 1 || l[0].(map[string]any)["id"] != s1 {
		t.Errorf("guest list: %v", l)
	}
	if r := g.do("GET", "/locations", nil); r.Status != 403 {
		t.Errorf("guest reads locations: %d", r.Status)
	}
	// a wrong key, and a module without the docreview scope
	bad := *modA
	bad.c = &svc.Client{BaseURL: k.svcURL, Key: modA.c.Key + "x"}
	if _, err := bad.call("status", map[string]any{"submission_id": s1}); drStatusOf(err) != 401 {
		t.Errorf("bad key: %v", err)
	}
	key, hash := svc.NewKey("sa_noscope_1")
	_ = k.accounts.Add(svc.Account{ID: "sa_noscope_1", Module: "noscope", Scopes: []string{"validation:*"}, Tenants: []string{a.org}, KeyHash: hash})
	noscope := &module{t: t, c: &svc.Client{BaseURL: k.svcURL, Key: key}, tenant: a.org}
	if _, err := noscope.call("status", map[string]any{"submission_id": s1}); drStatusOf(err) != 403 {
		t.Errorf("no scope: %v", err)
	}
	// event callbacks must be https to a public address
	t.Setenv("RECORDS_SVC_ALLOW_INSECURE_CALLBACKS", "")
	if _, err := modB.call("open", map[string]any{"title": "x", "checklist": drChecklist()[:1], "callback_url": "http://127.0.0.1:9/x"}); drStatusOf(err) != 400 {
		t.Errorf("http callback accepted: %v", err)
	}
	if !drBlockedIP(net.ParseIP("127.0.0.1")) || !drBlockedIP(net.ParseIP("10.1.2.3")) || drBlockedIP(net.ParseIP("8.8.8.8")) {
		t.Errorf("address rule")
	}
	// the spec matches the served routes
	sp, err := contract.Parse(drsvc.Spec())
	if err != nil {
		t.Fatal(err)
	}
	if probs := contract.CheckRoutes(sp, drsvc.New(k.srv.DocReviewBackend())); len(probs) > 0 {
		t.Fatalf("spec and service differ: %v", probs)
	}
}

// the operations' answers conform to the committed OpenAPI document
func TestDocReviewResponsesConformToSpec(t *testing.T) {
	k := newDREnv(t)
	a := k.client().mustRegister("dr.spec@example.com")
	mod := k.module("audit_tool", a.org, "basic")
	sp, err := contract.Parse(drsvc.Spec())
	if err != nil {
		t.Fatal(err)
	}
	post := func(op string, in any) (int, []byte) {
		b, _ := json.Marshal(in)
		req, _ := http.NewRequest("POST", k.svcURL+"/svc/docreview/v1/"+op, bytes.NewReader(b))
		req.Header.Set("Authorization", "Bearer "+mod.c.Key)
		req.Header.Set(svc.HeaderTenant, a.org)
		req.Header.Set("Content-Type", "application/json")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, _ := io.ReadAll(res.Body)
		if err := sp.ValidateResponse("POST", "/svc/docreview/v1/"+op, res.StatusCode, body); err != nil {
			t.Errorf("%s %d: %v (%s)", op, res.StatusCode, err, body)
		}
		return res.StatusCode, body
	}
	code, body := post("open", map[string]any{"title": "Spec check", "period": "2026-09", "checklist": drChecklist()})
	if code != 200 {
		t.Fatalf("open %d %s", code, body)
	}
	var sub map[string]any
	_ = json.Unmarshal(body, &sub)
	id := sub["id"].(string)
	post("upload", map[string]any{"submission_id": id, "label": "pf_ecr", "file_name": "ecr.txt", "content_base64": base64.StdEncoding.EncodeToString([]byte(drECR))})
	for _, op := range []string{"review", "status", "remarks", "trail", "deliveries"} {
		if c, b := post(op, map[string]any{"submission_id": id}); c != 200 {
			t.Errorf("%s: %d %s", op, c, b)
		}
	}
	post("sample", map[string]any{"submission_id": id, "key": "wage_register"})
	post("invite", map[string]any{"submission_id": id, "email": "spec.guest@example.com", "name": "Spec guest", "initial_password": "correct horse battery"})
	if c, _ := post("status", map[string]any{"submission_id": "drs_000000000000000000000000"}); c != 404 {
		t.Errorf("unknown submission: %d", c)
	}
	if c, _ := post("open", map[string]any{"title": "x", "checklist": []any{}, "unexpected": 1}); c != 400 {
		t.Errorf("unknown field: %d", c)
	}
}

// ---------- contractor compliance uses the service through the client ----------

func TestDocReviewContractorComplianceDogfood(t *testing.T) {
	k := ccSetup(t)
	kit := drKitFor(t, k.e, false)
	up := k.adm.ccUpload(k.chakan, map[string]string{"period": "2026-09", "item_key": "wage_proof", "amount": "90000.00", "paid_on": "2026-10-06", "reference": "SYN-UTR-9"}, "wages.pdf", ccPDF)
	if up.Status != 201 {
		t.Fatalf("cc upload: %d %s", up.Status, up.Body)
	}
	// a PF challan with its ECR: the review receives the ECR without a second upload
	ecr := ccDemoECR(t, k, 0)
	pf := k.adm.ccUploadStat(k.chakan, map[string]string{"period": "2026-09", "item_key": "pf_challan", "paid_on": "2026-10-12", "reference": "SYN-TRRN-1"}, "ecr", "ecr.txt", ecr)
	if pf.Status != 201 || pf.json(t)["statutory_file_id"] == nil {
		t.Fatalf("pf challan: %d %s", pf.Status, pf.Body)
	}
	r := k.adm.do("POST", "/cc/contracts/"+k.chakan+"/document-review", map[string]any{"period": "2026-09"})
	if r.Status != 200 {
		t.Fatalf("start: %d %s", r.Status, r.Body)
	}
	m := r.json(t)
	sub := m["submission_id"].(string)
	if m["created"] != true || drNum(m, "documents_copied") < 1 {
		t.Fatalf("start: %v", m)
	}
	v := k.adm.do("GET", "/cc/contracts/"+k.chakan+"/document-review?period=2026-09", nil).json(t)
	if v["id"] != sub || v["module"] != "records" || drItemStatus(v, "wage_proof") != "ok" {
		t.Fatalf("cc review: %v", v["status"])
	}
	st := drStatus(v)
	if drNum(st, "round") != 1 || st["state"] != "awaiting_resubmission" || drNum(st, "submitted") < 1 {
		t.Fatalf("cc status: %v", st)
	}
	if drItemStatus(v, "pf_ecr") != "ok" || drItemStatus(v, "pf_challan") != "ok" {
		t.Errorf("the kept ECR did not reach the review: pf_ecr %s, pf_challan %s", drItemStatus(v, "pf_ecr"), drItemStatus(v, "pf_challan"))
	}
	ecrSHA := sha256Hex(ecr)
	found := false
	for _, d := range v["documents"].([]any) {
		found = found || d.(map[string]any)["sha256"] == ecrSHA
	}
	if !found {
		t.Errorf("the review does not hold the original ECR")
	}
	// it went through the service host: the docreview calls are in the framework's audit
	_ = kit
	deadline := time.Now().Add(20 * time.Second)
	for {
		d := k.adm.do("GET", "/audit?limit=200", nil)
		if strings.Contains(string(d.Body), "cc.document_review.round_completed") {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no in-process callback recorded: %s", d.Body)
		}
		time.Sleep(20 * time.Millisecond)
	}
	// the invited contractor user has the card in MySpace and can open it
	if r := k.cu.do("GET", "/docreview/submissions/"+sub, nil); r.Status != 200 {
		t.Fatalf("contractor user card: %d %s", r.Status, r.Body)
	}
	if c := k.cu.do("GET", "/myspace/conversation", nil); !strings.Contains(string(c.Body), sub) {
		t.Errorf("no card in the contractor user's MySpace: %d %s", c.Status, c.Body)
	}
	// running it again reuses the month's submission
	r = k.adm.do("POST", "/cc/contracts/"+k.chakan+"/document-review", map[string]any{"period": "2026-09"})
	if r.Status != 200 || r.json(t)["submission_id"] != sub || r.json(t)["created"] != false {
		t.Fatalf("second start: %d %s", r.Status, r.Body)
	}
	// without the services the route says so
	k.e.srv.svc = nil
	if r := k.adm.do("GET", "/cc/contracts/"+k.chakan+"/document-review?period=2026-09", nil); r.Status != 503 {
		t.Errorf("without services: %d", r.Status)
	}
}
