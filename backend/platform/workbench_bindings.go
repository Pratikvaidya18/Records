// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Derived prefill from a reviewed returns-form version: fields and table
// columns bound to dataset fields (the register builder's binding grammar) or
// to safe calculations are computed from the period's month records at the
// location, each value with the trace of where it came from. A value that
// cannot be computed exactly is left blank with the reason; nothing is
// assumed or defaulted to zero.

import (
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"sort"
	"strings"

	"interim-registers/library"
	"interim-registers/workforce"
)

// wbPrefillRows reads a stored table prefill: rows, or one row as stored
// before tables could hold several.
func wbPrefillRows(v string) [][]string {
	var rows [][]string
	if json.Unmarshal([]byte(v), &rows) == nil {
		return rows
	}
	var row []string
	_ = json.Unmarshal([]byte(v), &row)
	return [][]string{row}
}

// wbRecordValue resolves a record-level binding for one month record.
func (d *wbData) wbRecordValue(m workforce.MonthRecord, b string) (string, bool) {
	kind, key, _ := strings.Cut(b, ".")
	var v string
	switch kind {
	case "earn":
		v = m.Earnings[key]
	case "deduct":
		v = m.Deductions[key]
	case "emp":
		e, ok := d.emps[m.EmployeeCode]
		if !ok {
			return "", false
		}
		v = wbJSONField(e, key)
	case "month":
		v = wbJSONField(m, key)
	default:
		return "", false
	}
	v = strings.TrimSpace(v)
	return v, v != ""
}

// wbJSONField reads one field of a record by its JSON name, the names the
// binding grammar uses.
func wbJSONField(x any, key string) string {
	b, err := json.Marshal(x)
	if err != nil {
		return ""
	}
	var m map[string]any
	if json.Unmarshal(b, &m) != nil {
		return ""
	}
	switch v := m[key].(type) {
	case string:
		return v
	case float64:
		return fmt.Sprint(v)
	}
	return ""
}

func wbRecordLevel(b string) bool {
	k, _, _ := strings.Cut(b, ".")
	return k == "earn" || k == "deduct" || k == "emp" || k == "month"
}

// wbSum adds a numeric binding over records; any blank or non-decimal value
// withholds the total.
func (d *wbData) wbSum(recs []workforce.MonthRecord, b string) (*big.Rat, string) {
	total := new(big.Rat)
	blank := 0
	for _, m := range recs {
		v, ok := d.wbRecordValue(m, b)
		r, okR := wbParseRat(v)
		if !ok || !okR {
			blank++
			continue
		}
		total.Add(total, r)
	}
	if blank > 0 {
		return nil, fmt.Sprintf("%s is blank or not a number on %d of %d month records", b, blank, len(recs))
	}
	return total, ""
}

func wbCountAtt(recs []workforce.MonthRecord, code string) int {
	n := 0
	for _, m := range recs {
		for _, c := range m.Attendance {
			if c == code {
				n++
			}
		}
	}
	return n
}

// wbEvalCalc evaluates a safe calculation over the records (all of the
// period for a field, one record for a table cell).
func (d *wbData) wbEvalCalc(recs []workforce.MonthRecord, calc string) (string, string) {
	op, args, ok := library.ParseOp(calc)
	if !ok {
		return "", "not a supported calculation"
	}
	if op == "count" {
		return fmt.Sprint(wbCountAtt(recs, strings.TrimPrefix(args[0], "att="))), ""
	}
	var acc *big.Rat
	for i, a := range args {
		v, why := d.wbSum(recs, a)
		if why != "" {
			return "", why
		}
		switch {
		case i == 0:
			acc = new(big.Rat).Set(v)
		case op == "sum":
			acc.Add(acc, v)
		case op == "diff":
			acc.Sub(acc, v)
		case op == "product":
			acc.Mul(acc, v)
		default:
			return "", "not a supported calculation"
		}
	}
	return wbRatStr(acc, 2), ""
}

// wbFieldValue computes one form-level field.
func (d *wbData) wbFieldValue(binding, calc string) wbAgg {
	src := fmt.Sprintf("From dataset “%s”: %d month records at %s, %s", d.dsName(), len(d.records), d.loc.Name, d.monthsLabel())
	if calc != "" {
		if d.ds == nil || len(d.records) == 0 {
			return wbAgg{missing: "no month records for the period at this location"}
		}
		v, why := d.wbEvalCalc(d.records, calc)
		if why != "" {
			return wbAgg{missing: why}
		}
		return wbAgg{ok: true, value: v, source: src + "; calculated as " + calc}
	}
	if !wbRecordLevel(binding) {
		return d.libBinding(binding)
	}
	if d.ds == nil || len(d.records) == 0 {
		return wbAgg{missing: "no month records for the period at this location"}
	}
	if library.NumericBinding(binding) {
		v, why := d.wbSum(d.records, binding)
		if why != "" {
			return wbAgg{missing: why}
		}
		return wbAgg{ok: true, value: wbRatStr(v, 2), source: src + "; total of " + binding}
	}
	seen := map[string]bool{}
	var val string
	for _, m := range d.records {
		v, _ := d.wbRecordValue(m, binding)
		seen[v], val = true, v
	}
	if len(seen) != 1 || val == "" {
		return wbAgg{missing: binding + " differs between employees or is blank; bind it to a table column instead"}
	}
	return wbAgg{ok: true, value: val, source: src + "; " + binding + " (the same on every record)"}
}

