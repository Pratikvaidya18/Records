// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Register readiness ledger (workstream T). Built on the tailored-template
// requirement engine: for a dataset and a scope it states
//
//   applicable  the registers and returns that apply as per onboarding
//               (locations, establishment types, registrations, H's scope
//               overrides);
//   possible    the outputs whose required columns are all filled;
//   pending     the rest, grouped by the missing input ("designation blank
//               for 12 employees → Form XIII, Form T", "no accident data →
//               Form 30"), each group with its fix paths.
//
// Event registers (accidents, maternity, fines/advances, bonus) are pending
// until event rows exist or the client declares "none this period"; a
// declaration is stored with an evidence record. Answers given in MySpace
// become a new dataset version ("supplied in chat by <user>") through the
// same applyAnswers B's missing-information requests use. Each refresh is
// compared with the last one for the same scope: outputs that became
// possible are announced in the notifications centre and the conversation.
// Pending groups are offered to N's reminder calendar (readinessCalendar).

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"interim-registers/workforce"
)

// rlEventNouns names what an event sheet records, for prompts.
var rlEventNouns = map[string][2]string{
	"Accidents": {"accident", "accidents"}, "Maternity": {"maternity benefit case", "maternity benefit cases"},
	"Events": {"fine, damage deduction or advance", "fines, damage deductions or advances"}, "Bonus": {"bonus payment", "bonus payments"},
}

type rlItem struct {
	EmployeeCode string `json:"employee_code,omitempty"`
	EmployeeName string `json:"employee_name,omitempty"`
	LocationID   string `json:"location_id"`
	LocationName string `json:"location_name"`
	Period       string `json:"period,omitempty"`
}

type rlFix struct {
	Action string `json:"action"` // chat | request | declare_none | location | upload
	Label  string `json:"label"`
	Link   string `json:"link,omitempty"`
}

type rlGroup struct {
	ID          string   `json:"id"`
	Kind        string   `json:"kind"` // missing_column | no_event_data | location_record
	Title       string   `json:"title"`
	Sheet       string   `json:"sheet"`
	Column      string   `json:"column,omitempty"`
	Label       string   `json:"label"`
	Binding     string   `json:"binding,omitempty"`
	InputKind   string   `json:"input_kind,omitempty"`
	Enum        []string `json:"enum,omitempty"`
	Suggestions []string `json:"suggestions,omitempty"`
	Unit        string   `json:"unit"`
	Blank       int      `json:"blank"`
	Forms       []string `json:"forms"`
	FormatIDs   []string `json:"format_ids"`
	Items       []rlItem `json:"items"`
	Requestable bool     `json:"requestable"`
	Fixes       []rlFix  `json:"fixes"`
	FirstSeen   string   `json:"first_seen,omitempty"`
}

type rlOutput struct {
	FormatID    string   `json:"format_id"`
	Label       string   `json:"label"`
	Title       string   `json:"title"`
	Kind        string   `json:"kind"`
	LocationIDs []string `json:"location_ids"`
	Blocking    []string `json:"blocking,omitempty"` // group ids
}

// rlDeclaration records "none this period" for an event sheet at a location.
type rlDeclaration struct {
	ID         string    `json:"id"`
	Sheet      string    `json:"sheet"`
	LocationID string    `json:"location_id"`
	Period     string    `json:"period"`
	By         string    `json:"by"`
	ByName     string    `json:"by_name"`
	At         time.Time `json:"at"`
	EvidenceID string    `json:"evidence_id"`
}

type rlSnapshot struct {
	DatasetID string            `json:"dataset_id"`
	Possible  []string          `json:"possible"`
	Labels    map[string]string `json:"labels"`
	Groups    map[string]string `json:"groups"` // group id → first seen (YYYY-MM-DD)
	GroupInfo map[string]string `json:"group_info"`
	Location  []string          `json:"location_ids"`
	At        time.Time         `json:"at"`
}

type rlState struct {
	Declarations []rlDeclaration       `json:"declarations"`
	Snapshots    map[string]rlSnapshot `json:"snapshots"`
}

type rlLedger struct {
	DatasetID     string          `json:"dataset_id"`
	DatasetName   string          `json:"dataset_name"`
	Provenance    string          `json:"provenance,omitempty"`
	Scope         tplScopeIn      `json:"scope"`
	Applicable    map[string]int  `json:"applicable"`
	Possible      []rlOutput      `json:"possible"`
	Pending       []rlOutput      `json:"pending"`
	Groups        []rlGroup       `json:"groups"`
	Counts        map[string]int  `json:"counts"`
	NewlyPossible []rlOutput      `json:"newly_possible"`
	Declarations  []rlDeclaration `json:"declarations"`
	Locations     []rlItem        `json:"locations"`
	req           *tplRequirements
	scopeKey      string
}

// ---------- store (DATA_DIR/readiness/<org>.json) ----------

var rlMu sync.Mutex

func (s *Server) rlPath(orgID string) string {
	return filepath.Join(s.cfg.DataDir, "readiness", sanitizeName(orgID)+".json")
}

func (s *Server) rlRead(orgID string) rlState {
	st := rlState{Snapshots: map[string]rlSnapshot{}}
	b, err := os.ReadFile(s.rlPath(orgID))
	if err == nil {
		_ = json.Unmarshal(b, &st)
	}
	if st.Snapshots == nil {
		st.Snapshots = map[string]rlSnapshot{}
	}
	return st
}

