// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Package statfiles parses the statutory contribution files (EPFO ECR 2.0,
// ESIC monthly contribution upload) and reconciles them per worker with
// wage records. It was extracted from contractor compliance (workstream Y)
// so that Records and the reconciliation service share one implementation.
//
//   - EPFO ECR 2.0 text file: one member per line, eleven fields separated
//     by "#~#" in this order: UAN, member name, gross wages, EPF wages, EPS
//     wages, EDLI wages, EPF contribution remitted (employee share), EPS
//     contribution remitted, EPF-EPS difference remitted, NCP days, refund
//     of advances. Amounts are whole rupees.
//   - ESIC monthly contribution file: the portal's upload template with the
//     columns IP Number (10 digits), IP Name, No of Days for which wages
//     paid/payable during the month, Total Monthly Wages, Reason Code for
//     Zero workings days, Last Working Day (XLSX or CSV).
//
// A malformed file is rejected with every problem named by line or row.
package statfiles

import (
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"interim-registers/workforce"
)

// XLSXRows reads the first sheet of a workbook as rows of cell text. The
// caller supplies it, with its own upload checks (macros, size).
type XLSXRows func([]byte) ([][]string, error)

// ErrRejectedUpload marks an XLSXRows error whose message is shown as is.
var ErrRejectedUpload = errors.New("rejected upload")

const (
	FormatECR     = "epfo_ecr_2"
	FormatESIC    = "esic_mc"
	MaxBytes      = 5 << 20
	maxMembers    = 20000
	maxErrors     = 50
	ecrFieldCount = 11
	ecrFieldSep   = "#~#"
	maxDays       = 31
	maskVisible   = 4
)

// Member is one member line of a statutory file. Amounts in paise.
type Member struct {
	ID       string `json:"id"` // UAN or IP number
	Name     string `json:"name"`
	Gross    int64  `json:"gross"`
	Wages    int64  `json:"wages"` // EPF wages or ESIC total monthly wages
	EPSWages int64  `json:"eps_wages,omitempty"`
	EE       int64  `json:"employee_share"`        // ECR: EPF remitted; ESIC: computed at the employee rate when known
	ER       int64  `json:"employer_share"`        // ECR: EPS + EPF-EPS difference; ESIC: computed at the employer rate when known
	Days     int    `json:"days,omitempty"`        // ESIC: days paid; ECR: not given (NCP days below)
	NCPDays  int    `json:"ncp_days,omitempty"`    // ECR
	Refund   int64  `json:"refund,omitempty"`      // ECR refund of advances
	ZeroCode string `json:"zero_reason,omitempty"` // ESIC reason code for zero days
	LastDay  string `json:"last_working_day,omitempty"`
}

// File is a parsed statutory file kept on its document.
type File struct {
	Format   string   `json:"format"`
	FileName string   `json:"file_name"`
	SHA256   string   `json:"sha256"`
	Members  []Member `json:"members"`
	TotalEE  int64    `json:"total_employee"`
	TotalER  int64    `json:"total_employer"`
	RatesAt  string   `json:"rates_as_of,omitempty"` // ESIC: date of the rates used to compute shares
}

var (
	uanRe   = regexp.MustCompile(`^[0-9]{12}$`)
	ipRe    = regexp.MustCompile(`^[0-9]{10}$`)
	rupeeRe = regexp.MustCompile(`^[0-9]{1,10}$`)
)

// problems collects named problems up to a cap.
type problems []string

func (e *problems) add(format string, a ...any) {
	if len(*e) < maxErrors {
		*e = append(*e, fmt.Sprintf(format, a...))
	} else if len(*e) == maxErrors {
		*e = append(*e, "further problems not listed")
	}
}

func MaskID(id string) string {
	if len(id) <= maskVisible {
		return id
	}
	return strings.Repeat("X", len(id)-maskVisible) + id[len(id)-maskVisible:]
}

