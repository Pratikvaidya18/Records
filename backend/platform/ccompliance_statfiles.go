// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Statutory contribution files for contractor compliance (workstream Y).
// The owner's rule is that PF and ESI amounts come from the statutory files
// themselves, never from typed figures:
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
// The parsed members are kept on the document and reconciled per worker
// (UAN or IP number) against the wage records of the contract's workers.

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"interim-registers/workforce"
)

const (
	ccFormatECR       = "epfo_ecr_2"
	ccFormatESIC      = "esic_mc"
	ccStatMaxBytes    = 5 << 20
	ccStatMaxMembers  = 20000
	ccStatMaxErrors   = 50
	ccECRFieldCount   = 11
	ccECRFieldSep     = "#~#"
	ccESICMaxDays     = 31
	ccStatMaskVisible = 4
)

// CCStatMember is one member line of a statutory file. Amounts in paise.
type CCStatMember struct {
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

// CCStatFile is a parsed statutory file kept on its document.
type CCStatFile struct {
	Format   string         `json:"format"`
	FileName string         `json:"file_name"`
	SHA256   string         `json:"sha256"`
	Members  []CCStatMember `json:"members"`
	TotalEE  int64          `json:"total_employee"`
	TotalER  int64          `json:"total_employer"`
	RatesAt  string         `json:"rates_as_of,omitempty"` // ESIC: date of the rates used to compute shares
}

var (
	ccUANRe   = regexp.MustCompile(`^[0-9]{12}$`)
	ccIPRe    = regexp.MustCompile(`^[0-9]{10}$`)
	ccRupeeRe = regexp.MustCompile(`^[0-9]{1,10}$`)
)

// ccStatErrors collects named problems up to a cap.
type ccStatErrors []string

func (e *ccStatErrors) add(format string, a ...any) {
	if len(*e) < ccStatMaxErrors {
		*e = append(*e, fmt.Sprintf(format, a...))
	} else if len(*e) == ccStatMaxErrors {
		*e = append(*e, "further problems not listed")
	}
}

func ccMaskID(id string) string {
	if len(id) <= ccStatMaskVisible {
		return id
	}
	return strings.Repeat("X", len(id)-ccStatMaskVisible) + id[len(id)-ccStatMaskVisible:]
}

// ccParseECR parses an EPFO ECR 2.0 text file.
func ccParseECR(name string, b []byte) (*CCStatFile, []string) {
	var errs ccStatErrors
	switch {
	case len(b) == 0:
		return nil, []string{"the ECR file is empty"}
	case len(b) > ccStatMaxBytes:
		return nil, []string{fmt.Sprintf("the ECR file is larger than %d MB", ccStatMaxBytes>>20)}
	case !utf8.Valid(b) || bytes.IndexByte(b, 0) >= 0:
		return nil, []string{"the ECR file is not plain text (ECR 2.0 is a text file with #~# separators)"}
	}
	f := &CCStatFile{Format: ccFormatECR, FileName: sanitizeName(name), SHA256: sha256Hex(b), Members: []CCStatMember{}}
	seen := map[string]int{}
	rupees := func(line int, label, v string) int64 {
		v = strings.TrimSpace(v)
		if !ccRupeeRe.MatchString(v) {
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
		if len(f.Members) >= ccStatMaxMembers {
			errs.add("more than %d members", ccStatMaxMembers)
			break
		}
		fs := strings.Split(raw, ccECRFieldSep)
		if len(fs) != ccECRFieldCount {
			errs.add("line %d: expected %d fields separated by %s, found %d", ln, ccECRFieldCount, ccECRFieldSep, len(fs))
			continue
		}
		m := CCStatMember{ID: strings.TrimSpace(fs[0]), Name: strings.TrimSpace(fs[1])}
		if !ccUANRe.MatchString(m.ID) {
			errs.add("line %d: UAN must be 12 digits", ln)
		} else if p, dup := seen[m.ID]; dup {
			errs.add("line %d: UAN %s already given on line %d", ln, ccMaskID(m.ID), p)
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
		if n, err := strconv.Atoi(ncp); err != nil || n < 0 || n > ccESICMaxDays {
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

// ccESICCols are the ESIC monthly contribution template's columns.
var ccESICCols = []struct{ key, head string }{
	{"ip", "ip number"}, {"name", "ip name"}, {"days", "no of days for which wages paid/payable during the month"},
	{"wages", "total monthly wages"}, {"zero", "reason code for zero workings days"}, {"last", "last working day"},
}

func ccNormHead(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(s))), " ")
}

// ccParseESIC parses the ESIC monthly contribution file (XLSX or CSV).
// eeRate and erRate are percentages from the governed parameters; nil
// leaves the shares uncomputed (wages and days are still reconciled).
func ccParseESIC(name string, b []byte, eeRate, erRate *big.Rat, ratesAt string, lim ...xlsxLimitSet) (*CCStatFile, []string) {
	var rows [][]string
	switch {
	case len(b) == 0:
		return nil, []string{"the ESIC file is empty"}
	case len(b) > ccStatMaxBytes:
		return nil, []string{fmt.Sprintf("the ESIC file is larger than %d MB", ccStatMaxBytes>>20)}
	case strings.HasSuffix(strings.ToLower(name), ".xlsx"):
		if _, err := hDetectKind(name, b); err != nil {
			return nil, []string{err.Error()}
		}
		book, err := readXLSX(b, lim...)
		if err != nil || len(book.Order) == 0 {
			return nil, []string{"the ESIC file could not be read as XLSX"}
		}
		for _, r := range book.Sheets[book.Order[0]] {
			var vs []string
			for _, c := range r {
				vs = append(vs, c.V)
			}
			rows = append(rows, vs)
		}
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
		for _, c := range ccESICCols {
			if ccNormHead(h) == c.head {
				idx[c.key] = i
			}
		}
	}
	var errs ccStatErrors
	for _, c := range ccESICCols[:4] {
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
	f := &CCStatFile{Format: ccFormatESIC, FileName: sanitizeName(name), SHA256: sha256Hex(b), Members: []CCStatMember{}, RatesAt: ratesAt}
	seen := map[string]int{}
	for i, r := range rows[1:] {
		rn := i + 2
		if strings.Join(r, "") == "" {
			continue
		}
		if len(f.Members) >= ccStatMaxMembers {
			errs.add("more than %d members", ccStatMaxMembers)
			break
		}
		m := CCStatMember{ID: get(r, "ip"), Name: get(r, "name"), ZeroCode: get(r, "zero"), LastDay: get(r, "last")}
		if !ccIPRe.MatchString(m.ID) {
			errs.add("row %d: IP Number must be 10 digits", rn)
		} else if p, dup := seen[m.ID]; dup {
			errs.add("row %d: IP Number %s already given on row %d", rn, ccMaskID(m.ID), p)
		} else {
			seen[m.ID] = rn
		}
		if m.Name == "" {
			errs.add("row %d: IP Name is required", rn)
		}
		if n, err := strconv.Atoi(get(r, "days")); err != nil || n < 0 || n > ccESICMaxDays {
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
			m.EE, m.ER = ccCeilRupeeShare(w, eeRate), ccCeilRupeeShare(w, erRate)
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

// ccCeilRupeeShare is wages × rate% rounded up to the next rupee, the
// rounding the ESI parameter records (ceil_rupee). Paise in, paise out.
func ccCeilRupeeShare(wagesPaise int64, ratePct *big.Rat) int64 {
	v := new(big.Rat).Mul(new(big.Rat).SetInt64(wagesPaise), ratePct)
	v.Quo(v, big.NewRat(100*100, 1)) // percent, and paise to rupees
	q := new(big.Int).Quo(v.Num(), v.Denom())
	if new(big.Rat).SetInt(q).Cmp(v) < 0 {
		q.Add(q, big.NewInt(1))
	}
	return q.Int64() * 100
}

// ccESIRates reads the ESI contribution rates in force on date from the
// governed parameters; ok is false when the engine does not list them.
func (s *Server) ccESIRates(date string) (ee, er *big.Rat, ok bool) {
	pl, has := s.comp.(ParamLister)
	if !has {
		return nil, nil, false
	}
	for _, p := range pl.Parameters(date) {
		r, valid := new(big.Rat).SetString(p.Value)
		if !valid {
			continue
		}
		switch p.Key {
		case "esi.employee_rate":
			ee = r
		case "esi.employer_rate":
			er = r
		}
	}
	return ee, er, ee != nil && er != nil
}

// ccReconcileStat compares a parsed file with the wage records of the
// contract's workers, per worker. It returns the problems found.
func ccReconcileStat(f *CCStatFile, label string, emps map[string]workforce.Employee, recs map[string]workforce.MonthRecord, tol int64) []string {
	var out []string
	byID := map[string]string{} // UAN / IP number → employee code
	for code, e := range emps {
		id := e.UAN
		if f.Format == ccFormatESIC {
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
			out = append(out, fmt.Sprintf("%s: %s %s is not a worker of this contract in the wage records", label, ccIDLabel(f), ccMaskID(m.ID)))
			continue
		}
		inFile[code] = true
		rec, ok := recs[code]
		if !ok {
			out = append(out, fmt.Sprintf("%s: %s (%s) has no wage record for the month", label, code, ccMaskID(m.ID)))
			continue
		}
		switch f.Format {
		case ccFormatECR:
			if v := money(rec.Deductions["pf"]); diff(m.EE, v) {
				out = append(out, fmt.Sprintf("%s: %s (%s) employee share ₹%s in the ECR, ₹%s deducted in the wage records", label, code, ccMaskID(m.ID), fmtMoney(m.EE), fmtMoney(v)))
			}
			if rec.Employer["eps"] != "" || rec.Employer["pf_epf"] != "" {
				if v := money(rec.Employer["eps"]) + money(rec.Employer["pf_epf"]); diff(m.ER, v) {
					out = append(out, fmt.Sprintf("%s: %s (%s) employer share ₹%s in the ECR, ₹%s in the wage records", label, code, ccMaskID(m.ID), fmtMoney(m.ER), fmtMoney(v)))
				}
			}
		case ccFormatESIC:
			if g := money(rec.Gross); diff(m.Wages, g) {
				out = append(out, fmt.Sprintf("%s: %s (%s) wages ₹%s in the ESIC file, ₹%s in the wage records", label, code, ccMaskID(m.ID), fmtMoney(m.Wages), fmtMoney(g)))
			}
			if d, err := strconv.ParseFloat(ccOr(rec.DaysPayable, rec.DaysWorked), 64); err == nil && int(d+0.5) != m.Days {
				out = append(out, fmt.Sprintf("%s: %s (%s) %d day(s) in the ESIC file, %s in the wage records", label, code, ccMaskID(m.ID), m.Days, ccOr(rec.DaysPayable, rec.DaysWorked)))
			}
			if m.EE > 0 && diff(m.EE, money(rec.Deductions["esi"])) {
				out = append(out, fmt.Sprintf("%s: %s (%s) employee share ₹%s at the ESI rate, ₹%s deducted in the wage records", label, code, ccMaskID(m.ID), fmtMoney(m.EE), fmtMoney(money(rec.Deductions["esi"]))))
			}
		}
	}
	key := "pf"
	if f.Format == ccFormatESIC {
		key = "esi"
	}
	codes := make([]string, 0, len(recs))
	for code := range recs {
		codes = append(codes, code)
	}
	sort.Strings(codes)
	for _, code := range codes {
		if rec := recs[code]; !inFile[code] && money(rec.Deductions[key]) > 0 {
			out = append(out, fmt.Sprintf("%s: %s had %s deducted in the wage records but is not in the file", label, code, strings.ToUpper(key)))
		}
	}
	return out
}

func ccIDLabel(f *CCStatFile) string {
	if f.Format == ccFormatESIC {
		return "IP Number"
	}
	return "UAN"
}
