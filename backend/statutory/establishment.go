package statutory

import (
	"regexp"
	"strings"

	"interim-registers/workforce"
)

// Establishment-level registers and per-worker pages.
//
// Some Labour Code registers record particulars of the establishment, not of
// its workers: the register of certified standing orders (IR Code Form III
// and the state forms for it), the register of establishment, the register
// of proceedings and the registers of trade unions. Their statutory columns
// ask for the name, nature and area of operation of the establishment and
// for facts entered by hand; no column asks for an employee or wages, so
// binding one would invent a column. Such a register prints its establishment
// particulars from the location and organisation records (one row when the
// columns carry them, the header block otherwise) instead of being refused
// as a layout without data bindings.

// establishmentTitleRe names the establishment-level registers by their
// statutory title (spelling as found in the formats, e.g. "Certifide").
var establishmentTitleRe = regexp.MustCompile(`(?i)standing\s+orders?|register\s+of\s+establishment|register\s+of\s+proceedings|trade\s*unions?|negotiating\s+(union|council)|register\s+of\s+work\s+permitted\s+to\s+be\s+carried`)

// WorkerDataBinding reports whether binding b reads employee or wage data
// (anything but blank, hand-filled, serial, signature, period, establishment
// and organisation fields).
func WorkerDataBinding(b string) bool {
	return !(b == "" || b == blankByDesign || b == "calc.serial" || strings.HasPrefix(b, "sign.") ||
		strings.HasPrefix(b, "loc.") || strings.HasPrefix(b, "org.") || strings.HasPrefix(b, "calc.period"))
}

func establishmentBinding(b string) bool {
	return strings.HasPrefix(b, "loc.") || strings.HasPrefix(b, "org.")
}

// EstablishmentRegister reports whether e is an establishment-level register:
// its title names one (or the catalogue marks it HandEntry), no column or
// header field reads employee or wage data, and at least one column or header
// field is an establishment field. The register of work permitted to be
// carried on outside the industrial premises (OSH Code, Karnataka Form
// XXX-A) is one: it records the employer, the premises and the permission.
func EstablishmentRegister(e workforce.FormatEntry) bool {
	if e.Kind != "" && e.Kind != "register" {
		return false
	}
	if !e.HandEntry && !establishmentTitleRe.MatchString(e.Title+" "+strings.Join(e.TitleLines, " ")) {
		return false
	}
	est := false
	for _, c := range e.Columns {
		if WorkerDataBinding(c.Binding) {
			return false
		}
		est = est || establishmentBinding(c.Binding)
	}
	for _, h := range e.HeaderFields {
		if WorkerDataBinding(h.Binding) {
			return false
		}
		est = est || establishmentBinding(h.Binding)
	}
	return est
}

// establishmentColumns reports whether any column of e carries an
// establishment field (the register then prints one row for it).
func establishmentColumns(e workforce.FormatEntry) bool {
	for _, c := range e.Columns {
		if establishmentBinding(c.Binding) {
			return true
		}
	}
	return false
}

// perWorkerPages reports whether e is a per-worker register: the worker's
// name is a header field and no column prints it ("Separate page shall be
// allotted to each worker", e.g. OSH Code Form XX register for leave with
// wages). Each worker then gets their own page with their own header.
func perWorkerPages(e workforce.FormatEntry) bool {
	if len(e.Columns) == 0 {
		return false
	}
	// A wage slip is issued to each worker (Code on Wages Central Rules
	// r.52 Form V; Minimum Wages Rules Form XI; CLRA Rules r.78(1)(b) Form
	// XIX): one slip per page, never a table of workers.
	if e.Kind == "slip" {
		return true
	}
	head := false
	for _, h := range e.HeaderFields {
		head = head || h.Binding == "emp.name"
	}
	if !head {
		return false
	}
	// A leave-with-wages register is a per-worker leave account (Factories
	// Act Form 20, "Part I - Adults ... Name"; OSH Code Form XX): the name
	// heads the page even when the source also repeats it in a column.
	if leaveAccountRegister(e) {
		return true
	}
	for _, c := range e.Columns {
		if c.Binding == "emp.name" || c.Binding == "calc.name_address" {
			return false
		}
	}
	return true
}

// leaveAccountRegister reports whether e is a leave register whose columns
// carry a worker's leave account (balances, spells), not a list of workers.
func leaveAccountRegister(e workforce.FormatEntry) bool {
	t := strings.ToLower(e.Title)
	if !strings.Contains(t, "leave") || strings.Contains(t, "maternity") {
		return false
	}
	for _, c := range e.Columns {
		if strings.HasPrefix(c.Binding, "leave.EL.") || strings.HasPrefix(c.Binding, "op.sum:leave.") {
			return true
		}
	}
	return false
}
