// Package commercial is an isolated, in-memory reference domain, not a live billing system.
package commercial

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

var ErrBlocked = errors.New("quote blocked: unsupported or incomplete scope/rates")
var ErrRequote = errors.New("scope changed or quote expired: requote required")
var ErrDenied = errors.New("commercial action denied")

// Scope identifies exactly one immutable release. Corrections changing any field require a new quote.
type ResourceSpec struct{ ID, Route string }
type Scope struct {
	Routes                                                                            string         // A, B, C, AB, AC, BC or ABC; A is paid assessment, basic validation is always free
	Resources                                                                         []ResourceSpec // exact final units, independent of PDF/XLSX representation
	TenantID, OrganizationID, BatchManifestHash, ReportPeriod, Jurisdiction, Currency string
	LocationIDs, UniqueEmploymentIDs, Forms, Returns                                  []string
	Advisory                                                                          bool
	IdentityCountConfirmed                                                            bool
	CoverageVersion, TermsVersion                                                     string
}
type Rate struct {
	Routes                                        string // exact non-A route bundle: B, C or BC
	ID, Model                                     string // package, per_location, per_employee, hybrid
	BaseMinor, PerLocationMinor, PerEmployeeMinor int64
	MaxLocations, MaxEmployees                    int // zero means unbounded
}

// Catalog must come from an authorized admin. No default prices or implicit tax rules exist.
// All charges are exact integer minor units; rational/floating prices are deliberately unsupported.
type Catalog struct {
	Version, Currency, Jurisdiction, TermsVersion string
	Enabled, OwnerApproved                        bool
	AmountPolicy                                  string // must be all_in_minor_units: admin supplied final inclusive amounts
	ValidFrom, ValidUntil                         time.Time
	Forms, Returns                                []string
	Rates                                         []Rate
	AdvisoryMinor                                 int64
	AdvisoryAvailable                             bool
	FixtureOnly                                   bool
}
type Line struct {
	Kind                            string
	Quantity, UnitMinor, TotalMinor int64
}
type Option struct {
	RateID, Model              string
	MaxLocations, MaxEmployees int // zero means unbounded; shown with eligible package
	Lines                      []Line
	TotalMinor                 int64
}
type Quote struct {
	ID, ScopeHash, CatalogVersion, Currency string
	Scope                                   Scope
	CreatedAt, ExpiresAt                    time.Time
	Options                                 []Option // ascending total, stable rate ID tie break; first is cheapest eligible
	FixtureOnly                             bool
	BasicValidationMinor                    int64 // always zero, including blocked quote requests
}

func canonical(s Scope) (Scope, error) {
	if s.TenantID == "" || s.OrganizationID == "" || s.BatchManifestHash == "" || s.ReportPeriod == "" || s.Jurisdiction == "" || s.TermsVersion == "" || s.CoverageVersion == "" || len(s.Currency) != 3 || s.Currency != strings.ToUpper(s.Currency) {
		return s, ErrBlocked
	}
	if t, e := time.Parse("2006-01", s.ReportPeriod); e != nil || t.Format("2006-01") != s.ReportPeriod {
		return s, ErrBlocked
	}
	var err error
	for _, p := range []*[]string{&s.LocationIDs, &s.UniqueEmploymentIDs, &s.Forms, &s.Returns} {
		*p, err = ids(*p)
		if err != nil {
			return s, err
		}
	}
	switch s.Routes {
	case "A", "B", "C", "AB", "AC", "BC", "ABC":
	default:
		return s, ErrBlocked
	}
	if s.Advisory != strings.Contains(s.Routes, "A") {
		return s, ErrBlocked
	}
	if strings.Contains(s.Routes, "B") {
		if len(s.Forms) == 0 || len(s.LocationIDs) == 0 || !s.IdentityCountConfirmed {
			return s, ErrBlocked
		}
	} else if len(s.Forms) != 0 {
		return s, ErrBlocked
	}
	if strings.Contains(s.Routes, "C") {
		if len(s.Returns) == 0 {
			return s, ErrBlocked
		}
	} else if len(s.Returns) != 0 {
		return s, ErrBlocked
	}
	s.Resources = append([]ResourceSpec(nil), s.Resources...)
	sort.Slice(s.Resources, func(i, j int) bool { return s.Resources[i].ID < s.Resources[j].ID })
	found := map[string]bool{}
	for i, r := range s.Resources {
		if strings.TrimSpace(r.ID) == "" || len(r.Route) != 1 || !strings.Contains(s.Routes, r.Route) || (i > 0 && s.Resources[i-1].ID == r.ID) {
			return s, ErrBlocked
		}
		found[r.Route] = true
	}
	for _, r := range s.Routes {
		if !found[string(r)] {
			return s, ErrBlocked
		}
	}
	return s, nil
}
func ids(in []string) ([]string, error) {
	out := append([]string(nil), in...)
	sort.Strings(out)
	for i, v := range out {
		if strings.TrimSpace(v) == "" || (i > 0 && out[i-1] == v) {
			return nil, ErrBlocked
		}
	}
	return out, nil
}
func digest(v any) string {
	b, _ := json.Marshal(v)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}
