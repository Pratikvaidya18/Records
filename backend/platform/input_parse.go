package platform

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"interim-registers/workforce"
)

// ---------- parsing ----------

type uploadError struct {
	Sheet   string `json:"sheet"`
	Row     int    `json:"row"`
	Column  string `json:"column"`
	Message string `json:"message"`
}

const maxUploadErrors = 200

type rawSheet struct {
	name string
	rows [][]xcell
}

type parsedUpload struct {
	// locUpdates: registration numbers (reg_lin, reg_pf_code, ...) and the
	// MW zone supplied on the Locations sheet for an existing location that
	// differ from its profile; applied with the upload (applyLocationUpdates).
	locUpdates map[string]locUpdate

	// condWarnings: advisory lines for conditional Locations columns that
	// were left blank (upload_conditional.go); never a refusal.
	condWarnings []uploadWarning

	newLocs   []workforce.Location // to create (no ID yet)
	locByName map[string]string    // lower(name) → existing id, or "new:<i>"
	employees []workforce.Employee // LocationID holds lower(location name) until resolved
	months    []workforce.MonthRecord
	empRows   []int
	monthRows []int
	// notes are intake notes: values adjusted or not read in advisory
	// columns. They are saved on the dataset and listed by rule DQ-016.
	notes []uploadError
	// supplied lists the optional columns that were in a header row
	// ("Sheet.column"); see workforce.Dataset.SuppliedColumns.
	supplied []string
}

// checkColumns are the optional input columns that make a validation rule
// checkable: SEPA-093 (FnF status), LEAV-087 (leave encashment days) and
// RETN-149 (gratuity forms filed). A rule is checked only when its column
// is in the upload's header, so a blank cell under a column the client did
// send is a gap, while a file without the column leaves the rule not checked.
var checkColumns = []string{"Employees.fnf_status", "Employees.gratuity_forms_filed", "Employees.gratuity_forms_filed_date", "Monthly.leave_encashment_days"}

// suppliedColumns returns the checkColumns present in the header row of raw.
func suppliedColumns(raw map[string]rawSheet) []string {
	var out []string
	for _, key := range checkColumns {
		sheet, col, _ := strings.Cut(key, ".")
		for name, rs := range raw {
			if !strings.EqualFold(name, sheet) || len(rs.rows) == 0 {
				continue
			}
			for _, h := range rs.rows[0] {
				if strings.ToLower(strings.TrimSpace(h.V)) == col {
					out = append(out, key)
					break
				}
			}
			break
		}
	}
	return out
}

func (p *parsedUpload) employeesRow(i int) int { return p.empRows[i] }

// errList holds the errors that reject an upload and the notes that do
// not. A note is a value that was adjusted or not read in a column that is
// not structural. The dataset is saved and the advisory lists the note.
type errList struct {
	list  []uploadError
	notes []uploadError
}

func (e *errList) add(sheet string, row int, col, format string, a ...any) {
	if len(e.list) < maxUploadErrors {
		e.list = append(e.list, uploadError{Sheet: sheet, Row: row, Column: col, Message: fmt.Sprintf(format, a...)})
	}
}

const maxIntakeNotes = 2000

func (e *errList) note(sheet string, row int, col, format string, a ...any) {
	if len(e.notes) < maxIntakeNotes {
		e.notes = append(e.notes, uploadError{Sheet: sheet, Row: row, Column: col, Message: fmt.Sprintf(format, a...)})
	}
}

// structuralColumn is a column without which a row cannot be placed or a
// wage register cannot be written: the employee code, the location, the
// wage month, and the gross, deductions and net pay of a wage row. The
// Locations sheet is the establishment master, so all of it is structural.
// Every other column is advisory: a missing or unreadable value is a note.
func structuralColumn(sheet, col string) bool {
	if strings.EqualFold(sheet, "Locations") {
		return true
	}
	switch col {
	case "employee_code", "location_name", "period":
		return true
	}
	if strings.EqualFold(sheet, "Monthly") {
		switch col {
		case "gross", "total_deductions", "net_paid":
			return true
		}
	}
	return false
}

// normCellNote is normCell (the template's exact reading) plus an intake note: the value was read, but
// something was set aside or adjusted (a half-day marker after a date,
// paise to three places). The note goes to the advisory; it is not an error.
func normCellNote(c colSpec, x xcell) (string, string, string) {
	v, msg := normCell(c, x)
	if msg == "" || x.Formula || x.Error {
		return v, msg, ""
	}
	raw := strings.TrimSpace(x.V)
	switch c.Kind {
	case kDate:
		if x.Numeric {
			// A date-time serial (46340.5): the day is the whole part.
			if f, err := strconv.ParseFloat(raw, 64); err == nil && f >= 1 && f < 2958466 && f != math.Trunc(f) {
				if d, ok := excelSerialDate(strconv.FormatFloat(math.Trunc(f), 'f', 0, 64)); ok {
					return d, "", "date-time " + raw + " read as " + d + ": the time of day was set aside"
				}
			}
			return v, msg, ""
		}
		if d, note, bad := lenientDate(raw); bad == "" {
			return d, "", note
		}
	case kMoney:
		if p, note, ok := lenientAmount(raw); ok {
			return fmtMoney(p), "", note
		}
	case kQty:
		if p, note, ok := lenientAmount(raw); ok && p >= 0 {
			s := fmtMoney(p)
			s = strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
			return s, "", note
		}
	}
	return v, msg, ""
}

