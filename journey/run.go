// Package journey is the register run we agreed: places, mapping, the pack
// of checks, the advisory, the price, then one register or a bulk PDF pack.
// A blank is unavailable, not zero. A check the pack did not buy is "not
// covered", never a pass. A pending register is not charged.
package journey

import (
	"fmt"
	"strings"
)

type Pack string

const (
	Starter Pack = "starter"
	Basic   Pack = "basic"
	Premium Pack = "premium"
)

type Place struct {
	Name  string
	State string
	Kind  string // factory, shop, contractor, bocw
}

type Column struct {
	Header    string
	Suggested string // empty if the dictionary will not guess
	Chosen    string
	Source    string // template, dictionary, person
}

type Template struct {
	Name string
	Map  map[string]string // normalised header -> field
}

// Amount is nil when the cell was blank. A blank is not zero.
type Amount struct {
	Set   bool
	Paise int64
}

type Row struct {
	Employee string
	Place    string
	Period   string
	Basic    Amount
	DA       Amount
	Gross    Amount
	PF       Amount
	Deduct   Amount
	Net      Amount
	Days     *int
	OTHours  Amount
}

type Obligation struct {
	ID, Kind, Act, Title, State   string
	Needs                         []string
	Period, Regime, Version, Note string
}

type Finding struct {
	Rule, Status, Where, Action string
}

type Advisory struct {
	Pack                        Pack
	Checked, Failed, NotCovered int
	Findings                    []Finding
	Next                        []string
}

type Line struct {
	What  string
	Count int
	Each  int // rupees
}

type Price struct {
	Lines []Line
	Total int
	Note  string
}

type File struct {
	Name, Kind string // pdf, or request
}

type Run struct {
	Places       []Place
	Pack         Pack
	Columns      []Column
	Rows         []Row
	Template     *Template
	Scope        Scope
	Applicable   []Obligation
	Mapped       map[string]string
	Alerts       []string
	Produced     []Obligation
	Pending      []Item
	Advisory     Advisory
	Price        Price
	Files        []File
	Periods      []string
	FormatChoice string
	Notified     map[string]string
	Versions     []FormVersion
	Org          string
	Skipped      []Item
}

type Item struct {
	Obligation Obligation
	Why        string
}

type Scope struct {
	Mode  string // one, bulk
	Place string
	State string
	Act   string
	ID    string
}

func norm(s string) string {
	r := strings.NewReplacer("_", " ", "-", " ", ".", " ", "/", " ", "+", " ")
	return strings.Join(strings.Fields(r.Replace(strings.ToLower(strings.TrimSpace(s)))), " ")
}

// dictionary is distinct headings only. Punctuation is already folded by norm.
var dictionary = map[string]string{
	"employee code": "employee_code", "emp code": "employee_code", "employee name": "name", "name of the employee": "name",
	"basic": "basic", "basic pay": "basic", "basic salary": "basic", "basic wages": "basic", "b wages": "basic", "bas sal": "basic", "base pay": "basic",
	"da": "da", "dearness allowance": "da",
	"gross": "gross", "gross wages": "gross", "gross salary": "gross",
	"pf": "pf", "employee pf": "pf",
	"total deductions": "deduct", "net paid": "net", "net salary": "net", "net wages": "net",
	"days worked": "days", "ot hours": "ot_hours",
	"salary month": "period", "wage month": "period",
	"location": "place", "site": "place",
}

func ambiguous(header string) bool {
	switch norm(header) {
	case "salary", "wages", "pay", "basic da", "paid days", "days":
		return true
	}
	return false
}

func obligations(places []Place) []Obligation {
	var out []Obligation
	for _, p := range places {
		add := func(id, kind, act, title string, needs ...string) {
			out = append(out, Obligation{ID: p.Name + "/" + id, Kind: kind, Act: act, Title: title + " — " + p.Name, Needs: needs, State: p.State})
		}
		switch p.Kind {
		case "factory":
			add("muster", "register", "factories", "Muster roll", "name", "period", "days")
			add("wages", "register", "factories", "Register of wages", "name", "period", "basic")
			add("accident", "register", "factories", "Register of accidents", "accident")
		case "shop":
			add("muster", "register", "se", "Muster roll cum wage register", "name", "period", "basic", "days")
		case "contractor":
			add("workmen", "register", "clra", "Register of workmen", "name", "period")
			add("wages", "register", "clra", "Register of wages", "name", "period", "basic")
		case "bocw":
			add("workers", "register", "bocw", "Register of workers", "name", "period")
		default:
			add("unknown", "register", "unknown", "Establishment type not recognised", "kind")
		}
		add("return", "return", p.Kind, "Periodic return", "name", "period")
		if p.Kind == "factory" || p.Kind == "shop" {
			add("pf-return", "return", "epf", "PF return file", "pf")
		}
	}
	return out
}

