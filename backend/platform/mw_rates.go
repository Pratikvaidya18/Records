package platform

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

// Team gaps item 10: the organisation's minimum-wage rates (MW_Rate_Master)
// are entered on the "Minimum-wage rates" screen or uploaded every month.
// Row rules give one message per rule with the row number; a revision is a
// new dated row and the earlier row of the same state, zone, scheduled
// employment and skill is closed the day before (superseded), never
// overwritten; every change is logged with who and when.

var mwSkillCategories = []string{"unskilled", "semi_skilled", "skilled", "highly_skilled"}

// canonicalMWSkill accepts the category in any case and with - or space.
func canonicalMWSkill(v string) string {
	k := strings.NewReplacer("-", "_", " ", "_").Replace(strings.ToLower(strings.TrimSpace(v)))
	for _, s := range mwSkillCategories {
		if k == s {
			return s
		}
	}
	return ""
}

func mwKey(r map[string]string) string {
	n := func(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }
	return n(r["state"]) + "\x00" + n(r["zone"]) + "\x00" + n(r["scheduled_employment"]) + "\x00" + canonicalMWSkill(r["skill_category"])
}

func mwTo(r map[string]string) string {
	if t := strings.TrimSpace(r["effective_to"]); t != "" {
		return t
	}
	return "9999-12-31"
}

func mwToLabel(r map[string]string) string {
	if t := strings.TrimSpace(r["effective_to"]); t != "" {
		return t
	}
	return "open"
}

func mwOverlap(a, b map[string]string) bool {
	return a["effective_from"] <= mwTo(b) && b["effective_from"] <= mwTo(a)
}

// validateMWRateRows applies the item 10 row rules; it runs after the
// generic master checks (required columns, ISO dates, plain decimals).
func validateMWRateRows(rows []map[string]string) []string {
	var errs []string
	for i, row := range rows {
		n := i + 1
		if v := strings.TrimSpace(row["skill_category"]); v != "" && canonicalMWSkill(v) == "" {
			errs = append(errs, fmt.Sprintf("row %d: skill category must be one of %s", n, strings.Join(mwSkillCategories, ", ")))
		}
		d, m := strings.TrimSpace(row["mw_rate_daily"]), strings.TrimSpace(row["mw_rate_monthly"])
		if d == "" && m == "" {
			errs = append(errs, fmt.Sprintf("row %d: enter a daily rate or a monthly rate", n))
		}
		for _, c := range []struct{ col, label string }{{"mw_rate_daily", "rate per day"}, {"mw_rate_monthly", "rate per month"}} {
			if v, ok, err := compliance.ParseDec(row[c.col]); err == nil && ok && v.Sign() <= 0 {
				errs = append(errs, fmt.Sprintf("row %d: %s must be greater than 0", n, c.label))
			}
		}
		from, to := strings.TrimSpace(row["effective_from"]), strings.TrimSpace(row["effective_to"])
		if from != "" && to != "" && isISODate(from) && isISODate(to) && to < from {
			errs = append(errs, fmt.Sprintf("row %d: effective to is before effective from", n))
		}
	}
	if len(errs) > 0 {
		return errs
	}
	for i := range rows {
		for j := 0; j < i; j++ {
			if mwKey(rows[i]) == mwKey(rows[j]) && mwOverlap(rows[i], rows[j]) {
				errs = append(errs, fmt.Sprintf("row %d: overlaps the row for the same state, zone and skill (%s to %s)", i+1, rows[j]["effective_from"], mwToLabel(rows[j])))
				break
			}
		}
	}
	return errs
}

func mwRowMap(r workforce.MWRate) map[string]string {
	return map[string]string{"state": r.State, "zone": r.Zone, "scheduled_employment": r.ScheduledEmployment, "skill_category": r.SkillCategory,
		"effective_from": r.EffectiveFrom, "effective_to": r.EffectiveTo, "mw_rate_daily": r.MWRateDaily, "mw_rate_monthly": r.MWRateMonthly,
		"basic_da_split": r.BasicDASplit, "source_ref": r.SourceRef}
}

func mwRowFrom(m map[string]string) workforce.MWRate {
	t := func(k string) string { return strings.TrimSpace(m[k]) }
	skill := canonicalMWSkill(m["skill_category"])
	return workforce.MWRate{State: t("state"), Zone: t("zone"), ScheduledEmployment: t("scheduled_employment"), SkillCategory: skill,
		EffectiveFrom: t("effective_from"), EffectiveTo: t("effective_to"), MWRateDaily: t("mw_rate_daily"), MWRateMonthly: t("mw_rate_monthly"),
		BasicDASplit: t("basic_da_split"), SourceRef: t("source_ref")}
}

// sameExceptTo: the same row (key, start, rates, reference) whatever its end.
func sameExceptTo(a, b workforce.MWRate) bool {
	a.EffectiveTo, b.EffectiveTo = "", ""
	return a == b
}

func dayBefore(iso string) string {
	d, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return ""
	}
	return d.AddDate(0, 0, -1).Format("2006-01-02")
}

