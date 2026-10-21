// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Settings and decisions registry (workstream K). Every business setting and
// per-organisation preference that used to be a constant is declared here
// with its schema: type, allowed range or values, default, owner
// capability, the scopes it may be set at and whether a change needs a
// second person (maker-checker). Defaults are the former constants, read
// from the same variables where they still exist, so behaviour is unchanged
// until someone changes a value.
//
// Legal data is not a setting. Rates, ceilings, regime dates and the
// continuing-Acts decision live in the governed parameter registry and
// change only through a reviewed rule release (GOV02/GOV04); the registry
// lists them read-only (kind "governed") with their effective value and
// where they are changed. Settings that another screen already versions
// (score weights, reminders, pricing, retention, labels) are listed as kind
// "external" with a link, so there is one place to find every decision.

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"interim-registers/compliance"
)

const (
	settingKindEditable = "editable"
	settingKindGoverned = "governed"
	settingKindExternal = "external"

	settingScopePlatform = "platform"
	settingScopeEnv      = "environment"
	settingScopeOrg      = "org"
)

// settingEnvs are the deployment environments RECORDS_ENV may name.
var settingEnvs = []string{"uat", "prod"}

// settingsEnv is the environment this process runs in: RECORDS_ENV
// (uat | prod). Unset or unknown is "" and no environment layer applies.
func settingsEnv() string {
	v := strings.ToLower(strings.TrimSpace(os.Getenv("RECORDS_ENV")))
	if contains(settingEnvs, v) {
		return v
	}
	return ""
}

type settingDef struct {
	Key         string
	Area        string
	Label       string
	Description string
	Kind        string
	Class       string // business | org_preference | legal
	Type        string // int | bool | text | url | time | int_list | int_map | rule_overrides
	Unit        string
	Min, Max    int64
	MapKeys     []string // int_map: the keys every value must carry
	MaxLen      int      // text
	Options     []string // enum: allowed values
	Default     func() any
	Cap         string   // capability that changes the platform and environment values
	OrgCap      string   // tenant capability that sets the caller's own org value ("" = only the platform sets org values)
	Scopes      []string // where a value may be set
	Sensitive   bool     // a change waits for a second person (settings.approve)
	Decision    string   // D-xxx in docs/project/DECISIONS.md
	ReadBy      string   // where the effective value is read
	Public      bool     // returned to every signed-in user by GET /settings/environment
	Link        string   // governed/external: the route where it is changed
	LinkLabel   string
	Param       string // governed: parameter key in the registry
	SchemaURL   string // external: the API that describes and stores its keys
}

func (d settingDef) hasScope(s string) bool { return contains(d.Scopes, s) }

// settingDecisions are the titles of the decisions settings are tied to.
var settingDecisions = map[string]string{
	"D-012": "PF/ESI inspection pack contents",
	"D-015": "Register format regime follows the owner's Karma Registers Pack guide",
	"D-017": "State S&E, PT and LWF formats continue after the Labour Codes",
	"D-020": "Validation tiers stay as built; recorded departure from BRD R10",
	"D-028": "Upload size: 50 MB default; only Karma raises it for an organisation",
}

const settingsEditCap = "settings.write"

var settingsAllScopes = []string{settingScopePlatform, settingScopeEnv, settingScopeOrg}
var settingsPlatformEnv = []string{settingScopePlatform, settingScopeEnv}

