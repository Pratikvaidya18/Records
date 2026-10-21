// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"context"
	"encoding/csv"
	"os"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/render"
)

func TestEveryRegisterPrintsASignatureBlock(t *testing.T) {
	cases := []struct {
		footer   []string
		capacity string
		want     string
		source   string
	}{
		{nil, "", "Signature of the Employer", "default"},
		{nil, "manager", "Signature of the Manager", "builder"},
		{nil, "principal_employer", "Signature of the Principal Employer or his representative", "builder"},
		{[]string{"Signature of Contractor"}, "", "Signature of Contractor", "form"},
	}
	for _, c := range cases {
		e := finesEntry("")
		e.FooterLines, e.SignatoryCapacity = c.footer, c.capacity
		if got := SignatoryOf(e).Source; got != c.source {
			t.Errorf("%v/%s: source %s, want %s", c.footer, c.capacity, got, c.source)
		}
		var html []byte
		cfg := Config{SkipXLSX: true, Print: func(_ context.Context, h []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
			html = h
			return []byte("%PDF-1.7 fake"), render.PrintInfo{}, nil
		}}
		if _, err := New(cfg).Render(context.Background(), syntheticRequest(e)); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(html), c.want) {
			t.Errorf("%v/%s: register lacks %q", c.footer, c.capacity, c.want)
		}
		if c.source != "form" && (!strings.Contains(string(html), ">Seal<") || !strings.Contains(string(html), "Name, designation and date")) {
			t.Errorf("%v/%s: no seal box or name/designation/date line", c.footer, c.capacity)
		}
	}
	if ValidSignatoryCapacity("director") || !ValidSignatoryCapacity("occupier") {
		t.Error("capacity validation")
	}
	bad := finesEntry("")
	bad.SignatoryCapacity = "director"
	if library.ValidateEntry(bad) == nil {
		t.Error("the catalogue accepts an unknown signatory capacity")
	}
}

// TestWriteSignatoryCSV writes docs/research/REGISTER_SIGNATORIES.csv when
// RECORDS_WRITE_SIGNATORY_CSV names the output file.
func TestWriteSignatoryCSV(t *testing.T) {
	out := os.Getenv("RECORDS_WRITE_SIGNATORY_CSV")
	if out == "" {
		t.Skip("RECORDS_WRITE_SIGNATORY_CSV not set")
	}
	cat, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w := csv.NewWriter(f)
	_ = w.Write([]string{"format_id", "act_code", "state", "form_code", "title", "origin", "signatory_capacity", "party", "source", "basis"})
	n := map[string]int{}
	for _, e := range cat.All() {
		if e.Kind != "register" {
			continue
		}
		sg := SignatoryOf(e)
		n[sg.Source]++
		_ = w.Write([]string{e.ID, e.ActCode, e.State, e.FormCode, csvSafe(e.Title), e.Source.Origin, sg.Capacity, sg.Party, sg.Source, csvSafe(sg.Basis)})
	}
	w.Flush()
	t.Logf("register formats by signatory source: %v", n)
}

// csvSafe keeps a cell from being read as a spreadsheet formula.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@", rune(s[0])) {
		return "'" + s
	}
	return s
}
