// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"bytes"
	"fmt"
	"math/big"
	"mime/multipart"
	"strings"
	"testing"

	"interim-registers/workforce"
)

// ---------- ECR 2.0 and ESIC files (synthetic) ----------

const ccECRGood = "100000000001#~#SYNTHETIC WORKER ONE#~#20000#~#15000#~#15000#~#15000#~#1800#~#1250#~#550#~#0#~#0\n" +
	"100000000002#~#SYNTHETIC WORKER TWO#~#18000#~#15000#~#15000#~#15000#~#1800#~#1250#~#550#~#2#~#0\n"

func TestCCParseECR(t *testing.T) {
	f, errs := ccParseECR("ecr.txt", []byte(ccECRGood))
	if len(errs) > 0 || len(f.Members) != 2 || f.TotalEE != 360000 || f.TotalER != 360000 || f.Members[1].NCPDays != 2 || f.Format != ccFormatECR {
		t.Fatalf("good ECR %+v %v", f, errs)
	}
	bad := "10000000001#~#SHORT UAN#~#20000#~#15000#~#15000#~#15000#~#1800#~#1250#~#550#~#0#~#0\n" +
		"100000000002#~#NINE FIELDS#~#20000#~#15000#~#15000#~#15000#~#1800#~#1250#~#550\n" +
		"100000000003#~#DECIMALS#~#20000.50#~#15000#~#15000#~#15000#~#1800#~#1250#~#550#~#0#~#0\n" +
		"100000000003#~#DUPLICATE#~#20000#~#15000#~#15000#~#15000#~#1800#~#1250#~#550#~#0#~#0\n" +
		"100000000004#~##~#20000#~#25000#~#15000#~#15000#~#1800#~#1250#~#550#~#40#~#0\n"
	_, errs = ccParseECR("ecr.txt", []byte(bad))
	all := strings.Join(errs, "\n")
	for _, want := range []string{"line 1: UAN must be 12 digits", "line 2: expected 11 fields separated by #~#, found 9",
		"line 3: gross wages must be a whole number of rupees", "line 4: UAN XXXXXXXX0003 already given on line 3",
		"line 5: member name is required", "line 5: NCP days must be a whole number from 0 to 31", "line 5: EPF, EPS and EDLI wages must not exceed gross wages"} {
		if !strings.Contains(all, want) {
			t.Fatalf("missing %q in\n%s", want, all)
		}
	}
	if _, errs := ccParseECR("ecr.txt", []byte("%PDF-1.4\x00")); len(errs) != 1 || !strings.Contains(errs[0], "not plain text") {
		t.Fatalf("binary %v", errs)
	}
	if _, errs := ccParseECR("ecr.txt", []byte("\n\n")); len(errs) != 1 {
		t.Fatalf("empty %v", errs)
	}
}

const ccESICHead = "IP Number,IP Name,No of Days for which wages paid/payable during the month,Total Monthly Wages,Reason Code for Zero workings days,Last Working Day\n"

func TestCCParseESIC(t *testing.T) {
	ee, er := big.NewRat(75, 100), big.NewRat(325, 100)
	f, errs := ccParseESIC("mc.csv", []byte(ccESICHead+"2000000001,SYNTHETIC WORKER ONE,26,16000,,\n2000000002,SYNTHETIC WORKER TWO,0,0,1,2026-09-03\n"), ee, er, "2026-09-30")
	if len(errs) > 0 || len(f.Members) != 2 || f.Members[0].EE != 12000 || f.Members[0].ER != 52000 || f.Members[0].Days != 26 {
		t.Fatalf("good ESIC %+v %v", f, errs) // 16000 × 0.75% = 120; × 3.25% = 520
	}
	if f, _ := ccParseESIC("mc.csv", []byte(ccESICHead+"2000000001,ONE,26,15001,,\n"), ee, er, ""); f.Members[0].EE != 11300 {
		t.Fatalf("rounding up to the rupee: %d", f.Members[0].EE) // 112.5075 → 113
	}
	_, errs = ccParseESIC("mc.csv", []byte("IP Number,IP Name,Total Monthly Wages\n"), ee, er, "")
	if len(errs) != 1 || !strings.Contains(errs[0], `column "no of days for which wages paid/payable during the month" is missing`) {
		t.Fatalf("header %v", errs)
	}
	_, errs = ccParseESIC("mc.csv", []byte(ccESICHead+"20000001,A,26,1000,,\n2000000002,,40,abc,,\n2000000003,C,0,500,,\n2000000003,D,10,500,,\n"), ee, er, "")
	all := strings.Join(errs, "\n")
	for _, want := range []string{"row 2: IP Number must be 10 digits", "row 3: IP Name is required", "row 3: days paid must be a whole number from 0 to 31",
		"row 3: Total Monthly Wages must be an amount", "row 4: wages are given for zero days", "row 4: a reason code is required when days are zero",
		"row 5: IP Number XXXXXX0003 already given on row 4"} {
		if !strings.Contains(all, want) {
			t.Fatalf("missing %q in\n%s", want, all)
		}
	}
	if _, errs := ccParseESIC("mc.pdf", []byte("%PDF"), ee, er, ""); len(errs) != 1 || !strings.Contains(errs[0], ".xlsx or .csv") {
		t.Fatalf("pdf %v", errs)
	}
	book, _ := writeXLSX([]xlsxSheet{{Name: "Sheet1", Rows: [][]string{strings.Split(strings.TrimSpace(ccESICHead), ","), {"2000000001", "ONE", "26", "16000", "", ""}}}})
	if f, errs := ccParseESIC("mc.xlsx", book, ee, er, ""); len(errs) > 0 || len(f.Members) != 1 {
		t.Fatalf("xlsx %v", errs)
	}
}

