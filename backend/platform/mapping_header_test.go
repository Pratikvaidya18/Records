// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"fmt"
	"strings"
	"testing"
)

// synthRegister is a synthetic salary register shaped like the real ones of
// the live regression: two title rows above the header, a sheet name with
// surrounding spaces, and two allowance columns that add into one field.
func synthRegister(t *testing.T) []byte {
	t.Helper()
	rows := [][]string{
		{"Synthetic Industries (synthetic)", "Salary register"},
		{"For the month of September 2026"},
		{"Emp No", "Employee Name", "Branch", "Salary Month", "Basic Pay", "Washing Allowance", "Uniform Allowance", "Gross Salary", "Total Deductions", "Net Pay"},
		{"SR001", "Meera Iyer", "Bengaluru HQ office", "2026-09", "20000.00", "500.00", "1000.00", "21500.00", "2400.00", "19100.00"},
		{"SR002", "Arjun Rao", "Bengaluru HQ office", "2026-09", "18000.00", "", "750.50", "18750.50", "2160.00", "16590.50"},
	}
	data, err := writeXLSX([]xlsxSheet{{Name: "Notes", Rows: [][]string{{"read me"}}}, {Name: " Salary Register ", Rows: rows}})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

var synthMappings = map[string]string{"Emp No": "employee_code", "Employee Name": "name", "Branch": "location_name", "Salary Month": "period",
	"Basic Pay": "earn_basic", "Washing Allowance": "earn_other_allowance", "Uniform Allowance": "earn_other_allowance",
	"Gross Salary": "gross", "Total Deductions": "total_deductions", "Net Pay": "net_paid"}

// PG-L01 and PG-L03: the header below title rows is found, a sheet name
// with spaces can be chosen, and the user can choose another header row.
func TestMappingHeaderRowAndSheetName(t *testing.T) {
	k := newReviewKit(t)
	data := synthRegister(t)
	up := bExpect(t, k.prep.mapUpload("register.xlsx", data, map[string]string{"sheet": "salary register"}), 201, "")
	if up["header_row"].(float64) != 3 || up["sheet"] != " Salary Register " || bCols(t, up)["Emp No"] == nil {
		t.Fatalf("detected %v %q", up["header_row"], up["sheet"])
	}
	if len(up["header_candidates"].([]any)) != 5 {
		t.Fatalf("candidates %v", up["header_candidates"])
	}
	// the user picks row 1 on upload, then corrects it on the mapping step
	wrong := bExpect(t, k.prep.mapUpload("register.xlsx", data, map[string]string{"sheet": " Salary Register ", "header_row": "1"}), 201, "")
	if wrong["header_row"].(float64) != 1 || wrong["header_chosen"] != true {
		t.Fatalf("override %v", wrong["header_row"])
	}
	fixed := bExpect(t, k.prep.do("POST", "/mapping/uploads/"+wrong["id"].(string)+"/header", map[string]any{"header_row": 3}), 200, "")
	if fixed["header_row"].(float64) != 3 || bCols(t, fixed)["Net Pay"] == nil || fixed["row_count"].(float64) != 2 {
		t.Fatalf("restaged %v %v", fixed["header_row"], fixed["row_count"])
	}
	bExpect(t, k.prep.do("POST", "/mapping/uploads/"+wrong["id"].(string)+"/header", map[string]any{"header_row": 40}), 400, "invalid_header_row")
	bExpect(t, k.prep.mapUpload("register.xlsx", data, map[string]string{"header_row": "x"}), 400, "invalid_header_row")
	bExpect(t, k.prep.mapUpload("register.xlsx", data, map[string]string{"sheet": "Missing"}), 400, "unknown_sheet")
	// a template remembers the header row and applies it to the next upload
	tpl := bExpect(t, k.prep.do("POST", "/mapping/templates", map[string]any{"name": "Synthetic register", "mappings": synthMappings, "header_row": 3}), 201, "")
	again := bExpect(t, k.prep.mapUpload("register.xlsx", data, map[string]string{"sheet": "Salary Register", "template_id": tpl["id"].(string)}), 201, "")
	if again["header_row"].(float64) != 3 || again["header_chosen"] != true {
		t.Fatalf("template header %v", again["header_row"])
	}
}

// PG-L04: two allowance columns add into one component; the sum is named
// in the trace and the provenance; a blank cell is not zero.
func TestMappingSumsColumnsIntoOneField(t *testing.T) {
	k := newReviewKit(t)
	up := bExpect(t, k.prep.mapUpload("register.xlsx", synthRegister(t), map[string]string{"sheet": "Salary Register"}), 201, "")
	id := up["id"].(string)
	c := bCols(t, up)
	for _, h := range []string{"Washing Allowance", "Uniform Allowance"} {
		if c[h]["status"] == "conflict" {
			t.Fatalf("%s is a conflict: %v", h, c[h])
		}
	}
	bad := map[string]string{}
	for h, v := range synthMappings {
		bad[h] = v
	}
	bad["Net Pay"], bad["Gross Salary"] = "gross", "gross"
	m := bExpect(t, k.prep.do("POST", "/mapping/uploads/"+id+"/convert", map[string]any{"mappings": bad, "dry_run": true}), 422, "invalid_mapping")
	if !strings.Contains(string(mustJSON(m)), "duplicate target gross") {
		t.Fatalf("gross may not be summed: %v", m)
	}
	conv := bExpect(t, k.prep.do("POST", "/mapping/uploads/"+id+"/convert", map[string]any{"mappings": synthMappings, "name": "Synthetic sums"}), 201, "")
	sums := conv["summary"].(map[string]any)["sums"].([]any)
	if len(sums) != 1 || sums[0].(map[string]any)["trace"] != "earn_other_allowance = Washing Allowance + Uniform Allowance" {
		t.Fatalf("sums %v", sums)
	}
	ds := conv["dataset"].(map[string]any)
	if !strings.Contains(ds["provenance"].(string), "Washing Allowance + Uniform Allowance") {
		t.Fatalf("provenance %v", ds["provenance"])
	}
	full := bExpect(t, k.prep.do("GET", "/datasets/"+ds["id"].(string), nil), 200, "")
	got := map[string]any{}
	for _, mr := range full["months"].([]any) {
		x := mr.(map[string]any)
		got[x["employee_code"].(string)] = x["earnings"].(map[string]any)["other_allowance"]
	}
	if got["SR001"] != "1500.00" || got["SR002"] != "750.50" {
		t.Fatalf("sums %v", got)
	}
	// a template may save several columns for one component
	bExpect(t, k.prep.do("POST", "/mapping/templates", map[string]any{"name": "Sum template", "mappings": synthMappings}), 201, "")
}

// F's grouped findings: a column left unmapped is named as such, because
// the conversion records the fields the mapping bound.
func TestMappedFieldsNameAnUnmappedColumn(t *testing.T) {
	k := advisoryKitFree(t) // real compliance engine
	csv := strings.SplitN(clientCSV, "\n", 2)[0] + "\n"
	for i := 1; i <= 12; i++ { // grouping starts at compliance.FindingGroupMin employees
		csv += fmt.Sprintf("CF%03d,Employee %d,Parent %d,Bengaluru HQ office,2026-09,20000.00,8000.00,30,28000.00,2400.00,25600.00,\n", i, i, i)
	}
	up := bExpect(t, k.admin.mapUpload("client.csv", []byte(csv), nil), 201, "")
	mappings := map[string]string{"Emp No": "employee_code", "Employee Name": "name", "Father's Name": "", "Branch": "location_name",
		"Salary Month": "period", "Basic Pay": "earn_basic", "HRA": "earn_hra", "Paid Days": "days_payable", "Gross Salary": "gross",
		"Total Deductions": "total_deductions", "Net Pay": "net_paid", "Remarks (client)": "remarks"}
	conv := bExpect(t, k.admin.do("POST", "/mapping/uploads/"+up["id"].(string)+"/convert", map[string]any{"mappings": mappings, "name": "Unmapped father"}), 201, "")
	dsID := conv["dataset"].(map[string]any)["id"].(string)
	ds, _ := k.e.srv.repo.Dataset(k.admin.org, dsID)
	mf := strings.Join(ds.MappedFields, ",")
	if !strings.Contains(mf, "emp.name") || !strings.Contains(mf, "earn.basic") || strings.Contains(mf, "emp.father_or_spouse") {
		t.Fatalf("mapped fields %v", ds.MappedFields)
	}
	rep := bExpect(t, k.admin.do("POST", "/validations", map[string]any{"dataset_id": dsID, "periods": []string{"2026-09"}, "tier": "free"}), 200, "")
	found := ""
	for _, f := range rep["findings"].([]any) {
		m := f.(map[string]any)["message"].(string)
		if strings.HasPrefix(m, "Column not mapped: father_or_spouse") {
			found = m
		}
	}
	if found == "" {
		t.Fatalf("no 'Column not mapped' finding for father_or_spouse: %.2000v", rep["findings"])
	}
	if len(templateMappedFields) < 50 || !strings.Contains(strings.Join(templateMappedFields, ","), "emp.father_or_spouse") {
		t.Fatalf("template fields %d", len(templateMappedFields))
	}
}
