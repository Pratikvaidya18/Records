// Package storage implements append-only, tenant-scoped PostgreSQL persistence.
package storage

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"sort"
	"strconv"
	"strings"
)

// Schema is applied by an explicitly authorized migration identity, never at startup.
//
//go:embed schema.sql
var Schema string
var ErrConflict = errors.New("revision conflict")
var ErrNotFound = errors.New("not found")
var ErrUnauthorized = errors.New("authenticated scope required")

type Scope struct {
	Tenant, Client, Actor string
	// Server-authoritative, current grants for the operation being performed.
	// Billing membership alone must never produce read/edit scope.
	OrganizationWide bool
	AllowedSites     []string
}

// ResourceSiteResolver validates the entire candidate against canonical domain
// persisted domain source rows (not candidate JSON site labels) and returns ALL
// represented site IDs across snapshot, documents and artifacts. It must reject unresolved
// sites; neither request filters nor caller-provided site labels are proof.
// Nil/empty means organization-wide/unknown and needs organization-wide authority.
type ResourceSiteResolver interface {
	ResourceSites(context.Context, Scope, Change) ([]string, error)
}

// Authenticator derives scope from verified session/identity and checks membership.
// It must not trust request headers or client-supplied tenant IDs directly.
type Authenticator interface {
	Authenticate(context.Context) (Scope, error)
}

// PrivateObjects stores immutable private bytes outside PostgreSQL. PutIfAbsent
// must verify content SHA256 and size, never overwrite, and never make public URLs.
// Upload first; commit metadata second. A failed DB commit can leave an orphan;
// garbage collection must only remove unreferenced objects after a grace period.
type PrivateObjects interface {
	PutIfAbsent(context.Context, Scope, string, string, int64, io.Reader) error
	Open(context.Context, Scope, string) (io.ReadCloser, error)
}
type Document struct {
	Kind, ID string
	Payload  json.RawMessage
}
type Artifact struct {
	ID, Kind, SHA256, ObjectKey string
	Size                        int64
	Supersedes                  *string
	Metadata                    json.RawMessage
}
type Change struct {
	BatchID          string
	ExpectedRevision int64
	Snapshot         json.RawMessage
	Documents        []Document
	Artifacts        []Artifact
	Review           json.RawMessage
}
type Version struct {
	Revision  int64
	Snapshot  json.RawMessage
	Documents []Document
	Artifacts []Artifact
}
type Repository struct {
	pool  *pgxpool.Pool
	auth  Authenticator
	sites ResourceSiteResolver
}

// Open fails closed; JSON fallback and anonymous production access are forbidden.
func Open(ctx context.Context, dsn string, auth Authenticator, resolvers ...ResourceSiteResolver) (*Repository, error) {
	if strings.TrimSpace(dsn) == "" || auth == nil || len(resolvers) != 1 || resolvers[0] == nil {
		return nil, ErrUnauthorized
	}
	p, e := pgxpool.New(ctx, dsn)
	if e != nil {
		return nil, e
	}
	var unsafe bool
	e = p.QueryRow(ctx, runtimeSafetySQL).Scan(&unsafe)
	if e != nil || unsafe {
		p.Close()
		if e != nil {
			return nil, e
		}
		return nil, errors.New("database role is not minimally privileged or row security is absent")
	}
	return &Repository{p, auth, resolvers[0]}, nil
}
func (r *Repository) Close() { r.pool.Close() }
func (r *Repository) begin(ctx context.Context) (pgx.Tx, Scope, error) {
	s, e := r.auth.Authenticate(ctx)
	if e != nil {
		return nil, s, ErrUnauthorized
	}
	if s.Tenant == "" || s.Client == "" || s.Actor == "" || (!s.OrganizationWide && len(s.AllowedSites) == 0) {
		return nil, s, ErrUnauthorized
	}
	s.AllowedSites, e = canonicalSites(s.AllowedSites)
	if e != nil {
		return nil, s, ErrUnauthorized
	}
	tx, e := r.pool.Begin(ctx)
	if e != nil {
		return nil, s, e
	}
	allowed, _ := json.Marshal(s.AllowedSites)
	_, e = tx.Exec(ctx, `SELECT set_config('records.tenant',$1,true),set_config('records.client',$2,true),set_config('records.organization_wide',$3,true),set_config('records.allowed_sites',$4,true)`, s.Tenant, s.Client, strconv.FormatBool(s.OrganizationWide), string(allowed))
	if e != nil {
		tx.Rollback(context.Background())
		return nil, s, e
	}
	return tx, s, nil
}
func objectJSON(b json.RawMessage) bool {
	var v map[string]json.RawMessage
	return json.Unmarshal(b, &v) == nil && v != nil
}
func validate(c Change) error {
	if c.BatchID == "" || c.ExpectedRevision < 0 || !objectJSON(c.Snapshot) || !objectJSON(c.Review) {
		return errors.New("batch, revision, object snapshot and review required")
	}
	for _, d := range c.Documents {
		if (d.Kind != "mapping" && d.Kind != "findings") || d.ID == "" || !json.Valid(d.Payload) {
			return errors.New("invalid document")
		}
	}
	for _, a := range c.Artifacts {
		if a.ID == "" || a.Kind == "" || a.ObjectKey == "" || a.Size < 0 || !objectJSON(a.Metadata) {
			return errors.New("invalid artifact")
		}
	}
	return nil
}

