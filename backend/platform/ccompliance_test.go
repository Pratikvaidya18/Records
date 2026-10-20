// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"strings"
	"testing"
	"time"

	"interim-registers/render"
	"interim-registers/workforce"
)

// ---------- pure checks ----------

func ccDoc(key, period string, f func(*CCDocument)) CCDocument {
	d := CCDocument{ID: "d-" + key, ContractID: "ctr_1", ItemKey: key, Period: period, Review: "accepted", UploadedAt: time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC), FileName: key + ".pdf"}
	if f != nil {
		f(&d)
	}
	return d
}

// ccTestInput is a fully compliant contract for 2026-09 checked on 2026-10-18.
func ccTestInput() ccInput {
	c := Contract{ID: "ctr_1", WorkOrder: "WO-1", LocationID: "loc_1", HeadcountCap: 3, Licences: map[string]string{"clra_licence": "SYN-CLRA-1"}}
	rec := func(code, paid string) workforce.MonthRecord {
		return workforce.MonthRecord{EmployeeCode: code, Period: "2026-09", PaymentDate: paid, Deductions: map[string]string{"pf": "1800.00", "esi": "120.00"},
			Employer: map[string]string{"pf_epf": "650.00", "eps": "1250.00", "edli": "75.00", "esi": "520.00"}}
	}
	months := map[string]workforce.MonthRecord{"W1": rec("W1", "2026-10-05"), "W2": rec("W2", "2026-10-07")}
	paid := func(amount, on string) func(*CCDocument) {
		return func(d *CCDocument) { d.Amount, d.PaidOn = amount, on }
	}
	docs := []CCDocument{
		ccDoc("wage_proof", "2026-09", paid("40000.00", "2026-10-05")),
		ccDoc("pf_challan", "2026-09", paid("7550.00", "2026-10-12")),  // (1800+650+1250+75) × 2
		ccDoc("esi_challan", "2026-09", paid("1280.00", "2026-10-12")), // (120+520) × 2
		ccDoc("pt_proof", "2026-09", paid("400.00", "2026-10-15")),
		ccDoc("clra_licence", "2026-04", func(d *CCDocument) { d.ValidFrom, d.ValidTo = "2026-04-01", "2027-03-31" }),
		ccDoc("insurance_policy", "2026-04", func(d *CCDocument) { d.ValidFrom, d.ValidTo = "2026-04-01", "2027-03-31" }),
	}
	return ccInput{Contract: c, Period: "2026-09", Today: "2026-10-18", LicenceTo: "2027-03-31", Assigned: []string{"W1", "W2"}, Months: months, Docs: docs,
		MWChecked: true, Settings: ccDefaultSettings()}
}

func ccHas(st CCContractStatus, check, sev string) bool {
	for _, i := range st.Issues {
		if i.Check == check && i.Severity == sev {
			return true
		}
	}
	return false
}

func ccItem(st CCContractStatus, key string) CCItemStatus {
	for _, it := range st.Items {
		if it.Key == key {
			return it
		}
	}
	return CCItemStatus{}
}

func ccWithout(in ccInput, key string) ccInput {
	var docs []CCDocument
	for _, d := range in.Docs {
		if d.ItemKey != key {
			docs = append(docs, d)
		}
	}
	in.Docs = docs
	return in
}

