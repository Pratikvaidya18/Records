// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Workstream U: bulk imports for the run and work screens — employee master
// changes, wage component classification, organisation synonyms, scope
// holds and exclusions, tasks, return filing details and answers to
// missing-information requests. Rules stay with their owners: the input
// template's column checks (normCell), B's s.2(y) and component-master
// checks, B's mapping label rules, H's override and task rules, C's filing
// states and B's answer checks.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

func init() {
	registerBulkKind(bulkEmployeeChangesKind())
	registerBulkKind(bulkClassificationKind())
	registerBulkKind(bulkSynonymsKind())
	registerBulkKind(bulkScopeOverridesKind())
	registerBulkKind(bulkTasksKind())
	registerBulkKind(bulkReturnFilingsKind())
	registerBulkKind(bulkInfoAnswersKind())
}

// ---------- employee master changes ----------

// bulkEmpCols maps template columns to the input template's Employees
// columns, whose checks (normCell) apply unchanged.
var bulkEmpCols = []struct{ col, field string }{
	{"Name", "name"}, {"Father or Spouse", "father_or_spouse"}, {"Gender", "gender"}, {"DOB", "dob"}, {"Designation", "designation"},
	{"Department", "department"}, {"Skill Category", "skill_category"}, {"Nature", "nature"}, {"Engaged Via", "engaged_via"},
	{"Contractor", "contractor"}, {"UAN", "uan"}, {"ESI No", "esi_no"}, {"Pay Scale", "pay_scale"}, {"Exit Reason", "termination_reason"},
}

var bulkEmpChanges = []string{"join", "exit", "transfer", "rate", "update"}

func bulkEmployeeChangesKind() *bulkKind {
	cols := []bulkCol{
		{Name: "Employee Code", Req: true, Help: "The row's key.", Example: "SYN0001"},
		{Name: "Change", Req: true, Help: "join, exit, transfer, rate (pay scale) or update.", Example: "transfer"},
		{Name: "Effective Date", Req: true, Help: "YYYY-MM-DD: date of joining, leaving or transfer.", Example: "2026-09-01"},
		{Name: "Location Code", Help: "Required for join and transfer: the new home location (code or name).", Example: "PNQ01"},
	}
	for _, c := range bulkEmpCols {
		help := ""
		switch c.field {
		case "name":
			help = "Required for join."
		case "pay_scale":
			help = "Required for rate: the pay or scale of pay printed in the employee register. Monthly wage rates come with the monthly upload."
		case "termination_reason":
			help = "For exit."
		}
		cols = append(cols, bulkCol{Name: c.col, Help: help})
	}
	return &bulkKind{ID: "employee_changes", Title: "Employee master changes", Screen: "Data", Cap: "source.write", ReadCap: "source.read", Sheet: "Changes",
		MaxRows: 20000, Cols: cols,
		Notes: []string{"Changes apply to the newest dataset and are saved as a new dataset version (the original is kept unchanged), like answers to missing-information requests.",
			"Blank cells leave the stored value as it is. Columns follow the input template's Employees sheet, with the same checks."},
		Plan: planBulkEmployeeChanges}
}

