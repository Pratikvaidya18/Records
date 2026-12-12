package compliance

import "interim-registers/workforce"

var rcRcasesBlood = []rcase{
	{"DQ-015", "O+ is a recognised group", rcSetE(0, func(e *workforce.Employee) { e.BloodGroup = "O+" }), "pass"},
	{"DQ-015", "blank is not supplied", rcSetE(0, func(e *workforce.Employee) { e.BloodGroup = "" }), "pass"},
	{"DQ-015", "z+ is kept and listed", rcSetE(0, func(e *workforce.Employee) { e.BloodGroup = "z+" }), "fail"},
	{"DQ-015", "I+ is kept and listed", rcSetE(0, func(e *workforce.Employee) { e.BloodGroup = "I+" }), "fail"},
	{"ENG-001", "a fitter is ordinary employment", rcSetE(0, func(e *workforce.Employee) { e.Designation = "Fitter" }), "pass"},
	{"ENG-001", "an apprentice is listed", rcSetE(0, func(e *workforce.Employee) { e.Designation = "Apprentice" }), "fail"},
}