func TestCCStatReconcilePerWorker(t *testing.T) {
	f, _ := ccParseECR("ecr.txt", []byte(ccECRGood))
	emps := map[string]workforce.Employee{"W1": {Code: "W1", UAN: "100000000001"}, "W2": {Code: "W2", UAN: "100000000002"}, "W3": {Code: "W3", UAN: "100000000009"}}
	rec := func(code, pf string) workforce.MonthRecord {
		return workforce.MonthRecord{EmployeeCode: code, Gross: "20000.00", Deductions: map[string]string{"pf": pf}, Employer: map[string]string{"pf_epf": "550.00", "eps": "1250.00"}}
	}
	if p := ccReconcileStat(f, "PF ECR", emps, map[string]workforce.MonthRecord{"W1": rec("W1", "1800.00"), "W2": rec("W2", "1800.00")}, 0); len(p) != 0 {
		t.Fatalf("matching ECR %v", p)
	}
	p := ccReconcileStat(f, "PF ECR", emps, map[string]workforce.MonthRecord{"W1": rec("W1", "1800.00"), "W2": rec("W2", "1700.00"), "W3": rec("W3", "1500.00")}, 0)
	all := strings.Join(p, "\n")
	if !strings.Contains(all, "W2 (XXXXXXXX0002) employee share ₹1800.00 in the ECR, ₹1700.00 deducted") || !strings.Contains(all, "W3 had PF deducted in the wage records but is not in the file") {
		t.Fatalf("per-worker differences %v", p)
	}
	// ESIC: wages and days per IP number
	g, _ := ccParseESIC("mc.csv", []byte(ccESICHead+"2000000001,ONE,26,16000,,\n"), nil, nil, "")
	esiEmps := map[string]workforce.Employee{"W1": {Code: "W1", ESINo: "2000000001"}}
	r := workforce.MonthRecord{EmployeeCode: "W1", Gross: "16500.00", DaysPayable: "25", Deductions: map[string]string{"esi": "124.00"}}
	p = ccReconcileStat(g, "ESI contribution file", esiEmps, map[string]workforce.MonthRecord{"W1": r}, 0)
	if all := strings.Join(p, "\n"); !strings.Contains(all, "wages ₹16000.00 in the ESIC file, ₹16500.00") || !strings.Contains(all, "26 day(s) in the ESIC file, 25") {
		t.Fatalf("ESIC differences %v", p)
	}
}

// ---------- API: challans read from the files ----------

func (c *client) ccUploadStat(contractID string, fields map[string]string, part, partName string, partData []byte) resp {
	c.e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "trrn-receipt.pdf")
	fw.Write(ccPDF)
	if part != "" {
		pw, _ := mw.CreateFormFile(part, partName)
		pw.Write(partData)
	}
	for k, v := range fields {
		mw.WriteField(k, v)
	}
	mw.Close()
	return c.raw("POST", "/cc/contracts/"+contractID+"/documents", &buf, mw.FormDataContentType(), map[string]string{"X-CSRF-Token": c.csrf})
}

