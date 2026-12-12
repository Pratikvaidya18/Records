// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"interim-registers/workforce"
)

// ---------- data for a draft ----------

func (s *Server) wbPickDataset(orgID, locationID string, months []string) (*workforce.Dataset, error) {
	list, err := s.repo.ListDatasets(orgID)
	if err != nil || len(list) == 0 {
		return nil, err
	}
	in := map[string]bool{}
	for _, m := range months {
		in[m] = true
	}
	best, bestN := -1, 0
	for i := len(list) - 1; i >= 0; i-- {
		n := 0
		for _, m := range list[i].Months {
			if m.LocationID == locationID && in[m.Period] {
				n++
			}
		}
		if n > bestN {
			best, bestN = i, n
		}
	}
	if best < 0 {
		// No month record in the period (an annual return whose register
		// entries sit in a later month, e.g. bonus paid after the year):
		// the newest dataset holding the location.
		for i := len(list) - 1; i >= 0 && best < 0; i-- {
			for _, m := range list[i].Months {
				if m.LocationID == locationID {
					best = i
					break
				}
			}
		}
		if best < 0 {
			return nil, nil
		}
	}
	ds := list[best]
	return &ds, nil
}

func (s *Server) wbLoadData(orgID string, f wbForm, locationID, period string) (*wbData, error) {
	org, err := s.repo.Org(orgID)
	if err != nil {
		return nil, err
	}
	loc, err := s.repo.Location(orgID, locationID)
	if err != nil {
		return nil, err
	}
	d := &wbData{org: org, loc: loc, months: wbMonths(f, period), end: wbPeriodEnd(period), emps: map[string]workforce.Employee{}}
	ds, err := s.wbPickDataset(orgID, locationID, d.months)
	if err != nil {
		return nil, err
	}
	d.ds = ds
	if ds != nil {
		for _, e := range ds.Employees {
			d.emps[e.Code] = e
		}
		in := map[string]bool{}
		for _, m := range d.months {
			in[m] = true
		}
		for _, m := range ds.Months {
			if m.LocationID == loc.ID && in[m.Period] {
				d.records = append(d.records, m)
			}
		}
	}
	return d, nil
}

// computePrefill resolves every binding of the form.
func wbComputePrefill(f wbForm, d *wbData) (map[string]wbPrefill, map[string]string, map[string][]string) {
	fb, tb := wbBindings(f.ID)
	if f.ID == "C-OSH-XVII" || f.ID == "C-SS-XXIII" {
		wbAnnualReturnLabels(f, fb)
		wbEmploymentMatrix(f, fb)
	}
	pre := map[string]wbPrefill{}
	why := map[string]string{}
	for _, fl := range f.Fields {
		key, ok := fb[fl.ID]
		if !ok {
			continue
		}
		if r := d.binding(key); r.ok {
			pre[fl.ID] = wbPrefill{Value: r.value, Source: r.source}
		} else {
			why[fl.ID] = r.missing
		}
	}
	rows := map[string][]string{}
	for tid, keys := range tb {
		row := make([]string, len(keys))
		any := false
		for i, k := range keys {
			if k == "" {
				continue
			}
			if r := d.binding(k); r.ok {
				row[i], any = r.value, true
			}
		}
		if any {
			rows[tid] = row
		}
	}
	return pre, why, rows
}

// ---------- validation ----------

var (
	wbNumberRe = regexp.MustCompile(`^\d{1,13}(\.\d{1,2})?$`)
	wbDateRe   = regexp.MustCompile(`^(\d{2})[-/](\d{2})[-/](\d{4})$`)
	wbYearRe   = regexp.MustCompile(`^(19|20)\d{2}$`)
	wbYesNoRe  = regexp.MustCompile(`(?i)^(yes|no|n\.?a\.?)\b`)
)

type wbIssue struct {
	Field    string `json:"field"`
	Table    string `json:"table,omitempty"`
	Row      int    `json:"row,omitempty"`
	Label    string `json:"label"`
	Section  string `json:"section,omitempty"`
	Message  string `json:"message"`
	Guidance string `json:"guidance,omitempty"`
}

func wbCheckValue(kind, v string) string {
	if utf8.RuneCountInString(v) > 500 {
		return "At most 500 characters."
	}
	for _, r := range v {
		if r < 0x20 && r != '\n' {
			return "Remove control characters."
		}
	}
	switch kind {
	case "number":
		if !wbNumberRe.MatchString(v) {
			return "Enter a number (digits, up to 2 decimals, no commas)."
		}
	case "date":
		m := wbDateRe.FindStringSubmatch(v)
		if m == nil {
			return "Enter a date as DD-MM-YYYY."
		}
		if _, err := time.Parse("02-01-2006", m[1]+"-"+m[2]+"-"+m[3]); err != nil {
			return "That date does not exist."
		}
	case "year":
		if !wbYearRe.MatchString(v) {
			return "Enter the year as YYYY."
		}
	case "yesno":
		if !wbYesNoRe.MatchString(v) {
			return "Start with Yes, No or N.A.; add details after it if the line asks for them."
		}
	}
	return ""
}

