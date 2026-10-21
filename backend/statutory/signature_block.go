// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

// Every register carries a signature block (owner ruling, D-025). Most
// catalogue entries do not record the form's footer, so a form whose
// signature line is not captured prints "Signature of the Employer" (or of
// the capacity set in the register builder) with name, designation, date and
// a seal box. A form whose own signature line is captured prints that line
// unchanged.

import (
	"strings"

	"interim-registers/workforce"
)

// SignatoryCapacities are the capacities a register can be signed in.
var SignatoryCapacities = []struct{ ID, Label string }{
	{"employer", "Employer"},
	{"manager", "Manager"},
	{"occupier", "Occupier"},
	{"contractor", "Contractor"},
	{"principal_employer", "Principal employer's representative"},
}

// ValidSignatoryCapacity reports whether c is "" or a known capacity.
func ValidSignatoryCapacity(c string) bool {
	if c == "" {
		return true
	}
	for _, x := range SignatoryCapacities {
		if x.ID == c {
			return true
		}
	}
	return false
}

func capacityLabel(c string) string {
	for _, x := range SignatoryCapacities {
		if x.ID == c {
			return x.Label
		}
	}
	return "Employer"
}

// Signatory says who signs a register and where that comes from: "form"
// (the form's captured signature line), "builder" (set in the register
// builder) or "default" (the employer, D-025).
type Signatory struct {
	Party    string `json:"party"`
	Capacity string `json:"capacity"`
	Source   string `json:"source"`
	Basis    string `json:"basis"`
}

// SignatoryOf resolves the signatory of e.
func SignatoryOf(e workforce.FormatEntry) Signatory {
	if e.SignatoryCapacity != "" && ValidSignatoryCapacity(e.SignatoryCapacity) {
		return Signatory{e.SignatoryCapacity, capacityLabel(e.SignatoryCapacity), "builder", "Set in the register builder."}
	}
	if line, party := formSignatureLine(e); line != "" {
		return Signatory{party, capacityLabel(party), "form", line}
	}
	return Signatory{"employer", "Employer", "default", "The form's signature line is not captured; signed as the employer who keeps the register (D-025)."}
}

// formSignatureLine finds the employer-side signature line the form prints.
func formSignatureLine(e workforce.FormatEntry) (string, string) {
	lines := append([]string{}, e.FooterLines...)
	for _, h := range e.HeaderFields {
		if strings.HasPrefix(h.Binding, "sign.") && h.Binding != "sign.employee" {
			lines = append(lines, h.Label)
		}
	}
	for _, c := range e.Columns {
		if c.Binding == "sign.employer" {
			lines = append(lines, c.Label)
		}
	}
	for _, l := range lines {
		t := strings.ToLower(l)
		if !strings.Contains(t, "sign") {
			continue
		}
		switch {
		case strings.Contains(t, "principal employer"):
			return strings.TrimSpace(l), "principal_employer"
		case strings.Contains(t, "contractor"):
			return strings.TrimSpace(l), "contractor"
		case strings.Contains(t, "occupier"):
			return strings.TrimSpace(l), "occupier"
		case strings.Contains(t, "manager"):
			return strings.TrimSpace(l), "manager"
		case strings.Contains(t, "employer"):
			return strings.TrimSpace(l), "employer"
		}
	}
	return "", ""
}

// hasSignatureFooter reports whether the footer already prints a signature line.
func hasSignatureFooter(e workforce.FormatEntry) bool {
	for _, l := range e.FooterLines {
		if strings.Contains(strings.ToLower(l), "sign") {
			return true
		}
	}
	return false
}

// WithSignatureBlock returns e with a signature block in its footer when the
// footer prints none: seal box, name / designation / date, and the signature
// line of the capacity.
func WithSignatureBlock(e workforce.FormatEntry) workforce.FormatEntry {
	if hasSignatureFooter(e) {
		return e
	}
	sg := SignatoryOf(e)
	who := sg.Capacity
	if sg.Party == "principal_employer" {
		who = "Principal Employer or his representative"
	}
	e.FooterLines = append(append([]string{}, e.FooterLines...), "Seal", "Name, designation and date", "Signature of the "+who)
	return e
}
