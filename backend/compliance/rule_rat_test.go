// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"math/big"
	"testing"
)

func TestRuleRatIsTheStatedDecimal(t *testing.T) {
	for _, c := range []struct {
		f    float64
		want string
	}{{0.1, "1/10"}, {6, "6"}, {12.75, "51/4"}, {21066.4, "105332/5"}} {
		if got := ruleRat(c.f); got.RatString() != c.want {
			t.Errorf("ruleRat(%v) = %s, want %s", c.f, got.RatString(), c.want)
		}
	}
	// the conversion it replaces is not exact
	if new(big.Rat).SetFloat64(0.1).RatString() == "1/10" {
		t.Skip("SetFloat64 exact on this platform")
	}
}
