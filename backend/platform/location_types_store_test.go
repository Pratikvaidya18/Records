// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"os"
	"strconv"
	"testing"
	"time"

	"interim-registers/workforce"
)

// CS-04 (central-sphere test on staging 2bcae11, 14 Dec 2026): POST /locations
// accepted ismw, but the Postgres rows kept only five types, so a read (and
// so PUT /locations/{id}/profile) came back as ['contractor_site'].
func TestEstablishmentKindAcceptsEveryLocationType(t *testing.T) {
	for _, k := range establishmentTypes {
		if !establishmentKind(k) {
			t.Errorf("%s is accepted by the API but would not be stored", k)
		}
	}
	if establishmentKind("warehouse") {
		t.Error("unknown type stored")
	}
	got := mergeStoredTypes([]string{"contractor_site"}, []string{"contractor_site", "ismw", "bogus"})
	if len(got) != 2 || got[0] != "contractor_site" || got[1] != "ismw" {
		t.Fatalf("merge: %v", got)
	}
}

func TestLocationProfileKeepsISMWType(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("ismw-keep" + "@" + "example.com")
	r := a.do("POST", "/locations", map[string]any{"name": "Synthetic ISMW Site", "state": "Maharashtra", "city": "Mumbai", "pin": "400001",
		"establishment_types": []string{"contractor_site", "ismw"}})
	if r.Status != 201 {
		t.Fatalf("POST /locations: %d %s", r.Status, r.Body)
	}
	id := r.json(t)["id"].(string)
	body := map[string]any{"code": "ISMW01", "name": "Synthetic ISMW Site", "address": "1 Synthetic Road", "pin": "400001", "state": "Maharashtra", "city": "Mumbai",
		"establishment_types": []string{"contractor_site", "ismw"}, "appropriate_government": "central", "ismw": map[string]any{"licence_no": "", "home_states": []string{"Bihar"}}}
	if r := a.do("PUT", "/locations/"+id+"/profile", body); r.Status != 200 {
		t.Fatalf("profile PUT: %d %s", r.Status, r.Body)
	}
	loc := a.do("GET", "/locations/"+id+"/profile", nil).json(t)["location"].(map[string]any)
	types, _ := loc["establishment_types"].([]any)
	has := false
	for _, x := range types {
		has = has || x == "ismw"
	}
	if !has {
		t.Fatalf("ismw dropped on profile save: %v", loc["establishment_types"])
	}
}

func TestLocationTypesSurvivePostgres(t *testing.T) {
	dsn := os.Getenv("RECORDS_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("RECORDS_TEST_DATABASE_URL is not set")
	}
	n := strconv.FormatInt(time.Now().UnixNano(), 10)
	org := "org-ismw-" + n
	when := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	fs, err := OpenFileStoreDSN(t.TempDir(), func() time.Time { return when }, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer fs.postgres().Close()
	if err := fs.CreateAccount(
		User{ID: "usr-" + n, OrgID: org, Name: "Ada", Email: "ismw-" + n + "@example.com", PasswordHash: "hash", Role: "company_admin", CreatedAt: when},
		workforce.Org{ID: org, Name: "ISMW Co", Kind: "company", CreatedAt: when},
		Subscription{OrgID: org, Status: "trial", TrialTier: "basic", BundleLimit: 3, CreatedAt: when},
	); err != nil {
		t.Fatal(err)
	}
	all := append([]string{}, establishmentTypes...)
	if err := fs.PutLocation(workforce.Location{ID: "loc-ismw", OrgID: org, Name: "Synthetic ISMW", State: "Maharashtra", City: "Mumbai", EstablishmentTypes: all}); err != nil {
		t.Fatal(err)
	}
	l, err := fs.Location(org, "loc-ismw")
	if err != nil {
		t.Fatal(err)
	}
	for _, k := range all {
		if !contains(l.EstablishmentTypes, k) {
			t.Errorf("%s lost in Postgres: %v", k, l.EstablishmentTypes)
		}
	}
	// A location saved by the old five-type filter: its rows lack ismw but its
	// detail has it. Reading it back restores the type without a re-save.
	ctx := context.Background()
	tx, err := fs.postgres().pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	if err := setTenant(ctx, tx, org); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, "DELETE FROM records.location_establishment WHERE tenant_id = $1 AND location_id = $2 AND establishment_type = 'ismw'", org, "loc-ismw"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if l, err = fs.Location(org, "loc-ismw"); err != nil || !contains(l.EstablishmentTypes, "ismw") {
		t.Fatalf("legacy row without ismw: %v %v", l.EstablishmentTypes, err)
	}
}