func (s *Server) rlMutate(orgID string, fn func(st *rlState)) error {
	rlMu.Lock()
	defer rlMu.Unlock()
	st := s.rlRead(orgID)
	fn(&st)
	b, err := json.Marshal(st)
	if err != nil {
		return fmt.Errorf("encode readiness state: %w", err)
	}
	p := s.rlPath(orgID)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return fmt.Errorf("readiness dir: %w", err)
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return fmt.Errorf("write readiness state: %w", err)
	}
	return os.Rename(tmp, p)
}

// ---------- computation ----------

func rlScopeKey(in tplScopeIn) string {
	locs := append([]string(nil), in.LocationIDs...)
	sort.Strings(locs)
	acts := append([]string(nil), in.ActCodes...)
	sort.Strings(acts)
	return strings.Join([]string{in.EntityID, strings.Join(locs, ","), in.PeriodFrom, in.PeriodTo, strings.Join(acts, ","), in.Inspection, in.Preset, in.Tier}, "|")
}

// rlBinding is the canonical binding of an Employees or Monthly column.
func rlBinding(sheet, col string) string {
	switch {
	case sheet == "Employees":
		return "emp." + col
	case sheet == "Monthly" && strings.HasPrefix(col, "earn_"):
		return "earn." + strings.TrimPrefix(col, "earn_")
	case sheet == "Monthly" && strings.HasPrefix(col, "deduct_"):
		return "deduct." + strings.TrimPrefix(col, "deduct_")
	case sheet == "Monthly":
		return "month." + col
	}
	return ""
}

type rlRow map[string]string

func rlRows(ds workforce.Dataset, locs []workforce.Location) map[string][]rlRow {
	out := map[string][]rlRow{}
	for _, sh := range datasetToSheets(ds, locs) {
		if len(sh.Rows) == 0 {
			continue
		}
		for _, r := range sh.Rows[1:] {
			m := rlRow{}
			for i, h := range sh.Rows[0] {
				if i < len(r) {
					m[h] = r[i]
				}
			}
			out[sh.Name] = append(out[sh.Name], m)
		}
	}
	return out
}

// rlEventSheet returns the event sheet an output mainly reads, or "" when
// most of its columns come from the regular sheets.
func rlEventSheet(req *tplRequirements, f tplForm) string {
	byEvent := map[string]int{}
	other := 0
	for _, k := range f.Columns {
		fl := req.byKey[k]
		if fl == nil || fl.Key {
			continue
		}
		if tplEventSheets[fl.Sheet] != "" {
			byEvent[fl.Sheet]++
		} else if fl.Sheet != "Locations" {
			other++
		}
	}
	best, n := "", 0
	for sh, c := range byEvent {
		if c > n || c == n && sh < best {
			best, n = sh, c
		}
	}
	if n == 0 || n < other {
		return ""
	}
	return best
}

