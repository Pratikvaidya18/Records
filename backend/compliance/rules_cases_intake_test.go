package compliance

import "interim-registers/workforce"

var rcRcasesIntake = []rcase{
	{"DQ-016", "no intake notes", rcNoop, "na"},
	{"DQ-016", "a half-day marker after a date is listed", func(f *rfx) {
		f.notes = []workforce.IntakeNote{{Sheet: "Leave", Row: 2, Column: "from_date", Message: `date "2026-08-14 Half Day" read as 2026-08-14`}}
	}, "fail"},
}
