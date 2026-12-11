package notices

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// FieldSpec is one establishment-level fact a notice may print. Keys are
// the MASTER_TEMPLATE / MailMerge_Data column names of the pack, so they are
// also the MERGEFIELD names of the templates.
type FieldSpec struct {
	Key   string   `json:"key"`
	Label string   `json:"label"`
	Help  string   `json:"help,omitempty"`
	Kind  string   `json:"kind"` // text | long_text | int | yes_no | date | enum
	Enum  []string `json:"enum,omitempty"`
	Group string   `json:"group"`
	// Default names where the value comes from when notice data leaves it
	// blank ("" = printed blank).
	Default string `json:"default,omitempty"`
}

// ListSpec is one repeating table (a MASTER_TEMPLATE sheet).
type ListSpec struct {
	Key     string    `json:"key"`
	Label   string    `json:"label"`
	Help    string    `json:"help,omitempty"`
	Columns []ColSpec `json:"columns"`
}

// ColSpec is one column of a list.
type ColSpec struct {
	Key   string   `json:"key"`
	Label string   `json:"label"`
	Kind  string   `json:"kind"`
	Enum  []string `json:"enum,omitempty"`
}

var (
	yesNo        = []string{"Yes", "No"}
	spheres      = []string{"Central", "State"}
	wagePeriods  = []string{"Daily", "Weekly", "Fortnightly", "Monthly"}
	holSources   = []string{HolidaySourceOwn, HolidaySourceCalendar}
	iccRoles     = []string{"Presiding Officer", "Member", "External Member"}
	holidayTypes = []string{"National", "Festival", "Other"}
)

// Field groups, in display order.
var FieldGroups = []string{"Establishment", "Applicability", "Hours and holidays", "Wages", "Authorities", "Contract labour", "Internal Committee (POSH)", "Display dates"}