// mergeMWRates adds rows to the saved table. An identical row is left as
// is; a row of the same key that starts later supersedes the saved row in
// force on its first day (the saved row ends the day before). A row that
// starts on or before a saved row of the same key and is not identical is
// refused: it would overwrite a saved period. The same row with an end date
// (when the saved row has none or a later one) closes the saved row.
func mergeMWRates(saved []workforce.MWRate, rows []map[string]string) (out []workforce.MWRate, added, superseded, unchanged int, errs []string) {
	out = append([]workforce.MWRate(nil), saved...)
	for i, row := range rows {
		nr := mwRowFrom(row)
		nm := mwRowMap(nr)
		same, conflict, closeOwn := false, "", -1
		var closes []int
		for j := range out {
			om := mwRowMap(out[j])
			if mwKey(om) != mwKey(nm) {
				continue
			}
			if out[j] == nr {
				same = true
				break
			}
			if sameExceptTo(out[j], nr) {
				switch {
				case nr.EffectiveTo == "" || nr.EffectiveTo == out[j].EffectiveTo:
					same = true // the saved row was closed by a later revision
				case out[j].EffectiveTo == "" || nr.EffectiveTo < out[j].EffectiveTo:
					closeOwn = j // the upload closes the saved row itself
				default:
					conflict = fmt.Sprintf("row %d: overlaps the row for the same state, zone and skill (%s to %s)", i+1, om["effective_from"], mwToLabel(om))
				}
				break
			}
			switch {
			case om["effective_from"] < nm["effective_from"] && mwOverlap(om, nm):
				if strings.TrimSpace(nm["effective_to"]) != "" && mwTo(om) > mwTo(nm) {
					conflict = fmt.Sprintf("row %d: overlaps the row for the same state, zone and skill (%s to %s)", i+1, om["effective_from"], mwToLabel(om))
				} else {
					closes = append(closes, j)
				}
			case mwOverlap(om, nm):
				conflict = fmt.Sprintf("row %d: overlaps the row for the same state, zone and skill (%s to %s)", i+1, om["effective_from"], mwToLabel(om))
			}
			if conflict != "" {
				break
			}
		}
		switch {
		case same:
			unchanged++
		case conflict != "":
			errs = append(errs, conflict)
		case closeOwn >= 0:
			out[closeOwn].EffectiveTo = nr.EffectiveTo // saved from this upload: counted as a saved row
			added++
		default:
			for _, j := range closes {
				out[j].EffectiveTo = dayBefore(nr.EffectiveFrom)
				superseded++
			}
			out = append(out, nr)
			added++
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := mwRowMap(out[i]), mwRowMap(out[j])
		if mwKey(a) != mwKey(b) {
			return mwKey(a) < mwKey(b)
		}
		return a["effective_from"] < b["effective_from"]
	})
	return out, added, superseded, unchanged, errs
}

// saveMWRates saves rate rows: mode "add" (default) merges and supersedes;
// "replace" sets the whole table, keeping the removed table in the log.
func (s *Server) saveMWRates(w http.ResponseWriter, a *authCtx, rows []map[string]string, mode, source string) *apiError {
	if mode == "" {
		mode = "add"
	}
	if mode != "add" && mode != "replace" {
		return errf(http.StatusBadRequest, "bad_mode", "mode is add or replace")
	}
	if len(rows) > 20000 {
		return errf(http.StatusRequestEntityTooLarge, "too_many_rows", "at most 20000 rows")
	}
	errs := validateMasterRows("mw_rates", rows)
	if len(errs) == 0 {
		errs = validateMWRateRows(rows)
	}
	if len(errs) > 0 {
		return validationErr(errs)
	}
	var mergeErrs []string
	var change workforce.MasterChange
	m, err := s.masters().update(a.Org.ID, func(m *workforce.OrgMasters) {
		change = workforce.MasterChange{Version: len(m.MWRatesLog) + 1, At: s.now().UTC().Format(time.RFC3339), ByID: a.User.ID, By: a.User.Email,
			Action: mode, Source: source}
		var next []workforce.MWRate
		if mode == "replace" {
			for _, r := range rows {
				next = append(next, mwRowFrom(r))
			}
			change.Added, change.Previous = len(next), append([]workforce.MWRate(nil), m.MWRates...)
		} else {
			next, change.Added, change.Superseded, change.Unchanged, mergeErrs = mergeMWRates(m.MWRates, rows)
			if len(mergeErrs) > 0 {
				return
			}
		}
		if mode == "add" && change.Added == 0 {
			return // nothing new: no version
		}
		m.MWRates, change.Rows = next, len(next)
		m.MWRatesLog = append(m.MWRatesLog, change)
	})
	if err != nil {
		return repoErr(err)
	}
	if len(mergeErrs) > 0 {
		return validationErr(mergeErrs)
	}
	saved := change.Added
	writeJSON(w, http.StatusOK, map[string]any{"name": "mw_rates", "rows": mwRateRowsView(m.MWRates), "change": change,
		"message": fmt.Sprintf("%d rate row(s) saved.", saved), "superseded": change.Superseded, "unchanged": change.Unchanged})
	return nil
}

// mwRateRowsView is the table as shown: entered values plus the derived
// rate (worked out on 26 days) and which one is derived.
func mwRateRowsView(rs []workforce.MWRate) []map[string]string {
	out := make([]map[string]string, 0, len(rs))
	for _, r := range rs {
		row := mwRowMap(r)
		d, mo, derived := compliance.OrgMWRates(r)
		if derived != "" {
			row["derived"] = derived
			row["derived_daily"], row["derived_monthly"] = d, mo
		}
		out = append(out, row)
	}
	return out
}
