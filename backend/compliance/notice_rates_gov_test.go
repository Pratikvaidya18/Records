// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"strings"
	"testing"
)

// Government notifications loaded on 9 Dec 2026 (see
// tools/owner_data/apply_gov_notifications.py): Telangana G.O.Ms.No.6
// (30.05.2026, from 2026-06-01), Gujarat basic (27.03.2023) plus the special
// allowance of 05.10.2026 (Rs72.50 a day, 2026-10-01 to 2027-03-31), and the
// Karnataka single notification of 22.05.2026 for shops.
const govDay = "2026-12-09"

type govRow struct{ category, month, day, basic, vda string }

func checkGovRows(t *testing.T, name string, rows []map[string]string, want []govRow) {
	t.Helper()
	if len(rows) != len(want) {
		t.Fatalf("%s: %d rows, want %d: %v", name, len(rows), len(want), rows)
	}
	for i, w := range want {
		r := rows[i]
		if r["category"] != w.category || r["total_month"] != w.month || r["total_day"] != w.day || r["basic"] != w.basic || r["vda"] != w.vda {
			t.Errorf("%s row %d: got %v want %+v", name, i, r, w)
		}
	}
}

func TestNoticeWageRatesTelanganaGOMs6(t *testing.T) {
	want := []govRow{
		{"Unskilled", "15000.00", "576.92", "15000.00", ""},
		{"Semi-skilled", "16000.00", "615.38", "16000.00", ""},
		{"Skilled", "17500.00", "673.08", "17500.00", ""},
		{"Highly skilled", "19000.00", "730.77", "19000.00", ""},
	}
	for _, shops := range []bool{true, false} {
		rows, ref, why := NoticeWageRates("Telangana", "Zone II", shops, govDay)
		if why != "" || ref == "" {
			t.Fatalf("TS Zone II shops=%v: ref %q why %q", shops, ref, why)
		}
		checkGovRows(t, "TS Zone II", rows, want)
	}
	// Zone I and III from the same G.O.
	rows, _, _ := NoticeWageRates("Telangana", "Zone I", true, govDay)
	if len(rows) != 4 || rows[0]["total_month"] != "16000.00" || rows[3]["total_month"] != "20000.00" {
		t.Errorf("TS Zone I: %v", rows)
	}
	rows, _, _ = NoticeWageRates("Telangana", "Zone III", true, govDay)
	if len(rows) != 4 || rows[0]["total_month"] != "14000.00" || rows[3]["total_month"] != "18000.00" {
		t.Errorf("TS Zone III: %v", rows)
	}
	// open-ended: still in force a year on; not before 2026-06-01.
	if rows, _, _ := NoticeWageRates("Telangana", "Zone II", true, "2027-06-30"); len(rows) != 4 {
		t.Errorf("TS 2027-06-30: %v", rows)
	}
	if rows, _, _ := NoticeWageRates("Telangana", "Zone II", true, "2026-05-31"); len(rows) != 0 {
		t.Errorf("TS 2026-05-31 (before G.O.6): %v", rows)
	}
	// the row carries its honest source status and the third-party host note.
	for _, e := range ruleMWByST[ruleStateKey("Telangana")] {
		if e.EffectiveFrom == "2026-06-01" {
			if !strings.Contains(e.SourceFile(), "G.O.Ms.No.6") || !strings.Contains(e.SourceFile(), "third party") || !strings.Contains(e.SourceFile(), "writ petitions") {
				t.Errorf("TS source file text: %q", e.SourceFile())
			}
		}
	}
}

func TestNoticeWageRatesGujaratOct2026(t *testing.T) {
	// daily = basic 2023 + Rs72.50; monthly = daily x 26 (existing Gujarat convention).
	zoneI := []govRow{
		{"", "13637.00", "524.50", "452.00", "72.50"},
		{"", "13897.00", "534.50", "462.00", "72.50"},
		{"", "14209.00", "546.50", "474.00", "72.50"},
	}
	zoneII := []govRow{
		{"", "13351.00", "513.50", "441.00", "72.50"},
		{"", "13637.00", "524.50", "452.00", "72.50"},
		{"", "13897.00", "534.50", "462.00", "72.50"},
	}
	for _, shops := range []bool{true, false} {
		rows, ref, why := NoticeWageRates("Gujarat", "I", shops, govDay)
		if why != "" || ref == "" {
			t.Fatalf("GJ Zone I shops=%v: ref %q why %q", shops, ref, why)
		}
		for i := range rows { // category carries the employment label; the figures are the test
			zoneI[i].category = rows[i]["category"]
		}
		checkGovRows(t, "GJ Zone I", rows, zoneI)
		rows, _, why = NoticeWageRates("Gujarat", "II", shops, govDay)
		if why != "" {
			t.Fatalf("GJ Zone II shops=%v: %s", shops, why)
		}
		for i := range rows {
			zoneII[i].category = rows[i]["category"]
		}
		checkGovRows(t, "GJ Zone II", rows, zoneII)
	}
	// the April 2026 allowance (Rs60.50) still applies on its last day, not after.
	rows, _, _ := NoticeWageRates("Gujarat", "I", true, "2026-09-30")
	if len(rows) != 3 || rows[0]["vda"] != "60.50" || rows[0]["total_month"] != "13325.00" {
		t.Errorf("GJ 2026-09-30: %v", rows)
	}
	// none of the six special-allowance employments has an October row.
	for _, e := range ruleMWByST[ruleStateKey("Gujarat")] {
		if e.EffectiveFrom == "2026-10-01" {
			for _, x := range []string{"Brick", "Jari", "Readymade", "Salt Pan", "Tobacco"} {
				if strings.Contains(e.ScheduledEmployment, x) {
					t.Errorf("special-allowance employment loaded: %s %s", e.ID, e.ScheduledEmployment)
				}
			}
		}
	}
}