func (s *Server) rlCompute(a *authCtx, in tplScopeIn, ds workforce.Dataset) (*rlLedger, *apiError) {
	if in.Period == "" && in.PeriodFrom == "" && len(ds.Periods) > 0 {
		ps := append([]string(nil), ds.Periods...)
		sort.Strings(ps)
		in.PeriodFrom, in.PeriodTo = ps[0], ps[len(ps)-1]
	}
	req, e := s.tplRequirementsFor(a, in)
	if e != nil {
		return nil, e
	}
	st := s.rlRead(a.Org.ID)
	rows := rlRows(ds, req.locs)
	periods := periodsBetween(req.Scope.PeriodFrom, req.Scope.PeriodTo)
	inPeriod := map[string]bool{}
	for _, p := range periods {
		inPeriod[p] = true
	}
	locName, locByName := map[string]string{}, map[string]string{}
	for _, l := range req.locs {
		locName[l.ID], locByName[l.Name] = l.Name, l.ID
	}
	empName := map[string]string{}
	for _, e := range rows["Employees"] {
		empName[e["employee_code"]] = e["name"]
	}
	declared := map[string]bool{}
	for _, d := range st.Declarations {
		declared[d.Sheet+"|"+d.LocationID+"|"+d.Period] = true
	}
	groups := map[string]*rlGroup{}
	seenItem := map[string]bool{}
	group := func(id, kind, sheet, col string, fl *tplField) *rlGroup {
		g := groups[id]
		if g == nil {
			g = &rlGroup{ID: id, Kind: kind, Sheet: sheet, Column: col, Forms: []string{}, FormatIDs: []string{}, Items: []rlItem{}, Fixes: []rlFix{}}
			if fl != nil {
				g.Label = fl.Label
			}
			groups[id] = g
		}
		return g
	}
	addItem := func(g *rlGroup, it rlItem) {
		k := g.ID + "|" + it.EmployeeCode + "|" + it.LocationID + "|" + it.Period
		if !seenItem[k] {
			seenItem[k] = true
			g.Items = append(g.Items, it)
		}
	}
	blocking := map[string][]string{}
	block := func(f tplForm, g *rlGroup) {
		g.Forms = tplAppend(g.Forms, f.Label)
		g.FormatIDs = tplAppend(g.FormatIDs, f.FormatID)
		blocking[f.FormatID] = tplAppend(blocking[f.FormatID], g.ID)
	}
	for _, f := range req.Forms {
		at := map[string]bool{}
		for _, id := range f.Locations {
			at[locName[id]] = true
		}
		var monthRows, attRows []rlRow
		active := map[string]bool{}
		for _, m := range rows["Monthly"] {
			if at[m["location_name"]] && inPeriod[m["period"]] {
				monthRows = append(monthRows, m)
				active[m["employee_code"]] = true
			}
		}
		for _, m := range rows["Attendance"] {
			if at[m["location_name"]] && inPeriod[m["period"]] {
				attRows = append(attRows, m)
			}
		}
		var emps []rlRow
		for _, e := range rows["Employees"] {
			if active[e["employee_code"]] {
				emps = append(emps, e)
			}
		}
		for _, key := range f.Columns {
			fl := req.byKey[key]
			if fl == nil || fl.Class != "required" || fl.Key {
				continue
			}
			switch fl.Sheet {
			case "Employees", "Monthly":
				pool := emps
				if fl.Sheet == "Monthly" {
					pool = monthRows
				}
				var g *rlGroup
				for _, r := range pool {
					if strings.TrimSpace(r[fl.Column]) != "" {
						continue
					}
					if g == nil {
						g = group("col:"+key, "missing_column", fl.Sheet, fl.Column, fl)
						block(f, g)
					}
					lid := locByName[r["location_name"]]
					it := rlItem{EmployeeCode: r["employee_code"], EmployeeName: empName[r["employee_code"]], LocationID: lid, LocationName: r["location_name"]}
					if fl.Sheet == "Monthly" {
						it.Period = r["period"]
					}
					addItem(g, it)
				}
			case "Attendance":
				var g *rlGroup
				for _, r := range attRows {
					day := 0
					_, _ = fmt.Sscanf(strings.TrimLeft(fl.Column, "dt"), "%d", &day)
					if day > daysInPeriod(r["period"]) || strings.TrimSpace(r[fl.Column]) != "" {
						continue
					}
					if g == nil {
						g = group("col:Attendance."+fl.Column[:1], "missing_column", "Attendance", fl.Column[:1]+"1..31", fl)
						g.Label = map[string]string{"d": "Daily attendance", "t": "Daily time in and out"}[fl.Column[:1]]
						block(f, g)
					}
					addItem(g, rlItem{EmployeeCode: r["employee_code"], EmployeeName: empName[r["employee_code"]], LocationID: locByName[r["location_name"]],
						LocationName: r["location_name"], Period: r["period"]})
				}
			case "Locations":
				for _, l := range req.locs {
					if at[l.Name] && tplLocValue(l, fl.Column) == "" {
						g := group("loc:"+fl.Column, "location_record", "Locations", fl.Column, fl)
						block(f, g)
						addItem(g, rlItem{LocationID: l.ID, LocationName: l.Name})
					}
				}
			}
		}
		// event registers: rows, or a "none this period" declaration
		if sheet := rlEventSheet(req, f); sheet != "" {
			for _, lid := range f.Locations {
				for _, p := range periods {
					has := false
					for _, r := range rows[sheet] {
						if r["location_name"] == locName[lid] && (r["period"] == p || sheet == "Bonus" && inPeriod[r["period"]]) {
							has = true
							break
						}
					}
					if has || declared[sheet+"|"+lid+"|"+p] {
						continue
					}
					g := group("event:"+sheet, "no_event_data", sheet, "", nil)
					g.Label = "No " + rlEventNouns[sheet][1] + " recorded"
					block(f, g)
					addItem(g, rlItem{LocationID: lid, LocationName: locName[lid], Period: p})
				}
			}
		}
	}
	// applicable layouts not yet bound to data: pending on Karma, not on the client
	unboundKind := map[string]string{}
	for _, u := range req.Unbound {
		g := group("layout:unbound", "layout_unbound", "", "", nil)
		g.Label = "Layout not yet bound to data"
		if !contains(g.FormatIDs, u.FormatID) {
			g.Forms = append(g.Forms, u.Label)
			g.FormatIDs = append(g.FormatIDs, u.FormatID)
		}
		blocking[u.FormatID] = tplAppend(blocking[u.FormatID], g.ID)
		addItem(g, rlItem{LocationID: u.LocationID, LocationName: locName[u.LocationID]})
		if ent, ok := s.libFor(a.Org.ID).Get(u.FormatID); ok {
			unboundKind[u.FormatID] = ent.Kind + "\x00" + ent.Title
		}
	}
	led := &rlLedger{DatasetID: ds.ID, DatasetName: ds.Name, Provenance: ds.Provenance, Scope: req.Scope, req: req, scopeKey: rlScopeKey(req.Scope),
		Applicable: map[string]int{"registers": 0, "returns": 0}, Possible: []rlOutput{}, Pending: []rlOutput{}, Groups: []rlGroup{}, NewlyPossible: []rlOutput{},
		Declarations: []rlDeclaration{}}
	for _, l := range req.locs {
		led.Locations = append(led.Locations, rlItem{LocationID: l.ID, LocationName: l.Name})
	}
	possible := map[string]bool{}
	for _, f := range req.Forms {
		kind := "registers"
		if f.Kind == "return" {
			kind = "returns"
		}
		led.Applicable[kind]++
		o := rlOutput{FormatID: f.FormatID, Label: f.Label, Title: f.Title, Kind: f.Kind, LocationIDs: f.Locations, Blocking: blocking[f.FormatID]}
		if len(o.Blocking) == 0 {
			led.Possible = append(led.Possible, o)
			possible[f.FormatID] = true
		} else {
			led.Pending = append(led.Pending, o)
		}
	}
	if g := groups["layout:unbound"]; g != nil {
		for i, id := range g.FormatIDs {
			kind, title, _ := strings.Cut(unboundKind[id], "\x00")
			o := rlOutput{FormatID: id, Label: g.Forms[i], Title: title, Kind: kind, LocationIDs: []string{}, Blocking: []string{g.ID}}
			for _, u := range req.Unbound {
				if u.FormatID == id {
					o.LocationIDs = tplAppend(o.LocationIDs, u.LocationID)
				}
			}
			if kind == "return" {
				led.Applicable["returns"]++
			} else {
				led.Applicable["registers"]++
			}
			led.Pending = append(led.Pending, o)
		}
	}
	prev, hadPrev := st.Snapshots[led.scopeKey]
	for _, g := range groups {
		s.rlFinishGroup(a.Org.ID, g, rows, ds.ID, prev.Groups[g.ID])
		led.Groups = append(led.Groups, *g)
	}
	sort.SliceStable(led.Groups, func(i, j int) bool {
		if len(led.Groups[i].Forms) != len(led.Groups[j].Forms) {
			return len(led.Groups[i].Forms) > len(led.Groups[j].Forms)
		}
		return led.Groups[i].ID < led.Groups[j].ID
	})
	if hadPrev {
		was := map[string]bool{}
		for _, id := range prev.Possible {
			was[id] = true
		}
		for _, o := range led.Possible {
			if !was[o.FormatID] {
				led.NewlyPossible = append(led.NewlyPossible, o)
			}
		}
	}
	scopeLocs := map[string]bool{}
	for _, l := range req.locs {
		scopeLocs[l.ID] = true
	}
	for _, d := range st.Declarations {
		if scopeLocs[d.LocationID] && inPeriod[d.Period] {
			led.Declarations = append(led.Declarations, d)
		}
	}
	poss := func(kind string) int {
		n := 0
		for _, o := range led.Possible {
			if (o.Kind == "return") == (kind == "returns") {
				n++
			}
		}
		return n
	}
	led.Counts = map[string]int{"applicable": len(led.Possible) + len(led.Pending), "possible": len(led.Possible), "pending": len(led.Pending), "groups": len(led.Groups),
		"possible_registers": poss("registers"), "possible_returns": poss("returns"), "newly_possible": len(led.NewlyPossible)}
	return led, nil
}

