package recordpack

import (
	"archive/zip"
	"bytes"
	"context"
	"interim-registers/storage"
	"io"
	"strings"
	"testing"
	"time"
)

type fake struct {
	a                               map[Pin]Artifact
	data                            map[string][]byte
	catalog                         Catalog
	revoked, denyFields, denyRights bool
	fenced                          bool
	opens                           int
	proposals                       map[string]DeliveryProposal
}

func (f *fake) WithCurrent(_ context.Context, _ Request, fn func(storage.Scope) error) error {
	if f.revoked {
		return ErrDenied
	}
	f.fenced = true
	defer func() { f.fenced = false }()
	return fn(storage.Scope{Tenant: "t", Client: "c", Actor: "actor", AllowedSites: []string{"site"}})
}
func (f *fake) Resolve(_ context.Context, _ storage.Scope, p Pin) (Artifact, error) {
	a, ok := f.a[p]
	if !ok {
		return a, ErrDenied
	}
	return a, nil
}
func (f *fake) Catalog(context.Context, storage.Scope, Request) (Catalog, error) {
	return f.catalog, nil
}
func (f *fake) Authorize(context.Context, storage.Scope, Request, Artifact) error {
	if f.revoked {
		return ErrDenied
	}
	return nil
}
func (f *fake) Entitled(context.Context, storage.Scope, Request, Artifact) error {
	if f.denyRights {
		return ErrDenied
	}
	return nil
}
func (f *fake) Disclosure(context.Context, storage.Scope, Request, Artifact) error {
	if f.denyFields {
		return ErrDenied
	}
	return nil
}
func (f *fake) Open(_ context.Context, _ storage.Scope, key string) (io.ReadCloser, error) {
	f.opens++
	return io.NopCloser(bytes.NewReader(f.data[key])), nil
}
func (f *fake) PutIfAbsent(context.Context, storage.Scope, string, string, int64, io.Reader) error {
	panic("must not write source")
}
func (f *fake) Reserve(_ context.Context, s storage.Scope, p DeliveryProposal) error {
	if !f.fenced || s.Tenant != "t" || f.proposals[p.ID].ID != "" {
		return ErrDenied
	}
	f.proposals[p.ID] = p
	return nil
}
func fixture() (Service, Request, *fake) {
	b := []byte("synthetic inspected PDF bytes")
	p := Pin{ID: "../../secret.pdf", Version: "1", SHA256: digest(b)}
	period := Period{"2026-01-01", "2026-02-01"}
	a := Artifact{Pin: p, Tenant: "t", Client: "c", Entity: "entity", Site: "site", Sites: []string{"site"}, Jurisdiction: "region", Act: "act", RecordType: "record", Period: period, Format: "pdf", ObjectKey: "private-key", Recipient: "recipient", Purpose: "inspection", DisclosurePolicy: "policy-version-hash", Size: int64(len(b)), Processed: true, Synthetic: true}
	r := Request{Pins: []Pin{p}, Entity: a.Entity, Site: a.Site, Jurisdiction: a.Jurisdiction, Act: a.Act, Authority: "authority", Recipient: a.Recipient, Purpose: a.Purpose, Periods: []Period{period}, Formats: []string{"pdf"}, Inspection: true}
	f := &fake{a: map[Pin]Artifact{p: a}, data: map[string][]byte{a.ObjectKey: b}, proposals: map[string]DeliveryProposal{}}
	f.catalog = Catalog{ID: "test-only", Version: "1", SHA256: digest([]byte("catalog")), Authority: r.Authority, Jurisdiction: r.Jurisdiction, Act: r.Act, Qualified: true, Requirements: []Requirement{{ID: "requirement", RecordType: a.RecordType, Entity: a.Entity, Site: a.Site, Jurisdiction: a.Jurisdiction, Act: a.Act, Format: a.Format, Period: period}}}
	return Service{Backend: f, Objects: f, Clock: time.Now}, r, f
}
func TestDeterministicSafeArchiveAndExactBytes(t *testing.T) {
	s, r, f := fixture()
	var first []byte
	for n := 0; n < 2; n++ {
		err := s.Assemble(context.Background(), r, func(m Manifest, b []byte) error {
			if !f.fenced || !m.InspectionReady || m.StatutoryRelease {
				t.Fatal("bad status/fence")
			}
			if n == 0 {
				first = append([]byte(nil), b...)
			} else if !bytes.Equal(first, b) {
				t.Fatal("nondeterministic")
			}
			zr, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
			if e != nil {
				t.Fatal(e)
			}
			if len(zr.File) != 2 || zr.File[0].Name != "manifest.json" {
				t.Fatal("not manifest first")
			}
			for _, z := range zr.File {
				if strings.Contains(z.Name, "..") || strings.HasPrefix(z.Name, "/") {
					t.Fatal("unsafe path")
				}
			}
			rd, _ := zr.File[1].Open()
			got, _ := io.ReadAll(rd)
			rd.Close()
			if !bytes.Equal(got, f.data["private-key"]) {
				t.Fatal("bytes changed")
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
func TestFailClosed(t *testing.T) {
	cases := map[string]func(*Request, *fake){
		"mixed-tenant":      func(r *Request, f *fake) { a := f.a[r.Pins[0]]; a.Tenant = "other"; f.a[a.Pin] = a },
		"mixed-client":      func(r *Request, f *fake) { a := f.a[r.Pins[0]]; a.Client = "other"; f.a[a.Pin] = a },
		"other-site-hidden": func(r *Request, f *fake) { a := f.a[r.Pins[0]]; a.Sites = append(a.Sites, "other"); f.a[a.Pin] = a },
		"stale-hash":        func(r *Request, f *fake) { f.data["private-key"] = []byte("changed") },
		"failed":            func(r *Request, f *fake) { a := f.a[r.Pins[0]]; a.Failed = true; f.a[a.Pin] = a },
		"unprocessed":       func(r *Request, f *fake) { a := f.a[r.Pins[0]]; a.Processed = false; f.a[a.Pin] = a },
		"real-data":         func(r *Request, f *fake) { a := f.a[r.Pins[0]]; a.Synthetic = false; f.a[a.Pin] = a },
		"recipient":         func(r *Request, f *fake) { r.Recipient = "other" },
		"revoked":           func(r *Request, f *fake) { f.revoked = true },
		"field-policy":      func(r *Request, f *fake) { f.denyFields = true },
		"entitlement":       func(r *Request, f *fake) { f.denyRights = true },
		"duplicate-pin":     func(r *Request, f *fake) { r.Pins = append(r.Pins, r.Pins[0]) },
		"format-traversal":  func(r *Request, f *fake) { r.Formats = []string{"../../pdf"} },
		"invalid-period":    func(r *Request, f *fake) { r.Periods[0].Until = "2025-01-01" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			s, r, f := fixture()
			change(&r, f)
			called := false
			e := s.Assemble(context.Background(), r, func(Manifest, []byte) error { called = true; return nil })
			if e == nil || called {
				t.Fatal("disclosed denied data")
			}
		})
	}
}
func TestMissingAndUnqualifiedNeverReady(t *testing.T) {
	for _, kind := range []string{"period", "catalog", "requirement", "format"} {
		t.Run(kind, func(t *testing.T) {
			s, r, f := fixture()
			switch kind {
			case "period":
				r.Periods = append(r.Periods, Period{"2026-02-01", "2026-03-01"})
			case "catalog":
				f.catalog.Qualified = false
			case "requirement":
				f.catalog.Requirements[0].RecordType = "missing"
			case "format":
				r.Formats = append(r.Formats, "xlsx")
			}
			e := s.Assemble(context.Background(), r, func(m Manifest, _ []byte) error {
				if m.InspectionReady || len(m.Missing) == 0 {
					t.Fatal("false complete")
				}
				return nil
			})
			if e != nil {
				t.Fatal(e)
			}
		})
	}
}
func TestDuplicateNamesDistinctVersionsAndOrder(t *testing.T) {
	s, r, f := fixture()
	a := f.a[r.Pins[0]]
	a.Pin.Version = "2"
	f.a[a.Pin] = a
	r.Pins = append(r.Pins, a.Pin)
	var one []byte
	run := func() {
		if e := s.Assemble(context.Background(), r, func(m Manifest, b []byte) error {
			if m.Entries[0].Path == m.Entries[1].Path {
				t.Fatal("collision")
			}
			if one == nil {
				one = append([]byte(nil), b...)
			} else if !bytes.Equal(one, b) {
				t.Fatal("selection order affects output")
			}
			return nil
		}); e != nil {
			t.Fatal(e)
		}
	}
	run()
	r.Pins[0], r.Pins[1] = r.Pins[1], r.Pins[0]
	run()
}
func TestProposalRecipientExpiryReplayAndRevocation(t *testing.T) {
	s, r, f := fixture()
	now := time.Now()
	if e := s.Propose(context.Background(), r, "proposal", now.Add(time.Hour), f); e != nil {
		t.Fatal(e)
	}
	p := f.proposals["proposal"]
	if p.Recipient != r.Recipient || !validHash(p.ZIPHash) {
		t.Fatal("unbound")
	}
	if s.Propose(context.Background(), r, "proposal", now.Add(time.Hour), f) == nil {
		t.Fatal("replay")
	}
	if s.Propose(context.Background(), r, "expired", now, f) == nil {
		t.Fatal("expired")
	}
	f.revoked = true
	if s.Propose(context.Background(), r, "revoked", now.Add(time.Hour), f) == nil {
		t.Fatal("revoked")
	}
	if len(f.proposals) != 1 {
		t.Fatal("unexpected proposal")
	}
}

func TestMissingDependenciesAndOversizedObjects(t *testing.T) {
	for _, kind := range []string{"backend", "objects", "oversize", "unknown-policy", "record-filter", "catalog-period"} {
		t.Run(kind, func(t *testing.T) {
			s, r, f := fixture()
			switch kind {
			case "backend":
				s.Backend = nil
			case "objects":
				s.Objects = nil
			case "oversize":
				a := f.a[r.Pins[0]]
				a.Size = MaxBytes + 1
				f.a[a.Pin] = a
			case "unknown-policy":
				a := f.a[r.Pins[0]]
				a.DisclosurePolicy = ""
				f.a[a.Pin] = a
			case "record-filter":
				r.RecordTypes = []string{"unselected"}
			case "catalog-period":
				f.catalog.Requirements[0].Period = Period{"2025-01-01", "2025-02-01"}
			}
			called := false
			e := s.Assemble(context.Background(), r, func(m Manifest, _ []byte) error {
				called = true
				if kind == "catalog-period" && (m.InspectionReady || len(m.Missing) == 0) {
					t.Fatal("invalid catalogue ready")
				}
				return nil
			})
			if kind == "catalog-period" {
				if e != nil || !called {
					t.Fatal("missing catalogue status")
				}
			} else if e == nil || called {
				t.Fatal("missing gate allowed")
			}
		})
	}
}
func TestExpiryRecheckedAtCommit(t *testing.T) {
	s, r, f := fixture()
	now := time.Now()
	calls := 0
	s.Clock = func() time.Time {
		calls++
		if calls > 1 {
			return now.Add(2 * time.Hour)
		}
		return now
	}
	if s.Propose(context.Background(), r, "late", now.Add(time.Hour), f) == nil || len(f.proposals) > 0 {
		t.Fatal("expired during assembly proposal committed")
	}
}

func TestEveryExplicitRequestedFamilyMustBeCovered(t *testing.T) {
	for _, kind := range []string{"missing-artifact-and-catalog", "missing-artifact-only", "missing-catalog-only", "complete"} {
		t.Run(kind, func(t *testing.T) {
			s, r, f := fixture()
			r.RecordTypes = []string{"record", "record-B"}
			if kind == "missing-artifact-only" || kind == "complete" {
				q := f.catalog.Requirements[0]
				q.ID = "B"
				q.RecordType = "record-B"
				f.catalog.Requirements = append(f.catalog.Requirements, q)
			}
			if kind == "missing-catalog-only" || kind == "complete" {
				a := f.a[r.Pins[0]]
				a.Pin.ID = "B"
				a.RecordType = "record-B"
				f.a[a.Pin] = a
				r.Pins = append(r.Pins, a.Pin)
			}
			err := s.Assemble(context.Background(), r, func(m Manifest, _ []byte) error {
				if kind == "complete" {
					if !m.InspectionReady || len(m.Missing) != 0 {
						t.Fatal("fully covered set not ready")
					}
					return nil
				}
				if m.InspectionReady || len(m.Missing) == 0 {
					t.Fatal("requested family silently omitted")
				}
				missing, unqualified := false, false
				for _, gap := range m.Missing {
					if strings.HasPrefix(gap, "requested-record-missing:") {
						missing = true
					}
					if strings.HasPrefix(gap, "inspection-record-unqualified:") {
						unqualified = true
					}
				}
				if missing != (kind != "missing-catalog-only") || unqualified != (kind != "missing-artifact-only") {
					t.Fatal("missing evidence and unqualified catalogue not distinguished", m.Missing)
				}
				if unqualified && m.CatalogQualified {
					t.Fatal("unsupported family qualified")
				}
				return nil
			})
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}
