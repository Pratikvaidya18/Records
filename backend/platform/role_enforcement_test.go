// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/http"
	"strings"
	"testing"
)

// openDownloads turns require_approval_before_download off for the client's
// organisation. Used by tests whose subject is not the approval gate: since
// 11 Dec 2026 the setting defaults on, and the gate has its own tests.
func (c *client) openDownloads() {
	c.e.t.Helper()
	if err := c.e.srv.repo.PutReviewSettings(ReviewSettings{OrgID: c.org, RequireApprovalBeforeDownload: false}); err != nil {
		c.e.t.Fatal(err)
	}
}

func allTicks(ids ...string) map[string]any {
	on := map[string]bool{}
	for _, a := range uamActions {
		on[a.ID] = true
	}
	t := map[string]any{}
	for _, id := range ids {
		t[id] = on
	}
	return t
}

func noTicks(ids ...string) map[string]any {
	off := map[string]bool{}
	for _, a := range uamActions {
		off[a.ID] = false
	}
	t := map[string]any{}
	for _, id := range ids {
		t[id] = off
	}
	return t
}

func mergeTicks(ms ...map[string]any) map[string]any {
	out := map[string]any{}
	for _, m := range ms {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

func capsOf(t *testing.T, r resp) map[string]bool {
	t.Helper()
	if r.Status != 200 {
		t.Fatalf("/me: %d %s", r.Status, r.Body)
	}
	out := map[string]bool{}
	for _, c := range r.json(t)["capabilities"].([]any) {
		out[c.(string)] = true
	}
	return out
}

// Items 1 and 2 (11 Dec 2026): a client approver and an auditor never hold a
// write capability the role table does not give them, however many access
// ticks an administrator sets, and every prepare, run, process, produce and
// upload write answers 403.
func TestReviewRolesStayReadOnlyWithEveryTick(t *testing.T) {
	e := seeded(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	all := []string{}
	for _, r := range uamRows {
		all = append(all, r.ID)
	}
	members := admin.do("GET", "/members", nil).json(t)["items"].([]any)
	for _, roleID := range []string{"auditor", "client_approver"} {
		email := ""
		for _, p := range DemoPersonas {
			if p.Role == roleID {
				email = p.Email
			}
		}
		pw := DemoPassword
		if email == "" { // the demo has no client approver: add one
			email = "approver.enforce@example.test"
			pw = "Synthetic-Pass-0912!x"
			bExpect(t, admin.do("POST", "/members", map[string]any{"name": "Approver Enforce", "email": email, "initial_password": pw, "role": roleID}), 201, "")
			members = admin.do("GET", "/members", nil).json(t)["items"].([]any)
		}
		var uid string
		for _, m := range members {
			if m.(map[string]any)["email"] == email {
				uid = m.(map[string]any)["id"].(string)
			}
		}
		if uid == "" {
			t.Fatalf("%s: member not found", roleID)
		}
		// every tick on, for this person
		bExpect(t, admin.do("PUT", "/members/"+uid+"/grants", map[string]any{"ticks": allTicks(all...)}), 200, "")
		c := e.login(email, pw)
		held := capsOf(t, c.do("GET", "/me", nil))
		for cp := range held {
			if !contains(roleTable[roleID].Caps, cp) && !strings.HasSuffix(cp, ".read") {
				t.Errorf("%s holds write capability %s through the ticks", roleID, cp)
			}
		}
		// the preparer's work routes answer 403
		for _, rq := range []struct{ m, p string }{
			{"POST", "/bundles"}, {"POST", "/runs"}, {"POST", "/datasets"}, {"POST", "/validation/run"},
			{"POST", "/returns"}, {"POST", "/sources"}, {"POST", "/uploads"}, {"POST", "/requests"},
		} {
			if r := c.do(rq.m, rq.p, map[string]any{}); r.Status != http.StatusForbidden && r.Status != http.StatusNotFound && r.Status != http.StatusMethodNotAllowed {
				t.Errorf("%s %s %s: %d %s", roleID, rq.m, rq.p, r.Status, r.Body)
			}
		}
		if r := c.do("POST", "/bundles", map[string]any{"dataset_id": "x", "period_from": "2026-08", "period_to": "2026-08", "act_codes": []string{"se"}}); r.Status != 403 {
			t.Errorf("%s POST /bundles: %d %s", roleID, r.Status, r.Body)
		}
	}
}

// The review roles do not hold any preparer work capability in the role
// table itself (prepare, run, process, produce, upload, map, fix facts, ask
// for approval, raise requests). Their own review work (approval.decide,
// answering requests, tasks, locking a pack) and personal settings
// (context, notifications) are separate capabilities and stay.
func TestReviewRolesHoldNoPreparerWorkCapability(t *testing.T) {
	work := append(append([]string{}, prepareCaps...), "approval.request", "fact.write", "mapping.write", "collection.write", "source.write", "validation.run", "output.create", "return.write")
	for _, roleID := range []string{"auditor", "client_approver"} {
		for _, c := range work {
			if contains(roleTable[roleID].Caps, c) {
				t.Errorf("%s holds the preparer work capability %s", roleID, c)
			}
		}
		for _, c := range roleTable[roleID].Caps {
			if strings.HasSuffix(c, ".read") || roleID == "client_approver" {
				continue
			}
			if !contains([]string{"context.set", "notifications.ack"}, c) {
				t.Errorf("auditor holds a non-read capability %s", c)
			}
		}
	}
}

// Item 5 (11 Dec 2026): the Karma operator's rights inside a client are the
// operator role's DEFAULT access-matrix ticks (seeded data, uam_role_defaults
// .v1.json), editable per role and per person. The server checks
// permissions, never a role name.
func TestOperatorSupportAccessIsConfigurableData(t *testing.T) {
	e := seeded(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	karma := svcKarmaOrgID(t, e)
	op := e.login(svcKarmaEmail("karma_operator"), DemoPassword)
	const vhPw = "synthetic-vertical-head-pw"
	ph, err := hashPassword(vhPw)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.srv.repo.PutUser(User{ID: newID("usr_"), OrgID: karma, Name: "Karma Head (synthetic)", Email: "karma.head.enforce@example.test", PasswordHash: ph, CreatedAt: e.srv.now(), Role: "karma_vertical_head"}); err != nil {
		t.Fatal(err)
	}
	head := e.login("karma.head.enforce@example.test", vhPw)
	opID := op.do("GET", "/me", nil).json(t)["user"].(map[string]any)["id"].(string)
	bExpect(t, admin.do("POST", "/support/grants", map[string]any{"grantee_org_id": karma, "scope": "prepare", "hours": 4, "reason": "operator rights test"}), 201, "")
	inClient := func() map[string]bool {
		t.Helper()
		return capsOf(t, op.inClient(admin.org, "GET", "/me", nil))
	}
	want := func(held map[string]bool, label string, yes []string, no []string) {
		t.Helper()
		for _, c := range yes {
			if !held[c] {
				t.Errorf("%s: missing %s", label, c)
			}
		}
		for _, c := range no {
			if held[c] {
				t.Errorf("%s: must not hold %s", label, c)
			}
		}
	}
	approveEtc := []string{"approval.decide", "access.manage", "organization.manage", "location.manage", "source.write", "return.write", "mapping.write", "fact.write", "layout.write", "billing.manage"}

	// 1. the seeded default: view, re-run and chase; nothing that approves, publishes or edits
	def := inClient()
	want(def, "seeded default", []string{"run.read", "output.read", "return.read", "advisory.read", "task.read", "validation.run", "output.create", "collection.write"}, approveEtc)

	// the matrix screens show the seeded ticks as the person's pre-filled ticks
	pre := bExpect(t, head.do("GET", "/members/"+opID+"/grants", nil), 200, "")["prefed"].(map[string]any)
	for _, row := range []string{"ACT.view", "ACT.rerun", "ACT.chase"} {
		if pre[row] == nil || pre[row].(map[string]any)["view"] != true {
			t.Errorf("prefed ticks lack %s: %v", row, pre[row])
		}
	}
	if pre["ACT.full"] != nil && pre["ACT.full"].(map[string]any)["view"] == true {
		t.Error("the operator default must not tick ACT.full")
	}
	chase := func() int {
		return op.inClient(admin.org, "POST", "/requests", map[string]any{}).Status
	}
	decide := op.inClient(admin.org, "POST", "/approvals/apr_none/decision", map[string]any{"decision": "approve"})
	if decide.Status != 403 {
		t.Errorf("operator approval decision %d %s", decide.Status, decide.Body)
	}
	if st := chase(); st == 403 {
		t.Errorf("operator chase refused under the default ticks")
	}

	// 2. a role-level change: the organisation narrows the operator role to view-only
	bExpect(t, head.do("PUT", "/uam/roles", map[string]any{"id": "karma_operator", "label": "Karma operator", "ticks": allTicks("ACT.view")}), 200, "")
	want(inClient(), "role narrowed to view", []string{"run.read", "output.read", "return.read"}, append([]string{"validation.run", "output.create", "collection.write"}, approveEtc...))
	if st := chase(); st != 403 {
		t.Errorf("operator chase after the role change: %d", st)
	}
	// and widened again: re-run + chase ticked on the role
	bExpect(t, head.do("PUT", "/uam/roles", map[string]any{"id": "karma_operator", "label": "Karma operator", "ticks": allTicks("ACT.view", "ACT.rerun", "ACT.chase")}), 200, "")
	want(inClient(), "role widened", []string{"run.read", "validation.run", "output.create", "collection.write"}, approveEtc)

	// 3. a per-person deny: this operator may view and chase, but not re-run
	bExpect(t, head.do("PUT", "/members/"+opID+"/grants", map[string]any{"ticks": mergeTicks(allTicks("ACT.view", "ACT.chase"), noTicks("ACT.rerun"))}), 200, "")
	want(inClient(), "per-person deny of re-run", []string{"run.read", "collection.write"}, append([]string{"validation.run", "output.create"}, approveEtc...))

	// 4. a per-person deny of viewing as well: nothing but the baseline
	bExpect(t, head.do("PUT", "/members/"+opID+"/grants", map[string]any{"ticks": noTicks("ACT.view", "ACT.rerun", "ACT.chase")}), 200, "")
	want(inClient(), "per-person deny of everything", nil, []string{"output.read", "validation.run", "collection.write"})

	// 5. a per-person grant of the grant's full rights
	bExpect(t, head.do("PUT", "/members/"+opID+"/grants", map[string]any{"ticks": allTicks("ACT.full")}), 200, "")
	want(inClient(), "per-person full", []string{"run.read", "validation.run", "source.write"}, []string{"access.manage", "organization.manage", "billing.manage"})
}

// A read-only grant stays read-only for the operator whatever the ticks say.
func TestOperatorTicksNeverWidenAReadGrant(t *testing.T) {
	e := seeded(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	karma := svcKarmaOrgID(t, e)
	op := e.login(svcKarmaEmail("karma_operator"), DemoPassword)
	bExpect(t, admin.do("POST", "/support/grants", map[string]any{"grantee_org_id": karma, "scope": "read", "hours": 4, "reason": "read only operator"}), 201, "")
	held := capsOf(t, op.inClient(admin.org, "GET", "/me", nil))
	for _, c := range []string{"validation.run", "output.create", "collection.write", "source.write", "approval.decide"} {
		if held[c] {
			t.Errorf("read grant gives the operator %s", c)
		}
	}
	if !held["run.read"] || !held["return.read"] || !held["output.read"] {
		t.Errorf("operator cannot read under a read grant: %v", held)
	}
	if r := op.inClient(admin.org, "POST", "/requests", map[string]any{}); r.Status != 403 {
		t.Errorf("write under a read grant: %d %s", r.Status, r.Body)
	}
}

// The seed lists only real matrix rows, and nothing in the server checks a
// role name for support access: every holder of support.access other than the
// operator holds support.unrestricted (the tick ACT.full) in the role table.
func TestSupportAccessSeedAndTable(t *testing.T) {
	for role, d := range seededUAMDefaults.Roles {
		for _, row := range d.Rows {
			found := false
			for _, r := range uamRows {
				found = found || r.ID == row
			}
			if !found {
				t.Errorf("seed role %s names unknown row %s", role, row)
			}
		}
	}
	if len(seededRoleTicks("karma_operator")) != 3 || seededRoleTicks("preparer") != nil {
		t.Errorf("seeded ticks %v", seededRoleTicks("karma_operator"))
	}
	for id, d := range roleTable {
		if contains(d.Caps, "support.access") && id != "karma_operator" && !contains(d.Caps, "support.unrestricted") {
			t.Errorf("%s holds support.access without support.unrestricted: it would lose full grant rights", id)
		}
	}
}

// Item 3 (decided 11 Dec 2026): a generated return cannot be downloaded
// until it is approved; the setting require_approval_before_download is on by
// default and can be switched off per organisation.
func TestReturnDownloadGatedOnApprovalByDefault(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	rev := e.login(personaEmail("reviewer"), DemoPassword)
	pune := returnItem(t, admin, "2026-08", "2026-09", "Pune plant", "EPF", "2026-08")
	g := bExpect(t, admin.do("POST", "/returns/"+pune+"/generate", map[string]any{}), 200, "")
	name := g["files"].([]any)[0].(map[string]any)["name"].(string)
	url := "/returns/" + pune + "/files/" + name
	// default on: refused with a clear message
	r := admin.do("GET", url, nil)
	if r.Status != 409 || !strings.Contains(string(r.Body), "awaiting approval") || !strings.Contains(string(r.Body), "approval_required") {
		t.Fatalf("unapproved return download %d %s", r.Status, r.Body)
	}
	// approved: allowed
	ap := bExpect(t, admin.do("POST", "/approvals", map[string]any{"subject_type": "return_generation", "subject_id": pune}), 201, "")
	bExpect(t, rev.do("POST", "/approvals/"+ap["id"].(string)+"/decision", map[string]any{"decision": "approve", "note": "ok"}), 200, "")
	if r := admin.do("GET", url, nil); r.Status != 200 {
		t.Fatalf("approved return download %d %s", r.Status, r.Body)
	}
}

func TestReturnDownloadOpenWhenSettingOff(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	pune := returnItem(t, admin, "2026-08", "2026-09", "Pune plant", "EPF", "2026-08")
	g := bExpect(t, admin.do("POST", "/returns/"+pune+"/generate", map[string]any{}), 200, "")
	name := g["files"].([]any)[0].(map[string]any)["name"].(string)
	bExpect(t, admin.do("PUT", "/review/settings", map[string]any{"require_approval_before_download": false}), 200, "")
	if r := admin.do("GET", "/returns/"+pune+"/files/"+name, nil); r.Status != 200 {
		t.Fatalf("download with the setting off %d %s", r.Status, r.Body)
	}
}

// The bundle's per-item PDF and output files are gated like the ZIP.
func TestBundleItemPDFGatedOnApprovalByDefault(t *testing.T) {
	k := newReviewKit(t)
	bid := k.bundle(k.prep)
	if r := k.prep.do("GET", "/bundles/"+bid+"/items/1.pdf", nil); r.Status != 409 || !strings.Contains(string(r.Body), "awaiting approval") {
		t.Fatalf("unapproved item pdf %d %s", r.Status, r.Body)
	}
	ap := bExpect(t, k.prep.do("POST", "/approvals", map[string]any{"subject_type": "bundle", "subject_id": bid}), 201, "")
	bExpect(t, k.rev.do("POST", "/approvals/"+ap["id"].(string)+"/decision", map[string]any{"decision": "approve", "note": "ok"}), 200, "")
	if r := k.prep.do("GET", "/bundles/"+bid+"/items/1.pdf", nil); r.Status != 200 {
		t.Fatalf("approved item pdf %d %s", r.Status, r.Body)
	}
}
