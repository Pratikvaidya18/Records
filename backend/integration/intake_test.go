package integration

import (
	"encoding/json"
	"reflect"
	"testing"
)

func fixture() (Envelope, CallerScope) {
	s := Scope{"client-a", "entity-a", "site-a", "2026-09"}
	c := CallerScope{s, "synthetic-v1", map[string]string{"ext-1": "E001"}, "Pune"}
	e := Envelope{Version: Version, Scope: s, ConnectorID: c.ConnectorID, SourceRevision: 1, EventID: "event-1", IdempotencyKey: "key-1", Mode: "full", SnapshotID: "snapshot-1", Complete: true, Columns: map[string][]string{"payroll": {"employee_name", "gross_wages"}}, Pages: []Page{{Records: []Record{{ExternalID: "pay-1", EmployeeExternalID: "ext-1", Revision: 1, Period: s.Period, Domain: "payroll", Grain: "monthly", Values: map[string]string{"employee_name": "Synthetic Employee", "gross_wages": "1000"}}}}}}
	e.SchemaHash = SchemaFingerprint(e.Columns)
	return e, c
}
func expectCode(t *testing.T, e error, code string) {
	t.Helper()
	if e == nil {
		t.Fatalf("expected %s", code)
	}
	x, ok := e.(*Error)
	if !ok || x.Code != code {
		t.Fatalf("wanted %s got %v", code, e)
	}
}
func TestRepeatedCallsAreIdempotent(t *testing.T) {
	e, c := fixture()
	a, x := Apply(State{}, e, c)
	if x != nil {
		t.Fatal(x)
	}
	b, x := Apply(a.State, e, c)
	if x != nil || !b.Duplicate || len(b.State.Records) != 1 || len(b.State.History) != 1 {
		t.Fatalf("repeat duplicated: %+v %v", b, x)
	}
	if len(a.Tables) != 1 || a.Tables[0].Approved || a.Tables[0].Rows[0].Values["employee_id"] != "E001" {
		t.Fatal("must produce unapproved import table")
	}
	if a.Tables[0].Mappings["gross_wages"] != "gross_wages" || len(a.Provenance) != 1 {
		t.Fatal("missing mapping/provenance")
	}
}
func TestRevisionsAndAtomicity(t *testing.T) {
	e, c := fixture()
	a, _ := Apply(State{}, e, c)
	before := clone(a.State)
	e.EventID = "event-2"
	e.IdempotencyKey = "key-2"
	_, x := Apply(a.State, e, c)
	expectCode(t, x, "STALE_REVISION")
	e.SourceRevision = 2
	e.Pages[0].Records[0].Values["gross_wages"] = "999"
	_, x = Apply(a.State, e, c)
	expectCode(t, x, "ROW_REVISION_CONFLICT")
	if !reflect.DeepEqual(a.State, before) {
		t.Fatal("failed operation mutated prior")
	}
	e.Pages[0].Records[0].Revision = 2
	b, x := Apply(a.State, e, c)
	if x != nil || len(b.State.Records) != 1 || len(b.State.History) != 2 {
		t.Fatalf("revision update %v", x)
	}
	e.SourceRevision = 3
	e.EventID = "event-3"
	e.IdempotencyKey = "key-3"
	e.Pages[0].Records[0].Revision = 1
	_, x = Apply(b.State, e, c)
	expectCode(t, x, "STALE_ROW_REVISION")
}
func TestGuards(t *testing.T) {
	cases := []struct {
		name, code string
		change     func(*Envelope, *CallerScope)
	}{
		{"scope", "SCOPE_MISMATCH", func(e *Envelope, c *CallerScope) { e.Scope.ClientID = "other" }},
		{"unknown employee", "UNKNOWN_EMPLOYEE", func(e *Envelope, c *CallerScope) { e.Pages[0].Records[0].EmployeeExternalID = "unknown" }},
		{"mixed period", "PERIOD_MISMATCH", func(e *Envelope, c *CallerScope) { e.Pages[0].Records[0].Period = "2026-08" }},
		{"partial", "PARTIAL_SNAPSHOT", func(e *Envelope, c *CallerScope) { e.Complete = false }},
		{"missing page", "PARTIAL_SNAPSHOT", func(e *Envelope, c *CallerScope) { e.Pages[0].NextCursor = "next" }},
		{"unexpected column", "SCHEMA_DRIFT", func(e *Envelope, c *CallerScope) { e.Pages[0].Records[0].Values["tax_magic"] = "1" }},
		{"version", "SCHEMA_VERSION", func(e *Envelope, c *CallerScope) { e.Version = "v2" }},
		{"duplicate IDs", "DUPLICATE_EXTERNAL_ID", func(e *Envelope, c *CallerScope) {
			e.Pages[0].Records = append(e.Pages[0].Records, e.Pages[0].Records[0])
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, c := fixture()
			tc.change(&e, &c)
			_, x := Apply(State{}, e, c)
			expectCode(t, x, tc.code)
		})
	}
}
func TestIdempotencyConflicts(t *testing.T) {
	e, c := fixture()
	a, _ := Apply(State{}, e, c)
	e.SourceRevision++
	_, x := Apply(a.State, e, c)
	expectCode(t, x, "IDEMPOTENCY_CONFLICT")
	e.IdempotencyKey = "new"
	_, x = Apply(a.State, e, c)
	expectCode(t, x, "EVENT_CONFLICT")
}
func TestSnapshotOmissionAndTombstone(t *testing.T) {
	e, c := fixture()
	a, _ := Apply(State{}, e, c)
	e.SourceRevision = 2
	e.EventID = "event-2"
	e.IdempotencyKey = "key-2"
	r := e.Pages[0].Records[0]
	e.Pages[0].Records = nil
	_, x := Apply(a.State, e, c)
	expectCode(t, x, "MISSING_TOMBSTONE")
	r.Deleted = true
	r.Revision = 2
	r.Values = nil
	e.Pages[0].Records = []Record{r}
	b, x := Apply(a.State, e, c)
	if x != nil || len(b.Tables) != 0 || len(b.Blockers) != 1 || len(b.State.Records) != 1 || !b.State.Records[recordKey(r)].Record.Deleted {
		t.Fatalf("tombstone silently removed: %v %+v", x, b)
	}
	_, x = Apply(State{}, e, c)
	expectCode(t, x, "UNKNOWN_TOMBSTONE")
}
func TestPaginationAndDelta(t *testing.T) {
	e, c := fixture()
	r := e.Pages[0].Records[0]
	r.ExternalID = "pay-2"
	r.EmployeeExternalID = "ext-2"
	c.EmployeeIDs["ext-2"] = "E002"
	e.Pages[0].NextCursor = "page2"
	e.Pages = append(e.Pages, Page{Cursor: "page2", Records: []Record{r}})
	a, x := Apply(State{}, e, c)
	if x != nil || len(a.Tables[0].Rows) != 2 {
		t.Fatal(x)
	}
	e.Mode = "delta"
	e.SourceRevision = 2
	e.EventID = "event-2"
	e.IdempotencyKey = "key-2"
	e.Pages = []Page{{Records: []Record{}}}
	b, x := Apply(a.State, e, c)
	if x != nil || len(b.Tables[0].Rows) != 2 {
		t.Fatal("empty delta must preserve prior records", x)
	}
}
func TestSchemaDriftAndStrictDecode(t *testing.T) {
	e, c := fixture()
	a, _ := Apply(State{}, e, c)
	e.SourceRevision = 2
	e.EventID = "event-2"
	e.IdempotencyKey = "key-2"
	e.Columns["payroll"] = append(e.Columns["payroll"], "net_paid")
	e.SchemaHash = SchemaFingerprint(e.Columns)
	_, x := Apply(a.State, e, c)
	expectCode(t, x, "SCHEMA_DRIFT")
	raw, _ := json.Marshal(e)
	if _, x = Decode(raw); x != nil {
		t.Fatal(x)
	}
	raw = append(raw[:len(raw)-1], []byte(`,"provider_url":"http://localhost"}`)...)
	_, x = Decode(raw)
	expectCode(t, x, "INVALID_JSON")
}
func TestUnknownValueDoesNotBecomeZero(t *testing.T) {
	e, c := fixture()
	delete(e.Pages[0].Records[0].Values, "gross_wages")
	a, x := Apply(State{}, e, c)
	if x != nil {
		t.Fatal(x)
	}
	if a.Tables[0].Rows[0].Values["gross_wages"] != "" {
		t.Fatal("missing values must remain unknown for shared validator")
	}
}

