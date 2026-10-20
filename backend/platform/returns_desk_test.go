// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
	"time"

	"interim-registers/workforce"
)

func rdtZip(t *testing.T, data []byte) map[string]string {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip: %v", err)
	}
	out := map[string]string{}
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		out[f.Name] = string(b)
	}
	return out
}

func rdtFind(files map[string]string, folder, suffix string) (string, bool) {
	for k, v := range files {
		if strings.HasPrefix(k, folder) && strings.HasSuffix(k, suffix) {
			return v, true
		}
	}
	return "", false
}

func TestReturnsUniverseDeclaresPaths(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	u := svcStatus(t, admin.do("GET", "/returns/universe?limit=200", nil), 200, "universe")
	total := int(u["total"].(float64))
	if total < 20 {
		t.Fatalf("universe holds %d returns", total)
	}
	seen := 0
	for cur := ""; ; {
		page := svcStatus(t, admin.do("GET", "/returns/universe?limit=200"+cur, nil), 200, "page")
		for _, it := range page["items"].([]any) {
			x := it.(map[string]any)
			paths := x["paths"].([]any)
			if len(paths) == 0 || !strings.Contains(strings.Join(svcStrs(paths), ","), "direct") {
				t.Fatalf("%v declares no direct path: %v", x["id"], paths)
			}
			if x["fields"].(float64)+x["tables"].(float64) == 0 {
				t.Fatalf("%v has no form fields", x["id"])
			}
			seen++
		}
		next, _ := page["next_cursor"].(string)
		if next == "" {
			break
		}
		cur = "&cursor=" + next
	}
	t.Logf("universe: %d returns, counts %v", total, u["counts"])
	if seen != total {
		t.Fatalf("paged %d of %d", seen, total)
	}
	d := svcStatus(t, admin.do("GET", "/returns/universe?path=derived&limit=200", nil), 200, "derived")
	ids := map[string]bool{}
	for _, it := range d["items"].([]any) {
		ids[it.(map[string]any)["id"].(string)] = true
	}
	for _, want := range []string{"tpl:C-L-CLRA-XXIV", "gen:pf_ecr", "gen:esi"} {
		if !ids[want] {
			t.Fatalf("derived list lacks %s", want)
		}
	}
	svcStatus(t, admin.do("GET", "/returns/universe?limit=999", nil), 400, "bad limit")
}

func svcStrs(v []any) []string {
	out := make([]string, len(v))
	for i, x := range v {
		out[i], _ = x.(string)
	}
	return out
}

