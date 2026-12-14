package platform

// Weekly offs can be one rule for the company, or different rules by
// location, department, or employee category. Officers may rest Saturday
// and Sunday while housekeeping rests only Sunday, and finance may take
// the second and fourth Saturday.

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

var weeklyOffPatterns = []string{
	"5-day",         // Saturday and Sunday
	"6-day",         // Sunday
	"staggered",     // one named day
	"2nd-4th-sat",   // second and fourth Saturday, plus Sunday
	"two-saturdays", // any two Saturdays, plus Sunday
	"half-saturday", // Saturday is a half day
	"alternate",     // alternate weekends
}

type weeklyOffRule struct {
	Applies      string `json:"applies"` // location | department | category
	LocationCode string `json:"location_code,omitempty"`
	Department   string `json:"department,omitempty"`
	Category     string `json:"category,omitempty"`
	Pattern      string `json:"pattern"`
	Day          string `json:"day,omitempty"`
}

type weeklyOffPolicy struct {
	Grain   string          `json:"grain"` // company | location | department | category
	Pattern string          `json:"pattern,omitempty"`
	Day     string          `json:"day,omitempty"`
	Rules   []weeklyOffRule `json:"rules,omitempty"`
}

func (s *Server) weeklyOffPath(orgID string) string {
	return filepath.Join(s.cfg.DataDir, "weekly-off", orgID+".json")
}

func (s *Server) readWeeklyOff(orgID string) weeklyOffPolicy {
	if pool := s.tenantDocPool(); pool != nil {
		b, ok, err := tenantDocGet(context.Background(), pool, orgID, docWeeklyOff, "policy", s.weeklyOffPath(orgID))
		var p weeklyOffPolicy
		if err == nil && ok {
			_ = json.Unmarshal(b, &p)
		}
		return p
	}
	b, err := os.ReadFile(s.weeklyOffPath(orgID))
	if err != nil {
		return weeklyOffPolicy{}
	}
	var p weeklyOffPolicy
	_ = json.Unmarshal(b, &p)
	return p
}

func (s *Server) writeWeeklyOff(orgID string, p weeklyOffPolicy) error {
	if pool := s.tenantDocPool(); pool != nil {
		return tenantDocPut(context.Background(), pool, orgID, docWeeklyOff, "policy", p)
	}
	if err := os.MkdirAll(filepath.Dir(s.weeklyOffPath(orgID)), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(s.weeklyOffPath(orgID), b)
}

func normaliseWeeklyOffPattern(v string) string {
	s := strings.ToLower(strings.TrimSpace(v))
	s = strings.ReplaceAll(s, "&", "and")
	switch {
	case s == "":
		return ""
	case strings.Contains(s, "5") || strings.Contains(s, "sat sun") || strings.Contains(s, "saturday and sunday"):
		return "5-day"
	case strings.Contains(s, "2nd") || strings.Contains(s, "second and fourth") || strings.Contains(s, "2nd and 4th"):
		return "2nd-4th-sat"
	case strings.Contains(s, "two saturday") || strings.Contains(s, "2 saturday"):
		return "two-saturdays"
	case strings.Contains(s, "half"):
		return "half-saturday"
	case strings.Contains(s, "alternate"):
		return "alternate"
	case strings.Contains(s, "stagger") || strings.Contains(s, "rotat"):
		return "staggered"
	case strings.Contains(s, "6") || s == "sunday":
		return "6-day"
	}
	for _, p := range weeklyOffPatterns {
		if s == p {
			return p
		}
	}
	return ""
}

func (s *Server) handleWeeklyOffGet(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	p := s.readWeeklyOff(a.Org.ID)
	writeJSON(w, http.StatusOK, map[string]any{"grain": p.Grain, "pattern": p.Pattern, "day": p.Day, "rules": p.Rules, "patterns": weeklyOffPatterns})
	return nil
}

func (s *Server) handleWeeklyOffPut(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in weeklyOffPolicy
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	switch in.Grain {
	case "company", "location", "department", "category":
	default:
		return errf(http.StatusUnprocessableEntity, "bad_grain", "Say whether weekly offs are company-wide, or by location, department, or employee category.")
	}
	in.Pattern = normaliseWeeklyOffPattern(in.Pattern)
	if in.Grain == "company" && in.Pattern == "" {
		return errf(http.StatusUnprocessableEntity, "pattern_required", "Choose the company weekly off.")
	}
	var rules []weeklyOffRule
	for _, rule := range in.Rules {
		rule.Pattern = normaliseWeeklyOffPattern(rule.Pattern)
		if rule.Pattern == "" {
			continue
		}
		rules = append(rules, rule)
	}
	in.Rules = rules
	if err := s.writeWeeklyOff(a.Org.ID, in); err != nil {
		return storageErr(err)
	}
	writeJSON(w, http.StatusOK, in)
	return nil
}