func TestBaselineAndIdentityBindings(t *testing.T) {
	e, c := fixture()
	e.Mode = "delta"
	_, x := Apply(State{}, e, c)
	expectCode(t, x, "BASELINE_REQUIRED")
	e.Mode = "full"
	a, _ := Apply(State{}, e, c)
	c.EmployeeIDs["ext-1"] = "DIFFERENT"
	_, x = Apply(a.State, e, c)
	expectCode(t, x, "IDENTITY_CONFLICT")
	c.EmployeeIDs["ext-1"] = "E001"
	c.Establishment = "Different site"
	_, x = Apply(a.State, e, c)
	expectCode(t, x, "IDENTITY_CONFLICT")
}
func TestAllDomainsRemainMappingInputs(t *testing.T) {
	e, c := fixture()
	e.Columns["hrms"] = []string{"employee_name"}
	e.Columns["attendance"] = []string{"date", "attendance_days"}
	e.Columns["leave"] = []string{"date", "leave_days"}
	for _, d := range []string{"hrms", "attendance", "leave"} {
		r := Record{ExternalID: d + "-1", EmployeeExternalID: "ext-1", Revision: 1, Period: e.Scope.Period, Domain: d, Grain: "monthly", Values: map[string]string{}}
		if d == "hrms" {
			r.Values["employee_name"] = "Synthetic Employee"
		} else {
			r.Grain = "daily"
			r.Values["date"] = "2026-09-01"
			r.Values[d+"_days"] = "1"
		}
		e.Pages[0].Records = append(e.Pages[0].Records, r)
	}
	e.SchemaHash = SchemaFingerprint(e.Columns)
	a, x := Apply(State{}, e, c)
	if x != nil {
		t.Fatal(x)
	}
	if len(a.Tables) != 4 {
		t.Fatal("all domains must share import table contract")
	}
	for _, table := range a.Tables {
		if table.Approved {
			t.Fatal("API bypassed mapping review")
		}
	}
}
