// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"interim-registers/workforce"
)

// amendChangedDataset stores a new version of ds in which every month
// record of period has a different gross; it returns the new id and the
// number of changed rows.
func amendChangedDataset(t *testing.T, e *testEnv, orgID, dsID, period string, locs []string) (string, int) {
	t.Helper()
	ds, err := e.srv.repo.Dataset(orgID, dsID)
	if err != nil {
		t.Fatal(err)
	}
	nd := ds
	nd.ID, nd.ParentID, nd.Provenance, nd.Name = newID("ds_"), ds.ID, "arrears for "+period, ds.Name+" (arrears)"
	nd.Months = append([]workforce.MonthRecord(nil), ds.Months...)
	n := 0
	for i := range nd.Months {
		if nd.Months[i].Period == period && contains(locs, nd.Months[i].LocationID) {
			nd.Months[i].Gross += "1"
			n++
		}
	}
	if err := e.srv.repo.PutDataset(nd); err != nil {
		t.Fatal(err)
	}
	return nd.ID, n
}

func TestAmendLockedPackFlow(t *testing.T) {
	k := newReviewKit(t)
	orgID := k.admin.do("GET", "/me", nil).json(t)["org"].(map[string]any)["id"].(string)
	orig := k.bundle(k.admin)
	origBundle, _ := k.e.srv.repo.Bundle(orgID, orig)
	origZip := origBundle.ZipSHA256
	newDS, changed := amendChangedDataset(t, k.e, orgID, k.ds, "2026-08", bundleLocations(origBundle))
	if changed == 0 {
		t.Fatal("demo data has no August rows")
	}
	body := map[string]any{"reason": "Arrears of DA paid in October", "reference_kind": "arrears", "reference": "HR circular 14/2026", "dataset_id": newDS}

	// an unlocked pack is regenerated, not amended
	bExpect(t, k.admin.do("POST", "/packs/"+orig+"/amend", body), 409, "not_locked")
	bExpect(t, k.admin.do("POST", "/bundles/"+orig+"/lock", map[string]any{"confirm": true, "comment": "Final August"}), 201, "")

	// reason, reference and a changed source data version are required
	v := bExpect(t, k.admin.do("POST", "/packs/"+orig+"/amend", map[string]any{"reference_kind": "nope"}), 422, "validation_failed")
	f := v["fields"].(map[string]any)
	for _, x := range []string{"reason", "reference_kind", "reference", "dataset_id"} {
		if f[x] == nil {
			t.Fatalf("missing field error %s: %v", x, f)
		}
	}
	same := map[string]any{"reason": "x", "reference_kind": "late_data", "reference": "y", "dataset_id": k.ds}
	bExpect(t, k.admin.do("POST", "/packs/"+orig+"/amend", same), 422, "same_dataset")
	// a preparer cannot amend (pack.lock)
	bExpect(t, k.prep.do("POST", "/packs/"+orig+"/amend", body), 403, "forbidden")

	am := bExpect(t, k.admin.do("POST", "/packs/"+orig+"/amend", body), 202, "")
	amID, amended := am["id"].(string), am["amended_bundle_id"].(string)
	if am["number"].(float64) != 1 || amended == "" || amended == orig {
		t.Fatalf("amendment %v", am)
	}
	ch := am["changes"].(map[string]any)
	if int(ch["rows_changed"].(float64)) != changed || ch["fields_changed"].(map[string]any)["gross"].(float64) != float64(changed) {
		t.Fatalf("change summary %v (want %d rows, gross)", ch, changed)
	}
	k.admin.waitBundle(amended)

	// every page of the amended registers carries the amendment line
	wantLine := "Amended version 1 of " + orig + ", dated 2026-10-18, reason: Arrears of DA paid in October"
	n := 0
	for _, rq := range k.e.rend.requests() {
		if strings.Contains(rq.Status, "Amended version") {
			n++
			if !strings.HasSuffix(rq.Status, wantLine) {
				t.Fatalf("footer %q", rq.Status)
			}
		}
	}
	if n == 0 {
		t.Fatal("no register was rendered with the amendment line")
	}
	// the archive carries AMENDMENT.txt with the change summary
	ab, _ := k.e.srv.repo.Bundle(orgID, amended)
	data, err := k.e.srv.arts.Get("bundles/" + amended + ".zip")
	if err != nil || ab.Status != "done" {
		t.Fatalf("amended bundle %s %v", ab.Status, err)
	}
	zr, _ := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	var note string
	for _, zf := range zr.File {
		if zf.Name == "AMENDMENT.txt" {
			rc, _ := zf.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()
			note = string(b)
		}
	}
	if !strings.Contains(note, wantLine) || !strings.Contains(note, "HR circular 14/2026") || !strings.Contains(note, "gross") {
		t.Fatalf("AMENDMENT.txt: %q", note)
	}

	// the original stays immutable, locked and retrievable
	ob, _ := k.e.srv.repo.Bundle(orgID, orig)
	if ob.ZipSHA256 != origZip || ob.Request.DatasetID != k.ds {
		t.Fatal("original bundle changed")
	}
	if g := k.admin.do("GET", "/bundles/"+orig+"/lock", nil).json(t); g["intact"] != true {
		t.Fatalf("original lock: %v", g)
	}
	if r := k.admin.do("GET", "/bundles/"+orig+"/download.zip", nil); r.Status != 200 {
		t.Fatalf("original download: %d", r.Status)
	}
	// an amended version is not itself amended; the original is
	bExpect(t, k.admin.do("POST", "/packs/"+amended+"/amend", body), 409, "amend_original")

	// maker-checker approval through B's approvals
	chain := bExpect(t, k.admin.do("GET", "/packs/"+orig+"/amendments", nil), 200, "")
	vs := chain["versions"].([]any)
	if len(vs) != 2 || vs[1].(map[string]any)["status"] != "ready_for_approval" || chain["delivery_target"].(map[string]any)["subject_type"] != "bundle" {
		t.Fatalf("chain before approval %v", chain)
	}
	ap := bExpect(t, k.admin.do("POST", "/approvals", map[string]any{"subject_type": "pack_amendment", "subject_id": amID, "note": "Amended August"}), 201, "")
	apID := ap["id"].(string)
	bExpect(t, k.admin.do("POST", "/approvals/"+apID+"/decision", map[string]any{"decision": "approve", "note": "self"}), 403, "maker_checker")
	bExpect(t, k.admin.do("POST", "/delivery/links", map[string]any{"subject_type": "pack_amendment", "subject_id": amID, "recipient": map[string]any{"kind": "external", "name": "Inspector"}}), 409, "approval_required")
	bExpect(t, k.rev.do("POST", "/approvals/"+apID+"/decision", map[string]any{"decision": "approve", "note": "checked"}), 200, "")
	g := bExpect(t, k.admin.do("GET", "/amendments/"+amID, nil), 200, "")
	if g["status"] != "approved" {
		t.Fatalf("amendment status %v", g["status"])
	}
	bExpect(t, k.admin.do("POST", "/delivery/links", map[string]any{"subject_type": "pack_amendment", "subject_id": amID, "recipient": map[string]any{"kind": "external", "name": "Inspector"}}), 201, "")
	chain = bExpect(t, k.admin.do("GET", "/packs/"+amended+"/amendments", nil), 200, "") // asked from the amended version
	tg := chain["delivery_target"].(map[string]any)
	if chain["original_bundle_id"] != orig || tg["subject_type"] != "pack_amendment" || tg["subject_id"] != amID {
		t.Fatalf("delivery target %v", chain)
	}
	if d := chain["versions"].([]any)[1].(map[string]any)["deliveries"].([]any); len(d) != 1 {
		t.Fatalf("delivery history %v", d)
	}

	// a second amendment is version 2 of the same original
	newDS2, _ := amendChangedDataset(t, k.e, orgID, newDS, "2026-08", bundleLocations(origBundle))
	body["dataset_id"], body["reference_kind"], body["reference"] = newDS2, "inspector_direction", "Inspection note 7"
	am2 := bExpect(t, k.admin.do("POST", "/packs/"+orig+"/amend", body), 202, "")
	if am2["number"].(float64) != 2 {
		t.Fatalf("second amendment %v", am2)
	}
	k.admin.waitBundle(am2["amended_bundle_id"].(string))

	// another org cannot see the chain
	other := k.e.client().mustRegister("amend.other@example.test")
	if r := other.do("GET", "/amendments/"+amID, nil); r.Status != 404 {
		t.Fatalf("cross-org amendment: %d", r.Status)
	}
	if r := other.do("GET", "/packs/"+orig+"/amendments", nil); r.Status != 404 {
		t.Fatalf("cross-org chain: %d", r.Status)
	}
}

