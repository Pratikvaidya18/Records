// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Connector intake: records pulled from an HRMS / payroll source take the
// same path as an uploaded client file (BRD R05). Each resource becomes a
// staged "file" whose columns are mapped with the connector's template
// (the adapter's default field map, or a saved RUN06 mapping template, with
// per-field overrides), rebuilt as the input template's sheets by
// buildCanonical and parsed by parseUpload, so every upload validation
// applies. A sync is all or nothing: a record that fails leaves the cursor
// and the idempotency ledger unchanged, so the next sync retries it.
//
// Incremental: the adapter returns only records changed after the stored
// cursor; records whose content hash is already in the ledger are counted as
// unchanged. Changed records are merged over the connector's previous dataset
// into a NEW dataset version (ParentID, provenance "connector <name> <sync
// id>"); the parent is never modified. No changes means no new version.
// Validation (at the organisation's plan tier) and the readiness check
// against the scope (workstream T) run on the new version.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"interim-registers/workforce"
)

const connCallTimeout = 60 * time.Second

// connResourceSheet is the input-template sheet each resource feeds.
var connResourceSheet = map[string]string{"employees": "Employees", "payroll": "Monthly", "attendance": "Monthly"}

// connFieldMap is the effective mapping of one resource: source field →
// Records input field.
func (s *Server) connFieldMap(orgID string, hc hrmsConnector, cfg ConnectorConfig, resource string, headers []string) map[string]string {
	out := map[string]string{}
	for src, tgt := range hc.DefaultFieldMap()[resource] {
		out[src] = tgt
	}
	if cfg.MappingTemplateID != "" {
		if t, err := s.repo.MappingTemplate(orgID, cfg.MappingTemplateID); err == nil && len(t.Versions) > 0 {
			v := t.Versions[len(t.Versions)-1]
			for _, h := range headers {
				if tgt, ok := v.Mappings[mapLabel(h)]; ok {
					out[h] = tgt
				}
			}
		}
	}
	for src, tgt := range cfg.FieldMap[resource] {
		out[src] = tgt
	}
	return out
}

