package establishmentscope_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	es "interim-registers/internal/establishmentscope"
)

// These 16 author test groups exercise only the synthetic, pure resolver. They
// are not the broader design's proposed legal or protected-route acceptance set.
const fixturePath = "testdata/synthetic-resolver-v1.json"

var fullYear = es.Interval{Start: "2026-01-01", End: "2027-01-01"}
var april = es.Interval{Start: "2026-04-01", End: "2026-05-01"}

func syntheticRef(id string) es.Ref {
	sum := sha256.Sum256([]byte("synthetic-only:" + id))
	return es.Ref{ID: id, Revision: 1, Digest: hex.EncodeToString(sum[:])}
}

func metadata(id string) es.Metadata {
	return es.Metadata{
		Ref: es.Ref{ID: id, Revision: 1}, Valid: fullYear,
		RecordedAt: "2026-01-01T00:00:00Z", State: es.Reviewed,
		Evidence: []es.Ref{syntheticRef("evidence.synthetic.a"), syntheticRef("evidence.synthetic.b")},
		Review:   syntheticRef("review.synthetic.v1"),
	}
}

// seal recalculates a deliberately edited fixture bottom-up. It never runs on
// loaded fixtures, so corrupt frozen content cannot be repaired by a test.
func seal(s *es.Snapshot) {
	type key struct {
		id       string
		revision int64
	}
	pins := map[key]es.Ref{}
	refresh := func(r *es.Ref) {
		if v, ok := pins[key{r.ID, r.Revision}]; ok {
			*r = v
		}
	}
	finish := func(m *es.Metadata, digest string) {
		m.Ref.Digest = digest
		pins[key{m.Ref.ID, m.Ref.Revision}] = m.Ref
	}
	for i := range s.Entities {
		v := &s.Entities[i]
		if v.Meta.Supersedes != nil {
			refresh(v.Meta.Supersedes)
		}
		finish(&v.Meta, es.EntityDigest(*v))
	}
	for i := range s.Geographies {
		v := &s.Geographies[i]
		if v.Meta.Supersedes != nil {
			refresh(v.Meta.Supersedes)
		}
		finish(&v.Meta, es.GeographyDigest(*v))
	}
	for i := range s.Establishments {
		v := &s.Establishments[i]
		refresh(&v.Entity)
		refresh(&v.Geography)
		if v.Meta.Supersedes != nil {
			refresh(v.Meta.Supersedes)
		}
		finish(&v.Meta, es.EstablishmentDigest(*v))
	}
	for i := range s.Aliases {
		v := &s.Aliases[i]
		refresh(&v.Establishment)
		if v.Meta.Supersedes != nil {
			refresh(v.Meta.Supersedes)
		}
		finish(&v.Meta, es.AliasDigest(*v))
	}
	s.Ref.Digest = es.SnapshotDigest(*s)
}

func makeFixture() es.Snapshot {
	scope := es.Scope{Tenant: "tenant.synthetic", Organization: "organization.synthetic"}
	s := es.Snapshot{
		Schema: es.SchemaVersion, TestOnly: true, Scope: scope,
		Ref: es.Ref{ID: "snapshot.synthetic.v1", Revision: 1}, AsOf: "2026-01-02T00:00:00Z",
	}
	for _, suffix := range []string{"a", "b"} {
		s.Entities = append(s.Entities, es.EntityVersion{Meta: metadata("entity.synthetic." + suffix), Scope: scope})
		s.Geographies = append(s.Geographies, es.GeographyVersion{
			Meta: metadata("geography.synthetic." + suffix), Scope: scope,
			Country: "SYNTHETIC", State: "Synthetic Region " + suffix,
			District: "Synthetic District " + suffix, LocalArea: "Synthetic Area " + suffix, PostalCode: "000007",
		})
		s.Establishments = append(s.Establishments, es.EstablishmentVersion{
			Meta: metadata("establishment.synthetic." + suffix), Scope: scope,
			Entity:    es.Ref{ID: "entity.synthetic." + suffix, Revision: 1},
			Geography: es.Ref{ID: "geography.synthetic." + suffix, Revision: 1},
		})
		s.Aliases = append(s.Aliases, es.AliasVersion{
			Meta: metadata("alias.synthetic." + suffix), Scope: scope, SourceSystem: "source.synthetic",
			Kind: es.EstablishmentLabel, Lexeme: "Synthetic Site " + strings.ToUpper(suffix),
			Establishment: es.Ref{ID: "establishment.synthetic." + suffix, Revision: 1},
		})
	}
	seal(&s)
	return s
}

func fixture(t testing.TB) es.Snapshot {
	t.Helper()
	b, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatal(err)
	}
	var s es.Snapshot
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func registry(t testing.TB, s es.Snapshot) *es.Registry {
	t.Helper()
	r, err := es.New(s)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return r
}

func row(n int, alias string) es.Row {
	return es.Row{
		Ref: es.RowRef{TableID: "table.synthetic", Row: n}, SourceSystem: "source.synthetic",
		Kind: es.EstablishmentLabel, Alias: alias, Interval: april,
		SubjectKey: fmt.Sprintf("subject.synthetic.%d", n), Grain: "monthly",
		SemanticFields: []string{"synthetic.units.v1"},
	}
}

func request(s es.Snapshot, rows ...es.Row) es.Request {
	return es.Request{
		Scope: s.Scope, ExpectedSnapshot: s.Ref, Source: syntheticRef("source.snapshot.synthetic"),
		Period: fullYear, AllowedEstablishments: []string{"establishment.synthetic.a", "establishment.synthetic.b"}, Rows: rows,
	}
}

func resolve(t testing.TB, r *es.Registry, q es.Request) es.Result {
	t.Helper()
	out, err := r.Resolve(q)
	if err != nil {
		t.Fatalf("Resolve: %v", err)
	}
	if out.Schema != es.SchemaVersion || !out.TestOnly || out.LegalQualification || out.AuthorizesAccess {
		t.Fatalf("unexpected authority flags: %+v", out)
	}
	if out.Scope != q.Scope || out.Source != q.Source || out.Snapshot != q.ExpectedSnapshot {
		t.Fatal("result lost exact request pins")
	}
	if out.Counts.Total != len(q.Rows) || len(out.Rows) != len(q.Rows) {
		t.Fatalf("lost physical rows: %+v", out.Counts)
	}
	counts := out.Counts
	if counts.Total != counts.Resolved+counts.Missing+counts.Ambiguous+counts.Unverified+counts.OutsideScope+counts.IntervalChange+counts.Collision+counts.Bounded {
		t.Fatalf("counts do not partition rows: %+v", counts)
	}
	if out.Complete != (counts.Total == counts.Resolved) {
		t.Fatal("complete does not reflect every row")
	}
	seen := map[es.RowRef]bool{}
	for _, rr := range out.Rows {
		if seen[rr.Ref] {
			t.Fatalf("duplicate output row %v", rr.Ref)
		}
		seen[rr.Ref] = true
		if rr.State != es.Resolved && rr.Canonical != nil {
			t.Fatalf("unresolved row exposes a selected canonical identity: %+v", rr)
		}
	}
	for _, source := range q.Rows {
		if !seen[source.Ref] {
			t.Fatalf("missing physical row %v", source.Ref)
		}
	}
	return out
}

func state(t testing.TB, out es.Result, want es.State) es.RowResolution {
	t.Helper()
	if len(out.Rows) != 1 || out.Rows[0].State != want {
		t.Fatalf("want one %s row, got %+v", want, out.Rows)
	}
	return out.Rows[0]
}

func addAlias(s *es.Snapshot, id, lexeme string, target int, kind es.AliasKind, valid es.Interval) {
	a := es.AliasVersion{Meta: metadata(id), Scope: s.Scope, SourceSystem: "source.synthetic", Kind: kind, Lexeme: lexeme, Establishment: s.Establishments[target].Meta.Ref}
	a.Meta.Valid = valid
	s.Aliases = append(s.Aliases, a)
}

func clone[T any](v T) T {
	b, _ := json.Marshal(v)
	var out T
	_ = json.Unmarshal(b, &out)
	return out
}

func transitioned(s es.Snapshot, entityChange, geographyChange bool) es.Snapshot {
	cut := "2026-04-01"
	oldEst := s.Establishments[0].Meta.Ref
	oldAlias := s.Aliases[0].Meta.Ref
	s.Establishments[0].Meta.Valid.End = cut
	s.Aliases[0].Meta.Valid.End = cut
	next := clone(s.Establishments[0])
	next.Meta.Ref.Revision = 2
	next.Meta.Valid = es.Interval{Start: cut, End: fullYear.End}
	next.Meta.Supersedes = &oldEst
	if entityChange {
		v := clone(s.Entities[0])
		old := v.Meta.Ref
		v.Meta.Ref.Revision = 2
		v.Meta.Supersedes = &old
		s.Entities[0].Meta.Valid.End = cut
		v.Meta.Valid.Start = cut
		s.Entities = append(s.Entities, v)
		next.Entity = v.Meta.Ref
	}
	if geographyChange {
		v := clone(s.Geographies[0])
		old := v.Meta.Ref
		v.Meta.Ref.Revision = 2
		v.Meta.Supersedes = &old
		s.Geographies[0].Meta.Valid.End = cut
		v.Meta.Valid.Start = cut
		v.LocalArea = "Synthetic Area moved"
		v.PostalCode = "000008"
		s.Geographies = append(s.Geographies, v)
		next.Geography = v.Meta.Ref
	}
	s.Establishments = append(s.Establishments, next)
	a := clone(s.Aliases[0])
	a.Meta.Ref.Revision = 2
	a.Meta.Supersedes = &oldAlias
	a.Meta.Valid = next.Meta.Valid
	a.Establishment = next.Meta.Ref
	s.Aliases = append(s.Aliases, a)
	s.Ref.Revision++
	seal(&s)
	return s
}