// rlFinishGroup fills the group's title, input hints and fix paths.
func (s *Server) rlFinishGroup(orgID string, g *rlGroup, rows map[string][]rlRow, dsID, firstSeen string) {
	g.Blank = len(g.Items)
	g.FirstSeen = firstSeen
	if g.FirstSeen == "" {
		g.FirstSeen = s.now().Format("2006-01-02")
	}
	data := "/records/workspace/data?dataset=" + dsID
	switch g.Kind {
	case "missing_column":
		g.Unit = "employees"
		if g.Sheet != "Employees" {
			g.Unit = "month rows"
		}
		g.Title = fmt.Sprintf("%s blank for %d %s", g.Column, g.Blank, g.Unit)
		if g.Sheet == "Attendance" {
			g.Title = fmt.Sprintf("%s missing for %d month rows", strings.ToLower(g.Label), g.Blank)
		}
		g.Binding = rlBinding(g.Sheet, g.Column)
		if f, ok := requestable(g.Binding); ok && g.Binding != "" {
			g.Requestable = true
			g.InputKind = kindName(f.Col)
			if f.Col.Kind == kEnum {
				g.Enum = f.Col.Enum
			}
			seen := map[string]bool{}
			for _, r := range rows[g.Sheet] {
				if v := strings.TrimSpace(r[g.Column]); v != "" && !seen[v] && len(g.Suggestions) < 30 {
					seen[v] = true
					g.Suggestions = append(g.Suggestions, v)
				}
			}
			if len(g.Suggestions) == 0 {
				g.Suggestions = s.rlOrgSuggestions(orgID, g.Sheet, g.Column)
			}
			sort.Strings(g.Suggestions)
			g.Fixes = append(g.Fixes, rlFix{Action: "chat", Label: "Answer in MySpace", Link: "/myspace/records?complete=" + dsID},
				rlFix{Action: "request", Label: "Send a request"})
		}
		g.Fixes = append(g.Fixes, rlFix{Action: "upload", Label: "Upload a corrected file", Link: "/records/workspace/data"})
	case "location_record":
		g.Unit = "locations"
		g.Title = fmt.Sprintf("%s not recorded for %d location(s)", g.Column, g.Blank)
		link := "/records/workspace/locations"
		if len(g.Items) == 1 {
			link += "/" + g.Items[0].LocationID
		}
		g.Fixes = append(g.Fixes, rlFix{Action: "location", Label: "Complete the location record", Link: link})
	case "layout_unbound":
		g.Unit = "outputs"
		g.Title = fmt.Sprintf("%d layout(s) not yet bound to data in the register builder", len(g.FormatIDs))
		g.Fixes = append(g.Fixes, rlFix{Action: "karma", Label: "Karma binds the layout (nothing to fill)", Link: "/records/workspace/service"})
	case "no_event_data":
		g.Unit = "location-months"
		g.Title = fmt.Sprintf("no %s data for %d location-month(s)", strings.ToLower(strings.TrimSuffix(rlEventNouns[g.Sheet][0], " case")), g.Blank)
		g.Fixes = append(g.Fixes, rlFix{Action: "declare_none", Label: "None this period"},
			rlFix{Action: "upload", Label: "Fill only if it happened: upload the " + g.Sheet + " sheet", Link: data})
	}
}

// rlOrgSuggestions offers values the organisation already uses for a
// column (its five most recent datasets), so a chat answer can be picked.
func (s *Server) rlOrgSuggestions(orgID, sheet, col string) []string {
	list, err := s.repo.ListDatasets(orgID)
	if err != nil {
		return nil
	}
	sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt.After(list[j].CreatedAt) })
	seen := map[string]bool{}
	var out []string
	for i, d := range list {
		if i >= 5 || len(out) >= 30 {
			break
		}
		for _, e := range d.Employees {
			if sheet != "Employees" {
				break
			}
			if v := strings.TrimSpace(structValues(e)[col]); v != "" && !seen[v] && len(out) < 30 {
				seen[v] = true
				out = append(out, v)
			}
		}
	}
	return out
}

