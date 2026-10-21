// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"archive/zip"
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"regexp"
	"strings"
	"testing"
	"time"

	"interim-registers/workforce"
)

// ---------- helpers ----------

func (c *client) bulkUpload(kind, filename string, data []byte, fields map[string]string) resp {
	c.e.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for k, v := range fields {
		_ = mw.WriteField(k, v)
	}
	fw, _ := mw.CreateFormFile("file", filename)
	fw.Write(data)
	mw.Close()
	return c.raw("POST", "/bulk/"+kind+"/imports", &buf, mw.FormDataContentType(), map[string]string{"X-CSRF-Token": c.csrf})
}

// bulkWait polls a job until it leaves the given transient states.
func (c *client) bulkWait(kind, id string, transient ...string) map[string]any {
	c.e.t.Helper()
	deadline := time.Now().Add(3 * time.Minute)
	for time.Now().Before(deadline) {
		r := c.do("GET", "/bulk/"+kind+"/imports/"+id, nil)
		if r.Status != 200 {
			c.e.t.Fatalf("job %s: %d %s", id, r.Status, r.Body)
		}
		m := r.json(c.e.t)
		busy := false
		for _, s := range transient {
			if m["status"] == s {
				busy = true
			}
		}
		if !busy {
			return m
		}
		time.Sleep(15 * time.Millisecond)
	}
	c.e.t.Fatalf("job %s did not finish", id)
	return nil
}

// bulkRun uploads a file and waits for its validation.
func (c *client) bulkRun(kind string, data []byte) map[string]any {
	c.e.t.Helper()
	r := c.bulkUpload(kind, kind+".xlsx", data, nil)
	if r.Status != http.StatusAccepted {
		c.e.t.Fatalf("upload %s: %d %s", kind, r.Status, r.Body)
	}
	return c.bulkWait(kind, r.json(c.e.t)["id"].(string), "queued", "validating")
}

func (c *client) bulkCommit(kind, id string) map[string]any {
	c.e.t.Helper()
	r := c.do("POST", "/bulk/"+kind+"/imports/"+id+"/commit", nil)
	if r.Status != http.StatusAccepted {
		c.e.t.Fatalf("commit %s: %d %s", kind, r.Status, r.Body)
	}
	return c.bulkWait(kind, id, "committing")
}

func bulkCount(m map[string]any, k string) int {
	v, _ := m["counts"].(map[string]any)[k].(float64)
	return int(v)
}

// bulkTemplate downloads a kind's template and returns its header.
func bulkTemplate(t *testing.T, c *client, kind string) []string {
	t.Helper()
	r := c.do("GET", "/bulk/"+kind+"/template.xlsx", nil)
	if r.Status != 200 {
		t.Fatalf("template %s: %d %s", kind, r.Status, r.Body)
	}
	book, err := readXLSX(r.Body)
	if err != nil {
		t.Fatalf("template %s unreadable: %v", kind, err)
	}
	if len(book.Order) != 2 || book.Order[1] != "README" {
		t.Fatalf("template %s sheets %v", kind, book.Order)
	}
	rows := book.Sheets[book.Order[0]]
	if len(rows) < 2 {
		t.Fatalf("template %s has no example row", kind)
	}
	var head []string
	for _, x := range rows[0] {
		head = append(head, strings.TrimSuffix(x.V, "*"))
	}
	k, _ := bulkKindByID(kind)
	if len(head) != len(k.Cols) {
		t.Fatalf("template %s header %v", kind, head)
	}
	for i, col := range k.Cols {
		if head[i] != col.Name || (col.Req != strings.HasSuffix(rows[0][i].V, "*")) {
			t.Fatalf("template %s column %d = %q", kind, i, rows[0][i].V)
		}
	}
	readme := book.Sheets["README"]
	if len(readme) < len(k.Cols)+5 {
		t.Fatalf("template %s README too short", kind)
	}
	return head
}

// bulkBook fills the template's header with rows given by column name.
func bulkBook(t *testing.T, sheet string, head []string, rows []map[string]string) []byte {
	t.Helper()
	out := [][]string{}
	h := make([]string, len(head))
	copy(h, head)
	out = append(out, h)
	for _, r := range rows {
		line := make([]string, len(head))
		for i, c := range head {
			line[i] = r[c]
		}
		out = append(out, line)
	}
	b, err := writeXLSX([]xlsxSheet{{Name: sheet, Rows: out}, {Name: "README", Rows: [][]string{{"synthetic"}}}})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// bulkAddMember creates a member with a role (auditor for capability denial).
func bulkAddMember(t *testing.T, admin *client, email, role string) *client {
	t.Helper()
	r := admin.do("POST", "/members", map[string]any{"email": email, "name": "Synthetic " + role, "role": role, "initial_password": "synthetic-pass-2026"})
	if r.Status != http.StatusCreated {
		t.Fatalf("add member %s: %d %s", role, r.Status, r.Body)
	}
	return admin.e.login(email, "synthetic-pass-2026")
}

// bulkPatchXLSX rewrites the first worksheet's XML (to plant a formula).
func bulkPatchXLSX(t *testing.T, book []byte, re *regexp.Regexp, repl string) []byte {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(book), int64(len(book)))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	patched := false
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		if f.Name == "xl/worksheets/sheet1.xml" && re.Match(b) {
			b, patched = re.ReplaceAll(b, []byte(repl)), true
		}
		w, _ := zw.Create(f.Name)
		w.Write(b)
	}
	zw.Close()
	if !patched {
		t.Fatal("cell to patch not found")
	}
	return out.Bytes()
}

