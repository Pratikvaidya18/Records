// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// The obligation library used by the scope builder (workstream H). Register
// obligations come from workstream D's governed library (package rrlib,
// REGISTER_MASTER), so scope and the admin library never disagree. The
// sheets rrlib does not carry — INPUT_SCHEMA for the data-required drawer,
// plus APPLICABILITY_MATRIX and STATE_ACT_COVERAGE — come from
// scope_library.v1.json (qa/h_encode_scope_library.py, same workbook sha256).
// Status owner_supplied_unverified.

import (
	_ "embed"
	"encoding/json"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"

	"interim-registers/rrlib"
)

//go:embed scope_library.v1.json
var hScopeLibraryJSON []byte

type hLibRegister struct {
	Key          string   `json:"key"`
	Row          int      `json:"row"`
	StateScope   string   `json:"state_scope"`
	Act          string   `json:"act"`
	StateRules   string   `json:"state_rules"`
	Name         string   `json:"name"`
	FormID       string   `json:"form_id"`
	RuleRef      string   `json:"rule_ref"`
	Gov          string   `json:"gov"`
	Est          string   `json:"est"`
	Scenario     string   `json:"scenario"`
	Industry     string   `json:"industry"`
	Headcount    int      `json:"headcount"`
	Frequency    string   `json:"frequency"`
	FormatType   string   `json:"format_type"`
	MaintainedBy string   `json:"maintained_by"`
	Retention    string   `json:"retention"`
	SLADays      int      `json:"sla_days"`
	Penalty      string   `json:"penalty"`
	LCMapping    string   `json:"lc_mapping"`
	LCReady      string   `json:"lc_ready"`
	Domains      []string `json:"domains"`
	Template     string   `json:"template"`
	AutoGen      string   `json:"auto_gen"`
	Priority     string   `json:"priority"`
	Remarks      string   `json:"remarks"`
}

type hLibMatrixRow struct {
	Row           int    `json:"row"`
	CriterionType string `json:"criterion_type"`
	CriterionKey  string `json:"criterion_key"`
	CriterionVal  string `json:"criterion_value"`
	RegOrReturn   string `json:"register_or_return"`
	ItemType      string `json:"item_type"`
	Act           string `json:"applicable_act"`
	IsApplicable  string `json:"is_applicable"`
	Conditions    string `json:"conditions"`
	Overrides     string `json:"overrides"`
	Notes         string `json:"notes"`
}

type hLibField struct {
	Domain      string `json:"domain"`
	Seq         any    `json:"seq"`
	Field       string `json:"field"`
	Mandatory   bool   `json:"mandatory"`
	Type        string `json:"type"`
	Description string `json:"description"`
	Registers   string `json:"registers"`
	Returns     string `json:"returns"`
}

type hObligationLib struct {
	Version int    `json:"version"`
	Release string `json:"release"`
	Source  struct {
		File   string   `json:"file"`
		SHA256 string   `json:"sha256"`
		Sheets []string `json:"sheets"`
		Status string   `json:"status"`
		Note   string   `json:"note"`
	} `json:"source"`
	Registers []hLibRegister             `json:"registers"`
	Matrix    []hLibMatrixRow            `json:"matrix"`
	Coverage  map[string]map[string]bool `json:"coverage"`
	Schema    []hLibField                `json:"input_schema"`
	byKey     map[string]*hLibRegister
}

var (
	hOblLibOnce sync.Once
	hOblLib     *hObligationLib
)

// hObligationLibrary returns the encoded owner library (parsed once).
func hObligationLibrary() *hObligationLib {
	hOblLibOnce.Do(func() {
		var l hObligationLib
		if err := json.Unmarshal(hScopeLibraryJSON, &l); err != nil {
			panic("platform: scope_library.v1.json: " + err.Error())
		}
		rr, err := rrlib.Load()
		if err != nil {
			panic("platform: obligation library: " + err.Error())
		}
		if rr.Source.SHA256 != l.Source.SHA256 {
			panic("platform: scope_library.v1.json and the obligation library come from different workbooks")
		}
		l.Registers = hRegistersFrom(rr)
		l.byKey = map[string]*hLibRegister{}
		for i := range l.Registers {
			l.byKey[l.Registers[i].Key] = &l.Registers[i]
		}
		hOblLib = &l
	})
	return hOblLib
}

