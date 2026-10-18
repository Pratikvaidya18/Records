package newrulesandbox

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sync"
	"time"
)

type Scope struct {
	Catalog string
	Client  string
	Entity  string
	Site    string
}
type Dependency struct {
	ID      string
	Version string
	Hash    string
}
type Candidate struct {
	ID               string
	Version          string
	Author           string
	Reason           string
	ParentHash       string
	Scope            Scope
	EffectiveFrom    string
	EffectiveThrough string
	DateBasis        string
	Dependencies     []Dependency
	Program          Program
}
type Fixture struct {
	ID            string
	Category      string
	Boundary      string
	Synthetic     bool
	PeriodFrom    string
	PeriodThrough string
	BasisDate     string
	Input         Input
	Expected      Value
	ExpectedError string
}
type Actual struct {
	FixtureID string
	Value     Value
	Error     string
	Passed    bool
}
type Report struct {
	Fixtures       []Fixture
	CandidateHash  string
	ManifestDigest string
	Actuals        []Actual
	Passed         bool
}
type Approval struct {
	Reviewer       string
	CandidateHash  string
	ManifestDigest string
}
type Release struct {
	CandidateHash    string
	ManifestDigest   string
	Reviewer         string
	Publisher        string
	PublishedAt      string
	Scope            Scope
	EffectiveFrom    string
	EffectiveThrough string
	DateBasis        string
	SyntheticOnly    bool
}

// Gate must consult current trusted authority, source qualification and catalog
// adoption data. A nil gate denies all approval/publication. This package supplies
// no production implementation and no always-allow implementation.
type Gate interface {
	Authorize(actor, action string, scope Scope) error
	QualifiedSources(candidate Candidate, at time.Time) error
	CatalogAdmissible(candidate Candidate, at time.Time) error
}
type Sandbox struct {
	mu        sync.Mutex
	gate      Gate
	drafts    map[string][]byte
	tests     map[string]Report
	approvals map[string]Approval
	releases  map[string]Release
}

func New(g Gate) *Sandbox {
	return &Sandbox{gate: g, drafts: map[string][]byte{}, tests: map[string]Report{}, approvals: map[string]Approval{}, releases: map[string]Release{}}
}
func digest(v any) string {
	b, _ := json.Marshal(v)
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}
func day(s string) (time.Time, error) { return time.Parse("2006-01-02", s) }
func scopeValid(s Scope) bool {
	return s.Catalog == "SHARED" && s.Client == "" && s.Entity == "" && s.Site == "" || s.Catalog == "CLIENT" && s.Client != "" && (s.Site == "" || s.Entity != "")
}
func validateCandidate(c Candidate) error {
	if c.ID == "" || c.Version == "" || c.Author == "" || c.Reason == "" || !scopeValid(c.Scope) || len(c.Dependencies) == 0 || len(c.Dependencies) > MaxNodes {
		return fmt.Errorf("incomplete candidate/scope/dependencies")
	}
	switch c.DateBasis {
	case "work", "payroll", "payment", "event", "reporting":
	default:
		return fmt.Errorf("unqualified date basis")
	}
	a, e := day(c.EffectiveFrom)
	if e != nil {
		return e
	}
	b, e := day(c.EffectiveThrough)
	if e != nil || b.Before(a) {
		return fmt.Errorf("invalid effective interval")
	}
	seen := map[string]bool{}
	for _, d := range c.Dependencies {
		if d.ID == "" || d.Version == "" || len(d.Hash) != 64 || seen[d.ID] {
			return fmt.Errorf("invalid dependency")
		}
		if _, e := hex.DecodeString(d.Hash); e != nil {
			return e
		}
		seen[d.ID] = true
	}
	return c.Program.Validate()
}

