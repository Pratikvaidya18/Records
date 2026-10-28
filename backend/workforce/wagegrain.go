package workforce

import (
	"math/big"
	"strings"
)

// ApplyWageGrain turns a daily wage into the monthly figure a register prints.
// companyMode is the client's choice: monthly, daily_rate, or daily_paid.
// landsIn is basic or gross. A monthly rate already on the row is not
// overwritten. When the calculated month does not match a figure they sent,
// their figure is kept and the working is returned for the advisory remark.
func ApplyWageGrain(m *MonthRecord, companyMode, landsIn string) string {
	if m == nil {
		return ""
	}
	mode := strings.ToLower(strings.TrimSpace(companyMode))
	if mode == "" {
		mode = "monthly"
	}
	row := strings.ToLower(strings.TrimSpace(m.RateBasis))
	switch {
	case mode == "daily_paid":
	case mode == "daily_rate" || row == "daily":
		mode = "daily_rate"
	default:
		return ""
	}
	if row == "monthly" || row == "piece" {
		return ""
	}
	if landsIn != "gross" {
		landsIn = "basic"
	}
	var amount *big.Rat
	var how string
	if mode == "daily_paid" && len(m.DailyPaid) > 0 {
		sum := new(big.Rat)
		n := 0
		for _, raw := range m.DailyPaid {
			v, ok := moneyRat(raw)
			if !ok {
				continue
			}
			sum.Add(sum, v)
			n++
		}
		if n == 0 {
			return ""
		}
		amount = sum
		how = "added the amounts paid on " + itoa(n) + " days"
	} else {
		rate, ok := moneyRat(m.RateOfWages)
		if !ok {
			return "Daily wage was not turned into a month: the daily rate was not supplied."
		}
		days := firstRat(m.DaysPayable, m.DaysWorked)
		if days == nil {
			return "Daily wage was not turned into a month: the payable days were not supplied."
		}
		amount = new(big.Rat).Mul(rate, days)
		how = trimMoney(m.RateOfWages) + " a day × " + trimMoney(firstText(m.DaysPayable, m.DaysWorked)) + " days"
		if mode == "daily_paid" {
			how += " (a day-by-day list was not supplied, so the daily rate and the payable days were used)"
		}
	}
	got := moneyText(amount)
	current := ""
	if landsIn == "gross" {
		current = strings.TrimSpace(m.Gross)
	} else if m.Earnings != nil {
		current = strings.TrimSpace(m.Earnings["basic"])
	}
	if current != "" && !sameMoney(current, got) {
		return "Daily working is " + how + " = " + got + ". The monthly figure supplied (" + current + ") was kept."
	}
	if landsIn == "gross" {
		m.Gross = got
	} else {
		if m.Earnings == nil {
			m.Earnings = map[string]string{}
		}
		if strings.TrimSpace(m.Earnings["basic"]) == "" {
			m.Earnings["basic"] = got
		}
		if strings.TrimSpace(m.Gross) == "" && len(m.Earnings) == 1 {
			m.Gross = got
		}
	}
	if m.Rates == nil {
		m.Rates = map[string]string{}
	}
	if landsIn == "basic" && strings.TrimSpace(m.Rates["basic"]) == "" {
		m.Rates["basic"] = got
	}
	return "Monthly wage " + got + " from " + how + ". The daily rate is unchanged."
}

func moneyRat(s string) (*big.Rat, bool) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", ""))
	if s == "" {
		return nil, false
	}
	r := new(big.Rat)
	if _, ok := r.SetString(s); !ok {
		return nil, false
	}
	return r, true
}

func moneyText(r *big.Rat) string {
	q := roundHalfUp(r, 2)
	neg := q.Sign() < 0
	q.Abs(q)
	s := q.String()
	for len(s) < 3 {
		s = "0" + s
	}
	s = s[:len(s)-2] + "." + s[len(s)-2:]
	if neg {
		return "-" + s
	}
	return s
}

func roundHalfUp(r *big.Rat, places int) *big.Int {
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(places)), nil)
	x := new(big.Rat).Mul(r, new(big.Rat).SetInt(scale))
	num, den := x.Num(), x.Denom()
	q, rem := new(big.Int).QuoRem(new(big.Int).Set(num), den, new(big.Int))
	twice := new(big.Int).Lsh(new(big.Int).Abs(rem), 1)
	if twice.Cmp(den) >= 0 {
		if num.Sign() >= 0 {
			q.Add(q, big.NewInt(1))
		} else {
			q.Sub(q, big.NewInt(1))
		}
	}
	return q
}

func sameMoney(a, b string) bool {
	ra, oka := moneyRat(a)
	rb, okb := moneyRat(b)
	if !oka || !okb {
		return false
	}
	return moneyText(ra) == moneyText(rb)
}

func firstRat(vals ...string) *big.Rat {
	for _, v := range vals {
		if r, ok := moneyRat(v); ok && r.Sign() != 0 {
			return r
		}
	}
	return nil
}

func firstText(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func trimMoney(s string) string {
	s = strings.TrimSpace(s)
	if r, ok := moneyRat(s); ok {
		return moneyText(r)
	}
	return s
}

func itoa(n int) string {
	return strings.TrimPrefix(strings.Replace(big.NewInt(int64(n)).String(), "+", "", 1), "")
}
