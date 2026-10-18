package main

import (
	"fmt"
	"interim-registers/decimal"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Comparable structured keys keep identity, domain and grain boundaries unambiguous.
type factIdentity struct{ Employee, Establishment, Period string }
type factDomain struct {
	Identity factIdentity
	Field    string
}
type factGrain struct {
	Domain factDomain
	Day    string
}

// Identifiers are opaque strings: preserve whitespace, case and Unicode spelling.
// Control characters and malformed UTF-8 are rejected, never stripped into aliases.
func validSourceIdentifier(s string) bool {
	if !utf8.ValidString(s) {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func equivalentFormValue(field, a, b string) bool {
	if !decimal.MoneyField(field) && !decimal.QuantityField(field) {
		return a == b
	}
	scale, max := decimal.MoneyScale, decimal.MaxMoney
	if decimal.QuantityField(field) {
		scale, max = decimal.QuantityScale, decimal.MaxQuantity
	}
	x, ex := decimal.Parse(a, scale, max)
	y, ey := decimal.Parse(b, scale, max)
	return ex == nil && ey == nil && x == y
}

func validate(b *Batch) {
	periodDate, _ := time.Parse("2006-01", b.Period)
	daysInMonth := float64(periodDate.AddDate(0, 1, -1).Day())
	b.Findings = []Finding{}
	b.Canonical = []Fact{}
	b.Preview = nil
	b.AcknowledgedAt = ""
	b.ValidationVersion++
	add := func(code, msg string, blocking bool, t string, row int, field, next string) {
		sev := "warning"
		if blocking {
			sev = "error"
		}
		b.Findings = append(b.Findings, Finding{Code: code, Severity: sev, Blocking: blocking, Message: msg, TableID: t, Row: row, Field: field, NextStep: next, RuleVersion: "dq-dev-1"})
	}
	supplements, supplementError := collectionSupplementIndex(b)
	if supplementError != nil {
		add("SUPPLEMENT_EVIDENCE_REVIEW", supplementError.Error(), true, "", 0, "", "Review supplemental evidence and its original source/mapping binding")
		b.Status = "blocked"
		b.Reports = append(b.Reports, append([]Finding{}, b.Findings...))
		return
	}
	facts := map[factIdentity]*Fact{}
	seen := map[factGrain]string{}
	domainSource := map[factDomain]string{}
	for _, t := range b.Tables {
		if t.TemplateOnly {
			add("TEMPLATE_NO_DATA", "Reviewed template contains source columns but no employee records.", true, t.ID, 0, "", "Upload a populated source and confirm its data rows")
			continue
		}
		if (t.SourceKind == "xlsx" || strings.HasSuffix(strings.ToLower(t.FileName), ".xlsx")) && t.Formats == nil {
			add("SOURCE_FORMAT_METADATA_REQUIRED", "Stored XLSX source predates format evidence; re-import before monetary or date binding.", true, t.ID, 0, "", "Re-import the original workbook to review source units")
			continue
		}
		if !t.Approved || t.Grain == "" {
			add("MAPPING_REVIEW_REQUIRED", "Review source mappings and explicitly declare the row grain.", true, t.ID, 0, "", "Approve mappings and daily/monthly grain")
			continue
		}
		mapped := map[string]bool{}
		for _, v := range t.Mappings {
			if v != "" {
				mapped[v] = true
			}
		}
		for _, k := range []string{"employee_id", "establishment"} {
			if !mapped[k] {
				add("REQUIRED_MAPPING", "Required mapping missing: "+k, true, t.ID, 0, k, "Map the source column")
			}
		}
		if t.Grain == "daily" && !mapped["date"] {
			add("DAILY_DATE_REQUIRED", "Daily grain requires an explicit ISO date column.", true, t.ID, 0, "date", "Map date as YYYY-MM-DD")
		}
		for _, h := range t.Headers {
			if t.Mappings[h] == "" {
				add("UNMAPPED_COLUMN", "Source column is retained raw and has no canonical mapping: "+h, false, t.ID, 0, h, "Review exclusion and acknowledge warning")
			}
		}
		for _, r := range t.Rows {
			rowMapped := map[string]bool{}
			for field, present := range mapped {
				rowMapped[field] = present
			}
			v := map[string]string{}
			for h, k := range t.Mappings {
				if k != "" {
					v[k] = strings.TrimSpace(r.Values[h])
					if k == "employee_id" || k == "establishment" {
						v[k] = r.Values[h]
					}
				}
			}
			formatBlocked := false
			for h, target := range t.Mappings {
				if target == "" || strings.TrimSpace(r.Values[h]) == "" {
					continue
				}
				if reason := formatBindingBlock(t, r.RowNumber, h, target); reason != "" {
					add("SOURCE_UNIT_REVIEW_REQUIRED", reason, true, t.ID, r.RowNumber, target, "Supply reviewed plain numeric or ISO text source; format inference and conversion are unsupported")
					formatBlocked = true
				}
			}
			if formatBlocked {
				continue
			}
			rowSupplements := supplements[collectionSourceCell{t.ID, r.RowNumber}]
			collectionApplyOverlay(v, rowSupplements)
			for _, supplement := range rowSupplements {
				rowMapped[supplement.Value.FieldID] = true
			}
			eid, est := v["employee_id"], v["establishment"]
			if !validSourceIdentifier(eid) || !validSourceIdentifier(est) {
				add("INVALID_IDENTITY", "Source identifiers contain prohibited controls or invalid UTF-8; identity was not normalized or merged.", true, t.ID, r.RowNumber, "employee_id", "Correct identifiers at the source and re-import")
				continue
			}
			if strings.TrimSpace(eid) == "" || strings.TrimSpace(est) == "" {
				add("MISSING_IDENTITY", "Employee ID and establishment must both be present; names cannot resolve identity.", true, t.ID, r.RowNumber, "employee_id", "Supply missing identity/establishment")
				continue
			}
			period := v["period"]
			if period == "" {
				period = b.Period
			}
			if !validPeriod(period) || period != b.Period {
				add("PERIOD_MISMATCH", "Source period does not match explicit reporting period: "+period, true, t.ID, r.RowNumber, "period", "Correct the reporting period or source value")
				continue
			}
			day := v["date"]
			if day != "" {
				d, e := time.Parse("2006-01-02", day)
				if e != nil || d.Format("2006-01") != period {
					add("DATE_PERIOD_MISMATCH", "Date must be YYYY-MM-DD within the reporting period.", true, t.ID, r.RowNumber, "date", "Use ISO text dates within selected period")
					continue
				}
			}
			if t.Grain == "daily" && day == "" {
				add("MISSING_DATE", "Daily record has no date.", true, t.ID, r.RowNumber, "date", "Supply the daily date")
				continue
			}
			key := factIdentity{eid, est, period}
			f := facts[key]
			if f == nil {
				f = &Fact{ExactValues: map[string]string{}, MinorValues: map[string]int64{}, FieldCurrencies: map[string]string{}, EmployeeID: eid, EmployeeName: v["employee_name"], Establishment: est, Period: period, Sources: []string{}}
				facts[key] = f
			}
			if f.EmployeeName != "" && v["employee_name"] != "" && f.EmployeeName != v["employee_name"] {
				add("IDENTITY_NAME_CONFLICT", "Different names share this employee/establishment key.", true, t.ID, r.RowNumber, "employee_name", "Review identity; do not merge different people")
			}
			if f.EmployeeName == "" {
				f.EmployeeName = v["employee_name"]
			}
			if currency := v["currency"]; currency != "" && !currencyRE.MatchString(currency) {
				add("INVALID_CURRENCY", "Currency must be an explicit uppercase three-letter code; no symbol inference.", true, t.ID, r.RowNumber, "currency", "Correct the currency declaration")
			}
			recordCurrency := func(field string) {
				c := v["currency"]
				if c == "" {
					add("CURRENCY_COVERAGE_UNKNOWN", "Every monetary fact requires currency declared on its own source.", true, t.ID, r.RowNumber, field, "Declare currency on this monetary source; other sources cannot supply it")
				} else if c != "INR" {
					add("UNSUPPORTED_SOURCE_CURRENCY", "Current source policy supports explicit INR settled money only; this is not a global currency catalogue.", true, t.ID, r.RowNumber, field, "Use a separately qualified currency policy; no conversion is performed")
				}
				if prior, exists := f.FieldCurrencies[field]; exists && prior != c {
					add("MIXED_CURRENCY", "The same monetary fact has conflicting or undeclared source currency.", true, t.ID, r.RowNumber, "currency", "Review currency on the monetary source itself")
				} else {
					f.FieldCurrencies[field] = c
				}
				if field == "gross_wages" {
					f.Currency = c
				}
			}

			if scale := v["money_scale"]; scale != "" && scale != "2" {
				add("UNSUPPORTED_MONEY_SCALE", "This development policy supports explicitly declared two-decimal settled money only.", true, t.ID, r.RowNumber, "money_scale", "Use a qualified scale policy; do not round source values")
			}
			if f.FormValues == nil {
				f.FormValues = map[string]string{}
			}
			for _, field := range formFields {
				value := v[field]
				if value == "" {
					continue
				}
				if decimal.MoneyField(field) || decimal.QuantityField(field) {
					scale, max := decimal.MoneyScale, decimal.MaxMoney
					if decimal.QuantityField(field) {
						scale, max = decimal.QuantityScale, decimal.MaxQuantity
					}
					units, e := decimal.Parse(value, scale, max)
					if e != nil {
						add("INVALID_EXACT_DECIMAL", e.Error(), true, t.ID, r.RowNumber, field, "Supply an explicit supported decimal; no rounding is applied")
						continue
					}
					value = decimal.Format(units, scale)
				}
				if t.Grain != "monthly" {
					add("FORM_GRAIN_UNQUALIFIED", "Draft form fields require explicitly monthly source grain.", true, t.ID, r.RowNumber, field, "Supply a reviewed monthly form source")
					continue
				}
				if decimal.MoneyField(field) || field == "daily_or_piece_rate" {
					recordCurrency(field)
				}
				if prior := f.FormValues[field]; prior != "" && !equivalentFormValue(field, prior, value) {
					add("FORM_VALUE_CONFLICT", "Conflicting explicit form values across sources.", true, t.ID, r.RowNumber, field, "Correct conflicting source values")
				} else {
					f.FormValues[field] = value
				}
			}
			f.Sources = append(f.Sources, fmt.Sprintf("%s/%s/%s/row:%d/hash:%s", t.FileName, t.SheetName, t.ID, r.RowNumber, t.FileHash))
			for _, supplement := range rowSupplements {
				f.Sources = append(f.Sources, fmt.Sprintf("collection-response:%s/field:%s/hash:%s", supplement.ReceiptID, supplement.Value.FieldID, supplement.ContentHash))
			}
			for _, field := range []string{"gross_wages", "attendance_days", "leave_days"} {
				if !rowMapped[field] {
					continue
				}
				raw := v[field]
				if raw == "" {
					add("MISSING_VALUE", "Missing "+field+" remains unknown, not zero.", true, t.ID, r.RowNumber, field, "Supply a value or remove this field mapping if the domain is absent")
					continue
				}
				scale, max := decimal.QuantityScale, decimal.MaxQuantity
				if field == "gross_wages" {
					scale, max = decimal.MoneyScale, decimal.MaxMoney
				}
				units, e := decimal.Parse(raw, scale, max)
				if e != nil {
					add("INVALID_NUMBER", e.Error()+": "+raw, true, t.ID, r.RowNumber, field, "Correct numeric value; do not include currency symbols or unreviewed precision")
					continue
				}
				value, _ := strconv.ParseFloat(decimal.Format(units, scale), 64)
				if t.Grain == "daily" && field != "gross_wages" && value > 1 {
					add("DAILY_DAYS_RANGE", "Daily attendance/leave days cannot exceed 1 in this slice.", true, t.ID, r.RowNumber, field, "Review grain and units")
					continue
				}
				if t.Grain == "monthly" && field != "gross_wages" && value > daysInMonth {
					add("MONTHLY_DAYS_RANGE", "Monthly days exceed the reporting month length.", true, t.ID, r.RowNumber, field, "Review days and row grain")
					continue
				}
				domain := factDomain{key, field}
				grainKey := factGrain{Domain: domain}
				if t.Grain == "daily" && field != "gross_wages" {
					grainKey.Day = day
				}
				previousTable := domainSource[domain]
				if previousTable != "" && previousTable != t.ID {
					add("OVERLAPPING_DOMAIN_SOURCES", "This fact appears in multiple source tables; source precedence is unresolved.", true, t.ID, r.RowNumber, field, "Keep one authoritative source for this domain; remove overlapping mapping")
					continue
				}
				domainSource[domain] = t.ID
				if field == "gross_wages" && t.Grain == "daily" && !t.Collapse {
					add("DAILY_PAYROLL_REVIEW", "Monthly payroll repeated on daily rows requires an explicit equality-collapse rule.", true, t.ID, r.RowNumber, field, "Approve collapse_repeated_payroll only when these values are monthly totals")
					continue
				}
				if field == "gross_wages" {
					recordCurrency(field)
				}
				valueKey := decimal.Format(units, scale)
				if prev, ok := seen[grainKey]; ok {
					if prev != valueKey {
						add("CONFLICTING_FACT", "Repeated facts have different values; values were not summed or selected.", true, t.ID, r.RowNumber, field, "Resolve the conflict against an authoritative source")
					} else if field == "gross_wages" && t.Grain == "daily" && t.Collapse {
					} else {
						add("DUPLICATE_FACT", "Duplicate fact detected and excluded from totals.", false, t.ID, r.RowNumber, field, "Review duplicate and acknowledge exclusion")
					}
					continue
				}
				seen[grainKey] = valueKey
				var target **float64
				switch field {
				case "gross_wages":
					target = &f.Gross
				case "attendance_days":
					target = &f.Attendance
				case "leave_days":
					target = &f.Leave
				}
				total, e := decimal.Add(f.MinorValues[field], units)
				if e != nil {
					add("NUMERIC_AGGREGATE_OVERFLOW", e.Error(), true, t.ID, r.RowNumber, field, "Reduce to supported coherent scope")
					continue
				}
				f.MinorValues[field] = total
				f.ExactValues[field] = decimal.Format(total, scale)
				display, _ := strconv.ParseFloat(f.ExactValues[field], 64)
				*target = &display

			}
		}
	}
	keys := []factIdentity{}
	for k := range facts {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.Employee != b.Employee {
			return a.Employee < b.Employee
		}
		if a.Establishment != b.Establishment {
			return a.Establishment < b.Establishment
		}
		return a.Period < b.Period
	})
	currencies := map[string]bool{}
	unknownMoney := false
	for _, f := range facts {
		for _, currency := range f.FieldCurrencies {
			if currency == "" {
				unknownMoney = true
			} else {
				currencies[currency] = true
			}
		}
	}
	if unknownMoney {
		add("CURRENCY_COVERAGE_UNKNOWN", "Declared-currency monetary facts cannot be totalled with undeclared monetary-source currency.", true, "", 0, "currency", "Declare consistent currency on every monetary source; attendance currency is not payroll currency")
	}
	if len(currencies) > 1 {
		add("MIXED_CURRENCY", "Monetary sources contain more than one explicit currency; no conversion is approved.", true, "", 0, "currency", "Separate monetary sources by currency")
	}
	for _, k := range keys {
		f := facts[k]
		if f.Gross == nil {
			add("MISSING_PAYROLL", "No resolved gross wages for employee "+f.EmployeeID+" at "+f.Establishment, true, "", 0, "gross_wages", "Provide and map a matching authoritative payroll record")
		}
		if f.Attendance == nil {
			add("MISSING_ATTENDANCE", "Attendance not supplied for employee "+f.EmployeeID+"; coverage is unknown.", false, "", 0, "attendance_days", "Provide attendance or acknowledge demonstration coverage limitation")
		}
		if f.EmployeeName == "" {
			add("MISSING_NAME", "Employee name is absent for "+f.EmployeeID, false, "", 0, "employee_name", "Supply employee master name or acknowledge omission")
		}
		if f.Attendance != nil && f.Leave != nil && f.MinorValues["attendance_days"]+f.MinorValues["leave_days"] > int64(daysInMonth)*1000000 {
			add("DAYS_TOTAL_RANGE", "Attendance plus leave exceeds the reporting month length.", true, "", 0, "attendance_days", "Review overlapping attendance/leave")
		}
		b.Canonical = append(b.Canonical, *f)
	}
	if len(b.Canonical) == 0 {
		add("NO_OUTPUT_ROWS", "No canonical employee rows are available.", true, "", 0, "", "Resolve mappings and source records")
	}
	b.Status = "validated"
	for _, f := range b.Findings {
		if f.Blocking {
			b.Status = "blocked"
			break
		}
	}
	b.Reports = append(b.Reports, append([]Finding{}, b.Findings...))
}
