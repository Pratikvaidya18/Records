// Package integration stages provider-neutral API data for the existing file-import
// mapping and validation pipeline. It never produces legal or canonical Facts.
package integration

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

const Version = "records.ingestion.v1"

type Scope struct {
	ClientID        string `json:"client_id"`
	EntityID        string `json:"entity_id"`
	EstablishmentID string `json:"establishment_id"`
	Period          string `json:"period"`
}
type CallerScope struct {
	Scope         Scope
	ConnectorID   string
	EmployeeIDs   map[string]string
	Establishment string
}
type Record struct {
	ExternalID         string            `json:"external_id"`
	EmployeeExternalID string            `json:"employee_external_id"`
	Revision           int64             `json:"revision"`
	Period             string            `json:"period"`
	Domain             string            `json:"domain"`
	Grain              string            `json:"grain"`
	Deleted            bool              `json:"deleted"`
	Values             map[string]string `json:"values"`
}
type Page struct {
	Cursor     string   `json:"cursor"`
	NextCursor string   `json:"next_cursor"`
	Records    []Record `json:"records"`
}
type Envelope struct {
	Version        string              `json:"version"`
	Scope          Scope               `json:"scope"`
	ConnectorID    string              `json:"connector_id"`
	SourceRevision int64               `json:"source_revision"`
	EventID        string              `json:"event_id"`
	IdempotencyKey string              `json:"idempotency_key"`
	Mode           string              `json:"mode"`
	SnapshotID     string              `json:"snapshot_id"`
	Complete       bool                `json:"complete"`
	SchemaHash     string              `json:"schema_hash"`
	Columns        map[string][]string `json:"columns"`
	Pages          []Page              `json:"pages"`
}
type StoredRecord struct {
	SnapshotID          string `json:"snapshot_id"`
	CanonicalEmployeeID string `json:"canonical_employee_id"`
	Record              Record `json:"record"`
	Hash                string `json:"hash"`
	EventID             string `json:"event_id"`
	SourceRevision      int64  `json:"source_revision"`
}
type State struct {
	Establishment string                  `json:"establishment"`
	Stream        string                  `json:"stream"`
	Revision      int64                   `json:"revision"`
	SchemaHash    string                  `json:"schema_hash"`
	Records       map[string]StoredRecord `json:"records"`
	Events        map[string]string       `json:"events"`
	Keys          map[string]string       `json:"keys"`
	History       []StoredRecord          `json:"history"`
}
type Row struct {
	RowNumber int               `json:"row_number"`
	Values    map[string]string `json:"values"`
}

// Table mirrors the existing import Table JSON shape. Approved is always false.
type Table struct {
	ID            string            `json:"id"`
	FileName      string            `json:"file_name"`
	SheetName     string            `json:"sheet_name"`
	TableName     string            `json:"table_name"`
	FileHash      string            `json:"file_hash"`
	Headers       []string          `json:"headers"`
	Rows          []Row             `json:"rows"`
	Mappings      map[string]string `json:"mappings"`
	Grain         string            `json:"grain"`
	Collapse      bool              `json:"collapse_repeated_payroll"`
	ProfileReused bool              `json:"profile_reused"`
	Approved      bool              `json:"approved"`
	Fingerprint   string            `json:"schema_fingerprint"`
}
type Provenance struct {
	SnapshotID     string `json:"snapshot_id"`
	TableID        string `json:"table_id"`
	Row            int    `json:"row"`
	ExternalID     string `json:"external_id"`
	Revision       int64  `json:"revision"`
	EventID        string `json:"event_id"`
	Hash           string `json:"hash"`
	SourceRevision int64  `json:"source_revision"`
}
type Result struct {
	State       State
	Tables      []Table
	Provenance  []Provenance
	Duplicate   bool
	PayloadHash string
	Blockers    []string
}
type Error struct {
	Code   string
	Detail string
}

