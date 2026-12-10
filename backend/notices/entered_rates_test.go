package notices

import (
	"context"
	"strings"
	"testing"
	"time"
)

// Team gaps item 10 (78fe4b0 re-test): when the rows a notice prints are the
// ones entered or uploaded for the location, the footer of every notice with
// a wage-rate table says so; with rates from the tables it does not.
func TestNoticeFooterNamesEnteredWageRates(t *testing.T) {
	g := &Generator{Pack: loadPack(t), TempDir: t.TempDir()}
	run := func(lists map[string][]map[string]string) (withLine, withTable int) {
		s := src("Gujarat", "State", 30, map[string]string{"notice_date": "2026-12-09", "wage_period": "Monthly", "holidays_source": HolidaySourceCalendar}, lists)
		s.Location.Name = "Synthetic Vatva Works"
		s.WageRatesEnteredOn = "2026-11-02"
		lp, err := g.Generate(context.Background(), s, Options{}, time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range lp.Files {
			if f.Kind != "docx" {
				continue
			}
			if strings.Contains(docText(t, f.Data), "Wage rates: as entered for this location on 02-11-2026") {
				withLine++
			}
			if it := g.Pack.Items[f.ItemID]; it != nil {
				for _, td := range it.TableData {
					if td == "wage_rates" {
						withTable++
						break
					}
				}
			}
		}
		return
	}
	line, tables := run(map[string][]map[string]string{"wage_rates": {{"category": "Unskilled", "total_month": "14500"}}})
	if tables == 0 || line != tables {
		t.Fatalf("entered rows: %d notices with a wage table, %d carry the source line", tables, line)
	}
	if line, _ := run(nil); line != 0 {
		t.Fatalf("no entered rows: %d notices carry the entered-rows line", line)
	}
}

// The text status shown in the notice data API drops the origin label and
// keeps other wording.
func TestPrintedTextStatus(t *testing.T) {
	for in, want := range map[string]string{
		"Karma format of prescribed particulars":                    "",
		"Karma format of prescribed particulars; verify vs gazette": "verify vs gazette",
		"Text: Karma format of prescribed particulars":              "",
		"Unofficial translation – verify":                           "Unofficial translation – verify",
		"Official text (form structure)":                            "Official text (form structure)",
		"":                                                          "",
	} {
		if got := printedTextStatus(in); got != want {
			t.Errorf("%q → %q, want %q", in, got, want)
		}
	}
	p := loadPack(t)
	e := Resolve(src("Karnataka", "State", 12, nil, nil), p.Calendar)
	for _, ap := range p.Decide(e, Options{}).Items {
		for _, lc := range ap.Languages {
			if strings.Contains(strings.ToLower(lc.TextStatus), "karma format") {
				t.Errorf("%s %s text status %q", ap.ItemID, lc.Lang, lc.TextStatus)
			}
		}
	}
}
