package platform

import (
	"fmt"
	"sort"

	"interim-registers/statutory"
	"interim-registers/workforce"
)

// The pre-print checklist on a bundle (team gaps items 5, 8 and 9,
// 9 Dec 2026). Every line is advisory: it never blocks printing (only
// INTE-002 withholds a register). It says why a cell prints blank.

const printBlankNote = "Blank cells are facts not supplied. Nothing was assumed."

const signatoryBlankMsg = "Signatory name and designation are blank: the signature box prints empty."

type printCheck struct {
	Code       string `json:"code"` // not_in_upload | lin_blank | signatory_blank
	Severity   string `json:"severity"`
	Message    string `json:"message"`
	LocationID string `json:"location_id,omitempty"`
	Binding    string `json:"binding,omitempty"`
}

func notInUploadMsg(label, column, sheet string) string {
	return fmt.Sprintf("%s: not in your upload. Add column %q on the %s sheet to fill it.", label, column, sheet)
}

func linBlankMsg(location string) string {
	return "LIN is blank for " + location + ". Registers that ask for it print the field empty."
}

func entryBinds(e workforce.FormatEntry, binding string) bool {
	for _, c := range e.Columns {
		if c.Binding == binding {
			return true
		}
	}
	for _, h := range e.HeaderFields {
		if h.Binding == binding {
			return true
		}
	}
	return false
}

func columnLabelFor(e workforce.FormatEntry, binding string) string {
	for _, c := range e.Columns {
		if c.Binding == binding && c.Label != "" {
			return cleanColumnLabel(c.Label)
		}
	}
	for _, h := range e.HeaderFields {
		if h.Binding == binding && h.Label != "" {
			return cleanColumnLabel(h.Label)
		}
	}
	return ""
}

func cleanColumnLabel(s string) string {
	out := []rune{}
	space := false
	for _, r := range s {
		if r == '\n' || r == '\r' || r == '\t' || r == ' ' {
			if !space && len(out) > 0 {
				out = append(out, ' ')
			}
			space = true
			continue
		}
		space = false
		out = append(out, r)
	}
	return string(out)
}

// bundleChecklist computes the advisory lines for a bundle's done items.
func (s *Server) bundleChecklist(a *authCtx, b Bundle) []printCheck {
	out := []printCheck{}
	type lp struct{ loc, period string }
	scope := map[lp]bool{}
	labels := map[string]string{} // binding -> first column label
	locEntries := map[string][]workforce.FormatEntry{}
	for _, it := range b.Items {
		if it.Status != "done" {
			continue
		}
		e, _, ok := s.govEntryFor(b.OrgID, it.FormatID, it.Period) // the version the item was rendered with
		if !ok {
			continue
		}
		scope[lp{it.LocationID, it.Period}] = true
		locEntries[it.LocationID] = append(locEntries[it.LocationID], e)
		for k := range it.MissingByBinding {
			if _, ok := labels[k]; !ok {
				labels[k] = columnLabelFor(e, k)
			}
		}
	}
	// item 5: a column bound to a field the upload never supplied
	if len(labels) > 0 {
		if ds, err := s.repo.Dataset(b.OrgID, b.Request.DatasetID); err == nil {
			emps := map[string]*workforce.Employee{}
			for i := range ds.Employees {
				emps[ds.Employees[i].Code] = &ds.Employees[i]
			}
			for _, k := range sortedKeys(labels) {
				f, ok := requestable(k)
				if !ok {
					continue
				}
				supplied := false
				for i := range ds.Months {
					m := &ds.Months[i]
					if !scope[lp{m.LocationID, m.Period}] {
						continue
					}
					if currentValue(f, emps[m.EmployeeCode], m) != "" {
						supplied = true
						break
					}
				}
				if supplied {
					continue
				}
				label := labels[k]
				if label == "" {
					label = f.Label
				}
				out = append(out, printCheck{Code: "not_in_upload", Severity: "advisory", Binding: k, Message: notInUploadMsg(label, f.Col.Name, f.Sheet)})
			}
		}
	}
	// items 8 and 9: LIN and the signatory, per location
	locIDs := sortedKeys(locEntries)
	sort.Strings(locIDs)
	sigSeen := map[string]bool{}
	for _, id := range locIDs {
		loc, err := s.repo.Location(b.OrgID, id)
		if err != nil {
			continue
		}
		needsLIN, signs := false, false
		for _, e := range locEntries[id] {
			needsLIN = needsLIN || entryBinds(e, "loc.registrations.lin")
			signs = signs || statutory.HasEmployerSignatureLine(e.FooterLines)
		}
		if needsLIN && loc.Registrations["lin"] == "" {
			out = append(out, printCheck{Code: "lin_blank", Severity: "advisory", LocationID: id, Message: linBlankMsg(loc.Name)})
		}
		if signs {
			ent, _ := s.locationEntity(b.OrgID, loc)
			if ent.SignatoryName == "" && ent.SignatoryDesig == "" && !sigSeen[ent.ID] {
				sigSeen[ent.ID] = true
				out = append(out, printCheck{Code: "signatory_blank", Severity: "advisory", LocationID: id, Message: signatoryBlankMsg})
			}
		}
	}
	return out
}
