package establishmentscope

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrSnapshot = errors.New("invalid synthetic establishment snapshot")
var ErrRequest = errors.New("invalid establishment resolution request")
var ErrStale = errors.New("establishment snapshot precondition changed")
var ErrIncompatible = errors.New("resolution is not compatible with the protected v1 crosswalk")
var idPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)

type aliasKey struct {
	source string
	kind   AliasKind
	lexeme string
}
type Registry struct {
	initialized    bool
	snapshot       Snapshot
	entities       map[Ref]EntityVersion
	geographies    map[Ref]GeographyVersion
	establishments map[Ref]EstablishmentVersion
	aliases        map[aliasKey][]AliasVersion
	history        map[versionKey]versionEntry
}

func digest(v any) string {
	b, _ := json.Marshal(v)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
func metadataForDigest(m Metadata) Metadata {
	m.Ref.Digest = ""
	m.Evidence = append([]Ref(nil), m.Evidence...)
	sort.Slice(m.Evidence, func(i, j int) bool { return refLess(m.Evidence[i], m.Evidence[j]) })
	return m
}
func EntityDigest(v EntityVersion) string {
	v.Meta = metadataForDigest(v.Meta)
	return digest(struct {
		Kind  string
		Value EntityVersion
	}{"entity", v})
}
func GeographyDigest(v GeographyVersion) string {
	v.Meta = metadataForDigest(v.Meta)
	return digest(struct {
		Kind  string
		Value GeographyVersion
	}{"geography", v})
}
func EstablishmentDigest(v EstablishmentVersion) string {
	v.Meta = metadataForDigest(v.Meta)
	return digest(struct {
		Kind  string
		Value EstablishmentVersion
	}{"establishment", v})
}
func AliasDigest(v AliasVersion) string {
	v.Meta = metadataForDigest(v.Meta)
	return digest(struct {
		Kind  string
		Value AliasVersion
	}{"alias", v})
}
func refLess(a, b Ref) bool {
	if a.ID != b.ID {
		return a.ID < b.ID
	}
	if a.Revision != b.Revision {
		return a.Revision < b.Revision
	}
	return a.Digest < b.Digest
}
func detached(s Snapshot) Snapshot {
	raw, _ := json.Marshal(s)
	var out Snapshot
	_ = json.Unmarshal(raw, &out)
	return out
}
func ordered(s Snapshot) Snapshot {
	s = detached(s)
	sort.Slice(s.Entities, func(i, j int) bool { return refLess(s.Entities[i].Meta.Ref, s.Entities[j].Meta.Ref) })
	sort.Slice(s.Geographies, func(i, j int) bool { return refLess(s.Geographies[i].Meta.Ref, s.Geographies[j].Meta.Ref) })
	sort.Slice(s.Establishments, func(i, j int) bool { return refLess(s.Establishments[i].Meta.Ref, s.Establishments[j].Meta.Ref) })
	sort.Slice(s.Aliases, func(i, j int) bool { return refLess(s.Aliases[i].Meta.Ref, s.Aliases[j].Meta.Ref) })
	for i := range s.Entities {
		sort.Slice(s.Entities[i].Meta.Evidence, func(a, b int) bool { return refLess(s.Entities[i].Meta.Evidence[a], s.Entities[i].Meta.Evidence[b]) })
	}
	for i := range s.Geographies {
		sort.Slice(s.Geographies[i].Meta.Evidence, func(a, b int) bool {
			return refLess(s.Geographies[i].Meta.Evidence[a], s.Geographies[i].Meta.Evidence[b])
		})
	}
	for i := range s.Establishments {
		sort.Slice(s.Establishments[i].Meta.Evidence, func(a, b int) bool {
			return refLess(s.Establishments[i].Meta.Evidence[a], s.Establishments[i].Meta.Evidence[b])
		})
	}
	for i := range s.Aliases {
		sort.Slice(s.Aliases[i].Meta.Evidence, func(a, b int) bool { return refLess(s.Aliases[i].Meta.Evidence[a], s.Aliases[i].Meta.Evidence[b]) })
	}
	return s
}
func SnapshotDigest(s Snapshot) string { s = ordered(s); s.Ref.Digest = ""; return digest(s) }
func validID(s string) bool            { return len(s) <= 128 && idPattern.MatchString(s) }
func validRef(r Ref) bool {
	if len(r.Digest) != 64 || !validID(r.ID) || r.Revision < 1 {
		return false
	}
	b, e := hex.DecodeString(r.Digest)
	return validID(r.ID) && r.Revision > 0 && e == nil && len(b) == 32 && r.Digest == strings.ToLower(r.Digest)
}
func validDate(s string) bool {
	if len(s) != 10 {
		return false
	}
	t, e := time.Parse("2006-01-02", s)
	return e == nil && t.Format("2006-01-02") == s
}
func validInterval(v Interval) bool { return validDate(v.Start) && validDate(v.End) && v.Start < v.End }
func covers(a, b Interval) bool     { return a.Start <= b.Start && a.End >= b.End }
func overlap(a, b Interval) bool    { return a.Start < b.End && b.Start < a.End }
func validScope(s Scope) bool       { return validID(s.Tenant) && validID(s.Organization) }
func validKind(k AliasKind) bool {
	return k == EstablishmentLabel || k == LocationCode || k == LegacyCode
}
func validText(s string, max int, empty bool) bool {
	return len(s) <= max && utf8.ValidString(s) && (empty || strings.TrimSpace(s) != "") && !strings.ContainsAny(s, "\x00\r\n")
}
func validMetadata(m Metadata, asof time.Time) bool {
	if len(m.RecordedAt) > 40 {
		return false
	}
	t, e := time.Parse(time.RFC3339Nano, m.RecordedAt)
	if !validRef(m.Ref) || !validInterval(m.Valid) || e != nil || t.After(asof) || len(m.Evidence) == 0 || len(m.Evidence) > 32 {
		return false
	}
	if m.State != Reviewed && m.State != Proposed && m.State != Revoked {
		return false
	}
	if (m.State == Reviewed || m.Review != (Ref{})) && !validRef(m.Review) {
		return false
	}
	seen := map[Ref]bool{}
	for _, r := range m.Evidence {
		if !validRef(r) || seen[r] {
			return false
		}
		seen[r] = true
	}
	if m.Supersedes != nil && (!validRef(*m.Supersedes) || m.Supersedes.ID != m.Ref.ID || m.Supersedes.Revision >= m.Ref.Revision) {
		return false
	}
	return true
}

// New detaches all slices/pointers, verifies exact content pins and references,
// and retains a read-only selected snapshot. It does not persist or authenticate.
func New(s Snapshot) (*Registry, error) {
	// Bound and validate metadata before hashing/detaching caller-provided slices.
	// The pure constructor is not a streaming admission parser or a repository.
	n := len(s.Entities) + len(s.Geographies) + len(s.Establishments) + len(s.Aliases)
	if s.Schema != SchemaVersion || !s.TestOnly || !validScope(s.Scope) || !validRef(s.Ref) || len(s.AsOf) > 40 || n == 0 || n > MaxVersions {
		return nil, ErrSnapshot
	}
	asof, e := time.Parse(time.RFC3339Nano, s.AsOf)
	if e != nil {
		return nil, ErrSnapshot
	}
	evidenceCount := 0
	for _, v := range s.Entities {
		evidenceCount += len(v.Meta.Evidence)
	}
	for _, v := range s.Geographies {
		evidenceCount += len(v.Meta.Evidence)
	}
	for _, v := range s.Establishments {
		evidenceCount += len(v.Meta.Evidence)
	}
	for _, v := range s.Aliases {
		evidenceCount += len(v.Meta.Evidence)
	}
	if evidenceCount > MaxEvidenceRefs {
		return nil, ErrSnapshot
	}
	for _, v := range s.Entities {
		if v.Scope != s.Scope || !validMetadata(v.Meta, asof) {
			return nil, ErrSnapshot
		}
	}
	for _, v := range s.Geographies {
		if v.Scope != s.Scope || !validMetadata(v.Meta, asof) || !validText(v.Country, 64, false) || !validText(v.State, 128, false) || !validText(v.District, 128, true) || !validText(v.LocalArea, 256, true) || !validText(v.PostalCode, 32, true) {
			return nil, ErrSnapshot
		}
	}
	for _, v := range s.Establishments {
		if v.Scope != s.Scope || !validMetadata(v.Meta, asof) || !validRef(v.Entity) || !validRef(v.Geography) {
			return nil, ErrSnapshot
		}
	}
	for _, v := range s.Aliases {
		if v.Scope != s.Scope || !validMetadata(v.Meta, asof) || !validID(v.SourceSystem) || !validKind(v.Kind) || !validText(v.Lexeme, 512, false) || !validRef(v.Establishment) {
			return nil, ErrSnapshot
		}
	}
	if s.Ref.Digest != SnapshotDigest(s) {
		return nil, ErrSnapshot
	}
	s = ordered(s)
	r := &Registry{initialized: true, snapshot: s, entities: map[Ref]EntityVersion{}, geographies: map[Ref]GeographyVersion{}, establishments: map[Ref]EstablishmentVersion{}, aliases: map[aliasKey][]AliasVersion{}}
	// Same ID/revision can never identify two records or kinds in one view.
	seen := map[struct {
		ID       string
		Revision int64
	}]bool{}
	kinds := map[string]string{}
	intervals := map[string][]Interval{}
	versionsByID := map[string][]Metadata{}
	check := func(kind string, m Metadata, scope Scope, want string) bool {
		k := struct {
			ID       string
			Revision int64
		}{m.Ref.ID, m.Ref.Revision}
		if scope != s.Scope || m.Ref.ID == s.Ref.ID || seen[k] || (kinds[m.Ref.ID] != "" && kinds[m.Ref.ID] != kind) || !validMetadata(m, asof) || m.Ref.Digest != want {
			return false
		}
		seen[k] = true
		kinds[m.Ref.ID] = kind
		versionsByID[m.Ref.ID] = append(versionsByID[m.Ref.ID], m)
		if kind != "alias" && m.State == Reviewed {
			intervals[m.Ref.ID] = append(intervals[m.Ref.ID], m.Valid)
		}
		return true
	}
	for _, v := range s.Entities {
		if !check("entity", v.Meta, v.Scope, EntityDigest(v)) {
			return nil, ErrSnapshot
		}
		r.entities[v.Meta.Ref] = v
	}
	for _, v := range s.Geographies {
		if !check("geography", v.Meta, v.Scope, GeographyDigest(v)) || !validText(v.Country, 64, false) || !validText(v.State, 128, false) || !validText(v.District, 128, true) || !validText(v.LocalArea, 256, true) || !validText(v.PostalCode, 32, true) {
			return nil, ErrSnapshot
		}
		r.geographies[v.Meta.Ref] = v
	}
	for _, v := range s.Establishments {
		entity, ok1 := r.entities[v.Entity]
		geo, ok2 := r.geographies[v.Geography]
		if !check("establishment", v.Meta, v.Scope, EstablishmentDigest(v)) || !ok1 || !ok2 || !covers(entity.Meta.Valid, v.Meta.Valid) || !covers(geo.Meta.Valid, v.Meta.Valid) {
			return nil, ErrSnapshot
		}
		r.establishments[v.Meta.Ref] = v
	}
	for _, v := range s.Aliases {
		est, ok := r.establishments[v.Establishment]
		if !check("alias", v.Meta, v.Scope, AliasDigest(v)) || !ok || !covers(est.Meta.Valid, v.Meta.Valid) || !validID(v.SourceSystem) || !validKind(v.Kind) || !validText(v.Lexeme, 512, false) {
			return nil, ErrSnapshot
		}
		k := aliasKey{v.SourceSystem, v.Kind, v.Lexeme}
		r.aliases[k] = append(r.aliases[k], v)
	}
	for _, spans := range intervals {
		sort.Slice(spans, func(i, j int) bool { return spans[i].Start < spans[j].Start })
		for i := 1; i < len(spans); i++ {
			if spans[i].Start < spans[i-1].End {
				return nil, ErrSnapshot
			}
		}
	}
	// A selected as-of view must not keep an overlapping positive version
	// alongside a revoked version of the same immutable ID. Never let an old
	// reviewed record survive an explicit revocation by ignoring its status.
	for _, versions := range versionsByID {
		sort.Slice(versions, func(i, j int) bool { return versions[i].Valid.Start < versions[j].Valid.Start })
		anyEnd, revokedEnd := "", ""
		for _, v := range versions {
			if (v.State == Revoked && v.Valid.Start < anyEnd) || v.Valid.Start < revokedEnd {
				return nil, ErrSnapshot
			}
			if v.Valid.End > anyEnd {
				anyEnd = v.Valid.End
			}
			if v.State == Revoked && v.Valid.End > revokedEnd {
				revokedEnd = v.Valid.End
			}
		}
	}
	r.history = snapshotVersions(s)
	return r, nil
}
func (r *Registry) Snapshot() Snapshot {
	if r == nil {
		return Snapshot{}
	}
	return detached(r.snapshot)
}

// SuggestPostal returns bounded exact geography suggestions only; it cannot be
// used as an alias. It deliberately accepts no legal role or law-selection flag.
func (r *Registry) SuggestPostal(scope Scope, country, postal string, period Interval) ([]PostalSuggestion, error) {
	if r == nil || !r.initialized || scope != r.snapshot.Scope || !validInterval(period) || !validText(country, 64, false) || !validText(postal, 32, false) {
		return nil, ErrRequest
	}
	out := []PostalSuggestion{}
	for _, g := range r.snapshot.Geographies {
		if g.Country == country && g.PostalCode == postal && overlap(g.Meta.Valid, period) {
			if len(out) >= MaxMatchesPerRow {
				return nil, ErrRequest
			}
			out = append(out, PostalSuggestion{g.Meta.Ref, g.Meta.Valid, g.Country, g.State, g.District, g.LocalArea, g.PostalCode, g.Meta.State, true})
		}
	}
	return out, nil
}