func ScopeHash(s Scope) (string, error) {
	s, e := canonical(s)
	if e != nil {
		return "", e
	}
	return digest(s), nil
}
func covers(have, want []string) bool {
	for _, w := range want {
		found := false
		for _, h := range have {
			if h == w {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
func addLine(o *Option, kind string, q, u int64) error {
	if q < 0 || u < 0 || (q > 0 && u > math.MaxInt64/q) {
		return ErrBlocked
	}
	v := q * u
	if o.TotalMinor > math.MaxInt64-v {
		return ErrBlocked
	}
	o.Lines = append(o.Lines, Line{kind, q, u, v})
	o.TotalMinor += v
	return nil
}
func BuildQuote(s Scope, c Catalog, now time.Time, ttl time.Duration) (Quote, error) {
	s, e := canonical(s)
	if e != nil {
		return Quote{}, e
	}
	if !c.Enabled || !c.OwnerApproved || c.TermsVersion != s.TermsVersion || c.AmountPolicy != "all_in_minor_units" || ttl <= 0 || c.Version == "" || c.Currency != s.Currency || c.Jurisdiction != s.Jurisdiction || now.Before(c.ValidFrom) || !now.Before(c.ValidUntil) || !covers(c.Forms, s.Forms) || !covers(c.Returns, s.Returns) || (len(c.Rates) == 0 && s.Routes != "A") || c.AdvisoryMinor < 0 || (s.Advisory && !c.AdvisoryAvailable) {
		return Quote{}, ErrBlocked
	}
	q := Quote{Scope: s, ScopeHash: digest(s), CatalogVersion: c.Version, Currency: s.Currency, CreatedAt: now.UTC(), ExpiresAt: now.Add(ttl).UTC(), FixtureOnly: c.FixtureOnly}
	if q.ExpiresAt.After(c.ValidUntil) {
		q.ExpiresAt = c.ValidUntil.UTC()
	}
	if s.Routes == "A" {
		o := Option{RateID: "assessment", Model: "assessment"}
		if e := addLine(&o, "optional_advisory", 1, c.AdvisoryMinor); e != nil {
			return Quote{}, e
		}
		q.Options = append(q.Options, o)
		q.ID = "quote_" + digest(q)
		return q, nil
	}
	seen := map[string]bool{}
	for _, r := range c.Rates {
		if r.ID == "" || seen[r.ID] || r.BaseMinor < 0 || r.PerLocationMinor < 0 || r.PerEmployeeMinor < 0 || r.MaxLocations < 0 || r.MaxEmployees < 0 {
			return Quote{}, ErrBlocked
		}
		seen[r.ID] = true
		if r.Routes != "B" && r.Routes != "C" && r.Routes != "BC" {
			return Quote{}, ErrBlocked
		}
		if r.Routes != strings.ReplaceAll(s.Routes, "A", "") {
			continue
		}
		// Reject inconsistent models instead of silently ignoring configured charge components.
		switch r.Model {
		case "package":
			if r.PerLocationMinor != 0 || r.PerEmployeeMinor != 0 {
				return Quote{}, ErrBlocked
			}
		case "per_location":
			if r.BaseMinor != 0 || r.PerEmployeeMinor != 0 {
				return Quote{}, ErrBlocked
			}
		case "per_employee":
			if r.BaseMinor != 0 || r.PerLocationMinor != 0 {
				return Quote{}, ErrBlocked
			}
		case "hybrid":
		default:
			return Quote{}, ErrBlocked
		}
		if (r.PerEmployeeMinor > 0 && (len(s.UniqueEmploymentIDs) == 0 || !s.IdentityCountConfirmed)) || (r.PerLocationMinor > 0 && len(s.LocationIDs) == 0) || (r.MaxEmployees > 0 && !s.IdentityCountConfirmed) {
			continue
		}
		if (r.MaxLocations > 0 && len(s.LocationIDs) > r.MaxLocations) || (r.MaxEmployees > 0 && len(s.UniqueEmploymentIDs) > r.MaxEmployees) {
			continue
		}
		o := Option{RateID: r.ID, Model: r.Model, MaxLocations: r.MaxLocations, MaxEmployees: r.MaxEmployees}
		charges := []Line{{"package", 1, r.BaseMinor, 0}, {"locations", int64(len(s.LocationIDs)), r.PerLocationMinor, 0}, {"unique_employments", int64(len(s.UniqueEmploymentIDs)), r.PerEmployeeMinor, 0}}
		for _, l := range charges {
			if l.UnitMinor != 0 {
				if e := addLine(&o, l.Kind, l.Quantity, l.UnitMinor); e != nil {
					return Quote{}, e
				}
			}
		}
		if s.Advisory {
			if e := addLine(&o, "optional_advisory", 1, c.AdvisoryMinor); e != nil {
				return Quote{}, e
			}
		}
		q.Options = append(q.Options, o)
	}
	if len(q.Options) == 0 {
		return Quote{}, ErrBlocked
	}
	sort.Slice(q.Options, func(i, j int) bool {
		a, b := q.Options[i], q.Options[j]
		if a.TotalMinor == b.TotalMinor {
			return a.RateID < b.RateID
		}
		return a.TotalMinor < b.TotalMinor
	})
	q.ID = "quote_" + digest(q)
	return q, nil
}
func clone[T any](v T) T {
	b, e := json.Marshal(v)
	if e != nil {
		panic(fmt.Sprintf("internal clone: %v", e))
	}
	var out T
	if e = json.Unmarshal(b, &out); e != nil {
		panic(e)
	}
	return out
}
