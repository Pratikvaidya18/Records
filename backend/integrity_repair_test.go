package main

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"interim-registers/decimal"
)

func integrityFinding(b *Batch, code string) bool {
	for _, f := range b.Findings {
		if f.Code == code && f.Blocking {
			return true
		}
	}
	return false
}
func TestIntegrityControlIdentityRejectedAndRawRetained(t *testing.T) {
	for _, control := range []string{"\x00", "\t", "\n", "\r", "\x7f", "\u0085"} {
		for _, field := range []string{"employee_id", "establishment"} {
			b := fixture("1.00", "monthly")
			raw := "a" + control + "b"
			b.Tables[0].Rows[0].Values[field] = raw
			validate(b)
			if !integrityFinding(b, "INVALID_IDENTITY") || len(b.Canonical) != 0 || b.Tables[0].Rows[0].Values[field] != raw {
				t.Fatalf("control accepted or source altered: %q %s", control, field)
			}
		}
	}
	if validSourceIdentifier(string([]byte{0xff})) {
		t.Fatal("malformed UTF-8 accepted")
	}
}
func TestIntegrityOpaqueIdentityAndPersistence(t *testing.T) {
	csv := "employee_id,establishment,gross_wages,currency\n 001 ,Site A, 1.00 ,INR\n001,Site A,2.00,INR\n"
	tables, err := parseFile("raw.csv", []byte(csv))
	if err != nil {
		t.Fatal(err)
	}
	b := &Batch{Period: "2026-09", Tables: tables}
	tb := &b.Tables[0]
	tb.ID = "raw"
	tb.Approved = true
	tb.Grain = "monthly"
	for _, h := range tb.Headers {
		tb.Mappings[h] = h
	}
	raw, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	var restored Batch
	if err = json.Unmarshal(raw, &restored); err != nil {
		t.Fatal(err)
	}
	validate(&restored)
	if restored.Status != "validated" || len(restored.Canonical) != 2 {
		t.Fatalf("opaque identities merged: %+v", restored.Findings)
	}
	if restored.Tables[0].Rows[0].Values["gross_wages"] != " 1.00 " || restored.Canonical[0].EmployeeID != " 001 " {
		t.Fatal("source text or identifier changed")
	}
}
func TestIntegrityCompositeKeysCollisionProperty(t *testing.T) {
	rng := rand.New(rand.NewSource(20261017))
	for i := 0; i < 500; i++ {
		a, b, c := fmt.Sprint(rng.Int63()), fmt.Sprint(rng.Int63()), fmt.Sprint(rng.Int63())
		x := factIdentity{a + "\x00" + b, c, "2026-09"}
		y := factIdentity{a, b + "\x00" + c, "2026-09"}
		if x == y {
			t.Fatal("structured key collision")
		}
		m := map[factGrain]bool{{Domain: factDomain{x, "gross_wages"}}: true, {Domain: factDomain{y, "gross_wages"}}: true}
		if len(m) != 2 {
			t.Fatal("structured domain/grain collision")
		}
	}
}
func TestIntegritySourceCurrencyFailClosed(t *testing.T) {
	for _, currency := range []string{"", "ZZZ", "USD", "JPY", "KWD", "inr", "₹"} {
		b := fixture("0", "monthly")
		b.Tables[0].Rows[0].Values["currency"] = currency
		validate(b)
		if b.Status != "blocked" {
			t.Fatalf("accepted currency %q", currency)
		}
	}
	b := fixture("1", "monthly")
	b.Tables[0].Rows[0].Values["currency"] = ""
	a := fixture("1", "monthly").Tables[0]
	a.ID = "attendance"
	delete(a.Mappings, "gross_wages")
	a.Mappings["days"] = "attendance_days"
	a.Rows[0].Values["days"] = "1"
	b.Tables = append(b.Tables, a)
	validate(b)
	if !integrityFinding(b, "CURRENCY_COVERAGE_UNKNOWN") || b.Canonical[0].Currency != "" {
		t.Fatal("attendance lent payroll currency")
	}
	b = fixture("1", "monthly")
	form := fixture("1", "monthly").Tables[0]
	form.ID = "form"
	delete(form.Mappings, "gross_wages")
	form.Mappings["basic"] = "basic_wages"
	form.Rows[0].Values["basic"] = "0"
	form.Rows[0].Values["currency"] = ""
	b.Tables = append(b.Tables, form)
	validate(b)
	if !integrityFinding(b, "CURRENCY_COVERAGE_UNKNOWN") {
		t.Fatal("form zero escaped currency requirement")
	}
}
func TestIntegrityEquivalentFormsProperty(t *testing.T) {
	rng := rand.New(rand.NewSource(20261017))
	for i := 0; i < 500; i++ {
		n := rng.Int63n(100000)
		values := []string{fmt.Sprintf("%d.0", n), fmt.Sprintf("%d.00", n)}
		b := fixture("1", "monthly")
		for j, v := range values {
			tb := fixture("1", "monthly").Tables[0]
			tb.ID = fmt.Sprint("form", j)
			delete(tb.Mappings, "gross_wages")
			tb.Mappings["basic"] = "basic_wages"
			tb.Rows[0].Values["basic"] = v
			b.Tables = append(b.Tables, tb)
		}
		validate(b)
		if b.Status != "validated" || b.Canonical[0].FormValues["basic_wages"] != values[1] {
			t.Fatalf("equivalent forms conflict: %+v", b.Findings)
		}
		expected := b.Canonical[0].FormValues
		b.Tables[1], b.Tables[2] = b.Tables[2], b.Tables[1]
		validate(b)
		if !reflect.DeepEqual(expected, b.Canonical[0].FormValues) {
			t.Fatal("order changed normalized values")
		}
		if b.Tables[2].Rows[0].Values["basic"] != values[0] {
			t.Fatal("raw spelling overwritten")
		}
		b.Tables[1].Rows[0].Values["basic"] = fmt.Sprintf("%d.01", n)
		validate(b)
		if !integrityFinding(b, "FORM_VALUE_CONFLICT") {
			t.Fatal("different amount accepted")
		}
	}
	if equivalentFormValue("employee_name", "1.0", "1.00") {
		t.Fatal("text semantics normalized")
	}
	if equivalentFormValue("basic_wages", "1.001", "1.00") {
		t.Fatal("excess precision rounded")
	}
}
func TestIntegrityLegacyPreviewCannotRelease(t *testing.T) {
	oldStore, oldDir := store, dataDir
	defer func() { store = oldStore; dataDir = oldDir }()
	dataDir = t.TempDir()
	b := fixture("1", "monthly")
	b.ID = "integrity"
	b.ClientID = "demo"
	old := Preview{NumericPolicy: "exact-decimal-dev-1", Version: 1}
	b.Preview = &old
	b.History = []Preview{old}
	b.Tables[0].Rows[0].Values["currency"] = ""
	store = Store{Batches: map[string]*Batch{b.ID: b}, Profiles: map[string]Profile{}}
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest("GET", "/api/batches/integrity/export.csv?client_id=demo", nil))
	if w.Code != 409 {
		t.Fatalf("stale export permitted: %d", w.Code)
	}
	w = httptest.NewRecorder()
	handler(w, httptest.NewRequest("POST", "/api/batches/integrity/preview?client_id=demo", strings.NewReader(`{"acknowledge_warnings":true}`)))
	if w.Code != 422 {
		t.Fatalf("legacy preview reused: %d %s", w.Code, w.Body.String())
	}
	if len(store.Batches[b.ID].History) != 1 || store.Batches[b.ID].History[0].NumericPolicy != "exact-decimal-dev-1" {
		t.Fatal("history mutated")
	}
	if decimal.Version == "exact-decimal-dev-1" {
		t.Fatal("policy not versioned")
	}
}

func TestIntegrityMonetaryRateCurrencyAndPrecision(t *testing.T) {
	b := fixture("1", "monthly")
	rate := fixture("1", "monthly").Tables[0]
	rate.ID = "rate"
	delete(rate.Mappings, "gross_wages")
	rate.Mappings["rate"] = "daily_or_piece_rate"
	rate.Rows[0].Values["rate"] = "1.123456"
	rate.Rows[0].Values["currency"] = ""
	b.Tables = append(b.Tables, rate)
	validate(b)
	if !integrityFinding(b, "CURRENCY_COVERAGE_UNKNOWN") {
		t.Fatal("rate borrowed payroll currency")
	}
	b.Tables[1].Rows[0].Values["currency"] = "INR"
	validate(b)
	if b.Status != "validated" || b.Canonical[0].FormValues["daily_or_piece_rate"] != "1.123456" {
		t.Fatalf("existing rate precision lost %+v", b.Findings)
	}
	b.Tables[1].Rows[0].Values["rate"] = "1.1234567"
	validate(b)
	if !integrityFinding(b, "INVALID_EXACT_DECIMAL") {
		t.Fatal("rate rounded")
	}
}