// Fields mirrors schema.EST of the pack (state and est_id come from the
// location itself and are not editable here).
var Fields = []FieldSpec{
	{Key: "establishment_name", Label: "Name of the establishment", Help: "As registered", Kind: "text", Group: "Establishment", Default: "organisation name — location name"},
	{Key: "establishment_address", Label: "Address of the establishment", Help: "Full postal address incl. PIN", Kind: "long_text", Group: "Establishment", Default: "location address, city and PIN"},
	{Key: "place", Label: "Place / city", Kind: "text", Group: "Establishment", Default: "location city"},
	{Key: "district", Label: "District", Kind: "text", Group: "Establishment"},
	{Key: "registration_no", Label: "Registration No. / LIN", Help: "S&E / factory registration no. or LIN", Kind: "text", Group: "Establishment", Default: "location registration (S&E, factory licence, CLRA licence or BOCW)"},
	{Key: "lin", Label: "Labour Identification Number (LIN)", Help: "Shram Suvidha LIN, if any", Kind: "text", Group: "Establishment"},
	{Key: "licence_no", Label: "Licence No. (factories)", Kind: "text", Group: "Establishment", Default: "location factory or CLRA licence"},
	{Key: "nic_code", Label: "NIC code (as in licence)", Help: "Gujarat Form 12", Kind: "text", Group: "Establishment"},
	{Key: "licence_limits", Label: "Licence limits (factories)", Help: "Max. employment and horse power", Kind: "text", Group: "Establishment"},
	{Key: "employer_name", Label: "Name of the employer", Kind: "text", Group: "Establishment", Default: "organisation name"},
	{Key: "manager_name", Label: "Name of the manager", Kind: "text", Group: "Establishment", Default: "location manager"},
	{Key: "employer_or_manager_name", Label: "Employer / manager (signatory)", Help: "Name printed on notices", Kind: "text", Group: "Establishment", Default: "manager, else employer"},

	{Key: "sphere", Label: "Appropriate Government", Help: "Central or State (decides which rules apply)", Kind: "enum", Enum: spheres, Group: "Applicability", Default: "State"},
	{Key: "employees_count", Label: "No. of employees", Help: "Number ordinarily employed (decides POSH / standing orders)", Kind: "int", Group: "Applicability", Default: "location headcount"},
	{Key: "women_employed", Label: "Women employed?", Help: "Yes / No (maternity benefit abstract)", Kind: "yes_no", Enum: yesNo, Group: "Applicability", Default: "from the latest dataset (any woman employee at the location)"},
	{Key: "is_factory", Label: "Factory?", Kind: "yes_no", Enum: yesNo, Group: "Applicability", Default: "Yes when the location is a factory"},
	{Key: "shift_working", Label: "Shift working?", Help: "Yes / No (MH Form N, shift tables)", Kind: "yes_no", Enum: yesNo, Group: "Applicability"},
	{Key: "include_old_law", Label: "Include old-law notices?", Help: "Yes only for periods up to 20-11-2025", Kind: "yes_no", Enum: yesNo, Group: "Applicability", Default: "No"},
	{Key: "clra_applicable", Label: "Contract labour (old CLRA) notice?", Help: "Yes / No — only with old-law notices", Kind: "yes_no", Enum: yesNo, Group: "Applicability"},
	{Key: "ismw_applicable", Label: "Inter-State migrant (old ISMW) notice?", Help: "Yes / No — only with old-law notices", Kind: "yes_no", Enum: yesNo, Group: "Applicability"},
	{Key: "include_draft_rule_notices", Label: "Include notices under DRAFT state rules?", Help: "Default No (draft rules are not in force)", Kind: "yes_no", Enum: yesNo, Group: "Applicability", Default: "No"},
	{Key: "extra_languages", Label: "Extra languages", Help: "Optional language codes, comma separated: hi, mr, kn, ta, te, gu, bn, ml, pa, or", Kind: "text", Group: "Applicability"},

	{Key: "hours_of_work", Label: "Hours of work", Help: "e.g. 09:30 to 18:30", Kind: "text", Group: "Hours and holidays"},
	{Key: "rest_interval", Label: "Rest interval", Help: "e.g. 13:30 to 14:00", Kind: "text", Group: "Hours and holidays"},
	{Key: "weekly_holiday", Label: "Weekly holiday", Help: "e.g. Sunday", Kind: "text", Group: "Hours and holidays"},
	{Key: "first_day_of_week", Label: "First day of week", Help: "Gujarat Form 12, e.g. Monday", Kind: "text", Group: "Hours and holidays"},
	{Key: "period_from", Label: "Shift schedule period — from", Help: "MH Form N", Kind: "date", Group: "Hours and holidays"},
	{Key: "period_to", Label: "Shift schedule period — to", Kind: "date", Group: "Hours and holidays"},
	{Key: "calendar_year", Label: "Holiday list year", Help: "The year of the holiday list, e.g. the year the notice is displayed", Kind: "text", Group: "Hours and holidays", Default: "the notice date's year when the holiday calendar is the source"},
	{Key: "holidays_source", Label: "Holiday list source", Help: "Own list (holidays table) or the holiday calendar configured under Settings → Holiday calendar for the year", Kind: "enum", Enum: holSources, Group: "Hours and holidays", Default: HolidaySourceOwn},

	{Key: "wage_period", Label: "Wage period", Kind: "enum", Enum: wagePeriods, Group: "Wages"},
	{Key: "pay_day_date_time", Label: "Day / date and time of payment of wages", Help: "e.g. On or before the 7th of each month, by 11:00", Kind: "text", Group: "Wages"},
	{Key: "pay_dates", Label: "Dates of payment of wages (old-law notices)", Help: "e.g. 7th of every month", Kind: "text", Group: "Wages"},
	{Key: "place_of_disbursement", Label: "Place of disbursement of wages", Help: "e.g. Bank transfer / office cash counter", Kind: "text", Group: "Wages"},
	{Key: "unpaid_wages_payment_date", Label: "Date of payment of unpaid wages", Kind: "text", Group: "Wages"},

	{Key: "inspector_cum_facilitator_name_address", Label: "Inspector-cum-Facilitator — name, address, phone", Help: "Of the jurisdiction of this location", Kind: "long_text", Group: "Authorities"},
	{Key: "inspector_name", Label: "Inspector — name (old-law notices)", Kind: "text", Group: "Authorities"},
	{Key: "inspector_address", Label: "Inspector — address (old-law notices)", Kind: "long_text", Group: "Authorities"},
	{Key: "inspector_name_address", Label: "Inspector — name and address (old-law notices)", Kind: "long_text", Group: "Authorities"},
	{Key: "officer_name", Label: "Authorised officer — name (SS rules r.53(4))", Kind: "text", Group: "Authorities"},
	{Key: "officer_designation", Label: "Authorised officer — designation", Kind: "text", Group: "Authorities"},
	{Key: "officer_contact", Label: "Authorised officer — phone / e-mail", Kind: "text", Group: "Authorities"},
	{Key: "accidents_last_5_years", Label: "Accidents / dangerous occurrences — last 5 years", Help: "Enter details or Nil", Kind: "long_text", Group: "Authorities"},

	{Key: "principal_employer", Label: "Principal employer (contract labour)", Help: "Name and address", Kind: "long_text", Group: "Contract labour", Default: "location principal employer"},
	{Key: "contractor", Label: "Contractor — name and address", Kind: "long_text", Group: "Contract labour", Default: "location contractor"},

	{Key: "order_no", Label: "Internal Committee — order no.", Help: "POSH s.4(1) order", Kind: "text", Group: "Internal Committee (POSH)"},
	{Key: "order_date", Label: "Internal Committee — order date", Kind: "date", Group: "Internal Committee (POSH)"},
	{Key: "local_committee_or_shebox_details", Label: "Local Committee / SHe-Box details", Kind: "long_text", Group: "Internal Committee (POSH)"},

	{Key: "date_first_displayed", Label: "Date on which notices are first displayed", Kind: "date", Group: "Display dates"},
	{Key: "notice_date", Label: "Date printed on notices", Kind: "date", Group: "Display dates"},
}

