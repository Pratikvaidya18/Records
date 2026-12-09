package statutory

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"interim-registers/workforce"
)

// OSH Code Form XX column 15 (accumulated carry-forward leave) is computed
// from the calendar year when the data does not carry the earned-leave
// account, and stays blank when the year cannot be traced.
func TestOSHFormXXComputesEarnedLeave(t *testing.T) {
	e := libEntry(t, "karma-lc-central-code-oshwc-xx-register-for-leave-with-wages")
	req := syntheticRequest(e)
	req.Location.EstablishmentTypes = []string{"factory"}
	for mo := 1; mo <= 8; mo++ {
		h := workforce.MonthRecord{EmployeeCode: "KD-001", LocationID: req.Location.ID, Period: fmt.Sprintf("2026-%02d", mo), DaysWorked: "22"}
		if mo == 1 {
			h.LeaveOpening = "12"
		}
		if mo == 5 {
			h.LeaveDays = map[string]string{"EL": "3"}
		}
		req.History = append(req.History, h)
	}
	res, err := htmlRenderer().Render(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	ps := pages(string(res.PDF))
	first := flat(ps[0])
	if !strings.Contains(first, "Asha Synthetic") {
		t.Fatalf("page 1: %s", first)
	}
	if req.Months[0].LeaveClosing != "" {
		t.Fatal("the caller's months were changed")
	}
	ms := append([]workforce.MonthRecord(nil), req.Months...)
	got := workforce.FillEarnedLeave(ms, req.History, req.Employees, req.Location)
	// KD-001: opening 12 in January, 3 days EL in May; KD-010 joined on
	// 15 September (opening 0). The others have no traceable year.
	if strings.Join(got, ",") != "KD-001 2026-09,KD-010 2026-09" {
		t.Fatalf("filled %v", got)
	}
	if ms[0].LeaveOpening != "9" || ms[0].LeaveEarned != "0" || ms[0].LeaveClosing != "9" {
		t.Fatalf("KD-001 %s/%s/%s", ms[0].LeaveOpening, ms[0].LeaveEarned, ms[0].LeaveClosing)
	}
	if !strings.Contains(first, ">9<") {
		t.Errorf("Form XX page 1 does not print the balance 9")
	}
}

// OSH Code Form XV now carries the 34 columns of the official form
// (G.S.R. 345(E), 08-05-2026): days worked, rates, earnings, deductions
// and net pay print for each worker.
func TestOSHFormXVFullColumns(t *testing.T) {
	e := libEntry(t, "karma-lc-central-code-oshwc-xv-register-for-wages-overtime-and-deductio")
	if len(e.Columns) != 34 {
		t.Fatalf("%d columns", len(e.Columns))
	}
	res, err := htmlRenderer().Render(context.Background(), syntheticRequest(e))
	if err != nil {
		t.Fatal(err)
	}
	h := flat(string(res.PDF))
	for _, want := range []string{"Asha Synthetic", "Total number of days worked", "12000.00", "3000.50", "13200.50", "1800.00"} {
		if !strings.Contains(h, want) {
			t.Errorf("Form XV lacks %q", want)
		}
	}
}

// The accident register's Year and Registration No. (LIN) header fields print
// the wage period's year and the location's LIN (blank before: staging df35729).
func TestAccidentRegisterYearAndLIN(t *testing.T) {
	e := libEntry(t, "karma-lc-central-code-oshwc-xix-register-of-accidents-and-dangerous-occu")
	req := syntheticRequest(e)
	req.Location.Registrations = map[string]string{"lin": "1-2345-6789-0"}
	res, err := htmlRenderer().Render(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	h := flat(string(res.PDF))
	for _, want := range []string{"1-2345-6789-0", "2026"} {
		if !strings.Contains(h, want) {
			t.Errorf("Form XIX header lacks %q", want)
		}
	}
	m, err := buildModel(req)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, hf := range m.Header {
		got[hf.Label] = hf.Value
	}
	if got["Year"] != "2026" || got["Registration No. (LIN)"] != "1-2345-6789-0" {
		t.Fatalf("header %v", got)
	}
}