// rlRefresh computes the ledger, stores it as the scope's latest snapshot
// and announces outputs that became possible.
func (s *Server) rlRefresh(a *authCtx, in tplScopeIn, ds workforce.Dataset, announce bool) (*rlLedger, *apiError) {
	led, e := s.rlCompute(a, in, ds)
	if e != nil {
		return nil, e
	}
	err := s.rlMutate(a.Org.ID, func(st *rlState) {
		snap := rlSnapshot{DatasetID: ds.ID, Labels: map[string]string{}, Groups: map[string]string{}, GroupInfo: map[string]string{}, At: s.now()}
		for _, o := range led.Possible {
			snap.Possible = append(snap.Possible, o.FormatID)
			snap.Labels[o.FormatID] = o.Label
		}
		for _, g := range led.Groups {
			snap.Groups[g.ID] = g.FirstSeen
			snap.GroupInfo[g.ID] = g.Title + " → " + strings.Join(g.Forms, ", ")
		}
		for _, l := range led.Locations {
			snap.Location = append(snap.Location, l.LocationID)
		}
		st.Snapshots[led.scopeKey] = snap
	})
	if err != nil {
		return nil, errf(http.StatusInternalServerError, "storage", "readiness could not be stored")
	}
	if announce && len(led.NewlyPossible) > 0 {
		s.rlAnnounce(a, led)
	}
	return led, nil
}

func rlUnlockText(led *rlLedger) string {
	var names []string
	for _, o := range led.NewlyPossible {
		names = append(names, o.Label)
	}
	n := len(names)
	word := "registers are"
	if n == 1 {
		word = "register is"
	}
	return fmt.Sprintf("%d more %s now possible: %s.", n, word, strings.Join(names, ", "))
}

func (s *Server) rlAnnounce(a *authCtx, led *rlLedger) {
	text := rlUnlockText(led)
	s.notify(a.Org.ID, "readiness", truncate(text, 160), "Dataset "+led.DatasetName, "/records/workspace/data?dataset="+led.DatasetID)
	card, _ := json.Marshal(map[string]any{"type": "readiness_unlock", "dataset_id": led.DatasetID, "newly_possible": led.NewlyPossible})
	_ = s.repo.AppendChat(ChatMessage{ID: newID("msg_"), OrgID: a.Org.ID, UserID: a.User.ID, Role: "assistant", Text: text, Card: card, CreatedAt: s.now()}, chatKeep)
}

// ---------- conversational completion ----------

type rlQuestion struct {
	GroupID     string   `json:"group_id"`
	Kind        string   `json:"kind"` // fill | yes_no
	Prompt      string   `json:"prompt"`
	Sheet       string   `json:"sheet"`
	Column      string   `json:"column,omitempty"`
	Label       string   `json:"label"`
	InputKind   string   `json:"input_kind,omitempty"`
	Enum        []string `json:"enum,omitempty"`
	Suggestions []string `json:"suggestions,omitempty"`
	LocationID  string   `json:"location_id"`
	Location    string   `json:"location"`
	Period      string   `json:"period,omitempty"`
	Items       []rlItem `json:"items"`
	Forms       []string `json:"forms"`
	Remaining   int      `json:"remaining_groups"`
}

const rlQuestionMax = 25

// rlCategorical are columns where one value often fits a whole group, so the
// question offers the organisation's existing values as a list.
var rlCategorical = map[string]bool{"designation": true, "department": true, "skill_category": true, "nature": true, "engaged_via": true,
	"contractor": true, "nature_of_work": true, "gender": true, "nationality": true, "wage_period_kind": true, "payment_mode": true, "rate_basis": true}

// rlNextQuestion asks for one small group: one column at one location (at
// most 25 rows), or one yes/no about events at one location and month.
func rlNextQuestion(led *rlLedger, skip map[string]bool) *rlQuestion {
	n := 0
	for _, g := range led.Groups {
		if g.Requestable || g.Kind == "no_event_data" {
			n++
		}
	}
	for _, g := range led.Groups {
		if skip[g.ID] || !(g.Requestable || g.Kind == "no_event_data") || len(g.Items) == 0 {
			continue
		}
		first := g.Items[0]
		q := &rlQuestion{GroupID: g.ID, Sheet: g.Sheet, Column: g.Column, Label: g.Label, InputKind: g.InputKind, Enum: g.Enum, Suggestions: g.Suggestions,
			LocationID: first.LocationID, Location: first.LocationName, Forms: g.Forms, Remaining: n, Items: []rlItem{}}
		if g.Kind == "no_event_data" {
			q.Kind, q.Period = "yes_no", first.Period
			q.Items = append(q.Items, first)
			q.Prompt = fmt.Sprintf("Any %s at %s in %s? Yes or No.", rlEventNouns[g.Sheet][1], first.LocationName, rlMonthWords(first.Period))
			return q
		}
		q.Kind = "fill"
		for _, it := range g.Items {
			if it.LocationID == first.LocationID && len(q.Items) < rlQuestionMax {
				q.Items = append(q.Items, it)
			}
		}
		who := "employees"
		if len(q.Items) == 1 {
			who = "employee"
		}
		switch {
		case g.Column == "contractor":
			q.Prompt = fmt.Sprintf("Contractor for these %d workers at %s?", len(q.Items), first.LocationName)
		case len(g.Enum) > 0 || len(g.Suggestions) > 0 && rlCategorical[g.Column]:
			q.Prompt = fmt.Sprintf("For %d %s at %s I need %s — pick from the list or type it.", len(q.Items), who, first.LocationName, g.Column)
		default:
			q.Prompt = fmt.Sprintf("For %d %s at %s I need %s.", len(q.Items), who, first.LocationName, g.Column)
		}
		return q
	}
	return nil
}

