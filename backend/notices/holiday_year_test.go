package notices

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"regexp"
	"strings"
	"testing"
	"time"
)

// footerText is the plain text of every footer part of a DOCX.
func footerText(t *testing.T, docx []byte) string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(docx), int64(len(docx)))
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, zf := range zr.File {
		if !strings.HasPrefix(zf.Name, "word/footer") {
			continue
		}
		rc, _ := zf.Open()
		x, _ := io.ReadAll(rc)
		rc.Close()
		for _, m := range regexp.MustCompile(`(?s)<w:t(?:\s[^>]*)?>(.*?)</w:t>`).FindAllStringSubmatch(string(x), -1) {
			b.WriteString(m[1])
		}
		b.WriteString("\n")
	}
	return b.String()
}

// F-03 (staging 49f679d, 11 Dec 2026): a holiday notice for a year with no
// holiday calendar printed "— 2027 —", an empty table and the template's
// "Applicable: calendar year 2026" footer, and the pack report did not say
// the calendar was missing. The footer carries the notice's own year and
// the report and the applicability gaps say "holiday calendar for 2027 not
// configured". A configured year prints its own year too.
func TestHolidayNoticeUnconfiguredYear(t *testing.T) {
	g := &Generator{Pack: loadPack(t), TempDir: t.TempDir()}
	for _, source := range []string{HolidaySourceCalendar, HolidaySourceOwn} {
		s := src("Telangana", "State", 8, map[string]string{"calendar_year": "2027", "holidays_source": source}, nil)
		s.CalendarYear, s.CalendarResolved = 2027, true // the platform resolved: no calendar for 2027
		lp, err := g.Generate(context.Background(), s, Options{}, time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		gap := false
		for _, x := range lp.Applicable.Gaps {
			if strings.Contains(x, "holiday calendar for 2027 not configured") {
				gap = true
			}
		}
		if !gap {
			t.Errorf("%s: applicability gaps lack the 2027 advisory: %v", source, lp.Applicable.Gaps)
		}
		reported := false
		for _, r := range lp.Report {
			if r.ItemID == "GAP" && strings.Contains(r.Reason, "holiday calendar for 2027 not configured") {
				reported = true
			}
		}
		if !reported {
			t.Errorf("%s: pack report rows lack the 2027 advisory", source)
		}
		holidays := 0
		for _, f := range lp.Files {
			if f.Kind == "report" && !strings.Contains(string(f.Data), "holiday calendar for 2027 not configured") {
				t.Errorf("%s: GENERATION_REPORT.csv lacks the 2027 advisory", source)
			}
			if f.Kind != "docx" || !strings.Contains(f.Path, "GEN-ALL-HOL-01") {
				continue
			}
			holidays++
			ft := footerText(t, f.Data)
			if strings.Contains(ft, "calendar year 2026") || !strings.Contains(ft, "calendar year 2027") {
				t.Errorf("%s: %s footer year: %q", source, f.Path, ft)
			}
			if !strings.Contains(ft, "holiday calendar for 2027 not configured") {
				t.Errorf("%s: %s footer lacks the advisory: %q", source, f.Path, ft)
			}
		}
		if holidays == 0 {
			t.Fatalf("%s: no holiday notice was generated", source)
		}
	}
}

func TestFooterCalendarYear(t *testing.T) {
	in := `<w:t>Applicable: calendar year 2026  ·  Language: English</w:t><w:t>holiday dates (2026 state notifications) · Model Standing Orders, 2026 cl.5</w:t>`
	got := footerCalendarYear(in, "2027")
	want := `<w:t>Applicable: calendar year 2027  ·  Language: English</w:t><w:t>holiday dates (2027 state notifications) · Model Standing Orders, 2026 cl.5</w:t>`
	if got != want {
		t.Fatalf("got %s", got)
	}
	for _, y := range []string{"", "abc", "20277"} {
		if footerCalendarYear(in, y) != in {
			t.Errorf("year %q changed the footer", y)
		}
	}
}
