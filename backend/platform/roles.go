package platform

import (
	"net/http"
	"sort"
	"strings"
)

// Roles and capabilities (docs/project/CONTRACTS_ROLES.md). Role ids and
// labels follow docs/design/Records_UI_UX/MENU_CONFIG.json. The capability
// table is enforced by the router (route.cap) and by the handlers that
// scope data to a location_user's locations; hiding a menu item in the UI
// is never the control.

// readCaps is what every phase-1 role may read. The run-wizard read
// capabilities (fact, collection, job, applicability) are included because
// MENU_CONFIG requires them for the run screens.
var readCaps = []string{
	"workspace.read", "run.read", "source.read", "mapping.read", "fact.read", "collection.read",
	"validation.read", "applicability.read", "job.read", "output.read", "repository.read",
	"inspection.read", "return.read", "obligation.read", "location.read", "organization.read",
	"approval.read", "billing.read",
}

// prepareCaps are the work capabilities of users and preparers.
var prepareCaps = []string{"source.write", "validation.run", "output.create", "return.write"}

// adminCaps are held only by administrators.
var adminCaps = []string{"location.manage", "organization.manage", "access.manage", "billing.manage", "dataset.delete"}

type roleDef struct {
	ID        string   `json:"id"`
	Label     string   `json:"label"`
	Workspace string   `json:"workspace"` // MENU_CONFIG menu id
	OrgKinds  []string `json:"org_kinds"` // org kinds it can be assigned in
	Admin     bool     `json:"admin"`
	Scoped    bool     `json:"location_scoped"` // requires location_ids
	Caps      []string `json:"capabilities"`
}

var (
	allKinds     = []string{"company", "consultant", "contractor", "managed_service"}
	companyKinds = []string{"company", "managed_service"}
)

func caps(groups ...[]string) []string {
	seen := map[string]bool{}
	var out []string
	for _, g := range groups {
		for _, c := range g {
			if !seen[c] {
				seen[c] = true
				out = append(out, c)
			}
		}
	}
	sort.Strings(out)
	return out
}

// roleTable lists the phase-1 assignable roles. Karma, governance and
// administration roles are phase 2 and are not assignable.
var roleTable = func() map[string]roleDef {
	adm := caps(readCaps, prepareCaps, adminCaps)
	work := caps(readCaps, prepareCaps)
	consultant := caps(readCaps, prepareCaps, []string{"client.read"})
	contractor := caps(readCaps, prepareCaps, []string{"contract.read", "assignment.read"})
	defs := []roleDef{
		{ID: "company_admin", Label: "Company administrator", Workspace: "company", OrgKinds: companyKinds, Admin: true, Caps: adm},
		{ID: "group_admin", Label: "Group administrator", Workspace: "company", OrgKinds: companyKinds, Admin: true, Caps: adm},
		{ID: "company_user", Label: "Company user", Workspace: "company", OrgKinds: companyKinds, Caps: work},
		{ID: "location_user", Label: "Location user", Workspace: "company", OrgKinds: companyKinds, Scoped: true, Caps: work},
		{ID: "preparer", Label: "Preparer", Workspace: "company", OrgKinds: companyKinds, Caps: work},
		{ID: "reviewer", Label: "Independent reviewer", Workspace: "review", OrgKinds: allKinds, Caps: caps(readCaps, []string{"approval.decide"})},
		{ID: "client_approver", Label: "Client approver", Workspace: "review", OrgKinds: allKinds, Caps: caps(readCaps, []string{"approval.decide"})},
		{ID: "auditor", Label: "Auditor / read only", Workspace: "audit", OrgKinds: allKinds, Caps: caps(readCaps)},
		{ID: "consultant_admin", Label: "Consultant administrator", Workspace: "consultant", OrgKinds: []string{"consultant"}, Admin: true, Caps: caps(consultant, adminCaps)},
		{ID: "consultant_preparer", Label: "Consultant preparer", Workspace: "consultant", OrgKinds: []string{"consultant"}, Caps: consultant},
		{ID: "contractor_admin", Label: "Contractor administrator", Workspace: "contractor", OrgKinds: []string{"contractor"}, Admin: true, Caps: caps(contractor, adminCaps)},
		{ID: "contractor_preparer", Label: "Contractor preparer", Workspace: "contractor", OrgKinds: []string{"contractor"}, Caps: contractor},
		// phase 2 A (R04.05): the client's principal employer at its own sites;
		// masked worker lists and audience copies only (audience_copy.go).
		{ID: "principal_employer", Label: "Principal employer (client site)", Workspace: "principal_employer", OrgKinds: []string{"contractor"}, Scoped: true,
			Caps: []string{"workspace.read", "contract.read", "audience.read", "output.audience"}},
	}
	m := map[string]roleDef{}
	for _, d := range defs {
		m[d.ID] = d
	}
	return m
}()