func TestScopedAliasesKeepIdentityAndGeographySeparate(t *testing.T) {
	s := fixture(t)
	addAlias(&s, "alias.synthetic.alternate", "Synthetic Alternate A", 0, es.EstablishmentLabel, fullYear)
	seal(&s)
	out := resolve(t, registry(t, s), request(s, row(1, "Synthetic Site A"), row(2, "Synthetic Site B"), row(3, "Synthetic Alternate A")))
	if !out.Complete || out.Counts.Resolved != 3 {
		t.Fatalf("want three resolved rows: %+v", out.Counts)
	}
	a, b, alternate := out.Rows[0].Canonical, out.Rows[1].Canonical, out.Rows[2].Canonical
	if a == nil || b == nil || alternate == nil {
		t.Fatal("missing canonical identity")
	}
	if *a != *alternate {
		t.Fatal("reviewed alias did not preserve stable identity")
	}
	if a.Entity != s.Entities[0].Meta.Ref || a.Establishment != s.Establishments[0].Meta.Ref || a.Geography != s.Geographies[0].Meta.Ref {
		t.Fatalf("wrong exact canonical pins: %+v", a)
	}
	if a.Entity == b.Entity || a.Establishment == b.Establishment || a.Geography == b.Geography {
		t.Fatal("distinct synthetic establishments were collapsed")
	}
	if a.Entity.ID == a.Establishment.ID || a.Entity.ID == a.Geography.ID || a.Establishment.ID == a.Geography.ID {
		t.Fatal("independent identity dimensions collapsed")
	}
	for _, rr := range out.Rows {
		if len(rr.Segments) != 1 || rr.Segments[0].Alias.Digest == "" {
			t.Fatal("missing dated exact alias provenance")
		}
	}
}

func TestNamespacesIsolateTenantOrganizationSourceAndKind(t *testing.T) {
	s := fixture(t)
	r := registry(t, s)
	for _, component := range []string{"tenant", "organization"} {
		t.Run(component, func(t *testing.T) {
			q := request(s, row(1, "Synthetic Site A"))
			if component == "tenant" {
				q.Scope.Tenant = "tenant.other"
			} else {
				q.Scope.Organization = "organization.other"
			}
			if _, err := r.Resolve(q); !errors.Is(err, es.ErrRequest) {
				t.Fatalf("cross-scope request: %v", err)
			}
			foreign := clone(s)
			if component == "tenant" {
				foreign.Aliases[0].Scope.Tenant = "tenant.other"
			} else {
				foreign.Aliases[0].Scope.Organization = "organization.other"
			}
			seal(&foreign)
			if _, err := es.New(foreign); !errors.Is(err, es.ErrSnapshot) {
				t.Fatalf("foreign record admitted: %v", err)
			}
		})
	}
	for _, kind := range []es.AliasKind{es.LocationCode, es.LegacyCode} {
		t.Run(string(kind), func(t *testing.T) {
			v := row(1, "Synthetic Site A")
			v.Kind = kind
			state(t, resolve(t, r, request(s, v)), es.Missing)
		})
	}
	v := row(1, "Synthetic Site A")
	v.SourceSystem = "source.other"
	state(t, resolve(t, r, request(s, v)), es.Missing)
	addAlias(&s, "alias.synthetic.other-source", "Synthetic Site A", 1, es.EstablishmentLabel, fullYear)
	s.Aliases[len(s.Aliases)-1].SourceSystem = "source.other"
	seal(&s)
	out := resolve(t, registry(t, s), request(s, row(2, "Synthetic Site A"), v))
	if out.Rows[0].Canonical.Establishment.ID != "establishment.synthetic.b" || out.Rows[1].Canonical.Establishment.ID != "establishment.synthetic.a" {
		t.Fatal("source namespace crossed")
	}
}

func TestEffectiveDateCodeReuse(t *testing.T) {
	s := fixture(t)
	addAlias(&s, "alias.synthetic.code-old", "SYN-CODE", 0, es.LocationCode, es.Interval{Start: fullYear.Start, End: "2026-04-01"})
	addAlias(&s, "alias.synthetic.code-new", "SYN-CODE", 1, es.LocationCode, es.Interval{Start: "2026-04-01", End: fullYear.End})
	seal(&s)
	r := registry(t, s)
	for _, tc := range []struct {
		name   string
		period es.Interval
		target int
	}{
		{"before", es.Interval{Start: "2026-03-31", End: "2026-04-01"}, 0},
		{"at_half_open_boundary", es.Interval{Start: "2026-04-01", End: "2026-04-02"}, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v := row(1, "SYN-CODE")
			v.Kind = es.LocationCode
			v.Grain = "daily"
			v.Interval = tc.period
			rr := state(t, resolve(t, r, request(s, v)), es.Resolved)
			if rr.Canonical.Establishment != s.Establishments[tc.target].Meta.Ref {
				t.Fatal("code reuse chose wrong dated target")
			}
		})
	}
	v := row(1, "SYN-CODE")
	v.Kind = es.LocationCode
	v.Interval = es.Interval{}
	if _, err := r.Resolve(request(s, v)); !errors.Is(err, es.ErrRequest) {
		t.Fatalf("missing effective date inferred: %v", err)
	}
	v.Interval = es.Interval{Start: "2027-01-01", End: "2027-01-02"}
	q := request(s, v)
	q.Period = v.Interval
	state(t, resolve(t, r, q), es.Missing)
}

func TestOverlappingAliasesRemainAmbiguous(t *testing.T) {

	t.Run("same_id_reviewed_versions_remain_ambiguous", func(t *testing.T) {
		s := fixture(t)
		next := clone(s.Aliases[0])
		next.Meta.Ref.Revision++
		s.Aliases = append(s.Aliases, next)
		seal(&s)
		state(t, resolve(t, registry(t, s), request(s, row(1, "Synthetic Site A"))), es.Ambiguous)
	})
	for _, target := range []int{0, 1} {
		t.Run(fmt.Sprintf("target_%d", target), func(t *testing.T) {
			s := fixture(t)
			addAlias(&s, "alias.synthetic.overlap", "Synthetic Site A", target, es.EstablishmentLabel, april)
			seal(&s)
			q := request(s, row(1, "Synthetic Site A"))
			q.AllowedEstablishments = []string{"establishment.synthetic.a"}
			rr := state(t, resolve(t, registry(t, s), q), es.Ambiguous)
			if len(rr.Segments) != 1 || rr.Segments[0].State != es.Ambiguous || rr.Segments[0].Canonical != nil {
				t.Fatal("ambiguity selected an identity")
			}
		})
	}
	s := fixture(t)
	addAlias(&s, "alias.synthetic.partial-overlap", "Synthetic Site A", 1, es.EstablishmentLabel, es.Interval{Start: "2026-04-15", End: "2026-04-20"})
	seal(&s)
	rr := state(t, resolve(t, registry(t, s), request(s, row(1, "Synthetic Site A"))), es.Ambiguous)
	if len(rr.Segments) != 3 || rr.Segments[0].State != es.Resolved || rr.Segments[1].State != es.Ambiguous || rr.Segments[2].State != es.Resolved {
		t.Fatalf("lost overlap boundaries: %+v", rr.Segments)
	}
}

func TestMissingAndExactOnlyMatching(t *testing.T) {
	s := fixture(t)
	r := registry(t, s)
	for _, alias := range []string{"", " ", "synthetic site a", "Synthetic Site A ", " Synthetic Site A", "Synthetic  Site A", "Synthetic Site", "Synthetic Site \u0391", "000007"} {
		t.Run(fmt.Sprintf("%q", alias), func(t *testing.T) {
			rr := state(t, resolve(t, r, request(s, row(1, alias))), es.Missing)
			if len(rr.Segments) != 1 || rr.Segments[0].State != es.Missing {
				t.Fatal("missing alias lacks explicit segment")
			}
		})
	}
	state(t, resolve(t, r, request(s, row(1, "Synthetic Site A"))), es.Resolved)
}

func TestPostalSuggestionsNeverResolveIdentity(t *testing.T) {
	s := fixture(t)
	r := registry(t, s)
	got, err := r.SuggestPostal(s.Scope, "SYNTHETIC", "000007", april)
	if err != nil || len(got) != 2 {
		t.Fatalf("postal suggestions: %+v, %v", got, err)
	}
	for i, suggestion := range got {
		if suggestion.Geography != s.Geographies[i].Meta.Ref || !suggestion.RequiresReview || suggestion.ReviewState != es.Reviewed || suggestion.PostalCode != "000007" {
			t.Fatalf("lost geography-only provenance: %+v", suggestion)
		}
	}
	b, _ := json.Marshal(got)
	for _, forbidden := range []string{"\"entity\"", "\"establishment\"", "\"authorizes_access\"", "\"legal_qualification\""} {
		if bytes.Contains(b, []byte(forbidden)) {
			t.Fatalf("suggestion acquired identity/authority field %s", forbidden)
		}
	}
	for _, tc := range []struct{ country, postal string }{{"SYNTHETIC", "7"}, {"synthetic", "000007"}, {"SYNTHETIC", "000007 "}} {
		suggestions, err := r.SuggestPostal(s.Scope, tc.country, tc.postal, april)
		if err != nil || len(suggestions) != 0 {
			t.Fatalf("postal matching normalized or guessed: %+v %v", suggestions, err)
		}
	}
	if _, err := r.SuggestPostal(es.Scope{Tenant: "tenant.other", Organization: s.Scope.Organization}, "SYNTHETIC", "000007", april); !errors.Is(err, es.ErrRequest) {
		t.Fatal("cross-scope postal suggestions admitted")
	}
	state(t, resolve(t, r, request(s, row(1, "000007"))), es.Missing)
	q := request(s, row(1, "Synthetic Site B"))
	q.AllowedEstablishments = []string{"establishment.synthetic.a"}
	state(t, resolve(t, r, q), es.OutsideScope)
	s.Geographies[0].Meta.State = es.Proposed
	seal(&s)
	got, err = registry(t, s).SuggestPostal(s.Scope, "SYNTHETIC", "000007", april)
	if err != nil || got[0].ReviewState != es.Proposed || !got[0].RequiresReview {
		t.Fatal("postal suggestion promoted unreviewed geography")
	}
}