// hRegistersFrom maps rrlib's REGISTER_MASTER rows to the scope builder's
// register shape (numeric threshold and SLA, split domains, "-" as blank).
func hRegistersFrom(rr *rrlib.Library) []hLibRegister {
	dash := func(v string) string {
		if v == "-" {
			return ""
		}
		return v
	}
	var out []hLibRegister
	for _, o := range rr.Obligations {
		if o.Kind != "register" {
			continue
		}
		f := o.Fields
		hc, _ := strconv.Atoi(strings.TrimSpace(f["headcount_threshold"]))
		sla, _ := strconv.Atoi(strings.TrimSpace(f["sla_days"]))
		var doms []string
		for _, d := range strings.Split(f["data_domains_required"], ",") {
			if d = strings.TrimSpace(d); d != "" {
				doms = append(doms, d)
			}
		}
		out = append(out, hLibRegister{Key: o.Key, Row: o.SourceRow, StateScope: o.State, Act: o.Act, StateRules: dash(f["state_rules_reference"]),
			Name: o.Name, FormID: dash(o.FormID), RuleRef: dash(f["rule_reference"]), Gov: o.AG, Est: o.EstType, Scenario: o.Scenario,
			Industry: dash(f["industry_applicability"]), Headcount: hc, Frequency: o.Frequency, FormatType: f["format_type"],
			MaintainedBy: f["maintained_by"], Retention: dash(f["retention_period"]), SLADays: sla, Penalty: dash(f["penalty_for_non_maintenance"]),
			LCMapping: dash(f["labour_code_mapping"]), LCReady: f["labour_code_ready"], Domains: doms, Template: o.OwnerTpl, AutoGen: o.AutoGen,
			Priority: f["priority_tier"], Remarks: dash(f["remarks"])})
	}
	return out
}

func (l *hObligationLib) sourceCite(sheet string, row int) string {
	return l.Source.File + " · " + sheet + " row " + hItoa(row) + " (" + l.Source.Status + ", sha256 " + l.Source.SHA256[:12] + "…)"
}

// hActCodeOf maps an owner act name to the engine's act code.
func hActCodeOf(act string) string {
	a := strings.ToLower(act)
	switch {
	case strings.Contains(a, "contract labour"):
		return "clra"
	case strings.Contains(a, "bocw"):
		return "bocw"
	case strings.Contains(a, "ismw"):
		return "ismw"
	case strings.Contains(a, "minimum wages"):
		return "mw"
	case strings.Contains(a, "factories"):
		return "factories"
	case strings.Contains(a, "payment of wages"):
		return "pow"
	case strings.Contains(a, "ease of compliance"):
		return "eoc"
	case strings.Contains(a, "shops"):
		return "se"
	case strings.Contains(a, "bonus"):
		return "bonus"
	case strings.Contains(a, "esi"):
		return "esi"
	case strings.Contains(a, "epf"):
		return "pf"
	case strings.Contains(a, "gratuity"):
		return "pg"
	case strings.Contains(a, "maternity"):
		return "mb"
	case strings.Contains(a, "equal remuneration"):
		return "er"
	case strings.Contains(a, "standing orders"):
		return "ieso"
	case strings.Contains(a, "posh"):
		return "posh"
	case strings.Contains(a, "employment exchanges"):
		return "ee"
	case strings.Contains(a, "child labour"):
		return "cl"
	case strings.Contains(a, "compensation"):
		return "ec"
	case strings.Contains(a, "apprentices"):
		return "apprentices"
	}
	return "other"
}

// hCoverageColumn is the STATE_ACT_COVERAGE column for an act code.
var hCoverageColumn = map[string]string{"clra": "CLRA 1970", "mw": "MW Act 1948", "se": "S&E Act", "factories": "Factories Act", "bocw": "BOCW Act",
	"pf": "EPF Act", "esi": "ESI Act", "bonus": "Bonus Act", "pg": "Gratuity Act", "mb": "MB Act", "er": "ER Act", "pt": "PT Act", "lwf": "LWF Act",
	"ieso": "IE(SO) Act", "ismw": "ISMW Act", "apprentices": "Apprentices Act"}

