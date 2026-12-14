package statutory

import (
	"reflect"
	"regexp"
	"strconv"
	"strings"

	"interim-registers/library"
	"interim-registers/workforce"
)

// Row modes.
const (
	modeEmployee  = "employee"
	modeOvertime  = "overtime"
	modeBlank     = "blank"
	modeForm      = "form"          // no columns: one labelled form (card/slip) per employee
	modeEvent     = "event:"        // + fines | damages | advances
	modeAccident  = "accident"      // one row per Accident (acc.* columns)
	modeMatern    = "maternity"     // one row per month record carrying a MaternityCase (mat.* columns)
	modeCategory  = "category"      // one row per skill category (calc.count_men / calc.count_women columns)
	modeEstablish = "establishment" // establishment-level register (establishment.go): one row of establishment particulars
)

// blankByDesign mirrors library.BlankByDesign: a column filled by hand on the
// printed register; rendered blank and never reported as a missing fact.
const blankByDesign = "blank_by_design"

// blankRows is the number of ruled empty rows printed when a request carries
// no employees or months (a blank specimen of the format).
const blankRows = 12

type headerVal struct {
	Label, Value, Binding, Cell string
}

// docModel is the resolved register: everything the PDF and XLSX writers
// need, computed once so both outputs carry identical values.
type docModel struct {
	Entry     workforce.FormatEntry
	Columns   []workforce.Column
	Header    []headerVal
	Rows      [][]string // [row][column] exact values, "" = blank
	RowRef    []string   // employee code per row ("" for blank rows)
	Money     []bool     // per column
	Totals    []string   // per column, nil when no totals row
	Mode      string
	EmptyNote string // printed in place of rows when a register has no entries
	Missing   []workforce.MissingFact
	Unknown   []string // bindings the renderer does not understand
	Withheld  []string // money columns whose total is withheld because a value is missing
	PeriodTxt string
	DaysInMon int
	Cards     [][]headerVal // form mode: resolved fields per card
	CardRef   []string      // form mode: employee code per card
	Setup     PageSetup     // builder page setup (pagesetup.go); zero = defaults
	Sections  []section     // per-worker pages (establishment.go): one section per worker, nil otherwise
}

// section is one worker's part of a per-worker register: their rows start
// at Start (up to the next section) and print under their own header block.
type section struct {
	Start  int
	Header []headerVal
	Ref    string
}

var (
	periodRe  = regexp.MustCompile(`^(\d{4})-(0[1-9]|1[0-2])$`)
	decimalRe = regexp.MustCompile(`^-?\d+(\.\d+)?$`)
	attDayRe  = regexp.MustCompile(`^att\.day:([1-9]|[12][0-9]|3[01])$`)
	attTimeRe = regexp.MustCompile(`^att\.(in|out):([1-9]|[12][0-9]|3[01])$`)
)

func isNumeric(s string) bool { return decimalRe.MatchString(s) }

// jsonField returns the string field of struct v whose json name is name.
func jsonField(v any, name string) (string, bool) {
	rv := reflect.Indirect(reflect.ValueOf(v))
	if !rv.IsValid() || rv.Kind() != reflect.Struct {
		return "", false
	}
	rt := rv.Type()
	for i := 0; i < rt.NumField(); i++ {
		tag := strings.Split(rt.Field(i).Tag.Get("json"), ",")[0]
		if tag != name {
			continue
		}
		switch rt.Field(i).Type.Kind() {
		case reflect.String:
			return rv.Field(i).String(), true
		case reflect.Int, reflect.Int64, reflect.Int32:
			// e.g. loc.headcount; 0 means not supplied (never printed as zero).
			if n := rv.Field(i).Int(); n != 0 {
				return strconv.FormatInt(n, 10), true
			}
			return "", true
		}
	}
	return "", false
}

func isMoneyBinding(b string) bool {
	switch {
	case strings.HasPrefix(b, "earn."), strings.HasPrefix(b, "deduct."):
		return true
	case strings.HasPrefix(b, "event.") && strings.HasSuffix(b, ".amount"):
		return true
	}
	if strings.HasPrefix(b, "mat.") && strings.HasSuffix(b, "_amount") {
		return true
	}
	if strings.HasPrefix(b, "op.") {
		return library.MoneyOp(b)
	}
	switch b {
	case "month.gross", "month.total_deductions", "month.net_paid", "calc.total_earnings", "calc.total_deductions", "calc.basic_da",
		"calc.allowances", "calc.year_salary_wage", "bonus.amount", "bonus.puja_interim_paid", "bonus.net_payable":
		return true
	}
	return false
}

func isSignBinding(b string) bool { return strings.HasPrefix(b, "sign.") }

type rowCtx struct {
	emp       *workforce.Employee
	month     *workforce.MonthRecord
	event     *workforce.Event
	eventType string // fine | damage | advance (event rows)
	acc       *workforce.Accident
	serial    int
	// Day rows (an attendance card or attendance-cum-wage slip printing one
	// row per day of the month, day_rows.go): the day of the row's left and
	// right halves (0 = no such day), and whether the row starts a worker.
	day, day2 int
	first     bool
}

func (rc rowCtx) code() string {
	if rc.emp != nil {
		return rc.emp.Code
	}
	if rc.month != nil {
		return rc.month.EmployeeCode
	}
	return ""
}

func perEmployeeBinding(b string) bool {
	for _, p := range []string{"emp.", "month.", "earn.", "deduct.", "leave.", "day.", "day2.", "calc.total_", "calc.basic_da", "calc.age", "calc.name_address",
		"calc.period_wages", "calc.ot_hours_wages", "mat.", "rate.", "bonus.", "calc.allowances", "calc.home_state_district",
		"calc.displacement_paid", "calc.journey_paid", "calc.year_", "calc.cal_year_", "calc.leave_", "calc.service_period", "op."} {
		if strings.HasPrefix(b, p) {
			return true
		}
	}
	return false
}