// normCell validates and normalises one cell according to its column spec,
// exactly. readSheet reads through normCellNote, which is lenient.
func normCell(c colSpec, x xcell) (string, string) {
	if x.Formula {
		return "", "formulas are not accepted; paste values only"
	}
	if x.Error {
		return "", "cell contains a spreadsheet error value"
	}
	v := strings.TrimSpace(x.V)
	if v == "" {
		return "", ""
	}
	switch c.Kind {
	case kText:
		max := 300
		switch c.Name {
		case "remarks", "address", "permanent_address", "notice_by", "witnesses", "death_details", "child_survives_details", "laid_off":
			max = 1000
		}
		t, ok := cleanText(v, max)
		if !ok {
			return "", fmt.Sprintf("text must be plain (no control characters) and at most %d characters", max)
		}
		return t, ""
	case kMoney:
		if x.Numeric {
			var ok bool
			if v, ok = numericToDecimal(v); !ok {
				return "", "not a number"
			}
			// Excel stores 15000.67 as a float. Round to 2 places so
			// 15000.6700000001 is accepted as 15000.67.
			if f, err := strconv.ParseFloat(v, 64); err == nil && !math.IsInf(f, 0) && !math.IsNaN(f) {
				v = strconv.FormatFloat(math.Round(f*100)/100, 'f', 2, 64)
			}
		}
		p, err := parseMoney(v)
		if err != nil {
			return "", "money must be an exact decimal with at most 2 decimal places (e.g. 15000.00)"
		}
		return fmtMoney(p), ""
	case kQty, kInt:
		if x.Numeric {
			var ok bool
			if v, ok = numericToDecimal(v); !ok {
				return "", "not a number"
			}
		}
		if c.Kind == kInt {
			if n, err := strconv.Atoi(v); err != nil || n < 0 {
				return "", "must be a non-negative whole number"
			}
			return v, ""
		}
		p, err := parseMoney(v)
		if err != nil || (p < 0 && !signedLeaveBalance(c.Name)) {
			return "", "must be a non-negative number with at most 2 decimal places"
		}
		s := fmtMoney(p)
		s = strings.TrimSuffix(strings.TrimRight(s, "0"), ".")
		return s, ""
	case kDate:
		return parseDateCell(xcell{V: v, Numeric: x.Numeric}) // input_dates.go
	case kPeriod:
		if x.Numeric {
			d, ok := excelSerialDate(v)
			if !ok {
				return "", "not a valid month"
			}
			return d[:7], ""
		}
		if !validPeriod(v) {
			return "", "period must be YYYY-MM"
		}
		return v, ""
	case kEnum:
		if c.Name == "gratuity_forms_filed" {
			switch strings.ToLower(v) {
			case "yes", "true":
				v = "Y"
			case "no", "false":
				v = "N"
			}
		}
		if c.Name == "state" {
			if st, ok := canonicalState(v); ok {
				return st, ""
			}
		}
		for _, e := range c.Enum {
			if strings.EqualFold(e, v) {
				return e, ""
			}
		}
		if c.Name == "state" {
			return "", "unknown state or union territory"
		}
		return "", "must be one of: " + strings.Join(c.Enum, ", ")
	case kTime:
		if x.Numeric {
			f, err := strconv.ParseFloat(v, 64)
			if err != nil || f < 0 || f >= 1 {
				return "", "time must be HH:MM"
			}
			m := int(f*24*60 + 0.5)
			return fmt.Sprintf("%02d:%02d", m/60, m%60), ""
		}
		if len(v) != 5 || v[2] != ':' {
			return "", "time must be HH:MM"
		}
		h, err1 := strconv.Atoi(v[:2])
		mi, err2 := strconv.Atoi(v[3:])
		if err1 != nil || err2 != nil || h > 23 || mi > 59 {
			return "", "time must be HH:MM"
		}
		return v, ""
	case kMasked:
		t, ok := cleanText(v, 40)
		if !ok {
			return "", "text must be plain and at most 40 characters"
		}
		digits := 0
		for _, r := range t {
			if r >= '0' && r <= '9' {
				digits++
			}
		}
		if digits > 4 {
			return "", "must be masked: at most the last 4 digits may be visible (e.g. XXXX XXXX 1234)"
		}
		return t, ""
	case kTimeRange:
		in, out, ok := strings.Cut(strings.ReplaceAll(v, " ", ""), "-")
		if !ok || !validHHMM(in) || !validHHMM(out) {
			return "", "time in-out must be HH:MM-HH:MM (e.g. 09:00-18:00)"
		}
		return in + "-" + out, ""
	case kAtt:
		return workforce.NormaliseAttendance(v)
	case kList:
		var out []string
		for _, p := range strings.FieldsFunc(v, func(r rune) bool { return r == ';' || r == ',' }) {
			p = strings.ToLower(strings.TrimSpace(p))
			if p == "" {
				continue
			}
			vals := []string{p}
			if !contains(c.Enum, p) {
				var alias []string
				if c.Name == "establishment_types" {
					alias = establishmentTypeAlias(p) // "S&E" → shop;commercial
				}
				if alias == nil {
					msg := "unknown value " + quote(p) + "; accepted: " + strings.Join(c.Enum, ", ")
					if c.Name == "establishment_types" {
						msg += ". " + establishmentHint
					}
					return "", msg
				}
				vals = alias
			}
			for _, p := range vals {
				if !contains(out, p) {
					out = append(out, p)
				}
			}
		}
		if len(out) == 0 {
			return "", "at least one value is required"
		}
		return strings.Join(out, ";"), ""
	}
	return v, ""
}

