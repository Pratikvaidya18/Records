package platform

// The optional "Notices" sheet set of the Records input template: notice
// data per location (notices.go) uploaded with the workforce data. Sheets
// are named "Notices" (one row per location: the notice fields) and
// "Notice_<List>" (one row per entry: wage rates, fines, rest days,
// compensatory holidays, shifts, workers, Internal Committee, holidays).
// Workbooks without them upload exactly as before. A location's fields are
// merged into its stored notice data (non-blank cells win); a list sheet
// replaces that list for every location it names.

import (
	"encoding/json"
	"strings"

	"interim-registers/notices"
)

const noticeFieldsSheet = "Notices"

// noticeListSheets maps sheet name → list key, in template order.
var noticeListSheets = []struct{ sheet, list string }{
	{"Notice_Wage_Rates", "wage_rates"}, {"Notice_Fines", "fines"}, {"Notice_Rest_Days", "rest_days"}, {"Notice_Comp_Holidays", "comp_holidays"},
	{"Notice_Shifts", "shifts"}, {"Notice_Workers", "workers"}, {"Notice_ICC", "icc"}, {"Notice_Holidays", "holidays"},
}

// isNoticeSheet reports whether a workbook sheet belongs to the notices set.
func isNoticeSheet(name string) bool {
	if strings.EqualFold(name, noticeFieldsSheet) {
		return true
	}
	for _, x := range noticeListSheets {
		if strings.EqualFold(x.sheet, name) {
			return true
		}
	}
	return false
}

func noticeListFor(sheet string) (string, bool) {
	for _, x := range noticeListSheets {
		if strings.EqualFold(x.sheet, sheet) {
			return x.list, true
		}
	}
	return "", false
}

// takeNoticeSheets removes the notice sheets from raw and returns them.
func takeNoticeSheets(raw map[string]rawSheet) map[string]rawSheet {
	out := map[string]rawSheet{}
	for name, rs := range raw {
		if isNoticeSheet(name) {
			out[name] = rs
			delete(raw, name)
		}
	}
	return out
}

// noticeTemplateSheets are appended to the input template, with README rows.
func noticeTemplateSheets() ([]xlsxSheet, [][]string) {
	var sheets []xlsxSheet
	readme := [][]string{{}, {"Notices (optional) — notice data for statutory display notices and abstracts. Leave these sheets out or empty if not needed."},
		{noticeListRule}}
	hdr := []string{"location_name"}
	ex := []string{"Example office"}
	example := map[string]string{"sphere": "State", "hours_of_work": "09:30 to 18:30", "rest_interval": "13:30 to 14:00", "weekly_holiday": "Sunday",
		"wage_period": "Monthly", "holidays_source": notices.HolidaySourceCalendar}
	readme = append(readme, []string{noticeFieldsSheet, "location_name", "required", "text", "Location name exactly as in Locations (or an existing location in Records). One row per location."})
	for _, f := range notices.Fields {
		hdr = append(hdr, f.Key)
		ex = append(ex, example[f.Key])
		note := f.Label
		if f.Help != "" {
			note += " — " + f.Help
		}
		if len(f.Enum) > 0 {
			note += ". Accepted: " + strings.Join(f.Enum, " | ")
		}
		if f.Default != "" {
			note += ". Blank: " + f.Default
		}
		readme = append(readme, []string{noticeFieldsSheet, f.Key, "optional", noticeKind(f.Kind), note})
	}
	sheets = append(sheets, xlsxSheet{Name: noticeFieldsSheet, Rows: [][]string{hdr, ex}, Widths: widths(hdr), Bold: 1})
	for _, x := range noticeListSheets {
		spec := listSpecByKey(x.list)
		h := []string{"location_name"}
		readme = append(readme, []string{x.sheet, "location_name", "required", "text", spec.Label + ": one row per entry."})
		for _, c := range spec.Columns {
			h = append(h, c.Key)
			note := c.Label
			if len(c.Enum) > 0 {
				note += ". Accepted: " + strings.Join(c.Enum, " | ")
			}
			readme = append(readme, []string{x.sheet, c.Key, "optional", noticeKind(c.Kind), note})
		}
		rows := [][]string{h}
		if x.list == "wage_rates" {
			rows = append(rows, []string{"Example office", "Unskilled (illustrative)", "", "", "", ""})
		}
		sheets = append(sheets, xlsxSheet{Name: x.sheet, Rows: rows, Widths: widths(h), Bold: 1})
	}
	return sheets, readme
}

func widths(h []string) []float64 {
	var w []float64
	for _, c := range h {
		x := float64(len(c)) + 4
		if x < 12 {
			x = 12
		}
		w = append(w, x)
	}
	return w
}

func noticeKind(k string) string {
	switch k {
	case "int":
		return "whole number"
	case "yes_no":
		return "Yes / No"
	case "date":
		return "date (YYYY-MM-DD)"
	case "enum":
		return "one of the listed values"
	}
	return "text"
}

func listSpecByKey(k string) notices.ListSpec {
	for _, l := range notices.Lists {
		if l.Key == k {
			return l
		}
	}
	return notices.ListSpec{}
}

func colKindOf(sheet, col string) string {
	if strings.EqualFold(sheet, noticeFieldsSheet) {
		for _, f := range notices.Fields {
			if f.Key == col {
				return f.Kind
			}
		}
		return ""
	}
	l, _ := noticeListFor(sheet)
	for _, c := range listSpecByKey(l).Columns {
		if c.Key == col {
			return c.Kind
		}
	}
	return ""
}

