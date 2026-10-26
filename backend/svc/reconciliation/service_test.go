// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package reconciliation

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"

	"interim-registers/compliance"
	"interim-registers/svc/contract"
	"interim-registers/svc/svctest"
	"interim-registers/workforce"
)

var eng = compliance.MustNew()

func TestSpecMatchesRoutes(t *testing.T) {
	sp, err := contract.Parse(Spec())
	if err != nil {
		t.Fatal(err)
	}
	if probs := contract.CheckRoutes(sp, New(eng)); len(probs) > 0 {
		t.Fatalf("spec and service differ: %v", probs)
	}
}

func fixtureRequest() Request {
	var att Attendance
	for code, d := range svctest.AttendanceDays() {
		att.Rows = append(att.Rows, AttendanceRow{EmployeeCode: code, DaysPresent: d, Category: "skilled"})
	}
	var pt Statement
	for code, a := range svctest.PTStatement() {
		pt.Rows = append(pt.Rows, StatementRow{EmployeeCode: code, Amount: a})
	}
	return Request{Period: svctest.Period, WageRegister: svctest.Dataset(), Locations: []workforce.Location{svctest.Location()},
		Attendance: &att, PT: &pt,
		ECR:  &File{FileName: "ecr.txt", ContentBase64: base64.StdEncoding.EncodeToString(svctest.ECR())},
		ESIC: &File{FileName: "esic.csv", ContentBase64: base64.StdEncoding.EncodeToString(svctest.ESICCSV())}}
}

func find(c Comparison, kind, emp, field string) bool {
	for _, d := range c.Differences {
		if d.Kind == kind && (emp == "" || d.Employee == emp) && (field == "" || d.Field == field) {
			return true
		}
	}
	return false
}

func TestReconcilePlantedDifferences(t *testing.T) {
	out, e := Run(context.Background(), eng, "premium", fixtureRequest())
	if e != nil {
		t.Fatal(e)
	}
	if len(out.Problems) > 0 {
		t.Fatalf("file problems: %v", out.Problems)
	}
	by := map[string]Comparison{}
	for _, c := range out.Comparisons {
		by[c.Pair] = c
	}
	ecr, esic, att, pt := by["wage_register~ecr"], by["wage_register~esic"], by["attendance~wage_register"], by["wage_register~pt"]
	checks := []struct {
		name string
		ok   bool
	}{
		{"E004 left out of the ECR", find(ecr, "left_out", "E004", "")},
		{"E005 left out of the ECR", find(ecr, "left_out", "E005", "")},
		{"ghost UAN in the ECR", find(ecr, "extra", "", "")},
		{"E003 EE share mismatch", find(ecr, "mismatch", "E003", "employee_share")},
		{"E002 ESIC wages mismatch", find(esic, "mismatch", "E002", "wages")},
		{"E001 left out of the ESIC file", find(esic, "left_out", "E001", "")},
		{"E005 paid but not on the attendance", find(att, "extra", "E005", "")},
		{"E002 category differs", find(att, "mismatch", "E002", "category")},
		{"E002 PT statement differs", find(pt, "mismatch", "E002", "pt")},
	}
	for _, c := range checks {
		if !c.ok {
			t.Errorf("%s: not reported", c.name)
		}
	}
	if find(ecr, "mismatch", "E001", "") || find(ecr, "mismatch", "E002", "employee_share") {
		t.Errorf("a matching ECR line was reported: %+v", ecr.Differences)
	}
	if ecr.Matched != 3 || out.Headcount.WageRegister != 5 || out.Headcount.ECR == nil || *out.Headcount.ECR != 4 || out.Headcount.Consistent {
		t.Errorf("counts: ecr matched %d, headcount %+v", ecr.Matched, out.Headcount)
	}
	if out.Totals.LeftOut == 0 || out.Totals.Extra == 0 || out.Totals.Mismatches == 0 || !strings.Contains(out.Remarks, "left out") {
		t.Errorf("totals %+v remarks %q", out.Totals, out.Remarks)
	}
	// within tolerance: a ₹1,000 tolerance absorbs the ₹60 PF and ₹50 PT differences
	req := fixtureRequest()
	tol := int64(100000)
	req.TolerancePaise = &tol
	out2, _ := Run(context.Background(), eng, "premium", req)
	for _, c := range out2.Comparisons {
		if find(c, "mismatch", "E003", "employee_share") || find(c, "mismatch", "E002", "pt") {
			t.Errorf("a difference within tolerance was reported in %s", c.Pair)
		}
	}
}

func TestReconcileRuleFindingsAndBadFiles(t *testing.T) {
	req := fixtureRequest()
	req.IncludeRuleFindings = true
	req.ECR = &File{FileName: "ecr.txt", ContentBase64: base64.StdEncoding.EncodeToString([]byte("not#~#an ecr\n"))}
	out, e := Run(context.Background(), eng, "premium", req)
	if e != nil {
		t.Fatal(e)
	}
	if len(out.Problems) == 0 || !strings.HasPrefix(out.Problems[0], "ECR: line 1") {
		t.Errorf("malformed ECR not reported by line: %v", out.Problems)
	}
	for _, f := range out.RuleFindings {
		if !ruleFamilies[f.Family] {
			t.Errorf("rule finding of family %s", f.Family)
		}
	}
	b, _ := json.Marshal(out)
	sp, _ := contract.Parse(Spec())
	if err := sp.ValidateResponse("POST", "/svc/reconciliation/v1/reconcile", 200, b); err != nil {
		t.Fatalf("response does not conform to the spec: %v", err)
	}
	if _, e := Run(context.Background(), eng, "free", Request{Period: "2026-13", WageRegister: svctest.Dataset()}); e == nil {
		t.Error("invalid period accepted")
	}
}