// ccDemoECR writes an ECR for the contract's assigned workers from the
// synthetic wage records, giving every worker a UAN; delta changes the
// first worker's employee share.
func ccDemoECR(t *testing.T, k *ccKit, delta int64) []byte {
	t.Helper()
	orgID := k.adm.do("GET", "/me", nil).json(t)["org"].(map[string]any)["id"].(string)
	as, _ := k.e.srv.repo.ListAssignments(orgID)
	on := map[string]bool{}
	for _, a := range as {
		if a.ContractID == k.chakan && a.PeriodFrom <= "2026-09" && "2026-09" <= a.PeriodTo {
			on[a.EmployeeCode] = true
		}
	}
	dss, _ := k.e.srv.repo.ListDatasets(orgID)
	var b strings.Builder
	n := 0
	for _, ds := range dss {
		uan := map[string]string{}
		for i := range ds.Employees {
			if on[ds.Employees[i].Code] {
				ds.Employees[i].UAN = fmt.Sprintf("1009%08d", i+1)
				uan[ds.Employees[i].Code] = ds.Employees[i].UAN
			}
		}
		if err := k.e.srv.repo.PutDataset(ds); err != nil {
			t.Fatal(err)
		}
		for _, m := range ds.Months {
			if m.Period != "2026-09" || uan[m.EmployeeCode] == "" {
				continue
			}
			pf, _ := parseMoney(ccOr(m.Deductions["pf"], "0"))
			if n == 0 {
				pf += delta
			}
			n++
			fmt.Fprintf(&b, "%s#~#SYNTHETIC %s#~#20000#~#15000#~#15000#~#15000#~#%d#~#0#~#0#~#0#~#0\n", uan[m.EmployeeCode], m.EmployeeCode, pf/100)
		}
	}
	if n == 0 {
		t.Fatal("no synthetic workers for the ECR")
	}
	return []byte(b.String())
}

func TestCCChallanFromECRFile(t *testing.T) {
	k := ccSetup(t)
	f := map[string]string{"period": "2026-09", "item_key": "pf_challan", "paid_on": "2026-10-12", "amount": "1.00", "reference": "SYN-TRRN-1"}
	// the ECR is required; a typed amount is not accepted instead
	if r := k.cu.ccUploadStat(k.chakan, f, "", "", nil); r.Status != 422 || !strings.Contains(string(r.Body), "ECR 2.0") {
		t.Fatalf("no ECR %d %s", r.Status, r.Body)
	}
	if r := k.cu.ccUploadStat(k.chakan, f, "ecr", "ecr.txt", []byte("123#~#X\n")); r.Status != 422 || !strings.Contains(string(r.Body), "line 1: expected 11 fields") {
		t.Fatalf("malformed ECR %d %s", r.Status, r.Body)
	}
	up := k.cu.ccUploadStat(k.chakan, f, "ecr", "ecr.txt", ccDemoECR(t, k, 0))
	if up.Status != 201 {
		t.Fatalf("upload %d %s", up.Status, up.Body)
	}
	doc := up.json(t)
	if doc["amount"] == "1.00" || doc["statutory"].(map[string]any)["format"] != ccFormatECR {
		t.Fatalf("amount must come from the ECR %v", doc)
	}
	issues := func() string {
		st := k.pe.do("GET", "/cc/contracts/"+k.chakan+"?period=2026-09", nil).json(t)["status"].(map[string]any)
		var out []string
		for _, x := range st["issues"].([]any) {
			out = append(out, x.(map[string]any)["message"].(string))
		}
		return strings.Join(out, "\n")
	}
	if all := issues(); strings.Contains(all, "difference(s) between the PF file") {
		t.Fatalf("matching ECR reported differences:\n%s", all)
	}
	// one worker's share off by ₹500 is named per worker
	if r := k.cu.ccUploadStat(k.chakan, f, "ecr", "ecr.txt", ccDemoECR(t, k, 50000)); r.Status != 201 {
		t.Fatalf("second upload %d", r.Status)
	}
	if all := issues(); !strings.Contains(all, "1 difference(s) between the PF file and the wage records") || !strings.Contains(all, "employee share ₹") {
		t.Fatalf("per-worker mismatch not reported:\n%s", all)
	}
	// ESIC file: header problems are named
	e := map[string]string{"period": "2026-09", "item_key": "esi_challan", "paid_on": "2026-10-12"}
	if r := k.cu.ccUploadStat(k.chakan, e, "esic_file", "mc.csv", []byte("IP Number,IP Name\n")); r.Status != 422 || !strings.Contains(string(r.Body), "is missing") {
		t.Fatalf("ESIC header %d %s", r.Status, r.Body)
	}
}