func TestMixedStatesAccountForEveryPhysicalRow(t *testing.T) {
	s := fixture(t)
	addAlias(&s, "alias.synthetic.amb-a", "Synthetic Ambiguous", 0, es.EstablishmentLabel, fullYear)
	addAlias(&s, "alias.synthetic.amb-b", "Synthetic Ambiguous", 1, es.EstablishmentLabel, fullYear)
	addAlias(&s, "alias.synthetic.proposed", "Synthetic Proposed", 0, es.EstablishmentLabel, fullYear)
	s.Aliases[len(s.Aliases)-1].Meta.State = es.Proposed
	addAlias(&s, "alias.synthetic.collision", "Synthetic Alternate A", 0, es.EstablishmentLabel, fullYear)
	next := clone(s.Establishments[0])
	next.Meta.Ref.ID = "establishment.synthetic.c"
	next.Geography = s.Geographies[1].Meta.Ref
	s.Establishments = append(s.Establishments, next)
	addAlias(&s, "alias.synthetic.switch-a", "Synthetic Switch", 0, es.EstablishmentLabel, es.Interval{Start: fullYear.Start, End: "2026-04-15"})
	addAlias(&s, "alias.synthetic.switch-b", "Synthetic Switch", 2, es.EstablishmentLabel, es.Interval{Start: "2026-04-15", End: fullYear.End})
	for i := 0; i <= es.MaxMatchesPerRow; i++ {
		addAlias(&s, fmt.Sprintf("alias.synthetic.bounded.%d", i), "Synthetic Bounded", 0, es.EstablishmentLabel, fullYear)
	}
	seal(&s)
	rows := []es.Row{row(1, "Synthetic Site A"), row(2, "Synthetic Missing"), row(3, "Synthetic Ambiguous"), row(4, "Synthetic Proposed"), row(5, "Synthetic Site B"), row(6, "Synthetic Switch"), row(7, "Synthetic Site A"), row(8, "Synthetic Alternate A"), row(9, "Synthetic Bounded")}
	rows[7].SubjectKey = rows[6].SubjectKey
	q := request(s, rows...)
	q.AllowedEstablishments = []string{"establishment.synthetic.a", "establishment.synthetic.c"}
	out := resolve(t, registry(t, s), q)
	want := es.Counts{Total: 9, Resolved: 1, Missing: 1, Ambiguous: 1, Unverified: 1, OutsideScope: 1, IntervalChange: 1, Collision: 2, Bounded: 1}
	if out.Counts != want || out.Complete {
		t.Fatalf("want %+v, got %+v", want, out.Counts)
	}
	for i, wantState := range []es.State{es.Resolved, es.Missing, es.Ambiguous, es.Unverified, es.OutsideScope, es.IntervalChange, es.Collision, es.Collision, es.Bounded} {
		if out.Rows[i].State != wantState {
			t.Fatalf("row %d: want %s, got %s", i+1, wantState, out.Rows[i].State)
		}
	}
}

func TestIntervalChangesRequireAllocation(t *testing.T) {
	s := fixture(t)
	addAlias(&s, "alias.synthetic.interval-a", "Synthetic Change", 0, es.EstablishmentLabel, es.Interval{Start: fullYear.Start, End: "2026-04-15"})
	addAlias(&s, "alias.synthetic.interval-b", "Synthetic Change", 1, es.EstablishmentLabel, es.Interval{Start: "2026-04-15", End: fullYear.End})
	seal(&s)
	r := registry(t, s)
	for _, grain := range []string{"monthly", "daily"} {
		t.Run(grain, func(t *testing.T) {
			v := row(1, "Synthetic Change")
			v.Grain = grain
			rr := state(t, resolve(t, r, request(s, v)), es.IntervalChange)
			if len(rr.Segments) != 2 || rr.Segments[0].Interval != (es.Interval{Start: april.Start, End: "2026-04-15"}) || rr.Segments[1].Interval != (es.Interval{Start: "2026-04-15", End: april.End}) {
				t.Fatalf("wrong half-open segments: %+v", rr.Segments)
			}
			for _, segment := range rr.Segments {
				if segment.State != es.Resolved || segment.Canonical == nil {
					t.Fatal("lost individually resolved interval evidence")
				}
			}
		})
	}
	left, right := row(1, "Synthetic Change"), row(2, "Synthetic Change")
	left.Interval = es.Interval{Start: "2026-04-14", End: "2026-04-15"}
	right.Interval = es.Interval{Start: "2026-04-15", End: "2026-04-16"}
	left.Grain, right.Grain = "daily", "daily"
	if out := resolve(t, r, request(s, left, right)); !out.Complete {
		t.Fatal("precisely dated rows should each resolve")
	}
	t.Run("alias_change_without_identity_change", func(t *testing.T) {
		same := clone(s)
		same.Aliases[len(same.Aliases)-1].Establishment = same.Establishments[0].Meta.Ref
		seal(&same)
		rr := state(t, resolve(t, registry(t, same), request(same, row(1, "Synthetic Change"))), es.Resolved)
		if len(rr.Segments) != 2 || rr.Segments[0].Alias == rr.Segments[1].Alias {
			t.Fatal("alias-version provenance erased")
		}
	})
	t.Run("uncovered_interval_remains_missing", func(t *testing.T) {
		gap := clone(s)
		gap.Aliases[len(gap.Aliases)-1].Meta.Valid.Start = "2026-04-16"
		seal(&gap)
		rr := state(t, resolve(t, registry(t, gap), request(gap, row(1, "Synthetic Change"))), es.Missing)
		if len(rr.Segments) != 3 || rr.Segments[1].State != es.Missing || rr.Segments[1].Canonical != nil {
			t.Fatal("uncovered day was allocated")
		}
	})
}

func TestEntityAndGeographyVersionChanges(t *testing.T) {
	for _, tc := range []struct {
		name              string
		entity, geography bool
	}{{"entity", true, false}, {"geography", false, true}, {"both", true, true}} {
		t.Run(tc.name, func(t *testing.T) {
			s := transitioned(fixture(t), tc.entity, tc.geography)
			r := registry(t, s)
			v := row(1, "Synthetic Site A")
			v.Interval = es.Interval{Start: "2026-03-15", End: "2026-04-15"}
			rr := state(t, resolve(t, r, request(s, v)), es.IntervalChange)
			if len(rr.Segments) != 2 {
				t.Fatalf("want exact version boundary, got %+v", rr.Segments)
			}
			old, next := rr.Segments[0].Canonical, rr.Segments[1].Canonical
			if old.Establishment.ID != next.Establishment.ID || old.Establishment.Revision != 1 || next.Establishment.Revision != 2 {
				t.Fatal("establishment continuity/version pins lost")
			}
			if (old.Entity != next.Entity) != tc.entity || (old.Geography != next.Geography) != tc.geography {
				t.Fatal("independent entity/geography version changes collapsed")
			}
			if state(t, resolve(t, r, request(s, row(1, "Synthetic Site A"))), es.Resolved).Canonical.Establishment != next.Establishment {
				t.Fatal("post-change date selected historical version")
			}
		})
	}
}

func TestCanonicalCollisionsAcrossAliasesAndGrains(t *testing.T) {
	s := fixture(t)
	addAlias(&s, "alias.synthetic.collision", "Synthetic Alternate A", 0, es.EstablishmentLabel, fullYear)
	seal(&s)
	r := registry(t, s)
	for _, tc := range []struct {
		name      string
		change    func(*es.Row)
		collision bool
	}{
		{"same_subject_field", func(v *es.Row) {}, true},
		{"different_table", func(v *es.Row) { v.Ref.TableID = "table.other" }, true},
		{"monthly_daily_shared_field", func(v *es.Row) { v.Grain = "daily"; v.Interval = es.Interval{Start: "2026-04-10", End: "2026-04-11"} }, true},
		{"different_subject", func(v *es.Row) { v.SubjectKey = "subject.other" }, false},
		{"different_semantics", func(v *es.Row) { v.SemanticFields = []string{"synthetic.other.v1"} }, false},
		{"distinct_establishment", func(v *es.Row) { v.Alias = "Synthetic Site B" }, false},
		{"adjacent_half_open_interval", func(v *es.Row) { v.Interval = es.Interval{Start: "2026-05-01", End: "2026-06-01"} }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, b := row(1, "Synthetic Site A"), row(2, "Synthetic Alternate A")
			b.SubjectKey = a.SubjectKey
			tc.change(&b)
			q := request(s, a, b)
			before := clone(q)
			out := resolve(t, r, q)
			want := es.Resolved
			if tc.collision {
				want = es.Collision
			}
			for _, rr := range out.Rows {
				if rr.State != want {
					t.Fatalf("want %s, got %+v", want, out.Rows)
				}
			}
			if !reflect.DeepEqual(q, before) {
				t.Fatal("source rows were merged or mutated")
			}
		})
	}
	t.Run("overlap_chain_marks_every_authority", func(t *testing.T) {
		rows := []es.Row{row(1, "Synthetic Site A"), row(2, "Synthetic Alternate A"), row(3, "Synthetic Site A")}
		rows[0].Interval = es.Interval{Start: "2026-04-01", End: "2026-04-12"}
		rows[1].Interval = es.Interval{Start: "2026-04-10", End: "2026-04-20"}
		rows[2].Interval = es.Interval{Start: "2026-04-18", End: "2026-04-25"}
		for i := range rows {
			rows[i].SubjectKey = "subject.shared"
		}
		if out := resolve(t, r, request(s, rows...)); out.Counts.Collision != 3 {
			t.Fatalf("collision chain lost a row: %+v", out)
		}
	})
}

