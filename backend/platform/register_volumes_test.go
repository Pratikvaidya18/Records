// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"interim-registers/signing"
	"interim-registers/statutory"
	"interim-registers/workforce"
)

// statutoryFakeEnv serves the real statutory renderer (print profiles, page
// plans) with a printer that returns a genuine plain PDF of the planned pages.
func statutoryFakeEnv(t *testing.T) (*testEnv, *client) {
	t.Helper()
	e := newEnvReal(t, statutory.New(statutory.Config{SkipXLSX: true, Print: empDocFakePrint}))
	c := e.client().mustRegister("volumes-" + strings.ToLower(strings.ReplaceAll(t.Name(), "/", "-")) + "@example.com")
	c.sample()
	return e, c
}

func dsAndLocation(t *testing.T, c *client, name string) (string, string) {
	t.Helper()
	ds := c.do("GET", "/datasets", nil).json(t)["datasets"].([]any)[0].(map[string]any)["id"].(string)
	for _, l := range c.do("GET", "/locations", nil).json(t)["locations"].([]any) {
		if l.(map[string]any)["name"] == name {
			return ds, l.(map[string]any)["id"].(string)
		}
	}
	t.Fatalf("no location %s", name)
	return "", ""
}

func waitBundleDone(t *testing.T, c *client, id string) map[string]any {
	t.Helper()
	b := c.waitBundle(id)
	if b["status"] != "done" && b["status"] != "partial" {
		t.Fatalf("bundle %s: %v", id, b["status"])
	}
	return b
}

func TestRegisterVolumesRunOnAcrossMonthsAndKeepPages(t *testing.T) {
	_, c := statutoryFakeEnv(t)
	if r := c.do("PUT", "/settings/print.register_profile", map[string]any{"scope": "org", "value": "bound_register_volume", "reason": "Bound volumes for the year"}); r.Status >= 300 {
		t.Fatalf("set profile: %d %s", r.Status, r.Body)
	}
	ds, pune := dsAndLocation(t, c, "Pune plant")
	req := map[string]any{"dataset_id": ds, "period_from": "2026-08", "period_to": "2026-09", "location_ids": []string{pune}}
	r := c.do("POST", "/bundles", req)
	if r.Status != http.StatusAccepted && r.Status != http.StatusCreated {
		t.Fatalf("bundle: %d %s", r.Status, r.Body)
	}
	waitBundleDone(t, c, r.json(t)["id"].(string))
	var vols struct {
		Volumes []RegisterVolume `json:"volumes"`
	}
	_ = json.Unmarshal(c.do("GET", "/register-volumes", nil).Body, &vols)
	if len(vols.Volumes) == 0 {
		t.Fatal("no register volume recorded")
	}
	ranges, multi := 0, 0
	for _, v := range vols.Volumes {
		if v.Number != 1 || v.Year != "2026" || v.Size != 200 || v.OpenedOn == "" {
			t.Errorf("volume %+v", v)
		}
		// Pages run on: the first period starts at page 1, the next continues.
		for i, rg := range v.Ranges {
			want := 1
			if i > 0 {
				want = v.Ranges[i-1].To + 1
			}
			if rg.From != want || rg.To < rg.From {
				t.Errorf("%s: range %d %+v does not continue at page %d", v.Key, i, rg, want)
			}
		}
		if v.NextPage != v.Ranges[len(v.Ranges)-1].To+1 {
			t.Errorf("%s: next page %d", v.Key, v.NextPage)
		}
		ranges += len(v.Ranges)
		if len(v.Ranges) >= 2 {
			multi++
		}
	}
	if multi == 0 {
		t.Fatal("no register ran on from August into September")
	}
	// Printing the same months again keeps their pages.
	r = c.do("POST", "/bundles", req)
	waitBundleDone(t, c, r.json(t)["id"].(string))
	var again struct {
		Volumes []RegisterVolume `json:"volumes"`
	}
	_ = json.Unmarshal(c.do("GET", "/register-volumes", nil).Body, &again)
	n := 0
	for _, v := range again.Volumes {
		n += len(v.Ranges)
	}
	if n != ranges || len(again.Volumes) != len(vols.Volumes) {
		t.Errorf("reprint allocated new pages: %d ranges, was %d", n, ranges)
	}
}