// roleOrder is the display order of /roles.
var roleOrder = []string{"company_admin", "group_admin", "company_user", "location_user", "preparer",
	"consultant_admin", "consultant_preparer", "contractor_admin", "contractor_preparer", "principal_employer",
	"reviewer", "client_approver", "auditor"}

// defaultAdminRole is the role of an account's registering user, and of
// users stored before roles existed (migration default).
func defaultAdminRole(orgKind string) string {
	switch orgKind {
	case "consultant":
		return "consultant_admin"
	case "contractor":
		return "contractor_admin"
	}
	return "company_admin"
}

// effectiveRole resolves a stored user's role; an unknown or empty role
// falls back to the org's administrator role only when empty (migration);
// an unknown non-empty role gets no capabilities.
func effectiveRole(u User, orgKind string) (roleDef, bool) {
	id := u.Role
	if id == "" {
		id = defaultAdminRole(orgKind)
	}
	d, ok := roleTable[id]
	return d, ok
}

func (a *authCtx) can(capability string) bool {
	return a != nil && a.caps[capability]
}

// scoped reports whether the caller is limited to some locations.
func (a *authCtx) scoped() bool { return a != nil && len(a.LocationIDs) > 0 }

func (a *authCtx) inScope(locationID string) bool {
	if !a.scoped() {
		return true
	}
	for _, id := range a.LocationIDs {
		if id == locationID {
			return true
		}
	}
	return false
}

func errForbidden(capability string) *apiError {
	return &apiError{Status: http.StatusForbidden, Code: "forbidden", Msg: "your role does not allow this action",
		Extra: map[string]any{"capability": capability}}
}

var errOutOfScope = &apiError{Status: http.StatusForbidden, Code: "out_of_scope", Msg: "this action covers locations outside your access"}

// phase 2: review (workstream B) — exact-version approvals, facts and
// component classification, missing-information requests, advisory,
// secure delivery and column mapping. Added to the phase-1 roles above.
var reviewCaps = struct{ all, work, decide []string }{
	// every role may read these screens (auditors included)
	all: []string{"advisory.read", "delivery.read"},
	// preparing roles: request approval, record classification decisions,
	// map files, prepare and answer requests, share approved artefacts
	work: []string{"approval.request", "fact.write", "mapping.write", "collection.write", "collection.respond",
		"advisory.request", "delivery.send", "delivery.revoke"},
	// reviewers and client approvers decide and may answer requests
	// addressed to them
	decide: []string{"approval.decide", "collection.respond", "advisory.request"},
}

func init() {
	for id, d := range roleTable {
		add := append([]string(nil), reviewCaps.all...)
		switch {
		case d.Admin:
			add = append(add, reviewCaps.work...)
			add = append(add, "approval.decide")
		case contains(d.Caps, "approval.decide"):
			add = append(add, reviewCaps.decide...)
		case contains(d.Caps, "output.create"):
			add = append(add, reviewCaps.work...)
		}
		d.Caps = caps(d.Caps, add)
		roleTable[id] = d
	}
}

// phase 2: administration (workstream E) — CMS, pricing, platform billing,
// operations, audit, privacy and support access. The administration roles
// live only in the kind "platform" org; tenant administrators additionally
// read their own org's audit log, run privacy actions for their own org and
// grant time-bound support access (admin_*.go).
var adminRoleDefs = []roleDef{
	{ID: "cms_editor", Label: "CMS / labels editor", Workspace: "administration", OrgKinds: []string{"platform"},
		Caps: caps([]string{"workspace.read", "content.read", "content.write", "tours.write"})},
	{ID: "pricing_editor", Label: "Pricing / entitlements editor", Workspace: "administration", OrgKinds: []string{"platform"},
		Caps: caps([]string{"workspace.read", "pricing.read", "pricing.write"})},
	{ID: "billing_admin", Label: "Finance / billing administrator", Workspace: "administration", OrgKinds: []string{"platform"},
		Caps: caps([]string{"workspace.read", "billing.read", "billing.manage_platform", "pricing.read"})},
	{ID: "platform_admin", Label: "Platform administrator", Workspace: "administration", OrgKinds: []string{"platform"}, Admin: true,
		Caps: caps([]string{"workspace.read", "organization.read", "access.manage", "audit.read", "operations.read", "operations.manage",
			"content.read", "pricing.read", "tours.write"})},
	{ID: "privacy_admin", Label: "Privacy administrator", Workspace: "administration", OrgKinds: []string{"platform"},
		Caps: caps([]string{"workspace.read", "audit.read", "privacy.manage"})},
	{ID: "support_operator", Label: "Support operator", Workspace: "administration", OrgKinds: []string{"platform"},
		Caps: caps([]string{"workspace.read", "support.access", "operations.read"})},
}

