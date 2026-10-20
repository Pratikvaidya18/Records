package compliance

import (
	"fmt"
	"math/big"
	"regexp"
	"strings"
	"sync"
)

// Exact decimal arithmetic on math/big.Rat. No float64 is used for money.
// Inputs are plain decimal strings ("30000.00", "-12.5", "26"). An empty
// string means "not supplied" and is never treated as zero.

// decPattern bounds the integer part to 18 digits so every accepted value
// still parses after it is rendered with two decimals (Money) into a
// register, return file or stored dataset.
var decPattern = regexp.MustCompile(`^-?[0-9]{1,18}(\.[0-9]+)?$`)

// parseDec returns (value, supplied, error). Blank → (nil, false, nil).
func parseDec(s string) (*big.Rat, bool, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, false, nil
	}
	if r, ok := decCache.get(s); ok {
		return r, true, nil
	}
	if len(s) > 40 || !decPattern.MatchString(s) {
		return nil, true, fmt.Errorf("not a plain decimal number: %q", s)
	}
	r, ok := new(big.Rat).SetString(s)
	if !ok {
		return nil, true, fmt.Errorf("not a plain decimal number: %q", s)
	}
	decCache.put(s, r)
	return r, true, nil
}

// decCache memoises parsed decimals. Wage amounts and rule constants repeat
// across employees and rules, and every rule reads them through parseDec, so
// parsing dominated validation of a large month. Values are shared and must
// never be mutated in place (all arithmetic here allocates its result). The
// cache is bounded so user data cannot grow it without limit.
var decCache = decParseCache{m: map[string]*big.Rat{}}

const decCacheMax = 200000

type decParseCache struct {
	mu sync.RWMutex
	m  map[string]*big.Rat
}

func (c *decParseCache) get(s string) (*big.Rat, bool) {
	c.mu.RLock()
	r, ok := c.m[s]
	c.mu.RUnlock()
	return r, ok
}

func (c *decParseCache) put(s string, r *big.Rat) {
	c.mu.Lock()
	if len(c.m) >= decCacheMax {
		c.m = map[string]*big.Rat{}
	}
	c.m[s] = r
	c.mu.Unlock()
}

// mustDec parses a constant; it panics on a programming error.
func mustDec(s string) *big.Rat {
	r, ok, err := parseDec(s)
	if err != nil || !ok {
		panic("compliance: bad decimal constant " + s)
	}
	return r
}

func zero() *big.Rat { return new(big.Rat) }

func add(a, b *big.Rat) *big.Rat { return new(big.Rat).Add(a, b) }
func sub(a, b *big.Rat) *big.Rat { return new(big.Rat).Sub(a, b) }
func mul(a, b *big.Rat) *big.Rat { return new(big.Rat).Mul(a, b) }
func quo(a, b *big.Rat) *big.Rat { return new(big.Rat).Quo(a, b) }

// percentOf returns base × pct / 100.
func percentOf(base, pct *big.Rat) *big.Rat {
	return quo(mul(base, pct), mustDec("100"))
}

func minRat(a, b *big.Rat) *big.Rat {
	if a.Cmp(b) <= 0 {
		return new(big.Rat).Set(a)
	}
	return new(big.Rat).Set(b)
}

func maxRat(a, b *big.Rat) *big.Rat {
	if a.Cmp(b) >= 0 {
		return new(big.Rat).Set(a)
	}
	return new(big.Rat).Set(b)
}

func absRat(a *big.Rat) *big.Rat { return new(big.Rat).Abs(a) }

func pow10(n int) *big.Int { return new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(n)), nil) }

// roundHalfUp rounds to `scale` decimal places, halves away from zero
// (e.g. 0.5 → 1, 1.005 → 1.01 at scale 2, -0.5 → -1).
func roundHalfUp(r *big.Rat, scale int) *big.Rat {
	p := pow10(scale)
	n := new(big.Int).Mul(r.Num(), p)
	d := r.Denom()
	q, m := new(big.Int).QuoRem(n, d, new(big.Int))
	twice := new(big.Int).Mul(new(big.Int).Abs(m), big.NewInt(2))
	if twice.Cmp(d) >= 0 {
		if n.Sign() < 0 {
			q.Sub(q, big.NewInt(1))
		} else {
			q.Add(q, big.NewInt(1))
		}
	}
	return new(big.Rat).SetFrac(q, p)
}

// ceilTo rounds up (towards +∞) to `scale` decimal places.
func ceilTo(r *big.Rat, scale int) *big.Rat {
	p := pow10(scale)
	n := new(big.Int).Mul(r.Num(), p)
	d := r.Denom()
	q, m := new(big.Int).QuoRem(n, d, new(big.Int))
	if m.Sign() > 0 {
		q.Add(q, big.NewInt(1))
	}
	return new(big.Rat).SetFrac(q, p)
}

// applyRounding applies a named rounding policy (see params.v1.json).
func applyRounding(r *big.Rat, policy string) *big.Rat {
	switch policy {
	case "nearest_rupee_half_up":
		return roundHalfUp(r, 0)
	case "ceil_rupee":
		return ceilTo(r, 0)
	case "", "paise_half_up":
		return roundHalfUp(r, 2)
	default:
		panic("compliance: unknown rounding policy " + policy)
	}
}

// money formats at scale 2 (half away from zero).
func money(r *big.Rat) string {
	if r == nil {
		return ""
	}
	return roundHalfUp(r, 2).FloatString(2)
}

// num formats a quantity without trailing zeros (up to 4 places).
func num(r *big.Rat) string {
	if r == nil {
		return ""
	}
	s := roundHalfUp(r, 4).FloatString(4)
	s = strings.TrimRight(s, "0")
	return strings.TrimSuffix(s, ".")
}