// hRegistrationFor is the location registration that shows an act is
// registered (so its threshold is treated as met).
var hRegistrationFor = map[string]string{"pf": "pf_code", "esi": "esi_code", "clra": "clra_licence", "ismw": "clra_licence",
	"factories": "factory_licence", "se": "se", "bocw": "bocw_registration"}

var hFormTokenRe = regexp.MustCompile(`(?i)\bform\s+([0-9a-z]+)\b`)

// hFormTokens extracts "form xiii" tokens from an owner form id such as
// "EoC Form A / Form XIII".
func hFormTokens(s string) []string {
	var out []string
	for _, m := range hFormTokenRe.FindAllStringSubmatch(s, -1) {
		out = append(out, "form "+strings.ToLower(m[1]))
	}
	return out
}

// hEstMatch decides an owner establishment_type against a location: matched,
// and a trigger text; unknown=true when the location facts cannot decide it.
func hEstMatch(est string, facts ScopeLocationFacts) (ok bool, unknown bool, trigger string) {
	has := func(t string) bool { return contains(facts.EstablishmentType, t) }
	scen := func(t string) bool { return contains(facts.Scenarios, t) }
	e := strings.ToLower(est)
	switch {
	case strings.HasPrefix(e, "contractor engaging interstate"):
		if !has("contractor_site") {
			return false, false, ""
		}
		if scen("interstate_migrants") {
			return true, false, "contractor site employing inter-state migrant workers"
		}
		return false, true, "contractor site: inter-state migrant workers not recorded (home_state of workers not supplied)"
	case strings.HasPrefix(e, "contractor"):
		return has("contractor_site"), false, "establishment type contractor_site"
	case strings.HasPrefix(e, "construction"):
		return has("bocw_site"), false, "establishment type bocw_site"
	case strings.HasPrefix(e, "factory"):
		return has("factory"), false, "establishment type factory"
	case strings.HasPrefix(e, "shop"):
		return has("shop") || has("commercial"), false, "establishment type shop/commercial"
	case strings.HasPrefix(e, "any (scheduled employment)"):
		if len(facts.EstablishmentType) == 0 {
			return false, true, "establishment type not supplied"
		}
		return true, false, "scheduled employment (" + strings.Join(facts.EstablishmentType, "/") + "): owner library applies the Minimum Wages registers to every establishment type"
	case strings.HasPrefix(e, "any (10+ women)"):
		if scen("women_employees") {
			return true, false, "women employees present"
		}
		return false, false, ""
	case strings.HasPrefix(e, "designated trades"):
		if scen("apprentices") {
			return true, false, "apprentices engaged"
		}
		return false, true, "apprentices engaged? not recorded"
	case strings.HasPrefix(e, "any"):
		return true, false, "any establishment (" + est + ")"
	}
	return false, true, "establishment type " + est + " not modelled"
}

func hItoa(n int) string {
	neg := n < 0
	if neg {
		n = -n
	}
	var b [20]byte
	i := len(b)
	for {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
		if n == 0 {
			break
		}
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}

// schemaFor returns the INPUT_SCHEMA fields of the given owner domains.
func (l *hObligationLib) schemaFor(domains []string) []hLibField {
	want := map[string]bool{}
	for _, d := range domains {
		switch strings.ToLower(d) {
		case "attleave", "attendance/leave", "attendance":
			want["Attendance/Leave"] = true
		case "employee":
			want["Employee"] = true
		case "earnings":
			want["Earnings"] = true
		case "accident":
			want["Accident"] = true
		}
	}
	out := []hLibField{}
	for _, f := range l.Schema {
		if want[f.Domain] {
			out = append(out, f)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Domain != out[j].Domain {
			return out[i].Domain < out[j].Domain
		}
		return out[i].Mandatory && !out[j].Mandatory
	})
	return out
}