func rlMonthWords(p string) string {
	t, err := time.Parse("2006-01", p)
	if err != nil {
		return p
	}
	return t.Format("January 2006")
}

type rlAnswer struct {
	EmployeeCode string `json:"employee_code"`
	LocationID   string `json:"location_id"`
	Period       string `json:"period"`
	Value        string `json:"value"`
}

// rlApplyChat writes chat answers as a new dataset version.
func (s *Server) rlApplyChat(a *authCtx, ds workforce.Dataset, g rlGroup, answers []rlAnswer) (workforce.Dataset, *apiError) {
	f, ok := requestable(g.Binding)
	if !ok || !g.Requestable {
		return ds, errf(http.StatusBadRequest, "not_answerable", "this item cannot be answered in chat")
	}
	allowed := map[string]bool{}
	for _, it := range g.Items {
		allowed[it.EmployeeCode+"|"+it.LocationID+"|"+it.Period] = true
	}
	rq := InfoRequest{ID: newID("chat_")}
	for _, ans := range answers {
		v := strings.TrimSpace(ans.Value)
		if v == "" {
			continue
		}
		if !f.Month {
			ans.Period = ""
		}
		if !allowed[ans.EmployeeCode+"|"+ans.LocationID+"|"+ans.Period] {
			return ds, errf(http.StatusBadRequest, "not_pending", "%s is not pending for %s", g.Column, ans.EmployeeCode)
		}
		norm, msg := normCell(f.Col, xcell{V: v})
		if msg != "" {
			return ds, errf(http.StatusUnprocessableEntity, "invalid_value", "%s for %s: %s", g.Column, ans.EmployeeCode, msg)
		}
		rq.Items = append(rq.Items, InfoRequestItem{Field: g.Binding, EmployeeCode: ans.EmployeeCode, LocationID: ans.LocationID, Period: ans.Period, Value: norm})
	}
	if len(rq.Items) == 0 {
		return ds, errf(http.StatusBadRequest, "no_answers", "no values were supplied")
	}
	if len(rq.Items) > 500 {
		return ds, errf(http.StatusBadRequest, "too_many", "at most 500 values per answer")
	}
	v, n := applyAnswers(ds, rq)
	if n == 0 {
		return ds, errf(http.StatusUnprocessableEntity, "no_answers", "no value could be applied")
	}
	v.ID, v.CreatedAt, v.ParentID = newID("ds_"), s.now(), ds.ID
	v.Provenance = "supplied in chat by " + a.User.Name
	v.Name = truncate(ds.Name+" · v"+fmt.Sprint(datasetVersionNumber(s, a.Org.ID, ds)+1)+" (chat)", 160)
	v.SourceHash = "sha256:" + bHashParts("dataset-version-chat-v1", ds.SourceHash, rq.ID, a.User.ID)
	for i := range v.Months {
		v.Months[i].Source = strings.ReplaceAll(v.Months[i].Source, "supplied via request "+rq.ID, "supplied in chat by "+a.User.Name)
	}
	if err := s.repo.PutDataset(v); err != nil {
		return ds, repoErr(err)
	}
	return v, nil
}

// rlDeclareNone stores "none this period" for the given location-months,
// with an evidence record holding the declaration.
func (s *Server) rlDeclareNone(a *authCtx, sheet string, items []rlItem) ([]rlDeclaration, *apiError) {
	if len(items) == 0 {
		return nil, errf(http.StatusBadRequest, "nothing_to_declare", "nothing is pending for this sheet")
	}
	now := s.now()
	var out []rlDeclaration
	for _, it := range items {
		text := fmt.Sprintf("Declaration: no %s at %s in %s. Declared by %s on %s in ComplyMgmt.ai Records.",
			rlEventNouns[sheet][1], it.LocationName, rlMonthWords(it.Period), a.User.Name, now.Format("2006-01-02 15:04 MST"))
		data, err := writeXLSX([]xlsxSheet{{Name: "Declaration", Rows: [][]string{{"Declaration"}, {text}, {"Sheet", sheet}, {"Location", it.LocationName},
			{"Period", it.Period}, {"Declared by", a.User.Name}, {"Declared at", now.Format(time.RFC3339)}}, Bold: 1}})
		if err != nil {
			return nil, errf(http.StatusInternalServerError, "internal", "declaration could not be written")
		}
		ev := RecordEvidence{ID: newID("evd_"), OrgID: a.Org.ID, SubjectType: "declaration", SubjectKey: "none|" + sheet + "|" + it.LocationID + "|" + it.Period,
			LocationID: it.LocationID, Version: 1, FileName: sanitizeName("declaration-none-" + strings.ToLower(sheet) + "-" + it.Period + ".xlsx"),
			ContentType: "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", Kind: "xlsx", Size: int64(len(data)), SHA256: sha256Hex(data),
			EvidenceType: "other", Notes: text, ScanResult: "clean: generated by Records", UploadedBy: a.User.Name, UploadedAt: now}
		if err := s.hPutEvidenceBytes(a.Org.ID, ev.ID, data); err != nil {
			return nil, errf(http.StatusInternalServerError, "storage", "the declaration could not be stored")
		}
		if err := s.repo.PutRecordEvidence(ev); err != nil {
			return nil, repoErr(err)
		}
		out = append(out, rlDeclaration{ID: newID("dcl_"), Sheet: sheet, LocationID: it.LocationID, Period: it.Period, By: a.User.ID, ByName: a.User.Name, At: now, EvidenceID: ev.ID})
	}
	if err := s.rlMutate(a.Org.ID, func(st *rlState) { st.Declarations = append(st.Declarations, out...) }); err != nil {
		return nil, errf(http.StatusInternalServerError, "storage", "the declaration could not be stored")
	}
	s.auditSystem(a.Org.ID, "readiness.declare_none", sheet, fmt.Sprintf("%d location-month(s) declared by %s", len(out), a.User.Name))
	return out, nil
}