func TestCCRAGMainPaths(t *testing.T) {
	st := ccCheckContract(ccTestInput())
	if st.RAG != "green" || len(st.Issues) != 0 || st.PFExpected != "7550.00" || st.ESIExpected != "1280.00" {
		t.Fatalf("clean contract %+v", st)
	}
	if ccItem(st, "registers").Status != "from_records" || ccItem(st, "headcount").Status != "from_records" || ccItem(st, "bocw_registration").Status != "not_applicable" || ccItem(st, "lwf_proof").Status != "off" {
		t.Fatalf("item states %+v", st.Items)
	}
	if r := ccRecommend(st, ccDefaultSettings()); r.Action != "release" || !strings.Contains(r.Advisory, "Advisory only") {
		t.Fatalf("recommendation %+v", r)
	}
	// a missing item after its due date
	in := ccWithout(ccTestInput(), "pt_proof")
	in.Today = "2026-10-21" // PT is due on the 20th
	if st := ccCheckContract(in); st.RAG != "amber" || ccItem(st, "pt_proof").Status != "missing" || st.Missing != 1 {
		t.Fatalf("missing PT %+v", st)
	} else if r := ccRecommend(st, ccDefaultSettings()); r.Action != "release_with_conditions" || len(r.Conditions) != 1 {
		t.Fatalf("conditions %+v", r)
	}
	// before the due date it is only pending
	in.Today = "2026-10-19"
	if st := ccCheckContract(in); ccItem(st, "pt_proof").Status != "pending" || st.RAG != "green" {
		t.Fatalf("pending PT %+v", st)
	}
	// missing wage proof is critical: red and hold
	st = ccCheckContract(ccWithout(ccTestInput(), "wage_proof"))
	if st.RAG != "red" || !ccHas(st, "wage_proof", "critical") {
		t.Fatalf("missing wage proof %+v", st)
	}
	if r := ccRecommend(st, ccDefaultSettings()); r.Action != "hold" {
		t.Fatalf("hold %+v", r)
	}
	set := ccDefaultSettings()
	set.HoldOnRed = false
	if r := ccRecommend(st, set); r.Action != "release_with_conditions" {
		t.Fatalf("hold_on_red off %+v", r)
	}
	// a rejected document counts as not given
	in = ccTestInput()
	in.Today = "2026-10-21"
	in.Docs[3].Review, in.Docs[3].ReviewNote = "rejected", "wrong month"
	if st := ccCheckContract(in); ccItem(st, "pt_proof").Status != "rejected" || !strings.Contains(st.Issues[0].Message, "wrong month") {
		t.Fatalf("rejected %+v", st)
	}
	// thresholds and switches come from settings
	in = ccWithout(ccTestInput(), "pt_proof")
	in.Today = "2026-10-21"
	in.Settings.AmberMajor = 2
	if st := ccCheckContract(in); st.RAG != "green" {
		t.Fatalf("amber threshold from settings ignored %+v", st)
	}
	in = ccWithout(ccTestInput(), "pt_proof")
	in.Today = "2026-10-21"
	for i := range in.Settings.Checklist {
		if in.Settings.Checklist[i].Key == "pt_proof" {
			in.Settings.Checklist[i].Enabled = false
		}
	}
	if st := ccCheckContract(in); st.RAG != "green" || ccItem(st, "pt_proof").Status != "off" {
		t.Fatalf("item switched off %+v", st)
	}
	// minimum-wage findings from F's engine
	in = ccTestInput()
	in.MWFindings = 2
	if st := ccCheckContract(in); st.RAG != "red" || !ccHas(st, "minimum_wages", "critical") {
		t.Fatalf("minimum wages %+v", st)
	}
}

func TestCCExpiredLicence(t *testing.T) {
	in := ccTestInput()
	in.Docs[4].ValidTo = "2026-09-15"
	st := ccCheckContract(in)
	if st.RAG != "red" || !ccHas(st, "licence_validity", "critical") || ccItem(st, "clra_licence").Status != "invalid" || st.LicenceValidTo != "2026-09-15" {
		t.Fatalf("expired licence %+v", st)
	}
	in = ccTestInput()
	in.Docs[4].ValidTo = "2026-11-01" // inside the 30-day warning
	if st := ccCheckContract(in); st.RAG != "amber" || !ccHas(st, "licence_validity", "minor") {
		t.Fatalf("expiring licence %+v", st)
	}
}

func TestCCHeadcountAboveLimit(t *testing.T) {
	in := ccTestInput()
	in.Docs[4].Headcount = 1 // the licence's worker limit
	if st := ccCheckContract(in); st.RAG != "red" || !ccHas(st, "headcount", "critical") || st.HeadcountCap != 1 {
		t.Fatalf("headcount over the limit %+v", st)
	}
	// a declared headcount above the limit counts too
	in = ccTestInput()
	in.Docs = append(in.Docs, ccDoc("headcount", "2026-09", func(d *CCDocument) { d.Headcount = 5 }))
	if st := ccCheckContract(in); st.Deployed != 5 || !ccHas(st, "headcount", "critical") {
		t.Fatalf("declared headcount %+v", st)
	}
}

