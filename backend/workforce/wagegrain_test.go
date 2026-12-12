package workforce

import "testing"

func TestDailyRateBecomesMonthly(t *testing.T) {
	m := &MonthRecord{RateOfWages: "500", RateBasis: "daily", DaysPayable: "26", Earnings: map[string]string{}}
	note := ApplyWageGrain(m, "monthly", "basic")
	if m.Earnings["basic"] != "13000.00" || m.Gross != "13000.00" || m.RateOfWages != "500" {
		t.Fatalf("rolled %#v basic %q gross %q", m, m.Earnings["basic"], m.Gross)
	}
	if note == "" || !contains(note, "13000.00") {
		t.Fatalf("note %q", note)
	}
}

func TestSuppliedMonthIsKept(t *testing.T) {
	m := &MonthRecord{RateOfWages: "500.00", RateBasis: "daily", DaysWorked: "26", Earnings: map[string]string{"basic": "14000.00"}}
	note := ApplyWageGrain(m, "daily_rate", "basic")
	if m.Earnings["basic"] != "14000.00" || !contains(note, "was kept") {
		t.Fatalf("basic %q note %q", m.Earnings["basic"], note)
	}
}

func TestMonthlyUntouched(t *testing.T) {
	m := &MonthRecord{RateOfWages: "20000.00", RateBasis: "monthly", DaysPayable: "26", Earnings: map[string]string{}}
	if note := ApplyWageGrain(m, "monthly", "basic"); note != "" || m.Gross != "" {
		t.Fatalf("changed %#v %q", m, note)
	}
}

func TestDailyPaidSumsTheDays(t *testing.T) {
	m := &MonthRecord{RateBasis: "daily", DailyPaid: []string{"500.00", "500.00", "250.50"}, Earnings: map[string]string{}}
	note := ApplyWageGrain(m, "daily_paid", "gross")
	if m.Gross != "1250.50" || !contains(note, "3 days") {
		t.Fatalf("gross %q note %q", m.Gross, note)
	}
}

func contains(s, part string) bool {
	return len(s) >= len(part) && (s == part || len(part) == 0 || (len(s) > 0 && (func() bool {
		for i := 0; i+len(part) <= len(s); i++ {
			if s[i:i+len(part)] == part {
				return true
			}
		}
		return false
	})()))
}