func planBulkEmployeeChanges(c *bulkCtx) error {
	s, a := c.s, c.a
	sets, err := s.repo.ListDatasets(a.Org.ID)
	if err != nil {
		return fmt.Errorf("list datasets: %w", err)
	}
	if len(sets) == 0 {
		for _, r := range c.rows {
			c.fail(r, r.get("Employee Code"), "there is no dataset yet: upload data or load the sample first")
		}
		return nil
	}
	parentID := bulkNewestDataset(sets).ID
	parent, err := s.repo.Dataset(a.Org.ID, parentID)
	if err != nil {
		return fmt.Errorf("load dataset: %w", err)
	}
	locs, names, err := s.bulkLocations(a)
	if err != nil {
		return err
	}
	sheet, _ := sheetByName("Employees")
	idx := map[string]int{}
	emps := make([]workforce.Employee, len(parent.Employees))
	copy(emps, parent.Employees)
	for i, e := range emps {
		idx[strings.ToUpper(e.Code)] = i
	}
	var planned bool
	err = c.each(func(r bulkRow) {
		code, ok := cleanText(r.get("Employee Code"), 60)
		if !ok || code == "" {
			c.fail(r, "", "Employee Code is required")
			return
		}
		if !c.claim(r, code) {
			return
		}
		change := strings.ToLower(strings.TrimSpace(r.get("Change")))
		if !contains(bulkEmpChanges, change) {
			c.fail(r, code, "Change must be one of "+strings.Join(bulkEmpChanges, ", "))
			return
		}
		eff := r.get("Effective Date")
		if !validDate(eff) {
			c.fail(r, code, "Effective Date must be a date YYYY-MM-DD")
			return
		}
		vals := map[string]string{}
		var msgs []string
		for _, m := range bulkEmpCols {
			ci := sheet.col(m.field)
			if ci < 0 {
				continue
			}
			x := r.cell(m.col)
			if x.Numeric && sheet.Cols[ci].Kind == kDate {
				if d, ok := excelSerialDate(x.V); ok {
					x = xcell{V: d}
				}
			}
			v, msg := normCell(sheet.Cols[ci], x)
			if msg != "" {
				msgs = append(msgs, m.col+": "+msg)
				continue
			}
			if v != "" {
				vals[m.field] = v
			}
		}
		if len(msgs) > 0 {
			c.fail(r, code, msgs...)
			return
		}
		i, exists := idx[strings.ToUpper(code)]
		var cur workforce.Employee
		if exists {
			cur = emps[i]
		}
		next := cur
		switch change {
		case "join":
			if vals["name"] == "" && !exists {
				c.fail(r, code, "Name is required for join")
				return
			}
			locID, msg := c.location(locs, r.get("Location Code"))
			if msg != "" {
				c.fail(r, code, msg)
				return
			}
			next.Code, next.LocationID, next.DOJ, next.DOL = code, locID, eff, ""
		case "exit", "transfer", "rate", "update":
			if !exists {
				c.fail(r, code, "employee "+code+" is not in the dataset "+quote(parent.Name)+"; use join for a new employee")
				return
			}
			if !a.inScope(cur.LocationID) {
				c.fail(r, code, "employee "+code+" belongs to a location outside your access")
				return
			}
		}
		switch change {
		case "exit":
			if cur.DOJ != "" && eff < cur.DOJ {
				c.fail(r, code, "the exit date is before the date of joining "+cur.DOJ)
				return
			}
			next.DOL = eff
		case "transfer":
			locID, msg := c.location(locs, r.get("Location Code"))
			if msg != "" {
				c.fail(r, code, msg)
				return
			}
			if locID != cur.LocationID {
				note := fmt.Sprintf("Transferred from %s to %s on %s", names[cur.LocationID], names[locID], eff)
				next.PostingDetails = strings.TrimSpace(strings.TrimSuffix(cur.PostingDetails+"; "+note, "; "))
				next.PostingDetails = strings.TrimPrefix(next.PostingDetails, "; ")
			}
			next.LocationID = locID
		case "rate":
			if vals["pay_scale"] == "" {
				c.fail(r, code, "Pay Scale is required for a rate change")
				return
			}
		}
		next = bulkSetEmployee(next, vals)
		changes := bulkEmployeeDiff(cur, next, names)
		if exists && len(changes) == 0 {
			c.unchanged(r, code)
			return
		}
		if change == "join" && exists {
			c.fail(r, code, "employee "+code+" is already in the dataset; use update or transfer")
			return
		}
		if exists {
			emps[i] = next
		} else {
			idx[strings.ToUpper(code)] = len(emps)
			emps = append(emps, next)
		}
		apply := func(Repository) error { return nil }
		if !planned {
			planned = true
			apply = func(tx Repository) error {
				ds := parent
				ds.ID, ds.ParentID, ds.Origin, ds.CreatedAt = newID("ds_"), parent.ID, "upload", s.now()
				ds.Name = truncate(parent.Name, 80) + " (employee changes " + s.now().Format("2 Jan 2006") + ")"
				ds.Provenance = "employee master changes by bulk upload " + c.jobID + " by " + a.User.Name
				ds.Employees = emps
				return tx.PutDataset(ds)
			}
		}
		c.change(r, code, !exists, changes, apply)
	})
	return err
}

// bulkNewestDataset is the newest dataset; among datasets saved at the same
// instant, a derived version wins over its parent.
func bulkNewestDataset(sets []workforce.Dataset) workforce.Dataset {
	parents := map[string]bool{}
	for _, d := range sets {
		if d.ParentID != "" {
			parents[d.ParentID] = true
		}
	}
	best := sets[0]
	for _, d := range sets[1:] {
		if d.CreatedAt.After(best.CreatedAt) || (d.CreatedAt.Equal(best.CreatedAt) && parents[best.ID] && !parents[d.ID]) {
			best = d
		}
	}
	return best
}

// bulkSetEmployee overwrites the employee's fields named in vals (json names).
func bulkSetEmployee(e workforce.Employee, vals map[string]string) workforce.Employee {
	if len(vals) == 0 {
		return e
	}
	m := map[string]any{}
	b, _ := json.Marshal(e)
	_ = json.Unmarshal(b, &m)
	for k, v := range vals {
		m[k] = v
	}
	var out workforce.Employee
	b, _ = json.Marshal(m)
	if err := json.Unmarshal(b, &out); err != nil {
		return e
	}
	return out
}

func bulkEmployeeDiff(a, b workforce.Employee, names map[string]string) []string {
	am, bm := structValues(a), structValues(b)
	keys := map[string]bool{}
	for k := range am {
		keys[k] = true
	}
	for k := range bm {
		keys[k] = true
	}
	var out []string
	for _, k := range sortedKeys(keys) {
		x, y := am[k], bm[k]
		if k == "location_id" {
			x, y = names[x], names[y]
			k = "location"
		}
		out = append(out, bulkDiff(k, x, y)...)
	}
	return out
}