func TestExactVersionAndDigestPinsRejectStaleSnapshots(t *testing.T) {
	s := fixture(t)
	r := registry(t, s)
	q := request(s, row(1, "Synthetic Site A"))
	original := resolve(t, r, q)
	for _, tc := range []struct {
		name   string
		change func(*es.Ref)
	}{
		{"id", func(v *es.Ref) { v.ID = "snapshot.other" }}, {"revision", func(v *es.Ref) { v.Revision++ }},
		{"digest", func(v *es.Ref) { v.Digest = syntheticRef("different.content").Digest }}, {"missing", func(v *es.Ref) { *v = es.Ref{} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stale := clone(q)
			tc.change(&stale.ExpectedSnapshot)
			if _, err := r.Resolve(stale); !errors.Is(err, es.ErrStale) {
				t.Fatalf("stale snapshot admitted: %v", err)
			}
		})
	}
	for _, component := range []string{"revision", "digest", "id"} {
		t.Run("source_"+component, func(t *testing.T) {
			changed := clone(q)
			switch component {
			case "revision":
				changed.Source.Revision++
			case "digest":
				changed.Source.Digest = syntheticRef("different.source").Digest
			case "id":
				changed.Source.ID = "source.snapshot.other"
			}
			if out := resolve(t, r, changed); out.Digest == original.Digest {
				t.Fatal("result digest ignored exact source pin")
			}
		})
	}
	t.Run("invalid_source_ref", func(t *testing.T) {
		bad := clone(q)
		bad.Source.Digest = "not-a-digest"
		if _, err := r.Resolve(bad); !errors.Is(err, es.ErrRequest) {
			t.Fatal("invalid source pin admitted")
		}
	})
	t.Run("changed_record_content_requires_new_pin", func(t *testing.T) {
		bad := clone(s)
		bad.Geographies[0].LocalArea = "Synthetic edited area"
		bad.Ref.Digest = es.SnapshotDigest(bad)
		if _, err := es.New(bad); !errors.Is(err, es.ErrSnapshot) {
			t.Fatal("changed geography accepted with old record digest")
		}
	})
	t.Run("reference_digest_is_exact", func(t *testing.T) {
		bad := clone(s)
		bad.Aliases[0].Establishment.Digest = syntheticRef("wrong.establishment").Digest
		bad.Aliases[0].Meta.Ref.Digest = es.AliasDigest(bad.Aliases[0])
		bad.Ref.Digest = es.SnapshotDigest(bad)
		if _, err := es.New(bad); !errors.Is(err, es.ErrSnapshot) {
			t.Fatal("reference matched only by id/revision")
		}
	})
	changed := clone(s)
	changed.Geographies[0].LocalArea = "Synthetic corrected area"
	changed.Ref.Revision++
	seal(&changed)
	updated := registry(t, changed)
	if _, err := updated.Resolve(q); !errors.Is(err, es.ErrStale) {
		t.Fatal("new selected snapshot accepted old expectation")
	}
	if out := resolve(t, r, q); !reflect.DeepEqual(out, original) {
		t.Fatal("new registry changed retained old snapshot")
	}
	q.ExpectedSnapshot = changed.Ref
	if out := resolve(t, updated, q); out.Digest == original.Digest || out.Rows[0].Canonical.Geography == original.Rows[0].Canonical.Geography {
		t.Fatal("updated dependencies not reflected in result pins")
	}
}

