// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
package platform

import (
	"strings"
	"testing"
)

func TestRecordsDictEntriesAreValid(t *testing.T) {
	d := recordsDict
	if d.doc.Provenance != "records_research_unverified" || d.doc.Version == "" {
		t.Fatalf("provenance %q version %q", d.doc.Provenance, d.doc.Version)
	}
	if n := len(d.entries); n < 3000 {
		t.Fatalf("only %d entries", n)
	}
	kinds := map[string]bool{"earning": true, "deduction": true, "attendance": true, "identity": true, "other": true}
	for _, c := range d.doc.Concepts {
		if _, ok := targetIndex[c.Target]; !ok {
			t.Errorf("concept %s: unknown target %q", c.ID, c.Target)
		}
		for _, x := range c.Candidates {
			if _, ok := targetIndex[x]; !ok {
				t.Errorf("concept %s: unknown candidate %q", c.ID, x)
			}
		}
		if c.Ambiguous != (len(c.Candidates) > 0) {
			t.Errorf("concept %s: ambiguous=%v with candidates %v", c.ID, c.Ambiguous, c.Candidates)
		}
		if c.Hint != "" && !strings.Contains(c.Hint, "hint") {
			t.Errorf("concept %s: a treatment hint must say it is a hint: %q", c.ID, c.Hint)
		}
	}
	for _, e := range d.entries {
		if _, ok := targetIndex[e.Target]; !ok {
			t.Errorf("%q: unknown target %q", e.Display, e.Target)
		}
		if got := mapLabel(e.Display); got != e.Label {
			t.Errorf("%q: label %q, mapLabel gives %q", e.Display, e.Label, got)
		}
		if !kinds[e.Kind] {
			t.Errorf("%q: kind %q", e.Display, e.Kind)
		}
		if _, ok := recordsConfRank[e.Confidence]; !ok {
			t.Errorf("%q: confidence %q", e.Display, e.Confidence)
		}
		if e.Basis == "" || e.Lang == "" || e.Script == "" {
			t.Errorf("%q: basis, language and script are required", e.Display)
		}
		if !e.Ambiguous {
			if strings.HasPrefix(e.Target, "earn_") && e.Kind != "earning" || strings.HasPrefix(e.Target, "deduct_") && e.Kind != "deduction" {
				t.Errorf("%q: kind %s does not fit target %s", e.Display, e.Kind, e.Target)
			}
		}
	}
}

// One normalised label never maps to two targets unless the entry is
// ambiguous; a fuzzy key whose entries disagree must come back ambiguous.
func TestRecordsDictNoSilentDoubleMapping(t *testing.T) {
	d := recordsDict
	seen := map[string]string{}
	for _, e := range d.entries {
		if prev, ok := seen[e.Label]; ok {
			t.Fatalf("label %q listed twice (%s, %s)", e.Label, prev, e.Target)
		}
		seen[e.Label] = e.Target
	}
	for k, idx := range d.byFuzzy {
		targets := map[string]bool{}
		for _, i := range idx {
			targets[d.entries[i].Target] = true
		}
		if len(targets) < 2 {
			continue
		}
		// pick a header that only reaches this key through the fuzzy path
		probe := "zz " + k
		if m, ok := d.lookup(probe); ok {
			t.Fatalf("probe %q unexpectedly matched %v", probe, m)
		}
		m, ok := d.lookup(strings.Join(reverseWords(k), " "))
		if !ok {
			t.Fatalf("fuzzy key %q not found by its reordered form", k)
		}
		if _, exact := d.byLabel[strings.Join(reverseWords(k), " ")]; !exact && !m.Ambiguous {
			t.Fatalf("fuzzy key %q reaches targets %v but was not ambiguous", k, targets)
		}
	}
}

func reverseWords(s string) []string {
	w := strings.Fields(s)
	for i, j := 0, len(w)-1; i < j; i, j = i+1, j-1 {
		w[i], w[j] = w[j], w[i]
	}
	return w
}