// ---------- wage component classification ----------

func bulkClassificationKind() *bulkKind {
	return &bulkKind{ID: "classification", Title: "Wage component classification", Screen: "Facts classification (RUN07)", Cap: "fact.write", ReadCap: "fact.read",
		Sheet: "Components", MaxRows: 200,
		Cols: []bulkCol{
			{Name: "Component Key", Req: true, Help: "Earning or deduction key, e.g. hra, special, ot_wages, canteen.", Example: "special"},
			{Name: "Class", Help: "Earnings only: wages, not_wages or excluded (s.2(y)). Basic and DA are always wages.", Example: "excluded"},
			{Name: "Clause", Help: "With excluded: the s.2(y) clause a to k.", Example: "c"},
			{Name: "Note", Req: true, Help: "Why (policy or evidence), up to 1000 characters.", Example: "Synthetic: conveyance policy 2026 reimburses actual travel"},
			{Name: "Salary Head", Example: ""}, {Name: "Head Type", Help: strings.Join(headTypes, ", ")}, {Name: "Is Regular", Help: "Y or N"},
			{Name: "PF Includible", Help: strings.Join(includibleVals, ", ")}, {Name: "ESI Includible", Help: strings.Join(includibleVals, ", ")},
			{Name: "MW Includible", Help: strings.Join(includibleVals, ", ")}, {Name: "Bonus Related", Help: "Y or N"}, {Name: "Leave Encashment", Help: "Y or N"},
			{Name: "OT Related", Help: "Y or N"},
		},
		Notes: []string{"A component's name never decides its treatment; each row is the organisation's own decision, recorded with its note."},
		Plan:  planBulkClassification}
}

func planBulkClassification(c *bulkCtx) error {
	s, a := c.s, c.a
	list, err := s.repo.ListComponentClasses(a.Org.ID)
	if err != nil {
		return fmt.Errorf("list classifications: %w", err)
	}
	byKey := map[string]ComponentClass{}
	for _, x := range list {
		byKey[x.Key] = x
	}
	return c.each(func(r bulkRow) {
		key := strings.ToLower(strings.TrimSpace(r.get("Component Key")))
		if !c.claim(r, key) {
			return
		}
		_, earning := earningLabels[key]
		_, deduction := deductionLabels[key]
		if !earning && !deduction {
			c.fail(r, key, "unknown earning or deduction component "+quote(key))
			return
		}
		d := workforce.WageComponentClass{Class: strings.TrimSpace(r.get("Class")), Clause: strings.ToLower(strings.TrimSpace(r.get("Clause")))}
		if d.Class != "" {
			if deduction {
				c.fail(r, key, "deductions have no s.2(y) treatment; record their component master fields only")
				return
			}
			if !compliance.ValidWageClass(key, d) {
				if key == "basic" || key == "da" {
					c.fail(r, key, "basic pay and DA are wages by the s.2(y) definition and cannot be reclassified")
				} else {
					c.fail(r, key, "class must be wages, not_wages, or excluded with a clause a to k")
				}
				return
			}
		} else if d.Clause != "" {
			c.fail(r, key, "a clause needs class excluded")
			return
		}
		cm, e := ComponentMaster{SalaryHead: r.get("Salary Head"), HeadType: r.get("Head Type"), IsRegular: r.get("Is Regular"), PFIncludible: r.get("PF Includible"),
			ESIIncludible: r.get("ESI Includible"), MWIncludible: r.get("MW Includible"), BonusRelated: r.get("Bonus Related"),
			LeaveEncashment: r.get("Leave Encashment"), OTRelated: r.get("OT Related")}.clean(deduction)
		if e != nil {
			c.fail(r, key, e.Msg)
			return
		}
		if d.Class == "" && cm.empty() {
			c.fail(r, key, "record an s.2(y) class or at least one component master field")
			return
		}
		note, ok := cleanNote(r.get("Note"), 1000)
		if !ok || note == "" {
			c.fail(r, key, "record why (policy or evidence) in the note, at most 1000 characters")
			return
		}
		if cm.SalaryHead == "" {
			cm.SalaryHead = earningLabels[key] + deductionLabels[key]
		}
		cur, exists := byKey[key]
		changes := bulkDiff("class", cur.Class, d.Class, "clause", cur.Clause, d.Clause, "note", cur.Note, note, "master", fmt.Sprintf("%+v", cur.Master), fmt.Sprintf("%+v", cm))
		if exists && len(changes) == 0 {
			c.unchanged(r, key)
			return
		}
		x := ComponentClass{OrgID: a.Org.ID, Key: key, Class: d.Class, Clause: d.Clause, Note: note, DecidedBy: a.User.ID, DecidedAt: s.now(), Master: cm}
		if exists {
			x.Previous = &struct {
				Class  string `json:"class"`
				Clause string `json:"clause,omitempty"`
			}{cur.Class, cur.Clause}
		}
		c.change(r, key, !exists, changes, func(tx Repository) error { return tx.PutComponentClass(x) })
	})
}

