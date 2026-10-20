package library

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"

	"interim-registers/workforce"
)

func mustLoad(t *testing.T) *Catalogue {
	t.Helper()
	c, err := Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return c
}

func TestLoadCountsAndOrder(t *testing.T) {
	c := mustLoad(t)
	all := c.All()
	if len(all) < 400 {
		t.Fatalf("got %d entries, want >= 400", len(all))
	}
	for i := 1; i < len(all); i++ {
		if less(all[i], all[i-1]) {
			t.Fatalf("All() not sorted at %d: %s before %s", i, all[i-1].ID, all[i].ID)
		}
	}
	for _, e := range all {
		got, ok := c.Get(e.ID)
		if !ok || got.ID != e.ID {
			t.Fatalf("Get(%q) failed", e.ID)
		}
		if e.Source.Origin == KarmaOrigin || e.Source.Origin == OwnerTemplateOrigin || e.Source.Origin == ResearchedOrigin || e.Source.Origin == GazetteCopyOrigin { // gazette copies: gazette_copy_test.go
			continue // checked in karma_test.go and coverage_layouts_test.go
		}
		if e.Status != "source_format" || e.Source.Origin != "owner_supplied" || e.Regime != "pre_code" {
			t.Errorf("%s: status/origin/regime = %q/%q/%q", e.ID, e.Status, e.Source.Origin, e.Regime)
		}
	}
	if _, ok := c.Get("no-such-format"); ok {
		t.Fatal("Get of unknown id succeeded")
	}
}

func TestKarnatakaFormT(t *testing.T) {
	c := mustLoad(t)
	found := false
	for _, e := range c.Filter("", "Karnataka", "", "") {
		if e.FormCode != "Form T" || len(e.Columns) < 20 {
			continue
		}
		for _, col := range e.Columns {
			if col.Binding == "emp.name" {
				found = true
			}
		}
	}
	if !found {
		t.Fatal("no Karnataka Form T entry with >= 20 columns and emp.name bound")
	}
}