func TestReturnsDerivedAndDirectPaths(t *testing.T) {
	e, admin, site, shop := wbSetup(t)
	// (a) derived: prefilled from the data with a trace
	dv := svcStatus(t, admin.do("POST", "/workbench/drafts", map[string]any{"form_id": "C-L-CLRA-XXIV", "location_id": site, "period": "2026-06", "path": "derived"}), 201, "derived")
	if dv["path"] != "derived" || dv["values"].(map[string]any)["E14"] != "14" {
		t.Fatalf("derived draft %v %v", dv["path"], dv["values"].(map[string]any)["E14"])
	}
	// (b) direct on the same template: entry only, no prefill
	dr := svcStatus(t, admin.do("POST", "/workbench/drafts", map[string]any{"form_id": "C-L-CLRA-XXIV", "location_id": site, "period": "2026-06", "path": "direct"}), 201, "direct")
	if v, _ := dr["values"].(map[string]any)["E14"].(string); dr["path"] != "direct" || dr["id"] == dv["id"] || v != "" {
		t.Fatalf("direct draft %v", dr["values"].(map[string]any)["E14"])
	}
	svcStatus(t, admin.do("POST", "/workbench/drafts/"+dr["id"].(string)+"/prefill", nil), 409, "prefill on direct")
	svcStatus(t, admin.do("POST", "/workbench/drafts", map[string]any{"form_id": "C-L-CLRA-XXIV", "location_id": site, "period": "2026-06", "path": "both"}), 422, "bad path")

	// (b) direct on a return without a template: the generator's file columns
	g := svcStatus(t, admin.do("POST", "/workbench/drafts", map[string]any{"form_id": "gen:pf_ecr", "location_id": shop, "period": "2026-06"}), 201, "pf direct")
	if g["path"] != "direct" {
		t.Fatalf("pf path %v", g["path"])
	}
	svcStatus(t, admin.do("POST", "/workbench/drafts", map[string]any{"form_id": "gen:pf_ecr", "location_id": shop, "period": "2026-06", "path": "derived"}), 422, "derived in workbench")
	gid := g["id"].(string)
	svcStatus(t, admin.do("PUT", "/workbench/drafts/"+gid, map[string]any{"values": map[string]string{"H9": "x"}, "base_version": 0}), 422, "unknown field")
	svcStatus(t, admin.do("PUT", "/workbench/drafts/"+gid, map[string]any{"values": map[string]string{"H1": "KABNG0000000000", "H2": "06-2026"},
		"table_rows": map[string][][]string{"T1": {{"100000000001", "Test B1", "20000", "15000", "15000", "15000", "1800", "1250", "550", "0", "0"}}}, "base_version": 0}), 200, "save pf")
	gen := svcStatus(t, admin.do("POST", "/workbench/drafts/"+gid+"/generate", nil), 200, "generate pf")["generated"].(map[string]any)
	f := admin.do("GET", strings.TrimPrefix(gen["download_url"].(string), "/api/v2"), nil)
	if f.Status != 200 || !bytes.HasPrefix(f.Body, []byte("PK")) {
		t.Fatalf("pf file %d", f.Status)
	}
	if !bytes.Contains(rdtZipRaw(t, f.Body), []byte("KABNG0000000000")) {
		t.Fatal("generated direct return lacks the entered value")
	}
	// a generic owner-master return (no field list) is direct entry too
	u := svcStatus(t, admin.do("GET", "/returns/universe?path=direct&limit=200", nil), 200, "direct list")
	var rm string
	for _, it := range u["items"].([]any) {
		x := it.(map[string]any)
		if strings.HasPrefix(x["id"].(string), "rm:") && x["generic_form"] == true {
			rm = x["id"].(string)
			break
		}
	}
	if rm == "" {
		t.Skip("no generic owner return in this reference")
	}
	gr := svcStatus(t, admin.do("POST", "/workbench/drafts", map[string]any{"form_id": rm, "location_id": shop, "period": "2025-12"}), 201, "generic")
	if gr["path"] != "direct" {
		t.Fatalf("generic path %v", gr["path"])
	}
	_ = e
}

// rdtZipRaw concatenates the xml parts of an xlsx so a test can look for a value.
func rdtZipRaw(t *testing.T, data []byte) []byte {
	var b bytes.Buffer
	for _, v := range rdtZip(t, data) {
		b.WriteString(v)
	}
	return b.Bytes()
}

func TestReturnsQueueOrderingFiltersChase(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	q := svcStatus(t, admin.do("GET", "/returns/queue?from=2026-06&to=2026-11&limit=200", nil), 200, "queue")
	items := q["items"].([]any)
	if len(items) < 5 {
		t.Fatalf("queue %d", len(items))
	}
	prevOverdue, prevDays, prevFiled := true, -1<<30, false
	for i, it := range items {
		x := it.(map[string]any)
		filed, days := x["filed"].(bool), int(x["days_to_due"].(float64))
		overdue := !filed && days < 0
		switch {
		case prevFiled && !filed:
			t.Fatalf("open item %d after a filed one", i)
		case !prevOverdue && overdue:
			t.Fatalf("overdue item %d after a current one", i)
		case filed == prevFiled && overdue == prevOverdue && days < prevDays:
			t.Fatalf("item %d due %d days before the previous (%d)", i, days, prevDays)
		}
		if filed != prevFiled || overdue != prevOverdue {
			prevDays = -1 << 30
		} else {
			prevDays = days
		}
		prevOverdue, prevFiled = overdue, filed
		for _, k := range []string{"due_date", "status", "penalty", "readiness", "mode"} {
			if _, ok := x[k]; !ok {
				t.Fatalf("row lacks %s: %v", k, x)
			}
		}
	}
	if first := items[0].(map[string]any); first["days_to_due"].(float64) >= 0 && q["counts"].(map[string]any)["overdue"].(float64) > 0 {
		t.Fatalf("overdue not first: %v", first)
	}
	// filters
	x0 := items[0].(map[string]any)
	f := svcStatus(t, admin.do("GET", "/returns/queue?from=2026-06&to=2026-11&limit=200&location_id="+x0["location_id"].(string)+"&act="+x0["act_code"].(string), nil), 200, "filtered")
	for _, it := range f["items"].([]any) {
		y := it.(map[string]any)
		if y["location_id"] != x0["location_id"] || y["act_code"] != x0["act_code"] {
			t.Fatalf("filter leaked %v", y)
		}
	}
	if auth, _ := x0["authority"].(string); auth != "" {
		word := strings.Fields(auth)[0]
		a := svcStatus(t, admin.do("GET", "/returns/queue?from=2026-06&to=2026-11&limit=200&authority="+word, nil), 200, "authority")
		if a["matched"].(float64) == 0 {
			t.Fatalf("authority filter %q found nothing", word)
		}
	}
	svcStatus(t, admin.do("GET", "/returns/queue?from=2026-11&to=2026-06", nil), 400, "bad range")
	// chaser through the reminders module
	id := x0["id"].(string)
	svcStatus(t, admin.do("POST", "/returns/queue/"+id+"/chase", map[string]any{"user_id": "usr_000000000000000000000000"}), 422, "foreign user")
	svcStatus(t, admin.do("POST", "/returns/queue/"+id+"/chase", map[string]any{"note": "Please file today"}), 200, "chase")
	if !strings.Contains(string(admin.do("GET", "/notifications", nil).Body), "Please file today") {
		t.Fatal("no in-app reminder")
	}
	q2 := svcStatus(t, admin.do("GET", "/returns/queue?from=2026-06&to=2026-11&limit=200&location_id="+x0["location_id"].(string), nil), 200, "after chase")
	for _, it := range q2["items"].([]any) {
		if y := it.(map[string]any); y["id"] == id && y["last_chase"] == nil {
			t.Fatal("chase not recorded")
		}
	}
}