// ---------- organisation synonyms ----------

func bulkSynonymsKind() *bulkKind {
	return &bulkKind{ID: "synonyms", Title: "Organisation synonyms", Screen: "Mapping (RUN05)", Cap: "mapping.write", ReadCap: "mapping.read", Sheet: "Synonyms",
		MaxRows: 5000,
		Cols: []bulkCol{
			{Name: "Header Label", Req: true, Help: "A column header as it appears in your payroll files; the row's key.", Example: "Spl Allow"},
			{Name: "Field", Req: true, Help: "The Records field it maps to, as listed on the mapping screen (e.g. earn.special).", Example: "earn.special"},
		},
		Notes: []string{"Synonyms are private to your organisation. A label that already maps to another field must be deleted on the mapping screen first.",
			"Ambiguous labels (for example 'Allowance') are refused, as on the mapping screen."},
		Plan: planBulkSynonyms}
}

func planBulkSynonyms(c *bulkCtx) error {
	s, a := c.s, c.a
	list, err := s.repo.ListSynonyms(a.Org.ID)
	if err != nil {
		return fmt.Errorf("list synonyms: %w", err)
	}
	byLabel := map[string]Synonym{}
	for _, x := range list {
		byLabel[x.Label] = x
	}
	return c.each(func(r bulkRow) {
		label := mapLabel(r.get("Header Label"))
		if label == "" || len(label) > 120 {
			c.fail(r, r.get("Header Label"), "a synonym needs a header label of at most 120 characters")
			return
		}
		if !c.claim(r, label) {
			return
		}
		target := strings.TrimSpace(r.get("Field"))
		if _, ok := targetIndex[target]; !ok {
			c.fail(r, label, "unknown field "+quote(target))
			return
		}
		if amb, _ := ambiguousHeader(label); amb != "" {
			c.fail(r, label, "“"+label+"” is ambiguous and cannot be a synonym: "+amb)
			return
		}
		if cur, ok := byLabel[label]; ok {
			if cur.Target == target {
				c.unchanged(r, label)
				return
			}
			c.fail(r, label, "a synonym for “"+label+"” already maps to "+cur.Target+"; delete it first to change its field")
			return
		}
		x := Synonym{ID: newID("syn_"), OrgID: a.Org.ID, Label: label, Target: target, CreatedBy: a.User.ID, CreatedAt: s.now(), Sharing: "private"}
		c.change(r, label, true, []string{"field: " + target}, func(tx Repository) error { return tx.PutSynonym(x) })
	})
}

// ---------- scope holds and exclusions ----------

func bulkScopeOverridesKind() *bulkKind {
	reasons := sortedKeys(hOverrideReasons)
	return &bulkKind{ID: "scope_overrides", Title: "Scope holds and exclusions", Screen: "Scope overrides (CL-SCOPE)", Cap: "scope.manage", ReadCap: "obligation.read",
		Sheet: "Overrides", MaxRows: 5000,
		Cols: []bulkCol{
			{Name: "Location Code", Req: true, Help: "Location code or name.", Example: "PNQ01"},
			{Name: "Obligation Key", Req: true, Help: "The obligation key shown on the scope matrix (or the item id).", Example: ""},
			{Name: "Action", Req: true, Help: "hold or exclude", Example: "hold"},
			{Name: "Reason", Req: true, Help: strings.Join(reasons, ", "), Example: "under_dispute"},
			{Name: "Notes", Req: true, Help: "Up to 2000 characters.", Example: "Synthetic: inspection reply pending"},
			{Name: "Evidence ID", Help: "Required for every exclusion and for a hold on an exemption: upload the file in the evidence vault first and copy its id."},
		},
		Notes: []string{"Rows match the newest scope version. An obligation that already has an active override must be revoked on the scope screen first."},
		Plan:  planBulkScopeOverrides}
}

