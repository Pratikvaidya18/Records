package platform

import (
	"encoding/json"
	"strings"

	"interim-registers/workforce"
)

func splitDailyWages(s string) []string {
	if strings.TrimSpace(s) == "" {
		return nil
	}
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == ';' || r == '|' })
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// rollClientWages applies the company's wage choice to each month row.
func (s *Server) rollClientWages(a *authCtx, months []workforce.MonthRecord) {
	mode, lands := "monthly", "basic"
	if id := s.contextEntityID(a); id != "" {
		if d, err := s.repo.EntityDoc(a.Org.ID, id, "wage_structure"); err == nil && len(d.Data) > 0 {
			var w wageStructure
			if json.Unmarshal(d.Data, &w) == nil {
				if w.WageInput != "" {
					mode = w.WageInput
				}
				if w.DailyLandsIn != "" {
					lands = w.DailyLandsIn
				}
			}
		}
	}
	for i := range months {
		note := workforce.ApplyWageGrain(&months[i], mode, lands)
		if note == "" {
			continue
		}
		if months[i].Remarks != "" {
			months[i].Remarks += " "
		}
		months[i].Remarks += note
	}
}