// Commit atomically appends snapshot, mapping/findings versions, immutable artifact
// metadata and an authenticated review event, then advances the revision pointer.
func (r *Repository) Commit(ctx context.Context, c Change) (int64, error) {
	if e := validate(c); e != nil {
		return 0, e
	}
	tx, s, e := r.begin(ctx)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback(context.Background())
	sites, e := r.sites.ResourceSites(ctx, s, c)
	if e != nil {
		return 0, ErrUnauthorized
	}
	sites, e = canonicalSites(sites)
	if e != nil || !permitsSites(s, sites) {
		return 0, ErrUnauthorized
	}
	rev := c.ExpectedRevision + 1
	if c.ExpectedRevision == 0 {
		_, e = tx.Exec(ctx, `INSERT INTO records.batches(tenant,client,id,revision,site_ids) VALUES($1,$2,$3,1,$4)`, s.Tenant, s.Client, c.BatchID, sites)
	} else {
		var n int64
		e = tx.QueryRow(ctx, `UPDATE records.batches SET revision=revision+1 WHERE tenant=$1 AND client=$2 AND id=$3 AND revision=$4 AND site_ids=$5 RETURNING revision`, s.Tenant, s.Client, c.BatchID, c.ExpectedRevision, sites).Scan(&n)
	}
	if e != nil {
		return 0, conflict(e)
	}
	_, e = tx.Exec(ctx, `INSERT INTO records.versions(tenant,client,batch,revision,snapshot) VALUES($1,$2,$3,$4,$5)`, s.Tenant, s.Client, c.BatchID, rev, c.Snapshot)
	if e != nil {
		return 0, e
	}
	docs := append([]Document(nil), c.Documents...)
	review, _ := json.Marshal(struct {
		Actor  string          `json:"actor"`
		Detail json.RawMessage `json:"detail"`
	}{s.Actor, c.Review})
	docs = append(docs, Document{"review", "commit", review})
	for _, d := range docs {
		_, e = tx.Exec(ctx, `INSERT INTO records.documents VALUES($1,$2,$3,$4,$5,$6,$7)`, s.Tenant, s.Client, c.BatchID, rev, d.Kind, d.ID, d.Payload)
		if e != nil {
			return 0, e
		}
	}
	for _, a := range c.Artifacts {
		_, e = tx.Exec(ctx, `INSERT INTO records.artifacts VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, s.Tenant, s.Client, c.BatchID, rev, a.ID, a.Kind, a.SHA256, a.ObjectKey, a.Size, a.Supersedes, a.Metadata)
		if e != nil {
			return 0, e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return 0, e
	}
	return rev, nil
}
func conflict(e error) error {
	var p *pgconn.PgError
	if errors.Is(e, pgx.ErrNoRows) || (errors.As(e, &p) && p.Code == "23505") {
		return ErrConflict
	}
	return e
}
func (r *Repository) Load(ctx context.Context, batch string, revision int64) (Version, error) {
	var v Version
	tx, s, e := r.begin(ctx)
	if e != nil {
		return v, e
	}
	defer tx.Rollback(context.Background())
	if revision == 0 {
		e = tx.QueryRow(ctx, `SELECT revision FROM records.batches WHERE tenant=$1 AND client=$2 AND id=$3`, s.Tenant, s.Client, batch).Scan(&revision)
		if e != nil {
			return v, notFound(e)
		}
	}
	e = tx.QueryRow(ctx, `SELECT revision,snapshot FROM records.versions WHERE tenant=$1 AND client=$2 AND batch=$3 AND revision=$4`, s.Tenant, s.Client, batch, revision).Scan(&v.Revision, &v.Snapshot)
	if e != nil {
		return v, notFound(e)
	}
	rows, e := tx.Query(ctx, `SELECT kind,id,payload FROM records.documents WHERE tenant=$1 AND client=$2 AND batch=$3 AND revision=$4 ORDER BY kind,id`, s.Tenant, s.Client, batch, revision)
	if e != nil {
		return v, e
	}
	for rows.Next() {
		var d Document
		if e = rows.Scan(&d.Kind, &d.ID, &d.Payload); e != nil {
			rows.Close()
			return v, e
		}
		v.Documents = append(v.Documents, d)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return v, e
	}
	rows, e = tx.Query(ctx, `SELECT id,kind,sha256,object_key,size_bytes,supersedes,metadata FROM records.artifacts WHERE tenant=$1 AND client=$2 AND batch=$3 AND revision=$4 ORDER BY id`, s.Tenant, s.Client, batch, revision)
	if e != nil {
		return v, e
	}
	for rows.Next() {
		var a Artifact
		if e = rows.Scan(&a.ID, &a.Kind, &a.SHA256, &a.ObjectKey, &a.Size, &a.Supersedes, &a.Metadata); e != nil {
			rows.Close()
			return v, e
		}
		v.Artifacts = append(v.Artifacts, a)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return v, e
	}
	return v, tx.Commit(ctx)
}
func notFound(e error) error {
	if errors.Is(e, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return fmt.Errorf("storage read: %w", e)
}

// canonicalSites makes comparisons deterministic and rejects ambiguous IDs.
func canonicalSites(ids []string) ([]string, error) {
	out := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		if id == "" || strings.TrimSpace(id) != id {
			return nil, ErrUnauthorized
		}
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	sort.Strings(out)
	return out, nil
}
func permitsSites(s Scope, ids []string) bool {
	if s.OrganizationWide {
		return true
	}
	if len(ids) == 0 {
		return false
	}
	allowed := map[string]bool{}
	for _, id := range s.AllowedSites {
		allowed[id] = true
	}
	for _, id := range ids {
		if !allowed[id] {
			return false
		}
	}
	return true
}

// Count returns only wholly authorized batches. PostgreSQL RLS also protects
// arbitrary aggregate queries made under the same transaction scope.
func (r *Repository) Count(ctx context.Context) (int64, error) {
	tx, s, e := r.begin(ctx)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback(context.Background())
	var n int64
	e = tx.QueryRow(ctx, `SELECT count(*) FROM records.batches WHERE tenant=$1 AND client=$2`, s.Tenant, s.Client).Scan(&n)
	if e != nil {
		return 0, e
	}
	return n, tx.Commit(ctx)
}

// Startup verifies deployed-role privileges, schema version and forced RLS.
// Migration credentials must NEVER be used as runtime credentials.
const runtimeSafetySQL = `SELECT
 (SELECT rolsuper OR rolbypassrls OR rolcreaterole OR rolcreatedb OR rolreplication FROM pg_roles WHERE rolname=current_user)
 OR has_schema_privilege(current_user,'records','CREATE')
 OR NOT EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema='records' AND table_name='batches' AND column_name='site_ids')
 OR (SELECT count(*)<>4 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='records' AND c.relname IN ('batches','versions','documents','artifacts'))
 OR EXISTS(SELECT 1 FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace
 WHERE n.nspname='records' AND c.relname IN ('batches','versions','documents','artifacts') AND (
 pg_has_role(current_user,c.relowner,'MEMBER') OR NOT c.relrowsecurity OR NOT c.relforcerowsecurity
 OR has_table_privilege(current_user,c.oid,'TRUNCATE') OR has_table_privilege(current_user,c.oid,'DELETE')
 OR (c.relname<>'batches' AND has_any_column_privilege(current_user,c.oid,'UPDATE'))))
 OR EXISTS(SELECT 1 FROM information_schema.columns WHERE table_schema='records' AND table_name='batches' AND column_name<>'revision'
 AND has_column_privilege(current_user,'records.batches',column_name,'UPDATE'))`