func TestAmendFlagsFiledReturns(t *testing.T) {
	items := []workforce.ReturnDue{
		{ID: "r1", LocationID: "L1", Period: "2026-08", Status: "filed", Reference: "ACK1"},
		{ID: "r2", LocationID: "L1", Period: "2026-08", Status: "due"},
		{ID: "r3", LocationID: "L2", Period: "2026-08", Status: "acknowledged"},
		{ID: "r4", LocationID: "L1", Period: "2026-09", Status: "filed"},
		{ID: "r5", LocationID: "L3", Period: "2026-08", Status: "filed"},
	}
	got := amendFlagReturns(items, []string{"L1", "L2"}, "2026-08", "2026-08", func(id string) bool { return id != "L2" })
	if len(got) != 1 || got[0]["return_id"] != "r1" || got[0]["flag"] != "may_need_revision" || !strings.Contains(got[0]["link"].(string), "r1") {
		t.Fatalf("flagged %v", got)
	}
}

func TestAmendFooterAndDiff(t *testing.T) {
	r := &AmendRef{Number: 3, OriginalID: "bdl_x", Date: "2026-10-20", Reason: strings.Repeat("a", 80)}
	if s := amendStatusText(Bundle{Origin: &BundleOrigin{Amends: r}}); !strings.Contains(s, "Amended version 3 of bdl_x, dated 2026-10-20, reason: "+strings.Repeat("a", 60)+"…") {
		t.Fatalf("footer %q", s)
	}
	if amendStatusText(Bundle{}) != bundleStatusText {
		t.Fatal("plain bundle footer changed")
	}
	old := workforce.Dataset{Months: []workforce.MonthRecord{
		{EmployeeCode: "E1", LocationID: "L", Period: "2026-08", Gross: "100", NetPaid: "90"},
		{EmployeeCode: "E2", LocationID: "L", Period: "2026-08", Gross: "100"},
		{EmployeeCode: "E9", LocationID: "X", Period: "2026-08", Gross: "1"},
	}}
	nw := workforce.Dataset{Months: []workforce.MonthRecord{
		{EmployeeCode: "E1", LocationID: "L", Period: "2026-08", Gross: "120", NetPaid: "108", Source: "other file"},
		{EmployeeCode: "E3", LocationID: "L", Period: "2026-08", Gross: "50"},
		{EmployeeCode: "E9", LocationID: "X", Period: "2026-08", Gross: "2"},
	}}
	d := amendDiff(old, nw, map[string]bool{"L": true}, map[string]bool{"2026-08": true})
	if d.RowsAdded != 1 || d.RowsRemoved != 1 || d.RowsChanged != 1 || d.Fields["gross"] != 1 || d.Fields["net_paid"] != 1 || d.Fields["source"] != 0 || d.Employees != 3 {
		t.Fatalf("diff %+v", d)
	}
}
