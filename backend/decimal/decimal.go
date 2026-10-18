// Package decimal implements the bounded development numeric policy. No rounding.
package decimal

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
)

const MoneyScale = 2
const QuantityScale = 6
const MaxMoney int64 = 99999999999999
const MaxQuantity int64 = 999999999999999999
const Version = "exact-decimal-dev-2-source-integrity-inr"

func Parse(s string, scale int, max int64) (int64, error) {
	if s == "" || len(s) > 40 {
		return 0, fmt.Errorf("missing or oversized decimal")
	}
	parts := strings.Split(s, ".")
	if len(parts) > 2 || parts[0] == "" {
		return 0, fmt.Errorf("plain nonnegative decimal required")
	}
	frac := ""
	if len(parts) == 2 {
		frac = parts[1]
		if frac == "" {
			return 0, fmt.Errorf("fraction required after decimal point")
		}
	}
	if len(frac) > scale {
		return 0, fmt.Errorf("unreviewed precision exceeds %d decimal places", scale)
	}
	digits := parts[0] + frac + strings.Repeat("0", scale-len(frac))
	for _, c := range digits {
		if c < '0' || c > '9' {
			return 0, fmt.Errorf("plain digits required; no symbols, grouping or exponents")
		}
	}
	n, e := strconv.ParseInt(digits, 10, 64)
	if e != nil || n > max {
		return 0, fmt.Errorf("decimal exceeds bounded range")
	}
	return n, nil
}
func Add(a, b int64) (int64, error) {
	if a < 0 || b < 0 || a > math.MaxInt64-b {
		return 0, fmt.Errorf("aggregate exceeds bounded range")
	}
	return a + b, nil
}
func Format(n int64, scale int) string {
	s := strconv.FormatInt(n, 10)
	for len(s) <= scale {
		s = "0" + s
	}
	if scale == 0 {
		return s
	}
	return s[:len(s)-scale] + "." + s[len(s)-scale:]
}
func MoneyField(k string) bool {
	switch k {
	case "gross_wages", "basic_wages", "dearness_allowance", "overtime_wages", "other_cash_allowances", "benefit_value", "total_wages", "pf", "esi", "fines", "damage_loss_deductions", "other_deductions", "total_deductions", "net_paid":
		return true
	}
	return false
}
func QuantityField(k string) bool {
	switch k {
	case "attendance_days", "leave_days", "days_worked", "daily_or_piece_rate":
		return true
	}
	return false
}

// UnitsMap serializes scaled integer units as decimal strings so JavaScript
// clients cannot silently lose precision above Number.MAX_SAFE_INTEGER.
type UnitsMap map[string]int64

func (m UnitsMap) MarshalJSON() ([]byte, error) {
	out := map[string]string{}
	for k, v := range m {
		out[k] = strconv.FormatInt(v, 10)
	}
	return json.Marshal(out)
}
func (m *UnitsMap) UnmarshalJSON(b []byte) error {
	var raw map[string]json.RawMessage
	if e := json.Unmarshal(b, &raw); e != nil {
		return e
	}
	out := UnitsMap{}
	for k, v := range raw {
		var s string
		if e := json.Unmarshal(v, &s); e != nil {
			s = string(v)
		}
		n, e := strconv.ParseInt(s, 10, 64)
		if e != nil {
			return e
		}
		out[k] = n
	}
	*m = out
	return nil
}
