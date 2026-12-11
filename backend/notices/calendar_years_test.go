package notices

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestCalendarDefaultUnchanged: with the shipped pack the default calendar is
// still the 2026 file and resolution is unchanged for empty, 2026 and
// unknown years.
func TestCalendarDefaultUnchanged(t *testing.T) {
	p := loadPack(t)
	if p.Calendar == nil || p.Calendar.Year != 2026 {
		t.Fatalf("default calendar = %+v, want the 2026 file", p.Calendar)
	}
	if got := p.CalendarYears(); !reflect.DeepEqual(got, []int{2026}) {
		t.Fatalf("years = %v", got)
	}
	for _, y := range []string{"", "2026", " 2026 ", "2031", "abc"} {
		if p.CalendarFor(y) != p.Calendar {
			t.Errorf("CalendarFor(%q) is not the default", y)
		}
	}
	src := Source{Location: Location{State: "Maharashtra"}, Data: Data{Fields: map[string]string{"holidays_source": HolidaySourceCalendar}}}
	if got, want := p.ResolveSource(src), Resolve(src, p.Calendar); !reflect.DeepEqual(got, want) {
		t.Fatalf("ResolveSource differs from Resolve with the 2026 calendar")
	}
}

// TestCalendarPerYearFromData proves the year is picked from the pack's data
// files, not from code: a pack copy with an extra year file serves it when
// calendar_year asks for it. The extra file is a TEST FIXTURE (the 2026
// rows relabelled); it is not shipped and states no real holiday.
func TestCalendarPerYearFromData(t *testing.T) {
	src, err := filepath.Abs(packDir(t))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(src, "holiday_calendar_2026.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c map[string]any
	if err := json.Unmarshal(b, &c); err != nil {
		t.Fatal(err)
	}
	c["year"] = 2099
	c["label"] = "TEST FIXTURE 2099"
	c["states"] = map[string]any{"Maharashtra": []map[string]string{{"date": "2099-01-01", "day": "Thursday", "holiday": "TEST FIXTURE"}}}
	fx, _ := json.Marshal(c)
	if err := os.WriteFile(filepath.Join(dir, "holiday_calendar_2099.json"), fx, 0o644); err != nil {
		t.Fatal(err)
	}
	mb, err := os.ReadFile(filepath.Join(src, "SOURCE_MANIFEST.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(mb, &m); err != nil {
		t.Fatal(err)
	}
	m["files"] = append(m["files"].([]any), map[string]any{"path": "holiday_calendar_2099.json", "sha256": sha256Hex(fx)})
	mb, _ = json.Marshal(m)
	_ = os.Chmod(filepath.Join(dir, "SOURCE_MANIFEST.json"), 0o644)
	if err := os.WriteFile(filepath.Join(dir, "SOURCE_MANIFEST.json"), mb, 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := LoadPack(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.CalendarYears(), []int{2026, 2099}) || p.Calendar.Year != 2099 {
		t.Fatalf("years %v default %d", p.CalendarYears(), p.Calendar.Year)
	}
	if p.CalendarFor("2026").Year != 2026 || p.CalendarFor("2099").Year != 2099 {
		t.Fatal("CalendarFor does not pick by year")
	}
	s := Source{Location: Location{State: "Maharashtra"}, Data: Data{Fields: map[string]string{"holidays_source": HolidaySourceCalendar, "calendar_year": "2026"}}}
	e := p.ResolveSource(s)
	if e.ListSources["holidays"] != "calendar: "+p.Calendars[2026].Label || e.Lists["holidays"][0]["date"][:4] != "2026" {
		t.Fatalf("calendar_year 2026 resolved to %v %v", e.ListSources["holidays"], e.Lists["holidays"][0])
	}
	s.Data.Fields["calendar_year"] = "2099"
	if e := p.ResolveSource(s); e.Lists["holidays"][0]["holiday"] != "TEST FIXTURE" {
		t.Fatalf("calendar_year 2099 resolved to %v", e.Lists["holidays"])
	}
	// a year file whose hash is not the manifest's is refused
	if err := os.WriteFile(filepath.Join(dir, "holiday_calendar_2099.json"), append(fx, ' '), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadPack(dir); err == nil {
		t.Fatal("tampered year file accepted")
	}
}