func (e *Error) Error() string      { return e.Code + ": " + e.Detail }
func err(code, detail string) error { return &Error{code, detail} }
func digest(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// SchemaFingerprint is stable across column ordering but not additions/removals.
func SchemaFingerprint(columns map[string][]string) string {
	c := map[string][]string{}
	for k, v := range columns {
		c[k] = append([]string{}, v...)
		sort.Strings(c[k])
	}
	return digest(c)
}

// Decode rejects unversioned schema additions and trailing JSON; handlers must also
// enforce HTTP body limits and resolve CallerScope from trusted server context.
func Decode(raw []byte) (Envelope, error) {
	var e Envelope
	if len(raw) > 8<<20 {
		return e, err("PAYLOAD_LIMIT", "maximum 8 MiB")
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if x := d.Decode(&e); x != nil {
		return e, err("INVALID_JSON", x.Error())
	}
	if x := d.Decode(new(any)); x != io.EOF {
		return e, err("INVALID_JSON", "trailing data")
	}
	return e, nil
}
func validID(s string) bool     { return s != "" && len(s) <= 256 && !strings.ContainsAny(s, "\x00\r\n") }
func recordKey(r Record) string { return r.Domain + "\x00" + r.ExternalID }
func stream(e Envelope) string {
	return digest(struct {
		Scope     Scope
		Connector string
	}{e.Scope, e.ConnectorID})
}

var allowed = map[string]map[string]bool{
	"hrms":       {"employee_name": true},
	"payroll":    {"currency": true, "money_scale": true, "employee_name": true, "gross_wages": true, "employee_register_reference": true, "designation": true, "days_worked": true, "daily_or_piece_rate": true, "basic_wages": true, "dearness_allowance": true, "overtime_wages": true, "other_cash_allowances": true, "benefit_value": true, "total_wages": true, "pf": true, "esi": true, "fines": true, "damage_loss_deductions": true, "other_deductions": true, "total_deductions": true, "net_paid": true, "remarks": true},
	"attendance": {"employee_name": true, "date": true, "attendance_days": true},
	"leave":      {"employee_name": true, "date": true, "leave_days": true},
}

// Apply is an atomic, pure transition: failures never mutate prior. Complete pages
// are assembled by the caller; incomplete input is never eligible for Tables.
// CallerScope must come from a server-authorized job, never the request body.
func Apply(prior State, e Envelope, caller CallerScope) (Result, error) {
	var out Result
	if e.Version != Version {
		return out, err("SCHEMA_VERSION", "unsupported contract version")
	}
	if e.Scope != caller.Scope || e.ConnectorID != caller.ConnectorID || caller.Establishment == "" {
		return out, err("SCOPE_MISMATCH", "caller-bound scope and connector required")
	}
	if !validID(e.Scope.ClientID) || !validID(e.Scope.EntityID) || !validID(e.Scope.EstablishmentID) || !validID(e.ConnectorID) {
		return out, err("INVALID_SCOPE", "stable scope IDs required")
	}
	if _, x := time.Parse("2006-01", e.Scope.Period); x != nil {
		return out, err("INVALID_PERIOD", "expected YYYY-MM")
	}
	if !validID(e.EventID) || !validID(e.IdempotencyKey) || !validID(e.SnapshotID) || e.SourceRevision < 1 {
		return out, err("MISSING_PROVENANCE", "event, idempotency, snapshot and positive revision required")
	}
	if e.Mode != "full" && e.Mode != "delta" {
		return out, err("INVALID_MODE", "full or delta required")
	}
	if !e.Complete || len(e.Pages) == 0 {
		return out, err("PARTIAL_SNAPSHOT", "complete ordered pages required")
	}
	if len(e.Columns) == 0 || e.SchemaHash != SchemaFingerprint(e.Columns) {
		return out, err("SCHEMA_HASH", "declared schema fingerprint does not match")
	}
	for domain, cols := range e.Columns {
		if allowed[domain] == nil || len(cols) == 0 {
			return out, err("SCHEMA_DRIFT", "unknown or empty domain")
		}
		seen := map[string]bool{}
		for _, c := range cols {
			if !allowed[domain][c] || seen[c] {
				return out, err("SCHEMA_DRIFT", "unknown or duplicate column: "+c)
			}
			seen[c] = true
		}
	}
	if prior.Stream != "" && prior.Stream != stream(e) {
		return out, err("SCOPE_MISMATCH", "state belongs to another stream")
	}
	if prior.Stream == "" && e.Mode != "full" {
		return out, err("BASELINE_REQUIRED", "delta requires a complete full baseline")
	}
	if prior.Establishment != "" && prior.Establishment != caller.Establishment {
		return out, err("IDENTITY_CONFLICT", "establishment binding changed")
	}
	for _, stored := range prior.Records {
		if caller.EmployeeIDs[stored.Record.EmployeeExternalID] != stored.CanonicalEmployeeID {
			return out, err("IDENTITY_CONFLICT", "existing employee crosswalk changed or disappeared")
		}
	}
	payload := digest(e)
	out.PayloadHash = payload
	if h, ok := prior.Keys[e.IdempotencyKey]; ok {
		if h != payload {
			return out, err("IDEMPOTENCY_CONFLICT", "key reused for different payload")
		}
		out.State = clone(prior)
		out.Duplicate = true
		return out, nil
	}
	if h, ok := prior.Events[e.EventID]; ok {
		if h != payload {
			return out, err("EVENT_CONFLICT", "event reused for different payload")
		}
		out.State = clone(prior)
		out.Duplicate = true
		return out, nil
	}
	if e.SourceRevision <= prior.Revision {
		return out, err("STALE_REVISION", "source revision must increase")
	}
	if prior.SchemaHash != "" && prior.SchemaHash != e.SchemaHash {
		return out, err("SCHEMA_DRIFT", "new schema requires a separately reviewed stream migration")
	}
	next := clone(prior)
	next.Stream = stream(e)
	next.Establishment = caller.Establishment
	next.SchemaHash = e.SchemaHash
	seen := map[string]bool{}
	cursors := map[string]bool{}
	count := 0
	for i, p := range e.Pages {
		if (i == 0 && p.Cursor != "") || (i > 0 && p.Cursor != e.Pages[i-1].NextCursor) || cursors[p.Cursor] || (i < len(e.Pages)-1 && p.NextCursor == "") || (i == len(e.Pages)-1 && p.NextCursor != "") {
			return out, err("PARTIAL_SNAPSHOT", "broken, repeated or missing cursor chain")
		}
		cursors[p.Cursor] = true
		for _, r := range p.Records {
			count++
			if count > 50000 {
				return out, err("ROW_LIMIT", "maximum 50000 records")
			}
			k := recordKey(r)
			if seen[k] {
				return out, err("DUPLICATE_EXTERNAL_ID", "each domain/external ID must occur once")
			}
			seen[k] = true
			if !validID(r.ExternalID) || !validID(r.EmployeeExternalID) || r.Revision < 1 {
				return out, err("INVALID_IDENTITY", "stable record, employee IDs and positive revision required")
			}
			if r.Period != e.Scope.Period {
				return out, err("PERIOD_MISMATCH", "record period differs from reporting scope")
			}
			if caller.EmployeeIDs[r.EmployeeExternalID] == "" {
				return out, err("UNKNOWN_EMPLOYEE", "explicit scoped identity crosswalk required")
			}
			if r.Grain != "monthly" && r.Grain != "daily" {
				return out, err("INVALID_GRAIN", "monthly or daily required")
			}
			cols, ok := e.Columns[r.Domain]
			if !ok {
				return out, err("SCHEMA_DRIFT", "record domain not declared")
			}
			declared := map[string]bool{}
			for _, c := range cols {
				declared[c] = true
			}
			for c := range r.Values {
				if !declared[c] {
					return out, err("SCHEMA_DRIFT", "record field not declared: "+c)
				}
			}
			if r.Deleted && len(r.Values) > 0 {
				return out, err("INVALID_TOMBSTONE", "tombstone must not contain values")
			}
			old, exists := next.Records[k]
			h := digest(r)
			if exists {
				if r.Revision < old.Record.Revision {
					return out, err("STALE_ROW_REVISION", r.ExternalID)
				}
				if r.Revision == old.Record.Revision {
					if h != old.Hash {
						return out, err("ROW_REVISION_CONFLICT", r.ExternalID)
					}
					continue
				}
				if old.Record.EmployeeExternalID != r.EmployeeExternalID || old.Record.Grain != r.Grain {
					return out, err("IDENTITY_CONFLICT", "record identity or grain changed")
				}
			}
			if r.Deleted && !exists {
				return out, err("UNKNOWN_TOMBSTONE", "cannot delete unknown source record")
			}
			r.Values = copyValues(r.Values)
			sr := StoredRecord{Record: r, Hash: h, EventID: e.EventID, SourceRevision: e.SourceRevision, SnapshotID: e.SnapshotID, CanonicalEmployeeID: caller.EmployeeIDs[r.EmployeeExternalID]}
			next.Records[k] = sr
			// Audit history owns its value map independently of current state.
			historical := sr
			historical.Record.Values = copyValues(sr.Record.Values)
			next.History = append(next.History, historical)
		}
	}
	if e.Mode == "full" {
		for k, r := range prior.Records {
			if !seen[k] && !r.Record.Deleted {
				return out, err("MISSING_TOMBSTONE", "full snapshot omitted an existing record; explicit tombstone required")
			}
		}
	}
	next.Revision = e.SourceRevision
	next.Events[e.EventID] = payload
	next.Keys[e.IdempotencyKey] = payload
	out.State = next
	for _, r := range next.Records {
		if r.Record.Deleted {
			out.Blockers = append(out.Blockers, "TOMBSTONE_REVIEW_REQUIRED")
			return out, nil
		}
	}
	out.Tables, out.Provenance = materialize(next, e, caller)
	return out, nil
}
func clone(s State) State {
	b, _ := json.Marshal(s)
	var n State
	json.Unmarshal(b, &n)
	if n.Records == nil {
		n.Records = map[string]StoredRecord{}
	}
	if n.Events == nil {
		n.Events = map[string]string{}
	}
	if n.Keys == nil {
		n.Keys = map[string]string{}
	}
	return n
}
func materialize(s State, e Envelope, c CallerScope) ([]Table, []Provenance) {
	groups := map[string][]StoredRecord{}
	for _, r := range s.Records {
		k := r.Record.Domain + "/" + r.Record.Grain
		groups[k] = append(groups[k], r)
	}
	keys := []string{}
	for k := range groups {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	tables := []Table{}
	provenance := []Provenance{}
	for _, k := range keys {
		rs := groups[k]
		sort.Slice(rs, func(i, j int) bool { return rs[i].Record.ExternalID < rs[j].Record.ExternalID })
		domain := rs[0].Record.Domain
		headers := append([]string{"employee_id", "establishment", "period"}, e.Columns[domain]...)
		sort.Strings(headers)
		tid := digest([]string{s.Stream, k})
		t := Table{ID: tid, FileName: "api-" + e.ConnectorID, SheetName: domain, TableName: k, FileHash: digest(rs), Headers: headers, Rows: []Row{}, Mappings: map[string]string{}, Grain: rs[0].Record.Grain, Fingerprint: hexHash(strings.Join(headers, "\x00"))}
		for _, h := range headers {
			t.Mappings[h] = h
		}
		for i, sr := range rs {
			r := sr.Record
			v := map[string]string{}
			for _, h := range headers {
				v[h] = r.Values[h]
			}
			v["employee_id"] = c.EmployeeIDs[r.EmployeeExternalID]
			v["establishment"] = c.Establishment
			v["period"] = r.Period
			t.Rows = append(t.Rows, Row{i + 1, v})
			provenance = append(provenance, Provenance{TableID: tid, Row: i + 1, ExternalID: r.ExternalID, Revision: r.Revision, EventID: sr.EventID, Hash: sr.Hash, SourceRevision: sr.SourceRevision, SnapshotID: sr.SnapshotID})
		}
		tables = append(tables, t)
	}
	return tables, provenance
}
func hexHash(s string) string { h := sha256.Sum256([]byte(s)); return fmt.Sprintf("%x", h) }

func copyValues(v map[string]string) map[string]string {
	if v == nil {
		return nil
	}
	out := map[string]string{}
	for k, value := range v {
		out[k] = value
	}
	return out
}