// Create stores a deep immutable snapshot. Edits require a new version and hash;
// an existing ID/version cannot be rebound to different content.
func (s *Sandbox) Create(c Candidate) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := validateCandidate(c); e != nil {
		return "", e
	}
	if s.gate == nil {
		return "", fmt.Errorf("authority gate unavailable")
	}
	if e := s.gate.Authorize(c.Author, "draft", c.Scope); e != nil {
		return "", e
	}
	b, e := json.Marshal(c)
	if e != nil {
		return "", e
	}
	h := digest(c)
	for _, old := range s.drafts {
		var v Candidate
		json.Unmarshal(old, &v)
		if v.ID == c.ID && v.Version == c.Version && digest(v) != h {
			return "", fmt.Errorf("immutable ID/version")
		}
	}
	s.drafts[h] = b
	return h, nil
}
func (s *Sandbox) candidate(h string) (Candidate, error) {
	var c Candidate
	b, ok := s.drafts[h]
	if !ok {
		return c, fmt.Errorf("candidate not found")
	}
	e := json.Unmarshal(b, &c)
	return c, e
}
func temporal(c Candidate, f Fixture) error {
	a, e := day(f.PeriodFrom)
	if e != nil {
		return fmt.Errorf("invalid period")
	}
	b, e := day(f.PeriodThrough)
	if e != nil || b.Before(a) {
		return fmt.Errorf("invalid period")
	}
	d, e := day(f.BasisDate)
	if e != nil {
		return fmt.Errorf("invalid controlling date")
	}
	lo, _ := day(c.EffectiveFrom)
	hi, _ := day(c.EffectiveThrough)
	if a.Before(lo) || b.After(hi) {
		return fmt.Errorf("period requires qualified transition")
	}
	if d.Before(lo) || d.After(hi) {
		return fmt.Errorf("outside effective interval")
	}
	return nil
}

// Test requires explicit synthetic fixtures, independent expected results, four
// effective-date boundaries, and named adverse/regression categories. No wall
// clock or upload timestamp participates in the controlling-date calculation.
func (s *Sandbox) Test(hash string, fixtures []Fixture) (Report, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, e := s.candidate(hash)
	if e != nil {
		return Report{}, e
	}
	delete(s.approvals, hash) // Any new test submission invalidates the prior approval, even malformed input.
	if len(fixtures) == 0 || len(fixtures) > 128 {
		return Report{}, fmt.Errorf("fixture limits")
	}
	categories := map[string]bool{}
	bounds := map[string]bool{}
	ids := map[string]bool{}
	lo, _ := day(c.EffectiveFrom)
	hi, _ := day(c.EffectiveThrough)
	for _, f := range fixtures {
		if !f.Synthetic || f.ID == "" || ids[f.ID] {
			return Report{}, fmt.Errorf("synthetic unique fixtures required")
		}
		ids[f.ID] = true
		categories[f.Category] = true
		switch f.Category {
		case "positive":
			if f.ExpectedError != "" || f.Expected.State != Known {
				return Report{}, fmt.Errorf("positive fixture must expect known success")
			}
		case "negative":
			if f.ExpectedError == "" && !(f.Expected.Type.Kind == "bool" && f.Expected.State == Known && !f.Expected.Bool) {
				return Report{}, fmt.Errorf("negative fixture must expect rejection")
			}
		case "missing-data":
			if f.ExpectedError == "" && f.Expected.State != Missing && f.Expected.State != Unknown {
				return Report{}, fmt.Errorf("missing fixture must expect absence")
			}
		case "security", "conflict":
			if f.ExpectedError == "" {
				return Report{}, fmt.Errorf("adverse fixture must expect error")
			}
		}
		if f.Boundary != "" {
			want := map[string]time.Time{"before": lo.AddDate(0, 0, -1), "start": lo, "end": hi, "after": hi.AddDate(0, 0, 1)}
			d, ok := want[f.Boundary]
			if !ok || f.BasisDate != d.Format("2006-01-02") {
				return Report{}, fmt.Errorf("incorrect boundary fixture")
			}
			bounds[f.Boundary] = true
		}
	}
	for _, k := range []string{"positive", "negative", "boundary-date", "missing-data", "conflict", "security", "regression"} {
		if !categories[k] {
			return Report{}, fmt.Errorf("missing required category %s", k)
		}
	}
	if len(bounds) != 4 {
		return Report{}, fmt.Errorf("four boundary cases required")
	}
	r := Report{CandidateHash: hash, Passed: true, Fixtures: fixtures}
	for _, f := range fixtures {
		a := Actual{FixtureID: f.ID}
		err := temporal(c, f)
		temporalFailure := err != nil
		if err == nil {
			a.Value, err = c.Program.Evaluate(f.Input)
		}
		if err != nil {
			a.Error = err.Error()
		}
		a.Passed = a.Error == f.ExpectedError && (err != nil || a.Value == f.Expected)
		// An unrelated malformed date must not satisfy an adverse category.
		switch f.Category {
		case "missing-data":
			a.Passed = a.Passed && err == nil && (a.Value.State == Missing || a.Value.State == Unknown)
		case "security":
			a.Passed = a.Passed && !temporalFailure && err != nil
		case "conflict":
			a.Passed = a.Passed && temporalFailure && (a.Error == "outside effective interval" || a.Error == "period requires qualified transition")
		}
		r.Passed = r.Passed && a.Passed
		r.Actuals = append(r.Actuals, a)
	}
	r.ManifestDigest = digest(struct {
		Engine    string
		Candidate string
		Fixtures  []Fixture
		Actuals   []Actual
	}{EngineVersion, hash, fixtures, r.Actuals})
	delete(s.approvals, hash)
	s.tests[hash] = cloneReport(r)
	return cloneReport(r), nil
}
func cloneReport(r Report) Report {
	b, _ := json.Marshal(r)
	var c Report
	json.Unmarshal(b, &c)
	return c
}
func (s *Sandbox) Approve(hash, manifest, reviewer string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, e := s.candidate(hash)
	if e != nil {
		return e
	}
	r, ok := s.tests[hash]
	if !ok || !r.Passed || manifest != r.ManifestDigest {
		return fmt.Errorf("passing exact manifest required")
	}
	if reviewer == "" || reviewer == c.Author {
		return fmt.Errorf("independent reviewer required")
	}
	if s.gate == nil {
		return fmt.Errorf("authority gate unavailable")
	}
	if e = s.gate.Authorize(reviewer, "review", c.Scope); e != nil {
		return e
	}
	s.approvals[hash] = Approval{reviewer, hash, manifest}
	return nil
}