// tenantAdminCaps are added to every tenant administrator role: their own
// org's audit log, privacy export/delete/retention, and support grants.
var tenantAdminCaps = []string{"audit.read", "privacy.manage", "support.grant"}

func init() {
	for id, d := range roleTable {
		if d.Admin && !contains(d.OrgKinds, "platform") {
			d.Caps = caps(d.Caps, tenantAdminCaps)
			roleTable[id] = d
		}
	}
	for _, d := range adminRoleDefs {
		roleTable[d.ID] = d
		roleOrder = append(roleOrder, d.ID)
	}
}

// phase 2: governance (workstream D) — compliance authoring roles in the
// kind "platform" org (docs/project/CONTRACTS_PHASE2.md). Separation of
// duties: an author drafts layouts, rules and configuration and runs the
// sandbox; a checker reviews releases with sandbox evidence; a publisher
// publishes and rolls back. The release handlers also enforce maker ≠
// checker ≠ publisher per release (gov_releases.go).
var govRoleDefs = []roleDef{
	{ID: "compliance_author", Label: "Compliance author", Workspace: "governance", OrgKinds: []string{"platform"},
		Caps: caps([]string{"workspace.read", "applicability.read", "layout.read", "layout.write", "rule.read", "rule.write",
			"sandbox.read", "sandbox.run", "release.read", "configuration.read", "configuration.write"})},
	{ID: "compliance_checker", Label: "Compliance checker", Workspace: "governance", OrgKinds: []string{"platform"},
		Caps: caps([]string{"workspace.read", "applicability.read", "layout.read", "rule.read", "sandbox.read", "sandbox.run",
			"release.read", "release.review", "release.check", "configuration.read"})},
	{ID: "release_publisher", Label: "Release publisher", Workspace: "governance", OrgKinds: []string{"platform"},
		Caps: caps([]string{"workspace.read", "applicability.read", "layout.read", "rule.read", "sandbox.read", "release.read",
			"release.publish", "configuration.read"})},
}

func init() {
	for _, d := range govRoleDefs {
		roleTable[d.ID] = d
		roleOrder = append(roleOrder, d.ID)
	}
}

// phase 2: organisation and portfolios (workstream A) — entities, the
// header work context, consultant clients and handoffs, contractor
// contracts and worker assignments (entities.go, portfolio.go, contracts.go).
// context.set is every user's own header preference (like MySpace history).
var orgPortfolioCaps = map[string][]string{
	"company_admin":       {"tenant.create", "policy.write"},
	"group_admin":         {"tenant.create", "policy.write"},
	"company_user":        {"policy.write"},
	"preparer":            {"policy.write"},
	"consultant_admin":    {"client.read", "client.manage", "client.handoff", "tenant.create", "policy.write"},
	"consultant_preparer": {"client.read", "client.handoff", "policy.write"},
	"contractor_admin":    {"contract.read", "contract.write", "assignment.read", "assignment.write", "tenant.create", "policy.write", "audience.read", "output.audience"},
	"contractor_preparer": {"contract.read", "assignment.read", "assignment.write", "policy.write", "audience.read", "output.audience"},
}

func init() {
	for id, d := range roleTable {
		d.Caps = caps(d.Caps, []string{"context.set"}, orgPortfolioCaps[id])
		roleTable[id] = d
	}
}

// phase 2: managed service (workstream C) — Karma roles in kind "karma" orgs
// and the client side of service requests (service.go). A Karma manager
// triages, assigns and escalates every case of the Karma org; an operator
// works only the cases assigned to them and may open a client workspace
// only under that client's active support access grant (support.access,
// admin_grants.go). Neither is a client approver.
var karmaRoleDefs = []roleDef{
	{ID: "karma_manager", Label: "Karma service manager", Workspace: "karma", OrgKinds: []string{"karma"},
		Caps: caps([]string{"workspace.read", "service.read", "service.manage"})},
	{ID: "karma_operator", Label: "Karma operator", Workspace: "karma", OrgKinds: []string{"karma"},
		Caps: caps([]string{"workspace.read", "service.read", "service.work", "support.access"})},
}

