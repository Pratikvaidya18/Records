package workforce

import (
	"fmt"
	"testing"
)

func yearOf(code string, worked string, el map[int]string) []MonthRecord {
	var ms []MonthRecord
	for mo := 1; mo <= 12; mo++ {
		m := MonthRecord{EmployeeCode: code, Period: fmt.Sprintf("2026-%02d", mo), DaysWorked: worked}
		if v, ok := el[mo]; ok {
			m.LeaveDays = map[string]string{"EL": v}
		}
		ms = append(ms, m)
	}
	return ms
}

var factory = Location{State: "Maharashtra", EstablishmentTypes: []string{"factory"}}

func TestEarnedLeaveYearEnd(t *testing.T) {
	hist := yearOf("E1", "22", map[int]string{3: "2"})
	hist[0].LeaveOpening = "10"
	emps := []Employee{{Code: "E1", DOJ: "2020-01-01"}}
	// March: opening 10, nothing earned before year end, 2 days taken.
	mar := []MonthRecord{hist[2]}
	if got := FillEarnedLeave(mar, hist, emps, factory); len(got) != 1 {
		t.Fatalf("filled %v", got)
	}
	if mar[0].LeaveOpening != "10" || mar[0].LeaveEarned != "0" || mar[0].LeaveClosing != "8" {
		t.Fatalf("march %s/%s/%s", mar[0].LeaveOpening, mar[0].LeaveEarned, mar[0].LeaveClosing)
	}
	// December: 12 x 22 = 264 days worked -> 13 days (1 per 20), credited at year end.
	dec := []MonthRecord{hist[11]}
	FillEarnedLeave(dec, hist, emps, factory)
	if dec[0].LeaveOpening != "8" || dec[0].LeaveEarned != "13" || dec[0].LeaveClosing != "21" {
		t.Fatalf("december %s/%s/%s", dec[0].LeaveOpening, dec[0].LeaveEarned, dec[0].LeaveClosing)
	}
}

func TestEarnedLeaveNeedsQualifyingDays(t *testing.T) {
	hist := yearOf("E1", "14", nil) // 168 days < 180
	hist[0].LeaveOpening = "0"
	dec := []MonthRecord{hist[11]}
	FillEarnedLeave(dec, hist, []Employee{{Code: "E1", DOJ: "2020-01-01"}}, factory)
	if dec[0].LeaveEarned != "0" {
		t.Fatalf("earned %s", dec[0].LeaveEarned)
	}
	// Leave and maternity days count toward the 180 days (but earn nothing).
	hist[5].LeaveDays = map[string]string{"ML": "12"}
	dec = []MonthRecord{hist[11]}
	FillEarnedLeave(dec, hist, []Employee{{Code: "E1", DOJ: "2020-01-01"}}, factory)
	if dec[0].LeaveEarned != "8" { // 168 / 20
		t.Fatalf("earned %s", dec[0].LeaveEarned)
	}
}

func TestEarnedLeaveJoinerAndAdolescent(t *testing.T) {
	hist := yearOf("E2", "20", nil)[6:] // joined 1 July: 184 days left, needs 46 worked
	dec := []MonthRecord{hist[5]}
	FillEarnedLeave(dec, hist, []Employee{{Code: "E2", DOJ: "2026-07-01", DOB: "2009-03-01"}}, factory)
	// 120 days worked, adolescent on 1 Jan 2026: 1 per 15 -> 8
	if dec[0].LeaveOpening != "0" || dec[0].LeaveEarned != "8" || dec[0].LeaveClosing != "8" {
		t.Fatalf("%s/%s/%s", dec[0].LeaveOpening, dec[0].LeaveEarned, dec[0].LeaveClosing)
	}
}

func TestEarnedLeaveNotGuessed(t *testing.T) {
	emps := []Employee{{Code: "E1", DOJ: "2020-01-01"}}
	hist := yearOf("E1", "22", nil) // no opening anywhere
	m := []MonthRecord{hist[4]}
	if got := FillEarnedLeave(m, hist, emps, factory); len(got) != 0 || m[0].LeaveOpening != "" {
		t.Fatalf("guessed %v", m[0])
	}
	hist[0].LeaveOpening = "5"
	gap := append(append([]MonthRecord{}, hist[:2]...), hist[3:]...) // March missing
	m = []MonthRecord{hist[4]}
	if got := FillEarnedLeave(m, gap, emps, factory); len(got) != 0 {
		t.Fatal("filled across a missing month")
	}
	shop := Location{State: "Maharashtra", EstablishmentTypes: []string{"shop"}}
	m = []MonthRecord{hist[4]}
	if got := FillEarnedLeave(m, hist, emps, shop); len(got) != 0 {
		t.Fatal("factory rule applied to a shop")
	}
	m = []MonthRecord{hist[4]}
	m[0].LeaveClosing = "9" // partly supplied: left as is
	if got := FillEarnedLeave(m, hist, emps, factory); len(got) != 0 || m[0].LeaveOpening != "" {
		t.Fatal("overwrote a supplied account")
	}
}

func TestEarnedLeaveCarryForwardCap(t *testing.T) {
	prev := MonthRecord{EmployeeCode: "E1", Period: "2025-12", LeaveClosing: "41"}
	hist := append([]MonthRecord{prev}, yearOf("E1", "22", nil)...)
	jan := []MonthRecord{hist[1]}
	FillEarnedLeave(jan, hist, []Employee{{Code: "E1", DOJ: "2020-01-01"}}, factory)
	if jan[0].LeaveOpening != "30" {
		t.Fatalf("opening %s", jan[0].LeaveOpening)
	}
}

func TestComputationRulesLoaded(t *testing.T) {
	if DefaultHalfDayRule.WorkedHalves != 1 || len(Computation.AnnualLeave) == 0 {
		t.Fatalf("%+v", Computation)
	}
}