// ParseECR parses an EPFO ECR 2.0 text file.
func ParseECR(name string, b []byte) (*File, []string) {
	var errs problems
	switch {
	case len(b) == 0:
		return nil, []string{"the ECR file is empty"}
	case len(b) > MaxBytes:
		return nil, []string{fmt.Sprintf("the ECR file is larger than %d MB", MaxBytes>>20)}
	case !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0:
		return nil, []string{"the ECR file is not plain text (ECR 2.0 is a text file with #~# separators)"}
	}
	f := &File{Format: FormatECR, FileName: name, SHA256: sha256Hex(b), Members: []Member{}}
	seen := map[string]int{}
	rupees := func(line int, label, v string) int64 {
		v = strings.TrimSpace(v)
		if !rupeeRe.MatchString(v) {
			errs.add("line %d: %s must be a whole number of rupees (found %q)", line, label, truncate(v, 20))
			return 0
		}
		n, _ := strconv.ParseInt(v, 10, 64)
		return n * 100
	}
	lines := strings.Split(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n")
	for i, raw := range lines {
		ln := i + 1
		if strings.TrimSpace(raw) == "" {
			continue
		}
		if len(f.Members) >= maxMembers {
			errs.add("more than %d members", maxMembers)
			break
		}
		fs := strings.Split(raw, ecrFieldSep)
		if len(fs) != ecrFieldCount {
			errs.add("line %d: expected %d fields separated by %s, found %d", ln, ecrFieldCount, ecrFieldSep, len(fs))
			continue
		}
		m := Member{ID: strings.TrimSpace(fs[0]), Name: strings.TrimSpace(fs[1])}
		if !uanRe.MatchString(m.ID) {
			errs.add("line %d: UAN must be 12 digits", ln)
		} else if p, dup := seen[m.ID]; dup {
			errs.add("line %d: UAN %s already given on line %d", ln, MaskID(m.ID), p)
		} else {
			seen[m.ID] = ln
		}
		if m.Name == "" || utf8.RuneCountInString(m.Name) > 85 {
			errs.add("line %d: member name is required (at most 85 characters)", ln)
		}
		m.Gross = rupees(ln, "gross wages", fs[2])
		m.Wages = rupees(ln, "EPF wages", fs[3])
		m.EPSWages = rupees(ln, "EPS wages", fs[4])
		edli := rupees(ln, "EDLI wages", fs[5])
		m.EE = rupees(ln, "EPF contribution remitted", fs[6])
		eps := rupees(ln, "EPS contribution remitted", fs[7])
		diff := rupees(ln, "EPF-EPS difference remitted", fs[8])
		m.ER = eps + diff
		ncp := strings.TrimSpace(fs[9])
		if n, err := strconv.Atoi(ncp); err != nil || n < 0 || n > maxDays {
			errs.add("line %d: NCP days must be a whole number from 0 to 31", ln)
		} else {
			m.NCPDays = n
		}
		m.Refund = rupees(ln, "refund of advances", fs[10])
		if m.Wages > m.Gross || m.EPSWages > m.Wages || edli > m.Gross {
			errs.add("line %d: EPF, EPS and EDLI wages must not exceed gross wages, and EPS wages not EPF wages", ln)
		}
		f.Members = append(f.Members, m)
		f.TotalEE += m.EE
		f.TotalER += m.ER
	}
	if len(f.Members) == 0 && len(errs) == 0 {
		errs.add("the ECR file has no member lines")
	}
	if len(errs) > 0 {
		return nil, errs
	}
	return f, nil
}

// esicCols are the ESIC monthly contribution template's columns.
var esicCols = []struct{ key, head string }{
	{"ip", "ip number"}, {"name", "ip name"}, {"days", "no of days for which wages paid/payable during the month"},
	{"wages", "total monthly wages"}, {"zero", "reason code for zero workings days"}, {"last", "last working day"},
}

// normHead compares headers without case, spacing or a parenthesised
// note: the portal template's "IP Number (10 Digits)" and "Last Working
// Day( Format DD/MM/YYYY …)" match "ip number" and "last working day".
func normHead(s string) string {
	s = esicParenRe.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(s))), " ")
}