func TestReturnsCoveringLetterFromLocation(t *testing.T) {
	org := workforce.Org{Name: "Test Org (synthetic)"}
	loc := workforce.Location{Name: "Hosur contractor site", Address: "1 Test Road", City: "Hosur", State: "Tamil Nadu", PIN: "635109"}
	it := workforce.ReturnDue{Period: "2026-06", DueDate: "2026-07-30"}
	u := RDReturn{Name: "Half-yearly return", Form: "Form XXIV", Authority: "Licensing Officer under the CLRA Act", Copies: "In duplicate"}
	prof := LocationProfile{District: "Krishnagiri", Jurisdiction: Jurisdiction{Status: "accepted", Office: "Office of the Assistant Commissioner of Labour, Hosur", Circle: "Hosur circle"}}
	l := rdResolveLetter(org, loc, prof, true, it, u, time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC))
	if l.Designation != u.Authority || !strings.Contains(l.Office, "Hosur circle") || l.District != "Krishnagiri" || l.State != "Tamil Nadu" ||
		!strings.Contains(l.FromAddress, "635109") || strings.Contains(l.Office, "VERIFY") {
		t.Fatalf("letter %+v", l)
	}
	if !strings.HasPrefix(l.Address, "[VERIFY:") || !strings.Contains(l.Address, "Krishnagiri, Tamil Nadu") {
		t.Fatalf("unknown office address must be a marked blank: %q", l.Address)
	}
	// no mapping: office and district are marked blanks too
	l = rdResolveLetter(org, loc, LocationProfile{}, false, it, RDReturn{Name: "X"}, time.Date(2026, 10, 19, 0, 0, 0, 0, time.UTC))
	if !strings.Contains(l.Office, "[VERIFY:") || !strings.Contains(l.District, "[VERIFY:") || !strings.Contains(l.Designation, "[VERIFY:") || len(l.Verify) < 3 {
		t.Fatalf("unmapped letter %+v", l)
	}
	page := rdLetterPage(l)
	if !strings.Contains(page, `<span class="v">[VERIFY:`) {
		t.Fatal("blanks are not highlighted")
	}
}

