package platform

import (
	"strings"
	"testing"

	"interim-registers/workforce"
)

func TestEstablishmentAliases(t *testing.T) {
	for _, c := range []struct {
		in   string
		want string
	}{
		{"S&E", "shop;commercial"}, {"s & e", "shop;commercial"}, {"S.E.", "shop;commercial"}, {"Shops & Establishments", "shop;commercial"},
		{"shops and establishments", "shop;commercial"}, {"Shop", "shop"}, {"SHOPS", "shop"}, {"Commercial", "commercial"},
		{"Factory", "factory"}, {"BOCW", "bocw_site"}, {"Contractor", "contractor_site"}, {"contractor-site", "contractor_site"},
		{"Motor Transport", "motor_transport"}, {"spaceship", ""},
	} {
		got := strings.Join(establishmentTypeAlias(c.in), ";")
		if got != c.want {
			t.Errorf("type %q → %q, want %q", c.in, got, c.want)
		}
	}
	for _, c := range []struct{ in, want string }{
		{"S&E", "se"}, {"Shops & Establishments", "se"}, {"shop", "se"}, {"Commercial", "se"}, {"se", "se"},
		{"Factory", "factory"}, {"BOCW", "construction"}, {"Construction", "construction"}, {"Other", "other"}, {"Contractor", ""},
	} {
		if got := establishmentCategoryAlias(c.in); got != c.want {
			t.Errorf("category %q → %q, want %q", c.in, got, c.want)
		}
	}
}

func TestInputLocationsAcceptSandE(t *testing.T) {
	raw := karmaUploadBase()
	raw["Locations"] = rawOf("Locations", []string{"location_name", "state", "city", "establishment_types"},
		[]string{"Synthetic site", "Tamil Nadu", "Chennai", "S&E; Factory"})
	pu, errs := parseUpload(raw, nil, "test", false)
	if len(errs) > 0 {
		t.Fatalf("errors %+v", errs)
	}
	if got := strings.Join(pu.newLocs[0].EstablishmentTypes, ";"); got != "shop;commercial;factory" {
		t.Fatalf("types %q", got)
	}
	raw["Locations"] = rawOf("Locations", []string{"location_name", "state", "city", "establishment_types"},
		[]string{"Synthetic site", "Tamil Nadu", "Chennai", "spaceship"})
	_, errs = parseUpload(raw, nil, "test", false)
	if len(errs) == 0 || !strings.Contains(errs[0].Message, "S&E (Shops and Establishments) is not a separate type") {
		t.Fatalf("hint missing: %+v", errs)
	}
}

func TestLocationProfileAcceptsSandE(t *testing.T) {
	var l = locationForAliasTest()
	var p LocationProfile
	if errs := locationApplyTypes(&l, &p, locationProfileInput{Establishment: "S&E"}); len(errs) > 0 {
		t.Fatalf("S&E category refused: %v", errs)
	}
	if strings.Join(l.EstablishmentTypes, ";") != "shop;commercial" || p.Establishment != "se" {
		t.Fatalf("types %v category %q", l.EstablishmentTypes, p.Establishment)
	}
	l, p = locationForAliasTest(), LocationProfile{}
	if errs := locationApplyTypes(&l, &p, locationProfileInput{EstablishmentTypes: []string{"Shops & Establishments", "BOCW"}}); len(errs) > 0 {
		t.Fatalf("aliases refused: %v", errs)
	}
	if got := strings.Join(l.EstablishmentTypes, ";"); got != "shop;commercial;bocw_site" {
		t.Fatalf("types %q", got)
	}
}

func locationForAliasTest() workforce.Location {
	return workforce.Location{ID: "loc-alias", OrgID: "org-alias", Name: "Alias site", State: "Karnataka", City: "Bengaluru"}
}