var esicParenRe = regexp.MustCompile(`\([^)]*\)`)

// ParseESIC parses the ESIC monthly contribution file (XLSX through xlsx, or CSV).
// eeRate and erRate are percentages from the governed parameters; nil
// leaves the shares uncomputed (wages and days are still reconciled).
func ParseESIC(name string, b []byte, eeRate, erRate *big.Rat, ratesAt string, xlsx XLSXRows) (*File, []string) {
	var rows [][]string
	switch {
	case len(b) == 0:
		return nil, []string{"the ESIC file is empty"}
	case len(b) > MaxBytes:
		return nil, []string{fmt.Sprintf("the ESIC file is larger than %d MB", MaxBytes>>20)}
	case strings.HasSuffix(strings.ToLower(name), ".xlsx"):
		if xlsx == nil {
			return nil, []string{"the ESIC file could not be read as XLSX"}
		}
		r, err := xlsx(b)
		if err != nil {
			msg := "the ESIC file could not be read as XLSX"
			if errors.Is(err, ErrRejectedUpload) {
				msg = err.Error()
			}
			return nil, []string{msg}
		}
		rows = r
	case strings.HasSuffix(strings.ToLower(name), ".csv"):
		if !utf8.Valid(b) {
			return nil, []string{"the ESIC CSV is not UTF-8 text"}
		}
		cr := csv.NewReader(bytes.NewReader(b))
		cr.FieldsPerRecord = -1
		all, err := cr.ReadAll()
		if err != nil {
			return nil, []string{"the ESIC CSV could not be read: " + err.Error()}
		}
		rows = all
	default:
		return nil, []string{"the ESIC monthly contribution file must be the portal template as .xlsx or .csv"}
	}
	if len(rows) == 0 {
		return nil, []string{"the ESIC file has no header row"}
	}
	idx := map[string]int{}
	for i, h := range rows[0] {
		for _, c := range esicCols {
			if normHead(h) == c.head {
				idx[c.key] = i
			}
		}
	}
	var errs problems
	for _, c := range esicCols[:4] {
		if _, ok := idx[c.key]; !ok {
			errs.add("header: column %q is missing", c.head)
		}
	}
	if len(errs) > 0 {
		return nil, errs
	}
	get := func(r []string, k string) string {
		i, ok := idx[k]
		if !ok || i >= len(r) {
			return ""
		}
		return strings.TrimSpace(r[i])
	}
	f := &File{Format: FormatESIC, FileName: name, SHA256: sha256Hex(b), Members: []Member{}, RatesAt: ratesAt}
	seen := map[string]int{}
	for i, r := range rows[1:] {
		rn := i + 2
		if strings.Join(r, "") == "" {
			continue
		}
		if len(f.Members) >= maxMembers {
			errs.add("more than %d members", maxMembers)
			break
		}
		m := Member{ID: get(r, "ip"), Name: get(r, "name"), ZeroCode: get(r, "zero"), LastDay: get(r, "last")}
		if !ipRe.MatchString(m.ID) {
			errs.add("row %d: IP Number must be 10 digits", rn)
		} else if p, dup := seen[m.ID]; dup {
			errs.add("row %d: IP Number %s already given on row %d", rn, MaskID(m.ID), p)
		} else {
			seen[m.ID] = rn
		}
		if m.Name == "" {
			errs.add("row %d: IP Name is required", rn)
		}
		if n, err := strconv.Atoi(get(r, "days")); err != nil || n < 0 || n > maxDays {
			errs.add("row %d: days paid must be a whole number from 0 to 31", rn)
		} else {
			m.Days = n
		}
		w, err := parseMoney(get(r, "wages"))
		if err != nil || w < 0 {
			errs.add("row %d: Total Monthly Wages must be an amount in rupees (at most 2 decimals)", rn)
		}
		m.Wages, m.Gross = w, w
		if m.Days == 0 && w > 0 {
			errs.add("row %d: wages are given for zero days", rn)
		}
		if m.Days == 0 && m.ZeroCode == "" {
			errs.add("row %d: a reason code is required when days are zero", rn)
		}
		if eeRate != nil && erRate != nil {
			m.EE, m.ER = CeilRupeeShare(w, eeRate), CeilRupeeShare(w, erRate)
		}
		f.Members = append(f.Members, m)
		f.TotalEE += m.EE
		f.TotalER += m.ER
	}
	if len(f.Members) == 0 && len(errs) == 0 {
		errs.add("the ESIC file has no member rows")
	}
	if len(errs) > 0 {
		return nil, errs
	}
	return f, nil
}