// wbTableRows computes one row per month record for a table with bound
// columns, up to the table's capacity.
func (d *wbData) wbTableRows(f wbForm, t wbTable) ([][]string, bool) {
	bound := false
	for _, c := range t.Columns {
		k := t.ID + "." + c.Letter
		if f.Bindings[k] != "" || f.Calcs[k] != "" {
			bound = true
		}
	}
	if !bound || len(d.records) == 0 {
		return nil, false
	}
	recs := append([]workforce.MonthRecord{}, d.records...)
	sort.SliceStable(recs, func(i, j int) bool {
		if recs[i].EmployeeCode != recs[j].EmployeeCode {
			return recs[i].EmployeeCode < recs[j].EmployeeCode
		}
		return recs[i].Period < recs[j].Period
	})
	if t.Capacity > 0 && len(recs) > t.Capacity {
		recs = recs[:t.Capacity]
	}
	rows := make([][]string, 0, len(recs))
	for _, m := range recs {
		row := make([]string, len(t.Columns))
		for i, c := range t.Columns {
			k := t.ID + "." + c.Letter
			switch {
			case f.Bindings[k] == "" && f.Calcs[k] == "" && wbSerialRe.MatchString(c.Label):
				row[i] = fmt.Sprint(len(rows) + 1)
			case f.Calcs[k] != "":
				row[i], _ = d.wbEvalCalc([]workforce.MonthRecord{m}, f.Calcs[k])
			case f.Bindings[k] != "":
				if wbRecordLevel(f.Bindings[k]) {
					row[i], _ = d.wbRecordValue(m, f.Bindings[k])
				} else if r := d.libBinding(f.Bindings[k]); r.ok {
					row[i] = r.value
				}
			}
		}
		rows = append(rows, row)
	}
	return rows, true
}

// wbFormBindingPrefill adds the reviewed form's bindings to the prefill;
// the owner template's own bindings keep precedence.
func wbFormBindingPrefill(f wbForm, d *wbData, fb map[string]string, tb map[string][]string, pre map[string]wbPrefill, why map[string]string, rows map[string][][]string) {
	if len(f.Bindings)+len(f.Calcs) == 0 {
		return
	}
	for _, fl := range f.Fields {
		if _, own := fb[fl.ID]; own {
			continue
		}
		b, c := f.Bindings[fl.ID], f.Calcs[fl.ID]
		if b == "" && c == "" {
			continue
		}
		if r := d.wbFieldValue(b, c); r.ok {
			pre[fl.ID] = wbPrefill{Value: r.value, Source: r.source}
		} else {
			why[fl.ID] = r.missing
		}
	}
	for _, t := range f.Tables {
		if _, own := tb[t.ID]; own {
			continue
		}
		if r, ok := d.wbTableRows(f, t); ok {
			rows[t.ID] = r
		}
	}
}

// wbConsolidate gathers an annual or half-yearly return's months the way
// the year-end consolidation does: per month, the locked pack's dataset (or
// its approved amendment), else the newest dataset holding the month.
func (s *Server) wbConsolidate(orgID string, d *wbData) error {
	c, e := s.yearEndLoadOrg(orgID)
	if e != nil {
		return fmt.Errorf("year-end consolidation for %s: %s", orgID, e.Msg)
	}
	d.records, d.dsNames = nil, nil
	seen := map[string]bool{}
	for _, p := range d.months {
		m := c.month(d.loc.ID, p)
		if m.DatasetID == "" {
			continue
		}
		d.records = append(d.records, c.rowsFor(m, d.loc.ID)...)
		ds := c.datasets[m.DatasetID]
		if !seen[ds.ID] {
			seen[ds.ID] = true
			d.dsNames = append(d.dsNames, ds.Name)
			for _, e := range ds.Employees {
				if _, ok := d.emps[e.Code]; !ok {
					d.emps[e.Code] = e
				}
			}
			if d.ds == nil {
				x := ds
				d.ds = &x
			}
		}
	}
	return nil
}

// wbSerialRe is a serial-number column (Sl. No., S. No., Serial No.): the
// row's number, not a fact from the data.
var wbSerialRe = regexp.MustCompile(`(?i)^\s*(sl\.?|s\.|serial)\s*(no\.?|number)?\s*$`)

// libBinding reads a location or organisation fact named in the register
// builder's grammar (loc.registrations.<key>, loc.manager_name,
// loc.headcount) through the workbench's own keys.
func (d *wbData) libBinding(b string) wbAgg {
	switch {
	case strings.HasPrefix(b, "loc.registrations."):
		return d.binding("loc.reg:" + strings.TrimPrefix(b, "loc.registrations."))
	case b == "loc.manager_name":
		return d.binding("loc.manager")
	case b == "loc.zone":
		if z := strings.TrimSpace(d.loc.Zone); z != "" {
			return wbAgg{ok: true, value: z, source: "From the location “" + d.loc.Name + "” (zone)"}
		}
		return wbAgg{missing: "not recorded in Records"}
	case b == "loc.headcount":
		if d.loc.Headcount > 0 {
			return wbAgg{ok: true, value: fmt.Sprint(d.loc.Headcount), source: "From the location “" + d.loc.Name + "” (headcount)"}
		}
		return wbAgg{missing: "the location's headcount is not recorded in Records"}
	}
	r := d.binding(b)
	if !r.ok && r.missing == "no binding" {
		r.missing = "the workbench does not read " + b + " yet"
	}
	return r
}
