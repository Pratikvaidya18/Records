// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"fmt"
	"strings"
	"testing"

	"interim-registers/workforce"
)

func FuzzParseDec(f *testing.F) {
	for _, s := range []string{"0", "30000.00", "-12.5", " 26 ", "1e5", "0x10", "1/3", "", strings.Repeat("9", 41)} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		a, ok, err := parseDec(s)
		if err != nil || !ok {
			return
		}
		b, _, _ := parseDec(s)
		if a.Cmp(b) != 0 {
			t.Fatalf("parseDec(%q) not stable: %s vs %s", s, a.RatString(), b.RatString())
		}
		// a 2-decimal rendering always parses back
		if _, ok, err := parseDec(Money(a)); !ok || err != nil {
			t.Fatalf("Money(%q)=%q does not parse: %v", s, Money(a), err)
		}
	})
}

func FuzzPeriodBounds(f *testing.F) {
	for _, s := range []string{"2026-02", "2024-02", "2026-12", "2026-13", "26-01", "2026-1", ""} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, p string) {
		first, last, days, ok := periodBounds(p)
		if !ok {
			return
		}
		if days < 28 || days > 31 || first[:7] != p || last[:7] != p || first[8:] != "01" || last[8:] != fmt.Sprintf("%02d", days) {
			t.Fatalf("periodBounds(%q) = %s %s %d", p, first, last, days)
		}
	})
}

// FuzzValidateRecord runs the full rule set over one record whose period,
// dates and amounts come from the fuzzer: no rule may panic on malformed
// input (each must report it or skip).
func FuzzValidateRecord(f *testing.F) {
	f.Add("2026-08", "2020-01-01", "", "15000.00", "1800", "26", "P,P,A,H")
	f.Add("2026-8", "01/01/2020", "x", "-1", "", "31.5", "")
	f.Add("", "2026-08-31", "2026-08-01", "1e3", "12,000", "0", "HD,WO,L")
	e := MustNew()
	f.Fuzz(func(t *testing.T, period, doj, dol, basic, pf, days, att string) {
		em := emp("E1")
		em.DOJ, em.DOL = doj, dol
		m := workforce.MonthRecord{EmployeeCode: "E1", LocationID: "L-KA", Period: period, Gross: basic, NetPaid: basic, DaysPayable: days,
			Earnings: map[string]string{"basic": basic}, Deductions: map[string]string{"pf": pf}}
		if att != "" {
			m.Attendance = strings.Split(att, ",")
		}
		_ = e.Validate(ds([]workforce.Employee{em}, m), []workforce.Location{locKA}, nil, workforce.TierPlatinum)
	})
}