func planBulkScopeOverrides(c *bulkCtx) error {
	s, a := c.s, c.a
	v, ok, e := s.hLatestScope(a)
	if e != nil {
		return fmt.Errorf("latest scope: %s", e.Msg)
	}
	if !ok {
		for _, r := range c.rows {
			c.fail(r, r.get("Obligation Key"), "generate a scope first")
		}
		return nil
	}
	locs, _, err := s.bulkLocations(a)
	if err != nil {
		return err
	}
	items := map[string]ScopeItem{}
	for _, it := range v.Items {
		items[it.ID] = it
		items[it.LocationID+"|"+strings.ToUpper(it.ObligationKey)] = it
	}
	active := s.hActiveOverrides(a.Org.ID)
	return c.each(func(r bulkRow) {
		key := r.get("Location Code") + " / " + r.get("Obligation Key")
		locID, msg := c.location(locs, r.get("Location Code"))
		if msg != "" {
			c.fail(r, key, msg)
			return
		}
		ok := r.get("Obligation Key")
		it, found := items[locID+"|"+strings.ToUpper(ok)]
		if !found {
			if x, byID := items[ok]; byID && x.LocationID == locID {
				it, found = x, true
			}
		}
		if !found {
			c.fail(r, key, "no obligation "+quote(ok)+" at this location in the newest scope")
			return
		}
		if !c.claim(r, it.Key) {
			return
		}
		action, reason := strings.ToLower(r.get("Action")), strings.ToLower(r.get("Reason"))
		notes, evID := strings.TrimSpace(r.get("Notes")), strings.TrimSpace(r.get("Evidence ID"))
		if action != "hold" && action != "exclude" {
			c.fail(r, key, "action must be hold or exclude")
			return
		}
		if _, ok := hOverrideReasons[reason]; !ok {
			c.fail(r, key, "choose a reason: "+strings.Join(sortedKeys(hOverrideReasons), ", "))
			return
		}
		if notes == "" || len(notes) > 2000 {
			c.fail(r, key, "notes are required (at most 2000 characters)")
			return
		}
		if evID == "" && (action == "exclude" || reason == "exempt") {
			c.fail(r, key, "attach evidence (upload it first) to "+action+" this obligation")
			return
		}
		if e := s.hCheckEvidenceRef(a, evID); e != nil {
			c.fail(r, key, e.Msg)
			return
		}
		if cur, ok := active[it.Key]; ok {
			if cur.Action == action && cur.Reason == reason && cur.Notes == notes && cur.EvidenceID == evID {
				c.unchanged(r, key)
				return
			}
			c.fail(r, key, "this obligation already has an active override; revoke it first")
			return
		}
		now := s.now()
		o := ScopeOverride{ID: newID("sov_"), OrgID: a.Org.ID, ItemKey: it.Key, ObligationKey: it.ObligationKey, LocationID: it.LocationID, FormatID: it.FormatID,
			Name: it.Name + " — " + it.LocationName, Action: action, Reason: reason, Notes: notes, EvidenceID: evID, Status: "active",
			CreatedBy: a.User.ID, CreatedAt: now, History: []ScopeHistoryEntry{{At: now, By: a.User.ID, ByName: a.User.Name, Action: action, Note: notes}}}
		c.change(r, key, true, []string{action + ": " + reason}, func(tx Repository) error { return tx.PutScopeOverride(o) })
		c.after = append(c.after, func() {
			s.auditSystem(a.Org.ID, "scope.override."+action, o.ID, it.Name+" @ "+it.LocationName+": "+reason)
		})
	})
}

// ---------- tasks ----------

func bulkTasksKind() *bulkKind {
	return &bulkKind{ID: "tasks", Title: "Tasks", Screen: "Tasks (CL-TASK)", Cap: "task.write", ReadCap: "task.read", Sheet: "Tasks", MaxRows: 5000,
		Cols: []bulkCol{
			{Name: "Title", Req: true, Help: "Up to 200 characters. Title, location and period together are the row's key.", Example: "Synthetic: collect signed muster roll"},
			{Name: "Type", Help: "Task type as on the tasks screen (blank: other).", Example: "other"},
			{Name: "Severity", Help: "critical, high, medium (default) or low; sets the due date when Due Date is blank.", Example: "medium"},
			{Name: "Location Code", Help: "Location code or name (location users must give one).", Example: "PNQ01"},
			{Name: "Period", Help: "YYYY-MM", Example: "2026-09"},
			{Name: "Due Date", Help: "YYYY-MM-DD", Example: ""},
			{Name: "Owner Email", Help: "A member of your organisation (blank: you).", Example: ""},
			{Name: "Summary", Help: "Up to 2000 characters.", Example: ""},
			{Name: "Checklist", Help: "Items separated by ; (at most 20).", Example: "Collect;Scan;Upload"},
		},
		Notes: []string{"Re-uploading a task that already exists (same title, location and period) leaves it unchanged; edit or close existing tasks on the tasks screen."},
		Plan:  planBulkTasks}
}

