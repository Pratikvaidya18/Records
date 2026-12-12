// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package notices

import (
	"context"
	"strings"
	"testing"
	"time"
)

// TestRegionalSEWeeklyHolidayNotices: the Karnataka Form P, Gujarat Form K
// and Telangana Form XXIV weekly-holiday notices print in the state
// language as well as English, the regional version is labelled an
// unofficial translation, and the rendered PDF carries real text in the
// state script with the script's font embedded (no blank page, no
// missing-glyph boxes).
func TestRegionalSEWeeklyHolidayNotices(t *testing.T) {
	p := loadPack(t)
	decide := func(s Source, o Options) Applicability { return p.Decide(Resolve(s, p.Calendar), o) }
	langs := func(a Applicability, id string) []string {
		var out []string
		for _, it := range a.Items {
			if it.ItemID == id {
				for _, x := range it.Languages {
					if x.Include {
						out = append(out, x.Lang)
					}
				}
			}
		}
		return out
	}
	cases := []struct {
		state, item, lang, sample string
	}{
		{"Karnataka", "ST-KA-SE-01", "kn", "ರಜೆಯ ಸೂಚನೆ"},
		{"Gujarat", "ST-GJ-SE-01", "gu", "સાપ્તાહિક રજાની નોટિસ"},
		{"Telangana", "ST-TS-SE-01", "te", "వారపు సెలవు నోటీసు"},
	}
	for _, c := range cases {
		it := p.Items[c.item]
		if it == nil || it.Templates[c.lang] == nil || it.Templates["en"] == nil {
			t.Fatalf("%s: templates missing: %+v", c.item, it)
		}
		if !strings.Contains(it.TextStatus[c.lang], "Unofficial translation") {
			t.Errorf("%s %s text status %q", c.item, c.lang, it.TextStatus[c.lang])
		}
		if strings.Join(it.Templates[c.lang].Fields, ",") != strings.Join(it.Templates["en"].Fields, ",") {
			t.Errorf("%s: %s fields %v differ from English %v", c.item, c.lang, it.Templates[c.lang].Fields, it.Templates["en"].Fields)
		}
		res := decide(src(c.state, "State", 8, nil, nil), Options{})
		if l := langs(res, c.item); strings.Join(l, ",") != "en,"+c.lang {
			t.Errorf("%s languages %v", c.item, l)
		}
		for _, g := range res.Gaps {
			if strings.Contains(g, "text of Form") && strings.Contains(g, "printed") {
				t.Errorf("%s: missing-translation gap still reported: %s", c.state, g)
			}
		}
	}
	if testing.Short() {
		return
	}
	e := testEngine(t)
	g := &Generator{Pack: p, Engine: e, TempDir: t.TempDir()}
	rows := map[string][]map[string]string{
		"rest_days": {{"employee_group": "All", "rest_day": "Sunday", "effective_from": "2026-01-01"}},
		"workers":   {{"name": "Asha Rao", "designation": "Clerk", "weekly_holiday": "Sunday", "hours_from_to": "09:30 to 18:00"}},
	}
	for _, c := range cases {
		s := src(c.state, "State", 8, map[string]string{"notice_date": "2026-12-12", "holidays_source": HolidaySourceCalendar}, rows)
		s.Location.Name = "Synthetic " + c.state + " shop"
		lp, err := g.Generate(context.Background(), s, Options{Languages: []string{"en", c.lang}}, time.Date(2026, 12, 12, 0, 0, 0, 0, time.UTC))
		if err != nil {
			t.Fatal(err)
		}
		var pdf []byte
		for _, f := range lp.Files {
			if f.Kind == "pdf" && f.ItemID == c.item && f.Lang == c.lang {
				pdf = f.Data
			}
		}
		if len(pdf) == 0 {
			t.Fatalf("%s %s: no PDF: %+v", c.item, c.lang, lp.Report)
		}
		chk, err := e.Check(context.Background(), t.TempDir(), pdf, "A4", c.lang, 2)
		if err != nil {
			t.Fatalf("%s %s check: %v", c.item, c.lang, err)
		}
		if chk.Pages < 1 || !strings.Contains(strings.Join(strings.Fields(chk.Text), " "), c.sample) {
			t.Errorf("%s %s: pages=%d, title %q not in text %q", c.item, c.lang, chk.Pages, c.sample, chk.Text)
		}
	}
}