func TestImmutableCopiesAndConcurrentReads(t *testing.T) {

	// These probes isolate each immutable record kind from dependency revisions,
	// so an unrelated newer alias cannot accidentally make a rollback test pass.
	probeMeta := func(s *es.Snapshot, layer string) *es.Metadata {
		switch layer {
		case "entity":
			return &s.Entities[len(s.Entities)-1].Meta
		case "geography":
			return &s.Geographies[len(s.Geographies)-1].Meta
		case "establishment":
			return &s.Establishments[len(s.Establishments)-1].Meta
		default:
			return &s.Aliases[len(s.Aliases)-1].Meta
		}
	}
	probeFixture := func(layer string, valid es.Interval) es.Snapshot {
		s := fixture(t)
		switch layer {
		case "entity":
			v := clone(s.Entities[0])
			v.Meta.Ref.ID = "entity.synthetic.history"
			s.Entities = append(s.Entities, v)
		case "geography":
			v := clone(s.Geographies[0])
			v.Meta.Ref.ID = "geography.synthetic.history"
			s.Geographies = append(s.Geographies, v)
		case "establishment":
			v := clone(s.Establishments[0])
			v.Meta.Ref.ID = "establishment.synthetic.history"
			s.Establishments = append(s.Establishments, v)
		default:
			v := clone(s.Aliases[0])
			v.Meta.Ref.ID = "alias.synthetic.history"
			v.Lexeme = "Synthetic History"
			s.Aliases = append(s.Aliases, v)
		}
		probeMeta(&s, layer).Valid = valid
		seal(&s)
		return s
	}
	laterView := func(selected, current es.Snapshot) es.Snapshot {
		s := clone(selected)
		s.Ref.Revision = current.Ref.Revision + 1
		at, err := time.Parse(time.RFC3339Nano, current.AsOf)
		if err != nil {
			t.Fatal(err)
		}
		s.AsOf = at.AddDate(0, 0, 1).Format(time.RFC3339Nano)
		seal(&s)
		return s
	}
	nextProbe := func(current es.Snapshot, layer string, review es.ReviewState, valid es.Interval) es.Snapshot {
		s := laterView(current, current)
		m := probeMeta(&s, layer)
		previous := m.Ref
		m.Ref.Revision++
		m.Supersedes = &previous
		m.State = review
		m.Valid = valid
		m.RecordedAt = s.AsOf
		seal(&s)
		return s
	}
	probeQuery := func(s es.Snapshot, layer string, span es.Interval) es.Request {
		v := row(1, "Synthetic Site A")
		if layer == "alias" {
			v.Alias = "Synthetic History"
		}
		v.Interval = span
		return request(s, v)
	}
	for _, layer := range []string{"entity", "geography", "establishment", "alias"} {
		for _, headState := range []es.ReviewState{es.Reviewed, es.Revoked} {
			t.Run("advance_rejects_observed_rollback/"+layer+"/"+string(headState), func(t *testing.T) {
				original := probeFixture(layer, fullYear)
				old := registry(t, original)
				originalSnapshot := old.Snapshot()
				originalQuery := probeQuery(original, layer, april)
				originalResult := resolve(t, old, originalQuery)
				head := nextProbe(original, layer, headState, fullYear)
				advanced, err := old.Advance(head)
				if err != nil {
					t.Fatalf("admit exact %s head: %v", headState, err)
				}
				if layer == "alias" {
					want := es.Resolved
					if headState == es.Revoked {
						want = es.Unverified
					}
					state(t, resolve(t, advanced, probeQuery(head, layer, april)), want)
				}
				rollback := laterView(original, head)
				if _, err := advanced.Advance(rollback); !errors.Is(err, es.ErrSnapshot) {
					t.Fatalf("exact old %s revision reselected after %s: %v", layer, headState, err)
				}
				omitted := laterView(head, head)
				switch layer {
				case "entity":
					omitted.Entities = omitted.Entities[:len(omitted.Entities)-1]
				case "geography":
					omitted.Geographies = omitted.Geographies[:len(omitted.Geographies)-1]
				case "establishment":
					omitted.Establishments = omitted.Establishments[:len(omitted.Establishments)-1]
				case "alias":
					omitted.Aliases = omitted.Aliases[:len(omitted.Aliases)-1]
				}
				seal(&omitted)
				withoutHead, err := advanced.Advance(omitted)
				if err != nil {
					t.Fatalf("omit selected head: %v", err)
				}
				rollback = laterView(original, omitted)
				if _, err := withoutHead.Advance(rollback); !errors.Is(err, es.ErrSnapshot) {
					t.Fatalf("omitting %s head forgot its rollback fence: %v", layer, err)
				}
				if !reflect.DeepEqual(old.Snapshot(), originalSnapshot) || !reflect.DeepEqual(resolve(t, old, originalQuery), originalResult) {
					t.Fatal("new heads or rejected rollbacks mutated the old registry")
				}
				if advanced.Snapshot().Ref != head.Ref || withoutHead.Snapshot().Ref != omitted.Ref {
					t.Fatal("failed rollback changed a retained snapshot")
				}
			})
			t.Run("advance_allows_disjoint_history/"+layer+"/"+string(headState), func(t *testing.T) {
				earlier := es.Interval{Start: fullYear.Start, End: april.Start}
				later := es.Interval{Start: april.Start, End: fullYear.End}
				original := probeFixture(layer, earlier)
				old := registry(t, original)
				head := nextProbe(original, layer, headState, later)
				advanced, err := old.Advance(head)
				if err != nil {
					t.Fatalf("admit disjoint head: %v", err)
				}
				historical := laterView(original, head)
				selected, err := advanced.Advance(historical)
				if err != nil {
					t.Fatalf("disjoint historical interval falsely treated as rollback: %v", err)
				}
				state(t, resolve(t, selected, probeQuery(historical, layer, es.Interval{Start: "2026-03-01", End: april.Start})), es.Resolved)
				if !reflect.DeepEqual(old.Snapshot(), registry(t, original).Snapshot()) {
					t.Fatal("selecting disjoint history mutated its original registry")
				}
			})
		}
		t.Run("advance_proposed_head_does_not_displace_reviewed/"+layer, func(t *testing.T) {
			original := probeFixture(layer, fullYear)
			old := registry(t, original)
			proposal := nextProbe(original, layer, es.Proposed, fullYear)
			proposed, err := old.Advance(proposal)
			if err != nil {
				t.Fatalf("admit proposed revision: %v", err)
			}
			reviewed := laterView(original, proposal)
			retained, err := proposed.Advance(reviewed)
			if err != nil {
				t.Fatalf("proposal displaced reviewed history: %v", err)
			}
			state(t, resolve(t, retained, probeQuery(reviewed, layer, april)), es.Resolved)
			if !reflect.DeepEqual(old.Snapshot(), registry(t, original).Snapshot()) {
				t.Fatal("proposal mutated the old reviewed registry")
			}
		})
		t.Run("advance_requires_immediate_predecessor/"+layer, func(t *testing.T) {
			original := probeFixture(layer, fullYear)
			old := registry(t, original)
			next := nextProbe(original, layer, es.Reviewed, fullYear)
			missing := clone(next)
			probeMeta(&missing, layer).Supersedes = nil
			seal(&missing)
			registry(t, missing) // Structural validity alone must not authorize advancement.
			if _, err := old.Advance(missing); !errors.Is(err, es.ErrSnapshot) {
				t.Fatalf("known %s identity omitted Supersedes: %v", layer, err)
			}
			second, err := old.Advance(next)
			if err != nil {
				t.Fatalf("exact immediate predecessor rejected: %v", err)
			}
			third := nextProbe(next, layer, es.Reviewed, fullYear)
			skipped := clone(third)
			first := probeMeta(&original, layer).Ref
			probeMeta(&skipped, layer).Supersedes = &first
			seal(&skipped)
			registry(t, skipped)
			if _, err := second.Advance(skipped); !errors.Is(err, es.ErrSnapshot) {
				t.Fatalf("%s revision skipped an observed immediate predecessor: %v", layer, err)
			}
			accepted, err := second.Advance(third)
			if err != nil {
				t.Fatalf("exact latest predecessor rejected after invalid attempt: %v", err)
			}
			if accepted.Snapshot().Ref != third.Ref || second.Snapshot().Ref != next.Ref || old.Snapshot().Ref != original.Ref {
				t.Fatal("advancement mutated a retained registry")
			}
		})
	}
	t.Run("advance_predecessor_in_same_selected_view", func(t *testing.T) {
		original := probeFixture("alias", es.Interval{Start: fullYear.Start, End: "2026-02-01"})
		old := registry(t, original)
		next := nextProbe(original, "alias", es.Reviewed, es.Interval{Start: "2026-02-01", End: "2026-03-01"})
		third := clone(next.Aliases[len(next.Aliases)-1])
		secondPin := third.Meta.Ref
		third.Meta.Ref.Revision++
		third.Meta.Supersedes = &secondPin
		third.Meta.Valid = es.Interval{Start: "2026-03-01", End: april.Start}
		next.Aliases = append(next.Aliases, third)
		seal(&next)
		bad := clone(next)
		firstPin := probeMeta(&original, "alias").Ref
		probeMeta(&bad, "alias").Supersedes = &firstPin
		seal(&bad)
		if _, err := old.Advance(bad); !errors.Is(err, es.ErrSnapshot) {
			t.Fatalf("revision skipped predecessor introduced in same selected view: %v", err)
		}
		accepted, err := old.Advance(next)
		if err != nil {
			t.Fatalf("exact combined-history predecessor rejected: %v", err)
		}
		for _, span := range []es.Interval{{Start: "2026-02-01", End: "2026-03-01"}, {Start: "2026-03-01", End: april.Start}} {
			state(t, resolve(t, accepted, probeQuery(next, "alias", span)), es.Resolved)
		}
	})

	t.Run("advance_retains_immutable_history", func(t *testing.T) {
		original := fixture(t)
		old := registry(t, original)
		originalQuery := request(original, row(1, "Synthetic Site A"))
		originalResult := resolve(t, old, originalQuery)
		appended := clone(original)
		appended.Ref.Revision++
		appended.AsOf = "2026-01-03T00:00:00Z"
		addAlias(&appended, "alias.synthetic.appended", "Synthetic Appended A", 0, es.EstablishmentLabel, fullYear)
		seal(&appended)
		advanced, err := old.Advance(appended)
		if err != nil {
			t.Fatalf("valid append: %v", err)
		}
		state(t, resolve(t, advanced, request(appended, row(1, "Synthetic Appended A"))), es.Resolved)
		state(t, resolve(t, old, request(original, row(1, "Synthetic Appended A"))), es.Missing)
		if got := resolve(t, old, originalQuery); !reflect.DeepEqual(got, originalResult) {
			t.Fatal("Advance changed old registry")
		}
		// A selected view may omit old aliases, but the local history must not
		// forget their immutable pins when they are presented again later.
		omitted := clone(appended)
		omitted.Ref.Revision++
		omitted.AsOf = "2026-01-04T00:00:00Z"
		omitted.Aliases = omitted.Aliases[:2]
		seal(&omitted)
		retained, err := advanced.Advance(omitted)
		if err != nil {
			t.Fatalf("valid selected-view omission: %v", err)
		}
		rebound := clone(appended)
		rebound.Ref.Revision = omitted.Ref.Revision + 1
		rebound.AsOf = "2026-01-05T00:00:00Z"
		rebound.Aliases[2].Lexeme = "Synthetic Rebound A"
		seal(&rebound)
		if _, err := retained.Advance(rebound); !errors.Is(err, es.ErrSnapshot) {
			t.Fatalf("omitted immutable alias version rebound: %v", err)
		}
		appended.Aliases[2].Meta.Evidence[0].ID = "mutated.advance.input"
		for _, a := range advanced.Snapshot().Aliases {
			if a.Meta.Evidence[0].ID == "mutated.advance.input" {
				t.Fatal("Advance retained mutable input")
			}
		}
	})
	t.Run("advance_exact_revisions_and_supersession", func(t *testing.T) {
		original := fixture(t)
		old := registry(t, original)
		replacement := func(revision int64) es.Snapshot {
			s := clone(original)
			s.Ref.Revision++
			s.AsOf = "2026-01-03T00:00:00Z"
			entity, geography, establishment, alias := s.Entities[0].Meta.Ref, s.Geographies[0].Meta.Ref, s.Establishments[0].Meta.Ref, s.Aliases[0].Meta.Ref
			s.Entities[0].Meta.Ref.Revision = revision
			s.Entities[0].Meta.Supersedes = &entity
			s.Geographies[0].Meta.Ref.Revision = revision
			s.Geographies[0].Meta.Supersedes = &geography
			s.Geographies[0].LocalArea = "Synthetic revised area"
			s.Establishments[0].Meta.Ref.Revision = revision
			s.Establishments[0].Meta.Supersedes = &establishment
			s.Establishments[0].Entity.Revision = revision
			s.Establishments[0].Geography.Revision = revision
			s.Aliases[0].Meta.Ref.Revision = revision
			s.Aliases[0].Meta.Supersedes = &alias
			s.Aliases[0].Establishment.Revision = revision
			seal(&s)
			return s
		}
		next := replacement(3)
		advanced, err := old.Advance(next)
		if err != nil {
			t.Fatalf("valid new exact revisions: %v", err)
		}
		got := state(t, resolve(t, advanced, request(next, row(1, "Synthetic Site A"))), es.Resolved)
		if got.Canonical.Entity.Revision != 3 || got.Canonical.Geography.Revision != 3 || got.Canonical.Establishment.Revision != 3 {
			t.Fatal("Advance did not select new exact versions")
		}
		lower := replacement(2)
		lower.Ref.Revision = 3
		lower.AsOf = "2026-01-04T00:00:00Z"
		seal(&lower)
		if _, err := advanced.Advance(lower); !errors.Is(err, es.ErrSnapshot) {
			t.Fatalf("newly introduced revision went backwards: %v", err)
		}
		for _, layer := range []string{"entity", "geography", "establishment", "alias"} {
			t.Run(layer, func(t *testing.T) {
				bad := replacement(2)
				switch layer {
				case "entity":
					bad.Entities[0].Meta.Supersedes.Digest = syntheticRef("wrong.prior").Digest
				case "geography":
					bad.Geographies[0].Meta.Supersedes.Digest = syntheticRef("wrong.prior").Digest
				case "establishment":
					bad.Establishments[0].Meta.Supersedes.Digest = syntheticRef("wrong.prior").Digest
				case "alias":
					bad.Aliases[0].Meta.Supersedes.Digest = syntheticRef("wrong.prior").Digest
				}
				seal(&bad)
				if _, err := old.Advance(bad); !errors.Is(err, es.ErrSnapshot) {
					t.Fatalf("inexact %s supersession accepted: %v", layer, err)
				}
			})
		}
	})
	t.Run("advance_preconditions_and_rebinding", func(t *testing.T) {
		s := fixture(t)
		r := registry(t, s)
		for _, tc := range []struct {
			name string
			edit func(*es.Snapshot)
		}{
			{"snapshot_id", func(s *es.Snapshot) { s.Ref.ID = "snapshot.other" }},
			{"scope", func(s *es.Snapshot) { s.Scope.Tenant = "tenant.other" }},
			{"non_increasing_snapshot_revision", func(s *es.Snapshot) { s.Ref.Revision = 1 }},
			{"older_as_of", func(s *es.Snapshot) { s.AsOf = "2026-01-01T00:00:00Z" }},
			{"malformed_as_of", func(s *es.Snapshot) { s.AsOf = "not-a-timestamp" }},
		} {
			t.Run(tc.name, func(t *testing.T) {
				next := clone(s)
				next.Ref.Revision++
				next.AsOf = "2026-01-03T00:00:00Z"
				tc.edit(&next)
				seal(&next)
				if _, err := r.Advance(next); !errors.Is(err, es.ErrStale) {
					t.Fatalf("Advance precondition admitted: %v", err)
				}
			})
		}
		rebound := clone(s)
		rebound.Ref.Revision++
		rebound.AsOf = "2026-01-03T00:00:00Z"
		rebound.Aliases[0].Lexeme = "Synthetic Rebound A"
		seal(&rebound)
		if _, err := r.Advance(rebound); !errors.Is(err, es.ErrSnapshot) {
			t.Fatalf("existing ID/revision rebound: %v", err)
		}
		differentKind := clone(s)
		differentKind.Ref.Revision++
		differentKind.AsOf = "2026-01-03T00:00:00Z"
		differentKind.Entities = differentKind.Entities[1:]
		differentKind.Establishments = differentKind.Establishments[1:]
		differentKind.Aliases = differentKind.Aliases[1:]
		addAlias(&differentKind, "entity.synthetic.a", "Synthetic Kind Reuse", 0, es.EstablishmentLabel, fullYear)
		differentKind.Aliases[len(differentKind.Aliases)-1].Meta.Ref.Revision = 2
		seal(&differentKind)
		if _, err := r.Advance(differentKind); !errors.Is(err, es.ErrSnapshot) {
			t.Fatalf("historical identity changed kind: %v", err)
		}
		var nilRegistry *es.Registry
		if _, err := nilRegistry.Advance(s); !errors.Is(err, es.ErrStale) {
			t.Fatal("nil Advance did not fail closed")
		}
	})
	s := transitioned(fixture(t), true, true)
	r := registry(t, s)
	q := request(s, row(1, "Synthetic Site A"))
	q.Rows[0].SemanticFields = []string{"synthetic.z.v1", "synthetic.a.v1"}
	before := clone(q)
	baseline := resolve(t, r, q)
	if !reflect.DeepEqual(q, before) {
		t.Fatal("Resolve mutated request field order")
	}
	s.Entities[0].Meta.Evidence[0].ID = "mutated.input"
	s.Aliases[0].Lexeme = "mutated"
	s.Establishments[len(s.Establishments)-1].Meta.Supersedes.ID = "mutated.input"
	s.Geographies[0].State = "mutated"
	exported := r.Snapshot()
	exported.Entities[0].Meta.Evidence[0].ID = "mutated.snapshot"
	for i := range exported.Establishments {
		if exported.Establishments[i].Meta.Supersedes != nil {
			exported.Establishments[i].Meta.Supersedes.ID = "mutated.snapshot"
		}
	}
	exported.Aliases = nil
	copyResult := resolve(t, r, q)
	copyResult.Rows[0].Canonical.Entity.ID = "mutated.result"
	copyResult.Rows[0].Segments[0].Canonical.Geography.ID = "mutated.segment"
	copyResult.Rows[0].Segments = nil
	if after := resolve(t, r, q); !reflect.DeepEqual(after, baseline) {
		t.Fatal("input or output mutation reached registry")
	}
	const workers, reads = 12, 20
	var wg sync.WaitGroup
	failures := make(chan string, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < reads; j++ {
				out, err := r.Resolve(q)
				if err != nil || !reflect.DeepEqual(out, baseline) {
					failures <- fmt.Sprintf("concurrent Resolve: %v", err)
					return
				}
				out.Rows[0].Canonical.Entity.ID = "private.output.mutation"
				snapshot := r.Snapshot()
				snapshot.Entities[0].Meta.Evidence[0].ID = "private.snapshot.mutation"
				if _, err := r.SuggestPostal(q.Scope, "SYNTHETIC", "000007", april); err != nil {
					failures <- fmt.Sprintf("concurrent SuggestPostal: %v", err)
					return
				}
			}
		}()
	}
	wg.Wait()
	close(failures)
	for failure := range failures {
		t.Error(failure)
	}
	if after := resolve(t, r, q); !reflect.DeepEqual(after, baseline) {
		t.Fatal("concurrent reader mutated registry")
	}
}