// settingDefs is the registry, in display order.
var settingDefs = []settingDef{
	{Key: "validation.rule_overrides", Area: "Validation and plans", Label: "Rule tier, severity and on/off overrides",
		Description: "Moves a validation rule to another plan tier, changes the severity of its findings or switches it off. Empty means the catalogue as built (Free: integrity, arithmetic, mapping, completeness, consistency, attendance and component mapping; Basic adds PF, ESI, payment, contract labour and returns readiness; Premium adds minimum wages, PT, LWF, leave, overtime, bonus, state rules and risk; Platinum adds Code on Wages restructuring). What a rule checks and the legal data it reads do not change here.",
		Kind:        settingKindEditable, Class: "business", Type: "rule_overrides", Default: func() any { return map[string]compliance.RuleOverride{} },
		Cap: settingsEditCap, Scopes: settingsPlatformEnv, Sensitive: true, Decision: "D-020",
		ReadBy: "platform/store_review.go compFor → compliance.Engine.WithRuleOverrides (every tenant validation, score and advisory run)"},
	{Key: "tasks.sla_days", Area: "Tasks and SLA", Label: "Task due days by severity",
		Description: "Days from creation to the due date of a task, per severity, when no due date is given.",
		Kind:        settingKindEditable, Class: "org_preference", Type: "int_map", Unit: "days", Min: 1, Max: 90, MapKeys: []string{"critical", "high", "medium", "low"},
		Default: func() any { return copyIntMap(hTaskSLA.Days) }, Cap: settingsEditCap, OrgCap: "task.manage", Scopes: settingsAllScopes,
		ReadBy: "platform/tasks.go hCreateTask (due date), GET /tasks/sla"},
	{Key: "tasks.due_soon_days", Area: "Tasks and SLA", Label: "Due-soon chaser lead",
		Description: "How many days before the due date the owner gets the due-soon chaser.",
		Kind:        settingKindEditable, Class: "org_preference", Type: "int", Unit: "days", Min: 0, Max: 14,
		Default: func() any { return hTaskSLA.DueSoonDays }, Cap: settingsEditCap, OrgCap: "task.manage", Scopes: settingsAllScopes,
		ReadBy: "platform/tasks.go hSweepSLA"},
	{Key: "tasks.escalate_after_days", Area: "Tasks and SLA", Label: "Escalate to administrators after",
		Description: "Days overdue after which administrators are chased as well as the owner (level 2).",
		Kind:        settingKindEditable, Class: "org_preference", Type: "int", Unit: "days overdue", Min: 1, Max: 60,
		Default: func() any { return hTaskSLA.EscalateAfter }, Cap: settingsEditCap, OrgCap: "task.manage", Scopes: settingsAllScopes,
		ReadBy: "platform/tasks.go hSweepSLA"},
	{Key: "bundles.max_active_per_org", Area: "Bundles and uploads", Label: "Bundles in progress per organisation",
		Description: "How many bundles (and notices packs) one organisation may have queued or running at once. Shared render workers are protected by this cap; a platform administrator may raise it for one organisation.",
		Kind:        settingKindEditable, Class: "business", Type: "int", Unit: "jobs", Min: 1, Max: 20,
		Default: func() any { return maxActiveBundlesPerOrg }, Cap: settingsEditCap, Scopes: settingsAllScopes,
		ReadBy: "platform/bundles.go createBundle, platform/notices.go pack creation"},
	{Key: "bundles.max_items", Area: "Bundles and uploads", Label: "Items per bundle",
		Description: "The largest number of register items one bundle request may resolve to; larger requests are refused with a request to narrow them.",
		Kind:        settingKindEditable, Class: "business", Type: "int", Unit: "items", Min: 100, Max: 5000,
		Default: func() any { return maxBundleItems }, Cap: settingsEditCap, Scopes: settingsPlatformEnv,
		ReadBy: "platform/bundles.go createBundle"},
	{Key: "uploads.max_bytes", Area: "Uploads", Label: "Payroll upload size",
		Description: "Largest payroll workbook or CSV accepted by data upload, column mapping, bulk imports and the intake check. Columns, rows and cells have their own settings (uploads.max_columns, uploads.max_rows, uploads.max_cells).",
		Kind:        settingKindEditable, Class: "business", Type: "int", Unit: "bytes", Min: 1 << 20, Max: 200 << 20,
		Default: func() any { return maxUploadBytes }, Cap: settingsEditCap, Scopes: settingsAllScopes, Sensitive: true, Public: true, Decision: "D-028",
		ReadBy: "platform/datasets.go handleUploadDataset, platform/mapping_v2.go upload; frontend DatasetUpload pre-check"},
	{Key: "reminders.default_lead_days", Area: "Reminders", Label: "Default reminder lead days",
		Description: "Days before a due date when reminders go out, for organisations that have not saved their own reminder settings.",
		Kind:        settingKindEditable, Class: "business", Type: "int_list", Unit: "days", Min: 0, Max: 90,
		Default: func() any { return append([]int(nil), alertsDefaultSettings("").LeadDays...) }, Cap: settingsEditCap, Scopes: settingsPlatformEnv,
		ReadBy: "platform/alerts.go alertsSettingsFor"},
	{Key: "reminders.default_quiet_start", Area: "Reminders", Label: "Default quiet hours start",
		Description: "Start of the quiet hours (local time) for organisations without their own reminder settings.",
		Kind:        settingKindEditable, Class: "business", Type: "time", Default: func() any { return alertsDefaultSettings("").QuietStart },
		Cap: settingsEditCap, Scopes: settingsPlatformEnv, ReadBy: "platform/alerts.go alertsSettingsFor"},
	{Key: "reminders.default_quiet_end", Area: "Reminders", Label: "Default quiet hours end",
		Description: "End of the quiet hours (local time) for organisations without their own reminder settings.",
		Kind:        settingKindEditable, Class: "business", Type: "time", Default: func() any { return alertsDefaultSettings("").QuietEnd },
		Cap: settingsEditCap, Scopes: settingsPlatformEnv, ReadBy: "platform/alerts.go alertsSettingsFor"},
	{Key: "privacy.retention_max_months", Area: "Privacy and retention", Label: "Longest retention an organisation may choose",
		Description: "Upper bound for an organisation's bundle and dataset retention (months). Statutory retention periods are not checked here; see GAPS R15.02.",
		Kind:        settingKindEditable, Class: "business", Type: "int", Unit: "months", Min: 12, Max: 240,
		Default: func() any { return privacyMaxRetentionMonths }, Cap: settingsEditCap, Scopes: settingsPlatformEnv, Sensitive: true,
		ReadBy: "platform/admin_privacy.go handlePutRetention"},
	{Key: "packs.sync_max_months", Area: "Bundles and uploads", Label: "Packs prepared while you wait: months",
		Description: "Output packs covering up to this many months are prepared at once; longer ones go to the background with a download link (owner duration rule). Until a value is set here, RECORDS_PACK_SYNC_MAX_MONTHS or 3 applies.",
		Kind:        settingKindEditable, Class: "business", Type: "int", Unit: "months", Min: 1, Max: 36,
		Default: func() any { return packDefaultSyncMaxMonths }, Cap: settingsEditCap, Scopes: settingsPlatformEnv,
		ReadBy: "platform/bundle_packs.go packSettings"},
	{Key: "packs.sync_max_items", Area: "Bundles and uploads", Label: "Packs prepared while you wait: registers",
		Description: "Output packs with up to this many registers are prepared at once; larger ones go to the background. Until set, RECORDS_PACK_SYNC_MAX_ITEMS or 150 applies.",
		Kind:        settingKindEditable, Class: "business", Type: "int", Unit: "registers", Min: 1, Max: 2000,
		Default: func() any { return packDefaultSyncMaxItems }, Cap: settingsEditCap, Scopes: settingsPlatformEnv,
		ReadBy: "platform/bundle_packs.go packSettings"},
	{Key: "packs.link_ttl_hours", Area: "Bundles and uploads", Label: "Pack download link lifetime",
		Description: "How long a background pack's download link stays valid. Until set, RECORDS_PACK_LINK_TTL_HOURS or 168 hours applies.",
		Kind:        settingKindEditable, Class: "business", Type: "int", Unit: "hours", Min: 1, Max: 2160,
		Default: func() any { return packDefaultLinkTTLHours }, Cap: settingsEditCap, Scopes: settingsPlatformEnv,
		ReadBy: "platform/bundle_packs.go packSettings"},
	{Key: "notices.proof_cycle_days", Area: "Notices", Label: "Display-notice proof cycle",
		Description: "How long an accepted photograph of a displayed notice proves display before a new one is needed (yearly re-display by default). A change in the notice's content (wage rates, holidays) needs a new photograph whatever this says.",
		Kind:        settingKindEditable, Class: "org_preference", Type: "int", Unit: "days", Min: 30, Max: 730,
		Default: func() any { return 365 }, Cap: settingsEditCap, OrgCap: "organization.manage", Scopes: settingsAllScopes,
		ReadBy: "platform/notice_proof.go noticeProofPolicy (coverage, compliance calendar)"},
	{Key: "notices.proof_reminder_days", Area: "Notices", Label: "Display-notice proof: expiring after",
		Description: "Days before a display proof expires when the notice is shown as expiring and enters the compliance calendar; reminders then follow the reminder settings.",
		Kind:        settingKindEditable, Class: "org_preference", Type: "int", Unit: "days", Min: 0, Max: 180,
		Default: func() any { return 30 }, Cap: settingsEditCap, OrgCap: "organization.manage", Scopes: settingsAllScopes,
		ReadBy: "platform/notice_proof.go noticeProofPolicy (coverage, compliance calendar)"},
	{Key: "mapping.promotion_min_orgs", Area: "Mapping", Label: "Organisations before a learned synonym is proposed",
		Description: "A header choice made by this many organisations is proposed for the shared dictionary (the proposal is still reviewed). Until set, RECORDS_SYNONYM_PROMOTION_MIN_ORGS or 3 applies.",
		Kind:        settingKindEditable, Class: "business", Type: "int", Unit: "organisations", Min: 2, Max: 1000,
		Default: func() any { return learnDefaultMinOrgs }, Cap: settingsEditCap, Scopes: settingsPlatformEnv, Sensitive: true,
		ReadBy: "platform/mapping_learning.go learningSettings"},
	{Key: "mapping.conflict_window_days", Area: "Mapping", Label: "Window that makes two header choices ambiguous",
		Description: "Two different choices for one header within this many days mark it ambiguous. Until set, RECORDS_SYNONYM_CONFLICT_WINDOW_DAYS or 30 applies.",
		Kind:        settingKindEditable, Class: "business", Type: "int", Unit: "days", Min: 0, Max: 365,
		Default: func() any { return learnDefaultWindow }, Cap: settingsEditCap, Scopes: settingsPlatformEnv,
		ReadBy: "platform/mapping_learning.go learningSettings"},
	{Key: "integrations.wages_url", Area: "Integrations", Label: "Wage restructuring site",
		Description: "Where Code on Wages restructuring is done (download the anonymised workbook, restructure there, upload the result back). UAT may point at a test site. A published CMS block wages.url still wins; this replaces RECORDS_WAGES_URL.",
		Kind:        settingKindEditable, Class: "business", Type: "url", MaxLen: 200, Default: func() any { return "https://wages.complymgmt.ai" },
		Cap: settingsEditCap, Scopes: settingsPlatformEnv, Public: true,
		ReadBy: "platform/wages_handoff.go wagesSiteURL; GET /settings/environment"},
	{Key: "display.uat_banner_text", Area: "Environment", Label: "UAT banner text",
		Description: "Text of the banner every signed-in user sees while RECORDS_ENV=uat, above the list of settings that differ from production.",
		Kind:        settingKindEditable, Class: "business", Type: "text", MaxLen: 160,
		Default: func() any {
			return "UAT environment: synthetic test data only. Decisions made here are not live until promoted to production."
		},
		Cap: settingsEditCap, Scopes: []string{settingScopeEnv}, Public: true, ReadBy: "GET /settings/environment, frontend UatBanner"},

	// ---- governed legal data (read-only here) ----
	{Key: "regime.labour_codes_commencement", Area: "Regime and legal data", Label: "Labour Codes commencement (old-law cut-over)",
		Description: "Wage months ending before this date use old-law formats; the month containing it is a transition month. Changed only through a reviewed rule release.",
		Kind:        settingKindGoverned, Class: "legal", Param: "labour_codes.commencement", Decision: "D-015", Link: "/records/workspace/governance/rules", LinkLabel: "Legal sources and rules (GOV02)",
		ReadBy: "compliance/engine.go Regime, compliance/resolve.go Resolve"},
	{Key: "regime.continuing_acts", Area: "Regime and legal data", Label: "State Acts whose formats continue after the Codes",
		Description: "Per old-law state Act (se, pt, lwf): 1 keeps its formats in use after the commencement, 0 stops them.",
		Kind:        settingKindGoverned, Class: "legal", Param: "labour_codes.continuing_act", Decision: "D-017", Link: "/records/workspace/governance/rules", LinkLabel: "Legal sources and rules (GOV02)",
		ReadBy: "compliance/resolve.go Engine.continuing"},
	{Key: "regime.state_final_rules", Area: "Regime and legal data", Label: "State final Labour Code rules dates",
		Description: "From these dates a state's own Code formats replace the Central Code fallback.",
		Kind:        settingKindGoverned, Class: "legal", Param: "code_rules.final", Decision: "D-015", Link: "/records/workspace/governance/rules", LinkLabel: "Legal sources and rules (GOV02)",
		ReadBy: "compliance/resolve.go basisFor"},
	{Key: "regime.epf_wage_ceiling", Area: "Regime and legal data", Label: "EPF wage ceiling (with the 2026 straddle)",
		Description: "Effective-dated; a wage month that straddles a change is flagged by the engine so the split is a deliberate decision.",
		Kind:        settingKindGoverned, Class: "legal", Param: "epf.wage_ceiling", Link: "/records/workspace/governance/rules", LinkLabel: "Legal sources and rules (GOV02)",
		ReadBy: "compliance validation (PF checks)"},
	{Key: "regime.esi_wage_ceiling", Area: "Regime and legal data", Label: "ESI wage ceiling",
		Kind: settingKindGoverned, Class: "legal", Param: "esi.wage_ceiling", Link: "/records/workspace/governance/rules", LinkLabel: "Legal sources and rules (GOV02)",
		ReadBy: "compliance validation (ESI checks)"},

	// ---- versioned elsewhere ----
	{Key: "alerts.internal_settings", Area: "Reminders", Label: "Internal alerts: recipients, lead days, escalation, rate owners", Kind: settingKindExternal, Class: "business",
		Description: "Platform and Karma alerts for minimum-wage revisions and quarterly freshness reviews; versioned by workstream N.", Link: "/records/workspace/alerts/internal", LinkLabel: "Internal alerts (CL-CAL-05)",
		SchemaURL: "/alerts/internal/settings/schema", ReadBy: "platform/alerts_internal.go"},
	{Key: "freshness.review_cycles", Area: "Regime and legal data", Label: "Parameter review cycles (upcoming N days, overdue M days, quarter months)", Kind: settingKindExternal, Class: "business",
		Description: "When each rate family (minimum wages, PT, LWF and others) is due for review and when it is stale; per-state cycle overrides. Stored by workstream V (keys upcoming_days, overdue_days, quarter_start_months, cycles).",
		Link:        "/records/workspace/admin/freshness", LinkLabel: "Data freshness (ADM-FRESH-01)", SchemaURL: "/admin/freshness/settings", ReadBy: "platform/freshness_reviews.go"},
	{Key: "insights.score_weights", Area: "Insights", Label: "Compliance score weights and caps", Kind: settingKindExternal, Class: "org_preference",
		Description: "Versioned per organisation by its administrators (start, deductions per severity, caps).", Link: "/records/workspace/settings/score", LinkLabel: "Score configuration (ADM-SCORE-01)", ReadBy: "platform/insights.go"},
	{Key: "insights.anomaly_thresholds", Area: "Insights", Label: "Anomaly detectors and thresholds", Kind: settingKindExternal, Class: "org_preference",
		Description: "Versioned per organisation: each detector on/off, severity and threshold.", Link: "/records/workspace/settings/anomalies", LinkLabel: "Anomaly configuration (ADM-ANOM-01)", ReadBy: "platform/insights.go"},
	{Key: "reminders.org_settings", Area: "Reminders", Label: "An organisation's reminder rules, channels and quiet hours", Kind: settingKindExternal, Class: "org_preference",
		Description: "Saved and versioned by each organisation's administrators (lead days, escalation, quiet hours, channels, return priority weights); the defaults above apply until they save.", Link: "/records/workspace/returns/reminders", LinkLabel: "Reminders (RET03)", SchemaURL: "/alerts/settings/schema", ReadBy: "platform/alerts*.go"},
	{Key: "privacy.org_retention", Area: "Privacy and retention", Label: "An organisation's retention and legal holds", Kind: settingKindExternal, Class: "org_preference",
		Description: "Set by each organisation's administrators within the bound above.", Link: "/records/workspace/admin/security", LinkLabel: "Audit, privacy, retention (ADM04)", ReadBy: "platform/admin_privacy.go"},
	{Key: "pricing.plans_trial_credits", Area: "Commercial", Label: "Plans, trial allowance, credit packs and consumption", Kind: settingKindExternal, Class: "business",
		Description: "Versioned with draft, publish and rollback by the pricing editor; new checkouts only.", Link: "/records/workspace/admin/pricing", LinkLabel: "Pricing (ADM02, ADM-PRC-02/03)", ReadBy: "platform/admin_pricing.go, admin_credits.go"},
	{Key: "invoices.gst_and_numbering", Area: "Commercial", Label: "Invoice seller details, GST rate and numbering", Kind: settingKindExternal, Class: "business",
		Description: "Versioned by the platform billing administrator.", Link: "/records/workspace/admin/invoices", LinkLabel: "Invoice configuration (ADM-INV-01)", ReadBy: "platform/admin_invoices.go"},
	{Key: "content.copy_and_labels", Area: "Content and labels", Label: "Public copy and screen labels", Kind: settingKindExternal, Class: "business",
		Description: "CMS copy (ADM01) and screen labels (GOV05) are versioned; labels never change a screen's legal meaning.", Link: "/records/workspace/admin/content", LinkLabel: "CMS (ADM01)", ReadBy: "platform/admin_content.go, gov_config.go"},
	{Key: "workflow.approval_before_download", Area: "Approvals", Label: "Approval before download", Kind: settingKindExternal, Class: "org_preference",
		Description: "Platform toggle published through a governance release (GOV05) and each organisation's review setting; either one requires an independent approval of the exact version before download.",
		Link:        "/records/workspace/governance/configuration", LinkLabel: "Screen and workflow configuration (GOV05)", ReadBy: "platform/approvals.go requireApprovedDownload"},
}