// ---------- one principal-employer account across contractor tenants ----------

func TestCCPrincipalEmployerAcrossTenants(t *testing.T) {
	k := ccSetup(t)
	up := k.cu.ccUpload(k.chakan, map[string]string{"period": "2026-09", "item_key": "wage_proof", "amount": "90000.00", "paid_on": "2026-10-06"}, "w.pdf", ccPDF)
	docID := up.json(t)["id"].(string)
	pe := k.e.login(DemoPersonas[0].Email, DemoPassword) // the demo company acts as the principal employer
	if r := pe.do("GET", "/cc/pe/dashboard?period=2026-09", nil).json(t); len(r["contracts"].([]any)) != 0 {
		t.Fatalf("nothing before consent %v", r)
	}
	code := pe.do("POST", "/cc/pe/link-codes", nil).json(t)["code"].(string)
	// a contractor's preparer cannot consent; the administrator can, for the contracts it chooses
	prep := k.e.login(ContractorDemoPersonas[1].Email, DemoPassword)
	if r := prep.do("POST", "/cc/links", map[string]any{"code": code, "contract_ids": []string{k.chakan}}); r.Status != 403 {
		t.Fatalf("preparer consent %d", r.Status)
	}
	r := k.adm.do("POST", "/cc/links", map[string]any{"code": code, "contract_ids": []string{k.chakan}})
	if r.Status != 201 {
		t.Fatalf("consent %d %s", r.Status, r.Body)
	}
	link := r.json(t)["id"].(string)
	if r := k.adm.do("POST", "/cc/links", map[string]any{"code": code, "contract_ids": []string{k.guindy}}); r.Status != 400 {
		t.Fatalf("code reused %d", r.Status)
	}
	// a second contractor tenant links the same principal employer
	other := k.e.client()
	if r := other.do("POST", "/auth/register", map[string]any{"name": "Other Contractor", "email": "other.pe@example.com", "password": "correct horse battery",
		"org_name": "Synthetic Second Contractor", "org_kind": "contractor"}); r.Status != 201 {
		t.Fatalf("register %d", r.Status)
	} else {
		other.csrf = r.json(t)["csrf"].(string)
	}
	code2 := pe.do("POST", "/cc/pe/link-codes", nil).json(t)["code"].(string)
	if r := other.do("POST", "/cc/links", map[string]any{"code": code2, "contract_ids": []string{k.chakan}}); r.Status != 400 {
		t.Fatalf("another tenant's contract %d", r.Status)
	}

	d := pe.do("GET", "/cc/pe/dashboard?period=2026-09", nil).json(t)
	cs := d["contracts"].([]any)
	if len(cs) != 1 || cs[0].(map[string]any)["contract_id"] != k.chakan || len(d["contractors"].([]any)) != 1 ||
		d["contractors"].([]any)[0].(map[string]any)["name"] != "Synthetic Facility Services" {
		t.Fatalf("PE dashboard %v", d)
	}
	dd := pe.do("GET", "/cc/pe/links/"+link+"/contracts/"+k.chakan+"?period=2026-09", nil)
	if dd.Status != 200 || len(dd.json(t)["documents"].([]any)) != 1 {
		t.Fatalf("drill-down %d %s", dd.Status, dd.Body)
	}
	if r := pe.do("GET", "/cc/pe/links/"+link+"/contracts/"+k.guindy+"?period=2026-09", nil); r.Status != 404 {
		t.Fatalf("unshared contract %d", r.Status)
	}
	if r := pe.do("GET", "/cc/pe/documents/"+docID+"/download", nil); r.Status != 200 || !bytes.Equal(r.Body, ccPDF) {
		t.Fatalf("download %d", r.Status)
	}
	if r := pe.do("POST", "/cc/pe/documents/"+docID+"/review", map[string]any{"decision": "accept"}); r.Status != 200 {
		t.Fatalf("review %d %s", r.Status, r.Body)
	}
	if x := pe.do("GET", "/cc/pe/report.xlsx?period=2026-09", nil); x.Status != 200 || !bytes.HasPrefix(x.Body, []byte("PK")) {
		t.Fatalf("report %d", x.Status)
	}
	// a different company sees nothing
	stranger := k.e.client().mustRegister("stranger.pe@example.com")
	if r := stranger.do("GET", "/cc/pe/documents/"+docID+"/download", nil); r.Status != 404 {
		t.Fatalf("stranger download %d", r.Status)
	}
	if n := len(stranger.do("GET", "/cc/pe/dashboard?period=2026-09", nil).json(t)["contracts"].([]any)); n != 0 {
		t.Fatalf("stranger sees %d", n)
	}
	// the contractor revokes: access ends at once, in both audit logs
	if r := k.adm.do("DELETE", "/cc/links/"+link, nil); r.Status != 200 {
		t.Fatalf("revoke %d %s", r.Status, r.Body)
	}
	if n := len(pe.do("GET", "/cc/pe/dashboard?period=2026-09", nil).json(t)["contracts"].([]any)); n != 0 {
		t.Fatalf("after revoke %d", n)
	}
	if r := pe.do("GET", "/cc/pe/documents/"+docID+"/download", nil); r.Status != 404 {
		t.Fatalf("download after revoke %d", r.Status)
	}
	for _, c := range []*client{pe, k.adm} {
		acts := map[string]bool{}
		for _, it := range auditItems(t, c.do("GET", "/audit?limit=200", nil)) {
			acts[fmt.Sprint(it["action"])] = true
		}
		if !acts["cc.link.consent"] || !acts["cc.link.revoke"] {
			t.Fatalf("audit lacks link entries: %v", acts)
		}
	}
	links := pe.do("GET", "/cc/pe/links", nil).json(t)["items"].([]any)
	if len(links) != 1 || links[0].(map[string]any)["revoked_at"] == nil {
		t.Fatalf("links %v", links)
	}
}