func TestMalformedRecordsReferencesAndDuplicates(t *testing.T) {

	for _, layer := range []string{"entity", "geography", "establishment", "alias"} {
		for _, revokedRevision := range []int64{1, 2} {
			t.Run(fmt.Sprintf("overlapping_reviewed_revoked/%s/revoked_revision_%d", layer, revokedRevision), func(t *testing.T) {
				s := fixture(t)
				switch layer {
				case "entity":
					next := clone(s.Entities[0])
					next.Meta.Ref.Revision = 2
					if revokedRevision == 1 {
						s.Entities[0].Meta.State = es.Revoked
					} else {
						next.Meta.State = es.Revoked
					}
					s.Entities = append(s.Entities, next)
				case "geography":
					next := clone(s.Geographies[0])
					next.Meta.Ref.Revision = 2
					if revokedRevision == 1 {
						s.Geographies[0].Meta.State = es.Revoked
					} else {
						next.Meta.State = es.Revoked
					}
					s.Geographies = append(s.Geographies, next)
				case "establishment":
					next := clone(s.Establishments[0])
					next.Meta.Ref.Revision = 2
					if revokedRevision == 1 {
						s.Establishments[0].Meta.State = es.Revoked
					} else {
						next.Meta.State = es.Revoked
					}
					s.Establishments = append(s.Establishments, next)
				case "alias":
					next := clone(s.Aliases[0])
					next.Meta.Ref.Revision = 2
					if revokedRevision == 1 {
						s.Aliases[0].Meta.State = es.Revoked
					} else {
						next.Meta.State = es.Revoked
					}
					s.Aliases = append(s.Aliases, next)
				}
				seal(&s)
				if _, err := es.New(s); !errors.Is(err, es.ErrSnapshot) {
					t.Fatalf("overlapping reviewed/revoked %s versions admitted: %v", layer, err)
				}
			})
		}
	}
	for _, tc := range []struct {
		name string
		edit func(*es.Snapshot)
	}{
		{"schema", func(s *es.Snapshot) { s.Schema = "unknown" }}, {"not_test_only", func(s *es.Snapshot) { s.TestOnly = false }},
		{"empty_scope", func(s *es.Snapshot) { s.Scope.Tenant = "" }}, {"invalid_as_of", func(s *es.Snapshot) { s.AsOf = "yesterday" }},
		{"empty_records", func(s *es.Snapshot) { s.Entities = nil; s.Geographies = nil; s.Establishments = nil; s.Aliases = nil }},
		{"record_id", func(s *es.Snapshot) { s.Entities[0].Meta.Ref.ID = "bad id" }}, {"record_revision", func(s *es.Snapshot) { s.Entities[0].Meta.Ref.Revision = 0 }},
		{"invalid_date", func(s *es.Snapshot) { s.Aliases[0].Meta.Valid.Start = "2026-02-30" }}, {"empty_interval", func(s *es.Snapshot) { s.Aliases[0].Meta.Valid.End = s.Aliases[0].Meta.Valid.Start }},
		{"invalid_recorded_at", func(s *es.Snapshot) { s.Aliases[0].Meta.RecordedAt = "2026-01-01" }}, {"recorded_after_as_of", func(s *es.Snapshot) { s.Aliases[0].Meta.RecordedAt = "2026-01-03T00:00:00Z" }},
		{"unknown_review_state", func(s *es.Snapshot) { s.Aliases[0].Meta.State = "approved" }}, {"missing_evidence", func(s *es.Snapshot) { s.Aliases[0].Meta.Evidence = nil }},
		{"invalid_evidence_ref", func(s *es.Snapshot) { s.Aliases[0].Meta.Evidence[0].Digest = "" }}, {"duplicate_evidence", func(s *es.Snapshot) {
			s.Aliases[0].Meta.Evidence = append(s.Aliases[0].Meta.Evidence, s.Aliases[0].Meta.Evidence[0])
		}},
		{"missing_review_ref", func(s *es.Snapshot) { s.Aliases[0].Meta.Review = es.Ref{} }}, {"uppercase_review_digest", func(s *es.Snapshot) {
			s.Aliases[0].Meta.Review.Digest = strings.ToUpper(s.Aliases[0].Meta.Review.Digest)
		}},
		{"supersedes_other_id", func(s *es.Snapshot) {
			v := syntheticRef("other.id")
			s.Aliases[0].Meta.Ref.Revision = 2
			s.Aliases[0].Meta.Supersedes = &v
		}},
		{"supersedes_same_revision", func(s *es.Snapshot) { v := s.Aliases[0].Meta.Ref; s.Aliases[0].Meta.Supersedes = &v }},
		{"missing_country", func(s *es.Snapshot) { s.Geographies[0].Country = "" }}, {"missing_state", func(s *es.Snapshot) { s.Geographies[0].State = "" }},
		{"newline_local_area", func(s *es.Snapshot) { s.Geographies[0].LocalArea = "synthetic\narea" }},
		{"unknown_entity", func(s *es.Snapshot) { s.Establishments[0].Entity = syntheticRef("entity.missing") }}, {"unknown_geography", func(s *es.Snapshot) { s.Establishments[0].Geography = syntheticRef("geography.missing") }},
		{"unknown_establishment", func(s *es.Snapshot) { s.Aliases[0].Establishment = syntheticRef("establishment.missing") }},
		{"entity_does_not_cover_establishment", func(s *es.Snapshot) { s.Entities[0].Meta.Valid.End = "2026-06-01" }}, {"geography_does_not_cover_establishment", func(s *es.Snapshot) { s.Geographies[0].Meta.Valid.Start = "2026-02-01" }},
		{"establishment_does_not_cover_alias", func(s *es.Snapshot) { s.Establishments[0].Meta.Valid.End = "2026-06-01" }},
		{"invalid_alias_source", func(s *es.Snapshot) { s.Aliases[0].SourceSystem = "bad source" }}, {"invalid_alias_kind", func(s *es.Snapshot) { s.Aliases[0].Kind = "postal_code" }},
		{"blank_alias", func(s *es.Snapshot) { s.Aliases[0].Lexeme = " " }}, {"nul_alias", func(s *es.Snapshot) { s.Aliases[0].Lexeme = "Synthetic\x00A" }},
		{"duplicate_record", func(s *es.Snapshot) { s.Aliases = append(s.Aliases, clone(s.Aliases[0])) }},
		{"duplicate_id_revision_across_kinds", func(s *es.Snapshot) { s.Geographies[0].Meta.Ref.ID = s.Entities[0].Meta.Ref.ID }},
		{"same_id_different_kind_and_revision", func(s *es.Snapshot) {
			s.Geographies[0].Meta.Ref.ID = s.Entities[0].Meta.Ref.ID
			s.Geographies[0].Meta.Ref.Revision = 2
		}},
		{"record_reuses_snapshot_id", func(s *es.Snapshot) { s.Ref.ID = s.Entities[0].Meta.Ref.ID }},
		{"overlapping_entity_versions", func(s *es.Snapshot) {
			v := clone(s.Entities[0])
			v.Meta.Ref.Revision++
			s.Entities = append(s.Entities, v)
		}},
		{"overlapping_geography_versions", func(s *es.Snapshot) {
			v := clone(s.Geographies[0])
			v.Meta.Ref.Revision++
			s.Geographies = append(s.Geographies, v)
		}},
		{"overlapping_establishment_versions", func(s *es.Snapshot) {
			v := clone(s.Establishments[0])
			v.Meta.Ref.Revision++
			s.Establishments = append(s.Establishments, v)
		}},
		{"invalid_utf8_alias", func(s *es.Snapshot) { s.Aliases[0].Lexeme = string([]byte{'s', 0xff}) }},
		{"invalid_utf8_geography", func(s *es.Snapshot) { s.Geographies[0].LocalArea = string([]byte{'s', 0xff}) }},
		{"proposed_malformed_optional_review_ref", func(s *es.Snapshot) {
			s.Aliases[0].Meta.State = es.Proposed
			s.Aliases[0].Meta.Review.Digest = "malformed"
		}},
	} {
		t.Run("snapshot/"+tc.name, func(t *testing.T) {
			s := fixture(t)
			tc.edit(&s)
			seal(&s)
			if _, err := es.New(s); !errors.Is(err, es.ErrSnapshot) {
				t.Fatalf("malformed snapshot admitted: %v", err)
			}
		})
	}
	s := fixture(t)
	r := registry(t, s)
	for _, tc := range []struct {
		name string
		edit func(*es.Request)
	}{
		{"no_rows", func(q *es.Request) { q.Rows = nil }}, {"no_allowed_establishments", func(q *es.Request) { q.AllowedEstablishments = nil }},
		{"duplicate_allowed", func(q *es.Request) {
			q.AllowedEstablishments = append(q.AllowedEstablishments, q.AllowedEstablishments[0])
		}}, {"invalid_allowed", func(q *es.Request) { q.AllowedEstablishments[0] = "bad id" }},
		{"invalid_period", func(q *es.Request) { q.Period.End = q.Period.Start }}, {"missing_table", func(q *es.Request) { q.Rows[0].Ref.TableID = "" }},
		{"row_zero", func(q *es.Request) { q.Rows[0].Ref.Row = 0 }}, {"negative_row", func(q *es.Request) { q.Rows[0].Ref.Row = -1 }},
		{"duplicate_physical_row", func(q *es.Request) { q.Rows = append(q.Rows, clone(q.Rows[0])) }}, {"bad_source_system", func(q *es.Request) { q.Rows[0].SourceSystem = "" }},
		{"unsupported_kind", func(q *es.Request) { q.Rows[0].Kind = "postal_code" }}, {"newline_alias", func(q *es.Request) { q.Rows[0].Alias = "Synthetic\nSite" }},
		{"invalid_utf8_alias", func(q *es.Request) { q.Rows[0].Alias = string([]byte{'s', 0xff}) }},
		{"invalid_utf8_subject", func(q *es.Request) { q.Rows[0].SubjectKey = string([]byte{'s', 0xff}) }},
		{"absent_row_interval", func(q *es.Request) { q.Rows[0].Interval = es.Interval{} }}, {"row_outside_period", func(q *es.Request) { q.Rows[0].Interval.End = "2027-02-01" }},
		{"absent_subject", func(q *es.Request) { q.Rows[0].SubjectKey = "" }}, {"bad_subject", func(q *es.Request) { q.Rows[0].SubjectKey = "subject\r" }},
		{"absent_grain", func(q *es.Request) { q.Rows[0].Grain = "" }}, {"absent_semantics", func(q *es.Request) { q.Rows[0].SemanticFields = nil }},
		{"duplicate_semantics", func(q *es.Request) { q.Rows[0].SemanticFields = []string{"synthetic.v1", "synthetic.v1"} }}, {"invalid_semantics", func(q *es.Request) { q.Rows[0].SemanticFields = []string{"bad semantic"} }},
	} {
		t.Run("request/"+tc.name, func(t *testing.T) {
			q := request(s, row(1, "Synthetic Site A"))
			tc.edit(&q)
			if _, err := r.Resolve(q); !errors.Is(err, es.ErrRequest) {
				t.Fatalf("malformed request admitted: %v", err)
			}
		})
	}
	for _, layer := range []string{"entity", "geography", "establishment", "alias"} {
		for _, review := range []es.ReviewState{es.Proposed, es.Revoked} {
			t.Run("unverified/"+layer+"/"+string(review), func(t *testing.T) {
				s := fixture(t)
				switch layer {
				case "entity":
					s.Entities[0].Meta.State = review
				case "geography":
					s.Geographies[0].Meta.State = review
				case "establishment":
					s.Establishments[0].Meta.State = review
				case "alias":
					s.Aliases[0].Meta.State = review
				}
				seal(&s)
				rr := state(t, resolve(t, registry(t, s), request(s, row(1, "Synthetic Site A"))), es.Unverified)
				if len(rr.Segments) != 1 || rr.Segments[0].State != es.Unverified || rr.Segments[0].Canonical != nil {
					t.Fatal("proposed or revoked-only version acquired a canonical assignment")
				}
			})
		}
	}

	t.Run("zero_value_registry", func(t *testing.T) {
		var zero es.Registry
		// Deliberately match the zero registry's empty scope and expectation;
		// these inputs previously passed equality-only preconditions.
		q := request(s, row(1, "Synthetic Site A"))
		q.Scope = es.Scope{}
		q.ExpectedSnapshot = es.Ref{}
		if _, err := zero.Resolve(q); !errors.Is(err, es.ErrRequest) {
			t.Fatalf("zero-value Resolve did not fail closed: %v", err)
		}
		if _, err := zero.SuggestPostal(es.Scope{}, "SYNTHETIC", "000007", april); !errors.Is(err, es.ErrRequest) {
			t.Fatalf("zero-value postal suggestions did not fail closed: %v", err)
		}
		if _, err := zero.Advance(s); !errors.Is(err, es.ErrStale) {
			t.Fatalf("zero-value Advance did not fail closed: %v", err)
		}
	})
	t.Run("nil_registry", func(t *testing.T) {
		var nilRegistry *es.Registry
		if _, err := nilRegistry.Resolve(request(s, row(1, "Synthetic Site A"))); !errors.Is(err, es.ErrRequest) {
			t.Fatal("nil Resolve did not fail closed")
		}
		if !reflect.DeepEqual(nilRegistry.Snapshot(), es.Snapshot{}) {
			t.Fatal("nil Snapshot nonempty")
		}
		if _, err := nilRegistry.SuggestPostal(s.Scope, "SYNTHETIC", "000007", april); !errors.Is(err, es.ErrRequest) {
			t.Fatal("nil suggestions did not fail closed")
		}
	})
}