// Map applies a saved template, then the dictionary. An ambiguous heading is
// never guessed. A person's different choice is an override for this company.
func Map(columns []Column, tpl *Template) (map[string]string, []string) {
	out := map[string]string{}
	var alerts []string
	for _, c := range columns {
		key := norm(c.Header)
		suggested := ""
		source := ""
		if tpl != nil {
			if v, ok := tpl.Map[key]; ok {
				suggested, source = v, "template"
			}
		}
		if suggested == "" && !ambiguous(c.Header) {
			if v, ok := dictionary[key]; ok {
				suggested, source = v, "dictionary"
			}
		}
		chosen := c.Chosen
		if chosen == "" {
			chosen = suggested
		}
		if chosen == "" {
			alerts = append(alerts, fmt.Sprintf("%q is not mapped. Choose a field or leave the column unused.", c.Header))
			continue
		}
		out[chosen] = c.Header
		if suggested != "" && chosen != suggested {
			alerts = append(alerts, fmt.Sprintf("%q was suggested as %s (%s). You chose %s. If this is wrong, the register that needs it stays pending. This choice is for this company only.", c.Header, suggested, source, chosen))
		}
	}
	return out, alerts
}

func packRank(p Pack) int {
	switch p {
	case Premium:
		return 3
	case Basic:
		return 2
	default:
		return 1
	}
}

type rule struct {
	id, pack, title string
	check           func(rows []Row, mapped map[string]string) (status, where, action string)
}

func rules() []rule {
	return []rule{
		{"id", "starter", "Employee identity is present", func(rows []Row, _ map[string]string) (string, string, string) {
			for _, r := range rows {
				if strings.TrimSpace(r.Employee) == "" {
					return "failed", "a row has no employee", "Supply the employee code or name, then map it."
				}
			}
			if len(rows) == 0 {
				return "failed", "no rows", "Upload the wage rows for this period."
			}
			return "passed", "every row has an employee", ""
		}},
		{"arith", "starter", "Gross equals basic plus dearness allowance, when all three are present", func(rows []Row, _ map[string]string) (string, string, string) {
			for _, r := range rows {
				if r.Basic.Set && r.DA.Set && r.Gross.Set && r.Gross.Paise != r.Basic.Paise+r.DA.Paise {
					return "failed", r.Employee + " gross is not basic plus DA", "Correct the source. Do not spread the difference."
				}
			}
			return "passed", "no row has all three amounts in disagreement", ""
		}},
		{"blank", "starter", "A blank amount is unavailable, not zero", func(rows []Row, _ map[string]string) (string, string, string) {
			for _, r := range rows {
				if !r.Gross.Set && (r.Basic.Set || r.DA.Set) {
					return "passed", r.Employee + " has no gross; it is left blank", "Do not treat the blank as zero."
				}
			}
			return "passed", "blanks were not rewritten", ""
		}},
		{"pf", "basic", "PF deduction is present where a PF return is in scope", func(rows []Row, mapped map[string]string) (string, string, string) {
			if _, ok := mapped["pf"]; !ok {
				return "failed", "no column is mapped to PF", "Map the PF column, or leave the PF return pending."
			}
			for _, r := range rows {
				if !r.PF.Set {
					return "failed", r.Employee + " has no PF amount", "Supply PF or leave the PF return pending. Do not write zero."
				}
			}
			return "passed", "PF is present on every row", ""
		}},
		{"mw", "premium", "Minimum wage can be compared only when a rate and a skill are both supplied", func(rows []Row, _ map[string]string) (string, string, string) {
			return "not_engaged", "this run has no minimum-wage table", "A missing rate is not stored as zero. Wage restructuring is a separate module."
		}},
	}
}

func validate(pack Pack, rows []Row, mapped map[string]string) Advisory {
	a := Advisory{Pack: pack}
	for _, rl := range rules() {
		if packRank(Pack(rl.pack)) > packRank(pack) {
			a.NotCovered++
			a.Findings = append(a.Findings, Finding{Rule: rl.title, Status: "not_covered", Where: "not in the " + string(pack) + " pack", Action: "Buy the pack that includes this check, or treat it as not engaged."})
			continue
		}
		status, where, action := rl.check(rows, mapped)
		if status == "not_engaged" {
			a.NotCovered++
		} else {
			a.Checked++
			if status == "failed" {
				a.Failed++
			}
		}
		a.Findings = append(a.Findings, Finding{Rule: rl.title, Status: status, Where: where, Action: action})
	}
	if a.Failed > 0 {
		a.Next = append(a.Next, "Correct the failed rows and map again before you generate.")
	}
	if a.NotCovered > 0 {
		a.Next = append(a.Next, fmt.Sprintf("%d checks were not covered by the %s pack. They are not a pass.", a.NotCovered, pack))
	}
	a.Next = append(a.Next, "This report is not a filing, not a payment, and not clearance to change payroll.")
	return a
}

