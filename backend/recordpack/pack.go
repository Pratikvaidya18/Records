// Package recordpack assembles exact immutable processed records. It is an
// isolated synthetic candidate, not an HTTP endpoint or a statutory release.
package recordpack

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"time"

	"interim-registers/storage"
)

var ErrDenied = errors.New("record pack unavailable")

const MaxBytes int64 = 32 << 20

type Pin struct{ ID, Version, SHA256 string }
type Period struct{ From, Until string } // ISO dates, half-open [From, Until).
type Request struct {
	Pins                                                           []Pin
	Entity, Site, Jurisdiction, Act, Authority, Recipient, Purpose string
	Periods                                                        []Period
	Formats                                                        []string // pdf and/or xlsx
	Inspection                                                     bool
	RecordTypes                                                    []string // Explicit requested families; every period/format must be covered.
}

// Artifact is authoritative repository metadata, never request-supplied claims.
// Sites covers all represented sites, not just the visible label. DisclosurePolicy
// must bind inspected final bytes to the recipient/purpose/field projection.
type Artifact struct {
	Pin                                                         Pin
	Tenant, Client, Entity, Site, Jurisdiction, Act, RecordType string
	Period                                                      Period
	Sites                                                       []string
	Format, ObjectKey, Recipient, Purpose, DisclosurePolicy     string
	Size                                                        int64
	Processed, Failed, Synthetic                                bool
}
type Requirement struct {
	ID, RecordType, Entity, Site, Jurisdiction, Act, Format string
	Period                                                  Period
}
type Catalog struct {
	ID, Version, SHA256, Authority, Jurisdiction, Act string
	Qualified                                         bool
	Requirements                                      []Requirement
}
type Entry struct {
	Pin                                                                         Pin
	Path, Entity, Site, Jurisdiction, Act, RecordType, Format, DisclosurePolicy string
	Period                                                                      Period
	Size                                                                        int64
}
type Manifest struct {
	Schema, Recipient, Purpose, Authority               string
	Entries                                             []Entry
	Missing                                             []string
	CatalogID, CatalogVersion, CatalogSHA256            string
	CatalogQualified, InspectionReady, StatutoryRelease bool
}

// Backend is trusted integration, not a caller-populated permission object.
// WithCurrent MUST authenticate and hold a source/privacy/authorization/entitlement
// lease across resolution, output inspection, proposal commit and byte disclosure.
// Check functions MUST deny unknown, expired or revoked evidence and inspect every
// represented site and transitive restricted dependency. Isolated boolean checks
// do not provide a revocation fence. No production adapter is provided here.
type Backend interface {
	WithCurrent(context.Context, Request, func(storage.Scope) error) error
	Resolve(context.Context, storage.Scope, Pin) (Artifact, error)
	Catalog(context.Context, storage.Scope, Request) (Catalog, error)
	Authorize(context.Context, storage.Scope, Request, Artifact) error
	Entitled(context.Context, storage.Scope, Request, Artifact) error
	Disclosure(context.Context, storage.Scope, Request, Artifact) error
}
type Service struct {
	Backend Backend
	Objects storage.PrivateObjects
	Clock   func() time.Time // Trusted server clock; required for delivery proposals.
}

func digest(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }
func validHash(s string) bool {
	b, e := hex.DecodeString(s)
	return e == nil && len(b) == 32 && hex.EncodeToString(b) == s
}
func validPeriod(p Period) bool {
	a, e := time.Parse("2006-01-02", p.From)
	b, f := time.Parse("2006-01-02", p.Until)
	return e == nil && f == nil && a.Before(b)
}
func contains[T comparable](xs []T, x T) bool {
	for _, v := range xs {
		if x == v {
			return true
		}
	}
	return false
}
func validate(r Request) error {
	if len(r.Pins) == 0 || len(r.Pins) > 1000 || len(r.RecordTypes) > 128 || len(r.Periods) == 0 || len(r.Periods) > 120 || len(r.Formats) == 0 || len(r.Formats) > 2 || r.Entity == "" || r.Site == "" || r.Jurisdiction == "" || r.Act == "" || r.Recipient == "" || r.Purpose == "" || (r.Inspection && r.Authority == "") {
		return ErrDenied
	}
	types := map[string]bool{}
	for _, typ := range r.RecordTypes {
		if typ == "" || types[typ] {
			return ErrDenied
		}
		types[typ] = true
	}
	seen := map[Pin]bool{}
	for _, p := range r.Pins {
		if p.ID == "" || p.Version == "" || !validHash(p.SHA256) || seen[p] {
			return ErrDenied
		}
		seen[p] = true
	}
	for _, p := range r.Periods {
		if !validPeriod(p) {
			return ErrDenied
		}
	}
	for _, f := range r.Formats {
		if f != "pdf" && f != "xlsx" {
			return ErrDenied
		}
	}
	return nil
}
func match(a Artifact, q Requirement) bool {
	return a.RecordType == q.RecordType && a.Entity == q.Entity && a.Site == q.Site && a.Jurisdiction == q.Jurisdiction && a.Act == q.Act && a.Format == q.Format && a.Period == q.Period
}

