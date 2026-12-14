package platform

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"interim-registers/compliance"
	"interim-registers/returnsout"
	"interim-registers/workforce"
)

// The Karma desk org has the fixed id "org_karma_desk", not a generated
// "org_<24 hex>". Artefact names built from it used to fail the artefact name
// check, so every return generation, and every bundle-less artefact write in
// that org, ended as a 500 {"code":"storage"}.
func TestArtifactNameAcceptsFixedDeskOrg(t *testing.T) {
	a := fsArtifacts{root: t.TempDir()}
	name := returnArtifact(karmaDeskOrgID, "ret_0123456789abcdef0123", "rgn_0123456789abcdef01234567", "ECR_2026-08_Head-office.txt")
	if _, err := a.Put(karmaDeskOrgID, name, []byte("x")); err != nil {
		t.Fatalf("desk org artefact refused: %v", err)
	}
	if b, err := a.Get(karmaDeskOrgID, name); err != nil || string(b) != "x" {
		t.Fatalf("get: %q %v", b, err)
	}
	latest := returnArtifact(karmaDeskOrgID, "ret_0123456789abcdef0123", "", "")
	if _, err := a.Put(karmaDeskOrgID, latest, []byte("{}")); err != nil {
		t.Fatalf("desk org latest refused: %v", err)
	}
	// Names that must stay refused.
	for _, bad := range []string{
		"returns/org_karma_desk/../x/ret_0123456789abcdef0123/latest.json",
		"returns/org_/ret_0123456789abcdef0123/latest.json",
		"returns/org_Karma/ret_0123456789abcdef0123/latest.json",
		"returns/org_karma_desk/ret_0123456789abcdef0123/rgn_0123456789abcdef01234567/../../x",
		"returns/karma_desk/ret_0123456789abcdef0123/latest.json",
		"returns/org_karma_desk_extra/ret_0123456789abcdef0123/latest.json",
	} {
		if _, err := a.Put(karmaDeskOrgID, bad, []byte("x")); err == nil {
			t.Errorf("name %q accepted", bad)
		}
	}
}

// End to end: a Karma desk seat generates a return file in the desk org.
func TestGenerateReturnInKarmaDeskOrg(t *testing.T) {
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
	if err := srv.EnsureKarmaDesk(); err != nil {
		t.Fatal(err)
	}
	desk := e.login("abhishek@karmamgmt.com", testDeskPassword)
	desk.openDownloads() // item 3: this test is not about the approval gate (default on since 11 Dec 2026)
	// A desk seat works inside a client entity of the desk org.
	ce := desk.do("POST", "/entities", map[string]any{"kind": "client", "name": "Synthetic Client Pvt Ltd", "code": "SYN01", "legal_form": "private_limited", "pan": "AAACS1234Q", "state": "Maharashtra"})
	if ce.Status != 201 && ce.Status != 200 {
		t.Fatalf("client entity: %d %s", ce.Status, ce.Body)
	}
	entID, _ := ce.json(t)["id"].(string)
	if entID == "" {
		t.Fatalf("no entity id: %s", ce.Body)
	}
	want := make([]workforce.Location, len(demoLocations))
	for i, l := range demoLocations {
		l.EntityID = entID
		want[i] = l
	}
	locIDs, err := srv.ensureLocations(karmaDeskOrgID, want)
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.seedDemoNotices(karmaDeskOrgID, locIDs); err != nil {
		t.Fatal(err)
	}
	ds := buildDemoDataset(locIDs).ds
	ds.ID, ds.OrgID, ds.CreatedAt = newID("ds_"), karmaDeskOrgID, srv.now()
	if err := srv.repo.PutDataset(ds); err != nil {
		t.Fatal(err)
	}
	if r := desk.do("PUT", "/me/context", map[string]any{"entity_id": entID}); r.Status != 200 {
		t.Fatalf("context: %d %s", r.Status, r.Body)
	}
	id := returnItem(t, desk, "2026-08", "2026-09", "Pune plant", "EPF", "2026-08")
	r := desk.do("POST", "/returns/"+id+"/generate", map[string]any{})
	if r.Status != 200 {
		t.Fatalf("generate in desk org: %d %s", r.Status, r.Body)
	}
	files := r.json(t)["files"].([]any)
	if len(files) == 0 {
		t.Fatal("no files")
	}
	url := files[0].(map[string]any)["download_url"].(string)
	d := desk.do("GET", strings.TrimPrefix(url, "/api/v2"), nil)
	if d.Status != 200 || len(d.Body) == 0 {
		t.Fatalf("download: %d", d.Status)
	}
	if g := desk.do("GET", "/returns/"+id+"/generation", nil); g.Status != 200 {
		t.Fatalf("latest generation: %d %s", g.Status, g.Body)
	}
}

