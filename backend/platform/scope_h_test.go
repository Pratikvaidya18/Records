// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"archive/zip"
	"bytes"
	"mime/multipart"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"interim-registers/workforce"
)

// ---------- helpers ----------

func (c *client) uploadEvidence(subjectType, subjectID, name string, data []byte) resp {
	c.e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", name)
	fw.Write(data)
	mw.WriteField("subject_type", subjectType)
	mw.WriteField("subject_id", subjectID)
	mw.WriteField("evidence_type", "scan_copy")
	mw.Close()
	return c.raw("POST", "/evidence", &buf, mw.FormDataContentType(), map[string]string{"X-CSRF-Token": c.csrf})
}

func hZipBytes(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for n, c := range files {
		w, _ := zw.Create(n)
		w.Write([]byte(c))
	}
	zw.Close()
	return b.Bytes()
}

const hDocxCT = `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/></Types>`

// generates the demo scope for a pre-code period and returns the item for
// the Bengaluru Form T register (matched to the fake library format).
func hScopeFormT(t *testing.T, c *client) (map[string]any, string) {
	t.Helper()
	r := c.do("POST", "/scope/versions", map[string]any{"period": "2025-10"})
	if r.Status != http.StatusCreated {
		t.Fatalf("generate scope: %d %s", r.Status, r.Body)
	}
	for _, x := range r.json(t)["items"].([]any) {
		it := x.(map[string]any)["item"].(map[string]any)
		if it["format_id"] == "se-karnataka-form-t" {
			return it, it["location_id"].(string)
		}
	}
	t.Fatalf("no Form T item in scope: %s", r.Body[:min(len(r.Body), 2000)])
	return nil, ""
}

// ---------- score ----------

func TestHScoreHandWorked(t *testing.T) {
	cfg := hDefaultScoreConfig("org")
	f := func(sev string, blocking bool) InsightScoreFinding {
		return InsightScoreFinding{Severity: sev, Blocking: blocking}
	}
	ded := func(n int) []hScoreDed { return make([]hScoreDed, n) }

	// 1 critical (blocking), 2 high, 3 medium, 4 low:
	// 100 − 10 − 2×5 − 3×2 − 4×1 = 70; 6 overdue × 3 = 18 → capped 15 → 55;
	// 2 missing × 2 = 4 → 51; blocking cap 40 → 40.
	fs := []InsightScoreFinding{f("critical", true), f("high", false), f("high", false), f("medium", false), f("medium", false), f("medium", false),
		f("low", false), f("low", false), f("low", false), f("low", false)}
	b := hComputeScore(cfg, "company", "o", "Org", fs, ded(6), ded(2))
	if b.Raw != 51 || b.Score != 40 || b.CappedBy != "stop_run" || b.Critical != 1 || b.High != 2 || b.Medium != 3 || b.Low != 4 {
		t.Fatalf("case 1: %+v", b)
	}
	pts := 0
	for _, c := range b.Components {
		if c.Kind != "cap" {
			pts += c.Points
		}
	}
	if pts != 49 {
		t.Fatalf("components must add up to the deduction (49), got %d: %+v", pts, b.Components)
	}

	// 2 high, 1 medium, 1 overdue: 100 − 10 − 2 − 3 = 85, no cap.
	b = hComputeScore(cfg, "company", "o", "Org", []InsightScoreFinding{f("high", false), f("high", false), f("medium", false)}, ded(1), nil)
	if b.Score != 85 || b.CappedBy != "" {
		t.Fatalf("case 2: %+v", b)
	}
	// a non-blocking critical alone: 90, capped at 59 so the number never looks healthy
	b = hComputeScore(cfg, "company", "o", "Org", []InsightScoreFinding{f("critical", false)}, nil, nil)
	if b.Raw != 90 || b.Score != 59 || b.CappedBy != "critical" {
		t.Fatalf("case 3: %+v", b)
	}
	// floor at 0
	many := make([]InsightScoreFinding, 30)
	for i := range many {
		many[i] = f("high", false)
	}
	if b = hComputeScore(cfg, "company", "o", "Org", many, nil, nil); b.Score != 0 {
		t.Fatalf("case 4: %+v", b)
	}
	// custom weights from a config version
	cfg.Deductions["high"], cfg.OverdueCap = 3, 0
	if b = hComputeScore(cfg, "company", "o", "Org", []InsightScoreFinding{f("high", false)}, ded(10), nil); b.Score != 100-3-30 {
		t.Fatalf("case 5: %+v", b)
	}
}

