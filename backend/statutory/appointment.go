// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

// Particulars of the letter of appointment (OSH Code s.6(1)(f); format in
// rule 6 of the OSH (Central) Rules, 2026) that combine or classify canonical
// facts. Each prints only what the data says: an empty value stays blank and
// is reported as not supplied.

import "strings"

const apptPrefix = "calc.appt_"

var apptKnown = map[string]bool{
	"calc.appt_uan_esi":         true, // (vi) Universal Account Number and / or Insurance Number
	"calc.appt_employment_type": true, // (viii) Regular / Fixed-term employment / Contractual
	"calc.appt_social_security": true, // (xiii) applicability of EPFO and ESIC benefits
	"calc.appt_maternity":       true, // (xv) Chapter VI benefits, in case of a woman employee
}

func apptCell(b string, rc rowCtx) string {
	e := rc.emp
	if e == nil {
		return ""
	}
	switch b {
	case "calc.appt_uan_esi":
		var parts []string
		if v := strings.TrimSpace(e.UAN); v != "" {
			parts = append(parts, "UAN "+v)
		}
		if v := strings.TrimSpace(e.ESINo); v != "" {
			parts = append(parts, "Insurance No. "+v)
		}
		return strings.Join(parts, "; ")
	case "calc.appt_employment_type":
		// The three types the format names; another recorded nature is
		// printed as recorded rather than forced into one of them.
		switch strings.ToLower(strings.TrimSpace(e.Nature)) {
		case "permanent", "regular":
			return "Regular"
		case "fixed_term", "fixed-term", "fixed term":
			return "Fixed-term employment"
		case "contract", "contractual":
			return "Contractual"
		case "":
			if e.EngagedVia == "contractor" {
				return "Contractual"
			}
			return ""
		default:
			return strings.ReplaceAll(e.Nature, "_", " ")
		}
	case "calc.appt_social_security":
		// Applicability is stated from the registration numbers on record,
		// never assumed: no number, no statement.
		var parts []string
		if strings.TrimSpace(e.UAN) != "" || strings.TrimSpace(e.PFNo) != "" {
			parts = append(parts, "Employees' Provident Fund Organisation: applicable")
		}
		if strings.TrimSpace(e.ESINo) != "" {
			parts = append(parts, "Employees' State Insurance Corporation: applicable")
		}
		return strings.Join(parts, "; ")
	case "calc.appt_maternity":
		switch e.Gender {
		case "F":
			return "Applicable as provided in Chapter VI (Maternity Benefit) of the Code on Social Security, 2020"
		case "M", "T":
			return "Not applicable (not a woman employee)"
		}
	}
	return ""
}