func TestCCChallanMismatch(t *testing.T) {
	in := ccTestInput()
	in.Docs[1].Amount = "6000.00"
	st := ccCheckContract(in)
	if !ccHas(st, "pf_reconcile", "major") || st.RAG != "amber" || !strings.Contains(st.Issues[0].Message, "7550.00") {
		t.Fatalf("PF mismatch %+v", st)
	}
	in.Docs[1].Amount = "7600.00" // within the ₹100 tolerance
	if st := ccCheckContract(in); ccHas(st, "pf_reconcile", "major") {
		t.Fatalf("tolerance %+v", st)
	}
	in = ccTestInput()
	in.Docs[2].Amount = "900.00"
	if st := ccCheckContract(in); !ccHas(st, "esi_reconcile", "major") {
		t.Fatalf("ESI mismatch %+v", st)
	}
	// without employer figures only the employees' share is checked
	in = ccTestInput()
	for k, m := range in.Months {
		m.Employer = nil
		in.Months[k] = m
	}
	in.Docs[1].Amount = "3000.00"
	if st := ccCheckContract(in); !ccHas(st, "pf_reconcile", "major") || !strings.Contains(st.Issues[0].Message, "employees' share") {
		t.Fatalf("employee share %+v", st)
	}
}

func TestCCWagesPaidLate(t *testing.T) {
	in := ccTestInput()
	in.Months["W2"] = workforce.MonthRecord{EmployeeCode: "W2", Period: "2026-09", PaymentDate: "2026-10-09", Deductions: in.Months["W2"].Deductions, Employer: in.Months["W2"].Employer}
	if st := ccCheckContract(in); st.RAG != "red" || st.PaidLate != 1 || !ccHas(st, "wages_paid", "critical") {
		t.Fatalf("late wages %+v", st)
	}
	in.Settings.WageDueDay = 10
	if st := ccCheckContract(in); st.PaidLate != 0 || st.RAG != "green" {
		t.Fatalf("wage due day from settings ignored %+v", st)
	}
}

// The settings live in K's registry with the practice defaults.
func TestCCSettingsInRegistry(t *testing.T) {
	for _, k := range []string{"cc.checklist_enabled", "cc.due_days", "cc.wage_due_day", "cc.challan_tolerance_inr", "cc.expiry_warn_days", "cc.rag_thresholds", "cc.hold_on_red"} {
		d := settingByKey[k]
		if d == nil || d.Area != ccSettingsArea || d.OrgCap != "cc.configure" {
			t.Fatalf("%s not registered: %+v", k, d)
		}
		if _, msg := settingValidate(*d, d.defaultJSON()); msg != "" {
			t.Fatalf("%s default does not validate: %s", k, msg)
		}
	}
	e := newEnv(t)
	got, want := e.srv.ccSettingsFor("org_x"), ccDefaultSettings()
	gj, _ := json.Marshal(got)
	wj, _ := json.Marshal(want)
	if string(gj) != string(wj) {
		t.Fatalf("defaults from the registry differ:\n%s\n%s", gj, wj)
	}
}

// ---------- API ----------

func (c *client) ccUpload(contractID string, fields map[string]string, name string, data []byte) resp {
	c.e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", name)
	fw.Write(data)
	for k, v := range fields {
		mw.WriteField(k, v)
	}
	mw.Close()
	return c.raw("POST", "/cc/contracts/"+contractID+"/documents", &buf, mw.FormDataContentType(), map[string]string{"X-CSRF-Token": c.csrf})
}

var ccPDF = []byte("%PDF-1.4\n1 0 obj<<>>endobj\ntrailer<<>>\n%%EOF\n")

type ccKit struct {
	e                 *testEnv
	adm, pe, cu       *client
	chakan, guindy    string
	contractorUserID  string
	contractorOrgID   string
	contractorUserTxt string
}

func ccSetup(t *testing.T) *ccKit {
	t.Helper()
	k := &ccKit{e: seeded(t)}
	k.adm = k.e.login(ContractorDemoPersonas[0].Email, DemoPassword)
	k.pe = k.e.login("pe.demo@records.example", DemoPassword)
	for _, x := range k.adm.do("GET", "/contracts?period=2026-09", nil).json(t)["items"].([]any) {
		m := x.(map[string]any)
		if m["location_name"] == "Chakan client site" {
			k.chakan = m["id"].(string)
		} else {
			k.guindy = m["id"].(string)
		}
	}
	r := k.adm.do("POST", "/cc/contracts/"+k.chakan+"/invite", map[string]any{"email": "sub.accounts@example.com", "name": "Synthetic sub-contractor accountant", "initial_password": "correct horse battery"})
	if r.Status != 201 {
		t.Fatalf("invite %d %s", r.Status, r.Body)
	}
	k.contractorUserID = r.json(t)["user_id"].(string)
	k.cu = k.e.login("sub.accounts@example.com", "correct horse battery")
	return k
}

