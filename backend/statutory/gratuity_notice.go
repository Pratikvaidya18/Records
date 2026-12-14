package statutory

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"interim-registers/workforce"
)

var gratuityNoticeRe = regexp.MustCompile(`\bnotice for payment\b.*\bgratuity\b`)

// isGratuityNotice reports whether e is an employer's notice for payment of
// gratuity (Social Security (Maharashtra) Rules, 2026, Form XIII, rule
// 72(2)): a per-claim notice, so only leavers and employees paid gratuity in
// the wage period get one.
func isGratuityNotice(e workforce.FormatEntry) bool {
	return e.ActCode == "code_ss" && gratuityNoticeRe.MatchString(strings.ToLower(e.Title))
}

// nonZeroAmount reports whether s is a supplied amount other than zero.
func nonZeroAmount(s string) bool {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", ""))
	if s == "" {
		return false
	}
	f, err := strconv.ParseFloat(s, 64)
	return err != nil || f != 0
}

// servicePeriod is the total period of service from doj to dol (YYYY-MM-DD,
// both days counted) in completed years and months, as Form XIII item 4(c)
// asks ("...years...months"). Blank when either date is missing or dol is
// before doj.
func servicePeriod(doj, dol string) string {
	a, err1 := time.Parse("2006-01-02", doj)
	b, err2 := time.Parse("2006-01-02", dol)
	if err1 != nil || err2 != nil || b.Before(a) {
		return ""
	}
	end := b.AddDate(0, 0, 1) // the day after the last day of service
	months := (end.Year()-a.Year())*12 + int(end.Month()) - int(a.Month())
	if end.Day() < a.Day() {
		months--
	}
	return fmt.Sprintf("%d years %d months", months/12, months%12)
}
