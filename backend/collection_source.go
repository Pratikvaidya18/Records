package main

import (
	"encoding/json"
	"fmt"
	cp "interim-registers/internal/collectionplan"
	"sort"
	"strings"
	"time"
)

type collectionRow struct {
	table        Table
	row          Row
	values       map[string]string
	identityOK   bool
	supplemental map[string]bool
	blockers     []Finding
}
type collectionGroup struct {
	target           cp.Target
	key              string
	rows             []collectionRow
	fact             *Fact
	fieldAuthorities map[string]int
}

// Only explicit monthly evidence confirms monthly fields. Rejected source rows
// remain in population accounting; successful canonical rows are never a roster.
func adaptCollectionSource(request *cp.Request, response *collectionResponse, b *Batch, client string, period cp.Period) {
	supplements, _ := collectionSupplementIndex(b)
	checked := *b
	checked.Reports = nil
	validate(&checked) // Validation replaces derived slices, without mutating source tables.
	validated := b.ValidationVersion > 0 && b.Status != "mapped" && b.Status != "mapping_required" && b.Status != "template_review_required"
	canonical := map[factIdentity]*Fact{}
	for i := range checked.Canonical {
		f := &checked.Canonical[i]
		canonical[factIdentity{f.EmployeeID, f.Establishment, f.Period}] = f
	}
	blocking := map[collectionSourceCell][]Finding{}
	for _, finding := range checked.Findings {
		if finding.Blocking && finding.TableID != "" {
			key := collectionSourceCell{finding.TableID, finding.Row}
			blocking[key] = append(blocking[key], finding)
		}
	}
	authorityCounts := map[factDomain]int{}
	groups := map[string]*collectionGroup{}
	targets := map[cp.Target]bool{}
	complete := validated && len(b.Tables) > 0
	for _, table := range b.Tables {
		if table.TemplateOnly || len(table.Rows) == 0 || !table.Approved || table.Grain != "monthly" {
			complete = false
		}
		for _, row := range table.Rows {
			values := map[string]string{}
			for source, field := range table.Mappings {
				if field != "" {
					v := row.Values[source]
					if field != "employee_id" && field != "establishment" {
						v = strings.TrimSpace(v)
					}
					values[field] = v
				}
			}
			rowSupplements := supplements[collectionSourceCell{table.ID, row.RowNumber}]
			collectionApplyOverlay(values, rowSupplements)
			supplemental := map[string]bool{}
			for _, supplement := range rowSupplements {
				supplemental[supplement.Value.FieldID] = true
			}
			if values["period"] == "" {
				values["period"] = b.Period
			}
			eid, est := values["employee_id"], values["establishment"]
			identityOK := table.Approved && validSourceIdentifier(eid) && validSourceIdentifier(est) && strings.TrimSpace(eid) != "" && strings.TrimSpace(est) != "" && values["period"] == b.Period
			if !identityOK {
				complete = false
				est = "unresolved-source-scope"
			}
			if identityOK {
				for field, value := range values {
					if strings.TrimSpace(value) != "" && !collectionJoinField(field) && field != "currency" && field != "money_scale" {
						authorityCounts[factDomain{factIdentity{eid, est, b.Period}, field}]++
					}
				}
			}
			target := collectionTarget(client, est, period)
			targets[target] = true
			// The generic validator aggregates daily quantities; that is not a qualified
			// monthly transformation for this adapter. Preserve unknown population state.
			if table.Grain != "monthly" || !table.Approved || table.TemplateOnly {
				continue
			}
			identity := []string{b.ID, eid, est, b.Period}
			if !identityOK {
				identity = []string{b.ID, "unresolved", table.ID, fmt.Sprint(row.RowNumber)}
			}
			encoded, _ := json.Marshal(identity)
			key := hash(encoded)
			if groups[key] == nil {
				groups[key] = &collectionGroup{target: target, key: key, fact: canonical[factIdentity{eid, est, b.Period}]}
			}
			groups[key].rows = append(groups[key].rows, collectionRow{table, row, values, identityOK, supplemental, append(append([]Finding{}, blocking[collectionSourceCell{table.ID, 0}]...), blocking[collectionSourceCell{table.ID, row.RowNumber}]...)})
		}
	}
	if len(targets) == 0 {
		targets[collectionTarget(client, "unresolved-source-scope", period)] = true
		complete = false
	}
	for target := range targets {
		request.Targets = append(request.Targets, target)
	}
	sort.Slice(request.Targets, func(i, j int) bool {
		return request.Targets[i].Scope.EstablishmentID < request.Targets[j].Scope.EstablishmentID
	})
	keys := []string{}
	for key := range groups {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	populations := map[cp.Target][]string{}
	for _, key := range keys {
		group := groups[key]
		group.fieldAuthorities = map[string]int{}
		for _, field := range request.Catalog.Fields {
			group.fieldAuthorities[field.ID] = authorityCounts[factDomain{factIdentity{group.rows[0].values["employee_id"], group.target.Scope.EstablishmentID, b.Period}, field.ID}]
		}
		populations[group.target] = append(populations[group.target], key)
		record := collectionRecord{RecordKey: key, Sources: []collectionSourceRef{}}
		for _, row := range group.rows {
			record.Sources = append(record.Sources, collectionSourceRef{row.table.ID, row.table.FileName, row.table.SheetName, row.row.RowNumber})
		}
		response.Records = append(response.Records, record)
		for _, field := range request.Catalog.Fields {
			state, present := collectionFieldState(group, field.ID, &checked, validated)
			request.Fields = append(request.Fields, cp.FieldState{Key: cp.FieldKey{Target: group.target, GrainID: "monthly", RecordKey: key, FieldID: field.ID}, State: state, ValuePresent: present, SemanticVersion: field.SemanticVersion, ValidationVersion: request.ValidationVersion, EvidenceRef: collectionAdapterVersion + "/source-row-review"})
		}
	}
	for _, target := range request.Targets {
		request.Populations = append(request.Populations, cp.Population{Target: target, GrainID: "monthly", RecordKeys: populations[target], Complete: complete && len(populations[target]) > 0, EvidenceRef: collectionAdapterVersion + "/uploaded-row-accounting", ValidationVersion: request.ValidationVersion})
	}
	response.Context.PopulationScope = "reviewed uploaded monthly source rows only; complete workforce unknown"
}

func collectionFieldState(group *collectionGroup, field string, checked *Batch, validated bool) (cp.ValueState, bool) {
	mapped, present := false, false
	value := ""
	presentCount := 0
	for _, row := range group.rows {
		if !row.identityOK || !validated {
			return cp.Unverified, strings.TrimSpace(row.values[field]) != ""
		}
		isMapped := field == "period" || row.supplemental[field]
		for _, target := range row.table.Mappings {
			isMapped = isMapped || target == field
		}
		mapped = mapped || isMapped
		current := row.values[field]
		if strings.TrimSpace(current) == "" {
			continue
		}
		present = true
		presentCount++
		if value != "" && current != value {
			return cp.Unverified, true
		}
		value = current
		if collectionFieldBlocked(row.blockers, row, field) {
			return cp.Invalid, true
		}
	}
	// Evidence supplied at another grain cannot be silently discarded to ask
	// for a replacement monthly value. Its transformation/authority is unresolved.
	if group.fieldAuthorities[field] > presentCount {
		return cp.Unverified, true
	}
	if !mapped {
		return cp.Unmapped, false
	}
	if !present {
		return cp.Missing, false
	}
	if presentCount > 1 && field != "employee_id" && field != "establishment" && field != "period" && field != "currency" && field != "money_scale" {
		return cp.Unverified, true
	}
	if field == "currency" && value != "INR" || field == "money_scale" && value != "2" {
		return cp.Invalid, true
	}
	// Never confirm a retained raw value when validation skipped its source row.
	fact := group.fact
	if fact == nil {
		return cp.Unverified, true
	}
	if field == "attendance_days" || field == "leave_days" {
		start, _ := time.Parse("2006-01", checked.Period)
		if fact.Attendance != nil && fact.Leave != nil && fact.MinorValues["attendance_days"]+fact.MinorValues["leave_days"] > int64(start.AddDate(0, 1, -1).Day())*1000000 {
			return cp.Invalid, true
		}
	}
	switch field {
	case "gross_wages", "attendance_days", "leave_days":
		if _, ok := fact.ExactValues[field]; !ok {
			return cp.Invalid, true
		}
	case "employee_name":
		if fact.EmployeeName == "" || fact.EmployeeName != value {
			return cp.Unverified, true
		}
	case "designation":
		if fact.FormValues[field] == "" || fact.FormValues[field] != value {
			return cp.Unverified, true
		}
	}
	return cp.Confirmed, true
}
func collectionFieldBlocked(findings []Finding, row collectionRow, field string) bool {
	for _, finding := range findings {
		if !finding.Blocking {
			continue
		}
		// Unscoped aggregate findings can concern one different record. They
		// cannot revoke this row's field evidence; per-record totals are checked
		// from structured canonical values above, never finding message text.
		if finding.TableID == "" && finding.Row == 0 {
			continue
		}
		if finding.TableID != "" && finding.TableID != row.table.ID {
			continue
		}
		if finding.Row != 0 && finding.Row != row.row.RowNumber {
			continue
		}
		// Missing aggregate findings concern other absent values, not present fields.
		if finding.Code == "MISSING_PAYROLL" || finding.Code == "NO_OUTPUT_ROWS" {
			continue
		}
		if finding.Code == "SOURCE_UNIT_REVIEW_REQUIRED" {
			return true // Validation skips the whole source row before canonical processing.
		}
		if finding.Field == "" || finding.Field == field {
			return true
		}
		if (finding.Field == "currency" || finding.Field == "money_scale") && field == "gross_wages" {
			return true
		}
		if finding.Code == "DAYS_TOTAL_RANGE" && (field == "attendance_days" || field == "leave_days") {
			return true
		}
		if finding.Code == "INVALID_IDENTITY" || finding.Code == "MISSING_IDENTITY" || finding.Code == "PERIOD_MISMATCH" || finding.Code == "DATE_PERIOD_MISMATCH" || finding.Code == "MISSING_DATE" {
			return true
		}
	}
	return false
}
