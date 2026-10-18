package decimal

import (
	"encoding/json"
	"math"
	"testing"
)

func TestStrictMoney(t *testing.T) {
	for _, s := range []string{"1.005", "4.015", "2.675", "1e307", "1e-400", "0x1p4", "NaN", "Inf", "-1", "₹100", "1,000.00", "", ".1", "1.", "1000000000000.00"} {
		if _, e := Parse(s, MoneyScale, MaxMoney); e == nil {
			t.Errorf("accepted %q", s)
		}
	}
	for _, s := range []string{"0", "0.00", "0.10", "999999999999.99"} {
		if _, e := Parse(s, MoneyScale, MaxMoney); e != nil {
			t.Errorf("rejected %s: %v", s, e)
		}
	}
}
func TestExactAggregateAndWire(t *testing.T) {
	n, _ := Parse("999999999999.99", 2, MaxMoney)
	var sum int64
	for i := 0; i < 1000; i++ {
		var e error
		sum, e = Add(sum, n)
		if e != nil {
			t.Fatal(e)
		}
	}
	if Format(sum, 2) != "999999999999990.00" {
		t.Fatal(sum)
	}
	if _, e := Add(math.MaxInt64, 1); e == nil {
		t.Fatal("overflow accepted")
	}
	raw, e := json.Marshal(UnitsMap{"gross_wages": sum})
	if e != nil || string(raw) != `{"gross_wages":"99999999999999000"}` {
		t.Fatal(string(raw), e)
	}
	var restored UnitsMap
	if e = json.Unmarshal(raw, &restored); e != nil || restored["gross_wages"] != sum {
		t.Fatal(restored, e)
	}
}
func TestRatePrecisionDistinct(t *testing.T) {
	if _, e := Parse("1.123456", QuantityScale, MaxQuantity); e != nil {
		t.Fatal(e)
	}
	if _, e := Parse("1.1234567", QuantityScale, MaxQuantity); e == nil {
		t.Fatal("excess rate precision")
	}
}