func TestBoundsFailClosed(t *testing.T) {

	t.Run("aggregate_segment_budget_preserves_all_rows", func(t *testing.T) {
		s := fixture(t)
		start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
		for i := 0; i < es.MaxMatchesPerRow; i++ {
			span := es.Interval{Start: start.AddDate(0, 0, i).Format("2006-01-02"), End: start.AddDate(0, 0, i+1).Format("2006-01-02")}
			addAlias(&s, fmt.Sprintf("alias.synthetic.segments.%d", i), "Synthetic Segments", 0, es.EstablishmentLabel, span)
		}
		seal(&s)
		fullRows, remaining := es.MaxSegmentsTotal/es.MaxMatchesPerRow, es.MaxSegmentsTotal%es.MaxMatchesPerRow
		rows := make([]es.Row, 0, fullRows+2)
		for i := 0; i < fullRows; i++ {
			v := row(i+1, "Synthetic Segments")
			v.Interval = es.Interval{Start: fullYear.Start, End: start.AddDate(0, 0, es.MaxMatchesPerRow).Format("2006-01-02")}
			rows = append(rows, v)
		}
		if remaining > 0 {
			v := row(len(rows)+1, "Synthetic Segments")
			v.Interval = es.Interval{Start: fullYear.Start, End: start.AddDate(0, 0, remaining).Format("2006-01-02")}
			rows = append(rows, v)
		}
		rows = append(rows, row(len(rows)+1, "Synthetic Site A"))
		out := resolve(t, registry(t, s), request(s, rows...))
		segments := 0
		for _, rr := range out.Rows {
			segments += len(rr.Segments)
		}
		if segments != es.MaxSegmentsTotal || out.Counts.Bounded != 1 || out.Counts.Resolved != len(rows)-1 || out.Rows[len(rows)-1].State != es.Bounded {
			t.Fatalf("segment budget dropped rows or exceeded cap: segments=%d counts=%+v", segments, out.Counts)
		}
	})
	t.Run("aggregate_evidence_budget", func(t *testing.T) {
		s := fixture(t)
		evidence := make([]es.Ref, 32)
		for i := range evidence {
			evidence[i] = syntheticRef(fmt.Sprintf("evidence.synthetic.aggregate.%d", i))
		}
		for i := 0; i < es.MaxEvidenceRefs/len(evidence); i++ {
			v := es.EntityVersion{Meta: metadata(fmt.Sprintf("entity.synthetic.aggregate.%d", i)), Scope: s.Scope}
			v.Meta.Evidence = evidence
			s.Entities = append(s.Entities, v)
		}
		seal(&s)
		if _, err := es.New(s); !errors.Is(err, es.ErrSnapshot) {
			t.Fatal("aggregate evidence cap not enforced")
		}
	})
	t.Run("candidate_boundary", func(t *testing.T) {
		for _, n := range []int{es.MaxMatchesPerRow, es.MaxMatchesPerRow + 1} {
			s := fixture(t)
			for i := 0; i < n; i++ {
				addAlias(&s, fmt.Sprintf("alias.synthetic.cap.%d", i), "Synthetic Capped", 0, es.EstablishmentLabel, fullYear)
			}
			seal(&s)
			want := es.Ambiguous
			if n > es.MaxMatchesPerRow {
				want = es.Bounded
			}
			state(t, resolve(t, registry(t, s), request(s, row(1, "Synthetic Capped"))), want)
		}
	})
	t.Run("row_boundary", func(t *testing.T) {
		s := fixture(t)
		r := registry(t, s)
		rows := make([]es.Row, es.MaxRows)
		for i := range rows {
			rows[i] = row(i+1, "Synthetic Site A")
		}
		q := request(s, rows...)
		if out := resolve(t, r, q); !out.Complete || out.Counts.Resolved != es.MaxRows {
			t.Fatal("maximum supported rows not accounted for")
		}
		q.Rows = append(q.Rows, row(es.MaxRows+1, "Synthetic Site A"))
		if _, err := r.Resolve(q); !errors.Is(err, es.ErrRequest) {
			t.Fatal("row cap not enforced")
		}
	})
	t.Run("version_and_allowed_caps", func(t *testing.T) {
		s := fixture(t)
		r := registry(t, s)
		q := request(s, row(1, "Synthetic Site A"))
		q.AllowedEstablishments = make([]string, es.MaxVersions+1)
		for i := range q.AllowedEstablishments {
			q.AllowedEstablishments[i] = fmt.Sprintf("establishment.synthetic.%d", i)
		}
		if _, err := r.Resolve(q); !errors.Is(err, es.ErrRequest) {
			t.Fatal("allowed establishment cap not enforced")
		}
		s.Entities = make([]es.EntityVersion, es.MaxVersions+1)
		if _, err := es.New(s); !errors.Is(err, es.ErrSnapshot) {
			t.Fatal("version cap not enforced")
		}
	})
	t.Run("field_boundary", func(t *testing.T) {
		s := fixture(t)
		r := registry(t, s)
		q := request(s, row(1, "Synthetic Site A"))
		for n := 1; n <= es.MaxFieldsPerRow+1; n++ {
			q.Rows[0].SemanticFields = make([]string, n)
			for i := range q.Rows[0].SemanticFields {
				q.Rows[0].SemanticFields[i] = fmt.Sprintf("synthetic.field.%d", i)
			}
			if n <= es.MaxFieldsPerRow {
				state(t, resolve(t, r, q), es.Resolved)
			} else if _, err := r.Resolve(q); !errors.Is(err, es.ErrRequest) {
				t.Fatal("semantic-field cap not enforced")
			}
		}
	})
	t.Run("evidence_boundary", func(t *testing.T) {
		for _, n := range []int{32, 33} {
			s := fixture(t)
			s.Aliases[0].Meta.Evidence = make([]es.Ref, n)
			for i := range s.Aliases[0].Meta.Evidence {
				s.Aliases[0].Meta.Evidence[i] = syntheticRef(fmt.Sprintf("evidence.synthetic.%d", i))
			}
			seal(&s)
			_, err := es.New(s)
			if n == 32 && err != nil {
				t.Fatal(err)
			}
			if n == 33 && !errors.Is(err, es.ErrSnapshot) {
				t.Fatal("evidence cap not enforced")
			}
		}
	})
	t.Run("postal_suggestion_boundary", func(t *testing.T) {
		for _, n := range []int{es.MaxMatchesPerRow, es.MaxMatchesPerRow + 1} {
			s := fixture(t)
			for i := len(s.Geographies); i < n; i++ {
				g := clone(s.Geographies[0])
				g.Meta.Ref.ID = fmt.Sprintf("geography.synthetic.cap.%d", i)
				s.Geographies = append(s.Geographies, g)
			}
			seal(&s)
			got, err := registry(t, s).SuggestPostal(s.Scope, "SYNTHETIC", "000007", april)
			if n <= es.MaxMatchesPerRow && (err != nil || len(got) != n) {
				t.Fatalf("postal boundary: %d %v", len(got), err)
			}
			if n > es.MaxMatchesPerRow && (!errors.Is(err, es.ErrRequest) || len(got) != 0) {
				t.Fatal("over-limit postal suggestions returned partial choices")
			}
		}
	})
	t.Run("text_boundaries", func(t *testing.T) {
		s := fixture(t)
		s.Aliases[0].Lexeme = strings.Repeat("A", 512)
		s.Geographies[0].PostalCode = strings.Repeat("0", 32)
		seal(&s)
		r := registry(t, s)
		q := request(s, row(1, s.Aliases[0].Lexeme))
		q.Rows[0].SubjectKey = strings.Repeat("s", 256)
		state(t, resolve(t, r, q), es.Resolved)
		q.Rows[0].Alias += "A"
		if _, err := r.Resolve(q); !errors.Is(err, es.ErrRequest) {
			t.Fatal("alias cap not enforced")
		}
		q.Rows[0].Alias = s.Aliases[0].Lexeme
		q.Rows[0].SubjectKey += "s"
		if _, err := r.Resolve(q); !errors.Is(err, es.ErrRequest) {
			t.Fatal("subject cap not enforced")
		}
		s.Geographies[0].PostalCode += "0"
		seal(&s)
		if _, err := es.New(s); !errors.Is(err, es.ErrSnapshot) {
			t.Fatal("postal cap not enforced")
		}
	})
}

