package platform

import (
	"strings"
	"testing"
)

// Accident columns mapped for a whole payroll file: only the employee with
// accident values gets an accident; blanks and N/A make none, and the
// accident date is not a mapping-time requirement.
func TestMappingAccidentColumnsOnlyForEmployeesWithAccidents(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("accmap@example.com")
	a.sample()
	csv := "Emp No,Employee Name,Branch,Salary Month,Gross Salary,Total Deductions,Net Pay,Accident Date,Injury\n" +
		"CF001,Meera Iyer,Bengaluru HQ office,2026-09,28000.00,2400.00,25600.00,2026-09-12,Bruise\n" +
		"CF002,Arjun Rao,Bengaluru HQ office,2026-09,25000.00,2160.00,22840.00,,\n" +
		"CF003,Kiran Das,Bengaluru HQ office,2026-09,25000.00,2160.00,22840.00,N/A,N/A\n" +
		"CF004,Lata Nair,Bengaluru HQ office,2026-09,25000.00,2160.00,22840.00,,Cut on finger\n"
	body, ct := bMultipartFile("client.csv", []byte(csv), nil)
	up := a.raw("POST", "/mapping/uploads", body, ct, map[string]string{"X-CSRF-Token": a.csrf})
	if up.Status != 201 {
		t.Fatalf("upload %d %s", up.Status, up.Body)
	}
	id := up.json(t)["id"].(string)
	m := map[string]string{"Emp No": "employee_code", "Employee Name": "name", "Branch": "location_name", "Salary Month": "period",
		"Gross Salary": "gross", "Total Deductions": "total_deductions", "Net Pay": "net_paid", "Accident Date": "acc_date", "Injury": "acc_nature"}
	r := a.do("POST", "/mapping/uploads/"+id+"/convert", map[string]any{"mappings": m, "name": "Accidents optional"})
	if r.Status != 201 {
		t.Fatalf("convert with accident columns: %d %s", r.Status, r.Body)
	}
	dsID := r.json(t)["dataset"].(map[string]any)["id"].(string)
	ds, err := e.srv.repo.Dataset(a.org, dsID)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]int{}
	for _, mr := range ds.Months {
		got[mr.EmployeeCode] = len(mr.Accidents)
		if mr.EmployeeCode == "CF004" && len(mr.Accidents) == 1 && mr.Accidents[0].Date != "" {
			t.Fatalf("CF004 accident date invented: %+v", mr.Accidents[0])
		}
	}
	if got["CF001"] != 1 || got["CF002"] != 0 || got["CF003"] != 0 || got["CF004"] != 1 {
		t.Fatalf("accidents per employee %v", got)
	}
	// acc_date is not demanded just because an accident column is mapped
	for _, n := range mandatoryFor(map[string]bool{"accident": true}) {
		if n == "acc_date" {
			t.Fatal("mandatoryFor still forces acc_date")
		}
	}
}

func TestAccidentsSheetNARowsAndConditionalDate(t *testing.T) {
	raw := karmaUploadBase()
	raw["Accidents"] = rawOf("Accidents",
		[]string{"employee_code", "location_name", "period", "date", "nature", "cause"},
		[]string{"S1", "Synthetic site", "2026-09", "N/A", "n/a", "-"},
	)
	pu, errs := parseUpload(raw, nil, "test", false)
	if len(errs) > 0 {
		t.Fatalf("N/A accident row refused: %+v", errs)
	}
	if n := len(pu.months[0].Accidents); n != 0 {
		t.Fatalf("N/A row made %d accidents", n)
	}
	raw["Accidents"] = rawOf("Accidents",
		[]string{"employee_code", "location_name", "period", "date", "nature"},
		[]string{"S1", "Synthetic site", "2026-09", "", "Sprain"},
	)
	pu, errs = parseUpload(raw, nil, "test", false)
	if len(errs) > 0 {
		t.Fatalf("accident without date refused (should be advisory): %+v", errs)
	}
	if acc := pu.months[0].Accidents; len(acc) != 1 || acc[0].Nature != "Sprain" {
		t.Fatalf("accident %+v", acc)
	}
	// a malformed date on a recorded accident is an intake note: the accident
	// stays on the register without a date and the advisory lists the note
	raw["Accidents"] = rawOf("Accidents",
		[]string{"employee_code", "location_name", "period", "date", "nature"},
		[]string{"S1", "Synthetic site", "2026-09", "yesterday", "Sprain"},
	)
	pu, errs = parseUpload(raw, nil, "test", false)
	if len(errs) != 0 {
		t.Fatalf("bad date refused (should be a note): %+v", errs)
	}
	if acc := pu.months[0].Accidents; len(acc) != 1 || acc[0].Date != "" {
		t.Fatalf("accident %+v", acc)
	}
	found := false
	for _, n := range pu.notes {
		if n.Sheet == "Accidents" && n.Column == "date" {
			found = true
		}
	}
	if !found {
		t.Fatalf("no note for the unreadable accident date: %+v", pu.notes)
	}
}

func TestAccidentPackIsAdvisory(t *testing.T) {
	rows := []map[string]any{{"data_type": "employee"}, {"data_type": "earnings"}, {"data_type": "attleave"}}
	st, ok := packStatus(rows, nil)
	if !ok {
		t.Fatalf("missing accident pack blocks mapping: %v", st)
	}
	for _, p := range st["packs"].([]map[string]any) {
		if p["data_type"] == "accident" && (p["status"] != "not_supplied" || p["blocking"] != false) {
			t.Fatalf("accident pack %v", p)
		}
	}
	// a missing attendance/leave pack is advisory too (no waive needed);
	// the employee and earnings packs still block
	if _, ok := packStatus([]map[string]any{{"data_type": "employee"}, {"data_type": "earnings"}}, nil); !ok {
		t.Fatal("missing attendance pack must not block")
	}
	if _, ok := packStatus([]map[string]any{{"data_type": "employee"}}, nil); ok {
		t.Fatal("missing earnings pack must still block")
	}
	if !strings.Contains(strings.Join(mandatoryFor(map[string]bool{"employee": true}), ","), "name") {
		t.Fatal("employee name still required")
	}
}
