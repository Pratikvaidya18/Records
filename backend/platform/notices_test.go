package platform

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"interim-registers/notices"
)

// withNotices enables notices packs on a test server, without a PDF engine
// (DOCX only, "PDF engine unavailable").
func withNotices(t *testing.T, e *testEnv) {
	t.Helper()
	dir := filepath.Join("..", "..", "formats", "notices_karma_v1.0")
	if _, err := os.Stat(dir); err != nil {
		t.Skip("notices pack not present")
	}
	p, err := notices.LoadPack(dir)
	if err != nil {
		t.Fatal(err)
	}
	_, why := notices.NewEngine(func(string) string { return "" }, nil)
	if err := e.srv.SetNoticeGenerator(&notices.Generator{Pack: p, Why: why, TempDir: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
}

func demoLocIDs(t *testing.T, c *client) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, l := range c.do("GET", "/locations", nil).json(t)["locations"].([]any) {
		m := l.(map[string]any)
		out[m["name"].(string)] = m["id"].(string)
	}
	return out
}

func (c *client) waitNoticePack(id string) map[string]any {
	c.e.t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for time.Now().Before(deadline) {
		m := c.do("GET", "/notices/packs/"+id, nil).json(c.e.t)
		switch m["status"] {
		case "done", "partial", "failed":
			return m
		}
		time.Sleep(20 * time.Millisecond)
	}
	c.e.t.Fatalf("notices pack %s did not finish", id)
	return nil
}

func TestNoticeDataGetPutAndValidation(t *testing.T) {
	e := seeded(t)
	withNotices(t, e)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	ids := demoLocIDs(t, admin)
	blr := ids["Bengaluru HQ office"]

	r := admin.do("GET", "/locations/"+blr+"/notice-data", nil)
	if r.Status != 200 {
		t.Fatalf("get %d %s", r.Status, r.Body)
	}
	m := r.json(t)
	if m["origin"] != "demo_seed" || m["stored"] != true {
		t.Fatalf("demo seed notice data: %v %v", m["origin"], m["stored"])
	}
	eff := m["effective"].(map[string]any)["fields"].(map[string]any)
	if eff["establishment_address"].(map[string]any)["source"] != "location.address" || eff["sphere"].(map[string]any)["value"] != "State" {
		t.Fatalf("effective %v", eff)
	}
	app := m["applicability"].(map[string]any)
	if items := app["items"].([]any); len(items) < 3 || items[0].(map[string]any)["item_id"] != "LC-CEN-COW-01" {
		t.Fatalf("applicability %v", items)
	}
	if cal := m["holiday_calendar"].(map[string]any); cal["provenance_status"] != "owner_supplied_unverified" {
		t.Fatalf("calendar %v", cal)
	}
	gen := m["generator"].(map[string]any)
	if gen["pdf"] != false || !strings.Contains(gen["pdf_note"].(string), "PDF engine unavailable") {
		t.Fatalf("generator %v", gen)
	}

	put := map[string]any{"fields": map[string]any{"sphere": "central", "employees_count": "12", "women_employed": "yes", "notice_date": "19-10-2026"},
		"lists": map[string]any{"icc": []any{map[string]any{"name": "A (synthetic)", "role": "presiding officer"}, map[string]any{"name": ""}}}}
	r = admin.do("PUT", "/locations/"+blr+"/notice-data", put)
	if r.Status != 200 {
		t.Fatalf("put %d %s", r.Status, r.Body)
	}
	d := r.json(t)["data"].(map[string]any)
	f := d["fields"].(map[string]any)
	if f["sphere"] != "Central" || f["women_employed"] != "Yes" || f["notice_date"] != "2026-10-19" {
		t.Fatalf("normalised %v", f)
	}
	if icc := d["lists"].(map[string]any)["icc"].([]any); len(icc) != 1 || icc[0].(map[string]any)["role"] != "Presiding Officer" {
		t.Fatalf("icc %v", icc)
	}
	ids2 := []string{}
	for _, it := range r.json(t)["applicability"].(map[string]any)["items"].([]any) {
		ids2 = append(ids2, it.(map[string]any)["item_id"].(string))
	}
	for _, want := range []string{"LC-CEN-OSH-01", "LC-CEN-SS-01", "CA-CEN-POSH-01"} {
		if !contains(ids2, want) {
			t.Errorf("after PUT, %s should apply: %v", want, ids2)
		}
	}
	for _, bad := range []map[string]any{
		{"fields": map[string]any{"nope": "x"}},
		{"fields": map[string]any{"sphere": "Federal"}},
		{"fields": map[string]any{"order_date": "31-02-2026"}},
		{"lists": map[string]any{"icc": []any{map[string]any{"role": "Boss"}}}},
		{"fields": map[string]any{"extra_languages": "xx"}},
	} {
		if r := admin.do("PUT", "/locations/"+blr+"/notice-data", bad); r.Status != 422 {
			t.Errorf("bad %v: %d", bad, r.Status)
		}
	}
	// capabilities and scope
	aud := e.login(personaEmail("auditor"), DemoPassword)
	if r := aud.do("GET", "/locations/"+blr+"/notice-data", nil); r.Status != 200 {
		t.Fatalf("auditor read %d", r.Status)
	}
	if r := aud.do("PUT", "/locations/"+blr+"/notice-data", put); r.Status != 403 {
		t.Fatalf("auditor write %d", r.Status)
	}
	prep := e.login(personaEmail("preparer"), DemoPassword)
	if r := prep.do("PUT", "/locations/"+blr+"/notice-data", put); r.Status != 403 {
		t.Fatalf("preparer write (location.manage) %d", r.Status)
	}
	lu := e.login(personaEmail("location_user"), DemoPassword)
	if r := lu.do("GET", "/locations/"+blr+"/notice-data", nil); r.Status != 200 {
		t.Fatalf("location user own location %d", r.Status)
	}
	if r := lu.do("GET", "/locations/"+ids["Pune plant"]+"/notice-data", nil); r.Status != 404 {
		t.Fatalf("location user other location %d", r.Status)
	}
	other := e.client().mustRegister("other@example.com")
	if r := other.do("GET", "/locations/"+blr+"/notice-data", nil); r.Status != 404 {
		t.Fatalf("cross-org %d", r.Status)
	}
}

func TestNoticePackJobDownloadsAndScope(t *testing.T) {
	e := seeded(t)
	withNotices(t, e)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	admin.openDownloads() // item 3: this test is not about the approval gate (default on since 11 Dec 2026)
	ids := demoLocIDs(t, admin)
	blr, pune := ids["Bengaluru HQ office"], ids["Pune plant"]
	subBefore, _ := e.srv.repo.Subscription(admin.org)

	r := admin.do("POST", "/notices/packs", map[string]any{"location_ids": []string{blr, pune}})
	if r.Status != 202 {
		t.Fatalf("create %d %s", r.Status, r.Body)
	}
	id := r.json(t)["id"].(string)
	m := admin.waitNoticePack(id)
	if m["status"] != "done" || m["charged"] != false {
		t.Fatalf("pack %v", m)
	}
	locs := m["locations"].([]any)
	if len(locs) != 2 {
		t.Fatalf("locations %v", locs)
	}
	pl := locs[1].(map[string]any)
	if pl["location_name"] != "Pune plant" || pl["pdf"] != false || !strings.Contains(pl["pdf_note"].(string), "PDF engine unavailable") {
		t.Fatalf("pune %v", pl)
	}
	report := pl["report"].([]any)
	var formM bool
	for _, x := range report {
		row := x.(map[string]any)
		if row["item_id"] == "ST-MH-SE-01" && row["lang"] == "en" {
			formM = true
			if row["status"] != "docx_only" || !strings.Contains(row["reason"].(string), "Form M") || row["text_status"] != "Official text (form structure)" {
				t.Fatalf("Form M row %v", row)
			}
		}
	}
	if !formM {
		t.Fatal("Form M not generated for Pune")
	}
	files := m["files"].([]any)
	if len(files) < 6 {
		t.Fatalf("files %v", files)
	}
	z := admin.do("GET", "/notices/packs/"+id+"/download.zip", nil)
	if z.Status != 200 || z.Header.Get("X-Content-SHA256") != m["zip_sha256"] {
		t.Fatalf("zip %d", z.Status)
	}
	zr, err := zip.NewReader(bytes.NewReader(z.Body), int64(len(z.Body)))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Files []notices.ManifestEntry `json:"files"`
	}
	names := map[string]*zip.File{}
	for _, f := range zr.File {
		names[f.Name] = f
	}
	mf, ok := names["MANIFEST.json"]
	if !ok || names["README.txt"] == nil || names["Pune plant/GENERATION_REPORT.csv"] == nil {
		t.Fatalf("zip entries %v", names)
	}
	rc, _ := mf.Open()
	_ = json.NewDecoder(rc).Decode(&manifest)
	rc.Close()
	for _, mfe := range manifest.Files {
		f := names[mfe.Path]
		if f == nil {
			t.Fatalf("manifest lists %s, not in the zip", mfe.Path)
		}
		rc, _ := f.Open()
		var buf bytes.Buffer
		_, _ = buf.ReadFrom(rc)
		rc.Close()
		if sha256Hex(buf.Bytes()) != mfe.SHA256 {
			t.Fatalf("%s hash mismatch", mfe.Path)
		}
		if strings.HasSuffix(mfe.Path, ".docx") {
			dz, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
			if err != nil {
				t.Fatalf("%s: %v", mfe.Path, err)
			}
			for _, part := range dz.File {
				if !strings.HasPrefix(part.Name, "word/") {
					continue
				}
				prc, _ := part.Open()
				var x bytes.Buffer
				_, _ = x.ReadFrom(prc)
				prc.Close()
				if strings.Contains(x.String(), "MERGEFIELD") || strings.Contains(x.String(), "«") {
					t.Fatalf("%s %s: unresolved fields", mfe.Path, part.Name)
				}
			}
		}
	}
	// per-file download
	first := files[0].(map[string]any)
	fr := admin.do("GET", "/notices/packs/"+id+"/files/1", nil)
	if fr.Status != 200 || fr.Header.Get("X-Content-SHA256") != first["sha256"] || !strings.Contains(fr.Header.Get("Content-Type"), "wordprocessingml") {
		t.Fatalf("file 1: %d %v", fr.Status, fr.Header)
	}
	if r := admin.do("GET", "/notices/packs/"+id+"/files/999", nil); r.Status != 404 {
		t.Fatalf("file 999 %d", r.Status)
	}
	// never charged
	subAfter, _ := e.srv.repo.Subscription(admin.org)
	if subAfter.BundlesUsed != subBefore.BundlesUsed || len(subAfter.ChargedBundles) != len(subBefore.ChargedBundles) {
		t.Fatal("notices download was charged")
	}
	// auditor may read and download, not create
	aud := e.login(personaEmail("auditor"), DemoPassword)
	if r := aud.do("GET", "/notices/packs/"+id+"/download.zip", nil); r.Status != 200 {
		t.Fatalf("auditor download %d", r.Status)
	}
	if r := aud.do("POST", "/notices/packs", map[string]any{"location_ids": []string{blr}}); r.Status != 403 {
		t.Fatalf("auditor create %d", r.Status)
	}
	// location user: own location only
	lu := e.login(personaEmail("location_user"), DemoPassword)
	if r := lu.do("GET", "/notices/packs/"+id, nil); r.Status != 404 {
		t.Fatalf("location user sees a pack covering Pune: %d", r.Status)
	}
	if r := lu.do("POST", "/notices/packs", map[string]any{"location_ids": []string{pune}}); r.Status != 403 {
		t.Fatalf("location user out of scope %d", r.Status)
	}
	r = lu.do("POST", "/notices/packs", map[string]any{"location_ids": []string{blr}, "languages": []string{"en"}})
	if r.Status != 202 {
		t.Fatalf("location user own %d %s", r.Status, r.Body)
	}
	own := lu.waitNoticePack(r.json(t)["id"].(string))
	if own["status"] != "done" {
		t.Fatalf("own pack %v", own)
	}
	for _, x := range own["locations"].([]any)[0].(map[string]any)["report"].([]any) {
		row := x.(map[string]any)
		if row["lang"] != "en" && row["lang"] != "" && row["status"] != "skipped" {
			t.Fatalf("language filter ignored: %v", row)
		}
	}
	lst := lu.do("GET", "/notices/packs", nil).json(t)["packs"].([]any)
	if len(lst) != 1 {
		t.Fatalf("location user list %d", len(lst))
	}
	// another org
	other := e.client().mustRegister("o2@example.com")
	if r := other.do("GET", "/notices/packs/"+id, nil); r.Status != 404 {
		t.Fatalf("cross-org %d", r.Status)
	}
	if r := other.do("POST", "/notices/packs", map[string]any{"location_ids": []string{blr}}); r.Status != 422 {
		t.Fatalf("cross-org location %d", r.Status)
	}
	// validation
	for _, bad := range []map[string]any{{"location_ids": []string{}}, {"location_ids": []string{blr}, "languages": []string{"xx"}}} {
		if r := admin.do("POST", "/notices/packs", bad); r.Status != 422 {
			t.Errorf("bad %v: %d", bad, r.Status)
		}
	}
	// signed out
	if r := e.client().do("GET", "/notices/packs/"+id+"/download.zip", nil); r.Status != 401 {
		t.Fatalf("anonymous download %d", r.Status)
	}
}

