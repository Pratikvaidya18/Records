package storage

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
	"strings"
	"sync"
	"testing"
)

type fixedAuth Scope
type fixedSites []string

func (f fixedSites) ResourceSites(context.Context, Scope, Change) ([]string, error) {
	return []string(f), nil
}

func (a fixedAuth) Authenticate(context.Context) (Scope, error) { return Scope(a), nil }
func change(id string, rev int64) Change {
	return Change{BatchID: id, ExpectedRevision: rev, Snapshot: json.RawMessage(`{"status":"review"}`), Review: json.RawMessage(`{"action":"save"}`), Documents: []Document{{"mapping", "table1", json.RawMessage(`{"employee":"emp"}`)}, {"findings", "v1", json.RawMessage(`[]`)}}}
}
func artifact(id, key string) Artifact {
	return Artifact{ID: id, Kind: "xlsx", SHA256: strings.Repeat("a", 64), ObjectKey: key, Size: 5, Metadata: json.RawMessage(`{}`)}
}
func TestValidation(t *testing.T) {
	c := change("one", 0)
	if validate(c) != nil {
		t.Fatal("valid rejected")
	}
	c.Review = nil
	if validate(c) == nil {
		t.Fatal("missing review accepted")
	}
	if _, e := Open(context.Background(), "", nil); !errors.Is(e, ErrUnauthorized) {
		t.Fatal(e)
	}
}
func TestPostgres(t *testing.T) {
	dsn := os.Getenv("RECORDS_TEST_DSN")
	if dsn == "" {
		t.Skip("real PostgreSQL not configured: set RECORDS_TEST_DSN")
	}
	ctx := context.Background()
	a := fixedAuth{Tenant: "tenant-a", Client: "client-a", Actor: "reviewer", OrganizationWide: true}
	r, e := Open(ctx, dsn, a, fixedSites{"site-a"})
	if e != nil {
		t.Fatal(e)
	}
	defer func() { r.Close() }()
	c := change("batch", 0)
	c.Artifacts = []Artifact{artifact("a1", "objects/tenant-a/a1")}
	if n, e := r.Commit(ctx, c); e != nil || n != 1 {
		t.Fatalf("create %d %v", n, e)
	}
	t.Run("restart durability", func(t *testing.T) {
		r.Close()
		r, e = Open(ctx, dsn, a, fixedSites{"site-a"})
		if e != nil {
			t.Fatal(e)
		}
		v, e := r.Load(ctx, "batch", 0)
		if e != nil || v.Revision != 1 || len(v.Documents) != 3 || len(v.Artifacts) != 1 {
			t.Fatalf("%+v %v", v, e)
		}
	})

	t.Run("site full containment and counts", func(t *testing.T) {
		mixed, e := Open(ctx, dsn, a, fixedSites{"site-a", "site-b"})
		if e != nil {
			t.Fatal(e)
		}
		defer mixed.Close()
		mixedChange := change("mixed", 0)
		mixedChange.Artifacts = []Artifact{artifact("mixed-artifact", "objects/mixed")}
		if _, e = mixed.Commit(ctx, mixedChange); e != nil {
			t.Fatal(e)
		}
		unknown, e := Open(ctx, dsn, a, fixedSites{})
		if e != nil {
			t.Fatal(e)
		}
		defer unknown.Close()
		if _, e = unknown.Commit(ctx, change("unknown", 0)); e != nil {
			t.Fatal(e)
		}
		limited := fixedAuth{Tenant: "tenant-a", Client: "client-a", Actor: "site-reviewer", AllowedSites: []string{"site-a"}}
		sr, e := Open(ctx, dsn, limited, fixedSites{"site-a"})
		if e != nil {
			t.Fatal(e)
		}
		defer sr.Close()
		if _, e = sr.Load(ctx, "batch", 0); e != nil {
			t.Fatal(e)
		}
		for _, id := range []string{"mixed", "unknown"} {
			if _, e = sr.Load(ctx, id, 0); !errors.Is(e, ErrNotFound) {
				t.Fatalf("site leak %s %v", id, e)
			}
		}
		if n, e := sr.Count(ctx); e != nil || n != 1 {
			t.Fatalf("count leak %d %v", n, e)
		}
		both := limited
		both.AllowedSites = []string{"site-a", "site-b"}
		br, e := Open(ctx, dsn, both, fixedSites{"site-a", "site-b"})
		if e != nil {
			t.Fatal(e)
		}
		defer br.Close()
		if _, e = br.Load(ctx, "mixed", 0); e != nil {
			t.Fatal(e)
		}
		if _, e = br.Load(ctx, "unknown", 0); !errors.Is(e, ErrNotFound) {
			t.Fatal("unknown scope leak", e)
		}
		// Request snapshot claims are irrelevant to the trusted resource resolver.
		spoof, e := Open(ctx, dsn, limited, fixedSites{"site-b"})
		if e != nil {
			t.Fatal(e)
		}
		defer spoof.Close()
		c := change("spoof", 0)
		c.Snapshot = json.RawMessage(`{"site_ids":["site-a"]}`)
		if _, e = spoof.Commit(ctx, c); !errors.Is(e, ErrUnauthorized) {
			t.Fatal("spoof accepted", e)
		}
		// Direct SQL counts for children must be restricted too, not postfiltered.
		tx, _, e := sr.begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback(ctx)
		var n int
		if e = tx.QueryRow(ctx, `SELECT count(*) FROM records.versions WHERE batch IN ('mixed','unknown')`).Scan(&n); e != nil || n != 0 {
			t.Fatal("child row leak", n, e)
		}
		if e = tx.QueryRow(ctx, `SELECT count(*) FROM records.documents WHERE batch IN ('mixed','unknown')`).Scan(&n); e != nil || n != 0 {
			t.Fatal("document leak", n, e)
		}
		if e = tx.QueryRow(ctx, `SELECT count(*) FROM records.artifacts WHERE batch IN ('mixed','unknown')`).Scan(&n); e != nil || n != 0 {
			t.Fatal("artifact metadata leak", n, e)
		}
	})
	t.Run("scope cannot be changed", func(t *testing.T) {
		changed, e := Open(ctx, dsn, a, fixedSites{"site-b"})
		if e != nil {
			t.Fatal(e)
		}
		defer changed.Close()
		if _, e = changed.Commit(ctx, change("batch", 1)); !errors.Is(e, ErrConflict) {
			t.Fatal("scope change accepted", e)
		}
	})
	t.Run("tenant isolation", func(t *testing.T) {
		other, e := Open(ctx, dsn, fixedAuth{Tenant: "tenant-b", Client: "client-a", Actor: "other", OrganizationWide: true}, fixedSites{"site-a"})
		if e != nil {
			t.Fatal(e)
		}
		defer other.Close()
		if _, e = other.Load(ctx, "batch", 0); !errors.Is(e, ErrNotFound) {
			t.Fatal(e)
		}
		if _, e = other.Commit(ctx, change("batch", 0)); e != nil {
			t.Fatal(e)
		}
	})
	t.Run("client isolation", func(t *testing.T) {
		other, e := Open(ctx, dsn, fixedAuth{Tenant: "tenant-a", Client: "client-b", Actor: "other", OrganizationWide: true}, fixedSites{"site-a"})
		if e != nil {
			t.Fatal(e)
		}
		defer other.Close()
		if _, e = other.Load(ctx, "batch", 0); !errors.Is(e, ErrNotFound) {
			t.Fatal(e)
		}
	})
	t.Run("atomic rollback", func(t *testing.T) {
		bad := change("batch", 1)
		bad.Artifacts = []Artifact{artifact("new", "objects/new"), artifact("a1", "objects/duplicate")}
		if _, e = r.Commit(ctx, bad); e == nil {
			t.Fatal("duplicate accepted")
		}
		v, e := r.Load(ctx, "batch", 0)
		if e != nil || v.Revision != 1 {
			t.Fatal(v, e)
		}
		if _, e = r.Load(ctx, "batch", 2); !errors.Is(e, ErrNotFound) {
			t.Fatal(e)
		}
	})
	t.Run("optimistic concurrent conflict", func(t *testing.T) {
		var wg sync.WaitGroup
		errs := make(chan error, 2)
		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() { defer wg.Done(); _, e := r.Commit(ctx, change("batch", 1)); errs <- e }()
		}
		wg.Wait()
		close(errs)
		success, conflicts := 0, 0
		for e := range errs {
			if e == nil {
				success++
			} else if errors.Is(e, ErrConflict) {
				conflicts++
			} else {
				t.Fatal(e)
			}
		}
		if success != 1 || conflicts != 1 {
			t.Fatal(success, conflicts)
		}
	})
	t.Run("correction link", func(t *testing.T) {
		c := change("batch", 2)
		next := artifact("a2", "objects/a2")
		old := "a1"
		next.Supersedes = &old
		c.Artifacts = []Artifact{next}
		if _, e = r.Commit(ctx, c); e != nil {
			t.Fatal(e)
		}
		v, e := r.Load(ctx, "batch", 3)
		if e != nil || *v.Artifacts[0].Supersedes != "a1" {
			t.Fatal(v, e)
		}
		original, e := r.Load(ctx, "batch", 1)
		if e != nil || original.Artifacts[0].ID != "a1" {
			t.Fatal(original, e)
		}
	})
	t.Run("invalid correction rollback", func(t *testing.T) {
		c := change("batch", 3)
		next := artifact("a3", "objects/a3")
		missing := "absent"
		next.Supersedes = &missing
		c.Artifacts = []Artifact{next}
		if _, e = r.Commit(ctx, c); e == nil {
			t.Fatal("missing correction accepted")
		}
		v, _ := r.Load(ctx, "batch", 0)
		if v.Revision != 3 {
			t.Fatal(v)
		}
	})
	t.Run("database immutable and RLS", func(t *testing.T) {
		p, e := pgxpool.New(ctx, dsn)
		if e != nil {
			t.Fatal(e)
		}
		defer p.Close()
		var n int
		if e = p.QueryRow(ctx, `SELECT count(*) FROM records.artifacts`).Scan(&n); e != nil || n != 0 {
			t.Fatal("unscoped read", n, e)
		}
		tx, e := p.Begin(ctx)
		if e != nil {
			t.Fatal(e)
		}
		defer tx.Rollback(ctx)
		tx.Exec(ctx, `SELECT set_config('records.tenant','tenant-a',true),set_config('records.client','client-a',true),set_config('records.organization_wide','true',true)`)
		if _, e = tx.Exec(ctx, `UPDATE records.artifacts SET kind='tampered' WHERE id='a1'`); e == nil {
			t.Fatal("immutable artifact changed")
		}
	})
}