// Assemble discloses ZIP bytes and its manifest only via sink while the fence is
// held. The sink must finish bounded disclosure synchronously; retaining bytes or
// publishing a public URL bypasses this contract. No master is transformed here:
// differing field permissions require a separately inspected immutable derivative.
func (s Service) Assemble(ctx context.Context, r Request, sink func(Manifest, []byte) error) error {
	if sink == nil {
		return ErrDenied
	}
	return s.assemble(ctx, r, func(_ storage.Scope, m Manifest, b []byte) error { return sink(m, b) })
}
func (s Service) assemble(ctx context.Context, r Request, sink func(storage.Scope, Manifest, []byte) error) error {
	if s.Backend == nil || s.Objects == nil || sink == nil || validate(r) != nil {
		return ErrDenied
	}
	return s.Backend.WithCurrent(ctx, r, func(scope storage.Scope) error {
		if scope.Tenant == "" || scope.Client == "" || scope.Actor == "" {
			return ErrDenied
		}
		pins := append([]Pin(nil), r.Pins...)
		sort.Slice(pins, func(i, j int) bool {
			a, _ := json.Marshal(pins[i])
			b, _ := json.Marshal(pins[j])
			return bytes.Compare(a, b) < 0
		})
		m := Manifest{Schema: "recordpack/v1-synthetic", Recipient: r.Recipient, Purpose: r.Purpose, Authority: r.Authority, Entries: []Entry{}, Missing: []string{}}
		artifacts := []Artifact{}
		payloads := [][]byte{}
		var total int64
		for i, p := range pins {
			a, e := s.Backend.Resolve(ctx, scope, p)
			if e != nil {
				return ErrDenied
			}
			if a.Pin != p || a.Tenant != scope.Tenant || a.Client != scope.Client || !a.Synthetic || !a.Processed || a.Failed || (len(r.RecordTypes) > 0 && !contains(r.RecordTypes, a.RecordType)) || a.Entity != r.Entity || a.Site != r.Site || a.Jurisdiction != r.Jurisdiction || a.Act != r.Act || !contains(r.Periods, a.Period) || !contains(r.Formats, a.Format) || a.Recipient != r.Recipient || a.Purpose != r.Purpose || a.DisclosurePolicy == "" || a.ObjectKey == "" || a.Size <= 0 || a.Size > MaxBytes || total > MaxBytes-a.Size || len(a.Sites) == 0 {
				return ErrDenied
			}
			for _, site := range a.Sites {
				if site != r.Site || (!scope.OrganizationWide && !contains(scope.AllowedSites, site)) {
					return ErrDenied
				}
			}
			if s.Backend.Authorize(ctx, scope, r, a) != nil || s.Backend.Entitled(ctx, scope, r, a) != nil || s.Backend.Disclosure(ctx, scope, r, a) != nil {
				return ErrDenied
			}
			rd, e := s.Objects.Open(ctx, scope, a.ObjectKey)
			if e != nil {
				return ErrDenied
			}
			b, e := io.ReadAll(io.LimitReader(rd, a.Size+1))
			ce := rd.Close()
			if e != nil || ce != nil || int64(len(b)) != a.Size || digest(b) != p.SHA256 {
				return ErrDenied
			}
			total += a.Size
			// No source filename, identifier or directory becomes an archive path.
			path := fmt.Sprintf("records/%04d-%s.%s", i+1, p.SHA256, a.Format)
			m.Entries = append(m.Entries, Entry{Pin: p, Path: path, Entity: a.Entity, Site: a.Site, Jurisdiction: a.Jurisdiction, Act: a.Act, RecordType: a.RecordType, Format: a.Format, DisclosurePolicy: a.DisclosurePolicy, Period: a.Period, Size: a.Size})
			artifacts = append(artifacts, a)
			payloads = append(payloads, b)
		}
		for _, period := range r.Periods {
			for _, format := range r.Formats {
				found := false
				for _, a := range artifacts {
					if a.Period == period && a.Format == format {
						found = true
					}
				}
				if !found {
					m.Missing = append(m.Missing, "requested-period-format:"+period.From+":"+period.Until+":"+format)
				}
			}
		}

		// Explicit requested families are an expected set, not merely a filter.
		// Missing evidence never establishes legal non-applicability.
		for _, period := range r.Periods {
			for _, typ := range r.RecordTypes {
				for _, format := range r.Formats {
					found := false
					for _, a := range artifacts {
						if a.Period == period && a.RecordType == typ && a.Format == format {
							found = true
						}
					}
					if !found {
						m.Missing = append(m.Missing, "requested-record-missing:"+period.From+":"+period.Until+":"+typ+":"+format)
					}
				}
			}
		}
		if r.Inspection {
			c, e := s.Backend.Catalog(ctx, scope, r)
			if e != nil {
				return ErrDenied
			}
			m.CatalogID = c.ID
			m.CatalogVersion = c.Version
			m.CatalogSHA256 = c.SHA256
			qualified := c.Qualified && c.ID != "" && c.Version != "" && validHash(c.SHA256) && c.Authority == r.Authority && c.Jurisdiction == r.Jurisdiction && c.Act == r.Act && len(c.Requirements) > 0
			ids := map[string]bool{}
			for _, q := range c.Requirements {
				if q.ID == "" || ids[q.ID] || q.RecordType == "" || q.Entity != r.Entity || q.Site != r.Site || q.Jurisdiction != r.Jurisdiction || q.Act != r.Act || !validPeriod(q.Period) || !contains(r.Periods, q.Period) || !contains(r.Formats, q.Format) {
					qualified = false
				}
				ids[q.ID] = true
				found := false
				for _, a := range artifacts {
					if match(a, q) {
						found = true
					}
				}
				if !found {
					m.Missing = append(m.Missing, "requirement:"+q.ID)
				}
			}
			for _, period := range r.Periods {
				covered := false
				for _, q := range c.Requirements {
					if q.Period == period {
						covered = true
					}
				}
				if !covered {
					qualified = false
					m.Missing = append(m.Missing, "inspection-period-unqualified:"+period.From+":"+period.Until)
				}
			}

			// Catalogue omission means unsupported/unknown qualification, not not-applicable.
			for _, period := range r.Periods {
				for _, typ := range r.RecordTypes {
					for _, format := range r.Formats {
						covered := false
						for _, q := range c.Requirements {
							if q.Period == period && q.RecordType == typ && q.Format == format {
								covered = true
							}
						}
						if !covered {
							qualified = false
							m.Missing = append(m.Missing, "inspection-record-unqualified:"+period.From+":"+period.Until+":"+typ+":"+format)
						}
					}
				}
			}
			m.CatalogQualified = qualified
			if !qualified {
				m.Missing = append(m.Missing, "inspection-catalog-unqualified")
			}
			m.InspectionReady = qualified && len(m.Missing) == 0
		}
		sort.Strings(m.Missing)
		manifest, e := json.MarshalIndent(m, "", "  ")
		if e != nil {
			return ErrDenied
		}
		var out bytes.Buffer
		z := zip.NewWriter(&out)
		write := func(name string, b []byte) error {
			h := &zip.FileHeader{Name: name, Method: zip.Store}
			h.SetMode(0600)
			w, e := z.CreateHeader(h)
			if e != nil {
				return e
			}
			_, e = w.Write(b)
			return e
		}
		if e = write("manifest.json", manifest); e != nil {
			return e
		}
		for i, entry := range m.Entries {
			if e = write(entry.Path, payloads[i]); e != nil {
				return e
			}
		}
		if e = z.Close(); e != nil {
			return e
		}
		return sink(scope, m, out.Bytes())
	})
}

// DeliveryProposal is a record for later explicit approval, never an email or URL.
type DeliveryProposal struct {
	ID, Recipient, Purpose, ZIPHash string
	Expires                         time.Time
}

// ProposalStore must atomically reserve a unique ID and reject replay, including
// after restart. It must bind the authenticated scope and immutable exact proposal.
type ProposalStore interface {
	Reserve(context.Context, storage.Scope, DeliveryProposal) error
}

// Propose uses Assemble's fence; recipient is never inferred from an address.
// Store adapter receives authenticated scope within the same currentness fence.
func (s Service) Propose(ctx context.Context, r Request, id string, expires time.Time, store ProposalStore) error {
	if s.Clock == nil {
		return ErrDenied
	}
	now := s.Clock()
	if id == "" || store == nil || !expires.After(now) || expires.Sub(now) > 24*time.Hour {
		return ErrDenied
	}
	return s.assemble(ctx, r, func(scope storage.Scope, _ Manifest, b []byte) error {
		if !expires.After(s.Clock()) {
			return ErrDenied
		}
		return store.Reserve(ctx, scope, DeliveryProposal{ID: id, Recipient: r.Recipient, Purpose: r.Purpose, ZIPHash: digest(b), Expires: expires})
	})
}
