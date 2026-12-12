package platform

import (
	"fmt"
	"strings"
	"testing"
)

// Team gap 2: a realistic bulk location file (mixed states, "S&E" written
// several ways, MW zones, industry tags, LIN registrations) imports in one
// go; a bad industry tag is refused with its row and column.
func TestBulkLocationFileRealistic(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("bulk-real@example.com")
	type site struct{ state, types, zone, tags string }
	sites := []site{
		{"Karnataka", "S&E", "Zone I", "retail"},
		{"Maharashtra", "Shops & Establishment", "Zone I", "it_ites"},
		{"Telangana", "shop;commercial", "Zone I", "warehousing_logistics"},
		{"Tamil Nadu", "factory", "", "manufacturing;textiles"},
		{"Delhi", "S & E", "", "hospitality"},
		{"Gujarat", "factory;contractor_site", "Zone II", "pharma"},
	}
	var locs, regs [][]string
	for i := 0; i < 30; i++ {
		s := sites[i%len(sites)]
		code := fmt.Sprintf("KMG-%03d", i+1)
		r := locRowOf(code, fmt.Sprintf("Synthetic %s branch %02d", s.state, i+1), "", fmt.Sprintf("%06d", 400001+i), s.state, s.types, "")
		setCol(r, "MW Zone", s.zone)
		setCol(r, "Industry Tags", s.tags)
		if strings.Contains(s.types, "contractor_site") {
			setCol(r, "Principal Employer", "Synthetic Principal Ltd")
		}
		locs = append(locs, r)
		regs = append(regs, []string{code, "lin", fmt.Sprintf("LIN-SYN-%04d", i+1), ""})
	}
	m := a.startImport(importWorkbook(t, nil, locs, nil, regs))
	if m["status"] != "ready" {
		t.Fatalf("realistic bulk file: %v", m["errors"])
	}
	orgMustStatus(t, a.do("POST", "/onboarding/imports/"+m["id"].(string)+"/commit", nil), 200, "commit")
	ls := a.do("GET", "/locations?limit=100", nil).json(t)["locations"].([]any)
	if len(ls) != 30 {
		t.Fatalf("locations after import: %d", len(ls))
	}
	withLIN := 0
	for _, x := range ls {
		l := x.(map[string]any)
		if reg, _ := l["registrations"].(map[string]any); reg != nil && strings.HasPrefix(fmt.Sprint(reg["lin"]), "LIN-SYN-") {
			withLIN++
		}
		if types := fmt.Sprint(l["establishment_types"]); strings.Contains(types, "S&E") || strings.Contains(types, "S & E") {
			t.Fatalf("S&E not normalised: %v", l)
		}
	}
	if withLIN != 30 {
		t.Fatalf("LIN on %d of 30 locations", withLIN)
	}

	bad := [][]string{setCol(locRowOf("KMG-900", "Synthetic bad tag", "", "560001", "Karnataka", "shop", ""), "Industry Tags", "rocketry")}
	m = a.startImport(importWorkbook(t, nil, bad, nil, nil))
	if m["status"] == "ready" || !strings.Contains(strings.ToLower(fmt.Sprint(m["errors"])), "industry") {
		t.Fatalf("bad industry tag accepted: %v", m)
	}
}

// Team gap 4: a location code outside the rule (2-20 of A-Z, 0-9, _ and -,
// starting with a letter or digit) is refused with the rule in the message.
func TestBulkLocationCodeRule(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("bulk-code@example.com")
	m := a.startImport(importWorkbook(t, nil, [][]string{locRowOf("kmg 001!", "Synthetic bad code", "", "560001", "Karnataka", "shop", "")}, nil, nil))
	if m["status"] == "ready" || !strings.Contains(strings.ToLower(fmt.Sprint(m["errors"])), "code") {
		t.Fatalf("bad location code accepted: %v", m)
	}
	t.Logf("refusal: %v", m["errors"])
}