func planBulkTasks(c *bulkCtx) error {
	s, a := c.s, c.a
	existing, err := s.repo.ListWorkTasks(a.Org.ID)
	if err != nil {
		return fmt.Errorf("list tasks: %w", err)
	}
	have := map[string]bool{}
	for _, t := range existing {
		have[strings.ToUpper(t.Title+"|"+t.LocationID+"|"+t.Period)] = true
	}
	locs, _, err := s.bulkLocations(a)
	if err != nil {
		return err
	}
	users, err := s.repo.ListUsers(a.Org.ID)
	if err != nil {
		return fmt.Errorf("list members: %w", err)
	}
	byEmail := map[string]string{}
	for _, u := range users {
		byEmail[strings.ToLower(u.Email)] = u.ID
	}
	return c.each(func(r bulkRow) {
		title := strings.TrimSpace(r.get("Title"))
		key := title
		locID := ""
		if v := r.get("Location Code"); v != "" {
			id, msg := c.location(locs, v)
			if msg != "" {
				c.fail(r, key, msg)
				return
			}
			locID = id
		}
		period := r.get("Period")
		if !c.claim(r, title+"|"+locID+"|"+period) {
			return
		}
		in := hTaskInput{Title: title, Type: strings.ToLower(r.get("Type")), Severity: strings.ToLower(r.get("Severity")), LocationID: locID, Period: period,
			DueDate: r.get("Due Date"), Summary: r.get("Summary"), Checklist: bulkSplit(r.get("Checklist"))}
		if e := r.get("Owner Email"); e != "" {
			id, ok := byEmail[strings.ToLower(strings.TrimSpace(e))]
			if !ok {
				c.fail(r, key, "the owner must be a member of this organisation")
				return
			}
			in.OwnerID = id
		}
		t, e := s.hBuildTask(a, in)
		if e != nil {
			c.fail(r, key, bulkMsg(e))
			return
		}
		if have[strings.ToUpper(t.Title+"|"+t.LocationID+"|"+t.Period)] {
			c.unchanged(r, key)
			return
		}
		c.change(r, key, true, []string{"owner: " + t.OwnerName, "due: " + t.DueDate}, func(tx Repository) error { return tx.PutWorkTask(t) })
	})
}

// ---------- return filing details ----------

func bulkReturnFilingsKind() *bulkKind {
	return &bulkKind{ID: "return_filings", Title: "Return filing details", Screen: "Returns", Cap: "return.write", ReadCap: "return.read", Sheet: "Filings",
		MaxRows: 5000,
		Cols: []bulkCol{
			{Name: "Return ID", Req: true, Help: "From the returns list (download the template with your open returns filled in).", Example: ""},
			{Name: "Obligation", Help: "For reference only; not read."},
			{Name: "Location", Help: "For reference only; not read."},
			{Name: "Period", Help: "For reference only; not read."},
			{Name: "Due Date", Help: "For reference only; not read."},
			{Name: "Filing Date", Req: true, Help: "YYYY-MM-DD, not in the future.", Example: "2026-10-10"},
			{Name: "Acknowledgement Number", Req: true, Help: "Reference or acknowledgement number from the portal (max 120 characters).", Example: "SYN-ACK-0001"},
			{Name: "Filed By Email", Help: "Member who filed (blank: you, when marking filed)."},
			{Name: "Notes", Help: "Up to 1000 characters."},
			{Name: "Mark Filed", Help: "Y to mark the return filed. The acknowledgment PDF must already be attached to the return; otherwise the details are saved and the return stays open.", Example: "N"},
		},
		Notes: []string{"A filed return is not changed by upload; reopen it on the return's page first.",
			"The returns calendar status follows the filing record, as on the single return page."},
		Prefill: prefillBulkReturns,
		Plan:    planBulkReturnFilings}
}

func (s *Server) bulkReturnItems(a *authCtx) (map[string]workforce.ReturnDue, []workforce.ReturnDue, *apiError) {
	first, last := s.now().AddDate(-1, 0, 0), s.now().AddDate(0, 2, 0)
	items, _, e := s.calendar(a.Org.ID, first.Format("2006-01"), last.Format("2006-01"))
	if e != nil {
		return nil, nil, e
	}
	by := map[string]workforce.ReturnDue{}
	var out []workforce.ReturnDue
	for _, it := range items {
		if a.inScope(it.LocationID) {
			by[it.ID] = it
			out = append(out, it)
		}
	}
	return by, out, nil
}

func prefillBulkReturns(s *Server, a *authCtx) ([][]string, error) {
	_, items, e := s.bulkReturnItems(a)
	if e != nil {
		return nil, e
	}
	_, names, err := s.bulkLocations(a)
	if err != nil {
		return nil, err
	}
	var rows [][]string
	for _, it := range items {
		if f, ok := s.rwFiling(a.Org.ID, it.ID); ok && (f.State == "filed" || f.State == "verified") {
			continue
		}
		rows = append(rows, []string{it.ID, it.Obligation, names[it.LocationID], it.Period, it.DueDate, "", "", "", "", "N"})
	}
	return rows, nil
}