// Realistic headers: mixed case, punctuation, short forms, misspellings,
// Hindi and regional transliterations and scripts.
func TestRecordsDictHeaderSamples(t *testing.T) {
	cases := []struct {
		header, target string
		ambiguous      bool
	}{
		{"H.R.A.", "earn_hra", false},
		{"Hse Rent Alw", "earn_hra", false},
		{"HR ALLOW", "earn_hra", false},
		{"Makan Kiraya Bhatta", "earn_hra", false},
		{"मकान किराया भत्ता", "earn_hra", false},
		{"Gharbhade Bhatta", "earn_hra", false},
		{"Mahangai Bhatta", "earn_da", false},
		{"MEHNGAI BHATTA", "earn_da", false},
		{"Tutti Bhatya", "earn_da", false},
		{"அகவிலைப்படி", "earn_da", false},
		{"V.D.A.", "earn_da", false},
		{"Var. DA", "earn_da", false},
		{"Mool Vetan", "earn_basic", false},
		{"मूल वेतन", "earn_basic", false},
		{"Basic Salery", "earn_basic", false},
		{"Basic (Earned)", "earn_basic", false},
		{"Conveyence Allowance", "earn_conveyance", false},
		{"Conv. Allow", "earn_conveyance", false},
		{"C.C.A.", "earn_other_allowance", false},
		{"Nagar Pratikar Bhatta", "earn_other_allowance", false},
		{"Spl. Allowance", "earn_special", false},
		{"Special", "earn_special", true},
		{"Allowance", "earn_other_allowance", true},
		{"Bhatta", "earn_other_allowance", true},
		{"Children Edu. Allowance", "earn_other_allowance", false},
		{"L.T.A.", "earn_other_allowance", false},
		{"Leave Encashment Amt", "earn_leave_encashment", false},
		{"Avkash Nakdikaran", "earn_leave_encashment", false},
		{"OT @ Double Rate", "earn_ot_wages", false},
		{"Samayopari Bhatta", "earn_ot_wages", false},
		{"OT", "earn_ot_wages", true},
		{"Attendance Bonus", "earn_incentive", false},
		{"Hajri Bonus", "earn_incentive", false},
		{"Ex-Gratia", "earn_bonus", false},
		{"Puja Bonus", "earn_bonus", false},
		{"Subsistance Allowance", "earn_subsistence_allowance", false},
		{"Washing Alw.", "earn_washing_allowance", false},
		{"EPF (Employee)", "deduct_pf", false},
		{"PF EE Share", "deduct_pf", false},
		{"ER PF", "deduct_pf", true},
		// live-regression PG-L04: never the statutory share, never a department,
		// never an allowance for amounts that are not wages
		{"VPF", "deduct_other", true},
		{"Voluntary PF", "deduct_other", true},
		{"VPF Deduction", "deduct_other", true},
		{"Cost Centre", "department", true},
		{"Cost Center Code", "department", true},
		{"Gratuity", "earn_other_allowance", true},
		{"Gratuity Paid", "earn_other_allowance", true},
		{"Hold Salary", "deduct_other", true},
		{"Salary on Hold", "deduct_other", true},
		{"Notice Period Payment", "earn_other_allowance", true},
		{"Telephone Reimbursement", "earn_other_allowance", true},
		{"Medical Reimbursement", "earn_other_allowance", true},
		{"Fuel Reimb.", "earn_other_allowance", true},
		{"Reimbursement Amt", "earn_other_allowance", true},
		{"ELWF", "deduct_lwf", false},
		{"Department", "department", false},
		{"E.S.I.C.", "deduct_esi", false},
		{"ESI @ 0.75%", "deduct_esi", false},
		{"Prof. Tax", "deduct_pt", false},
		{"Maharashtra PT", "deduct_pt", false},
		{"PT - KA", "deduct_pt", false},
		{"Vyavsay Kar", "deduct_pt", false},
		{"MLWF", "deduct_lwf", false},
		{"Karnataka LWF", "deduct_lwf", false},
		{"T.D.S.", "deduct_tds", false},
		{"Aaykar", "deduct_tds", false},
		{"Tax", "deduct_tds", true},
		{"Salary Adv.", "deduct_advance", false},
		{"Agrim Katauti", "deduct_advance", false},
		{"Kharchi", "deduct_advance", true},
		{"Loan EMI", "deduct_other", true},
		{"Loan", "deduct_other", true},
		{"Staff Loan Ded.", "deduct_other", true},
		{"Transport Recovery", "deduct_other", true},
		{"Bus Deduction", "deduct_other", true},
		{"NETGROSSTOTAL", "gross", false},
		{"GrossTotal", "gross", false},
		{"TOTALDEDUCTION", "total_deductions", false},
		{"NETPAY", "net_paid", false},
		{"LOP/LWP", "leave_other", true},
		{"LOP / LWP Days", "leave_other", true},
		{"State", "home_state", true},
		{"Work State", "home_state", true},
		{"Pay Days", "days_payable", false},
		{"Total Paid Days", "days_payable", false},
		{"Canteen Ded.", "deduct_canteen", false},
		{"Jurmana", "deduct_fines", false},
		{"Damage/Loss", "deduct_damage", false},
		{"Co-op Society", "deduct_society", false},
		{"Patsanstha", "deduct_society", false},
		{"Union Subscription", "deduct_other", false},
		{"G.M.C.", "deduct_insurance", false},
		{"LIC Premium", "deduct_insurance", false},
		{"Kul Katauti", "total_deductions", false},
		{"Shudh Vetan", "net_paid", false},
		{"Net Pay (A-B)", "net_paid", false},
		{"Hajri", "days_worked", false},
		{"No. of Days Worked", "days_worked", false},
		{"Present Days", "days_worked", true},
		{"LOP Days", "leave_other", true},
		{"W/O", "weekly_offs", true},
		{"Weekly Offs", "weekly_offs", false},
		{"NFH", "holidays", false},
		{"OT Hrs.", "ot_hours", false},
		{"E.L.", "leave_el", false},
		{"Arjit Avkash", "leave_el", false},
		{"CL Taken", "leave_cl", false},
		{"ML", "leave_ml", true},
		{"EL Cl Bal", "leave_closing", false},
		{"Day 07", "d7", false},
		{"31", "d31", false},
		{"Token No.", "employee_code", false},
		{"Karmchari Kramank", "employee_code", false},
		{"Name of the Workman", "name", false},
		{"Pita/Pati Ka Naam", "father_or_spouse", false},
		{"U.A.N. No", "uan", false},
		{"ESIC IP No.", "esi_no", false},
		{"PAN (Masked)", "pan", false},
		{"Aadhar No.", "aadhaar_masked", false},
		{"Bank A/c No.", "bank_account_masked", false},
		{"IFSC Code", "bank_ifsc", false},
		{"D.O.J.", "doj", false},
		{"Janm Tithi", "dob", false},
		{"LWD", "dol", false},
		{"Thekedar", "contractor", false},
		{"Padnaam", "designation", false},
		{"Kushal/Akushal", "skill_category", false},
		{"Category", "skill_category", true},
		{"CTC", "rate_of_wages", true},
		{"Daily Rate of Wages/Piece Rate", "rate_of_wages", false},
		{"UTR No.", "payment_ref", false},
		{"Bhugtan Tithi", "payment_date", false},
		{"Vetan Maah", "period", false},
		// deterministic fallback: word order, allowance/amount forms
		{"Allowance House Rent Amt", "earn_hra", false},
		{"Rent House Allw (Rs.)", "earn_hra", false},
		{"Deduction Canteen Amount", "deduct_canteen", false},
	}
	if len(cases) < 50 {
		t.Fatalf("want at least 50 samples, have %d", len(cases))
	}
	for _, c := range cases {
		m, ok := recordsDict.lookup(mapLabel(c.header))
		if !ok {
			t.Errorf("%q: no match", c.header)
			continue
		}
		got := m.Entry.Target
		if m.Ambiguous {
			got = m.Candidates[0]
		}
		if got != c.target || m.Ambiguous != c.ambiguous {
			t.Errorf("%q: got %s ambiguous=%v (%s), want %s ambiguous=%v", c.header, got, m.Ambiguous, m.Entry.Concept, c.target, c.ambiguous)
		}
	}
	for _, h := range []string{"Remarks (client)", "Owner", "Amount", "Rs", "xyzzy"} {
		if m, ok := recordsDict.lookup(mapLabel(h)); ok {
			t.Errorf("%q should not match, got %v", h, m.Entry)
		}
	}
}