func init() {
	// Every client role that may change anything may also ask Karma for help.
	for id, d := range roleTable {
		if contains(d.OrgKinds, "company") || contains(d.OrgKinds, "consultant") || contains(d.OrgKinds, "contractor") {
			if contains(d.Caps, "source.write") || contains(d.Caps, "approval.decide") || d.Admin {
				d.Caps = caps(d.Caps, []string{"service.request"})
				roleTable[id] = d
			}
		}
	}
	for _, d := range karmaRoleDefs {
		roleTable[d.ID] = d
		roleOrder = append(roleOrder, d.ID)
	}
}

// phase 2: scope, evidence, insights and tasks (workstream H) — scope
// builder/overrides/change requests, records evidence, pack locks,
// compliance score and anomalies, tasks with in-app chasers.
// scope.review decides client scope disputes: Karma roles (workstream C)
// when they exist; never the client roles that raise them.
var scopeCapsH = struct{ all, work, admin, decide, karma []string }{
	all:    []string{"task.read", "insights.read"},
	work:   []string{"scope.request", "evidence.write", "insights.run", "task.write"},
	admin:  []string{"scope.manage", "pack.lock", "insights.configure", "task.manage"},
	decide: []string{"pack.lock", "task.write"},
	karma:  []string{"scope.review", "task.read", "task.write", "insights.read"},
}

func init() {
	for id, d := range roleTable {
		if contains(d.OrgKinds, "platform") {
			if id == "support_operator" { // interim reviewer of scope disputes until workstream C's Karma roles land
				d.Caps = caps(d.Caps, scopeCapsH.karma)
				roleTable[id] = d
			}
			continue
		}
		add := []string{}
		if contains(d.Caps, "workspace.read") {
			add = append(add, scopeCapsH.all...)
		}
		switch {
		case strings.HasPrefix(id, "karma_"):
			add = append(add, scopeCapsH.karma...)
		case d.Admin:
			add = append(add, scopeCapsH.work...)
			add = append(add, scopeCapsH.admin...)
		case contains(d.Caps, "approval.decide") && !contains(d.Caps, "output.create"):
			add = append(add, scopeCapsH.decide...)
		case contains(d.Caps, "output.create"):
			add = append(add, scopeCapsH.work...)
		}
		d.Caps = caps(d.Caps, add)
		roleTable[id] = d
	}
}

// phase 2: compliance alerts and reminders (workstream N) — calendar,
// reminder settings, outbox and the manual run (alerts*.go). Every tenant
// role reads the calendar and sets its own channel preferences and feed
// administrators configure the rules, read the outbox and run reminders.
func init() {
	for id, d := range roleTable {
		if contains(d.OrgKinds, "platform") || strings.HasPrefix(id, "karma_") || !contains(d.Caps, "workspace.read") {
			continue
		}
		add := []string{"alerts.read", "alerts.subscribe"} // subscribe: the member's own channel preferences and calendar feed
		if d.Admin {
			add = append(add, "alerts.configure", "alerts.outbox", "alerts.run")
		}
		d.Caps = caps(d.Caps, add)
		roleTable[id] = d
	}
}

// phase 2: connectors (workstream I) — HRMS / payroll connectors and module
// connectors to sister ComplyMgmt.ai products (connectors*.go). Every tenant
// role reads the integrations catalogue and the module cards and may open a
// subscribed module (module.open mints a signed hand-off); tenant
// administrators configure, test and sync connectors (connector.manage).
// The platform billing and platform administrators record module
// subscriptions (module.entitle, local plan data).
func init() {
	for id, d := range roleTable {
		var add []string
		switch {
		case id == "platform_admin" || id == "billing_admin":
			add = []string{"module.entitle"}
		case contains(d.OrgKinds, "platform") || strings.HasPrefix(id, "karma_") || !contains(d.Caps, "workspace.read"):
			continue
		default:
			add = []string{"connector.read", "module.read", "module.open"}
			if d.Admin {
				add = append(add, "connector.manage")
			}
		}
		d.Caps = caps(d.Caps, add)
		roleTable[id] = d
	}
}

