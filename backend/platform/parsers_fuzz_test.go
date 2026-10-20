// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/http/httptest"
	"net/url"
	"strconv"
	"testing"
)

// Fuzz targets for the input parsers. `go test` runs the seed corpus (and
// any saved crashers under testdata/fuzz); `go test -fuzz=FuzzX` explores.

func FuzzReadXLSX(f *testing.F) {
	seed, err := writeXLSX([]xlsxSheet{{Name: "Monthly", Rows: [][]string{{"employee_code", "period", "gross"}, {"E1", "2026-08", "12000.50"}}},
		{Name: "Locations", Rows: [][]string{{"location_name*", "state*"}, {"Office", "Karnataka"}}}})
	if err != nil {
		f.Fatal(err)
	}
	f.Add(seed)
	f.Add([]byte("PK\x03\x04"))
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, data []byte) {
		book, err := readXLSX(data)
		if err != nil {
			return
		}
		// location workbook import reads its sheets through onboardingSheetOf
		for _, n := range book.Order {
			sh, ok := onboardingSheetOf(book, n)
			if !ok {
				t.Fatalf("sheet %q listed but not found", n)
			}
			for _, r := range sh.rows {
				_ = sh.get(r, "location_name")
				_ = sh.blank(r, "state", "city")
			}
		}
		raw := map[string]rawSheet{}
		for _, n := range book.Order {
			raw[n] = rawSheet{name: n, rows: book.Sheets[n]}
		}
		_, _ = parseUpload(raw, nil, "fuzz", false)
	})
}

func FuzzCSVUpload(f *testing.F) {
	f.Add([]byte("employee_code,location_name,period,gross\nE1,Office,2026-08,12000.50\n"))
	f.Add([]byte("\xef\xbb\xbfa,b\n\"x\"\"y\",=1+1\n"))
	f.Add([]byte("a,\"b\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		raw, err := csvToRaw(data)
		if err != nil {
			return
		}
		_, _ = parseUpload(map[string]rawSheet{"Monthly": raw}, nil, "fuzz", true)
	})
}

// FuzzNormCell covers the date, integer, decimal and text cell parsers of
// every input column.
func FuzzNormCell(f *testing.F) {
	for _, s := range []string{"2026-08-31", "31/08/2026", "45900", "12,000.50", "-0.5", "1e9", "=SUM(A1)", "  ", "२०२६-०८-३१"} {
		f.Add(s, false)
	}
	sheets := buildInputSheets()
	f.Add("0.99999", false)
	f.Fuzz(func(t *testing.T, v string, formula bool) {
		for _, sh := range sheets {
			for _, c := range sh.Cols {
				for _, numeric := range []bool{false, true} {
					out, msg := normCell(c, xcell{V: v, Formula: formula, Numeric: numeric})
					if c.Kind == kTime && msg == "" && out != "" && !validHHMM(out) {
						t.Fatalf("time cell %q (numeric %v) gave %q", v, numeric, out)
					}
				}
			}
		}
	})
}

func FuzzParseMoney(f *testing.F) {
	for _, s := range []string{"0", "12000.5", "-1.05", "9999999999999.99", "1.234", ""} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		p, err := parseMoney(s)
		if err != nil {
			return
		}
		back, err := parseMoney(fmtMoney(p))
		if err != nil || back != p {
			t.Fatalf("parseMoney(%q)=%d; fmtMoney=%q reparses to %d (%v)", s, p, fmtMoney(p), back, err)
		}
	})
}

// FuzzMappingHeader covers the column-header normaliser of the mapping step.
func FuzzMappingHeader(f *testing.F) {
	for _, s := range []string{"Employee Code", "  GROSS_wages ", "P.F.", "Basic+DA", "नाम", ""} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, s string) {
		n := mapLabel(s)
		if mapLabel(n) != n {
			t.Fatalf("mapLabel not idempotent: %q -> %q -> %q", s, n, mapLabel(n))
		}
		_, _ = ambiguousHeader(s)
	})
}

// FuzzListCursor covers the cursor and limit decoder of paginated lists.
func FuzzListCursor(f *testing.F) {
	f.Add("10", "0", 25)
	f.Add("", "25", 25)
	f.Add("200", "9223372036854775807", 3)
	f.Add("-1", "-5", 0)
	f.Fuzz(func(t *testing.T, limit, cursor string, n int) {
		if n < 0 || n > 1<<20 {
			return
		}
		q := url.Values{"limit": {limit}, "cursor": {cursor}, "offset": {cursor}}
		r := httptest.NewRequest("GET", "/x?"+q.Encode(), nil)
		from, to, next, e := svcPage(r, n)
		if e == nil {
			if from < 0 || to < from || to > n {
				t.Fatalf("svcPage(%q,%q,%d) = [%d:%d]", limit, cursor, n, from, to)
			}
			if next != "" {
				if x, err := strconv.Atoi(next); err != nil || x != to || x >= n {
					t.Fatalf("next %q for [%d:%d] of %d", next, from, to, n)
				}
			}
		}
		if lim, off, e := hPageParams(r); e == nil {
			items := make([]int, n)
			page, nx := hPage(items, lim, off)
			if len(page) > lim || (nx != -1 && (nx <= off || nx > n)) {
				t.Fatalf("hPage(%d,%d,%d) = %d items, next %d", n, lim, off, len(page), nx)
			}
		}
	})
}