// Lists mirrors schema.LISTS of the pack (est_id becomes the location).
var Lists = []ListSpec{
	{Key: "wage_rates", Label: "Wage rates per category", Help: "Category-wise rates for Code on Wages s.50(2), standing orders and old-law notices. Use the rates notified for the state and zone.",
		Columns: []ColSpec{{Key: "category", Label: "Category of employees", Kind: "text"}, {Key: "basic", Label: "Basic rate (₹)", Kind: "text"}, {Key: "vda", Label: "Variable DA (₹)", Kind: "text"}, {Key: "total_day", Label: "Total per day (₹)", Kind: "text"}, {Key: "total_month", Label: "Total per month (₹)", Kind: "text"}}},
	{Key: "fines", Label: "Fines policy (acts and omissions)", Help: "Only where fines are imposed: the r.15 notice is printed only when this table has rows.",
		Columns: []ColSpec{{Key: "act_or_omission", Label: "Act / omission", Kind: "text"}, {Key: "approval_ref", Label: "Approved by (authority) & date", Kind: "text"}, {Key: "max_fine", Label: "Maximum fine", Kind: "text"}}},
	{Key: "rest_days", Label: "Rest days", Columns: []ColSpec{{Key: "employee_group", Label: "Employee / group / relay", Kind: "text"}, {Key: "rest_day", Label: "Rest day / weekly holiday", Kind: "text"}, {Key: "effective_from", Label: "Effective from", Kind: "date"}, {Key: "remarks", Label: "Remarks", Kind: "text"}}},
	{Key: "comp_holidays", Label: "Compensatory holidays", Columns: []ColSpec{{Key: "worker", Label: "Name of worker", Kind: "text"}, {Key: "holiday_lost_on", Label: "Holiday lost on", Kind: "date"}, {Key: "compensatory_holiday_on", Label: "Compensatory holiday on", Kind: "date"}}},
	{Key: "shifts", Label: "Shifts", Columns: []ColSpec{{Key: "shift", Label: "Shift / category", Kind: "text"}, {Key: "from", Label: "From", Kind: "text"}, {Key: "to", Label: "To", Kind: "text"}, {Key: "rest_interval", Label: "Rest interval", Kind: "text"}, {Key: "weekly_holiday", Label: "Weekly holiday", Kind: "text"}}},
	{Key: "workers", Label: "Workers (Forms M, N, S)", Help: "Leave empty to list the location's employees from the latest dataset with the hours, rest interval and weekly holiday above.",
		Columns: []ColSpec{{Key: "name", Label: "Name of worker", Kind: "text"}, {Key: "designation", Label: "Designation", Kind: "text"}, {Key: "hours_from_to", Label: "Hours of work from – to", Kind: "text"}, {Key: "rest_from_to", Label: "Rest interval from – to", Kind: "text"}, {Key: "weekly_holiday", Label: "Weekly holiday", Kind: "text"},
			{Key: "general_shift", Label: "General shift (dates) from – to", Kind: "text"}, {Key: "shift1", Label: "1st shift (dates) from – to", Kind: "text"}, {Key: "shift2", Label: "2nd shift (dates) from – to", Kind: "text"}, {Key: "shift3", Label: "3rd shift (dates) from – to", Kind: "text"}}},
	{Key: "icc", Label: "Internal Committee (POSH) members", Columns: []ColSpec{{Key: "name", Label: "Name", Kind: "text"}, {Key: "role", Label: "Role", Kind: "enum", Enum: iccRoles}, {Key: "contact", Label: "Phone / e-mail", Kind: "text"}}},
	{Key: "holidays", Label: "Holiday list", Help: "The location's own list. Leave empty and choose the holiday calendar as the source to use the calendar configured for the year (Settings → Holiday calendar).",
		Columns: []ColSpec{{Key: "date", Label: "Date", Kind: "date"}, {Key: "day", Label: "Day", Kind: "text"}, {Key: "holiday", Label: "Holiday", Kind: "text"}, {Key: "type", Label: "Type", Kind: "enum", Enum: holidayTypes}}},
}

