package platform

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"testing"

	"interim-registers/workforce"
)

func TestTwoHundredClientsTwentyThousandRegistersStayInTheirTenant(t *testing.T) {
	st := &fileState{Orgs: map[string]workforce.Org{}, Locations: map[string]workforce.Location{}, Datasets: map[string]workforce.Dataset{}, Bundles: map[string]Bundle{}}
	const clients = 200
	const perClient = 100
	sum := sha256.Sum256([]byte("issued-file"))
	sha := hex.EncodeToString(sum[:])
	for c := 0; c < clients; c++ {
		org := fmt.Sprintf("org-%03d", c)
		st.Orgs[org] = workforce.Org{ID: org, Name: "Client " + org, Kind: "company"}
		st.Locations[org+"/loc"] = workforce.Location{ID: "loc", OrgID: org, Name: "Site", State: "Karnataka", City: "Bengaluru"}
		st.Datasets[org+"/ds"] = workforce.Dataset{ID: "ds", OrgID: org, Origin: "upload"}
		b := Bundle{ID: "bdl", OrgID: org, Request: workforce.BundleRequest{DatasetID: "ds"}}
		for n := 0; n < perClient; n++ {
			b.Items = append(b.Items, BundleItem{
				FormatID: fmt.Sprintf("form-%03d", n), LocationID: "loc", Period: "2026-09", PDFSHA256: sha,
			})
		}
		st.Bundles[org] = b
	}
	p := projectState(st)
	if p.Tenants != clients || p.Locations != clients || p.Datasets != clients || len(p.Outputs) != clients*perClient {
		t.Fatalf("tenants %d locations %d datasets %d outputs %d", p.Tenants, p.Locations, p.Datasets, len(p.Outputs))
	}
	per := map[string]int{}
	seen := map[string]bool{}
	for _, o := range p.Outputs {
		if o.Dataset != "ds" || o.Location != "loc" || o.SHA != sha || o.Tenant == "" {
			t.Fatalf("bad row %+v", o)
		}
		if seen[o.ID] {
			t.Fatalf("id %s reused across tenants", o.ID)
		}
		seen[o.ID] = true
		per[o.Tenant]++
	}
	if len(per) != clients {
		t.Fatalf("tenants with output %d", len(per))
	}
	for org, n := range per {
		if n != perClient {
			t.Fatalf("%s has %d", org, n)
		}
	}
}

func TestProjectionSkipsARegisterWithNoFileOrNoDataset(t *testing.T) {
	sum := sha256.Sum256([]byte("issued-file"))
	sha := hex.EncodeToString(sum[:])
	st := &fileState{
		Orgs:      map[string]workforce.Org{"o": {ID: "o", Name: "O", Kind: "company"}},
		Locations: map[string]workforce.Location{"l": {ID: "l", OrgID: "o", Name: "L", State: "Karnataka", City: "Bengaluru"}},
		Datasets:  map[string]workforce.Dataset{"d": {ID: "d", OrgID: "o", Origin: "upload"}},
		Bundles: map[string]Bundle{
			"draft": {ID: "b1", OrgID: "o", Request: workforce.BundleRequest{DatasetID: "d"}, Items: []BundleItem{{FormatID: "f", LocationID: "l", Period: "2026-09"}}},
			"lost":  {ID: "b2", OrgID: "o", Items: []BundleItem{{FormatID: "f", LocationID: "l", Period: "2026-09", PDFSHA256: sha}}},
		},
	}
	if n := len(projectState(st).Outputs); n != 0 {
		t.Fatalf("projected %d", n)
	}
}