// Precedence: template > org synonym > canonical > owner dictionary >
// records dictionary > curated > none, through the real upload endpoint.
func TestRecordsDictProposalPrecedence(t *testing.T) {
	k := newReviewKit(t)
	csv := "Emp No,HRA,Mahangai Bhatta,OT Wages,Special,Hajri,Spl. Allow,Vyavsay Kar,Nonsense Column\n" +
		"E1,1000.00,500.00,0.00,10.00,26,10.00,200.00,x\n"
	up := bExpect(t, k.prep.mapUpload("rd.csv", []byte(csv), nil), 201, "")
	c := bCols(t, up)
	check := func(h, target, source, status string) {
		t.Helper()
		x := c[h]
		if x["target"] != target || x["source"] != source || x["status"] != status {
			t.Fatalf("%s: %v", h, x)
		}
	}
	check("Emp No", "employee_code", "dictionary", "proposed")
	check("HRA", "earn_hra", "canonical", "proposed")
	check("Mahangai Bhatta", "earn_da", "records_dictionary", "proposed")
	check("OT Wages", "earn_ot_wages", "suggestion", "proposed")
	check("Special", "", "records_dictionary", "ambiguous")
	check("Hajri", "days_worked", "records_dictionary", "proposed")
	check("Spl. Allow", "earn_special", "records_dictionary", "proposed")
	check("Vyavsay Kar", "deduct_pt", "records_dictionary", "proposed")
	check("Nonsense Column", "", "none", "unresolved")
	if r := c["Mahangai Bhatta"]["rationale"].(string); !strings.Contains(r, "Records header dictionary") || !strings.Contains(r, "unverified") {
		t.Fatalf("rationale %q", r)
	}
	if cands := c["Special"]["candidates"].([]any); len(cands) < 2 || cands[0] != "earn_special" {
		t.Fatalf("special candidates %v", cands)
	}
	if !strings.Contains(c["Special"]["rationale"].(string), "ambiguous — choose") {
		t.Fatalf("special rationale %v", c["Special"]["rationale"])
	}
	prec := up["precedence"].([]any)
	if len(prec) != 6 || prec[3] != "dictionary" || prec[4] != "records_dictionary" || prec[5] != "suggestion" {
		t.Fatalf("precedence %v", prec)
	}
	id := up["id"].(string)
	// an org synonym outranks the records dictionary
	bExpect(t, k.prep.do("POST", "/mapping/synonyms", map[string]any{"label": "Mahangai Bhatta", "target": "earn_other_allowance"}), 201, "")
	c = bCols(t, bExpect(t, k.prep.do("GET", "/mapping/uploads/"+id, nil), 200, ""))
	check("Mahangai Bhatta", "earn_other_allowance", "synonym", "proposed")
	// a saved template outranks everything
	tpl := bExpect(t, k.prep.do("POST", "/mapping/templates", map[string]any{"name": "RD precedence", "mappings": map[string]string{"Hajri": "days_payable"}}), 201, "")
	c = bCols(t, bExpect(t, k.prep.do("GET", "/mapping/uploads/"+id+"?template_id="+tpl["id"].(string), nil), 200, ""))
	check("Hajri", "days_payable", "template", "proposed")
}