func fieldSpec(key string) (FieldSpec, bool) {
	for _, f := range Fields {
		if f.Key == key {
			return f, true
		}
	}
	return FieldSpec{}, false
}

func listSpec(key string) (ListSpec, bool) {
	for _, l := range Lists {
		if l.Key == key {
			return l, true
		}
	}
	return ListSpec{}, false
}

// Data is the notice data of one location, as stored: only what the user
// supplied. Fields are keyed by FieldSpec.Key, lists by ListSpec.Key.
type Data struct {
	Fields map[string]string              `json:"fields"`
	Lists  map[string][]map[string]string `json:"lists"`
}

const (
	maxText     = 300
	maxLongText = 1000
	maxListRows = 200
)

var isoDate = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
var dmyDate = regexp.MustCompile(`^(\d{1,2})[-/.](\d{1,2})[-/.](\d{4})$`)

// normDate accepts YYYY-MM-DD or DD-MM-YYYY (also / or .) and returns ISO.
func normDate(s string) (string, bool) {
	if isoDate.MatchString(s) {
		if _, err := time.Parse("2006-01-02", s); err == nil {
			return s, true
		}
		return "", false
	}
	if m := dmyDate.FindStringSubmatch(s); m != nil {
		d, _ := strconv.Atoi(m[1])
		mo, _ := strconv.Atoi(m[2])
		iso := fmt.Sprintf("%s-%02d-%02d", m[3], mo, d)
		if _, err := time.Parse("2006-01-02", iso); err == nil {
			return iso, true
		}
	}
	return "", false
}

// PrintDate renders an ISO date as DD-MM-YYYY (other text unchanged).
func PrintDate(s string) string {
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t.Format("02-01-2006")
	}
	return s
}

// cleanText trims, normalises whitespace inside lines and rejects control
// characters. Newlines are kept for long text.
func cleanText(s string, max int, multiline bool) (string, bool) {
	if !utf8.ValidString(s) {
		return "", false
	}
	s = strings.ReplaceAll(s, "\r\n", "\n")
	var lines []string
	for _, ln := range strings.Split(s, "\n") {
		for _, r := range ln {
			if unicode.IsControl(r) && r != '\t' {
				return "", false
			}
		}
		ln = strings.Join(strings.Fields(ln), " ")
		lines = append(lines, ln)
	}
	if !multiline {
		s = strings.Join(strings.Fields(strings.Join(lines, " ")), " ")
	} else {
		s = strings.TrimSpace(strings.Join(lines, "\n"))
		for strings.Contains(s, "\n\n\n") {
			s = strings.ReplaceAll(s, "\n\n\n", "\n\n")
		}
	}
	if utf8.RuneCountInString(s) > max {
		return "", false
	}
	return s, true
}

func normEnum(v string, allowed []string) (string, bool) {
	for _, a := range allowed {
		if strings.EqualFold(a, v) {
			return a, true
		}
	}
	return "", false
}

func normYesNo(v string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "yes", "y", "true", "1":
		return "Yes", true
	case "no", "n", "false", "0":
		return "No", true
	}
	return "", false
}