func TestNoticeWageRatesKarnatakaSingleNotification(t *testing.T) {
	// Annexure 4 basic + VDA Rs1030.80; daily = total / 26.
	want := []govRow{
		{"Un Skilled", "24407.23", "938.74", "23376.43", "1030.80"},
		{"Semi-Skilled", "26744.87", "1028.65", "25714.07", "1030.80"},
		{"Skilled", "29316.27", "1127.55", "28285.47", "1030.80"},
		{"Highly Skilled", "32144.82", "1236.33", "31114.02", "1030.80"},
	}
	for _, shops := range []bool{true, false} {
		rows, ref, why := NoticeWageRates("Karnataka", "Zone I", shops, govDay)
		if why != "" || ref == "" {
			t.Fatalf("KA Zone I shops=%v: ref %q why %q", shops, ref, why)
		}
		checkGovRows(t, "KA Zone I", rows, want)
	}
	// the shops lookup picks the 22.05.2026 rows from that day, the old matrix before it.
	for _, c := range []struct{ day, from string }{{"2026-05-21", "2026-04-01"}, {"2026-05-22", "2026-05-22"}, {govDay, "2026-05-22"}} {
		f, ok := ruleMWLookup("Karnataka", "Zone I", "unskilled", "", ruleSchedShops, c.day)
		if !ok || !f.exact || len(f.entries) == 0 {
			t.Fatalf("KA shops %s: ok %v exact %v entries %v", c.day, ok, f.exact, f.entries)
		}
		for _, e := range ruleMWByST[ruleStateKey("Karnataka")] {
			if e.ID == f.entries[0] && e.EffectiveFrom != c.from {
				t.Errorf("KA shops %s picked %s effective %s, want %s", c.day, e.ID, e.EffectiveFrom, c.from)
			}
		}
	}
	// every old shops-matrix row ends 2026-05-21; none still runs into the new notification.
	n := 0
	for _, e := range ruleMWByST[ruleStateKey("Karnataka")] {
		if e.EffectiveFrom == "2026-04-01" && strings.HasPrefix(e.Category, "Only for Shops and Commercial") {
			n++
			if e.EffectiveTo != "2026-05-21" {
				t.Errorf("%s ends %s", e.ID, e.EffectiveTo)
			}
		}
	}
	if n != 48 {
		t.Errorf("old KA shops rows: %d, want 48", n)
	}
	// Annexure 4 values the owner workbook had wrong, now corrected.
	for _, c := range []struct{ zone, skill, basic string }{{"Zone -1", "skilled", "28285.47"}, {"Zone -2", "highly_skilled", "28285.47"}, {"Zone -3", "highly_skilled", "25714.07"}} {
		f, ok := ruleMWLookup("Karnataka", c.zone, c.skill, "", ruleSchedShops, govDay)
		if !ok || !f.exact {
			t.Fatalf("KA %s %s: %v", c.zone, c.skill, f)
		}
		for _, e := range ruleMWByST[ruleStateKey("Karnataka")] {
			if e.ID == f.entries[0] && rateStr(e.BasicMonthly) != c.basic {
				t.Errorf("KA %s %s basic %v want %s", c.zone, c.skill, e.BasicMonthly, c.basic)
			}
		}
	}
}

// Staging re-test of 761f519 (item 10): a KA notice row filled from the old
// shops matrix (16,137 a month, no stored daily rate) had a blank "Total per
// day". A row with no stored daily rate prints monthly ÷ 26; a stored daily
// rate is printed as stored.
func TestNoticeWageRatesDailyFromMonthly(t *testing.T) {
	rows, _, why := NoticeWageRates("Karnataka", "Zone I", true, "2026-05-21")
	if len(rows) == 0 || why != "" {
		t.Fatalf("KA old shops matrix 2026-05-21: %v %q", rows, why)
	}
	if rows[0]["total_month"] != "16137.00" || rows[0]["total_day"] != "620.65" {
		t.Errorf("KA old matrix: %v", rows[0])
	}
	for _, c := range []struct{ st, z string }{{"Gujarat", "I"}, {"Karnataka", "Zone I"}, {"Telangana", "Zone II"}} {
		rows, _, _ := NoticeWageRates(c.st, c.z, true, govDay)
		if len(rows) == 0 {
			t.Errorf("%s: no rows", c.st)
		}
		for _, r := range rows {
			if r["total_day"] == "" {
				t.Errorf("%s %s: blank total per day: %v", c.st, c.z, r)
			}
		}
	}
	// Gujarat stores no daily rate: 13,637 / 26 = 524.50.
	rows, _, _ = NoticeWageRates("Gujarat", "I", true, govDay)
	if rows[0]["total_day"] != "524.50" {
		t.Errorf("GJ daily: %v", rows[0])
	}
}
