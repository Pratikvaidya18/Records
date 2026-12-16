package statutory

import (
	"context"
	"strings"
	"testing"

	"interim-registers/workforce"
)

func TestLeaveTaken(t *testing.T) {
	att := make([]string, 30)
	for i := range att {
		att[i] = "P"
	}
	att[2], att[3], att[4] = "EL", "EL", "EL" // 03-05
	att[11] = "HD"                            // half-day CL on 12
	att[19] = "CL"                            // 20
	att[20] = "SL"
	m := &workforce.MonthRecord{Period: "2026-09", Attendance: att, LeaveHalfDay: map[string]string{"12": "CL"}, LeaveDays: map[string]string{"ML": "4"}}
	for _, c := range []struct{ typ, field, want string }{
		{"EL", "availed", "3"},
		{"EL", "dates", "03-09-2026 to 05-09-2026"},
		{"EL", "from", "03-09-2026"},
		{"EL", "to", "05-09-2026"},
		{"CL", "availed", "1.5"},
		{"CL", "dates", "12-09-2026 (half day 12); 20-09-2026"},
		{"CL", "from", "12-09-2026; 20-09-2026"},
		{"all", "availed", "9.5"}, // 5.5 marked + ML 4 given as a count
		{"all", "to", "05-09-2026; 12-09-2026; 21-09-2026"},
		{"other", "availed", ""},
		{"authorised", "availed", "8.5"}, // all leave except sickness (OSH Form XX): 4.5 marked + ML 4
		{"authorised", "dates", "03-09-2026 to 05-09-2026; 12-09-2026 (half day 12); 20-09-2026"},
		{"ML", "availed", "4"}, // count supplied without day marks
	} {
		got, ok := leaveTaken(m, c.typ, c.field)
		if !ok || got != c.want {
			t.Errorf("leave.%s.%s = %q, want %q", c.typ, c.field, got, c.want)
		}
	}
	// counts without day marks: a group adds its types
	c := &workforce.MonthRecord{Period: "2026-09", LeaveDays: map[string]string{"SL": "2", "EL": "3", "CL": "0.5"}}
	for typ, want := range map[string]string{"authorised": "3.5", "all": "5.5", "other": "", "EL": "3"} {
		if got, _ := leaveTaken(c, typ, "availed"); got != want {
			t.Errorf("counts only: leave.%s.availed = %q, want %q", typ, got, want)
		}
	}
	if _, ok := leaveTaken(m, "EL", "opening"); ok {
		t.Error("opening is a balance, not read from day marks")
	}
}

// Karnataka S&E Form F (Rule 8) is a leave-with-wages account kept for each
// person: one worker per page, with the earned-leave account and the spells
// taken filled from the client's data.
func TestLeaveRegisterOneWorkerPerPageFilled(t *testing.T) {
	for _, id := range []string{"se-karnataka-form-f-register-of-leave-with-wages", "factories-maharashtra-form-20-register-of-leave-may-2025"} {
		e := libEntry(t, id)
		if !perWorkerPages(e) {
			t.Fatalf("%s: not a per-worker register", id)
		}
		req := syntheticRequest(e)
		for i := range req.Months {
			m := &req.Months[i]
			m.LeaveOpening, m.LeaveEarned, m.LeaveClosing = "10", "1.5", "9.5"
			if i == 0 {
				m.Attendance[2], m.Attendance[3] = "EL", "EL"
				m.LeaveClosing = "9.5"
			}
		}
		res, err := htmlRenderer().Render(context.Background(), req)
		if err != nil {
			t.Fatalf("%s: %v", id, err)
		}
		h := string(res.PDF)
		ps := pages(h)
		if len(ps) != len(req.Employees) {
			t.Errorf("%s: %d pages, want one per worker (%d)", id, len(ps), len(req.Employees))
		}
		for i, p := range ps {
			if i >= len(req.Employees) {
				break
			}
			if strings.Count(p, `data-row="`) < 1 {
				t.Errorf("%s page %d: no row", id, i+1)
			}
		}
		first := flat(ps[0])
		for _, want := range []string{"Asha Synthetic", "03-09-2026", "9.5"} {
			// A narrower page may wrap the value ("03-09-" / "2026").
			if !strings.Contains(first, want) && !strings.Contains(strings.ReplaceAll(first, " ", ""), strings.ReplaceAll(want, " ", "")) {
				t.Errorf("%s page 1 lacks %q", id, want)
			}
		}
		if strings.Contains(first, "Bharat Synthetic") {
			t.Errorf("%s page 1 prints a second worker", id)
		}
	}
}