// Evidence and audit paths are keyed by org id as well; the desk org must pass.
func TestOrgPathChecksAcceptDeskOrg(t *testing.T) {
	e := newEnv(t)
	ev := "evd_0123456789abcdef01234567"
	if _, err := e.srv.rwEvidencePath(karmaDeskOrgID, ev, ".pdf"); err != nil {
		t.Errorf("return evidence path: %v", err)
	}
	if _, err := e.srv.hEvidencePath(karmaDeskOrgID, ev); err != nil {
		t.Errorf("evidence path: %v", err)
	}
	for _, bad := range []string{"", "org_karma", "org_karma_desk/..", "../org_karma_desk", "ORG_KARMA_DESK", "org_karma_desk2"} {
		if validOrgID(bad) {
			t.Errorf("validOrgID(%q) accepted", bad)
		}
		if _, err := e.srv.rwEvidencePath(bad, ev, ".pdf"); err == nil {
			t.Errorf("rwEvidencePath(%q) accepted", bad)
		}
	}
}

// The audit chain is per org and month; the desk org's lines were dropped with
// "audit: invalid org \"org_karma_desk\"" before validOrgID.
func TestAuditLogAcceptsDeskOrg(t *testing.T) {
	l := newAuditLog(t.TempDir())
	at := time.Date(2026, 12, 7, 5, 0, 0, 0, time.UTC)
	for i := 1; i <= 2; i++ {
		got, err := l.append(AuditEntry{Time: at, OrgID: karmaDeskOrgID, Method: "POST", Route: "/returns/{id}/generate", Status: 200})
		if err != nil {
			t.Fatalf("append %d: %v", i, err)
		}
		if got.Seq != int64(i) {
			t.Fatalf("seq %d, want %d", got.Seq, i)
		}
	}
	if m := l.months(karmaDeskOrgID); len(m) != 1 || m[0] != "2026-12" {
		t.Fatalf("months %v", m)
	}
	if o := l.orgs(); len(o) != 1 || o[0] != karmaDeskOrgID {
		t.Fatalf("orgs %v", o)
	}
	if _, err := l.append(AuditEntry{Time: at, OrgID: "org_karma_desk/../x", Method: "GET", Route: "/x", Status: 200}); err == nil {
		t.Fatal("path-like org id accepted")
	}
}

// Workbench files of the desk org: generate used to fail with
// `invalid workbench artefact id "org_karma_desk"` (500 storage error).
func TestWorkbenchFilePathAcceptsDeskOrg(t *testing.T) {
	s := &Server{cfg: Config{DataDir: t.TempDir()}}
	if _, err := s.wbFilePath(karmaDeskOrgID, "wbd_0123456789abcdef01234567", "wbg_0123456789abcdef01234567"); err != nil {
		t.Fatalf("desk org refused: %v", err)
	}
	for _, ids := range [][3]string{
		{"org_karma_desk/..", "wbd_0123456789abcdef01234567", "wbg_0123456789abcdef01234567"},
		{karmaDeskOrgID, "../x", "wbg_0123456789abcdef01234567"},
		{karmaDeskOrgID, "wbd_0123456789abcdef01234567", "org_karma_desk"},
	} {
		if _, err := s.wbFilePath(ids[0], ids[1], ids[2]); err == nil {
			t.Errorf("%v accepted", ids)
		}
	}
}
