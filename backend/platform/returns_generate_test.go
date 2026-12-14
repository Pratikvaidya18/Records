package platform

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"interim-registers/compliance"
	"interim-registers/returnsout"
	"interim-registers/workforce"
)

func returnsEnv(t *testing.T) *testEnv {
	t.Helper()
	clock := &testClock{t: time.Date(2026, 10, 19, 9, 0, 0, 0, time.UTC)}
	rend := &fakeRenderer{}
	eng := compliance.MustNew()
	srv, err := NewServer(Config{DataDir: t.TempDir(), Clock: clock.Now, TestModePayments: true}, newFakeLib(), rend, eng)
	if err != nil {
		t.Fatal(err)
	}
	srv.SetReturnGenerator(returnsout.New(eng, rend, returnsout.Config{TemplatesDir: "../../formats/returns_karma_v0.9"}))
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	t.Cleanup(func() { hs.Close(); srv.Close() })
	e := &testEnv{t: t, srv: srv, http: hs, rend: rend, clock: clock}
	if err := srv.SeedDemo(); err != nil {
		t.Fatal(err)
	}
	return e
}

// returnItem finds a calendar item by location name and obligation prefix.
func returnItem(t *testing.T, c *client, from, to, location, obligation, period string) string {
	t.Helper()
	r := c.do("GET", "/returns?from="+from+"&to="+to, nil)
	if r.Status != 200 {
		t.Fatalf("returns: %d %s", r.Status, r.Body)
	}
	for _, it := range r.json(t)["items"].([]any) {
		x := it.(map[string]any)
		if x["location_name"] == location && strings.HasPrefix(x["obligation"].(string), obligation) && x["period"] == period && x["origin"] == "sourced_rule" {
			return x["id"].(string)
		}
	}
	t.Fatalf("no %s item for %s %s", obligation, location, period)
	return ""
}