func planBulkReturnFilings(c *bulkCtx) error {
	s, a := c.s, c.a
	items, _, e := s.bulkReturnItems(a)
	if e != nil {
		return fmt.Errorf("returns calendar: %s", e.Msg)
	}
	users, err := s.repo.ListUsers(a.Org.ID)
	if err != nil {
		return fmt.Errorf("list members: %w", err)
	}
	byEmail := map[string]User{}
	for _, u := range users {
		byEmail[strings.ToLower(u.Email)] = u
	}
	return c.each(func(r bulkRow) {
		id := strings.TrimSpace(r.get("Return ID"))
		it, ok := items[id]
		if !ok {
			c.fail(r, id, "unknown return "+quote(id)+" (or outside your locations)")
			return
		}
		if !c.claim(r, id) {
			return
		}
		ref, ok1 := cleanText(r.get("Acknowledgement Number"), 120)
		notes, ok2 := cleanText(r.get("Notes"), 1000)
		date := r.get("Filing Date")
		var msgs []string
		if !ok1 || ref == "" {
			msgs = append(msgs, "Acknowledgement Number: required, at most 120 characters on one line")
		}
		if !ok2 {
			msgs = append(msgs, "Notes: at most 1000 characters on one line")
		}
		if fd, err := time.Parse("2006-01-02", date); err != nil {
			msgs = append(msgs, "Filing Date: use a real date YYYY-MM-DD")
		} else if fd.After(s.now()) {
			msgs = append(msgs, "Filing Date: the filing date cannot be in the future")
		}
		mark, okY := bulkYes(r.get("Mark Filed"))
		if !okY {
			msgs = append(msgs, "Mark Filed must be Y or N")
		}
		filer := User{}
		if v := strings.ToLower(strings.TrimSpace(r.get("Filed By Email"))); v != "" {
			u, ok := byEmail[v]
			if !ok {
				msgs = append(msgs, "Filed By Email: choose a member of this organisation")
			}
			filer = u
		}
		if len(msgs) > 0 {
			c.fail(r, id, msgs...)
			return
		}
		cur, has := s.rwFiling(a.Org.ID, id)
		if has && (cur.State == "filed" || cur.State == "verified") {
			if cur.FilingDate == date && cur.Reference == ref {
				c.unchanged(r, id)
				return
			}
			c.fail(r, id, "the return is marked filed; reopen it to change the filing details")
			return
		}
		if mark && !rwHasAck(cur) {
			c.fail(r, id, "Acknowledgment PDF is required before marking as filed: attach it on the return's page, or set Mark Filed to N to save the details")
			return
		}
		state := cur.State
		if state == "" {
			state = "draft"
		}
		if mark {
			state = "filed"
		}
		changes := bulkDiff("filing_date", cur.FilingDate, date, "acknowledgement", cur.Reference, ref, "notes", cur.Notes, notes, "state", cur.State, state)
		if filer.ID != "" {
			changes = append(changes, bulkDiff("filed_by", cur.FiledBy, svcDisplayName(filer))...)
		}
		if has && len(changes) == 0 {
			c.unchanged(r, id)
			return
		}
		now := s.now()
		c.change(r, id, !has, changes, func(tx Repository) error {
			var out ReturnFiling
			err := tx.ServiceMutate(func(st *serviceState) error {
				k := rwKey(a.Org.ID, it.ID)
				f, ok := st.Filings[k]
				if !ok {
					f = ReturnFiling{OrgID: a.Org.ID, ReturnID: it.ID, State: "draft", Evidence: []ReturnEvidence{}, History: []CaseEvent{}}
				}
				f.LocationID, f.Period, f.Obligation, f.DueDate, f.ActCode = it.LocationID, it.Period, it.Obligation, it.DueDate, it.ActCode
				f.FilingDate, f.Reference, f.Notes = date, ref, notes
				if filer.ID != "" {
					f.FiledByID, f.FiledBy = filer.ID, svcDisplayName(filer)
				}
				kind, text := "save", "Saved the filing details (bulk upload)"
				if mark {
					if f.FiledBy == "" {
						f.FiledByID, f.FiledBy = a.User.ID, svcDisplayName(a.User)
					}
					f.State, kind, text = "filed", "mark_filed", "Marked as filed on "+date+" (bulk upload)"
				}
				f.History = append(f.History, CaseEvent{ID: newID("evt_"), At: now, Kind: kind, Side: "client", ActorID: a.User.ID, ActorName: svcDisplayName(a.User), Text: text})
				f.UpdatedAt = now
				st.Filings[k] = f
				out = f
				return nil
			})
			if err != nil {
				return err
			}
			status := map[string]string{"draft": "due", "ready": "prepared", "filed": "filed", "verified": "acknowledged"}[out.State]
			if status == "" {
				return nil
			}
			return tx.PutReturnStatus(ReturnStatus{ID: it.ID, OrgID: a.Org.ID, Status: status, Reference: out.Reference, Note: out.Notes, UpdatedBy: a.User.ID, UpdatedAt: now})
		})
	})
}

// ---------- missing-information answers ----------

func bulkInfoAnswersKind() *bulkKind {
	return &bulkKind{ID: "info_answers", Title: "Missing-information answers", Screen: "Requests (RUN09)", Cap: "collection.respond", ReadCap: "collection.read",
		Sheet: "Answers", MaxRows: 20000,
		Cols: []bulkCol{
			{Name: "Request ID", Req: true, Help: "From the request (download the template with your open requests filled in)."},
			{Name: "Employee Code", Req: true},
			{Name: "Field", Req: true, Help: "The requested field, e.g. emp.father_or_spouse."},
			{Name: "Period", Help: "Monthly fields only."},
			{Name: "Label", Help: "For reference only; not read."},
			{Name: "Value", Help: "Blank leaves the item unanswered.", Example: "Synthetic Parent"},
			{Name: "Submit", Help: "Y on any row submits that request once the file is saved; otherwise the answers are saved as a draft.", Example: "N"},
		},
		Notes:   []string{"Only the member a request is addressed to can answer it. Values are checked exactly as on the request screen."},
		Prefill: prefillBulkInfo,
		Plan:    planBulkInfoAnswers}
}