// ---------- reminders (N's calendar) ----------

// readinessCalendar lists pending readiness groups as "missing information"
// calendar items for N's reminder rules: due seven days after the group was
// first seen. Groups already sent as a request are chased through the
// request itself.
func (s *Server) readinessCalendar(orgID string, inWindow func(string) bool, today string) []CalendarItem {
	st := s.rlRead(orgID)
	var out []CalendarItem
	seen := map[string]bool{}
	for _, snap := range st.Snapshots {
		for id, first := range snap.Groups {
			key := snap.DatasetID + "|" + id
			if seen[key] {
				continue
			}
			seen[key] = true
			t, err := time.Parse("2006-01-02", first)
			if err != nil {
				continue
			}
			due := t.AddDate(0, 0, 7).Format("2006-01-02")
			if !inWindow(due) && due >= today {
				continue
			}
			it := CalendarItem{ID: "rdy:" + snap.DatasetID + ":" + id, Kind: "missing_data", Title: "Pending input: " + truncate(snap.GroupInfo[id], 140),
				DueDate: due, State: "pending", Recurrence: "once", Link: "/records/workspace/data?dataset=" + snap.DatasetID, Source: "Register readiness",
				LocationIDs: snap.Location}
			if len(snap.Location) == 1 {
				it.LocationID = snap.Location[0]
			}
			out = append(out, it)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// ---------- HTTP ----------

func (s *Server) registerReadinessRoutes() {
	rt := s.router
	rt.addCap("GET", "/readiness/ledger", "source.read", s.rlHandleLedger)
	rt.addCap("POST", "/readiness/refresh", "source.write", s.rlHandleRefresh)
	rt.addCap("GET", "/readiness/question", "source.read", s.rlHandleQuestion)
	rt.addCap("POST", "/readiness/answers", "source.write", s.rlHandleAnswers)
	rt.addCap("POST", "/readiness/declarations", "source.write", s.rlHandleDeclare)
	rt.addCap("POST", "/readiness/requests", "collection.write", s.rlHandleRequest)
}

type rlBody struct {
	tplScopeIn
	GroupID    string     `json:"group_id,omitempty"`
	Answers    []rlAnswer `json:"answers,omitempty"`
	Items      []rlItem   `json:"items,omitempty"`
	AssigneeID string     `json:"assignee_id,omitempty"`
	DueDate    string     `json:"due_date,omitempty"`
	Message    string     `json:"message,omitempty"`
	Skip       []string   `json:"skip,omitempty"`
}

func (s *Server) rlDataset(a *authCtx, id string) (workforce.Dataset, *apiError) {
	if id == "" {
		list, err := s.repo.ListDatasets(a.Org.ID)
		if err != nil {
			return workforce.Dataset{}, repoErr(err)
		}
		var latest workforce.Dataset
		for _, d := range list {
			if latest.ID == "" || d.CreatedAt.After(latest.CreatedAt) {
				latest = d
			}
		}
		if latest.ID == "" {
			return latest, errf(http.StatusUnprocessableEntity, "no_dataset", "upload data first")
		}
		id = latest.ID
	}
	ds, err := s.repo.Dataset(a.Org.ID, id)
	if err != nil {
		return ds, repoErr(err)
	}
	return ds, nil
}

func (s *Server) rlHandleLedger(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	in, _, e := tplScopeFromQuery(r)
	if e != nil {
		return e
	}
	in.DatasetID = r.URL.Query().Get("dataset_id")
	ds, e := s.rlDataset(a, in.DatasetID)
	if e != nil {
		return e
	}
	led, e := s.rlCompute(a, in, ds)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, led)
	return nil
}

func (s *Server) rlReadBody(r *http.Request, a *authCtx) (rlBody, workforce.Dataset, *apiError) {
	var b rlBody
	if e := decodeJSON(r, &b); e != nil {
		return b, workforce.Dataset{}, e
	}
	ds, e := s.rlDataset(a, b.DatasetID)
	return b, ds, e
}

func (s *Server) rlHandleRefresh(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	b, ds, e := s.rlReadBody(r, a)
	if e != nil {
		return e
	}
	led, e := s.rlRefresh(a, b.tplScopeIn, ds, true)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, led)
	return nil
}

func (s *Server) rlHandleQuestion(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	in, _, e := tplScopeFromQuery(r)
	if e != nil {
		return e
	}
	ds, e := s.rlDataset(a, r.URL.Query().Get("dataset_id"))
	if e != nil {
		return e
	}
	led, e := s.rlCompute(a, in, ds)
	if e != nil {
		return e
	}
	skip := map[string]bool{}
	for _, id := range strings.Split(r.URL.Query().Get("skip"), ",") {
		skip[strings.TrimSpace(id)] = true
	}
	writeJSON(w, http.StatusOK, map[string]any{"dataset_id": ds.ID, "question": rlNextQuestion(led, skip), "counts": led.Counts, "applicable": led.Applicable})
	return nil
}

func rlFindGroup(led *rlLedger, id string) (rlGroup, *apiError) {
	for _, g := range led.Groups {
		if g.ID == id {
			return g, nil
		}
	}
	return rlGroup{}, errf(http.StatusConflict, "not_pending", "this item is no longer pending; reload the ledger")
}

func (s *Server) rlHandleAnswers(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	b, ds, e := s.rlReadBody(r, a)
	if e != nil {
		return e
	}
	before, e := s.rlRefresh(a, b.tplScopeIn, ds, false)
	if e != nil {
		return e
	}
	g, e := rlFindGroup(before, b.GroupID)
	if e != nil {
		return e
	}
	nds, e := s.rlApplyChat(a, ds, g, b.Answers)
	if e != nil {
		return e
	}
	led, e := s.rlRefresh(a, b.tplScopeIn, nds, true)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusCreated, map[string]any{"dataset_id": nds.ID, "provenance": nds.Provenance, "ledger": led, "unlocked": led.NewlyPossible,
		"message": rlUnlockMessage(led)})
	return nil
}