var settingByKey = func() map[string]*settingDef {
	m := map[string]*settingDef{}
	for i := range settingDefs {
		m[settingDefs[i].Key] = &settingDefs[i]
	}
	return m
}()

func copyIntMap(m map[string]int) map[string]int {
	out := make(map[string]int, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func (d settingDef) defaultJSON() json.RawMessage {
	if d.Default == nil {
		return nil
	}
	b, err := json.Marshal(d.Default())
	if err != nil {
		return nil
	}
	return b
}

var settingTimeRe = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]$`)

// settingValidate checks a proposed value against the key's schema and
// returns it normalised (canonical JSON). The message is for the editor.
func settingValidate(d settingDef, raw json.RawMessage) (json.RawMessage, string) {
	if d.Kind != settingKindEditable {
		return nil, "this entry is not edited here: " + d.LinkLabel
	}
	if len(raw) == 0 || string(raw) == "null" {
		return nil, "a value is required (use reset to inherit)"
	}
	dec := func(v any) bool {
		dc := json.NewDecoder(strings.NewReader(string(raw)))
		dc.DisallowUnknownFields()
		return dc.Decode(v) == nil && !dc.More()
	}
	rng := func(n int64) string {
		if n < d.Min || n > d.Max {
			return fmt.Sprintf("must be from %s to %s", settingFmt(d, d.Min), settingFmt(d, d.Max))
		}
		return ""
	}
	var out any
	switch d.Type {
	case "int":
		var n int64
		if !dec(&n) {
			return nil, "must be a whole number"
		}
		if m := rng(n); m != "" {
			return nil, m
		}
		out = n
	case "enum":
		var t string
		if !dec(&t) || !contains(d.Options, t) {
			return nil, "must be one of " + strings.Join(d.Options, ", ")
		}
		out = t
	case "bool":
		var b bool
		if !dec(&b) {
			return nil, "must be true or false"
		}
		out = b
	case "time":
		var t string
		if !dec(&t) || !settingTimeRe.MatchString(t) {
			return nil, "must be a time HH:MM (24-hour)"
		}
		out = t
	case "text":
		var t string
		if !dec(&t) {
			return nil, "must be text"
		}
		t = strings.TrimSpace(t)
		if t == "" || utf8.RuneCountInString(t) > d.MaxLen {
			return nil, fmt.Sprintf("must be 1 to %d characters", d.MaxLen)
		}
		if strings.ContainsAny(t, "<>{}`\\") || strings.IndexFunc(t, func(r rune) bool { return r < 0x20 }) >= 0 {
			return nil, "plain text only (no < > { } ` \\ or control characters)"
		}
		out = t
	case "url":
		var t string
		if !dec(&t) {
			return nil, "must be a web address"
		}
		t = strings.TrimSpace(t)
		u, err := url.Parse(t)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || len(t) > d.MaxLen {
			return nil, "must be an https:// address without credentials, query or fragment"
		}
		out = strings.TrimRight(t, "/")
	case "int_list":
		var xs []int64
		if !dec(&xs) || len(xs) == 0 || len(xs) > 8 {
			return nil, "give 1 to 8 whole numbers"
		}
		seen := map[int64]bool{}
		for _, n := range xs {
			if m := rng(n); m != "" {
				return nil, "each value " + m
			}
			if seen[n] {
				return nil, "values must be distinct"
			}
			seen[n] = true
		}
		sort.Slice(xs, func(i, j int) bool { return xs[i] > xs[j] })
		out = xs
	case "int_map":
		var m map[string]int64
		if !dec(&m) {
			return nil, "must map " + strings.Join(d.MapKeys, ", ") + " to whole numbers"
		}
		if len(m) != len(d.MapKeys) {
			return nil, "give exactly " + strings.Join(d.MapKeys, ", ")
		}
		for _, k := range d.MapKeys {
			n, ok := m[k]
			if !ok {
				return nil, "missing " + k
			}
			if msg := rng(n); msg != "" {
				return nil, k + " " + msg
			}
		}
		out = m
	case "provider":
		return providerValidate(strings.TrimPrefix(d.Key, "providers."), raw)
	case "rule_overrides":
		var ov map[string]compliance.RuleOverride
		if !dec(&ov) {
			return nil, "must map rule ids to {tier, severity, active}"
		}
		if len(ov) > 400 {
			return nil, "at most 400 rule overrides"
		}
		if errs := compliance.ValidateRuleOverrides(ov); len(errs) > 0 {
			ids := make([]string, 0, len(errs))
			for id := range errs {
				ids = append(ids, id)
			}
			sort.Strings(ids)
			return nil, truncate(ids[0], 40) + ": " + errs[ids[0]]
		}
		out = ov
	default:
		return nil, "unsupported setting type"
	}
	b, err := json.Marshal(out)
	if err != nil {
		return nil, "cannot encode the value"
	}
	return b, ""
}