func TestGenerateReturnFiles(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	admin.openDownloads() // item 3: this test is not about the approval gate (default on since 11 Dec 2026)
	auditor := e.login(personaEmail("auditor"), DemoPassword)
	lu := e.login(personaEmail("location_user"), DemoPassword)

	pune := returnItem(t, admin, "2026-08", "2026-09", "Pune plant", "EPF", "2026-08")
	// The auditor may read but not create outputs.
	if r := auditor.do("POST", "/returns/"+pune+"/generate", map[string]any{}); r.Status != 403 {
		t.Fatalf("auditor generated: %d", r.Status)
	}
	r := admin.do("POST", "/returns/"+pune+"/generate", map[string]any{})
	if r.Status != 200 {
		t.Fatalf("generate: %d %s", r.Status, r.Body)
	}
	g := r.json(t)
	if g["note"] != workforce.ReturnOutputNote || g["format"] != "epf_ecr_2_0" {
		t.Fatalf("response %v %v", g["note"], g["format"])
	}
	files := g["files"].([]any)
	if len(files) != 2 || files[1].(map[string]any)["name"] != "FormVII_2026-08_Pune-plant.xlsx" {
		t.Fatalf("files %v", files)
	}
	f := files[0].(map[string]any)
	if f["lines"].(float64) != 9 || !strings.HasPrefix(f["download_url"].(string), "/api/v2/returns/"+pune+"/files/ECR_2026-08_Pune-plant") {
		t.Fatalf("file %v", f)
	}
	// Generating does not change the recorded filing status.
	for _, it := range admin.do("GET", "/returns?from=2026-08&to=2026-08", nil).json(t)["items"].([]any) {
		if x := it.(map[string]any); x["id"] == pune && x["status"] != x["computed_status"] {
			t.Fatalf("status changed by generation: %v", x)
		}
	}
	// Download: charged once like a bundle; the auditor can read a charged file.
	name := f["name"].(string)
	d := admin.do("GET", "/returns/"+pune+"/files/"+name, nil)
	if d.Status != 200 || sha256Hex(d.Body) != f["sha256"] || !strings.Contains(string(d.Body), "#~#") {
		t.Fatalf("download %d", d.Status)
	}
	if d.Header.Get("X-Records-Note") != workforce.ReturnOutputNote {
		t.Fatal("download must carry the note")
	}
	sub, _ := e.srv.repo.Subscription(admin.org)
	if sub.BundlesUsed != 1 {
		t.Fatalf("charged %d", sub.BundlesUsed)
	}
	if d := admin.do("GET", "/returns/"+pune+"/files/"+name, nil); d.Status != 200 {
		t.Fatalf("re-download %d", d.Status)
	}
	if d := auditor.do("GET", "/returns/"+pune+"/files/"+name, nil); d.Status != 200 {
		t.Fatalf("auditor download %d", d.Status)
	}
	if sub, _ = e.srv.repo.Subscription(admin.org); sub.BundlesUsed != 1 {
		t.Fatalf("re-downloads charged: %d", sub.BundlesUsed)
	}
	if d := admin.do("GET", "/returns/"+pune+"/files/..%2Fsecret", nil); d.Status != 404 {
		t.Fatalf("bad name %d", d.Status)
	}
	if r := admin.do("GET", "/returns/"+pune+"/generation", nil); r.Status != 200 || r.json(t)["generation_id"] != g["generation_id"] {
		t.Fatalf("generation read %d", r.Status)
	}

	// Location user: own location only.
	if r := lu.do("POST", "/returns/"+pune+"/generate", map[string]any{}); r.Status != 404 {
		t.Fatalf("location user generated for another location: %d", r.Status)
	}
	if d := lu.do("GET", "/returns/"+pune+"/files/"+name, nil); d.Status != 404 {
		t.Fatalf("location user downloaded another location's file: %d", d.Status)
	}
	blr := returnItem(t, lu, "2026-08", "2026-09", "Bengaluru HQ office", "EPF", "2026-09")
	r = lu.do("POST", "/returns/"+blr+"/generate", map[string]any{})
	if r.Status != 200 {
		t.Fatalf("location user generate: %d %s", r.Status, r.Body)
	}
	// 2026-09 straddles the ceiling change: one file per basis plus a warning.
	sg := r.json(t)
	if len(sg["files"].([]any)) != 4 || sg["status"] != "ready_with_warnings" {
		t.Fatalf("straddle files %v status %v", sg["files"], sg["status"])
	}
	if r := lu.do("POST", "/returns/"+blr+"/generate", map[string]any{"epf_ceiling": "25000.00"}); r.Status != 200 || len(r.json(t)["files"].([]any)) != 2 {
		t.Fatalf("chosen basis: %d %s", r.Status, r.Body)
	}
	if r := lu.do("POST", "/returns/"+blr+"/generate", map[string]any{"epf_ceiling": "20000"}); r.Status != 400 || r.json(t)["code"] != "invalid_epf_ceiling" {
		t.Fatalf("bad basis: %d %s", r.Status, r.Body)
	}

	// Chennai: KD024 has no UAN; the line is withheld with a finding, never written as 0.
	chn := returnItem(t, admin, "2026-08", "2026-08", "Chennai contractor site", "EPF", "2026-08")
	cg := admin.do("POST", "/returns/"+chn+"/generate", nil).json(t)
	found := false
	for _, x := range cg["findings"].([]any) {
		m := x.(map[string]any)
		if m["employee"] == "KD024" && m["check"] == "RET_ECR_MEMBER_WITHHELD" {
			found = true
		}
	}
	if !found {
		t.Fatalf("KD024 not withheld: %v", cg["findings"])
	}

	// ESI and PT generate; LWF has no generated format yet.
	esi := returnItem(t, admin, "2026-08", "2026-08", "Pune plant", "ESI", "2026-08")
	if r := admin.do("POST", "/returns/"+esi+"/generate", map[string]any{}); r.Status != 200 || r.json(t)["format"] != "esic_mc_upload" {
		t.Fatalf("esi %d %s", r.Status, r.Body)
	}
	pt := returnItem(t, admin, "2026-08", "2026-08", "Bengaluru HQ office", "Professional tax", "2026-08")
	pr := admin.do("POST", "/returns/"+pt+"/generate", map[string]any{})
	if pr.Status != 200 || len(pr.json(t)["files"].([]any)) != 3 {
		t.Fatalf("pt %d %s", pr.Status, pr.Body)
	}
	lwf := returnItem(t, admin, "2025-12", "2025-12", "Pune plant", "Labour welfare", "2025-12")
	if r := admin.do("POST", "/returns/"+lwf+"/generate", map[string]any{}); r.Status != 200 || r.json(t)["format"] != "lwf_statement_maharashtra" {
		t.Fatalf("lwf %d %s", r.Status, r.Body)
	}
	// An obligation without a generated format (Tamil Nadu has no PT/LWF rule here; use a central pack return when present).
	if r := admin.do("POST", "/returns/ret_00000000000000000000/generate", map[string]any{}); r.Status != 404 {
		t.Fatalf("unknown item %d", r.Status)
	}

	// Another organisation cannot generate or download.
	other := e.client().mustRegister("returns-other@example.com")
	if r := other.do("POST", "/returns/"+pune+"/generate", map[string]any{}); r.Status != 404 {
		t.Fatalf("cross-org generate %d", r.Status)
	}
	if d := other.do("GET", "/returns/"+pune+"/files/"+name, nil); d.Status != 404 {
		t.Fatalf("cross-org download %d", d.Status)
	}

	// Optional: export the demo dataset and the generated ECR files for the
	// independent checker (qa/verify_ecr.py).
	if out := os.Getenv("RECORDS_QA_ECR_OUT"); out != "" {
		if err := os.MkdirAll(out, 0o700); err != nil {
			t.Fatal(err)
		}
		dss := admin.do("GET", "/datasets", nil).json(t)["datasets"].([]any)
		dsID := dss[len(dss)-1].(map[string]any)["id"].(string)
		write := func(n string, b []byte) {
			if err := os.WriteFile(filepath.Join(out, n), b, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		write("dataset.json", admin.do("GET", "/datasets/"+dsID, nil).Body)
		write("locations.json", admin.do("GET", "/locations", nil).Body)
		for _, loc := range []string{"Bengaluru HQ office", "Pune plant", "Chennai contractor site", "Gurugram sales office"} {
			for _, per := range []string{"2025-10", "2025-12", "2026-08", "2026-09"} {
				id := returnItem(t, admin, "2025-10", "2026-09", loc, "EPF", per)
				res := admin.do("POST", "/returns/"+id+"/generate", map[string]any{"dataset_id": dsID}).json(t)
				for _, x := range res["files"].([]any) {
					fm := x.(map[string]any)
					// read straight from the store: the trial allowance is not the point here
					b, err := e.srv.arts.Get(admin.org, returnArtifact(admin.org, id, res["generation_id"].(string), fm["name"].(string)))
					if err != nil {
						t.Fatal(err)
					}
					if strings.HasSuffix(fm["name"].(string), ".txt") {
						write(fm["name"].(string), b)
					}
				}
			}
		}
	}
}

func TestDefaultReturnDatasetPrefersLocationData(t *testing.T) {
	older := workforce.Dataset{ID: "ds_all", Months: []workforce.MonthRecord{{LocationID: "loc_blr", Period: "2026-09"}, {LocationID: "loc_pune", Period: "2026-08"}}}
	newer := workforce.Dataset{ID: "ds_hyd", Months: []workforce.MonthRecord{{LocationID: "loc_hyd", Period: "2026-09"}}}
	list := []workforce.Dataset{older, newer}
	for _, c := range []struct{ loc, per, want string }{
		{"loc_blr", "2026-09", "ds_all"},  // a later single-site upload does not hide Bengaluru's data
		{"loc_hyd", "2026-09", "ds_hyd"},  // the newest matching dataset wins
		{"loc_pune", "2026-09", "ds_all"}, // no exact period: newest with the location
		{"loc_none", "2026-09", ""},       // nothing for the location: none, never another site's
	} {
		if got, ok := defaultReturnDataset(list, c.loc, c.per); got.ID != c.want || ok != (c.want != "") {
			t.Errorf("%s %s: got %s want %s", c.loc, c.per, got.ID, c.want)
		}
	}
}

var returnsEnvClock = time.Date(2026, 10, 19, 9, 0, 0, 0, time.UTC)