// phase 2: internal alerts (workstream N) — minimum-wage revision watch and
// the quarterly freshness review for the platform and Karma teams
// (alerts_internal.go). The platform administrator changes their settings.
func init() {
	for _, id := range []string{"compliance_author", "karma_manager", "karma_operator", "platform_admin"} {
		d, ok := roleTable[id]
		if !ok {
			continue
		}
		// task.read/task.write: the revision and review tasks these alerts open (H's tasks)
		add := []string{"alerts.internal", "alerts.subscribe", "task.read", "task.write"}
		if id == "platform_admin" {
			add = append(add, "alerts.internal.configure")
		}
		d.Caps = caps(d.Caps, add)
		roleTable[id] = d
	}
}

// phase 2: contractor compliance (workstream Y) — contract RAG status per
// site and month, documents and the payment-release advice
// (ccompliance*.go). The principal employer of a client site reads its own
// sites and accepts or rejects documents; the contractor's team uploads;
// contractor_user is an invited external user (for example a
// sub-contractor's accountant) limited to the contracts it was invited to.
var ccRoleCaps = map[string][]string{
	"principal_employer":  {"cc.read", "cc.review"},
	"contractor_admin":    {"cc.read", "cc.portal", "cc.invite", "cc.configure"},
	"contractor_preparer": {"cc.read", "cc.portal"},
	"contractor_user":     {"cc.read", "cc.portal", "context.set"},
	// a principal employer's own company tenant: contracts its contractors
	// chose to share from their tenants (ccompliance_pe.go)
	"company_admin":   {"cc.pe", "cc.pe.manage"},
	"group_admin":     {"cc.pe", "cc.pe.manage"},
	"company_user":    {"cc.pe"},
	"preparer":        {"cc.pe"},
	"reviewer":        {"cc.pe"},
	"client_approver": {"cc.pe"},
	"auditor":         {"cc.pe"},
}

func init() {
	roleTable["contractor_user"] = roleDef{ID: "contractor_user", Label: "Contractor user (invited)", Workspace: "contractor_portal", OrgKinds: []string{"contractor"}}
	roleOrder = append(roleOrder, "contractor_user")
	for id, add := range ccRoleCaps {
		if d, ok := roleTable[id]; ok {
			d.Caps = caps(d.Caps, add)
			roleTable[id] = d
		}
	}
}

// phase 2: document review (workstream DR) — the reusable Document Review
// service (docreview*.go). docreview.respond lets any signed-in user open
// the MySpace review card of a submission they take part in (the handler
// checks participation); docreview.read sees every submission of the
// organisation; docreview.audit decides on documents escalated to a human;
// docreview.manage issues service accounts and sets the round limits.
// docreview_guest is an external vendor or auditee invited to one
// submission: it sees MySpace and only the submissions it was invited to.
// The MySpace routes need myspace.use (server.go), which every role with
// workspace.read also holds (zzz_myspace_caps.go, after every role is defined).
var drRoleCaps = func() map[string][]string {
	staff := []string{"docreview.respond", "docreview.read"}
	preparer := []string{"docreview.respond", "docreview.read", "docreview.open"} // a Karma operator's prepare grant mirrors these
	admin := []string{"docreview.respond", "docreview.read", "docreview.open", "docreview.audit", "docreview.manage"}
	m := map[string][]string{
		"company_admin": admin, "group_admin": admin, "consultant_admin": admin, "contractor_admin": admin,
		"company_user": staff, "preparer": preparer, "consultant_preparer": preparer, "contractor_preparer": preparer, "location_user": {"docreview.respond"},
		"reviewer": {"docreview.respond", "docreview.read", "docreview.audit"}, "client_approver": {"docreview.respond", "docreview.read", "docreview.audit"},
		"auditor":            {"docreview.respond", "docreview.read"},
		"principal_employer": {"docreview.respond", "docreview.audit"},
		"contractor_user":    {"docreview.respond", "myspace.use"},
		"docreview_guest":    {"docreview.respond", "myspace.use"},
	}
	return m
}()

func init() {
	// Not assignable on the members screen (no org kinds): created only by a
	// submission's invitation.
	roleTable["docreview_guest"] = roleDef{ID: "docreview_guest", Label: "Invited document submitter", Workspace: "docreview_portal"}
	roleOrder = append(roleOrder, "docreview_guest")
	for id, add := range drRoleCaps {
		if d, ok := roleTable[id]; ok {
			d.Caps = caps(d.Caps, add)
			roleTable[id] = d
		}
	}
}