func TestRecordsDictReferenceView(t *testing.T) {
	k := newReviewKit(t)
	all := bExpect(t, k.audit.do("GET", "/mapping/records-dictionary?limit=5", nil), 200, "")
	if all["provenance"] != "records_research_unverified" || all["total"].(float64) < 3000 || len(all["entries"].([]any)) != 5 {
		t.Fatalf("view %v %v", all["provenance"], all["total"])
	}
	hi := bExpect(t, k.audit.do("GET", "/mapping/records-dictionary?lang=hi&kind=deduction&q=karmchari%20bhavishya", nil), 200, "")
	es := hi["entries"].([]any)
	if hi["matched"].(float64) == 0 || len(es) == 0 {
		t.Fatalf("filtered %v", hi)
	}
	for _, x := range es {
		e := x.(map[string]any)
		if e["lang"] != "hi" || e["kind"] != "deduction" || e["target"] != "deduct_pf" || e["basis"] == "" {
			t.Fatalf("entry %v", e)
		}
	}
	amb := bExpect(t, k.audit.do("GET", "/mapping/records-dictionary?ambiguous=1&limit=500", nil), 200, "")
	for _, x := range amb["entries"].([]any) {
		if e := x.(map[string]any); e["ambiguous"] != true || len(e["candidates"].([]any)) == 0 {
			t.Fatalf("ambiguous entry %v", e)
		}
	}
	bExpect(t, k.audit.do("GET", "/mapping/records-dictionary?limit=0", nil), 400, "invalid_limit")
	bExpect(t, k.audit.do("GET", "/mapping/records-dictionary?offset=-1", nil), 400, "invalid_offset")
}