func settingFmt(d settingDef, n int64) string {
	if d.Unit == "bytes" && n%(1<<20) == 0 {
		return fmt.Sprintf("%d MB", n>>20)
	}
	if d.Unit != "" && d.Unit != "bytes" {
		return fmt.Sprintf("%d %s", n, d.Unit)
	}
	return fmt.Sprint(n)
}

// settingSchema is the editor's view of a key's schema.
func settingSchema(d settingDef) map[string]any {
	m := map[string]any{"type": d.Type}
	if d.Unit != "" {
		m["unit"] = d.Unit
	}
	switch d.Type {
	case "int", "int_list", "int_map":
		m["min"], m["max"] = d.Min, d.Max
	case "text", "url":
		m["max_length"] = d.MaxLen
	}
	if len(d.MapKeys) > 0 {
		m["keys"] = d.MapKeys
	}
	if len(d.Options) > 0 {
		m["options"] = d.Options
	}
	if d.Type == "provider" {
		m["provider"] = providerByID[strings.TrimPrefix(d.Key, "providers.")]
		m["secret_reference_help"] = providerSecretHelp
	}
	if d.Type == "rule_overrides" {
		m["tiers"] = compliance.Tiers()
		m["severities"] = compliance.RuleSeverities
	}
	return m
}