// ---------- the per-kind contract ----------

type bulkFixture struct {
	kind      string
	admin     string // demo persona email
	rows      func(t *testing.T, e *testEnv, c *client) []map[string]string
	bad       func(t *testing.T, e *testEnv, c *client) []map[string]string
	add, upd  int
	afterSave func(t *testing.T, e *testEnv, c *client)
}

// runBulkFixture checks one import type: template round trip, dry-run
// counts, commit, idempotent re-upload, error rows and their report,
// capability denial and tenant isolation, and the audit entry.
func runBulkFixture(t *testing.T, f bulkFixture) {
	e := returnsEnv(t)
	admin := e.login(f.admin, DemoPassword)
	k, _ := bulkKindByID(f.kind)
	head := bulkTemplate(t, admin, f.kind)
	rows := f.rows(t, e, admin)
	file := bulkBook(t, k.Sheet, head, rows)

	// dry run: nothing is saved yet
	job := admin.bulkRun(f.kind, file)
	if job["status"] != "ready" || bulkCount(job, "add") != f.add || bulkCount(job, "update") != f.upd || bulkCount(job, "error") != 0 {
		t.Fatalf("%s dry run: %v", f.kind, job)
	}
	again := admin.bulkRun(f.kind, file)
	if bulkCount(again, "add") != f.add || bulkCount(again, "update") != f.upd {
		t.Fatalf("%s: the preview saved something: %v", f.kind, again)
	}
	// results report lists every row
	r := admin.do("GET", "/bulk/"+f.kind+"/imports/"+job["id"].(string)+"/results.csv", nil)
	if r.Status != 200 || strings.Count(string(r.Body), "\n") != len(rows)+1 {
		t.Fatalf("%s results.csv: %d %s", f.kind, r.Status, r.Body)
	}
	// commit
	done := admin.bulkCommit(f.kind, job["id"].(string))
	if done["status"] != "done" {
		t.Fatalf("%s commit: %v", f.kind, done)
	}
	if r := admin.do("POST", "/bulk/"+f.kind+"/imports/"+job["id"].(string)+"/commit", nil); r.Status != 409 {
		t.Fatalf("%s second commit: %d", f.kind, r.Status)
	}
	if f.afterSave != nil {
		f.afterSave(t, e, admin)
	}
	// the stale preview made before the commit is refused with a fresh preview
	stale := admin.bulkCommit(f.kind, again["id"].(string))
	if stale["status"] == "done" && f.add+f.upd > 0 {
		t.Fatalf("%s: a stale preview was committed: %v", f.kind, stale)
	}
	// idempotent re-upload: every row unchanged, nothing to save
	re := admin.bulkRun(f.kind, file)
	if re["status"] != "ready" || bulkCount(re, "unchanged") != len(rows) || bulkCount(re, "add")+bulkCount(re, "update") != 0 {
		t.Fatalf("%s re-upload: %v", f.kind, re)
	}
	if d := admin.bulkCommit(f.kind, re["id"].(string)); d["status"] != "done" {
		t.Fatalf("%s re-upload commit: %v", f.kind, d)
	}
	// error rows: the file is invalid, the report names them, nothing saves
	badRows := f.bad(t, e, admin)
	inv := admin.bulkRun(f.kind, bulkBook(t, k.Sheet, head, append(append([]map[string]string{}, rows...), badRows...)))
	if inv["status"] != "invalid" || bulkCount(inv, "error") < len(badRows) {
		t.Fatalf("%s bad rows: %v", f.kind, inv)
	}
	er := admin.do("GET", "/bulk/"+f.kind+"/imports/"+inv["id"].(string)+"/errors.csv", nil)
	if er.Status != 200 || !strings.Contains(string(er.Body), ",error,") {
		t.Fatalf("%s errors.csv: %d %s", f.kind, er.Status, er.Body)
	}
	if r := admin.do("POST", "/bulk/"+f.kind+"/imports/"+inv["id"].(string)+"/commit", nil); r.Status != 409 {
		t.Fatalf("%s: an invalid file was committed: %d", f.kind, r.Status)
	}
	// capability: an auditor cannot upload or commit
	aud := bulkAddMember(t, admin, "bulk-auditor-"+strings.ReplaceAll(f.kind, "_", "-")+"@records.example", "auditor")
	if r := aud.bulkUpload(f.kind, "x.xlsx", file, nil); r.Status != http.StatusForbidden {
		t.Fatalf("%s auditor upload: %d %s", f.kind, r.Status, r.Body)
	}
	if r := aud.do("POST", "/bulk/"+f.kind+"/imports/"+re["id"].(string)+"/commit", nil); r.Status != http.StatusForbidden {
		t.Fatalf("%s auditor commit: %d", f.kind, r.Status)
	}
	// tenant isolation: another organisation sees nothing of this job
	other := e.client().mustRegister("bulk-other-" + strings.ReplaceAll(f.kind, "_", "-") + "@records.example")
	for _, p := range []string{"", "/errors.csv", "/results.csv"} {
		if r := other.do("GET", "/bulk/"+f.kind+"/imports/"+job["id"].(string)+p, nil); r.Status != 404 && r.Status != 403 {
			t.Fatalf("%s other org GET%s: %d", f.kind, p, r.Status)
		}
	}
	if r := other.do("POST", "/bulk/"+f.kind+"/imports/"+re["id"].(string)+"/commit", nil); r.Status != 404 && r.Status != 403 {
		t.Fatalf("%s other org commit: %d", f.kind, r.Status)
	}
	// audit: the commit is recorded with the kind and counts
	entries, _ := e.srv.auditLog().read(admin.org, e.srv.now().Format("2006-01"))
	found := false
	for _, x := range entries {
		if x.Action == "bulk."+f.kind+".commit" && x.SubjectID == job["id"] && x.ActorEmail == f.admin {
			found = true
		}
	}
	if !found {
		t.Fatalf("%s: no audit entry for the commit", f.kind)
	}
}