func TestCCContractorUserLimitedToOwnEngagement(t *testing.T) {
	k := ccSetup(t)
	me := k.cu.do("GET", "/me", nil).json(t)
	if me["role"] != "contractor_user" {
		t.Fatalf("me %v", me)
	}
	list := k.cu.do("GET", "/cc/portal/contracts?period=2026-09", nil).json(t)["items"].([]any)
	if len(list) != 1 || list[0].(map[string]any)["contract_id"] != k.chakan {
		t.Fatalf("portal list %v", list)
	}
	up := k.cu.ccUpload(k.chakan, map[string]string{"period": "2026-09", "item_key": "wage_proof", "amount": "90000.00", "paid_on": "2026-10-06", "reference": "SYN-UTR-1"}, "wages.pdf", ccPDF)
	if up.Status != 201 {
		t.Fatalf("upload %d %s", up.Status, up.Body)
	}
	docID := up.json(t)["id"].(string)
	// the other engagement of the same tenant is not visible to the invited user
	if r := k.cu.ccUpload(k.guindy, map[string]string{"period": "2026-09", "item_key": "wage_proof", "amount": "1.00", "paid_on": "2026-10-06"}, "w.pdf", ccPDF); r.Status != 404 {
		t.Fatalf("other engagement upload %d", r.Status)
	}
	if r := k.cu.do("GET", "/cc/contracts/"+k.guindy+"?period=2026-09", nil); r.Status != 404 {
		t.Fatalf("other engagement read %d", r.Status)
	}
	if n := len(k.cu.do("GET", "/cc/dashboard?period=2026-09", nil).json(t)["contracts"].([]any)); n != 1 {
		t.Fatalf("invited user's dashboard %d", n)
	}
	// nothing outside the portal
	if r := k.cu.do("GET", "/contracts", nil); r.Status != 403 {
		t.Fatalf("contracts %d", r.Status)
	}
	if r := k.cu.do("GET", "/datasets", nil); r.Status != 403 {
		t.Fatalf("datasets %d", r.Status)
	}
	// safe upload path: active content and wrong type are refused
	if r := k.cu.ccUpload(k.chakan, map[string]string{"period": "2026-09", "item_key": "pf_challan", "amount": "1.00", "paid_on": "2026-10-10"}, "c.pdf", []byte("%PDF-1.4 /JavaScript (x)")); r.Status != 422 {
		t.Fatalf("active PDF %d", r.Status)
	}
	if r := k.cu.ccUpload(k.chakan, map[string]string{"period": "2026-09", "item_key": "pf_challan", "amount": "1.00", "paid_on": "2026-10-10"}, "c.exe", []byte("MZ")); r.Status != 422 {
		t.Fatalf("exe %d", r.Status)
	}
	if r := k.cu.ccUpload(k.chakan, map[string]string{"period": "2026-09", "item_key": "pf_challan"}, "c.pdf", ccPDF); r.Status != 400 {
		t.Fatalf("missing amount %d %s", r.Status, r.Body)
	}
	// another tenant cannot find the contract or the document
	other := k.e.client()
	if r := other.do("POST", "/auth/register", map[string]any{"name": "Other Contractor", "email": "other.cc@example.com", "password": "correct horse battery",
		"org_name": "Synthetic Other Contractor", "org_kind": "contractor"}); r.Status != 201 {
		t.Fatalf("register %d", r.Status)
	} else {
		other.csrf = r.json(t)["csrf"].(string)
	}
	if r := other.do("GET", "/cc/documents/"+docID+"/download", nil); r.Status != 404 {
		t.Fatalf("cross-tenant download %d", r.Status)
	}
	if r := other.ccUpload(k.chakan, map[string]string{"period": "2026-09", "item_key": "wage_proof", "amount": "1.00", "paid_on": "2026-10-06"}, "w.pdf", ccPDF); r.Status != 404 {
		t.Fatalf("cross-tenant upload %d", r.Status)
	}
	if n := len(other.do("GET", "/cc/dashboard?period=2026-09", nil).json(t)["contracts"].([]any)); n != 0 {
		t.Fatalf("cross-tenant dashboard %d", n)
	}
	// a company tenant has no contractor-compliance capability
	if r := k.e.login(DemoPersonas[0].Email, DemoPassword).do("GET", "/cc/dashboard", nil); r.Status != 403 {
		t.Fatalf("company admin %d", r.Status)
	}
	// re-inviting adds the second engagement
	if r := k.adm.do("POST", "/cc/contracts/"+k.guindy+"/invite", map[string]any{"email": "sub.accounts@example.com"}); r.Status != 200 {
		t.Fatalf("extend %d %s", r.Status, r.Body)
	}
	if n := len(k.cu.do("GET", "/cc/portal/contracts?period=2026-09", nil).json(t)["items"].([]any)); n != 2 {
		t.Fatalf("after extension %d", n)
	}
}