func TestHScoreConfigAndSnapshotAPI(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("score@example.test")
	c.sample()
	// critical must stay critical
	bad := hDefaultScoreConfig("")
	bad.SeverityMap = map[string]string{"critical": "low", "error": "high", "warning": "medium", "info": "low"}
	if r := c.do("POST", "/insights/score/config", bad); r.Status != http.StatusBadRequest {
		t.Fatalf("critical downgrade accepted: %d", r.Status)
	}
	cfg := hDefaultScoreConfig("")
	cfg.Deductions["medium"] = 3
	r := c.do("POST", "/insights/score/config", cfg)
	if r.Status != http.StatusCreated || r.json(t)["version"].(float64) != 1 {
		t.Fatalf("config v1: %d %s", r.Status, r.Body)
	}
	r = c.do("POST", "/insights/score", map[string]any{})
	if r.Status != http.StatusCreated {
		t.Fatalf("compute: %d %s", r.Status, r.Body)
	}
	snaps := r.json(t)["items"].([]any)
	if len(snaps) != 4 || snaps[0].(map[string]any)["config_version"].(float64) != 1 {
		t.Fatalf("one snapshot per dataset period with config v1: %d", len(snaps))
	}
	g := c.do("GET", "/insights/score", nil).json(t)
	snap := g["snapshot"].(map[string]any)
	if snap["company"].(map[string]any)["components"] == nil || len(g["periods"].([]any)) != 4 {
		t.Fatalf("score view: %v", g)
	}
	tr := c.do("GET", "/insights/trends", nil).json(t)
	if len(tr["series"].([]any)) != 4 {
		t.Fatalf("trends from stored snapshots: %v", tr)
	}
}

// ---------- scope overrides and bundles ----------

func TestHScopeOverrideAffectsBundles(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("scope@example.test")
	ds := c.sample()
	it, loc := hScopeFormT(t, c)
	if it["status"] != "applicable" || it["template_status"] != "mapped" || it["source"] != "owner_library" {
		t.Fatalf("Form T item: %v", it)
	}
	why := c.do("GET", "/scope/items/"+it["id"].(string)+"/why", nil).json(t)
	w := why["why"].(map[string]any)
	if w["regime_basis"] == "" || len(w["triggers"].([]any)) == 0 || !strings.Contains(w["variant"].(string), "se-karnataka-form-t") {
		t.Fatalf("why drawer: %v", why)
	}
	req := c.do("GET", "/scope/items/"+it["id"].(string)+"/data-required", nil).json(t)
	if len(req["fields"].([]any)) == 0 || len(req["register_bindings"].([]any)) != 3 {
		t.Fatalf("data required drawer: %v", req)
	}
	// exclude needs reason, notes and evidence
	if r := c.do("POST", "/scope/overrides", map[string]any{"item_id": it["id"], "action": "exclude", "reason": "exempt", "notes": "exemption order"}); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("exclude without evidence: %d %s", r.Status, r.Body)
	}
	if r := c.do("POST", "/scope/overrides", map[string]any{"item_id": it["id"], "action": "exclude", "reason": "", "notes": "x"}); r.Status != http.StatusBadRequest {
		t.Fatalf("exclude without reason: %d", r.Status)
	}
	ev := c.uploadEvidence("override", it["id"].(string), "exemption.pdf", []byte("%PDF-1.4\n1 0 obj << /Type /Catalog >> endobj\n%%EOF\n"))
	if ev.Status != http.StatusCreated {
		t.Fatalf("evidence: %d %s", ev.Status, ev.Body)
	}
	evID := ev.json(t)["id"].(string)
	r := c.do("POST", "/scope/overrides", map[string]any{"item_id": it["id"], "action": "exclude", "reason": "exempt", "notes": "Exemption order (synthetic)", "evidence_id": evID})
	if r.Status != http.StatusCreated {
		t.Fatalf("exclude: %d %s", r.Status, r.Body)
	}
	ovID := r.json(t)["id"].(string)
	mx := c.do("GET", "/scope/matrix", nil).json(t)
	found := false
	for _, x := range mx["items"].([]any) {
		m := x.(map[string]any)
		if m["item"].(map[string]any)["id"] == it["id"] {
			found = m["effective_status"] == "excluded"
		}
	}
	if !found {
		t.Fatal("matrix does not show the exclusion")
	}
	bundle := func() map[string]any {
		r := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2025-10", "period_to": "2025-10", "location_ids": []string{loc}})
		if r.Status != http.StatusAccepted {
			t.Fatalf("bundle: %d %s", r.Status, r.Body)
		}
		return c.waitBundle(r.json(t)["id"].(string))
	}
	has := func(b map[string]any) (rendered bool, skipped string) {
		for _, x := range b["items"].([]any) {
			if x.(map[string]any)["format_id"] == "se-karnataka-form-t" {
				rendered = true
			}
		}
		for _, x := range b["not_rendered"].([]any) {
			if x.(map[string]any)["format_id"] == "se-karnataka-form-t" {
				skipped = x.(map[string]any)["state"].(string)
			}
		}
		return
	}
	if rendered, skipped := has(bundle()); rendered || skipped != "excluded_by_scope_override" {
		t.Fatalf("excluded register rendered=%v skipped=%q", rendered, skipped)
	}
	// revoke keeps history and the register comes back
	if r := c.do("POST", "/scope/overrides/"+ovID+"/revoke", map[string]any{"note": "exemption lapsed"}); r.Status != 200 {
		t.Fatalf("revoke: %d %s", r.Status, r.Body)
	}
	if rendered, _ := has(bundle()); !rendered {
		t.Fatal("revoked override still blocks the register")
	}
	// hold (no evidence needed unless exempt)
	if r := c.do("POST", "/scope/overrides", map[string]any{"item_id": it["id"], "action": "hold", "reason": "under_dispute", "notes": "awaiting inspector reply"}); r.Status != http.StatusCreated {
		t.Fatalf("hold: %d %s", r.Status, r.Body)
	}
	if _, skipped := has(bundle()); skipped != "held_by_scope_override" {
		t.Fatalf("held register: %q", skipped)
	}
	list := c.do("GET", "/scope/overrides", nil).json(t)["items"].([]any)
	if len(list) != 2 {
		t.Fatalf("overrides keep history: %d", len(list))
	}
}