// noticeUpload is the parsed notice data per location (lower-case name).
type noticeUpload struct {
	fields map[string]map[string]string
	lists  map[string]map[string][]map[string]string
	rowOf  map[string]int // lower name → first row (for error messages)
}

// parseNoticeSheets validates the notice sheets. known reports whether a
// location name (lower case) exists or is created by the same upload.
func parseNoticeSheets(sheets map[string]rawSheet, known func(lower string) bool) (*noticeUpload, []uploadError) {
	el := &errList{}
	nu := &noticeUpload{fields: map[string]map[string]string{}, lists: map[string]map[string][]map[string]string{}, rowOf: map[string]int{}}
	for name, rs := range sheets {
		if len(rs.rows) == 0 {
			continue
		}
		cols := map[int]string{}
		hasLoc := false
		for i, h := range rs.rows[0] {
			k := strings.ToLower(strings.TrimSpace(h.V))
			if k == "" {
				continue
			}
			if h.Formula {
				el.add(name, 1, colName(i), "formulas are not accepted in the header")
				continue
			}
			if k == "location_name" {
				hasLoc = true
			} else if colKindOf(name, k) == "" {
				el.add(name, 1, k, "unknown column %q", h.V)
				continue
			}
			cols[i] = k
		}
		if !hasLoc {
			el.add(name, 1, "location_name", "required column is missing")
			continue
		}
		listKey, isList := noticeListFor(name)
		for r := 1; r < len(rs.rows); r++ {
			vals := map[string]string{}
			loc := ""
			for i, x := range rs.rows[r] {
				k, ok := cols[i]
				if !ok {
					if strings.TrimSpace(x.V) != "" {
						el.add(name, r+1, colName(i), "value in a column without a recognised header")
					}
					continue
				}
				if x.Formula {
					el.add(name, r+1, k, "formulas are not accepted; paste values only")
					continue
				}
				if x.Error {
					el.add(name, r+1, k, "cell contains a spreadsheet error value")
					continue
				}
				v := strings.TrimSpace(x.V)
				if v == "" {
					continue
				}
				if x.Numeric {
					if colKindOf(name, k) == "date" {
						if d, ok := excelSerialDate(v); ok {
							v = d
						}
					} else if d, ok := numericToDecimal(v); ok {
						v = d
					}
				}
				if k == "location_name" {
					loc = v
					continue
				}
				vals[k] = v
			}
			if loc == "" && len(vals) == 0 {
				continue
			}
			if loc == "" {
				el.add(name, r+1, "location_name", "required value is missing")
				continue
			}
			lower := strings.ToLower(loc)
			if !known(lower) {
				el.add(name, r+1, "location_name", "unknown location %q (add it to Locations or create it in Records first)", loc)
				continue
			}
			if _, ok := nu.rowOf[lower]; !ok {
				nu.rowOf[lower] = r + 1
			}
			if isList {
				m := nu.lists[lower]
				if m == nil {
					m = map[string][]map[string]string{}
					nu.lists[lower] = m
				}
				m[listKey] = append(m[listKey], vals)
				continue
			}
			if _, dup := nu.fields[lower]; dup {
				el.add(name, r+1, "location_name", "location %q appears twice in %s", loc, name)
				continue
			}
			nu.fields[lower] = vals
		}
	}
	// validate each location's data as one notice-data record
	for _, lower := range unionKeys(nu.fields, nu.lists) {
		d := notices.Data{Fields: nu.fields[lower], Lists: nu.lists[lower]}
		if _, errs := notices.Normalise(d); len(errs) > 0 {
			for _, e := range errs {
				el.add(noticeFieldsSheet, nu.rowOf[lower], "", "%s: %s", lower, e)
			}
		}
	}
	return nu, el.list
}

func unionKeys[A, B any](a map[string]A, b map[string]B) []string {
	seen := map[string]bool{}
	var out []string
	for k := range a {
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	for k := range b {
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}

// applyNoticeUpload merges the uploaded notice data into the store.
// idOf resolves a lower-case location name to its id.
func (s *Server) applyNoticeUpload(orgID, userID string, nu *noticeUpload, idOf func(lower string) string) (int, error) {
	if nu == nil {
		return 0, nil
	}
	st, e := s.noticeStore()
	if e != nil {
		return 0, e
	}
	n := 0
	for _, lower := range unionKeys(nu.fields, nu.lists) {
		id := idOf(lower)
		if id == "" {
			continue
		}
		rec, _ := st.data(orgID, id)
		d := notices.Data{Fields: map[string]string{}, Lists: map[string][]map[string]string{}}
		for k, v := range rec.Data.Fields {
			d.Fields[k] = v
		}
		for k, v := range rec.Data.Lists {
			d.Lists[k] = v
		}
		for k, v := range nu.fields[lower] {
			d.Fields[k] = v
		}
		for k, v := range nu.lists[lower] {
			d.Lists[k] = v
		}
		clean, errs := notices.Normalise(d)
		if len(errs) > 0 {
			continue // validated before anything was saved
		}
		if err := st.putData(NoticeDataRecord{OrgID: orgID, LocationID: id, Data: clean, Origin: "upload", UpdatedAt: s.now(), UpdatedBy: userID}); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

// withNoticeCount adds notice_data_locations to an upload response.
func withNoticeCount(summary any, n int) map[string]any {
	var v map[string]any
	b, _ := json.Marshal(summary)
	_ = json.Unmarshal(b, &v)
	if v == nil {
		v = map[string]any{}
	}
	v["notice_data_locations"] = n
	return v
}