func TestSourceHashesMatchManifest(t *testing.T) {
	raw, err := os.ReadFile("../../formats/SOURCE_MANIFEST.json")
	if err != nil {
		t.Fatalf("read manifest: %v", err)
	}
	var m struct {
		Files []struct {
			Path   string `json:"path"`
			SHA256 string `json:"sha256"`
		} `json:"files"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("decode manifest: %v", err)
	}
	want := map[string]string{}
	for _, f := range m.Files {
		want[f.Path] = f.SHA256
	}
	c := mustLoad(t)
	covered := map[string]bool{}
	for _, e := range c.All() {
		if e.Source.Origin == KarmaOrigin || e.Source.Origin == OwnerTemplateOrigin || e.Source.Origin == ResearchedOrigin || e.Source.Origin == GazetteCopyOrigin { // gazette copies: gazette_copy_test.go
			continue // karma_test.go; coverage_layouts_test.go (sources cited, not committed)
		}
		sha, ok := want[e.Source.Path]
		if !ok {
			t.Errorf("%s: source path %q not in manifest", e.ID, e.Source.Path)
			continue
		}
		if sha != e.Source.SHA256 {
			t.Errorf("%s: sha256 %s, manifest %s", e.ID, e.Source.SHA256, sha)
		}
		covered[e.Source.Path] = true
	}
	for p := range want {
		if !covered[p] {
			t.Errorf("manifest file %q has no catalogue entry", p)
		}
	}
}

func TestValidBinding(t *testing.T) {
	good := []string{"", "emp.name", "emp.uan", "month.net_paid", "earn.basic", "deduct.pf", "att.day:1", "att.day:31",
		"leave.EL", "loc.principal_employer", "loc.registrations.pf_code", "org.name", "calc.serial",
		"event.fines.amount", "event.advances.installment", "sign.employee", "sign.employer",
		"blank_by_design", "emp.nature_of_work", "emp.aadhaar_masked", "month.ot_rate", "month.leave_closing", "earn.washing_allowance",
		"calc.age_sex", "calc.count_men", "event.damages.showed_cause", "event.advances.date_amount", "acc.notice_date", "mat.leave_s10",
		"emp.surname", "emp.home_state", "emp.journey_paid_date", "month.payment_ref", "month.wage_period_kind", "att.in:1", "att.out:31",
		"rate.basic", "rate.allowances", "leave.CL.closing", "leave.EL.opening", "bonus.amount", "event.recoveries.type", "event.fines.type",
		"calc.year_salary_wage", "calc.year_days_worked", "calc.cal_year_days_worked", "calc.period_from_to", "calc.allowances",
		"deduct.society", "earn.leave_wages"}
	for _, b := range good {
		if !ValidBinding(b) {
			t.Errorf("ValidBinding(%q) = false", b)
		}
	}
	bad := []string{"emp", "emp.salary", "emp.name.x", "month.attendance", "earn.gross", "deduct.loan", "att.day:0",
		"att.day:32", "att.day:01", "att.day:", "att.day:x", "leave.el", "loc.registrations", "loc.registrations.PF",
		"org.pan", "calc.total", "event.fines", "event.bonus.amount", "sign.witness", "foo.bar", " emp.name", "EMP.name",
		"blank_by_design.x", "blank", "acc", "acc.bogus", "mat.bogus", "mat.advance.date", "event.fines.bogus", "emp.aadhaar",
		"att.in:0", "att.out:32", "att.in:", "att.in:01", "rate.hra", "rate", "leave.CL.balance", "leave.cl.closing", "leave.EL.closing.x",
		"bonus.bogus", "bonus", "event.recoveries", "calc.year_wages", "deduct.loan"}
	for _, b := range bad {
		if ValidBinding(b) {
			t.Errorf("ValidBinding(%q) = true", b)
		}
	}
}

func TestValidationRejectsBadEntries(t *testing.T) {
	base := workforce.FormatEntry{ID: "x-test", ActCode: "clra", State: "Karnataka", Title: "Test", Regime: "pre_code",
		Columns: []workforce.Column{{Key: "c01", Label: "Name", Binding: "emp.name", Confidence: 0.9}}}
	if err := ValidateEntry(base); err != nil {
		t.Fatalf("valid entry rejected: %v", err)
	}
	badBinding := base
	badBinding.Columns = []workforce.Column{{Key: "c01", Binding: "emp.salary"}}
	dupKey := base
	dupKey.Columns = []workforce.Column{{Key: "c01"}, {Key: "c01"}}
	badHeader := base
	badHeader.HeaderFields = []workforce.HeaderField{{Label: "Month", Binding: "calc.month"}}
	noTitle := base
	noTitle.Title = ""
	for name, e := range map[string]workforce.FormatEntry{"binding": badBinding, "dup key": dupKey, "header": badHeader, "title": noTitle} {
		if err := ValidateEntry(e); err == nil {
			t.Errorf("%s: invalid entry accepted", name)
		}
	}
	doc := `{"schema":"records-format-catalogue-v2","formats":[{"id":"a","act_code":"se","state":"Goa","title":"T",
		"columns":[{"key":"c01","binding":"att.day:40"}]}]}`
	if _, err := Parse([]byte(doc)); err == nil || !strings.Contains(err.Error(), "att.day:40") {
		t.Errorf("Parse accepted bad binding: %v", err)
	}
	dup := `{"schema":"records-format-catalogue-v2","formats":[{"id":"a","act_code":"se","state":"Goa","title":"T"},
		{"id":"a","act_code":"se","state":"Goa","title":"T"}]}`
	if _, err := Parse([]byte(dup)); err == nil {
		t.Error("Parse accepted duplicate ids")
	}
	if _, err := Parse([]byte(`{"schema":"other","formats":[]}`)); err == nil {
		t.Error("Parse accepted wrong schema")
	}
}

func TestEmbeddedEntriesValid(t *testing.T) {
	c := mustLoad(t)
	for _, e := range c.All() {
		if err := ValidateEntry(e); err != nil {
			t.Error(err)
		}
	}
}

// Daily attendance columns must run 1..N without holes or repeats; the
// renderer extends a short run to the month's length, but cannot recover a
// day whose column was left unbound in the middle of the grid.
func TestDayColumnsContiguous(t *testing.T) {
	c := mustLoad(t)
	for _, e := range c.All() {
		var days []int
		for _, col := range e.Columns {
			if rest, ok := strings.CutPrefix(col.Binding, "att.day:"); ok {
				n, _ := strconv.Atoi(rest)
				days = append(days, n)
			}
		}
		for i, d := range days {
			if d != i+1 {
				t.Errorf("%s: day columns %v are not 1..%d in order", e.ID, days, len(days))
				break
			}
		}
	}
}

func TestFilter(t *testing.T) {
	c := mustLoad(t)
	clra := c.Filter("clra", "", "", "")
	if len(clra) == 0 {
		t.Fatal("no clra entries")
	}
	for _, e := range clra {
		if e.ActCode != "clra" {
			t.Fatalf("Filter(clra) returned %s (%s)", e.ID, e.ActCode)
		}
	}
	ka := c.Filter("CLRA", "karnataka", "pre_code", "overtime")
	if len(ka) == 0 {
		t.Fatal("no Karnataka CLRA overtime register")
	}
	for _, e := range ka {
		if e.State != "Karnataka" || e.ActCode != "clra" || !strings.Contains(strings.ToLower(e.Title+e.ID), "overtime") {
			t.Fatalf("unexpected match %s", e.ID)
		}
	}
	for _, e := range c.Filter("", "", "labour_code", "") {
		if e.Source.Origin != KarmaOrigin && e.Source.Origin != GazetteCopyOrigin {
			t.Fatalf("labour_code filter returned owner entry %s", e.ID)
		}
	}
	if got := c.Filter("", "", "", "zzzz-no-match"); len(got) != 0 {
		t.Fatalf("nonsense query matched %d", len(got))
	}
	if got := c.Filter("", "", "", ""); len(got) != c.Len() {
		t.Fatalf("empty filter returned %d of %d", len(got), c.Len())
	}
}

func TestMerge(t *testing.T) {
	c := mustLoad(t)
	n := c.Len()
	cw := len(c.Filter("code_wages", "Central", "labour_code", ""))
	existing := c.All()[0]
	if err := c.Merge([]workforce.FormatEntry{existing}); err == nil {
		t.Fatal("Merge accepted a duplicate id")
	}
	if c.Len() != n {
		t.Fatal("failed Merge changed the catalogue")
	}
	extra := workforce.FormatEntry{ID: "code-wages-central-test", Act: "Code on Wages, 2019", ActCode: "code_wages", State: "Central",
		FormCode: "Form I", Title: "Researched test entry", Regime: "labour_code", Status: "source_format",
		Source:  workforce.FormatSource{Type: "researched", Origin: "researched_official", Cite: "test"},
		Columns: []workforce.Column{{Key: "c01", Label: "Name", Binding: "emp.name", Confidence: 0.9}}}
	if err := c.Merge([]workforce.FormatEntry{extra, extra}); err == nil {
		t.Fatal("Merge accepted duplicate ids within the batch")
	}
	if err := c.Merge([]workforce.FormatEntry{extra}); err != nil {
		t.Fatalf("Merge: %v", err)
	}
	if c.Len() != n+1 {
		t.Fatalf("Len = %d, want %d", c.Len(), n+1)
	}
	if got, ok := c.Get(extra.ID); !ok || got.Title != extra.Title {
		t.Fatal("merged entry not retrievable")
	}
	if got := c.Filter("code_wages", "Central", "labour_code", ""); len(got) != cw+1 {
		t.Fatalf("Filter after merge = %d", len(got))
	}
}