// CeilRupeeShare is wages × rate% rounded up to the next rupee, the
// rounding the ESI parameter records (ceil_rupee). Paise in, paise out.
func CeilRupeeShare(wagesPaise int64, ratePct *big.Rat) int64 {
	v := new(big.Rat).Mul(new(big.Rat).SetInt64(wagesPaise), ratePct)
	v.Quo(v, big.NewRat(100*100, 1)) // percent, and paise to rupees
	q := new(big.Int).Quo(v.Num(), v.Denom())
	if new(big.Rat).SetInt(q).Cmp(v) < 0 {
		q.Add(q, big.NewInt(1))
	}
	return q.Int64() * 100
}

// Difference is one per-worker discrepancy between a statutory file and the
// wage records. Amounts are in paise.
type Difference struct {
	Kind     string `json:"kind"` // extra_in_file | no_wage_record | left_out_of_file | mismatch
	Employee string `json:"employee,omitempty"`
	ID       string `json:"id_masked,omitempty"` // UAN or IP number, masked
	Field    string `json:"field,omitempty"`     // employee_share | employer_share | wages | days
	File     int64  `json:"file_value,omitempty"`
	Records  int64  `json:"records_value,omitempty"`
	Message  string `json:"message"`
}

// Reconcile compares a parsed file with the wage records of the workers, per
// worker, and returns the problems found as messages.
func Reconcile(f *File, label string, emps map[string]workforce.Employee, recs map[string]workforce.MonthRecord, tol int64) []string {
	var out []string
	for _, d := range ReconcileDetail(f, label, emps, recs, tol) {
		out = append(out, d.Message)
	}
	return out
}