func TestHScopeChangeRequestReview(t *testing.T) {
	e := seeded(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	it, _ := hScopeFormT(t, admin)
	r := admin.do("POST", "/scope/requests", map[string]any{"item_id": it["id"], "kind": "should_not_apply", "message": "This site closed in September"})
	if r.Status != http.StatusCreated {
		t.Fatalf("request: %d %s", r.Status, r.Body)
	}
	id := r.json(t)["id"].(string)
	// the client cannot decide its own dispute
	if r := admin.do("POST", "/scope/requests/"+id+"/decision", map[string]any{"status": "accepted", "note": "ok"}); r.Status != http.StatusForbidden {
		t.Fatalf("client decided own request: %d", r.Status)
	}
	if !contains(roleTable["support_operator"].Caps, "scope.review") || !contains(roleTable["karma_operator"].Caps, "scope.review") {
		t.Fatal("support and Karma operators must review scope disputes")
	}
}


// ---------- evidence safety ----------

func TestHEvidenceUploadSafety(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("evidence@example.test")
	c.sample()
	r := c.do("POST", "/scope/versions", map[string]any{"period": "2025-10"})
	var rec string
	for _, x := range r.json(t)["items"].([]any) {
		it := x.(map[string]any)["item"].(map[string]any)
		if it["item_type"] == "record" && it["status"] == "applicable" {
			rec = it["id"].(string)
			break
		}
	}
	if rec == "" {
		t.Fatal("no maintain-only record in scope")
	}
	cases := []struct {
		name string
		data []byte
		want int
	}{
		{"licence.pdf", []byte("%PDF-1.4\n%%EOF\n"), 201},
		{"photo.png", []byte("\x89PNG\r\n\x1a\nxxxx"), 201},
		{"photo.jpg", []byte{0xFF, 0xD8, 0xFF, 0xE0, 1, 2}, 201},
		{"policy.docx", hZipBytes(t, map[string]string{"[Content_Types].xml": hDocxCT, "word/document.xml": "<w:document/>"}), 201},
		{"sheet.xlsx", hZipBytes(t, map[string]string{"[Content_Types].xml": hDocxCT, "xl/workbook.xml": "<workbook/>"}), 201},
		{"macro.docx", hZipBytes(t, map[string]string{"[Content_Types].xml": hDocxCT, "word/document.xml": "<w:document/>", "word/vbaProject.bin": "x"}), 422},
		{"macro2.docx", hZipBytes(t, map[string]string{"[Content_Types].xml": strings.Replace(hDocxCT, "application/xml", "application/vnd.ms-word.document.macroEnabled.main+xml", 1), "word/document.xml": "<w:document/>"}), 422},
		{"chunk.docx", hZipBytes(t, map[string]string{"[Content_Types].xml": hDocxCT, "word/document.xml": `<w:document><w:altChunk r:id="x"/></w:document>`}), 422},
		{"include.docx", hZipBytes(t, map[string]string{"[Content_Types].xml": hDocxCT, "word/document.xml": `<w:document><w:instrText> INCLUDETEXT "http://x" </w:instrText></w:document>`}), 422},
		{"extlink.xlsx", hZipBytes(t, map[string]string{"[Content_Types].xml": hDocxCT, "xl/workbook.xml": "<workbook/>", "xl/_rels/workbook.xml.rels": `<Relationship TargetMode="External" Target="http://x"/>`}), 422},
		{"script.pdf", []byte("%PDF-1.4\n<< /OpenAction << /S /JavaScript /JS (app.alert(1)) >> >>\n"), 422},
		{"escaped.pdf", []byte("%PDF-1.4\n<< /S /J#61vaScript >>\n"), 422},
		{"launch.pdf", []byte("%PDF-1.4\n<< /S /Launch /F (cmd.exe) >>\n"), 422},
		{"fake.png", []byte("GIF89a"), 422},
		{"notpdf.pdf", []byte("<html>"), 422},
		{"tool.exe", []byte("MZ"), 422},
		{"page.html", []byte("<script>"), 422},
		{"macro.xlsm", hZipBytes(t, map[string]string{"xl/workbook.xml": "<workbook/>"}), 422},
	}
	for _, tc := range cases {
		if r := c.uploadEvidence("record", rec, tc.name, tc.data); r.Status != tc.want {
			t.Errorf("%s: got %d want %d: %s", tc.name, r.Status, tc.want, r.Body)
		}
	}
	big := append([]byte("%PDF-1.4\n"), bytes.Repeat([]byte("a"), hEvidenceMaxBytes)...)
	if r := c.uploadEvidence("record", rec, "big.pdf", big); r.Status != http.StatusRequestEntityTooLarge {
		t.Errorf("oversized: %d", r.Status)
	}
	// five accepted versions; only the newest is current; bytes and hash round-trip
	list := c.do("GET", "/evidence", nil).json(t)["items"].([]any)
	if len(list) != 5 {
		t.Fatalf("versions stored: %d", len(list))
	}
	current := 0
	for _, x := range list {
		m := x.(map[string]any)
		if !m["superseded"].(bool) {
			current++
			if m["version"].(float64) != 5 {
				t.Fatalf("current version: %v", m)
			}
			d := c.do("GET", "/evidence/"+m["id"].(string)+"/download", nil)
			if d.Status != 200 || sha256Hex(d.Body) != m["sha256"] || d.Header.Get("X-Content-SHA256") != m["sha256"] {
				t.Fatalf("download: %d", d.Status)
			}
		}
	}
	if current != 1 {
		t.Fatalf("current versions: %d", current)
	}
	recs := c.do("GET", "/records", nil).json(t)
	if recs["counts"].(map[string]any)["uploaded"].(float64) < 1 {
		t.Fatalf("records workspace counts: %v", recs["counts"])
	}
	z := c.do("GET", "/records/binder.zip", nil)
	if z.Status != 200 || !bytes.HasPrefix(z.Body, []byte("PK")) {
		t.Fatalf("binder: %d", z.Status)
	}
	zr, _ := zip.NewReader(bytes.NewReader(z.Body), int64(len(z.Body)))
	names := []string{}
	for _, f := range zr.File {
		names = append(names, f.Name)
	}
	if !strings.Contains(strings.Join(names, "\n"), "/v5 sheet.xlsx") || !contains(names, "index.csv") {
		t.Fatalf("binder files: %v", names)
	}
}

// ---------- lock as final ----------

func TestHLockAsFinalImmutable(t *testing.T) {
	e := newEnv(t)
	c := e.client().mustRegister("lock@example.test")
	ds := c.sample()
	_, loc := hScopeFormT(t, c)
	gen := func() string {
		r := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2025-10", "period_to": "2025-10", "location_ids": []string{loc}})
		id := r.json(t)["id"].(string)
		c.waitBundle(id)
		return id
	}
	b1 := gen()
	if r := c.do("POST", "/bundles/"+b1+"/lock", map[string]any{"confirm": false, "comment": "final"}); r.Status != http.StatusBadRequest {
		t.Fatalf("lock without confirmation: %d", r.Status)
	}
	if r := c.do("POST", "/bundles/"+b1+"/lock", map[string]any{"confirm": true, "comment": ""}); r.Status != http.StatusBadRequest {
		t.Fatalf("lock without comment: %d", r.Status)
	}
	r := c.do("POST", "/bundles/"+b1+"/lock", map[string]any{"confirm": true, "comment": "Final for October 2025"})
	if r.Status != http.StatusCreated || r.json(t)["version"].(float64) != 1 {
		t.Fatalf("lock: %d %s", r.Status, r.Body)
	}
	if r := c.do("POST", "/bundles/"+b1+"/lock", map[string]any{"confirm": true, "comment": "again"}); r.Status != http.StatusConflict {
		t.Fatalf("second lock: %d", r.Status)
	}
	e.clock.Advance(time.Minute)
	c = e.login("lock@example.test", "correct horse battery")
	b2 := gen()
	packs := c.do("GET", "/packs", nil).json(t)["items"].([]any)
	byID := map[string]map[string]any{}
	for _, x := range packs {
		m := x.(map[string]any)
		byID[m["bundle_id"].(string)] = m
	}
	if byID[b1]["status"] != "locked" || byID[b1]["version"].(float64) != 1 || byID[b2]["status"] != "generated" || byID[b2]["version"].(float64) != 2 {
		t.Fatalf("regenerated pack must be a new version: %v / %v", byID[b1], byID[b2])
	}
	if g := c.do("GET", "/bundles/"+b1+"/lock", nil).json(t); g["intact"] != true {
		t.Fatalf("lock intact: %v", g)
	}
	// tampering with the locked artefact is detected
	p := filepath.Join(e.dir, "bundles", b1+".zip")
	if err := os.WriteFile(p, []byte("tampered"), 0o600); err != nil {
		t.Fatal(err)
	}
	if g := c.do("GET", "/bundles/"+b1+"/lock", nil).json(t); g["intact"] != false {
		t.Fatalf("tampered pack still intact: %v", g)
	}
	// a preparer cannot lock
	c.do("POST", "/members", map[string]any{"email": "prep.lock@example.test", "name": "Prep", "role": "preparer", "initial_password": "correct horse battery"})
	prep := e.login("prep.lock@example.test", "correct horse battery")
	if r := prep.do("POST", "/bundles/"+b2+"/lock", map[string]any{"confirm": true, "comment": "x"}); r.Status != http.StatusForbidden {
		t.Fatalf("preparer lock: %d", r.Status)
	}
	tree := c.do("GET", "/binder/tree?period=2025-10", nil).json(t)
	if len(tree["periods"].([]any)) != 1 {
		t.Fatalf("binder tree: %v", tree)
	}
}

// ---------- tasks ----------

func TestHTaskSLATransitions(t *testing.T) {
	e := newEnv(t)
	admin := e.client().mustRegister("tasks@example.test")
	admin.sample()
	for _, m := range []string{"owner.task@example.test", "other.task@example.test"} {
		if r := admin.do("POST", "/members", map[string]any{"email": m, "name": strings.Split(m, ".")[0], "role": "preparer", "initial_password": "correct horse battery"}); r.Status != http.StatusCreated {
			t.Fatalf("member: %d %s", r.Status, r.Body)
		}
	}
	owner := e.login("owner.task@example.test", "correct horse battery")
	other := e.login("other.task@example.test", "correct horse battery")
	advance := func(d time.Duration) { // sessions expire; sign in again after moving the clock
		e.clock.Advance(d)
		owner = e.login("owner.task@example.test", "correct horse battery")
		other = e.login("other.task@example.test", "correct horse battery")
		admin = e.login("tasks@example.test", "correct horse battery")
	}
	me := owner.do("GET", "/me", nil).json(t)["user"].(map[string]any)["id"].(string)
	r := admin.do("POST", "/tasks", map[string]any{"title": "Fix gross for KD013", "type": "audit_fix", "severity": "critical", "owner_id": me})
	if r.Status != http.StatusCreated {
		t.Fatalf("task: %d %s", r.Status, r.Body)
	}
	task := r.json(t)["task"].(map[string]any)
	id := task["id"].(string)
	if task["due_date"] != "2026-10-20" || task["status"] != "new" {
		t.Fatalf("critical SLA is 2 days: %v", task)
	}
	// unknown link is refused
	if r := admin.do("POST", "/tasks", map[string]any{"title": "x", "link": map[string]any{"type": "finding", "id": "nope"}}); r.Status != http.StatusUnprocessableEntity {
		t.Fatalf("unknown finding link: %d", r.Status)
	}
	// due soon (day before due)
	advance(24 * time.Hour)
	ch := owner.do("GET", "/tasks/chasers", nil).json(t)
	if ch["unread"].(float64) != 1 || ch["items"].([]any)[0].(map[string]any)["kind"] != "due_soon" {
		t.Fatalf("due soon chaser: %v", ch)
	}
	// overdue by 1 day: chaser to owner, escalation level 1
	advance(48 * time.Hour)
	l := owner.do("GET", "/tasks?view=overdue", nil).json(t)
	if len(l["items"].([]any)) != 1 || l["items"].([]any)[0].(map[string]any)["task"].(map[string]any)["escalation_level"].(float64) != 1 {
		t.Fatalf("overdue level 1: %v", l)
	}
	owner.do("GET", "/tasks", nil) // idempotent within a day
	ch = owner.do("GET", "/tasks/chasers", nil).json(t)
	if len(ch["items"].([]any)) != 2 {
		t.Fatalf("chasers per day are not repeated: %d", len(ch["items"].([]any)))
	}
	// 3 days overdue: escalated to administrators
	advance(48 * time.Hour)
	g := admin.do("GET", "/tasks/"+id, nil).json(t)
	if g["task"].(map[string]any)["escalation_level"].(float64) != 2 || g["days_overdue"].(float64) != 3 {
		t.Fatalf("escalation: %v", g)
	}
	ach := admin.do("GET", "/tasks/chasers", nil).json(t)
	if ach["items"].([]any)[0].(map[string]any)["kind"] != "escalated" {
		t.Fatalf("admin escalation chaser: %v", ach)
	}
	// comments and status transitions
	if r := other.do("POST", "/tasks/"+id+"/comments", map[string]any{"text": "I can help"}); r.Status != http.StatusCreated {
		t.Fatalf("comment: %d", r.Status)
	}
	if r := other.do("PATCH", "/tasks/"+id, map[string]any{"status": "in_progress"}); r.Status != 200 {
		t.Fatalf("in progress: %d", r.Status)
	}
	if r := other.do("PATCH", "/tasks/"+id, map[string]any{"status": "done"}); r.Status != http.StatusForbidden {
		t.Fatalf("non-owner closed: %d", r.Status)
	}
	if r := owner.do("PATCH", "/tasks/"+id, map[string]any{"status": "done", "note": "corrected"}); r.Status != 200 {
		t.Fatalf("owner close: %d %s", r.Status, r.Body)
	}
	g = owner.do("GET", "/tasks/"+id, nil).json(t)
	if g["overdue"] != false || len(g["task"].(map[string]any)["history"].([]any)) < 5 {
		t.Fatalf("closed task: %v", g)
	}
}

// ---------- tenancy and location scope ----------

func TestHTenancyIsolation(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("tenant.a@example.test")
	b := e.client().mustRegister("tenant.b@example.test")
	dsA := a.sample()
	b.sample()
	itA, locA := hScopeFormT(t, a)
	hScopeFormT(t, b)
	ev := a.uploadEvidence("record", itA["id"].(string), "a.pdf", []byte("%PDF-1.4\n"))
	evID := ev.json(t)["id"].(string)
	task := a.do("POST", "/tasks", map[string]any{"title": "A only", "link": map[string]any{"type": "record", "id": itA["id"]}}).json(t)["task"].(map[string]any)["id"].(string)
	r := a.do("POST", "/bundles", map[string]any{"dataset_id": dsA, "period_from": "2025-10", "period_to": "2025-10", "location_ids": []string{locA}})
	bid := r.json(t)["id"].(string)
	a.waitBundle(bid)
	for _, p := range []string{"/scope/items/" + itA["id"].(string), "/evidence/" + evID + "/download", "/tasks/" + task, "/bundles/" + bid + "/lock"} {
		if r := b.do("GET", p, nil); r.Status != http.StatusNotFound {
			t.Errorf("GET %s from another org: %d", p, r.Status)
		}
	}
	if r := b.do("POST", "/bundles/"+bid+"/lock", map[string]any{"confirm": true, "comment": "x"}); r.Status != http.StatusNotFound {
		t.Errorf("lock another org's pack: %d", r.Status)
	}
	if r := b.do("POST", "/scope/overrides", map[string]any{"item_id": itA["id"], "action": "hold", "reason": "other", "notes": "x"}); r.Status != http.StatusNotFound {
		t.Errorf("override another org's item: %d", r.Status)
	}
	if r := b.do("POST", "/tasks/"+task+"/comments", map[string]any{"text": "x"}); r.Status != http.StatusNotFound {
		t.Errorf("comment on another org's task: %d", r.Status)
	}
	for _, p := range []string{"/evidence", "/tasks", "/scope/overrides"} {
		if bytes.Contains(b.do("GET", p, nil).Body, []byte(evID)) || bytes.Contains(b.do("GET", p, nil).Body, []byte(task)) {
			t.Errorf("%s leaks another org's ids", p)
		}
	}
}

func TestHLocationUserScope(t *testing.T) {
	e := seeded(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	if r := admin.do("POST", "/scope/versions", map[string]any{"period": "2025-10"}); r.Status != http.StatusCreated {
		t.Fatalf("scope: %d %s", r.Status, r.Body)
	}
	lu := e.login(personaEmail("location_user"), DemoPassword)
	mx := lu.do("GET", "/scope/matrix", nil).json(t)
	names := map[string]bool{}
	for _, x := range mx["items"].([]any) {
		names[x.(map[string]any)["item"].(map[string]any)["location_name"].(string)] = true
	}
	if len(names) != 1 {
		t.Fatalf("location user sees %v", names)
	}
	if r := lu.do("POST", "/scope/versions", map[string]any{}); r.Status != http.StatusForbidden {
		t.Fatalf("location user generated scope: %d", r.Status)
	}
	if r := lu.do("POST", "/insights/score", map[string]any{}); r.Status != http.StatusForbidden {
		t.Fatalf("location user computed company score: %d", r.Status)
	}
}

// ---------- anomalies ----------

func TestHAnomaliesComputed(t *testing.T) {
	locs := []workforce.Location{{ID: "l1", Name: "Site", EstablishmentTypes: []string{"contractor_site"}, Headcount: 5}}
	m := func(per, rate, gross, ot, otw, open, close string, att []string, dw string) workforce.MonthRecord {
		return workforce.MonthRecord{EmployeeCode: "E1", LocationID: "l1", Period: per, RateOfWages: rate, RateBasis: "monthly", Gross: gross, OTHours: ot,
			Earnings: map[string]string{"ot_wages": otw}, LeaveOpening: open, LeaveClosing: close, Attendance: att, DaysWorked: dw, DaysPayable: "30"}
	}
	att := make([]string, 30)
	for i := range att {
		att[i] = "P"
	}
	ds := workforce.Dataset{Periods: []string{"2026-08", "2026-09"}, Employees: []workforce.Employee{{Code: "E1", Name: "Synthetic One", LocationID: "l1"}},
		Months: []workforce.MonthRecord{m("2026-08", "20000", "20000", "", "", "5", "6", nil, "26"), m("2026-09", "18000", "30000", "4", "", "4", "7", att, "26")}}
	an, _ := hComputeAnomalies(hDefaultAnomalyConfig(""), ds, locs, nil)
	got := map[string]bool{}
	for _, a := range an {
		got[a.Key] = true
		if a.Severity == "critical" {
			t.Fatalf("anomalies are warnings: %v", a)
		}
	}
	for _, k := range []string{"weekly_off", "min_wage", "attendance_payroll", "ot", "leave", "contractor_headcount", "pay_variance"} {
		if !got[k] {
			t.Errorf("missing anomaly %s (got %v)", k, got)
		}
	}
}