func prefillBulkInfo(s *Server, a *authCtx) ([][]string, error) {
	list, err := s.repo.ListInfoRequests(a.Org.ID)
	if err != nil {
		return nil, err
	}
	var rows [][]string
	for _, rq := range list {
		if rq.AssigneeID != a.User.ID || (rq.Status != "open" && rq.Status != "answered") {
			continue
		}
		for _, it := range rq.Items {
			rows = append(rows, []string{rq.ID, it.EmployeeCode, it.Field, it.Period, it.Label, it.Value, "N"})
		}
	}
	return rows, nil
}

func planBulkInfoAnswers(c *bulkCtx) error {
	s, a := c.s, c.a
	list, err := s.repo.ListInfoRequests(a.Org.ID)
	if err != nil {
		return fmt.Errorf("list requests: %w", err)
	}
	byID := map[string]InfoRequest{}
	for _, rq := range list {
		byID[rq.ID] = rq
	}
	type pending struct {
		vals   map[int]string
		submit bool
		on     bool
	}
	per := map[string]*pending{}
	err = c.each(func(r bulkRow) {
		rid, code, field, period := strings.TrimSpace(r.get("Request ID")), strings.TrimSpace(r.get("Employee Code")), strings.TrimSpace(r.get("Field")), strings.TrimSpace(r.get("Period"))
		key := rid + " / " + code + " / " + field
		rq, ok := byID[rid]
		if !ok {
			c.fail(r, key, "unknown request "+quote(rid))
			return
		}
		if rq.AssigneeID != a.User.ID {
			c.fail(r, key, "only the member the request is addressed to can answer it")
			return
		}
		if rq.Status != "open" && rq.Status != "answered" {
			c.fail(r, key, "this request is "+rq.Status)
			return
		}
		if !c.claim(r, key+"|"+period) {
			return
		}
		idx := -1
		for i, it := range rq.Items {
			if strings.EqualFold(it.EmployeeCode, code) && it.Field == field && it.Period == period {
				idx = i
			}
		}
		if idx < 0 {
			c.fail(r, key, "the request does not ask for this field for this employee")
			return
		}
		it := rq.Items[idx]
		sub, okY := bulkYes(r.get("Submit"))
		if !okY {
			c.fail(r, key, "Submit must be Y or N")
			return
		}
		v := ""
		if raw := strings.TrimSpace(r.get("Value")); raw != "" {
			f, _ := requestable(it.Field)
			x := r.cell("Value")
			if x.Numeric && f.Col.Kind == kDate {
				if d, ok := excelSerialDate(x.V); ok {
					x = xcell{V: d}
				}
			}
			var msg string
			v, msg = normCell(f.Col, xcell{V: strings.TrimSpace(x.V), Numeric: x.Numeric})
			if msg != "" {
				c.fail(r, key, msg)
				return
			}
			if it.Field == "emp.uan" && !uanRe(v) {
				c.fail(r, key, "UAN must be 12 digits")
				return
			}
		}
		p, ok := per[rid]
		if !ok {
			p = &pending{vals: map[int]string{}}
			per[rid] = p
		}
		p.submit = p.submit || sub
		changes := bulkDiff(it.Label, it.Value, v)
		if len(changes) == 0 && !(sub && rq.Status == "open") {
			c.unchanged(r, key)
			return
		}
		p.vals[idx] = v
		apply := func(Repository) error { return nil }
		if !p.on {
			p.on = true
			apply = func(tx Repository) error {
				now := s.now()
				_, err := tx.UpdateInfoRequest(a.Org.ID, rid, func(x *InfoRequest) error {
					if x.Status != "open" && x.Status != "answered" {
						return errf(http.StatusConflict, "request_closed", "request %s was decided meanwhile", rid)
					}
					for i, v := range p.vals {
						x.Items[i].Value = v
					}
					if p.submit && x.Status == "open" {
						n := 0
						for _, it := range x.Items {
							if it.Value != "" {
								n++
							}
						}
						if n == 0 {
							return errf(http.StatusUnprocessableEntity, "no_answers", "request %s: supply at least one value before submitting", rid)
						}
						x.Status, x.AnsweredBy, x.AnsweredAt = "answered", a.User.ID, &now
						x.History = append(x.History, ApprovalEvent{At: now, By: a.User.ID, Action: "answered", Note: fmt.Sprintf("%d of %d values supplied (bulk upload)", n, len(x.Items))})
					}
					return nil
				})
				return err
			}
		}
		if sub && rq.Status == "open" {
			changes = append(changes, "request: submitted")
		}
		c.change(r, key, false, changes, apply)
	})
	return err
}
