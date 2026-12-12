package platform

// The Records input template: sheets Locations, Employees, Monthly,
// Attendance, Events, Accidents, Maternity, Bonus (+ README). Every column added
// after the first release is optional, and the Accidents, Maternity and Bonus sheets
// are optional, so workbooks made from older templates still upload. The same column specification drives the
// generated template, the README sheet, the upload parser and the dataset →
// workbook export used for round-trip tests.

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"reflect"
	"strconv"
	"strings"
	"time"

	"interim-registers/workforce"
)

type colKind int

const (
	kText colKind = iota
	kMoney
	kQty
	kInt
	kDate
	kPeriod
	kEnum
	kAtt
	kList
	kTime      // HH:MM (24 h); an Excel time fraction is converted
	kMasked    // identifier stored masked: at most 4 digits may be visible
	kTimeRange // time in-out "HH:MM-HH:MM" (24 h)
)

type colSpec struct {
	Name    string
	Req     string // required | conditional | optional
	Kind    colKind
	Enum    []string
	Units   string
	Help    string
	Example string
	HalfDay bool // a date that may carry a half-day marker ("2026-09-03 Half Day"); input_dates.go
}

type sheetSpec struct {
	Name string
	Help string
	Cols []colSpec
}

func (s sheetSpec) col(name string) int {
	for i, c := range s.Cols {
		if c.Name == name {
			return i
		}
	}
	return -1
}

var (
	genders     = []string{"M", "F", "T"}
	yesNo       = []string{"Y", "N"}
	skills      = []string{"unskilled", "semi_skilled", "skilled", "highly_skilled"}
	natures     = []string{"permanent", "temporary", "contract", "apprentice"}
	engagedVia  = []string{"direct", "contractor"}
	rateBases   = []string{"monthly", "daily", "piece"}
	payModes    = []string{"bank_transfer", "cheque", "cash", "upi"}
	eventTypes  = []string{"fine", "damage", "advance"}
	attCodes    = []string{"P", "A", "L", "WO", "H", "HD"}
	wageKinds   = []string{"monthly", "fortnightly", "weekly", "daily", "piece_rated"}
	rateColumns = []struct{ col, key string }{{"rate_basic", "basic"}, {"rate_da", "da"}, {"rate_allowances", "allowances"}}
	// leaveAccountColumns: leave account by type (EL uses leave_opening / leave_earned / leave_closing).
	leaveAccountColumns = []struct{ col, typ, field string }{
		{"leave_cl_opening", "CL", "opening"}, {"leave_cl_earned", "CL", "earned"}, {"leave_cl_closing", "CL", "closing"},
		{"leave_sl_opening", "SL", "opening"}, {"leave_sl_earned", "SL", "earned"}, {"leave_sl_closing", "SL", "closing"},
		{"leave_other_opening", "other", "opening"}, {"leave_other_earned", "other", "earned"}, {"leave_other_closing", "other", "closing"}}
	leaveColumns = []struct{ col, key string }{{"leave_el", "EL"}, {"leave_cl", "CL"}, {"leave_sl", "SL"}, {"leave_ml", "ML"}, {"leave_other", "other"}}
	locRegCols   = []struct{ col, key string }{{"reg_se", "se"}, {"reg_factory_licence", "factory_licence"}, {"reg_clra_licence", "clra_licence"}, {"reg_pf_code", "pf_code"}, {"reg_esi_code", "esi_code"}, {"reg_pe_site_code", "pe_site_code"}, {"reg_lin", "lin"}}
)

var inputSheets = buildInputSheets()