func connRecordHash(r ConnRecord) string {
	keys := make([]string, 0, len(r))
	for k := range r {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	h := sha256.New()
	for _, k := range keys {
		fmt.Fprintf(h, "%q=%q;", k, r[k])
	}
	return hex.EncodeToString(h.Sum(nil))
}

func connLedgerKey(resource string, r ConnRecord, fm map[string]string) string {
	parts := []string{resource}
	for _, t := range []string{"employee_code", "location_name", "period"} {
		for src, tgt := range fm {
			if tgt == t {
				parts = append(parts, strings.TrimSpace(r[src]))
			}
		}
	}
	h := sha256.Sum256([]byte(strings.Join(parts, "\x1f")))
	return hex.EncodeToString(h[:])
}

// connSync runs one sync. a is nil for scheduled runs (the readiness check
// needs a caller's scope and is then skipped).
func (s *Server) connSync(ctx context.Context, hc hrmsConnector, cfg ConnectorConfig, trigger, by string, a *authCtx) (ConnectorSync, *apiError) {
	st, err := s.connStore()
	if err != nil {
		return ConnectorSync{}, errf(http.StatusInternalServerError, "store_failed", "connector store unavailable")
	}
	h := &s.conns
	key := connKey(cfg.OrgID, hc.ID())
	h.mu.Lock()
	if h.running[key] {
		h.mu.Unlock()
		return ConnectorSync{}, errf(http.StatusConflict, "sync_running", "a sync of this connector is already running")
	}
	h.running[key] = true
	h.mu.Unlock()
	defer func() { h.mu.Lock(); delete(h.running, key); h.mu.Unlock() }()

	run := ConnectorSync{ID: newID("sync_"), OrgID: cfg.OrgID, ConnectorID: hc.ID(), Trigger: trigger, By: by, StartedAt: s.now(),
		Resources: map[string]ConnResourceCount{}, CursorsBefore: copyStrMap(cfg.Cursors), CursorsAfter: copyStrMap(cfg.Cursors)}
	fail := func(msg string) (ConnectorSync, *apiError) {
		run.Status, run.Error = "failed", truncate(msg, 500)
		s.connFinish(st, cfg, &run, nil, nil)
		return run, nil
	}
	if !cfg.Enabled && trigger == "schedule" {
		return fail("the connector is paused")
	}
	rc := s.connRunFor(cfg, hc)
	if len(rc.missing) > 0 {
		return fail("not configured: secret reference not set on the server (" + strings.Join(rc.missing, ", ") + ")")
	}
	type pulled struct {
		res     string
		records []ConnRecord
		fm      map[string]string
	}
	var changed []pulled
	ledger := map[string]string{}
	scopes := cfg.Scopes
	if len(scopes) == 0 {
		scopes = hc.Resources()
	}
	for _, res := range scopes {
		cctx, cancel := context.WithTimeout(ctx, connCallTimeout)
		pull, err := hc.Pull(cctx, rc, res, cfg.Cursors[res])
		cancel()
		if err != nil {
			return fail(res + ": " + err.Error())
		}
		cnt := ConnResourceCount{Reported: pull.Reported, Fetched: len(pull.Records), Pages: pull.Pages, Retries: pull.Retries}
		hdrSet := map[string]bool{}
		for _, r := range pull.Records {
			for k := range r {
				hdrSet[k] = true
			}
		}
		fm := s.connFieldMap(cfg.OrgID, hc, cfg, res, sortedKeys(hdrSet))
		var mine []ConnRecord
		for _, r := range pull.Records {
			lk, rh := connLedgerKey(res, r, fm), connRecordHash(r)
			if cfg.RecordHashes[lk] == rh {
				cnt.Unchanged++
				continue
			}
			ledger[lk] = rh
			mine = append(mine, r)
		}
		cnt.Changed = len(mine)
		run.Resources[res] = cnt
		if pull.Cursor != "" {
			run.CursorsAfter[res] = pull.Cursor
		}
		run.Reconciliation = append(run.Reconciliation, pull.Notes...)
		if len(mine) > 0 {
			changed = append(changed, pulled{res: res, records: mine, fm: fm})
		}
	}
	run.Reconciled = connReconcile(&run)
	if len(changed) == 0 {
		run.Status = "no_changes"
		s.connFinish(st, cfg, &run, ledger, nil)
		return run, nil
	}

	// Stage each resource as a file and map it.
	var files []mapFile
	var errs []uploadError
	hasEmployees := false
	for _, p := range changed {
		hdrSet := map[string]bool{}
		for _, r := range p.records {
			for k := range r {
				hdrSet[k] = true
			}
		}
		headers := sortedKeys(hdrSet)
		cells := make([][]mapCell, 0, len(p.records))
		for _, r := range p.records {
			row := make([]mapCell, len(headers))
			for i, hd := range headers {
				row[i] = mapCell{V: r[hd]}
			}
			cells = append(cells, row)
		}
		maps := map[string]string{}
		for _, hd := range headers {
			if tgt, ok := p.fm[hd]; ok && tgt != "" {
				maps[hd] = tgt
			}
		}
		if p.res == "employees" {
			hasEmployees = true
		}
		ms := MappingSession{ID: "conn:" + run.ID + ":" + p.res, OrgID: cfg.OrgID, Filename: hc.Info().Name, SHA256: "", Sheet: p.res, Headers: headers, HeaderRow: 1, Cells: cells}
		fm, ferrs := s.fileMapping(ms, convertReq{Mappings: maps, Defaults: cfg.Defaults}, true)
		errs = append(errs, ferrs...)
		files = append(files, fm)
	}
	if len(errs) > 0 {
		run.Errors = connClip(errs)
		return fail("the connector's field mapping is incomplete; fix the mapping and sync again")
	}
	raw, origins, berrs := buildCanonical(files)
	if len(berrs) > 0 {
		run.Errors = connClip(berrs)
		return fail("pulled records conflict with each other")
	}
	existing, err := s.repo.ListLocations(cfg.OrgID)
	if err != nil {
		return fail("locations could not be read")
	}
	var parent *workforce.Dataset
	if cfg.DatasetID != "" {
		if d, err := s.repo.Dataset(cfg.OrgID, cfg.DatasetID); err == nil {
			parent = &d
		}
	}
	// Payroll without an employee master is accepted like a Monthly-only
	// CSV: the employees come from the parent version or remain code-only.
	csvMonthly := parent != nil || !hasEmployees
	for _, sh := range []string{"Employees", "Monthly"} {
		if x, ok := raw[sh]; ok && len(x.rows) <= 1 {
			delete(raw, sh)
		}
	}
	if parent != nil {
		connPrefillMonthly(raw, parent, existing)
	}
	pu, perrs := parseUpload(raw, s.withLocationAliases(cfg.OrgID, existing), "connector:"+hc.ID()+";sync="+run.ID, csvMonthly)
	if len(perrs) == 0 && len(pu.newLocs) > 0 {
		for _, l := range pu.newLocs {
			perrs = append(perrs, uploadError{Sheet: "Locations", Column: "location_name", Message: "unknown location " + l.Name + " (add it in Records or map it to an existing location)"})
		}
	}
	if len(perrs) > 0 {
		for i := range perrs {
			x := &perrs[i]
			if o := origins[x.Sheet]; x.Row >= 2 && x.Row-2 < len(o) {
				co := o[x.Row-2].first
				if c, ok := o[x.Row-2].cols[x.Column]; ok {
					co = c
				}
				x.Message = x.Message + " (field " + x.Column + ")"
				x.Sheet, x.Row, x.Column = co.sheet+" record", co.row-1, co.header
			}
		}
		for res, c := range run.Resources {
			c.Rejected = c.Changed
			run.Resources[res] = c
		}
		run.Errors = connClip(perrs)
		return fail(fmt.Sprintf("%d pulled record problem(s); nothing was saved and the cursor was not advanced", len(perrs)))
	}
	if a != nil && a.scoped() {
		for _, m := range pu.months {
			if !a.inScope(m.LocationID) {
				return fail("the pull covers locations outside your access")
			}
		}
	}
	ds := connMerge(parent, pu.employees, pu.months, hasEmployees)
	if hasEmployees {
		var noName []string
		for _, e := range ds.Employees {
			if strings.TrimSpace(e.Name) == "" {
				noName = append(noName, e.Code)
			}
		}
		if len(noName) > 0 {
			return fail(fmt.Sprintf("%d payroll or attendance record(s) refer to employees missing from the employee master (first: %s)", len(noName), noName[0]))
		}
	}
	for res, c := range run.Resources {
		c.Accepted = c.Changed
		run.Resources[res] = c
	}
	b, _ := json.Marshal(struct {
		E []workforce.Employee
		M []workforce.MonthRecord
	}{pu.employees, pu.months})
	ds.ID, ds.OrgID, ds.CreatedAt = newID("ds_"), cfg.OrgID, s.now()
	ds.Name = truncate(cfg.Name+" sync "+ds.CreatedAt.Format("2006-01-02 15:04"), 160)
	ds.Origin = "api"
	ds.SourceHash = "sha256:" + sha256Hex(b)
	ds.Provenance = "connector " + hc.Info().Name + " " + run.ID
	ds.MappedFields = filesMappedFields(files) // workstream B: what the field map bound (F's grouped findings)
	if parent != nil {
		ds.ParentID = parent.ID
		run.ParentDatasetID = parent.ID
	}
	if err := s.repo.PutDataset(ds); err != nil {
		return fail("the dataset could not be stored")
	}
	run.DatasetID, run.Provenance, run.Status = ds.ID, ds.Provenance, "succeeded"
	run.Validation = s.connValidateDataset(ds)
	if a != nil {
		run.Readiness = s.connReadiness(a, ds)
	} else {
		run.Readiness = &ConnReadiness{Note: "Scheduled sync: open the dataset to check readiness against your scope."}
	}
	s.connFinish(st, cfg, &run, ledger, &ds)
	return run, nil
}

func connClip(errs []uploadError) []uploadError {
	if len(errs) > 50 {
		return errs[:50]
	}
	return errs
}

func copyStrMap(m map[string]string) map[string]string {
	out := map[string]string{}
	for k, v := range m {
		out[k] = v
	}
	return out
}

// connReconcile compares, per resource, the source's stated total with what
// was fetched, and fetched with unchanged + changed.
func connReconcile(run *ConnectorSync) bool {
	ok := true
	for _, res := range sortedKeys(run.Resources) {
		c := run.Resources[res]
		if c.Reported >= 0 && c.Reported != c.Fetched {
			ok = false
			run.Reconciliation = append(run.Reconciliation, fmt.Sprintf("%s: the source reported %d records, %d were fetched", res, c.Reported, c.Fetched))
		}
		if c.Unchanged+c.Changed != c.Fetched {
			ok = false
			run.Reconciliation = append(run.Reconciliation, fmt.Sprintf("%s: %d fetched but %d unchanged + %d changed", res, c.Fetched, c.Unchanged, c.Changed))
		}
	}
	return ok
}

// connMerge lays the pulled records over the parent version. A pulled
// employee from the employee master replaces the parent's; a code-only
// employee (from payroll alone) never overwrites a known one.
func connMerge(parent *workforce.Dataset, emps []workforce.Employee, months []workforce.MonthRecord, master bool) workforce.Dataset {
	var ds workforce.Dataset
	idx := map[string]int{}
	if parent != nil {
		ds.Employees = append(ds.Employees, parent.Employees...)
		ds.Months = append(ds.Months, parent.Months...)
		for i, e := range ds.Employees {
			idx[e.Code] = i
		}
	}
	for _, e := range emps {
		i, known := idx[e.Code]
		switch {
		case !known:
			idx[e.Code] = len(ds.Employees)
			ds.Employees = append(ds.Employees, e)
		case master && strings.TrimSpace(e.Name) != "":
			ds.Employees[i] = e
		}
	}
	type mk struct{ c, l, p string }
	midx := map[mk]int{}
	for i, m := range ds.Months {
		midx[mk{m.EmployeeCode, m.LocationID, m.Period}] = i
	}
	for _, m := range months {
		k := mk{m.EmployeeCode, m.LocationID, m.Period}
		if i, ok := midx[k]; ok {
			ds.Months[i] = connOverlayMonth(ds.Months[i], m)
			continue
		}
		midx[k] = len(ds.Months)
		ds.Months = append(ds.Months, m)
	}
	ds.Periods = sortedPeriods(ds.Months)
	return ds
}

func (s *Server) connValidateDataset(ds workforce.Dataset) *ConnValidation {
	tier, _, err := s.effectiveTier(ds.OrgID)
	if err != nil || tier == "" {
		tier = workforce.TierFree
	}
	locs, err := s.repo.ListLocations(ds.OrgID)
	if err != nil {
		return nil
	}
	rep, err := safeCall(func() workforce.ValidationReport { return s.compFor(ds.OrgID).Validate(ds, locs, ds.Periods, tier) })
	if err != nil {
		return nil
	}
	v := &ConnValidation{Tier: tier, Findings: len(rep.Findings), Blocked: rep.RunBlocked}
	for _, f := range rep.Findings {
		switch f.Severity {
		case "critical", "error":
			v.Errors++
		case "warning":
			v.Warnings++
		}
	}
	return v
}

func (s *Server) connReadiness(a *authCtx, ds workforce.Dataset) *ConnReadiness {
	in := tplScopeIn{DatasetID: ds.ID}
	if len(ds.Periods) > 0 {
		in.PeriodFrom, in.PeriodTo = ds.Periods[0], ds.Periods[len(ds.Periods)-1]
	}
	req, e := s.tplRequirementsFor(a, in)
	if e != nil {
		return &ConnReadiness{Note: "Readiness could not be checked: " + e.Msg}
	}
	res := s.tplCheck(req, ds)
	return &ConnReadiness{Forms: len(res.Forms), Ready: len(res.Ready), NotReady: len(res.NotReady)}
}

// connFinish records the run, and on success commits cursors, the ledger,
// the dataset version and health in one store mutation.
func (s *Server) connFinish(st connectorsRepo, cfg ConnectorConfig, run *ConnectorSync, ledger map[string]string, ds *workforce.Dataset) {
	now := s.now()
	run.FinishedAt = &now
	ok := run.Status == "succeeded" || run.Status == "no_changes"
	if !ok {
		run.CursorsAfter = copyStrMap(run.CursorsBefore)
	}
	_ = st.mutate(func(x *connectorsState) error {
		k := connKey(cfg.OrgID, cfg.ConnectorID)
		cur, exists := x.Configs[k]
		if exists {
			if ok {
				cur.Cursors = copyStrMap(run.CursorsAfter)
				if cur.RecordHashes == nil {
					cur.RecordHashes = map[string]string{}
				}
				for lk, h := range ledger {
					cur.RecordHashes[lk] = h
				}
				if ds != nil {
					cur.DatasetID = ds.ID
				}
				cur.Health = ConnHealth{Status: "ok", Message: "Last sync " + run.Status, At: &now}
			} else {
				cur.Health = ConnHealth{Status: "error", Message: truncate(run.Error, 300), At: &now}
			}
			cur.LastSyncID = run.ID
			cur.NextSyncAt = connNextRun(cur.Schedule, now)
			x.Configs[k] = cur
		}
		h := append(x.Syncs[k], *run)
		if len(h) > connSyncsKept {
			h = h[len(h)-connSyncsKept:]
		}
		x.Syncs[k] = h
		return nil
	})
}

// connOverlayMonth lays the supplied fields of a pulled month record over the
// stored one, so an attendance-only change keeps the stored payroll figures
// and vice versa. Blank stays "not supplied" and never clears a value.
func connOverlayMonth(old, upd workforce.MonthRecord) workforce.MonthRecord {
	var a, b map[string]any
	ob, _ := json.Marshal(old)
	nb, _ := json.Marshal(upd)
	if json.Unmarshal(ob, &a) != nil || json.Unmarshal(nb, &b) != nil {
		return upd
	}
	connOverlay(a, b)
	out, _ := json.Marshal(a)
	var m workforce.MonthRecord
	if json.Unmarshal(out, &m) != nil {
		return upd
	}
	return m
}

func connOverlay(dst, src map[string]any) {
	for k, v := range src {
		switch x := v.(type) {
		case nil:
		case string:
			if x != "" {
				dst[k] = x
			}
		case map[string]any:
			d, ok := dst[k].(map[string]any)
			if !ok {
				d = map[string]any{}
			}
			connOverlay(d, x)
			if len(d) > 0 {
				dst[k] = d
			}
		case []any:
			if len(x) > 0 {
				dst[k] = x
			}
		default:
			dst[k] = x
		}
	}
}

// connPrefillMonthly fills the required payroll totals of a pulled Monthly
// row that carries none (an attendance-only change) from the stored version,
// so the row parses; connOverlayMonth then keeps the stored values.
func connPrefillMonthly(raw map[string]rawSheet, parent *workforce.Dataset, locs []workforce.Location) {
	rs, ok := raw["Monthly"]
	if !ok || len(rs.rows) < 2 {
		return
	}
	col := map[string]int{}
	for i, c := range rs.rows[0] {
		col[c.V] = i
	}
	locID := map[string]string{}
	for _, l := range locs {
		locID[strings.ToLower(l.Name)] = l.ID
	}
	type mk struct{ c, l, p string }
	prev := map[mk]workforce.MonthRecord{}
	for _, m := range parent.Months {
		prev[mk{m.EmployeeCode, m.LocationID, m.Period}] = m
	}
	cell := func(r []xcell, name string) string {
		if i, ok := col[name]; ok && i < len(r) {
			return strings.TrimSpace(r[i].V)
		}
		return ""
	}
	for _, name := range []string{"gross", "total_deductions", "net_paid"} {
		if _, ok := col[name]; !ok {
			col[name] = len(rs.rows[0])
			rs.rows[0] = append(rs.rows[0], xcell{V: name})
		}
	}
	for ri := 1; ri < len(rs.rows); ri++ {
		r := rs.rows[ri]
		for len(r) < len(rs.rows[0]) {
			r = append(r, xcell{})
		}
		m, ok := prev[mk{cell(r, "employee_code"), locID[strings.ToLower(cell(r, "location_name"))], cell(r, "period")}]
		if ok {
			for name, v := range map[string]string{"gross": m.Gross, "total_deductions": m.TotalDeduct, "net_paid": m.NetPaid} {
				if cell(r, name) == "" {
					r[col[name]] = xcell{V: v}
				}
			}
		}
		rs.rows[ri] = r
	}
	raw["Monthly"] = rs
}
