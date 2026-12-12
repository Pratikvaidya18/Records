package statutory

import (
	"context"
	"strings"
	"testing"
)

// The Maharashtra attendance-cum-wage slip (Minimum Wages Rules 1963,
// r.27(2)) is issued to each worker: one page per worker with the worker's
// particulars, the day-by-day attendance (1-15 beside 16-30/31) and the
// month's wages and leave.
func TestAttendanceCumWageSlipOneWorkerPerPage(t *testing.T) {
	e := libEntry(t, "se-maharashtra-attendances-cum-wage-slip")
	req := syntheticRequest(e)
	for i := range req.Months {
		m := &req.Months[i]
		m.InOut = make([]string, 30)
		for d := range m.InOut {
			if m.Attendance[d] == "P" {
				m.InOut[d] = "09:00-18:00"
			}
		}
		m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = "6", "1.5", "7.5"
	}
	res, err := htmlRenderer().Render(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	ps := pages(string(res.PDF))
	if len(ps) != len(req.Employees) {
		t.Fatalf("%d pages, want one per worker (%d)", len(ps), len(req.Employees))
	}
	p1 := flat(ps[0])
	for _, want := range []string{"Asha Synthetic", "Karma Demo Manufacturing Pvt Ltd - Bengaluru Site (SYNTHETIC)", "September 2026", "09:00", "18:00", "15000.50", "13200.50", "7.5", "Helper / Material handling"} {
		if !strings.Contains(p1, want) {
			t.Errorf("page 1 lacks %q", want)
		}
	}
	if strings.Contains(p1, "Bharat Synthetic") {
		t.Error("page 1 prints a second worker")
	}
	// 15 rows on the left (days 1-15) beside days 16-30: 15 day rows.
	if n := strings.Count(ps[0], `data-row="`); n != 15 {
		t.Errorf("page 1 has %d day rows, want 15 for a 30-day month", n)
	}
}

// Every wage slip with columns prints one worker per page.
func TestWageSlipsOneWorkerPerPage(t *testing.T) {
	for _, id := range []string{"karma-lc-central-code-wages-v-wage-slip", "se-karnataka-form-vi-wage-slip", "se-new-delhi-delhi-form-xi-wage-slip-format"} {
		e := libEntry(t, id)
		req := syntheticRequest(e)
		res, err := htmlRenderer().Render(context.Background(), req)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		ps := pages(string(res.PDF))
		if len(ps) != len(req.Employees) {
			t.Errorf("%s: %d pages, want %d", id, len(ps), len(req.Employees))
			continue
		}
		if !strings.Contains(flat(ps[1]), "Bharat Synthetic") || strings.Contains(flat(ps[1]), "Asha Synthetic") {
			t.Errorf("%s: page 2 is not Bharat's slip alone", id)
		}
	}
}

// The Karnataka employee ID card prints the worker's full name (the source
// shows "Full Name" as a field; it was read as a title line and left blank).
func TestEmployeeIDCardPrintsName(t *testing.T) {
	for _, id := range []string{"se-karnataka-employee-id-card-format", "se-maharashtra-employee-id-format-1"} {
		t.Run(id, func(t *testing.T) { idCardPrintsName(t, id) })
	}
}

func idCardPrintsName(t *testing.T, id string) {
	e := libEntry(t, id)
	req := syntheticRequest(e)
	res, err := htmlRenderer().Render(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	ps := pages(string(res.PDF))
	if len(ps) != len(req.Employees) {
		t.Fatalf("%d pages, want %d", len(ps), len(req.Employees))
	}
	if !strings.Contains(flat(ps[0]), "Asha Synthetic") || !strings.Contains(flat(ps[1]), "Bharat Synthetic") {
		t.Error("ID card does not print the worker's name")
	}
}