var uanRe = func(s string) bool {
	if len(s) != 12 {
		return false
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func locationByID(pu *parsedUpload, existing []workforce.Location, id string) workforce.Location {
	if strings.HasPrefix(id, "new:") {
		n, _ := strconv.Atoi(strings.TrimPrefix(id, "new:"))
		if n >= 0 && n < len(pu.newLocs) {
			return pu.newLocs[n]
		}
	}
	for _, l := range existing {
		if l.ID == id {
			return l
		}
	}
	return workforce.Location{}
}

func employeeByCode(pu *parsedUpload, code string) workforce.Employee {
	for _, e := range pu.employees {
		if e.Code == code {
			return e
		}
	}
	return workforce.Employee{}
}

// leaveDates lists every calendar date from start to end, inclusive.
// A date that is not a real day is omitted by time.Parse failing.
func leaveDates(from, to string) []string {
	a, err1 := time.Parse("2006-01-02", from)
	b, err2 := time.Parse("2006-01-02", to)
	if err1 != nil || err2 != nil || b.Before(a) {
		return nil
	}
	var out []string
	for d := a; !d.After(b) && len(out) <= 366; d = d.AddDate(0, 0, 1) {
		out = append(out, d.Format("2006-01-02"))
	}
	return out
}

// parseUpload validates raw sheets and builds locations, employees and
// months. existing are the org's current locations. csvMonthly is true for
// a Monthly-only CSV upload.
func parseUpload(raw map[string]rawSheet, existing []workforce.Location, sourceTag string, csvMonthly bool) (*parsedUpload, []uploadError) {
	return parseUploadFor(raw, existing, "", sourceTag, csvMonthly)
}

// parseUploadFor parses an upload made in client (entity) ctxEntity: new
// locations of the file are created in it. Employee codes are unique per
// client: two clients may each have an employee "001", and a pay row finds
// its employee within the client of the row's location.
func parseUploadFor(raw map[string]rawSheet, existing []workforce.Location, ctxEntity, sourceTag string, csvMonthly bool) (*parsedUpload, []uploadError) {
	return parseUploadScoped(raw, existing, nil, ctxEntity, sourceTag, csvMonthly)
}

// splitByScope separates the org's locations the caller may load records
// for from those outside its access (another client while a client is
// active, or a location user's other places).
func splitByScope(a *authCtx, all []workforce.Location) (in, out []workforce.Location) {
	if !a.scoped() {
		return all, nil
	}
	for _, l := range all {
		if a.inScope(l.ID) {
			in = append(in, l)
		} else {
			out = append(out, l)
		}
	}
	return in, out
}

// parseUploadScoped is parseUploadFor where existing holds only the
// locations in the caller's scope and outside the others. A name that is
// only a place outside the scope does not resolve to it (that used to end
// in 403 out_of_scope for the whole upload): the Locations sheet creates the
// place in the upload's client, and a row naming it without that is refused
// with the reason.
func parseUploadScoped(raw map[string]rawSheet, existing, outside []workforce.Location, ctxEntity, sourceTag string, csvMonthly bool) (pu *parsedUpload, errs []uploadError) {
	pu, errs = parseUploadScopedRows(raw, existing, outside, ctxEntity, sourceTag, csvMonthly)
	// Team gaps item 7: a contractor site without its principal employer or
	// contractor is a warning on an accepted upload, never a refusal.
	errs = contractorSiteAdvisories(raw, pu, errs)
	return pu, errs
}

// csvToRaw reads a Monthly-only CSV into a raw sheet. Cells that start with
// "=" are treated as formulas and rejected.
func csvToRaw(data []byte) (rawSheet, error) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	r := csv.NewReader(bytes.NewReader(data))
	r.FieldsPerRecord = -1
	r.LazyQuotes = false
	var rows [][]xcell
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return rawSheet{}, fmt.Errorf("invalid CSV: %v", err)
		}
		if len(rows) >= xlsxMaxRows {
			return rawSheet{}, fmt.Errorf("more than %d rows", xlsxMaxRows)
		}
		if len(rec) > xlsxMaxCols {
			return rawSheet{}, fmt.Errorf("more than %d columns", xlsxMaxCols)
		}
		row := make([]xcell, len(rec))
		for i, v := range rec {
			row[i] = xcell{V: v, Formula: strings.HasPrefix(strings.TrimSpace(v), "=")}
		}
		rows = append(rows, row)
	}
	return rawSheet{name: "Monthly", rows: rows}, nil
}

// structValues returns the non-empty string fields of a flat struct keyed by
// json name (used for the Accidents and Maternity sheets, whose column names
// are the json names).
func structValues(v any) map[string]string {
	out := map[string]string{}
	rv := reflect.ValueOf(v)
	rt := rv.Type()
	for i := 0; i < rt.NumField(); i++ {
		name := strings.Split(rt.Field(i).Tag.Get("json"), ",")[0]
		if rt.Field(i).Type.Kind() == reflect.String && name != "" {
			if s := rv.Field(i).String(); s != "" {
				out[name] = s
			}
		}
	}
	return out
}

// setStructValues sets the string fields of *p whose json name is a key of
// vals and that are still empty.
func setStructValues(p any, vals map[string]string) {
	rv := reflect.ValueOf(p).Elem()
	rt := rv.Type()
	for i := 0; i < rt.NumField(); i++ {
		name := strings.Split(rt.Field(i).Tag.Get("json"), ",")[0]
		if rt.Field(i).Type.Kind() != reflect.String || name == "" || rv.Field(i).String() != "" {
			continue
		}
		if x, ok := vals[name]; ok {
			rv.Field(i).SetString(x)
		}
	}
}

// validHHMM reports whether s is a 24-hour time HH:MM.
func validHHMM(s string) bool {
	if len(s) != 5 || s[2] != ':' {
		return false
	}
	h, err1 := strconv.Atoi(s[:2])
	m, err2 := strconv.Atoi(s[3:])
	return err1 == nil && err2 == nil && h >= 0 && h <= 23 && m >= 0 && m <= 59
}

// validAccountingYear reports whether s is "YYYY-YY" with consecutive years.
func validAccountingYear(s string) bool {
	if len(s) != 7 || s[4] != '-' {
		return false
	}
	y, err1 := strconv.Atoi(s[:4])
	n, err2 := strconv.Atoi(s[5:])
	return err1 == nil && err2 == nil && n == (y+1)%100
}

type locUpdate struct {
	Registrations map[string]string
	MWZone        string
}

// applyLocationUpdates writes the registration numbers and MW zones an
// upload supplied for existing locations. A scoped user may update only
// locations in its scope.
func (s *Server) applyLocationUpdates(a *authCtx, pu *parsedUpload) *apiError {
	for _, id := range sortedKeys(pu.locUpdates) {
		if a.scoped() && !a.inScope(id) {
			return errOutOfScope
		}
	}
	for _, id := range sortedKeys(pu.locUpdates) {
		up := pu.locUpdates[id]
		l, err := s.repo.Location(a.Org.ID, id)
		if err != nil {
			return repoErr(err)
		}
		if len(up.Registrations) > 0 && l.Registrations == nil {
			l.Registrations = map[string]string{}
		}
		for k, v := range up.Registrations {
			l.Registrations[k] = v
		}
		if up.MWZone != "" {
			l.MWZone = up.MWZone
		}
		if err := s.repo.PutLocation(l); err != nil {
			return repoErr(err)
		}
		if err := s.syncProfileMWZone(a.Org.ID, l); err != nil { // profile and location keep one zone
			return repoErr(err)
		}
	}
	return nil
}