// Publish records a synthetic release receipt only. It cannot install executable
// rules in the application, legal catalog, or client outputs. Current source and
// catalog checks must reject unqualified intervals, overlap, precedence and scope.
func (s *Sandbox) Publish(hash, manifest, publisher string, at time.Time) (Release, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	c, e := s.candidate(hash)
	if e != nil {
		return Release{}, e
	}
	a, ok := s.approvals[hash]
	r := s.tests[hash]
	if !ok || !r.Passed || a.ManifestDigest != manifest || r.ManifestDigest != manifest {
		return Release{}, fmt.Errorf("approval missing or stale")
	}
	if s.gate == nil || publisher == "" || at.IsZero() {
		return Release{}, fmt.Errorf("publication authority/time required")
	}
	now := time.Now().UTC()
	if at.Before(now.Add(-time.Minute)) || at.After(now.Add(time.Minute)) {
		return Release{}, fmt.Errorf("publication time must be current")
	}
	at = now
	for _, v := range []struct{ actor, action string }{{c.Author, "draft"}, {a.Reviewer, "review"}, {publisher, "publish"}} {
		if e = s.gate.Authorize(v.actor, v.action, c.Scope); e != nil {
			return Release{}, e
		}
	}
	sourceCandidate, _ := s.candidate(hash)
	if e = s.gate.QualifiedSources(sourceCandidate, at); e != nil {
		return Release{}, e
	}
	catalogCandidate, _ := s.candidate(hash)
	if e = s.gate.CatalogAdmissible(catalogCandidate, at); e != nil {
		return Release{}, e
	}
	// Recheck grants after policy callbacks; durable atomic revocation remains an integrator responsibility.
	for _, v := range []struct{ actor, action string }{{c.Author, "draft"}, {a.Reviewer, "review"}, {publisher, "publish"}} {
		if e = s.gate.Authorize(v.actor, v.action, c.Scope); e != nil {
			return Release{}, e
		}
	}
	if old, ok := s.releases[hash]; ok {
		if old.ManifestDigest != manifest {
			return Release{}, fmt.Errorf("published evidence immutable; create new version")
		}
		return old, nil
	}
	release := Release{hash, manifest, a.Reviewer, publisher, at.UTC().Format(time.RFC3339Nano), c.Scope, c.EffectiveFrom, c.EffectiveThrough, c.DateBasis, true}
	s.releases[hash] = release
	return release, nil
}
func (s *Sandbox) HistoricalRelease(hash string) (Release, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.releases[hash]
	return r, ok
}
