package platform

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

const traineeRuleID = "ENG-001"

// ordinaryEmploymentRegister is a muster, wages, employee or similar
// register. An apprentice, NAPS or NATS form is not one of these.
func ordinaryEmploymentRegister(e workforce.FormatEntry) bool {
	if e.Kind == "return" || e.Kind == "notice" || e.Kind == "abstract" {
		return false
	}
	blob := strings.ToLower(e.Act + " " + e.ActCode + " " + e.Title + " " + e.FormCode + " " + strings.Join(e.TitleLines, " "))
	if strings.Contains(blob, "apprentice") || strings.Contains(blob, "naps") || strings.Contains(blob, "nats") {
		return false
	}
	return true
}

// omitTrainees drops apprentice, intern, NAPS and NATS rows from an ordinary
// employment register. The register still prints. n is the number of people
// left off.
func omitTrainees(entry workforce.FormatEntry, emps []workforce.Employee, months, history []workforce.MonthRecord) ([]workforce.Employee, []workforce.MonthRecord, []workforce.MonthRecord, int) {
	if !ordinaryEmploymentRegister(entry) {
		return emps, months, history, 0
	}
	drop := map[string]bool{}
	for _, e := range emps {
		if workforce.TraineeKind(e) != "" && e.Code != "" {
			drop[e.Code] = true
		}
	}
	if len(drop) == 0 {
		return emps, months, history, 0
	}
	var keepE []workforce.Employee
	for _, e := range emps {
		if !drop[e.Code] {
			keepE = append(keepE, e)
		}
	}
	keepM := filterMonths(months, drop)
	keepH := filterMonths(history, drop)
	return keepE, keepM, keepH, len(drop)
}

func filterMonths(in []workforce.MonthRecord, drop map[string]bool) []workforce.MonthRecord {
	var out []workforce.MonthRecord
	for _, m := range in {
		if !drop[m.EmployeeCode] {
			out = append(out, m)
		}
	}
	return out
}

func traineeNote(n int) string {
	if n == 1 {
		return "1 person left off this employment register (apprentice, intern, NAPS or NATS). Rule ENG-001."
	}
	return fmt.Sprintf("%d people left off this employment register (apprentice, intern, NAPS or NATS). Rule ENG-001.", n)
}

func (s *Server) traineeExclusionOn() bool {
	r, ok := compliance.RuleByID(traineeRuleID)
	if !ok || !r.Flags.Active {
		return false
	}
	if ov := s.govCatalogueRuleOverlays(); ov != nil {
		if o, ok := ov[traineeRuleID]; ok && o.Active != nil {
			return *o.Active
		}
	}
	return true
}

func (s *Server) handleTraineeRegisterGet(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	writeJSON(w, http.StatusOK, map[string]any{
		"rule_id": traineeRuleID,
		"active":  s.traineeExclusionOn(),
		"note":    "When this is on, apprentices, interns, NAPS and NATS are left off ordinary employment registers and listed as a validation warning. An apprentice register still includes them.",
	})
	return nil
}

func (s *Server) handleTraineeRegisterPut(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		Active *bool `json:"active"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if in.Active == nil {
		return errf(http.StatusBadRequest, "active_required", "say whether ENG-001 is active")
	}
	active := *in.Active
	err := s.repo.GovMutate(func(g *govState) error {
		g.init()
		g.CatalogueOverlays[traineeRuleID] = GovCatalogueOverlay{
			ID: traineeRuleID, Active: &active,
			Title:    "Apprentice, intern, NAPS or NATS on an employment register",
			FixHint:  "Leave them off the employment register, or switch ENG-001 off if this establishment keeps them on it.",
			Severity: "warning", Source: "validation screen", Reason: "engagement register setting",
			UpdatedBy: a.User.ID, UpdatedName: a.User.Name, UpdatedAt: time.Now(),
		}
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"rule_id": traineeRuleID, "active": active})
	return nil
}