func normValue(kind string, enum []string, v string) (string, string) {
	max, multi := maxText, false
	if kind == "long_text" {
		max, multi = maxLongText, true
	}
	v, ok := cleanText(v, max, multi)
	if !ok {
		return "", fmt.Sprintf("must be plain text of at most %d characters", max)
	}
	if v == "" {
		return "", ""
	}
	switch kind {
	case "int":
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 10000000 {
			return "", "must be a whole number"
		}
		return strconv.Itoa(n), ""
	case "yes_no":
		y, ok := normYesNo(v)
		if !ok {
			return "", "must be Yes or No"
		}
		return y, ""
	case "date":
		d, ok := normDate(v)
		if !ok {
			return "", "must be a date (YYYY-MM-DD or DD-MM-YYYY)"
		}
		return d, ""
	case "enum":
		e, ok := normEnum(v, enum)
		if !ok {
			return "", "must be one of " + strings.Join(enum, ", ")
		}
		return e, ""
	}
	return v, ""
}

// Normalise validates notice data and returns its clean form: unknown keys,
// invalid values and over-long lists are errors; blank values and blank
// rows are dropped.
func Normalise(in Data) (Data, []string) {
	out := Data{Fields: map[string]string{}, Lists: map[string][]map[string]string{}}
	var errs []string
	for _, k := range sortedKeys(in.Fields) {
		spec, ok := fieldSpec(k)
		if !ok {
			errs = append(errs, fmt.Sprintf("unknown field %q", k))
			continue
		}
		v, msg := normValue(spec.Kind, spec.Enum, in.Fields[k])
		if msg != "" {
			errs = append(errs, spec.Label+" ("+k+"): "+msg)
			continue
		}
		if k == "extra_languages" && v != "" {
			var codes []string
			for _, c := range strings.Split(v, ",") {
				c = strings.ToLower(strings.TrimSpace(c))
				if c == "" {
					continue
				}
				if LangName(c) == "" {
					errs = append(errs, fmt.Sprintf("extra_languages: unknown language code %q (use %s)", c, strings.Join(LangCodes(), ", ")))
					continue
				}
				codes = append(codes, c)
			}
			v = strings.Join(codes, ", ")
		}
		if v != "" {
			out.Fields[k] = v
		}
	}
	for _, k := range sortedKeys(in.Lists) {
		spec, ok := listSpec(k)
		if !ok {
			errs = append(errs, fmt.Sprintf("unknown list %q", k))
			continue
		}
		rows := in.Lists[k]
		if len(rows) > maxListRows {
			errs = append(errs, fmt.Sprintf("%s: at most %d rows", spec.Label, maxListRows))
			continue
		}
		var clean []map[string]string
		for i, row := range rows {
			r := map[string]string{}
			for _, ck := range sortedKeys(row) {
				var cs *ColSpec
				for j := range spec.Columns {
					if spec.Columns[j].Key == ck {
						cs = &spec.Columns[j]
					}
				}
				if cs == nil {
					errs = append(errs, fmt.Sprintf("%s row %d: unknown column %q", spec.Label, i+1, ck))
					continue
				}
				v, msg := normValue(cs.Kind, cs.Enum, row[ck])
				if msg != "" {
					errs = append(errs, fmt.Sprintf("%s row %d, %s: %s", spec.Label, i+1, cs.Label, msg))
					continue
				}
				if v != "" {
					r[ck] = v
				}
			}
			if len(r) > 0 {
				clean = append(clean, r)
			}
		}
		if len(clean) > 0 {
			out.Lists[k] = clean
		}
	}
	return out, errs
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// ---------- effective values ----------

// Location is what notices need from a Records location.
type Location struct {
	ID                 string            `json:"id"`
	Name               string            `json:"name"`
	Address            string            `json:"address"`
	City               string            `json:"city"`
	State              string            `json:"state"`
	PIN                string            `json:"pin"`
	ManagerName        string            `json:"manager_name"`
	PrincipalEmployer  string            `json:"principal_employer"`
	Contractor         string            `json:"contractor"`
	Headcount          int               `json:"headcount"`
	EstablishmentTypes []string          `json:"establishment_types"`
	Registrations      map[string]string `json:"registrations"`
}

// Source is everything a location's notices are generated from.
type Source struct {
	OrgName  string
	Location Location
	Data     Data
	// From the latest workforce dataset with employees at the location
	// (optional): active employees as worker rows, and whether any is a woman.
	DatasetRef     string
	DatasetWorkers []map[string]string
	DatasetWomen   *bool
	// Minimum-wage rates for the wage-rate tables when the notice data has
	// none (organisation MW_Rate_Master rows, else the owner table), with
	// where they came from; WageRatesGap says why there are none.
	WageRates    []map[string]string
	WageRatesRef string
	WageRatesGap string
	// WageRatesEnteredOn is the date (YYYY-MM-DD) the location's entered
	// wage-rate rows were last saved; printed on notices with a wage table
	// when those rows are the ones used.
	WageRatesEnteredOn string
	// CalendarYear is the year of the holiday calendar (0: from the notice
	// data, see CalendarYearOf). When CalendarResolved is set, Calendar is
	// the calendar the caller layered for this location (nil = none
	// configured for the year) and ResolveSource uses it as is.
	CalendarYear     int
	Calendar         *Calendar
	CalendarResolved bool
}

// Value is an effective value and where it came from.
type Value struct {
	Value  string `json:"value"`
	Source string `json:"source"` // notice_data | location.<field> | organisation | dataset | calendar | default | computed
}

// Effective is the resolved data of a location: every field and list.
type Effective struct {
	Fields      map[string]Value               `json:"fields"`
	Lists       map[string][]map[string]string `json:"lists"`
	ListSources map[string]string              `json:"list_sources"`
}

// FullAddress joins the location address, city and PIN.
func (l Location) FullAddress() string {
	var parts []string
	for _, p := range []string{l.Address, l.City} {
		if p = strings.TrimSpace(p); p != "" && !strings.Contains(strings.ToLower(strings.Join(parts, ", ")), strings.ToLower(p)) {
			parts = append(parts, p)
		}
	}
	s := strings.Join(parts, ", ")
	if l.PIN != "" {
		if s != "" {
			s += " - "
		}
		s += l.PIN
	}
	return s
}

func firstNonEmpty(m map[string]string, keys ...string) string {
	for _, k := range keys {
		if v := strings.TrimSpace(m[k]); v != "" {
			return v
		}
	}
	return ""
}

// Resolve applies the defaults: notice data wins, then the location,
// organisation, dataset and calendar.
func Resolve(src Source, cal *Calendar) Effective {
	e := Effective{Fields: map[string]Value{}, Lists: map[string][]map[string]string{}, ListSources: map[string]string{}}
	d := src.Data.Fields
	loc := src.Location
	set := func(k, v, from string) {
		if strings.TrimSpace(v) != "" {
			e.Fields[k] = Value{Value: v, Source: from}
		}
	}
	for k, v := range d {
		set(k, v, "notice_data")
	}
	def := func(k, v, from string) {
		if _, ok := e.Fields[k]; !ok {
			set(k, v, from)
		}
	}
	estName := loc.Name
	if src.OrgName != "" {
		estName = src.OrgName + " — " + loc.Name
	}
	def("establishment_name", estName, "organisation and location name")
	def("establishment_address", loc.FullAddress(), "location.address")
	def("place", loc.City, "location.city")
	def("registration_no", firstNonEmpty(loc.Registrations, "se", "factory_licence", "clra_licence", "bocw_registration"), "location.registrations")
	def("licence_no", firstNonEmpty(loc.Registrations, "factory_licence", "clra_licence"), "location.registrations")
	def("employer_name", src.OrgName, "organisation")
	def("manager_name", loc.ManagerName, "location.manager_name")
	if v, ok := e.Fields["manager_name"]; ok {
		def("employer_or_manager_name", v.Value, v.Source)
	} else if v, ok := e.Fields["employer_name"]; ok {
		def("employer_or_manager_name", v.Value, v.Source)
	}
	def("principal_employer", loc.PrincipalEmployer, "location.principal_employer")
	def("contractor", loc.Contractor, "location.contractor")
	if loc.Headcount > 0 {
		def("employees_count", strconv.Itoa(loc.Headcount), "location.headcount")
	} else if len(src.DatasetWorkers) > 0 {
		// no headcount on the location: the active workers in the latest dataset
		def("employees_count", strconv.Itoa(len(src.DatasetWorkers)), "dataset "+src.DatasetRef)
	}
	for _, t := range loc.EstablishmentTypes {
		if t == "factory" {
			def("is_factory", "Yes", "location.establishment_types")
		}
	}
	if src.DatasetWomen != nil {
		v := "No"
		if *src.DatasetWomen {
			v = "Yes"
		}
		def("women_employed", v, "dataset "+src.DatasetRef)
	}
	def("sphere", "State", "default")
	def("holidays_source", HolidaySourceOwn, "default")
	def("state", loc.State, "location.state")

	for _, l := range Lists {
		if rows := src.Data.Lists[l.Key]; len(rows) > 0 {
			e.Lists[l.Key] = rows
			e.ListSources[l.Key] = "notice_data"
		}
	}
	calYear := src.CalendarYear
	if calYear == 0 {
		calYear = CalendarYearOf(d)
	}
	if _, ok := e.Lists["holidays"]; !ok && e.Fields["holidays_source"].Value == HolidaySourceCalendar {
		var rows []map[string]string
		for _, h := range cal.ForState(loc.State) {
			rows = append(rows, map[string]string{"date": h.Date, "day": h.Day, "holiday": h.Holiday})
		}
		switch {
		case len(rows) > 0:
			e.Lists["holidays"] = rows
			e.ListSources["holidays"] = "calendar: " + cal.Label
			def("calendar_year", strconv.Itoa(cal.Year), "calendar")
		case cal == nil:
			e.ListSources["holidays"] = "gap: " + CalendarGapText(calYear)
			if calYear > 0 {
				def("calendar_year", strconv.Itoa(calYear), "calendar")
			}
		default:
			e.ListSources["holidays"] = "gap: " + fmt.Sprintf("holiday calendar for %d has no holidays for %s", cal.Year, loc.State)
			def("calendar_year", strconv.Itoa(cal.Year), "calendar")
		}
	} else if !ok && cal == nil && calYear > 0 {
		// Own list chosen (or the default) but nothing entered, and no holiday
		// calendar exists for the year either: the holiday table prints blank,
		// so the pack report says why (staging F-03, 11 Dec 2026).
		e.ListSources["holidays"] = "gap: " + CalendarGapText(calYear) + " and no own holiday list entered"
	}
	if _, ok := e.Lists["wage_rates"]; !ok && len(src.WageRates) > 0 {
		e.Lists["wage_rates"] = src.WageRates
		e.ListSources["wage_rates"] = "rates: " + src.WageRatesRef
	} else if !ok && src.WageRatesGap != "" {
		e.ListSources["wage_rates"] = "gap: " + src.WageRatesGap
	}
	// Rest-day and shift tables (Wages (C) Rules r.6, OSH (C) Rules r.67-68,
	// standing orders) from the hours fields when no rows were entered, so
	// the same facts are not typed twice.
	wh, how, ri := e.get("weekly_holiday"), e.get("hours_of_work"), e.get("rest_interval")
	if _, ok := e.Lists["rest_days"]; !ok && wh != "" {
		e.Lists["rest_days"] = []map[string]string{{"employee_group": "All employees", "rest_day": wh, "effective_from": "", "remarks": ""}}
		e.ListSources["rest_days"] = "computed: weekly holiday field (" + e.Fields["weekly_holiday"].Source + ")"
	}
	if _, ok := e.Lists["shifts"]; !ok && how != "" {
		from, to := splitHours(how)
		e.Lists["shifts"] = []map[string]string{{"shift": "General", "from": from, "to": to, "rest_interval": ri, "weekly_holiday": wh}}
		e.ListSources["shifts"] = "computed: hours of work field (" + e.Fields["hours_of_work"].Source + ")"
	}
	if _, ok := e.Lists["workers"]; !ok && len(src.DatasetWorkers) > 0 {
		var rows []map[string]string
		for _, w := range src.DatasetWorkers {
			r := map[string]string{}
			for k, v := range w {
				r[k] = v
			}
			for col, f := range map[string]string{"hours_from_to": "hours_of_work", "rest_from_to": "rest_interval", "weekly_holiday": "weekly_holiday"} {
				if r[col] == "" {
					r[col] = e.Fields[f].Value
				}
			}
			rows = append(rows, r)
		}
		e.Lists["workers"] = rows
		e.ListSources["workers"] = "dataset " + src.DatasetRef + " (active employees at the location)"
	}
	return e
}

func (e Effective) get(k string) string { return e.Fields[k].Value }

func yes(v string) bool {
	y, ok := normYesNo(v)
	return ok && y == "Yes"
}

// splitHours reads "09:30 to 18:30" (or "09:30-18:30", "09:30 – 18:30") as
// from and to; anything else is kept whole in from.
func splitHours(v string) (string, string) {
	for _, sep := range []string{" to ", "–", "—", "-"} {
		if a, b, ok := strings.Cut(v, sep); ok && strings.TrimSpace(a) != "" && strings.TrimSpace(b) != "" {
			return strings.TrimSpace(a), strings.TrimSpace(b)
		}
	}
	return strings.TrimSpace(v), ""
}