func rlUnlockMessage(led *rlLedger) string {
	if len(led.NewlyPossible) == 0 {
		return fmt.Sprintf("Saved. %d of %d outputs are possible now.", len(led.Possible), led.Counts["applicable"])
	}
	return rlUnlockText(led)
}

func (s *Server) rlHandleDeclare(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	b, ds, e := s.rlReadBody(r, a)
	if e != nil {
		return e
	}
	before, e := s.rlRefresh(a, b.tplScopeIn, ds, false)
	if e != nil {
		return e
	}
	g, e := rlFindGroup(before, b.GroupID)
	if e != nil {
		return e
	}
	if g.Kind != "no_event_data" {
		return errf(http.StatusBadRequest, "not_declarable", "only event sheets can be declared as none this period")
	}
	items := g.Items
	if len(b.Items) > 0 {
		pending := map[string]rlItem{}
		for _, it := range g.Items {
			pending[it.LocationID+"|"+it.Period] = it
		}
		items = nil
		for _, it := range b.Items {
			p, ok := pending[it.LocationID+"|"+it.Period]
			if !ok {
				return errf(http.StatusBadRequest, "not_pending", "%s %s is not pending", it.LocationID, it.Period)
			}
			items = append(items, p)
		}
	}
	decls, e := s.rlDeclareNone(a, g.Sheet, items)
	if e != nil {
		return e
	}
	led, e := s.rlRefresh(a, b.tplScopeIn, ds, true)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusCreated, map[string]any{"declarations": decls, "ledger": led, "unlocked": led.NewlyPossible, "message": rlUnlockMessage(led)})
	return nil
}

// rlHandleRequest turns a pending group into B's missing-information request
// addressed to one member (in-app; N chases it by its due date).
func (s *Server) rlHandleRequest(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	b, ds, e := s.rlReadBody(r, a)
	if e != nil {
		return e
	}
	led, e := s.rlCompute(a, b.tplScopeIn, ds)
	if e != nil {
		return e
	}
	g, e := rlFindGroup(led, b.GroupID)
	if e != nil {
		return e
	}
	f, ok := requestable(g.Binding)
	if !ok || !g.Requestable {
		return errf(http.StatusBadRequest, "not_requestable", "this item cannot be requested from a member; use its fix path")
	}
	if b.DueDate != "" && !validDate(b.DueDate) {
		return errf(http.StatusBadRequest, "invalid_due_date", "due_date must be YYYY-MM-DD")
	}
	msg, ok := cleanNote(b.Message, 2000)
	if !ok {
		return errf(http.StatusBadRequest, "invalid_message", "message must be at most 2000 characters")
	}
	u, err := s.repo.UserByID(b.AssigneeID)
	if err != nil || u.OrgID != a.Org.ID || !userCan(u, a.Org.Kind, "collection.respond") {
		return errf(http.StatusBadRequest, "invalid_assignee", "the request must be addressed to a member who can answer requests")
	}
	existing, _ := s.repo.ListInfoRequests(a.Org.ID)
	for _, x := range existing {
		if x.DatasetID == ds.ID && x.BundleID == "" && (x.Status == "open" || x.Status == "answered") && contains(x.Fields, g.Binding) {
			return &apiError{Status: http.StatusConflict, Code: "duplicate_request", Msg: fmt.Sprintf("%s is already requested in %s", g.Column, x.ID),
				Extra: map[string]any{"request_id": x.ID}}
		}
	}
	var items []InfoRequestItem
	locSet := map[string]bool{}
	for _, it := range g.Items {
		items = append(items, InfoRequestItem{Field: g.Binding, Label: g.Label, Kind: kindName(f.Col), Enum: f.Col.Enum, EmployeeCode: it.EmployeeCode,
			EmployeeName: it.EmployeeName, LocationID: it.LocationID, Period: it.Period})
		locSet[it.LocationID] = true
	}
	now := s.now()
	rq := InfoRequest{ID: newID("req_"), OrgID: a.Org.ID, DatasetID: ds.ID, Title: truncate("Missing "+g.Column+": "+g.Title+" → "+strings.Join(g.Forms, ", "), 160),
		Message: msg, AssigneeID: u.ID, DueDate: b.DueDate, Fields: []string{g.Binding}, Items: items, LocationIDs: sortedKeys(locSet), Status: "open",
		CreatedBy: a.User.ID, CreatedAt: now, History: []ApprovalEvent{{At: now, By: a.User.ID, Action: "created", Note: "from the register readiness ledger, addressed to " + u.Name}}}
	if err := s.repo.PutInfoRequest(rq); err != nil {
		return repoErr(err)
	}
	s.notify(a.Org.ID, "request", truncate("Information requested from "+u.Name, 160), rq.Title, "/records/workspace/data?dataset="+ds.ID)
	writeJSON(w, http.StatusCreated, s.infoView(rq, s.memberNames(a.Org.ID), a))
	return nil
}
