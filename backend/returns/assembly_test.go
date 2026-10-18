package returns

import (
	"math"
	"strings"
	"testing"
)

func num(n int64) *int64 { return &n }
func fixture() (Request, map[string]SourceState) {
	d := IllustrativeAnnualPayrollReview(2025)
	r := Request{Scope: Scope{"tenant", "org", "site", "reg"}, FilingPeriod: Period{"2025", "2025-01-01", "2025-12-31"}, Definition: d, Extras: map[string]any{"preparer_note": "Synthetic external payroll"}, Currency: "INR"}
	for _, p := range d.RequiredPeriods {
		r.Sources = append(r.Sources, Snapshot{ID: p.ID, Revision: "1", Kind: "direct", Currency: "INR", Scope: r.Scope, Period: p, Validated: true, Facts: []Fact{{Employee: "e1", Month: p.ID, Contractor: "contractor-A", MinorUnits: map[string]*int64{"paid_wages": num(101)}}}})
	}
	return r, seal(&r)
}
func seal(r *Request) map[string]SourceState {
	m := map[string]SourceState{}
	for i := range r.Sources {
		s := &r.Sources[i]
		s.SourceHash = SnapshotHash(*s)
		m[s.ID] = SourceState{Revision: s.Revision, Hash: s.SourceHash}
	}
	return m
}
func TestDirectCWithoutB(t *testing.T) {
	r, current := fixture()
	store := NewStore()
	p, e := store.Prepare(r, current)
	if e != nil {
		t.Fatal(e)
	}
	if len(p.Groups) != 1 || p.Groups[0].Totals["paid_wages_minor"] != 1212 || len(p.Groups[0].Totals) != 1 {
		t.Fatalf("wrong exact wages or invented average: %+v", p.Groups)
	}
	if p.StatutoryPublicationAllowed || PublishStatutory(p) == nil {
		t.Fatal("statutory publication allowed")
	}
	again, e := store.Prepare(r, current)
	if e != nil || again.Version != 1 || again.Hash != p.Hash {
		t.Fatal("retry mismatch")
	}
	t.Run("optional register equivalence", func(t *testing.T) {
		register := clone(r)
		for i := range register.Sources {
			register.Sources[i].Kind = "register_snapshot"
		}
		other, e := Assemble(register, seal(&register))
		if e != nil || other.Groups[0].Totals["paid_wages_minor"] != 1212 {
			t.Fatal(other, e)
		}
	})
	t.Run("immutable scoped successors", func(t *testing.T) {
		r.Sources[0].Revision = "2"
		r.Sources[0].Facts[0].MinorUnits["paid_wages"] = num(0)
		p2, e := store.Prepare(r, seal(&r))
		if e != nil || p2.Version != 2 || p2.PreviousHash != p.Hash {
			t.Fatal(p2, e)
		}
		old, e := store.Get(r.Scope, p.ID, 1)
		if e != nil || old.Groups[0].Totals["paid_wages_minor"] != 1212 {
			t.Fatal("history changed")
		}
		wrong := r.Scope
		wrong.Tenant = "other"
		if _, e = store.Get(wrong, p.ID, 1); e == nil {
			t.Fatal("cross tenant")
		}
		p2.Request.Sources[0].Facts[0].MinorUnits["paid_wages"] = num(999)
		saved, _ := store.Get(r.Scope, p2.ID, 2)
		if *saved.Request.Sources[0].Facts[0].MinorUnits["paid_wages"] != 0 {
			t.Fatal("mutable store")
		}
	})
	t.Run("explicit nil and zero", func(t *testing.T) {
		r, _ := fixture()
		r.Sources[0].Facts = nil
		r.Sources[0].NilDeclaration = "Verified no activity"
		r.Sources[0].NilEvidence = "synthetic-evidence-1"
		p, e := Assemble(r, seal(&r))
		if e != nil || p.Groups[0].Totals["paid_wages_minor"] != 1111 {
			t.Fatal(p, e)
		}
	})
}
func TestDirectCBlocksInvalidInputs(t *testing.T) {
	tests := []struct {
		name, code string
		change     func(*Request, map[string]SourceState)
	}{
		{"missing month", "MISSING_REQUIRED_PERIOD", func(r *Request, m map[string]SourceState) { r.Sources = r.Sources[:11] }},
		{"tombstone", "SOURCE_UNAVAILABLE_OR_TOMBSTONED", func(r *Request, m map[string]SourceState) {
			s := m[r.Sources[0].ID]
			s.Tombstoned = true
			m[r.Sources[0].ID] = s
		}},
		{"stale source", "STALE_OR_TAMPERED_SOURCE", func(r *Request, m map[string]SourceState) {
			s := m[r.Sources[0].ID]
			s.Revision = "2"
			m[r.Sources[0].ID] = s
		}},
		{"tampered source", "STALE_OR_TAMPERED_SOURCE", func(r *Request, m map[string]SourceState) { r.Sources[0].Facts[0].MinorUnits["paid_wages"] = num(400) }},
		{"overlap", "PERIOD_GAP_OR_OVERLAP", func(r *Request, m map[string]SourceState) { r.Definition.RequiredPeriods[1].Start = "2025-01-31" }},
		{"mixed tenant", "MIXED_SCOPE", func(r *Request, m map[string]SourceState) { r.Sources[0].Scope.Tenant = "other" }},
		{"mixed organisation", "MIXED_SCOPE", func(r *Request, m map[string]SourceState) { r.Sources[0].Scope.Organisation = "other" }},
		{"mixed site", "MIXED_SCOPE", func(r *Request, m map[string]SourceState) { r.Sources[0].Scope.Site = "other" }},
		{"duplicate source", "DUPLICATE_SOURCE", func(r *Request, m map[string]SourceState) { r.Sources = append(r.Sources, r.Sources[0]) }},
		{"missing extras", "MISSING_EXTRA_INPUT", func(r *Request, m map[string]SourceState) { r.Extras = nil }},
		{"invented average", "UNSUPPORTED_AGGREGATE", func(r *Request, m map[string]SourceState) {
			r.Definition.Aggregates = append(r.Definition.Aggregates, Aggregate{"average_headcount", "average", "headcount"})
		}},
		{"unqualified publish", "QUALIFIED_PUBLICATION_NOT_IMPLEMENTED", func(r *Request, m map[string]SourceState) { r.Definition.Qualification = "qualified" }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, m := fixture()
			tt.change(&r, m)
			_, e := Assemble(r, m)
			if e == nil || !strings.Contains(e.Error(), tt.code) {
				t.Fatalf("wanted %s got %v", tt.code, e)
			}
		})
	}
	resealed := []struct {
		name, code string
		change     func(*Request)
	}{
		{"missing vs zero", "MISSING_AMOUNT", func(r *Request) { r.Sources[0].Facts[0].MinorUnits["paid_wages"] = nil }},
		{"empty is not nil", "MISSING_INPUT_NOT_NIL", func(r *Request) { r.Sources[0].Facts = nil }},
		{"duplicate wages", "DUPLICATE_EMPLOYEE_MONTH", func(r *Request) { r.Sources[0].Facts = append(r.Sources[0].Facts, r.Sources[0].Facts[0]) }},
		{"overflow", "AMOUNT_OVERFLOW", func(r *Request) { r.Sources[0].Facts[0].MinorUnits["paid_wages"] = num(math.MaxInt64) }},
		{"duplicate period", "DUPLICATE_PERIOD", func(r *Request) { s := r.Sources[0]; s.ID = "second"; r.Sources = append(r.Sources, s) }},
		{"missing contractor", "MISSING_CONTRACTOR", func(r *Request) { r.Sources[0].Facts[0].Contractor = "" }},
		{"fact wrong month", "FACT_OUTSIDE_PERIOD", func(r *Request) { r.Sources[0].Facts[0].Month = "2024-12" }},
		{"nil contradiction", "CONTRADICTORY_NIL", func(r *Request) { r.Sources[0].NilDeclaration = "nil" }},
	}
	for _, tt := range resealed {
		t.Run(tt.name, func(t *testing.T) {
			r, _ := fixture()
			tt.change(&r)
			_, e := Assemble(r, seal(&r))
			if e == nil || e.Error() != tt.code {
				t.Fatalf("wanted %s got %v", tt.code, e)
			}
		})
	}
}

func TestExplicitPeriodModes(t *testing.T) {
	for _, mode := range []string{"monthly", "quarterly", "annual", "event"} {
		t.Run(mode, func(t *testing.T) {
			r, _ := fixture()
			r.Definition.Frequency = mode
			n := 12
			if mode == "monthly" || mode == "event" {
				n = 1
			}
			if mode == "quarterly" {
				n = 3
			}
			r.Sources = r.Sources[:n]
			r.Definition.RequiredPeriods = r.Definition.RequiredPeriods[:n]
			r.FilingPeriod.End = r.Sources[n-1].Period.End
			if mode == "event" {
				p := Period{"event-1", "2025-01-15", "2025-01-15"}
				r.FilingPeriod = p
				r.Definition.RequiredPeriods = []Period{p}
				r.Sources[0].Period = p
				r.Sources[0].Facts[0].EventDate = "2025-01-15"
			}
			p, e := Assemble(r, seal(&r))
			if e != nil || p.Groups[0].Totals["paid_wages_minor"] != int64(101*n) {
				t.Fatal(p, e)
			}
		})
	}
}