func TestNoticePackPerOrgCap(t *testing.T) {
	e := seeded(t)
	withNotices(t, e)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	blr := demoLocIDs(t, admin)["Bengaluru HQ office"]
	st, _ := e.srv.noticeStore()
	for i := 0; i < maxActiveBundlesPerOrg; i++ {
		id := newID("ntp_")
		_ = st.mutate(func(x *noticeState) error {
			x.Packs[id] = NoticePack{ID: id, OrgID: admin.org, Status: "running", CreatedAt: e.clock.Now()}
			return nil
		})
	}
	r := admin.do("POST", "/notices/packs", map[string]any{"location_ids": []string{blr}})
	if r.Status != 429 || r.Header.Get("Retry-After") == "" {
		t.Fatalf("cap %d %s", r.Status, r.Body)
	}
}

func TestNoticesNotConfigured(t *testing.T) {
	e := seeded(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	blr := demoLocIDs(t, admin)["Bengaluru HQ office"]
	if r := admin.do("POST", "/notices/packs", map[string]any{"location_ids": []string{blr}}); r.Status != 503 {
		t.Fatalf("unconfigured %d", r.Status)
	}
	if r := admin.do("GET", "/locations/"+blr+"/notice-data", nil); r.Status != 200 || r.json(t)["generator"].(map[string]any)["available"] != false {
		t.Fatalf("notice data without generator %d", r.Status)
	}
}

func TestUploadNoticeSheets(t *testing.T) {
	e := newEnv(t)
	withNotices(t, e)
	c := e.client().mustRegister("notices-upload@example.com")
	tpl, err := inputTemplateXLSX()
	if err != nil {
		t.Fatal(err)
	}
	// the template itself (with the example Notices rows) uploads
	r := c.upload("template.xlsx", tpl)
	if r.Status != 201 || r.json(t)["notice_data_locations"].(float64) != 1 {
		t.Fatalf("template upload %d %s", r.Status, r.Body)
	}
	loc := demoLocIDs(t, c)["Example office"]
	d := c.do("GET", "/locations/"+loc+"/notice-data", nil).json(t)
	if d["origin"] != "upload" {
		t.Fatalf("origin %v", d["origin"])
	}
	f := d["data"].(map[string]any)["fields"].(map[string]any)
	if f["holidays_source"] != notices.HolidaySourceCalendar || f["wage_period"] != "Monthly" {
		t.Fatalf("uploaded fields %v", f)
	}
	// an invalid value in the Notices sheet fails the whole upload
	// Notices is the 9th sheet since f0428a4 put Leave after Maternity
	bad := rewriteZip(t, tpl, "xl/worksheets/sheet9.xml", func(s string) string {
		return strings.Replace(s, ">State<", ">Federal<", 1)
	}, "")
	r = c.upload("bad.xlsx", bad)
	if r.Status != 422 || !strings.Contains(string(r.Body), "Appropriate Government") {
		t.Fatalf("bad notices upload %d %s", r.Status, r.Body)
	}
	// a workbook without the notice sheets still uploads (backward compatible)
	var sheets []xlsxSheet
	for _, sh := range inputSheets {
		var hdr, ex []string
		for _, col := range sh.Cols {
			hdr, ex = append(hdr, col.Name), append(ex, col.Example)
		}
		sheets = append(sheets, xlsxSheet{Name: sh.Name, Rows: [][]string{hdr, ex}})
	}
	old, err := writeXLSX(sheets)
	if err != nil {
		t.Fatal(err)
	}
	if r := c.upload("old.xlsx", old); r.Status != 201 {
		t.Fatalf("old upload %d %s", r.Status, r.Body)
	} else if _, has := r.json(t)["notice_data_locations"]; has {
		t.Fatal("an upload without notice sheets reported notice data")
	}
}