func TestRegisterBundleSigningInThePrescribedCapacity(t *testing.T) {
	t.Cleanup(func() { empDocSigner = signing.FromEnv })
	t.Setenv("RECORDS_SIGN_PROVIDER", "")
	_, c := statutoryFakeEnv(t)
	ds, chennai := dsAndLocation(t, c, "Chennai contractor site")
	r := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2025-10", "period_to": "2025-10", "location_ids": []string{chennai}})
	id := r.json(t)["id"].(string)
	waitBundleDone(t, c, id)
	if r := c.do("POST", "/bundles/"+id+"/sign", map[string]any{}); r.Status != http.StatusConflict || !strings.Contains(string(r.Body), "signer_unavailable") {
		t.Fatalf("sign without provider: %d %s", r.Status, r.Body)
	}
	plan := c.do("GET", "/bundles/"+id+"/signed", nil).json(t)["plan"].([]any)
	parties := map[string]int{}
	for _, p := range plan {
		sg := p.(map[string]any)["signatory"].(map[string]any)
		parties[sg["party"].(string)]++
		if sg["party"] == "contractor" && p.(map[string]any)["signable"] != false {
			t.Errorf("a company signs a contractor's form: %v", p)
		}
	}
	t.Logf("signatories on the contractor site's registers: %v", parties)
	empDocSigner = func() signing.Signer { return empDocTestSigner(t) }
	r = c.do("POST", "/bundles/"+id+"/sign", map[string]any{})
	if r.Status != http.StatusOK {
		t.Fatalf("sign: %d %s", r.Status, r.Body)
	}
	var v SignedBundleVersion
	_ = json.Unmarshal(r.Body, &v)
	if v.N != 1 || v.Signed == 0 || v.Signed+v.Unsigned != len(plan) {
		t.Fatalf("version %+v", v)
	}
	for _, reg := range v.Registers {
		if reg.Signed && (reg.Signatory.Capacity == "" || reg.Result == nil || reg.Result.DocumentSHA256 == "") {
			t.Errorf("signed register without capacity or result: %+v", reg)
		}
		if !reg.Signed && reg.Reason == "" {
			t.Errorf("unsigned register without a reason: %+v", reg)
		}
	}
	vr := c.do("GET", "/bundles/"+id+"/signed/1/verify", nil).json(t)
	if vr["valid"] != float64(v.Signed) {
		t.Errorf("verification %v of %d", vr["valid"], v.Signed)
	}
	if z := c.do("GET", "/bundles/"+id+"/signed/1/download.zip", nil); z.Status != http.StatusOK || len(z.Body) < 100 {
		t.Errorf("signed zip %d", z.Status)
	}
}

func TestSignatoryFollowsTheForm(t *testing.T) {
	cases := []struct {
		footer []string
		party  string
	}{
		{[]string{"Signature of Employer"}, "employer"},
		{[]string{"Signature of the Manager"}, "manager"},
		{[]string{"Signature of Contractor or his authorised representative"}, "contractor"},
		{[]string{"Signature of the Principal Employer"}, "principal_employer"},
		{[]string{"Signature / Digital Signature of Employer"}, "employer"},
		{nil, "employer"},
	}
	for _, c := range cases {
		if got := signatoryFor(workforce.FormatEntry{FooterLines: c.footer}); got.Party != c.party {
			t.Errorf("%v: %s, want %s", c.footer, got.Party, c.party)
		}
	}
	if ok, _ := (registerSignatory{Party: "contractor"}).signableBy("company"); ok {
		t.Error("a company may not sign as the contractor")
	}
	if ok, _ := (registerSignatory{Party: "principal_employer"}).signableBy("contractor"); ok {
		t.Error("a contractor may not sign as the principal employer")
	}
}
