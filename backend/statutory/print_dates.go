package statutory

import (
	"regexp"
	"strconv"
	"strings"
)

// Team gaps item 7 (9 Dec 2026, decision D5): every date printed on a
// register, card or slip reads DD-MM-YYYY. Stored values stay ISO
// (YYYY-MM-DD); only the printed text changes, including dates inside a
// composite such as "date / amount".

var isoDateRe = regexp.MustCompile(`\b(\d{4})-(\d{2})-(\d{2})\b`)

// printedDates rewrites each valid ISO date in a printed value as DD-MM-YYYY.
func printedDates(v string) string {
	if len(v) < 10 {
		return v
	}
	return isoDateRe.ReplaceAllStringFunc(v, func(m string) string {
		sm := isoDateRe.FindStringSubmatch(m)
		mo, _ := strconv.Atoi(sm[2])
		d, _ := strconv.Atoi(sm[3])
		if mo < 1 || mo > 12 || d < 1 || d > 31 {
			return m
		}
		return sm[3] + "-" + sm[2] + "-" + sm[1]
	})
}

// cell is the printed value of a binding for one row (cellRaw with dates
// as DD-MM-YYYY). Calculations use cellRaw.
func (r *resolver) cell(b string, rc rowCtx) (string, int) {
	v, st := r.cellRaw(b, rc)
	if b == "month.payment_mode" {
		v = printedPaymentMode(v)
	}
	return printedDates(v), st
}

// header is the printed value of a header-block binding.
func (r *resolver) header(b string) (string, int) {
	v, st := r.headerRaw(b)
	return printedDates(v), st
}

// printedPaymentMode shows a stored payment-mode code as its label
// ("bank_transfer" prints as "Bank transfer"). Text typed by hand ("NEFT",
// "By cheque no. 123") is printed as entered; stored values never change.
func printedPaymentMode(v string) string {
	s := strings.TrimSpace(v)
	if s == "" {
		return ""
	}
	switch strings.ToLower(s) {
	case "bank_transfer":
		return "Bank transfer"
	case "cheque":
		return "Cheque"
	case "cash":
		return "Cash"
	case "upi":
		return "UPI"
	case "electronic":
		return "Electronic"
	}
	if paymentCodeRe.MatchString(s) {
		s = strings.ReplaceAll(strings.ToLower(s), "_", " ")
		return strings.ToUpper(s[:1]) + s[1:]
	}
	return v
}

var paymentCodeRe = regexp.MustCompile("^[A-Za-z0-9]+(_[A-Za-z0-9]+)+$")
