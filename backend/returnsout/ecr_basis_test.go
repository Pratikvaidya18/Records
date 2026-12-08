package returnsout

import (
	"context"
	"strings"
	"testing"

	"interim-registers/workforce"
)

// The ECR EPF-wages base stays basic + DA by default (no EPFO rule for the
// s.2(y) add-back) and says so; epf_wages_basis=code_2y adds the add-back the
// validator's COW-002 expects.
func TestECRWagesBasisCode2y(t *testing.T) {
	emps := []workforce.Employee{emp("E1", "Asha Rao", "100000000001", "1990-01-01"), emp("E2", "Bala K", "100000000002", "1990-01-01")}
	m1 := month("E1", "2026-10", "8000.00", "", "20000.00", "31")
	m1.Earnings["hra"] = "12000.00" // exclusions 12000 of 20000: 2000 above the 50% cap
	m2 := month("E2", "2026-10", "15000.00", "", "18000.00", "31")
	m2.Earnings["hra"] = "3000.00" // within the cap
	req := request("pf_ecr", "2026-10", emps, []workforce.MonthRecord{m1, m2})

	res := run1(t, req)
	got := ecrLines(t, res, "")
	if !strings.Contains(got["100000000001"], "#~#20000#~#8000#~#") || !hasFinding(res, "RET_ECR_WAGE_BASIS", "") {
		t.Errorf("default basis: %q findings %+v", got["100000000001"], res.Findings)
	}

	req.EPFWagesBasis = "code_2y"
	res = run1(t, req)
	got = ecrLines(t, res, "")
	// 8000 + 2000 = 10000; 12% = 1200; 8.33% = 833; diff 367
	if w := "100000000001#~#Asha Rao#~#20000#~#10000#~#10000#~#10000#~#1200#~#833#~#367#~#0#~#0"; got["100000000001"] != w {
		t.Errorf("code_2y E1\n got %q\nwant %q", got["100000000001"], w)
	}
	if !strings.Contains(got["100000000002"], "#~#18000#~#15000#~#") || hasFinding(res, "RET_ECR_WAGE_BASIS", "") {
		t.Errorf("code_2y E2 %q", got["100000000002"])
	}

	req.EPFWagesBasis = "gross"
	g, _ := gen(t)
	if _, err := g.Generate(context.Background(), req); err == nil || !strings.Contains(err.Error(), "epf_wages_basis") {
		t.Errorf("bad basis: %v", err)
	}
}
