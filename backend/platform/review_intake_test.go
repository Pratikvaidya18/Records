// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
package platform

import (
	"bytes"
	"strings"
	"testing"
)

// CL-RUN-05..07: a three-file intake batch (employee master, earnings,
// attendance) with transforms, the pack hard rule, the mapping manager gate,
// and the CL-RUN-08..12 views of the resulting dataset.
func TestUploadIntakeBatchMappingManagerAndViews(t *testing.T) {
	k := newReviewKit(t)
	emp := "Emp No,Employee Name,Sex,Date of Birth,Branch\nCF101,Kavya Nair,Female,15-08-1990,Bengaluru HQ office\nCF102,Rohit Das,Male,01-02-1988,Bengaluru HQ office\n"
	earn := "Emp No,Branch,Month,Year,Basic Pay,Gross Salary,Total Deductions,Net Pay\nCF101,Bengaluru HQ office,Sep,2026,20000.00,20000.00,0.00,20000.00\nCF102,Bengaluru HQ office,9,2026,18000.00,18000.00,0.00,18000.00\n"
	att := "Emp No,Branch,Salary Month,1,2,3,Weekly Off\nCF101,Bengaluru HQ office,2026-09,P,P,WO,4\nCF102,Bengaluru HQ office,2026-09,P,A,WO,4\n"
	u1 := bExpect(t, k.prep.mapUpload("employees.csv", []byte(emp), nil), 201, "")
	batch := u1["batch_id"].(string)
	if u1["detected_data_type"] != "employee" {
		t.Fatalf("employee file detected as %v", u1["detected_data_type"])
	}
	u2 := bExpect(t, k.prep.mapUpload("earnings.csv", []byte(earn), map[string]string{"batch_id": batch}), 201, "")
	if u2["detected_data_type"] != "earnings" {
		t.Fatalf("earnings detected as %v", u2["detected_data_type"])
	}
	u3 := bExpect(t, k.prep.mapUpload("attendance.csv", []byte(att), map[string]string{"batch_id": batch}), 201, "")
	junk := bExpect(t, k.prep.mapUpload("notes.csv", []byte("Comment,Owner\nhello,me\n"), map[string]string{"batch_id": batch}), 201, "")
	bExpect(t, k.prep.mapUpload("x.csv", []byte(emp), map[string]string{"batch_id": "bat_000000000000000000000000"}), 400, "invalid_batch")
	b := bExpect(t, k.prep.do("GET", "/mapping/batches/"+batch, nil), 200, "")
	// the optional packs are not supplied: advisory, not blocking
	if len(b["files"].([]any)) != 4 || b["pack_status"].(map[string]any)["ready"] != true {
		t.Fatalf("batch %v", b)
	}
	// the accident pack is not uploaded: it is "not_supplied" and does not stop the batch
	for _, pk := range b["pack_status"].(map[string]any)["packs"].([]any) {
		if m := pk.(map[string]any); m["data_type"] == "accident" && m["status"] != "not_supplied" {
			t.Fatalf("accident pack %v", m)
		}
	}
	// overrides: the attendance file is attleave, the junk file ignored, site tags
	bExpect(t, k.prep.do("PATCH", "/mapping/uploads/"+u3["id"].(string), map[string]any{"data_type": "nonsense"}), 400, "invalid_data_type")
	row := bExpect(t, k.prep.do("PATCH", "/mapping/uploads/"+u3["id"].(string), map[string]any{"data_type": "attleave", "site_tags": []string{"Bengaluru"}}), 200, "")
	if row["data_type"] != "attleave" || row["data_type_overridden"] != true {
		t.Fatalf("override %v", row)
	}
	bExpect(t, k.prep.do("PATCH", "/mapping/uploads/"+junk["id"].(string), map[string]any{"ignored": true}), 200, "")
	// converting without saved mappings is refused; a missing accident pack no longer is
	bExpect(t, k.prep.do("POST", "/mapping/batches/"+batch+"/convert", map[string]any{}), 422, "invalid_mapping")
	bExpect(t, k.prep.do("POST", "/mapping/batches/"+batch+"/convert", map[string]any{"waive": []string{"accident"}}), 422, "invalid_mapping")
	// save each file's mapping with transforms
	bExpect(t, k.prep.do("PATCH", "/mapping/uploads/"+u1["id"].(string), map[string]any{
		"mappings":   map[string]string{"Emp No": "employee_code", "Employee Name": "name", "Sex": "gender", "Date of Birth": "dob", "Branch": "location_name"},
		"transforms": map[string]any{"gender": map[string]any{"kind": "lookup", "table": map[string]string{"male": "M", "female": "F"}}, "dob": map[string]any{"kind": "date", "format": "DD-MM-YYYY"}}}), 200, "")
	bExpect(t, k.prep.do("PATCH", "/mapping/uploads/"+u2["id"].(string), map[string]any{
		"mappings":   map[string]string{"Emp No": "employee_code", "Branch": "location_name", "Month": "period", "Basic Pay": "earn_basic", "Gross Salary": "gross", "Total Deductions": "total_deductions", "Net Pay": "net_paid"},
		"transforms": map[string]any{"period": map[string]any{"kind": "month_year", "with": "Nope"}}}), 422, "invalid_mapping")
	bExpect(t, k.prep.do("PATCH", "/mapping/uploads/"+u2["id"].(string), map[string]any{
		"mappings":   map[string]string{"Emp No": "employee_code", "Branch": "location_name", "Month": "period", "Basic Pay": "earn_basic", "Gross Salary": "gross", "Total Deductions": "total_deductions", "Net Pay": "net_paid"},
		"transforms": map[string]any{"period": map[string]any{"kind": "month_year", "with": "Year"}}}), 200, "")
	bExpect(t, k.prep.do("PATCH", "/mapping/uploads/"+u3["id"].(string), map[string]any{
		"mappings": map[string]string{"Emp No": "employee_code", "Branch": "location_name", "Salary Month": "period", "1": "d1", "2": "d2", "3": "d3", "Weekly Off": "weekly_offs"}}), 200, "")
	dry := bExpect(t, k.prep.do("POST", "/mapping/batches/"+batch+"/convert", map[string]any{"waive": []string{"accident"}, "dry_run": true}), 200, "")
	if dry["summary"].(map[string]any)["month_records"].(float64) != 2 {
		t.Fatalf("dry %v", dry)
	}
	conv := bExpect(t, k.prep.do("POST", "/mapping/batches/"+batch+"/convert", map[string]any{"waive": []string{"accident"}, "name": "Client September (3 files)"}), 201, "")
	dsID := conv["dataset"].(map[string]any)["id"].(string)
	full := bExpect(t, k.prep.do("GET", "/datasets/"+dsID, nil), 200, "")
	e0 := full["employees"].([]any)[0].(map[string]any)
	if e0["gender"] != "F" || e0["dob"] != "1990-08-15" {
		t.Fatalf("transforms not applied: %v", e0)
	}
	var m0 map[string]any
	for _, m := range full["months"].([]any) {
		if m.(map[string]any)["employee_code"] == "CF102" {
			m0 = m.(map[string]any)
		}
	}
	if m0["period"] != "2026-09" || m0["weekly_offs"] != "4" || m0["attendance"].([]any)[1] != "A" || m0["gross"] != "18000.00" {
		t.Fatalf("merged month %v", m0)
	}
	// CL-RUN-08..11 views and export, CL-RUN-12 derive location
	ev := bExpect(t, k.prep.do("GET", "/facts/views/employee?dataset_id="+dsID, nil), 200, "")
	tiles := ev["tiles"].(map[string]any)
	if tiles["employees"].(float64) != 2 || tiles["rows_missing_required"].(float64) != 2 {
		t.Fatalf("employee tiles %v", tiles)
	}
	al := bExpect(t, k.prep.do("GET", "/facts/views/attleave?dataset_id="+dsID+"&missing_required=1", nil), 200, "")
	if al["view"] != "attleave" {
		t.Fatalf("attleave %v", al)
	}
	er := bExpect(t, k.prep.do("GET", "/facts/views/earnings?dataset_id="+dsID, nil), 200, "")
	r0 := er["rows"].([]any)[0].(map[string]any)
	if r0["values"].(map[string]any)["earn_basic"] != "20000.00" || r0["lineage"] == "" {
		t.Fatalf("earnings row %v", r0)
	}
	bExpect(t, k.prep.do("GET", "/facts/views/payroll?dataset_id="+dsID, nil), 404, "not_found")
	x := k.prep.do("GET", "/facts/views/earnings/export.xlsx?dataset_id="+dsID, nil)
	if x.Status != 200 || !bytes.HasPrefix(x.Body, []byte("PK")) {
		t.Fatalf("export %d", x.Status)
	}
	dl := bExpect(t, k.prep.do("GET", "/facts/locations?dataset_id="+dsID, nil), 200, "")
	if dl["run_blocked"] != false || dl["locations"].([]any)[0].(map[string]any)["state"] != "Karnataka" {
		t.Fatalf("derive %v", dl)
	}
	// mapping manager: save as a template, gate, approve
	tpl := bExpect(t, k.prep.do("POST", "/mapping/templates", map[string]any{"name": "Client earnings", "source_file": "earnings.csv", "source_sheet": "CSV", "effective_from": "2026-09",
		"mappings":   map[string]string{"Emp No": "employee_code", "Branch": "location_name", "Month": "period", "Gross Salary": "gross", "Net Pay": "net_paid"},
		"transforms": map[string]any{"period": map[string]any{"kind": "month_year", "with": "Year"}}}), 201, "")
	g := tpl["gate"].(map[string]any)
	if g["can_approve"] != false || g["mandatory_total"].(float64) != 6 || g["mandatory_mapped"].(float64) != 5 {
		t.Fatalf("gate %v", g)
	}
	bExpect(t, k.prep.do("POST", "/mapping/templates/"+tpl["id"].(string)+"/approve", map[string]any{"version": 1}), 422, "gate_not_met")
	v2 := bExpect(t, k.prep.do("PUT", "/mapping/templates/"+tpl["id"].(string), map[string]any{"confirm": true, "expected_version": 1, "effective_from": "2026-09",
		"mappings":   map[string]string{"Emp No": "employee_code", "Branch": "location_name", "Month": "period", "Gross Salary": "gross", "Total Deductions": "total_deductions", "Net Pay": "net_paid"},
		"transforms": map[string]any{"period": map[string]any{"kind": "month_year", "with": "Year"}}}), 200, "")
	if v2["gate"].(map[string]any)["can_approve"] != true {
		t.Fatalf("gate v2 %v", v2["gate"])
	}
	bExpect(t, k.prep.do("POST", "/mapping/templates/"+tpl["id"].(string)+"/approve", map[string]any{"version": 1}), 409, "version_conflict")
	ap := bExpect(t, k.prep.do("POST", "/mapping/templates/"+tpl["id"].(string)+"/approve", map[string]any{"version": 2}), 200, "")
	if ap["approved"] != true {
		t.Fatalf("approve %v", ap)
	}
	mm := bExpect(t, k.audit.do("GET", "/mapping/manager?data_type=earnings", nil), 200, "")
	found := false
	for _, r := range mm["rows"].([]any) {
		x := r.(map[string]any)
		if x["canonical_field"] == "period" && x["transform"] == "month_year" && x["mapping_version"].(float64) == 2 && x["effective_from"] == "2026-09" && x["is_mandatory"] == "Y" {
			found = true
		}
	}
	if !found {
		t.Fatalf("manager rows %v", mm["rows"])
	}
	ref := bExpect(t, k.audit.do("GET", "/mapping/reference", nil), 200, "")
	if ref["provenance"] != "owner_supplied_unverified" || len(ref["input_schema"].([]any)) != 131 || len(ref["synonyms"].([]any)) != 150 {
		t.Fatalf("reference %v %d", ref["provenance"], len(ref["input_schema"].([]any)))
	}
	// component master fields (Component_Mapping_Master)
	bExpect(t, k.prep.do("PUT", "/facts/classification/pf", map[string]any{"head_type": "Earning", "note": "x"}), 400, "invalid_master")
	bExpect(t, k.prep.do("PUT", "/facts/classification/pf", map[string]any{"class": "wages", "note": "x"}), 400, "invalid_class")
	cm := bExpect(t, k.prep.do("PUT", "/facts/classification/hra", map[string]any{"head_type": "Earning", "is_regular": "Y", "pf_includible": "Exclude", "esi_includible": "Include", "mw_includible": "Review", "note": "Policy P-2"}), 200, "")
	if cm["master"].(map[string]any)["salary_head"] != "House rent allowance" || cm["class"] != "" {
		t.Fatalf("master %v", cm)
	}
	cls := bExpect(t, k.prep.do("GET", "/facts/classification", nil), 200, "")
	for _, c := range cls["components"].([]any) {
		x := c.(map[string]any)
		if x["key"] == "hra" && (x["status"] != "not_classified" || x["master"].(map[string]any)["pf_includible"] != "Exclude") {
			t.Fatalf("hra row %v", x)
		}
	}
	if m := k.e.srv.componentMaster(k.prep.org); m["hra"].MWIncludible != "Review" {
		t.Fatalf("componentMaster %v", m)
	}
	// a master-only decision is not an s.2(y) decision for the engine
	if len(k.e.srv.classificationMap(k.prep.org)) != 0 {
		t.Fatal("master-only row reached the engine")
	}
	_ = strings.TrimSpace
}