func TestCCPrincipalEmployerView(t *testing.T) {
	k := ccSetup(t)
	up := k.cu.ccUpload(k.chakan, map[string]string{"period": "2026-09", "item_key": "pt_proof", "amount": "200.00", "paid_on": "2026-10-10"}, "pt.pdf", ccPDF)
	if up.Status != 201 {
		t.Fatalf("upload %d %s", up.Status, up.Body)
	}
	docID := up.json(t)["id"].(string)

	dash := k.pe.do("GET", "/cc/dashboard?period=2026-09", nil).json(t)
	cs := dash["contracts"].([]any)
	if len(cs) != 1 || cs[0].(map[string]any)["location_name"] != "Chakan client site" || len(dash["sites"].([]any)) != 1 || len(dash["trend_periods"].([]any)) != 6 {
		t.Fatalf("principal employer dashboard %v", dash)
	}
	if dash["recommendations"].(map[string]any)[k.chakan] == "" {
		t.Fatalf("recommendation missing %v", dash["recommendations"])
	}
	if n := len(k.adm.do("GET", "/cc/dashboard?period=2026-09", nil).json(t)["contracts"].([]any)); n != 2 {
		t.Fatalf("contractor admin sees %d", n)
	}
	// drill-down: items, trend, advisory recommendation, documents
	dd := k.pe.do("GET", "/cc/contracts/"+k.chakan+"?period=2026-09", nil).json(t)
	rec := dd["recommendation"].(map[string]any)
	if !strings.Contains(rec["advisory"].(string), "Advisory only") || len(dd["trend"].([]any)) != 6 || len(dd["documents"].([]any)) != 1 {
		t.Fatalf("drill-down %v", dd)
	}
	if r := k.pe.do("GET", "/cc/contracts/"+k.guindy+"?period=2026-09", nil); r.Status != 404 {
		t.Fatalf("other site %d", r.Status)
	}
	// the principal employer reviews but does not upload
	if r := k.pe.ccUpload(k.chakan, map[string]string{"period": "2026-09", "item_key": "pt_proof", "amount": "1.00", "paid_on": "2026-10-10"}, "x.pdf", ccPDF); r.Status != 403 {
		t.Fatalf("pe upload %d", r.Status)
	}
	if r := k.pe.do("POST", "/cc/documents/"+docID+"/review", map[string]any{"decision": "reject"}); r.Status != 400 {
		t.Fatalf("reject without note %d", r.Status)
	}
	if r := k.pe.do("POST", "/cc/documents/"+docID+"/review", map[string]any{"decision": "reject", "note": "Synthetic: amount does not match the PT return"}); r.Status != 200 {
		t.Fatalf("reject %d %s", r.Status, r.Body)
	}
	if r := k.adm.do("POST", "/cc/documents/"+docID+"/review", map[string]any{"decision": "accept"}); r.Status != 403 {
		t.Fatalf("contractor reviewing its own document %d", r.Status)
	}
	st := k.pe.do("GET", "/cc/contracts/"+k.chakan+"?period=2026-09", nil).json(t)["status"].(map[string]any)
	found := false
	for _, x := range st["items"].([]any) {
		it := x.(map[string]any)
		if it["key"] == "pt_proof" && it["status"] == "rejected" {
			found = true
		}
	}
	if !found {
		t.Fatalf("rejection not reflected %v", st["items"])
	}
	dl := k.pe.do("GET", "/cc/documents/"+docID+"/download", nil)
	if dl.Status != 200 || !bytes.Equal(dl.Body, ccPDF) || dl.Header.Get("X-Content-SHA256") == "" {
		t.Fatalf("download %d", dl.Status)
	}
}