// sheetRecords maps header names to columns and yields normalised rows.
// rowNo is the 1-based spreadsheet row.
type sheetRow struct {
	rowNo int
	vals  map[string]string
}

func readSheet(sh sheetSpec, raw rawSheet, el *errList) []sheetRow {
	if len(raw.rows) == 0 {
		el.add(sh.Name, 1, "", "header row is missing")
		return nil
	}
	colIdx := map[string]int{}
	for i, h := range raw.rows[0] {
		if h.Formula {
			el.add(sh.Name, 1, colName(i), "formulas are not accepted in the header")
			continue
		}
		name := strings.ToLower(strings.TrimSpace(h.V))
		if name == "" {
			continue
		}
		if sh.col(name) < 0 {
			el.add(sh.Name, 1, name, "unknown column %q", h.V)
			continue
		}
		if _, dup := colIdx[name]; dup {
			el.add(sh.Name, 1, name, "duplicate column")
			continue
		}
		colIdx[name] = i
	}
	for _, c := range sh.Cols {
		if _, ok := colIdx[c.Name]; !ok && c.Req == "required" {
			if structuralColumn(sh.Name, c.Name) {
				el.add(sh.Name, 1, c.Name, "required column is missing")
			} else {
				el.note(sh.Name, 1, c.Name, "column %s is not in the file; treated as not supplied", c.Name)
			}
		}
	}
	var out []sheetRow
	for r := 1; r < len(raw.rows); r++ {
		row := raw.rows[r]
		empty := true
		for _, x := range row {
			if strings.TrimSpace(x.V) != "" || x.Formula {
				empty = false
				break
			}
		}
		if empty {
			continue
		}
		vals := map[string]string{}
		errored := map[string]bool{}
		for i, x := range row {
			if strings.TrimSpace(x.V) == "" && !x.Formula && !x.Error {
				continue
			}
			var spec colSpec
			name := ""
			for n, idx := range colIdx {
				if idx == i {
					name = n
				}
			}
			if name == "" {
				el.add(sh.Name, r+1, colName(i), "value in a column without a recognised header")
				continue
			}
			spec = sh.Cols[sh.col(name)]
			if optionalEventSheet[sh.Name] && !keyTargets[name] && !x.Formula && !x.Error && isNAValue(x.V) {
				continue // "N/A" on an accident row means no value
			}
			halfMarked := false
			if spec.HalfDay && !x.Numeric {
				if rest, half := splitHalfDay(x.V); half {
					x.V = rest
					vals[name+halfDaySuffix] = "1"
					halfMarked = true
				}
			}
			v, msg, note := normCellNote(spec, x)
			if msg != "" {
				errored[name] = true
				// A formula or error cell has no value to keep, and an unmasked
				// identifier must never be stored: those still reject the file.
				if structuralColumn(sh.Name, name) || x.Formula || x.Error || strings.HasSuffix(name, "_masked") {
					el.add(sh.Name, r+1, name, "%s", msg)
				} else {
					el.note(sh.Name, r+1, name, "value %s not read: %s; treated as not supplied", strconvQuote(strings.TrimSpace(x.V)), msg)
				}
				continue
			}
			if note != "" {
				el.note(sh.Name, r+1, name, "%s", note)
			}
			if halfMarked {
				el.note(sh.Name, r+1, name, "half-day marker recorded after the date (the day counts as half a day)")
			}
			vals[name] = v
		}
		for _, c := range sh.Cols {
			// one message per cell: a value that failed its format check
			// is not also reported as missing
			if c.Req == "required" && vals[c.Name] == "" && !errored[c.Name] {
				if _, present := colIdx[c.Name]; present {
					switch {
					case c.Name == "location_name":
						// placed by parseUploadFor: a remote person stays on the
						// establishment that keeps their records
					case structuralColumn(sh.Name, c.Name):
						el.add(sh.Name, r+1, c.Name, "required value is missing")
					default:
						el.note(sh.Name, r+1, c.Name, "value is missing; treated as not supplied")
					}
				}
			}
		}
		out = append(out, sheetRow{rowNo: r + 1, vals: vals})
	}
	return out
}