// Live regression PG-L04: two headers for one field. The header that names the
// field most directly is proposed; the other asks instead of both becoming a
// conflict. Unrelated collisions still go to the user.
func TestRecordsDictCollisionPrefersTheDirectHeader(t *testing.T) {
	k := newReviewKit(t)
	csv := "Emp No,Location,Site,Pay Days,Total Paid Days\n" +
		"E1,Bengaluru HQ office,Plant 2,30,30\n"
	c := bCols(t, bExpect(t, k.prep.mapUpload("collide.csv", []byte(csv), nil), 201, ""))
	check := func(h, target, status string) {
		t.Helper()
		if x := c[h]; x["target"] != target || x["status"] != status {
			t.Fatalf("%s: %v", h, x)
		}
	}
	check("Location", "location_name", "proposed")
	check("Site", "", "ambiguous")
	check("Total Paid Days", "days_payable", "proposed")
	check("Pay Days", "", "ambiguous")
	if r := c["Site"]["rationale"].(string); !strings.Contains(r, "“Location” is proposed for location_name") {
		t.Fatalf("site rationale %q", r)
	}
	if cands := c["Site"]["candidates"].([]any); len(cands) != 1 || cands[0] != "location_name" {
		t.Fatalf("site candidates %v", cands)
	}
	// two equally direct headers from the same source stay a conflict for
	// the user; a strictly stronger source wins
	props := []mapProposal{{Header: "Father Name", Source: "suggestion"}, {Header: "Guardian Name", Source: "suggestion"}, {Header: "Fathers Name", Source: "canonical"}}
	if k := conflictKeeper("father_or_spouse", props, []int{0, 1}); k != -1 {
		t.Fatalf("tie resolved to %d", k)
	}
	if k := conflictKeeper("father_or_spouse", props, []int{0, 1, 2}); k != 2 {
		t.Fatalf("stronger source not kept: %d", k)
	}
}