type wbValidation struct {
	Complete bool      `json:"complete"`
	Missing  []wbIssue `json:"missing"`
	Errors   []wbIssue `json:"errors"`
	Filled   int       `json:"filled"`
	Required int       `json:"required"`
}

func wbValidate(f wbForm, values map[string]string, tables map[string][][]string, why map[string]string) wbValidation {
	v := wbValidation{Missing: []wbIssue{}, Errors: []wbIssue{}}
	byID := map[string]wbField{}
	for _, fl := range f.Fields {
		byID[fl.ID] = fl
		val := strings.TrimSpace(values[fl.ID])
		if fl.Required {
			v.Required++
		}
		if val == "" {
			if fl.Required {
				g := "Not in your data: enter it from your records."
				if w := why[fl.ID]; w != "" {
					g = "Not prefilled: " + w + ". Enter it from your records."
				}
				v.Missing = append(v.Missing, wbIssue{Field: fl.ID, Label: fl.Label, Section: fl.Section, Message: "Required", Guidance: g})
			}
			continue
		}
		if fl.Required {
			v.Filled++
		}
		if msg := wbCheckValue(fl.Kind, val); msg != "" {
			v.Errors = append(v.Errors, wbIssue{Field: fl.ID, Label: fl.Label, Section: fl.Section, Message: msg})
		}
	}
	for _, c := range f.Checks {
		if c.Kind != "sum" {
			continue
		}
		tot, ok := wbParseRat(values[c.Total])
		if !ok {
			continue
		}
		// A maximum or an average on any day is not the sum of its parts.
		if l := strings.ToLower(byID[c.Total].Label); strings.Contains(l, "maximum") || strings.Contains(l, "average") {
			continue
		}
		sum := new(big.Rat)
		complete := true
		for _, p := range c.Parts {
			x, ok := wbParseRat(values[p])
			if !ok {
				complete = false
				break
			}
			sum.Add(sum, x)
		}
		if complete && sum.Cmp(tot) != 0 {
			fl := byID[c.Total]
			v.Errors = append(v.Errors, wbIssue{Field: c.Total, Label: fl.Label, Section: fl.Section,
				Message: fmt.Sprintf("Total %s does not equal the sum of its parts (%s).", values[c.Total], wbRatStr(sum, 2))})
		}
	}
	for _, t := range f.Tables {
		rows := tables[t.ID]
		for i, row := range rows {
			blank := true
			for _, x := range row {
				if strings.TrimSpace(x) != "" {
					blank = false
				}
			}
			if blank {
				continue
			}
			for j, c := range t.Columns {
				x := ""
				if j < len(row) {
					x = strings.TrimSpace(row[j])
				}
				if x == "" {
					if c.Required && t.OptionalReason == "" {
						v.Missing = append(v.Missing, wbIssue{Table: t.ID, Row: i + 1, Field: c.Letter, Label: c.Label, Section: t.Title, Message: "Required in each row", Guidance: "Fill this column or remove the row."})
					}
					continue
				}
				if c.Kind != "serial" {
					if msg := wbCheckValue(c.Kind, x); msg != "" {
						v.Errors = append(v.Errors, wbIssue{Table: t.ID, Row: i + 1, Field: c.Letter, Label: c.Label, Section: t.Title, Message: msg})
					}
				}
			}
		}
	}
	if f.ID == "C-L-BONUS-D" && len(wbNonBlankRows(tables["T14"])) == 0 {
		v.Missing = append(v.Missing, wbIssue{Table: "T14", Field: "T14", Label: "Bonus paid (columns 1–7)", Message: "Enter at least one row", Guidance: "Form D needs the bonus payable, percentage, amount paid and payment date."})
	}
	v.Complete = len(v.Missing) == 0 && len(v.Errors) == 0
	return v
}

func wbNonBlankRows(rows [][]string) [][]string {
	var out [][]string
	for _, r := range rows {
		for _, x := range r {
			if strings.TrimSpace(x) != "" {
				out = append(out, r)
				break
			}
		}
	}
	return out
}

// ---------- views ----------

func wbValuesHash(values map[string]string, tables map[string][][]string) string {
	b, _ := json.Marshal(struct {
		V map[string]string
		T map[string][][]string
	}{values, tables})
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