// ReconcileDetail is Reconcile with each discrepancy's kind, field and values.
func ReconcileDetail(f *File, label string, emps map[string]workforce.Employee, recs map[string]workforce.MonthRecord, tol int64) []Difference {
	var out []Difference
	byID := map[string]string{} // UAN / IP number → employee code
	for code, e := range emps {
		id := e.UAN
		if f.Format == FormatESIC {
			id = e.ESINo
		}
		if id = strings.TrimSpace(id); id != "" {
			byID[id] = code
		}
	}
	inFile := map[string]bool{}
	money := func(s string) int64 {
		p, err := parseMoney(s)
		if err != nil {
			return 0
		}
		return p
	}
	diff := func(a, b int64) bool { return a-b > tol || b-a > tol }
	for _, m := range f.Members {
		code, ok := byID[m.ID]
		if !ok {
			out = append(out, Difference{Kind: "extra_in_file", ID: MaskID(m.ID),
				Message: fmt.Sprintf("%s: %s %s is not a worker of this contract in the wage records", label, idLabel(f), MaskID(m.ID))})
			continue
		}
		inFile[code] = true
		rec, ok := recs[code]
		if !ok {
			out = append(out, Difference{Kind: "no_wage_record", Employee: code, ID: MaskID(m.ID),
				Message: fmt.Sprintf("%s: %s (%s) has no wage record for the month", label, code, MaskID(m.ID))})
			continue
		}
		mis := func(field string, file, records int64, msg string) {
			out = append(out, Difference{Kind: "mismatch", Employee: code, ID: MaskID(m.ID), Field: field, File: file, Records: records, Message: msg})
		}
		switch f.Format {
		case FormatECR:
			if v := money(rec.Deductions["pf"]); diff(m.EE, v) {
				mis("employee_share", m.EE, v, fmt.Sprintf("%s: %s (%s) employee share ₹%s in the ECR, ₹%s deducted in the wage records", label, code, MaskID(m.ID), FmtMoney(m.EE), FmtMoney(v)))
			}
			if rec.Employer["eps"] != "" || rec.Employer["pf_epf"] != "" {
				if v := money(rec.Employer["eps"]) + money(rec.Employer["pf_epf"]); diff(m.ER, v) {
					mis("employer_share", m.ER, v, fmt.Sprintf("%s: %s (%s) employer share ₹%s in the ECR, ₹%s in the wage records", label, code, MaskID(m.ID), FmtMoney(m.ER), FmtMoney(v)))
				}
			}
		case FormatESIC:
			if g := money(rec.Gross); diff(m.Wages, g) {
				mis("wages", m.Wages, g, fmt.Sprintf("%s: %s (%s) wages ₹%s in the ESIC file, ₹%s in the wage records", label, code, MaskID(m.ID), FmtMoney(m.Wages), FmtMoney(g)))
			}
			if d, err := strconv.ParseFloat(or(rec.DaysPayable, rec.DaysWorked), 64); err == nil && int(d+0.5) != m.Days {
				mis("days", int64(m.Days), int64(d+0.5), fmt.Sprintf("%s: %s (%s) %d day(s) in the ESIC file, %s in the wage records", label, code, MaskID(m.ID), m.Days, or(rec.DaysPayable, rec.DaysWorked)))
			}
			if m.EE > 0 && diff(m.EE, money(rec.Deductions["esi"])) {
				mis("employee_share", m.EE, money(rec.Deductions["esi"]), fmt.Sprintf("%s: %s (%s) employee share ₹%s at the ESI rate, ₹%s deducted in the wage records", label, code, MaskID(m.ID), FmtMoney(m.EE), FmtMoney(money(rec.Deductions["esi"]))))
			}
		}
	}
	key := "pf"
	if f.Format == FormatESIC {
		key = "esi"
	}
	codes := make([]string, 0, len(recs))
	for code := range recs {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	for _, code := range codes {
		if rec := recs[code]; !inFile[code] && money(rec.Deductions[key]) > 0 {
			out = append(out, Difference{Kind: "left_out_of_file", Employee: code, Field: key, Records: money(rec.Deductions[key]),
				Message: fmt.Sprintf("%s: %s had %s deducted in the wage records but is not in the file", label, code, strings.ToUpper(key))})
		}
	}
	return out
}

func idLabel(f *File) string {
	if f.Format == FormatESIC {
		return "IP Number"
	}
	return "UAN"
}

func sha256Hex(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

func or(v, d string) string {
	if v == "" {
		return d
	}
	return v
}

var moneyRe = regexp.MustCompile(`^-?[0-9]{1,13}(\.[0-9]{1,2})?$`)

// parseMoney parses an exact decimal rupee string into paise.
func parseMoney(s string) (int64, error) {
	if !moneyRe.MatchString(s) {
		return 0, errors.New("not an exact decimal with at most 2 decimal places")
	}
	neg := strings.HasPrefix(s, "-")
	s = strings.TrimPrefix(s, "-")
	whole, frac, _ := strings.Cut(s, ".")
	for len(frac) < 2 {
		frac += "0"
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil {
		return 0, err
	}
	f, _ := strconv.ParseInt(frac, 10, 64)
	v := w*100 + f
	if neg {
		v = -v
	}
	return v, nil
}

// FmtMoney renders paise as rupees with two decimals.
func FmtMoney(p int64) string {
	neg := p < 0
	if neg {
		p = -p
	}
	s := fmt.Sprintf("%d.%02d", p/100, p%100)
	if neg {
		return "-" + s
	}
	return s
}