func TestCCReportRenders(t *testing.T) {
	k := ccSetup(t)
	x := k.pe.do("GET", "/cc/report.xlsx?period=2026-09", nil)
	if x.Status != 200 || !bytes.HasPrefix(x.Body, []byte("PK")) {
		t.Fatalf("xlsx %d", x.Status)
	}
	book, err := readXLSX(x.Body)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]int{}
	for n, rows := range book.Sheets {
		names[n] = len(rows) - 1 // less the header row
	}
	if names["Contracts"] != 1 || names["Sites"] != 1 || names["Reasons"] < 1 || names["Checklist"] < 2 {
		t.Fatalf("sheets %v", names)
	}
	r := k.pe.do("GET", "/cc/report.pdf?period=2026-09", nil)
	if r.Status != 200 && !(r.Status == 503 && strings.Contains(string(r.Body), "pdf_engine_unavailable")) {
		t.Fatalf("pdf %d %s", r.Status, r.Body)
	}
	if r.Status == 200 && !bytes.HasPrefix(r.Body, []byte("%PDF-")) {
		t.Fatal("not a PDF")
	}
	me := k.pe.do("GET", "/me", nil).json(t)
	a := &authCtx{Org: orgView{ID: me["org"].(map[string]any)["id"].(string), Name: "Synthetic Facility Services", Kind: "contractor"}, LocationIDs: []string{}}
	a.Role = roleTable["contractor_admin"]
	db, e := k.e.srv.ccBuildDashboard(a, "2026-09")
	if e != nil {
		t.Fatal(e.Msg)
	}
	doc, pages, fonts, err := ccReportHTML(db, k.e.srv.now())
	if err != nil || pages < 3 || len(fonts) == 0 {
		t.Fatalf("html %v pages %d", err, pages)
	}
	if err := render.CheckPrintableHTML(doc); err != nil {
		t.Fatalf("not printable: %v", err)
	}
	html := string(doc)
	for _, want := range []string{"Contractor compliance report", "ComplyMgmt.ai Records", "data:image/png;base64,", "Page 1 of ", "Advisory only", "Chakan client site", "verify with your adviser"} {
		if !strings.Contains(html, want) {
			t.Fatalf("report lacks %q", want)
		}
	}
	if strings.Count(html, `class="pg`) != pages {
		t.Fatalf("%d pages planned, %d drawn", pages, strings.Count(html, `class="pg`))
	}
}

// Missing items reach the contractor's team, the invited user and the
// principal employer through N's reminder run: in-app now, email and
// WhatsApp only in the outbox.
func TestCCChasersThroughAlerts(t *testing.T) {
	k := ccSetup(t)
	orgID := k.adm.do("GET", "/me", nil).json(t)["org"].(map[string]any)["id"].(string)
	set, _ := k.e.srv.alertsSettingsFor(orgID)
	if !set.Kinds["contractor_items"].Enabled {
		t.Fatal("contractor_items reminder kind not enabled by default")
	}
	items, _ := k.e.srv.buildCalendar(alertsCalendarInput{OrgID: orgID, From: "2026-10", To: "2026-10", Today: "2026-10-18", Settings: set})
	var mine []CalendarItem
	for _, it := range items {
		if it.Kind == "contractor_item" {
			mine = append(mine, it)
		}
	}
	if len(mine) == 0 {
		t.Fatal("no contractor items on the calendar")
	}
	if _, err := k.e.srv.runReminders(orgID, "test"); err != nil {
		t.Fatal(err)
	}
	st, _ := k.e.srv.alertsStore()
	got := map[string]bool{}
	st.read(func(x *alertsState) {
		for _, s := range x.Sent {
			if strings.HasPrefix(s.ItemID, "cc:") && s.Channel == "in_app" {
				got[s.UserID] = true
			}
		}
	})
	if !got[k.contractorUserID] || len(got) < 3 {
		t.Fatalf("in-app chasers to %v (invited user %s)", got, k.contractorUserID)
	}
	// the invited user is chased only for its own engagement
	for _, it := range mine {
		if strings.Contains(it.ID, k.guindy) && contains(it.Assignees, k.contractorUserID) {
			t.Fatalf("invited user chased for another engagement: %s", it.ID)
		}
	}
}