func TestReturnsPackOnlineAndOffline(t *testing.T) {
	e, admin, site, _ := wbSetup(t)
	pune := returnItem(t, admin, "2026-08", "2026-09", "Pune plant", "EPF", "2026-08")
	svcStatus(t, admin.do("POST", "/returns/"+pune+"/generate", map[string]any{}), 200, "generate ecr")
	// jurisdiction for the contractor site
	if err := e.srv.repo.PutLocationProfile(LocationProfile{OrgID: admin.org, LocationID: site, Code: "HSR1", CountryCode: "IN", District: "Krishnagiri",
		ScenarioTags: []string{"contractor"}, IndustryTags: []string{}, Contractors: []LocationContractor{}, RegValidTo: map[string]string{},
		Jurisdiction: Jurisdiction{Status: "accepted", Office: "Assistant Commissioner of Labour, Hosur", Circle: "Hosur circle"}}); err != nil {
		t.Fatal(err)
	}
	q := svcStatus(t, admin.do("GET", "/returns/queue?from=2026-01&to=2026-11&limit=200&location_id="+site+"&mode=offline", nil), 200, "site queue")
	var off string
	for _, it := range q["items"].([]any) {
		x := it.(map[string]any)
		if x["universe_id"] == "tpl:C-L-CLRA-XXIV" {
			off = x["id"].(string)
			t.Logf("offline return: %v %v", x["obligation"], x["period"])
		}
	}
	if off == "" {
		for _, it := range q["items"].([]any) {
			off = it.(map[string]any)["id"].(string)
			break
		}
	}
	if off == "" {
		t.Fatal("no offline return for the contractor site")
	}
	svcStatus(t, admin.do("POST", "/returns/packs", map[string]any{"return_ids": []string{}}), 422, "empty selection")
	svcStatus(t, admin.do("POST", "/returns/packs", map[string]any{"return_ids": []string{"ret_nope"}}), 422, "unknown return")
	p := svcStatus(t, admin.do("POST", "/returns/packs?from=2026-01&to=2026-11", map[string]any{"return_ids": []string{pune, off}}), 201, "pack")
	dl := admin.do("GET", strings.TrimPrefix(p["download_url"].(string), "/api/v2"), nil)
	if dl.Status != 200 {
		t.Fatalf("download %d", dl.Status)
	}
	files := rdtZip(t, dl.Body)
	idx := files["INDEX.csv"]
	if !strings.Contains(idx, "Due date") || !strings.Contains(idx, "online") || !strings.Contains(idx, "offline") || files["INDEX.html"] == "" {
		t.Fatalf("index %q", idx)
	}
	// online: upload file, portal guide, acknowledgement record
	if _, ok := rdtFind(files, "01-", ".txt"); !ok {
		t.Fatal("no online folder")
	}
	guide, _ := rdtFind(files, "01-", "FILING_GUIDE.txt")
	for _, want := range []string{"unifiedportal-emp.epfindia.gov.in", "Steps", "Documents needed", "Checklist", "acknowledgement"} {
		if !strings.Contains(guide, want) {
			t.Fatalf("online guide lacks %q:\n%s", want, guide)
		}
	}
	if ack, _ := rdtFind(files, "01-", "ACKNOWLEDGEMENT_RECORD.txt"); !strings.Contains(ack, "Acknowledgement / reference number") || !strings.Contains(ack, "/evidence") {
		t.Fatalf("ack record %q", ack)
	}
	upload := false
	for k := range files {
		if strings.HasPrefix(k, "01-") && strings.Contains(k, "/upload/") {
			upload = true
		}
	}
	if !upload {
		t.Fatal("online folder lacks the generated upload file")
	}
	// offline: printable return, covering letter from the location, slip, guide
	letter, ok := rdtFind(files, "02-", "COVERING_LETTER.html")
	if !ok {
		letter, ok = rdtFind(files, "02-", "COVERING_LETTER.pdf")
	}
	if !ok {
		t.Fatal("no covering letter")
	}
	if strings.Contains(letter, "<html") && (!strings.Contains(letter, "Hosur circle") || !strings.Contains(letter, "Krishnagiri") || !strings.Contains(letter, "[VERIFY: postal address")) {
		t.Fatal("letter does not carry the location's office and a marked address blank")
	}
	for _, want := range []string{"RETURN.", "ACKNOWLEDGEMENT_SLIP.", "FILING_GUIDE.txt"} {
		if _, ok := rdtFind(files, "02-", ""); !ok || !rdtHas(files, "02-", want) {
			t.Fatalf("offline folder lacks %s", want)
		}
	}
	og, _ := rdtFind(files, "02-", "FILING_GUIDE.txt")
	for _, want := range []string{"Place of filing", "registered post", "Copies", "Signatures and seals"} {
		if !strings.Contains(og, want) {
			t.Fatalf("offline guide lacks %q:\n%s", want, og)
		}
	}
	other := e.client().mustRegister("rd.other@example.com")
	svcStatus(t, other.do("GET", strings.TrimPrefix(p["download_url"].(string), "/api/v2"), nil), 404, "cross-org pack")
}

func rdtHas(files map[string]string, folder, part string) bool {
	for k := range files {
		if strings.HasPrefix(k, folder) && strings.Contains(k, part) {
			return true
		}
	}
	return false
}