// ---------- bulk documents through U's framework ----------

func TestCCBulkDocuments(t *testing.T) {
	k := ccSetup(t)
	head := bulkTemplate(t, k.adm, "contractor_documents")
	wo := ""
	for _, x := range k.adm.do("GET", "/contracts?period=2026-09", nil).json(t)["items"].([]any) {
		if m := x.(map[string]any); m["id"] == k.chakan {
			wo = m["work_order"].(string)
		}
	}
	rows := []map[string]string{
		{"Work Order": wo, "Period": "2026-09", "Item": "insurance_policy", "Valid From": "2026-04-01", "Valid To": "2027-03-31", "Reference": "SYN-EC-1"},
		{"Work Order": wo, "Period": "2026-09", "Item": "pt_proof", "Amount": "400.00", "Payment Date": "2026-10-15"},
		{"Work Order": wo, "Period": "2026-09", "Item": "pf_challan", "Amount": "7550.00", "Payment Date": "2026-10-12"},
		{"Work Order": "NO-SUCH-WO", "Period": "2026-09", "Item": "pt_proof", "Amount": "1.00", "Payment Date": "2026-10-15"},
		{"Work Order": wo, "Period": "2026-09", "Item": "clra_licence", "Valid To": "bad"},
	}
	m := k.adm.bulkRun("contractor_documents", bulkBook(t, "Documents", head, rows))
	if bulkCount(m, "error") != 3 || bulkCount(m, "add") != 2 {
		t.Fatalf("preview %v", m["counts"])
	}
	// a file with errors saves nothing: load only the good rows
	m = k.adm.bulkRun("contractor_documents", bulkBook(t, "Documents", head, rows[:2]))
	if m = k.adm.bulkCommit("contractor_documents", m["id"].(string)); m["status"] != "done" {
		t.Fatalf("commit %v", m)
	}
	st := k.pe.do("GET", "/cc/contracts/"+k.chakan+"?period=2026-09", nil).json(t)["status"].(map[string]any)
	found := false
	for _, x := range st["items"].([]any) {
		it := x.(map[string]any)
		if it["key"] == "insurance_policy" && it["status"] == "ok" && strings.Contains(fmt.Sprint(it["detail"]), "proof file is still to be uploaded") {
			found = true
		}
	}
	if !found {
		t.Fatalf("bulk details not on the checklist %v", st["items"])
	}
	// the same file again changes nothing
	if m := k.adm.bulkRun("contractor_documents", bulkBook(t, "Documents", head, rows[:2])); bulkCount(m, "unchanged") != 2 {
		t.Fatalf("re-upload %v", m["counts"])
	}
	// the principal employer cannot bulk-load
	if r := k.pe.bulkUpload("contractor_documents", "d.xlsx", bulkBook(t, "Documents", head, rows[:1]), nil); r.Status != 403 {
		t.Fatalf("pe bulk %d", r.Status)
	}
}