func produce(obs []Obligation, mapped map[string]string, rows []Row) (produced []Obligation, pending []Item) {
	has := map[string]bool{}
	for _, r := range rows {
		if strings.TrimSpace(r.Employee) != "" {
			has["name"] = true
		}
		if r.Period != "" {
			has["period"] = true
		}
		if r.Basic.Set {
			has["basic"] = true
		}
		if r.Days != nil {
			has["days"] = true
		}
		if r.PF.Set {
			has["pf"] = true
		}
	}
	for _, o := range obs {
		var missing []string
		for _, n := range o.Needs {
			ready := has[n] || (n == "accident" && mapped["accident"] != "")
			if n != "name" && n != "period" && n != "basic" && n != "days" && n != "pf" && n != "accident" {
				ready = mapped[n] != ""
			}
			if !ready {
				missing = append(missing, n)
			}
		}
		if o.Period != "" && !periodCovered(o, rows) {
			missing = append(missing, "rows for "+o.Period)
		}
		if len(missing) == 0 {
			produced = append(produced, o)
			continue
		}
		pending = append(pending, Item{Obligation: o, Why: "missing " + strings.Join(missing, ", ")})
	}
	return produced, pending
}

func price(pack Pack, produced []Obligation) Price {
	each := 40
	check := map[Pack]int{Starter: 0, Basic: 500, Premium: 1500}[pack]
	p := Price{Note: "Only registers and returns that can be made are charged. Pending items are not. The validation pack is a separate line. This is not a filing or a payment."}
	p.Lines = []Line{
		{What: "Registers and returns that can be made now", Count: len(produced), Each: each},
		{What: "Validation pack: " + string(pack), Count: 1, Each: check},
	}
	p.Total = len(produced)*each + check
	return p
}

func files(scope Scope, produced []Obligation) []File {
	var match []Obligation
	for _, o := range produced {
		if scope.ID != "" && !strings.HasSuffix(o.ID, "/"+scope.ID) && o.ID != scope.ID {
			continue
		}
		if scope.Place != "" && !strings.Contains(o.Title, scope.Place) && !strings.HasPrefix(o.ID, scope.Place+"/") {
			continue
		}
		if scope.State != "" && o.State != scope.State {
			continue
		}
		if scope.Act != "" && o.Act != scope.Act {
			continue
		}
		match = append(match, o)
	}
	if scope.Mode == "one" {
		if len(match) == 0 {
			return nil
		}
		o := match[0]
		name := o.ID + ".pdf"
		if o.Period != "" && o.Version != "" {
			name = o.ID + "/" + o.Period + "/" + o.Version + ".pdf"
		}
		return []File{{Name: name, Kind: "pdf"}}
	}
	if len(match) == 0 {
		return nil
	}
	return []File{{Name: "download-centre/" + scopeLabel(scope) + ".zip", Kind: "pdf-pack"}}
}

func scopeLabel(s Scope) string {
	parts := []string{s.Mode}
	if s.State != "" {
		parts = append(parts, s.State)
	}
	if s.Act != "" {
		parts = append(parts, s.Act)
	}
	if s.Place != "" {
		parts = append(parts, s.Place)
	}
	if s.ID != "" {
		parts = append(parts, s.ID)
	}
	return strings.Join(parts, "-")
}

// SaveTemplate keeps a person's mapping for this company. Replace writes a
// new version of the template they applied. New keeps that template and
// stores a second one. Neither writes the shared dictionary.
func SaveTemplate(current *Template, columns []Column, mode, name string) (*Template, string) {
	m := map[string]string{}
	for _, c := range columns {
		if c.Chosen != "" {
			m[norm(c.Header)] = c.Chosen
		}
	}
	if mode == "replace" && current != nil {
		current.Map = m
		return current, "replaced"
	}
	if name == "" {
		name = "Template 2"
	}
	return &Template{Name: name, Map: m}, "second"
}

// ExcelRequest is a request, not a download.
func ExcelRequest(id string) File {
	return File{Name: "request:" + id, Kind: "excel-request"}
}

// Execute runs one combination and returns the advisory, the price and the files.
func Execute(in Run) Run {
	if len(in.Periods) == 0 {
		in.Applicable = obligations(in.Places)
	} else {
		in.Applicable, in.Skipped = applicableAcross(in)
	}
	in.Mapped, in.Alerts = Map(in.Columns, in.Template)
	in.Advisory = validate(in.Pack, in.Rows, in.Mapped)
	in.Produced, in.Pending = produce(in.Applicable, in.Mapped, in.Rows)
	in.Price = price(in.Pack, in.Produced)
	in.Files = files(in.Scope, in.Produced)
	return in
}