func TestV1CompatibilityRequiresCompleteOneToOneCoverage(t *testing.T) {
	s := fixture(t)
	r := registry(t, s)
	q := request(s, row(2, "Synthetic Site B"), row(1, "Synthetic Site A"))
	rows, out, err := r.ResolveV1(q)
	want := []es.V1Row{{TableID: "table.synthetic", Row: 1, EntityID: "entity.synthetic.a", SiteID: "establishment.synthetic.a"}, {TableID: "table.synthetic", Row: 2, EntityID: "entity.synthetic.b", SiteID: "establishment.synthetic.b"}}
	if err != nil || !out.Complete || !reflect.DeepEqual(rows, want) {
		t.Fatalf("v1 projection: %+v, %v", rows, err)
	}
	t.Run("repeated_label_same_target", func(t *testing.T) {
		q := clone(q)
		q.Rows = append(q.Rows, row(3, "Synthetic Site A"))
		got, out, err := r.ResolveV1(q)
		if err != nil || len(got) != 3 || !out.Complete {
			t.Fatalf("one-to-one label mapping rejected repeated distinct subjects: %v", err)
		}
	})
	for _, tc := range []struct {
		name  string
		setup func(*es.Snapshot, *es.Request)
	}{
		{"missing", func(s *es.Snapshot, q *es.Request) { q.Rows[0].Alias = "Synthetic Missing" }},
		{"unrepresented_allowed_establishment", func(s *es.Snapshot, q *es.Request) {
			q.AllowedEstablishments = append(q.AllowedEstablishments, "establishment.synthetic.unrepresented")
		}},
		{"many_labels_one_target", func(s *es.Snapshot, q *es.Request) {
			addAlias(s, "alias.synthetic.v1-many", "Synthetic Alternate A", 0, es.EstablishmentLabel, fullYear)
			q.Rows = append(q.Rows, row(3, "Synthetic Alternate A"))
		}},
		{"same_label_different_sources_and_targets", func(s *es.Snapshot, q *es.Request) {
			s.Aliases[1].Lexeme = "Synthetic Site A"
			s.Aliases[1].SourceSystem = "source.other"
			q.Rows[0].Alias = "Synthetic Site A"
			q.Rows[0].SourceSystem = "source.other"
		}},
		{"non_label_alias", func(s *es.Snapshot, q *es.Request) {
			s.Aliases[1].Kind = es.LocationCode
			q.Rows[0].Kind = es.LocationCode
		}},
		{"canonical_collision", func(s *es.Snapshot, q *es.Request) {
			v := row(3, "Synthetic Site A")
			v.SubjectKey = q.Rows[1].SubjectKey
			q.Rows = append(q.Rows, v)
		}},
		{"interval_change", func(s *es.Snapshot, q *es.Request) {
			*s = transitioned(*s, true, true)
			q.Rows[1].Interval = es.Interval{Start: "2026-03-15", End: "2026-04-15"}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, q := clone(s), clone(q)
			tc.setup(&s, &q)
			seal(&s)
			q.ExpectedSnapshot = s.Ref
			got, result, err := registry(t, s).ResolveV1(q)
			if !errors.Is(err, es.ErrIncompatible) || got != nil || result.Counts.Total != len(q.Rows) {
				t.Fatalf("incompatible v1 request emitted crosswalk: %+v, %+v, %v", got, result.Counts, err)
			}
		})
	}
	t.Run("stale_precondition_propagates", func(t *testing.T) {
		q := clone(q)
		q.ExpectedSnapshot.Revision++
		got, _, err := r.ResolveV1(q)
		if !errors.Is(err, es.ErrStale) || got != nil {
			t.Fatal("v1 bypassed snapshot precondition")
		}
	})
}

func TestOrderingAndFrozenFixtureReproduction(t *testing.T) {
	frozen, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatal(err)
	}
	generated := makeFixture()
	bytesAgain, err := json.MarshalIndent(generated, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	bytesAgain = append(bytesAgain, '\n')
	if !bytes.Equal(frozen, bytesAgain) {
		t.Fatal("frozen fixture differs from reproducible synthetic constructor; changes require explicit fixture review")
	}
	s := fixture(t)
	if s.Ref.Digest != es.SnapshotDigest(s) {
		t.Fatal("frozen fixture snapshot digest mismatch")
	}
	q := request(s, row(2, "Synthetic Site B"), row(1, "Synthetic Site A"))
	for i := range q.Rows {
		q.Rows[i].SemanticFields = []string{"synthetic.a.v1", "synthetic.z.v1"}
	}
	baseline := resolve(t, registry(t, s), q)
	rng := rand.New(rand.NewSource(20261018))
	for i := 0; i < 24; i++ {
		shuffled, query := clone(s), clone(q)
		rng.Shuffle(len(shuffled.Entities), func(i, j int) {
			shuffled.Entities[i], shuffled.Entities[j] = shuffled.Entities[j], shuffled.Entities[i]
		})
		rng.Shuffle(len(shuffled.Geographies), func(i, j int) {
			shuffled.Geographies[i], shuffled.Geographies[j] = shuffled.Geographies[j], shuffled.Geographies[i]
		})
		rng.Shuffle(len(shuffled.Establishments), func(i, j int) {
			shuffled.Establishments[i], shuffled.Establishments[j] = shuffled.Establishments[j], shuffled.Establishments[i]
		})
		rng.Shuffle(len(shuffled.Aliases), func(i, j int) { shuffled.Aliases[i], shuffled.Aliases[j] = shuffled.Aliases[j], shuffled.Aliases[i] })
		for j := range shuffled.Entities {
			e := shuffled.Entities[j].Meta.Evidence
			e[0], e[1] = e[1], e[0]
			if es.EntityDigest(shuffled.Entities[j]) != shuffled.Entities[j].Meta.Ref.Digest {
				t.Fatal("evidence order changed entity digest")
			}
		}
		for j := range shuffled.Geographies {
			e := shuffled.Geographies[j].Meta.Evidence
			e[0], e[1] = e[1], e[0]
			if es.GeographyDigest(shuffled.Geographies[j]) != shuffled.Geographies[j].Meta.Ref.Digest {
				t.Fatal("evidence order changed geography digest")
			}
		}
		for j := range shuffled.Establishments {
			e := shuffled.Establishments[j].Meta.Evidence
			e[0], e[1] = e[1], e[0]
			if es.EstablishmentDigest(shuffled.Establishments[j]) != shuffled.Establishments[j].Meta.Ref.Digest {
				t.Fatal("evidence order changed establishment digest")
			}
		}
		for j := range shuffled.Aliases {
			e := shuffled.Aliases[j].Meta.Evidence
			e[0], e[1] = e[1], e[0]
			if es.AliasDigest(shuffled.Aliases[j]) != shuffled.Aliases[j].Meta.Ref.Digest {
				t.Fatal("evidence order changed alias digest")
			}
		}
		rng.Shuffle(len(query.Rows), func(i, j int) { query.Rows[i], query.Rows[j] = query.Rows[j], query.Rows[i] })
		query.AllowedEstablishments[0], query.AllowedEstablishments[1] = query.AllowedEstablishments[1], query.AllowedEstablishments[0]
		for j := range query.Rows {
			fields := query.Rows[j].SemanticFields
			fields[0], fields[1] = fields[1], fields[0]
		}
		if es.SnapshotDigest(shuffled) != s.Ref.Digest {
			t.Fatal("snapshot collection order changed content digest")
		}
		if out := resolve(t, registry(t, shuffled), query); !reflect.DeepEqual(out, baseline) {
			t.Fatalf("permutation %d changed deterministic result", i)
		}
	}
}