const (
	bulkCompanyAdmin    = "admin.demo@records.example"
	bulkConsultantAdmin = "consultant.demo@records.example"
	bulkContractorAdmin = "contractor.demo@records.example"
)

func bulkLatestDataset(t *testing.T, e *testEnv, org string) workforce.Dataset {
	t.Helper()
	sets, err := e.srv.repo.ListDatasets(org)
	if err != nil || len(sets) == 0 {
		t.Fatalf("datasets: %v", err)
	}
	best := bulkNewestDataset(sets)
	d, err := e.srv.repo.Dataset(org, best.ID)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func bulkFirstLocation(t *testing.T, c *client) (string, string) {
	t.Helper()
	r := c.do("GET", "/locations", nil)
	items, _ := r.json(t)["locations"].([]any)
	if len(items) == 0 {
		t.Fatalf("no locations: %s", r.Body)
	}
	x := items[0].(map[string]any)
	return x["id"].(string), x["name"].(string)
}

func TestBulkMembers(t *testing.T) {
	runBulkFixture(t, bulkFixture{kind: "members", admin: bulkCompanyAdmin, add: 1, upd: 1,
		rows: func(t *testing.T, e *testEnv, c *client) []map[string]string {
			return []map[string]string{
				{"Email": "bulk.member@records.example", "Name": "Bulk Member (synthetic)", "Role": "company_user", "Initial Password": "synthetic-pass-2026"},
				{"Email": "location.demo@records.example", "Name": "ignored", "Role": "location_user", "Locations": "Bengaluru HQ office;Pune plant"},
			}
		},
		bad: func(t *testing.T, e *testEnv, c *client) []map[string]string {
			return []map[string]string{{"Email": "bulk.bad@records.example", "Name": "Bad", "Role": "emperor", "Initial Password": "synthetic-pass-2026"},
				{"Email": "bulk.short@records.example", "Name": "Short", "Role": "preparer", "Initial Password": "short"}}
		},
		afterSave: func(t *testing.T, e *testEnv, c *client) {
			e.login("bulk.member@records.example", "synthetic-pass-2026") // the new member can sign in
			u, _ := e.srv.repo.UserByEmail("location.demo@records.example")
			if len(u.LocationIDs) != 2 {
				t.Fatalf("locations not updated: %v", u.LocationIDs)
			}
		}})
}

func TestBulkMembersKeepsLastAdmin(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(bulkCompanyAdmin, DemoPassword)
	head := bulkTemplate(t, admin, "members")
	job := admin.bulkRun("members", bulkBook(t, "Members", head, []map[string]string{{"Email": bulkCompanyAdmin, "Name": "x", "Role": "auditor"}}))
	if job["status"] != "invalid" || !strings.Contains(fmt.Sprint(job["results"]), "at least one administrator") {
		t.Fatalf("last admin demoted: %v", job)
	}
}

func TestBulkRegistrations(t *testing.T) {
	runBulkFixture(t, bulkFixture{kind: "registrations", admin: bulkCompanyAdmin, add: 0, upd: 2,
		rows: func(t *testing.T, e *testEnv, c *client) []map[string]string {
			return []map[string]string{
				{"Location Code": "Pune plant", "Registration Key": "factory_licence", "Number": "SYN-BULK-FAC-1", "Valid To": "2027-12-31"},
				{"Location Code": "Pune plant", "Registration Key": "lwf_registration", "Number": "SYN-BULK-LWF-1"},
			}
		},
		bad: func(t *testing.T, e *testEnv, c *client) []map[string]string {
			return []map[string]string{{"Location Code": "Nowhere", "Registration Key": "se", "Number": "X"},
				{"Location Code": "Pune plant", "Registration Key": "passport", "Number": "X"},
				{"Location Code": "Pune plant", "Registration Key": "se", "Number": "X", "Valid To": "31/12/2027"}}
		},
		afterSave: func(t *testing.T, e *testEnv, c *client) {
			locs, _ := e.srv.repo.ListLocations(c.org)
			for _, l := range locs {
				if l.Name == "Pune plant" {
					p, _ := e.srv.repo.LocationProfiles(c.org)
					if l.Registrations["factory_licence"] != "SYN-BULK-FAC-1" || p[l.ID].RegValidTo["factory_licence"] != "2027-12-31" {
						t.Fatalf("registration not saved: %v %v", l.Registrations, p[l.ID].RegValidTo)
					}
					return
				}
			}
			t.Fatal("Pune plant missing")
		}})
}

func TestBulkContracts(t *testing.T) {
	runBulkFixture(t, bulkFixture{kind: "contracts", admin: bulkContractorAdmin, add: 1,
		rows: func(t *testing.T, e *testEnv, c *client) []map[string]string {
			_, name := bulkFirstLocation(t, c)
			return []map[string]string{{"Location Code": name, "Work Order": "SYN-BULK-WO-1", "Principal Employer Name": "Synthetic Principal Ltd",
				"Principal Employer Address": "Synthetic address 1", "Start Date": "2026-04-01", "End Date": "2027-03-31", "Headcount Cap": "25", "CLRA Licence": "SYN-CLRA-77"}}
		},
		bad: func(t *testing.T, e *testEnv, c *client) []map[string]string {
			_, name := bulkFirstLocation(t, c)
			return []map[string]string{{"Location Code": name, "Work Order": "SYN-BULK-WO-2", "Principal Employer Name": "X", "Principal Employer Address": "Y",
				"Start Date": "2027-04-01", "End Date": "2026-03-31", "Headcount Cap": "many"}}
		},
		afterSave: func(t *testing.T, e *testEnv, c *client) {
			cs, _ := e.srv.repo.ListContracts(c.org)
			for _, x := range cs {
				if x.WorkOrder == "SYN-BULK-WO-1" {
					l, _ := e.srv.repo.Location(c.org, x.LocationID)
					if !strings.HasPrefix(l.PrincipalEmployer, "Synthetic Principal Ltd") {
						t.Fatalf("site not synced: %q", l.PrincipalEmployer)
					}
					return
				}
			}
			t.Fatal("contract not saved")
		}})
}

func TestBulkClients(t *testing.T) {
	runBulkFixture(t, bulkFixture{kind: "clients", admin: bulkConsultantAdmin, add: 1,
		rows: func(t *testing.T, e *testEnv, c *client) []map[string]string {
			return []map[string]string{{"Client Code": "SYNBULK1", "Client Name": "Synthetic Bulk Client Pvt Ltd", "Legal Form": "private_limited", "State": "Maharashtra",
				"Services": "registers;returns", "Engagement Start": "2026-04-01", "Contact Name": "Synthetic Contact", "Contact Email": "contact@client.example"}}
		},
		bad: func(t *testing.T, e *testEnv, c *client) []map[string]string {
			return []map[string]string{{"Client Code": "SYNBULK2", "Client Name": "Synthetic Two", "Services": "astrology", "Engagement Start": "2026-04-01"}}
		},
		afterSave: func(t *testing.T, e *testEnv, c *client) {
			if r := c.do("GET", "/clients", nil); !strings.Contains(string(r.Body), "Synthetic Bulk Client Pvt Ltd") {
				t.Fatalf("client not listed: %s", r.Body)
			}
		}})
}

func TestBulkEmployeeChanges(t *testing.T) {
	var parent string
	runBulkFixture(t, bulkFixture{kind: "employee_changes", admin: bulkCompanyAdmin, add: 1, upd: 3,
		rows: func(t *testing.T, e *testEnv, c *client) []map[string]string {
			ds := bulkLatestDataset(t, e, c.org)
			parent = ds.ID
			emps := ds.Employees
			names := map[string]string{}
			locs, _ := e.srv.repo.ListLocations(c.org)
			for _, l := range locs {
				names[l.ID] = l.Name
			}
			other := ""
			for _, l := range locs {
				if l.ID != emps[1].LocationID {
					other = l.Name
				}
			}
			return []map[string]string{
				{"Employee Code": emps[0].Code, "Change": "exit", "Effective Date": "2026-09-30", "Exit Reason": "Resigned (synthetic)"},
				{"Employee Code": emps[1].Code, "Change": "transfer", "Effective Date": "2026-09-01", "Location Code": other},
				{"Employee Code": emps[2].Code, "Change": "rate", "Effective Date": "2026-09-01", "Pay Scale": "Synthetic level 4"},
				{"Employee Code": "SYNBULK01", "Change": "join", "Effective Date": "2026-09-15", "Name": "Synthetic Joiner", "Location Code": names[emps[0].LocationID], "Gender": "F", "Skill Category": "skilled"},
			}
		},
		bad: func(t *testing.T, e *testEnv, c *client) []map[string]string {
			return []map[string]string{{"Employee Code": "NOSUCH", "Change": "exit", "Effective Date": "2026-09-30"},
				{"Employee Code": "SYNBULK02", "Change": "join", "Effective Date": "2026-09-30", "Name": "X", "Location Code": "Pune plant", "Gender": "Q"},
				{"Employee Code": "SYNBULK03", "Change": "promote", "Effective Date": "2026-09-30"}}
		},
		afterSave: func(t *testing.T, e *testEnv, c *client) {
			ds := bulkLatestDataset(t, e, c.org)
			if ds.ParentID != parent || len(ds.Employees) == 0 {
				t.Fatalf("no new version: %s parent %s", ds.ID, ds.ParentID)
			}
			old, _ := e.srv.repo.Dataset(c.org, parent)
			if old.Employees[0].DOL == "2026-09-30" {
				t.Fatal("the parent dataset was changed")
			}
			found := false
			for _, x := range ds.Employees {
				if x.Code == "SYNBULK01" && x.DOJ == "2026-09-15" && x.Gender == "F" {
					found = true
				}
			}
			if !found || ds.Employees[0].DOL != "2026-09-30" || ds.Employees[2].PayScale != "Synthetic level 4" {
				t.Fatalf("changes not applied")
			}
		}})
}

func TestBulkClassification(t *testing.T) {
	runBulkFixture(t, bulkFixture{kind: "classification", admin: bulkCompanyAdmin, add: 2,
		rows: func(t *testing.T, e *testEnv, c *client) []map[string]string {
			return []map[string]string{
				{"Component Key": "special", "Class": "excluded", "Clause": "c", "Note": "Synthetic: reimbursement policy 2026"},
				{"Component Key": "canteen", "Note": "Synthetic: canteen recovery", "Head Type": "Deduction", "PF Includible": "Exclude"},
			}
		},
		bad: func(t *testing.T, e *testEnv, c *client) []map[string]string {
			return []map[string]string{{"Component Key": "basic", "Class": "not_wages", "Note": "x"}, {"Component Key": "hra", "Class": "wages"}}
		},
		afterSave: func(t *testing.T, e *testEnv, c *client) {
			cm := e.srv.componentMaster(c.org)
			if cm["canteen"].PFIncludible != "Exclude" {
				t.Fatalf("component master not saved: %+v", cm["canteen"])
			}
		}})
}

func TestBulkSynonyms(t *testing.T) {
	runBulkFixture(t, bulkFixture{kind: "synonyms", admin: bulkCompanyAdmin, add: 2,
		rows: func(t *testing.T, e *testEnv, c *client) []map[string]string {
			return []map[string]string{{"Header Label": "Desig Title", "Field": "designation"}, {"Header Label": "Emp Dept Name", "Field": "department"}}
		},
		bad: func(t *testing.T, e *testEnv, c *client) []map[string]string {
			return []map[string]string{{"Header Label": "Mystery", "Field": "no_such_field"}}
		}})
}

func TestBulkTasks(t *testing.T) {
	runBulkFixture(t, bulkFixture{kind: "tasks", admin: bulkCompanyAdmin, add: 2,
		rows: func(t *testing.T, e *testEnv, c *client) []map[string]string {
			return []map[string]string{
				{"Title": "Synthetic: collect muster roll", "Severity": "high", "Location Code": "Pune plant", "Period": "2026-09", "Checklist": "Collect;Scan"},
				{"Title": "Synthetic: renew licence", "Severity": "low", "Owner Email": "auditor.demo@records.example"},
			}
		},
		bad: func(t *testing.T, e *testEnv, c *client) []map[string]string {
			return []map[string]string{{"Title": "Synthetic: bad", "Severity": "urgent"}, {"Title": "Synthetic: bad owner", "Owner Email": "nobody@records.example"}}
		}})
}

func TestBulkScopeOverrides(t *testing.T) {
	runBulkFixture(t, bulkFixture{kind: "scope_overrides", admin: bulkCompanyAdmin, add: 1,
		rows: func(t *testing.T, e *testEnv, c *client) []map[string]string {
			r := c.do("POST", "/scope/versions", map[string]any{"period": "2025-10"})
			if r.Status != http.StatusCreated {
				t.Fatalf("scope: %d %s", r.Status, r.Body)
			}
			it := r.json(t)["items"].([]any)[0].(map[string]any)["item"].(map[string]any)
			return []map[string]string{{"Location Code": it["location_name"].(string), "Obligation Key": it["obligation_key"].(string), "Action": "hold",
				"Reason": "under_dispute", "Notes": "Synthetic: inspection reply pending"}}
		},
		bad: func(t *testing.T, e *testEnv, c *client) []map[string]string {
			return []map[string]string{{"Location Code": "Pune plant", "Obligation Key": "no-such-obligation", "Action": "hold", "Reason": "other", "Notes": "x"}}
		},
		afterSave: func(t *testing.T, e *testEnv, c *client) {
			if len(e.srv.hActiveOverrides(c.org)) != 1 {
				t.Fatal("override not saved")
			}
		}})
}

func TestBulkReturnFilings(t *testing.T) {
	var id string
	runBulkFixture(t, bulkFixture{kind: "return_filings", admin: bulkCompanyAdmin, add: 1,
		rows: func(t *testing.T, e *testEnv, c *client) []map[string]string {
			id = returnItem(t, c, "2026-08", "2026-09", "Pune plant", "EPF", "2026-08")
			// the prefilled template lists the open return
			r := c.do("GET", "/bulk/return_filings/template.xlsx?prefill=1", nil)
			if book, err := readXLSX(r.Body); err != nil || !strings.Contains(fmt.Sprint(book.Sheets["Filings"]), id) {
				t.Fatalf("prefill: %v", err)
			}
			return []map[string]string{{"Return ID": id, "Filing Date": "2026-09-14", "Acknowledgement Number": "SYN-ACK-1", "Mark Filed": "N"}}
		},
		bad: func(t *testing.T, e *testEnv, c *client) []map[string]string {
			other := returnItem(t, c, "2026-08", "2026-09", "Pune plant", "EPF", "2026-09")
			return []map[string]string{{"Return ID": other, "Filing Date": "2030-01-01", "Acknowledgement Number": "SYN-ACK-2"},
				{"Return ID": other, "Filing Date": "2026-09-14", "Acknowledgement Number": "SYN-ACK-2", "Mark Filed": "Y"}}
		},
		afterSave: func(t *testing.T, e *testEnv, c *client) {
			f, ok := e.srv.rwFiling(c.org, id)
			if !ok || f.Reference != "SYN-ACK-1" || f.FilingDate != "2026-09-14" || f.State != "draft" {
				t.Fatalf("filing not saved: %+v", f)
			}
		}})
}

func TestBulkInfoAnswers(t *testing.T) {
	var rid string
	runBulkFixture(t, bulkFixture{kind: "info_answers", admin: bulkCompanyAdmin, upd: 1,
		rows: func(t *testing.T, e *testEnv, c *client) []map[string]string {
			me := c.do("GET", "/me", nil).json(t)["user"].(map[string]any)["id"].(string)
			ds := bulkLatestDataset(t, e, c.org)
			emp := ds.Employees[0]
			rid = newID("irq_")
			if err := e.srv.repo.PutInfoRequest(InfoRequest{ID: rid, OrgID: c.org, DatasetID: ds.ID, Title: "Synthetic request", AssigneeID: me, Fields: []string{"emp.blood_group"},
				Items:  []InfoRequestItem{{Field: "emp.blood_group", Label: "Blood group", Kind: "text", EmployeeCode: emp.Code, LocationID: emp.LocationID}},
				Status: "open", CreatedBy: me, CreatedAt: e.srv.now(), History: []ApprovalEvent{}}); err != nil {
				t.Fatal(err)
			}
			return []map[string]string{{"Request ID": rid, "Employee Code": emp.Code, "Field": "emp.blood_group", "Value": "B+", "Submit": "Y"}}
		},
		bad: func(t *testing.T, e *testEnv, c *client) []map[string]string {
			return []map[string]string{{"Request ID": "irq_000000000000000000000000", "Employee Code": "X", "Field": "emp.blood_group", "Value": "O+"}}
		},
		afterSave: func(t *testing.T, e *testEnv, c *client) {
			list, _ := e.srv.repo.ListInfoRequests(c.org)
			for _, x := range list {
				if x.ID == rid && x.Status == "answered" && x.Items[0].Value == "B+" {
					return
				}
			}
			t.Fatal("answer not saved")
		}})
}

// ---------- framework ----------

func TestBulkKindsListFollowsCapabilities(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(bulkCompanyAdmin, DemoPassword)
	aud := e.login("auditor.demo@records.example", DemoPassword)
	ids := func(c *client) map[string]bool {
		out := map[string]bool{}
		for _, x := range c.do("GET", "/bulk/kinds", nil).json(t)["items"].([]any) {
			m := x.(map[string]any)
			out[m["id"].(string)] = m["can_commit"].(bool)
		}
		return out
	}
	a := ids(admin)
	if !a["members"] || !a["employee_changes"] || !a["registrations"] {
		t.Fatalf("admin kinds %v", a)
	}
	if _, ok := a["clients"]; ok {
		t.Fatal("a company sees the consultant client import")
	}
	for k, can := range ids(aud) {
		if can {
			t.Fatalf("auditor may commit %s", k)
		}
	}
	if r := e.client().do("GET", "/intake/formats", nil); r.Status != 200 || !strings.Contains(string(r.Body), ".xlsb") {
		t.Fatalf("formats: %d %s", r.Status, r.Body)
	}
}

func TestBulkRefusesFormulasMacrosAndOversize(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(bulkCompanyAdmin, DemoPassword)
	head := bulkTemplate(t, admin, "synonyms")
	// a formula cell is a row error
	book := bulkBook(t, "Synonyms", head, []map[string]string{{"Header Label": "Desig Title", "Field": "designation"}})
	book = bulkPatchXLSX(t, book, regexp.MustCompile(`<c r="B2" t="inlineStr"[^>]*><is><t[^>]*>designation</t></is></c>`), `<c r="B2" t="str"><f>CONCAT("desig","nation")</f><v>designation</v></c>`)
	job := admin.bulkRun("synonyms", book)
	if job["status"] != "invalid" || !strings.Contains(fmt.Sprint(job["results"]), "formulas are not accepted") {
		t.Fatalf("formula: %v", job)
	}
	// a macro-enabled package is refused as a file
	mac := hZipBytes(t, map[string]string{"[Content_Types].xml": `<Types><Default Extension="bin" ContentType="application/vnd.ms-office.vbaProject"/></Types>`, "xl/vbaProject.bin": "x"})
	job = admin.bulkRun("synonyms", mac)
	if job["status"] != "invalid" || len(job["file_errors"].([]any)) == 0 {
		t.Fatalf("macro: %v", job)
	}
	// more rows than the kind allows
	var rows []map[string]string
	for i := 0; i < 201; i++ {
		rows = append(rows, map[string]string{"Component Key": "hra", "Note": "x"})
	}
	job = admin.bulkRun("classification", bulkBook(t, "Components", bulkTemplate(t, admin, "classification"), rows))
	if job["status"] != "invalid" || !strings.Contains(fmt.Sprint(job["file_errors"]), "more than 200") {
		t.Fatalf("row cap: %v", job)
	}
	// a missing required column
	job = admin.bulkRun("synonyms", bulkBook(t, "Synonyms", []string{"Header Label"}, []map[string]string{{"Header Label": "X"}}))
	if !strings.Contains(fmt.Sprint(job["file_errors"]), "missing required column: Field") {
		t.Fatalf("missing column: %v", job)
	}
	// duplicate keys in one file
	job = admin.bulkRun("synonyms", bulkBook(t, "Synonyms", head, []map[string]string{{"Header Label": "Dup Lbl", "Field": "designation"}, {"Header Label": "dup lbl", "Field": "department"}}))
	if job["status"] != "invalid" || !strings.Contains(fmt.Sprint(job["results"]), "also on row 2") {
		t.Fatalf("duplicate: %v", job)
	}
}

func TestBulkBatchRollsBackEveryRow(t *testing.T) {
	e := newEnv(t)
	fs := e.srv.repo.(*FileStore)
	boom := errors.New("synthetic failure")
	err := fs.Batch(func(tx Repository) error {
		if err := tx.PutSynonym(Synonym{ID: "syn_rollback", OrgID: "org_x", Label: "rollback label", Target: "designation", Sharing: "private"}); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("batch error %v", err)
	}
	if list, _ := fs.ListSynonyms("org_x"); len(list) != 0 {
		t.Fatalf("rolled-back row kept: %v", list)
	}
	// a successful batch is visible and survives a reopen
	if err := fs.Batch(func(tx Repository) error {
		return tx.PutSynonym(Synonym{ID: "syn_kept", OrgID: "org_x", Label: "kept label", Target: "designation", Sharing: "private"})
	}); err != nil {
		t.Fatal(err)
	}
	re, err := OpenFileStore(e.dir, e.clock.Now)
	if err != nil {
		t.Fatal(err)
	}
	if list, _ := re.ListSynonyms("org_x"); len(list) != 1 {
		t.Fatalf("batch not persisted: %v", list)
	}
}

// A 10,000-row employee master change file is checked and saved within the
// budgets scaled from ENGINEERING_STANDARDS.md (upload and parse of 1,000
// employees ≤ 4 s): the 1,000-row file ≤ 4 s, the 10,000-row file ≤ 40 s.
func TestBulkEmployeeChanges10k(t *testing.T) {
	if testing.Short() {
		t.Skip("load test")
	}
	e := newEnv(t)
	admin := e.client().mustRegister("bulk-10k@records.example")
	loc := admin.do("POST", "/locations", map[string]any{"name": "Synthetic 10k site", "state": "Karnataka", "city": "Bengaluru", "establishment_types": []string{"shop"}})
	if loc.Status != http.StatusCreated {
		t.Fatalf("location: %d %s", loc.Status, loc.Body)
	}
	locID := loc.json(t)["id"].(string)
	loc2 := admin.do("POST", "/locations", map[string]any{"name": "Synthetic 10k site two", "state": "Karnataka", "city": "Mysuru", "establishment_types": []string{"shop"}})
	if loc2.Status != http.StatusCreated {
		t.Fatalf("location: %d %s", loc2.Status, loc2.Body)
	}
	ds := workforce.Dataset{ID: newID("ds_"), OrgID: admin.org, Name: "Synthetic 10k", Origin: "upload", Periods: []string{"2026-09"}, CreatedAt: e.srv.now()}
	for i := 0; i < 10000; i++ {
		ds.Employees = append(ds.Employees, workforce.Employee{Code: fmt.Sprintf("SYN%05d", i), Name: fmt.Sprintf("Synthetic Worker %d", i), LocationID: locID, DOJ: "2024-04-01", Gender: "M"})
	}
	if err := e.srv.repo.PutDataset(ds); err != nil {
		t.Fatal(err)
	}
	head := bulkTemplate(t, admin, "employee_changes")
	build := func(n int, v string) []byte {
		rows := make([]map[string]string, 0, n)
		for i := 0; i < n; i++ {
			code := fmt.Sprintf("SYN%05d", i)
			switch i % 3 {
			case 0:
				rows = append(rows, map[string]string{"Employee Code": code, "Change": "rate", "Effective Date": "2026-09-01", "Pay Scale": "Synthetic level " + v})
			case 1:
				if v == "1" {
					rows = append(rows, map[string]string{"Employee Code": code, "Change": "transfer", "Effective Date": "2026-09-01", "Location Code": "Synthetic 10k site two"})
				} else {
					rows = append(rows, map[string]string{"Employee Code": code, "Change": "update", "Effective Date": "2026-09-01", "Designation": "Synthetic grade " + v})
				}
			default:
				rows = append(rows, map[string]string{"Employee Code": code, "Change": "exit", "Effective Date": "2026-09-2" + v, "Exit Reason": "Synthetic"})
			}
		}
		return bulkBook(t, "Changes", head, rows)
	}
	for _, tc := range []struct {
		n      int
		v      string
		budget time.Duration
	}{{1000, "1", 4 * time.Second}, {10000, "2", 40 * time.Second}} {
		file := build(tc.n, tc.v)
		start := time.Now()
		job := admin.bulkRun("employee_changes", file)
		checked := time.Since(start)
		if job["status"] != "ready" || bulkCount(job, "update") != tc.n {
			t.Fatalf("%d rows: %v", tc.n, job["counts"])
		}
		start = time.Now()
		done := admin.bulkCommit("employee_changes", job["id"].(string))
		saved := time.Since(start)
		if done["status"] != "done" {
			t.Fatalf("%d rows commit: %v", tc.n, done)
		}
		t.Logf("%d rows: validated in %s, committed in %s", tc.n, checked.Round(time.Millisecond), saved.Round(time.Millisecond))
		if checked+saved > tc.budget {
			t.Fatalf("%d rows took %s (budget %s)", tc.n, checked+saved, tc.budget)
		}
		// the re-upload is all unchanged
		if re := admin.bulkRun("employee_changes", file); bulkCount(re, "unchanged") != tc.n {
			t.Fatalf("%d rows re-upload: %v", tc.n, re["counts"])
		}
	}
}

// The uploads.max_rows setting also bounds every bulk import: the lower of
// the import's own cap and the setting applies.
func TestBulkRowCapFollowsTheSetting(t *testing.T) {
	e := newGovEnv(t)
	ocrApprove(t, e, "uploads.max_rows", 1000)
	t.Cleanup(func() {
		setXLSXLimits(xlsxLimitSet{Rows: xlsxDefaultRows, Cols: xlsxDefaultCols, Cells: xlsxDefaultCells})
	})
	c := e.client().mustRegister("bulk-cap@records.example")
	for _, x := range c.do("GET", "/bulk/kinds", nil).json(t)["items"].([]any) {
		k := x.(map[string]any)
		if k["id"] == "synonyms" && k["max_rows"].(float64) != 1000 {
			t.Fatalf("synonyms cap %v, want 1000 (own cap 5,000)", k["max_rows"])
		}
		if k["id"] == "classification" && k["max_rows"].(float64) != 200 {
			t.Fatalf("classification keeps its lower own cap: %v", k["max_rows"])
		}
	}
	head := bulkTemplate(t, c, "synonyms")
	rows := make([]map[string]string, 1001)
	for i := range rows {
		rows[i] = map[string]string{"Header Label": fmt.Sprintf("Synthetic head %d", i), "Field": "designation"}
	}
	job := c.bulkRun("synonyms", bulkBook(t, "Synonyms", head, rows))
	if job["status"] != "invalid" || !strings.Contains(fmt.Sprint(job["file_errors"]), "1000") {
		t.Fatalf("1,001 rows accepted under a 1,000-row cap: %v %v", job["status"], job["file_errors"])
	}
	if ok := c.bulkRun("synonyms", bulkBook(t, "Synonyms", head, rows[:1000])); ok["status"] == "invalid" && strings.Contains(fmt.Sprint(ok["file_errors"]), "more than") {
		t.Fatalf("1,000 rows refused: %v", ok["file_errors"])
	}
}
