// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"testing"

	"interim-registers/workforce"
)

// Rules that are checkable only when the upload carries an optional column:
// SEPA-093 (Employees.fnf_status), LEAV-087 (Monthly.leave_encashment_days)
// and RETN-149 (Employees.gratuity_forms_filed / gratuity_forms_filed_date).
// Column present -> the rule passes or fails on the values; column absent ->
// "not checked", never passed and never a finding.

const (
	rcColFnF   = "Employees.fnf_status"
	rcColEnc   = "Monthly.leave_encashment_days"
	rcColGrat  = "Employees.gratuity_forms_filed"
	rcColGratD = "Employees.gratuity_forms_filed_date"
)

func rcSupplied(cols ...string) func(*rfx) {
	return func(f *rfx) { f.supplied = append(f.supplied, cols...) }
}

// rcLeft: employee i left on dol (August 2026 is the only period).
func rcLeft(i int, dol string) func(*rfx) {
	return rcSetE(i, func(e *workforce.Employee) { e.DOL, e.TerminationReason = dol, "Resigned" })
}

func rcEnc(i int, open, earned, days string) func(*rfx) {
	return rcSetM(i, func(m *workforce.MonthRecord) {
		m.LeaveOpening, m.LeaveEarned, m.LeaveEncashmentDays = open, earned, days
	})
}

var rcRcasesNonCheck = []rcase{
	// ---------- SEPA-093: exit recorded but FnF status missing ----------
	{"SEPA-093", "column present, leaver has a status", rcBoth(rcSupplied(rcColFnF), rcLeft(0, "2026-08-20"), rcSetE(0, func(e *workforce.Employee) { e.FnFStatus = "settled" })), "pass"},
	{"SEPA-093", "column present, leaver has no status", rcBoth(rcSupplied(rcColFnF), rcLeft(0, "2026-08-20")), "fail"},
	{"SEPA-093", "column present, nobody left", rcSupplied(rcColFnF), "na"},
	{"SEPA-093", "column present, exit date after the last period: not yet separated", rcBoth(rcSupplied(rcColFnF), rcSetE(0, func(e *workforce.Employee) { e.DOL = "2026-09-15" })), "na"},
	{"SEPA-093", "column absent, leaver: not checked", rcLeft(0, "2026-08-20"), "unchecked"},
	{"SEPA-093", "column absent, nobody left: not checked", rcNoop, "unchecked"},

	// ---------- LEAV-087: encashment days exceed the available balance ----------
	{"LEAV-087", "column present, 5 days of 10 + 1.5", rcBoth(rcSupplied(rcColEnc), rcEnc(0, "10", "1.5", "5")), "pass"},
	{"LEAV-087", "column present, exactly the balance 11.5", rcBoth(rcSupplied(rcColEnc), rcEnc(0, "10", "1.5", "11.5")), "pass"},
	{"LEAV-087", "column present, 12 days of 10 + 1.5", rcBoth(rcSupplied(rcColEnc), rcEnc(0, "10", "1.5", "12")), "fail"},
	{"LEAV-087", "column present, earned blank: balance is the opening 10", rcBoth(rcSupplied(rcColEnc), rcEnc(0, "10", "", "10.5")), "fail"},
	{"LEAV-087", "column present, nobody encashed", rcSupplied(rcColEnc), "na"},
	{"LEAV-087", "column present, days with no opening balance: not checked", rcBoth(rcSupplied(rcColEnc), rcEnc(0, "", "", "3")), "unchecked"},
	{"LEAV-087", "column present, amount paid with no days: not checked", rcBoth(rcSupplied(rcColEnc), rcEarn(0, "leave_encashment", "5000.00")), "unchecked"},
	{"LEAV-087", "column absent, days in the data: not checked", rcEnc(0, "10", "1.5", "12"), "unchecked"},
	{"LEAV-087", "column absent: not checked", rcNoop, "unchecked"},

	// ---------- RETN-149: gratuity forms filed for a qualifying leaver ----------
	{"RETN-149", "column present, qualifying leaver marked Y", rcBoth(rcSupplied(rcColGrat), rcLeaver(0, "2021-08-15", "2026-08-15"), rcSetE(0, func(e *workforce.Employee) { e.GratuityFormsFiled = "Y" })), "pass"},
	{"RETN-149", "column present, qualifying leaver marked Y with a filed date", rcBoth(rcSupplied(rcColGrat, rcColGratD), rcLeaver(0, "2021-08-15", "2026-08-15"),
		rcSetE(0, func(e *workforce.Employee) { e.GratuityFormsFiled, e.GratuityFormsFiledDate = "Y", "2026-09-10" })), "pass"},
	{"RETN-149", "date column only: a filed date counts as filed", rcBoth(rcSupplied(rcColGratD), rcLeaver(0, "2021-08-15", "2026-08-15"), rcSetE(0, func(e *workforce.Employee) { e.GratuityFormsFiledDate = "2026-09-10" })), "pass"},
	{"RETN-149", "column present, qualifying leaver marked N", rcBoth(rcSupplied(rcColGrat), rcLeaver(0, "2021-08-15", "2026-08-15"), rcSetE(0, func(e *workforce.Employee) { e.GratuityFormsFiled = "N" })), "fail"},
	{"RETN-149", "column present, marked N with a filed date is still not filed", rcBoth(rcSupplied(rcColGrat, rcColGratD), rcLeaver(0, "2021-08-15", "2026-08-15"),
		rcSetE(0, func(e *workforce.Employee) { e.GratuityFormsFiled, e.GratuityFormsFiledDate = "N", "2026-09-10" })), "fail"},
	{"RETN-149", "column present, qualifying leaver blank: not checked", rcBoth(rcSupplied(rcColGrat), rcLeaver(0, "2021-08-15", "2026-08-15")), "unchecked"},
	{"RETN-149", "column present, leaver under 5 years marked N: no qualifying event", rcBoth(rcSupplied(rcColGrat), rcLeaver(0, "2023-08-01", "2026-08-15"), rcSetE(0, func(e *workforce.Employee) { e.GratuityFormsFiled = "N" })), "pass"},
	{"RETN-149", "column absent, marked Y in the data: not checked", rcBoth(rcLeaver(0, "2021-08-15", "2026-08-15"), rcSetE(0, func(e *workforce.Employee) { e.GratuityFormsFiled = "Y" })), "unchecked"},
}

func init() { rcRcasesIntake = append(rcRcasesIntake, rcRcasesNonCheck...) }

// The three rules never fail or pass on data they cannot see: with the columns
// absent there is no finding at all, and the outcome carries the reason.
func TestNonCheckableRulesAbsentColumns(t *testing.T) {
	f := rcBoth(rcLeaver(0, "2021-08-15", "2026-08-15"), rcEnc(0, "10", "1.5", "12"))
	base := rcRBase()
	f(base)
	rep := base.run(t)
	for _, id := range []string{"SEPA-093", "LEAV-087", "RETN-149"} {
		o := rcRuleOutcome(rep, id)
		if o.Status != workforce.RuleNotChecked || len(o.Unchecked) == 0 || o.Findings != 0 || o.Passed != 0 {
			t.Errorf("%s without its column: %+v", id, o)
		}
		for _, x := range rep.Findings {
			if x.RuleID == id {
				t.Errorf("%s raised a finding without its column: %+v", id, x)
			}
		}
	}
}
