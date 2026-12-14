package platform

// Phase 2 step 2 (e) side stores: the alerts state (reminder settings, user
// channel preferences, the sent log, the outbox, ICS feed tokens, run
// history and letter templates) lives per tenant in records.tenant_doc
// (kind 'alerts', RLS on tenant_id) when the server has Postgres. Writers on
// every replica take the row lock (SELECT .. FOR UPDATE) and apply their
// change to the committed body, so no reminder, outbox message or token is
// lost and the sent log stops duplicate reminders across replicas.
//
// The ICS feed presents a token before any tenant is known: the token
// hashes are indexed in records.alert_token (RLS) and resolved by the
// SECURITY DEFINER function records.alert_token_tenant, like lookup_session.
//
// A tenant's row is imported once from the earlier global row
// (records.global_doc kind 'alerts') or else from DataDir/alerts.json,
// keeping only that tenant's entries; both are left in place for one release.

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const docAlerts = "alerts"

func newAlertsState() alertsState {
	st := alertsState{Version: 1}
	initAlertsMaps(&st)
	return st
}

func initAlertsMaps(st *alertsState) {
	hInitMap(&st.Settings)
	hInitMap(&st.Prefs)
	hInitMap(&st.Sent)
	hInitMap(&st.Outbox)
	hInitMap(&st.Tokens)
	hInitMap(&st.Templates)
}

// alertsForTenant keeps only orgID's entries of a platform-wide state.
func alertsForTenant(all alertsState, orgID string) alertsState {
	out := newAlertsState()
	if all.Version > 0 {
		out.Version = all.Version
	}
	if v, ok := all.Settings[orgID]; ok {
		out.Settings[orgID] = v
	}
	for k, v := range all.Prefs {
		if v.OrgID == orgID || strings.HasPrefix(k, orgID+"|") {
			out.Prefs[k] = v
		}
	}
	for k, v := range all.Sent {
		if v.OrgID == orgID {
			out.Sent[k] = v
		}
	}
	for k, v := range all.Outbox {
		if v.OrgID == orgID {
			out.Outbox[k] = v
		}
	}
	for k, v := range all.Tokens {
		if v.OrgID == orgID {
			out.Tokens[k] = v
		}
	}
	for _, r := range all.Runs {
		if r.OrgID == orgID {
			out.Runs = append(out.Runs, r)
		}
	}
	for k, v := range all.Templates {
		if strings.HasPrefix(k, orgID+"|") {
			out.Templates[k] = v
		}
	}
	return out
}

// alertsPg is the Server-wide Postgres alerts store; alertsTenant is its
// per-tenant view handed to the handlers.
type alertsPg struct {
	pool *pgxpool.Pool
	dir  string

	mu    sync.Mutex
	cache map[string]alertsCached // tenant -> last body read, by row version
}

type alertsCached struct {
	ver string
	st  alertsState
}

type alertsTenant struct {
	p   *alertsPg
	org string
}

func newAlertsPg(pool *pgxpool.Pool, dir string) *alertsPg {
	return &alertsPg{pool: pool, dir: dir, cache: map[string]alertsCached{}}
}

func (p *alertsPg) forTenant(orgID string) alertsRepo { return &alertsTenant{p: p, org: orgID} }

// importTenant creates the tenant's row from the legacy global state when
// it does not exist yet. Idempotent: keyed by (tenant, kind, key).
func (p *alertsPg) importTenant(ctx context.Context, tx pgx.Tx, orgID string) error {
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM records.tenant_doc WHERE tenant_id = $1 AND kind = $2 AND key = ''`, orgID, docAlerts).Scan(&n); err != nil || n > 0 {
		return err
	}
	var legacy []byte
	err := tx.QueryRow(ctx, `SELECT body FROM records.global_doc WHERE kind = 'alerts'`).Scan(&legacy)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return err
	}
	if len(legacy) == 0 {
		legacy, _ = os.ReadFile(filepath.Join(p.dir, "alerts.json"))
	}
	var all alertsState
	if len(legacy) > 0 && json.Unmarshal(legacy, &all) != nil {
		all = alertsState{}
	}
	st := alertsForTenant(all, orgID)
	b, err := json.Marshal(&st)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO records.tenant_doc (tenant_id, kind, key, body) VALUES ($1, $2, '', $3::jsonb) ON CONFLICT DO NOTHING`, orgID, docAlerts, b); err != nil {
		return err
	}
	return syncAlertTokens(ctx, tx, orgID, &st)
}

func syncAlertTokens(ctx context.Context, tx pgx.Tx, orgID string, st *alertsState) error {
	hashes := make([]string, 0, len(st.Tokens))
	for h := range st.Tokens {
		hashes = append(hashes, h)
	}
	if _, err := tx.Exec(ctx, `DELETE FROM records.alert_token WHERE tenant_id = $1 AND NOT (hash = ANY ($2))`, orgID, hashes); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO records.alert_token (hash, tenant_id) SELECT h, $1 FROM unnest($2::text[]) AS h ON CONFLICT (hash) DO NOTHING`, orgID, hashes)
	return err
}

func decodeAlerts(body []byte) (alertsState, error) {
	var st alertsState
	if err := json.Unmarshal(body, &st); err != nil {
		return st, err
	}
	initAlertsMaps(&st)
	return st, nil
}

// tokenTenant resolves an ICS token hash to its tenant ("" when unknown).
func (p *alertsPg) tokenTenant(hash string) string {
	var org string
	if err := p.pool.QueryRow(context.Background(), `SELECT COALESCE(records.alert_token_tenant($1), '')`, hash).Scan(&org); err != nil {
		return ""
	}
	return org
}

func (a *alertsTenant) read(fn func(st *alertsState)) {
	st := newAlertsState()
	if a.org != "" {
		if got, err := a.load(); err == nil {
			st = got
		}
	}
	fn(&st)
}

// load returns the tenant's state, decoding the body only when the row
// changed since the last read (xmin moves on every update).
func (a *alertsTenant) load() (alertsState, error) {
	ctx := context.Background()
	var st alertsState
	err := tenantDocTx(ctx, a.p.pool, a.org, func(tx pgx.Tx) error {
		if err := a.p.importTenant(ctx, tx, a.org); err != nil {
			return err
		}
		var ver string
		if err := tx.QueryRow(ctx, `SELECT xmin::text FROM records.tenant_doc WHERE tenant_id = $1 AND kind = $2 AND key = ''`, a.org, docAlerts).Scan(&ver); err != nil {
			return err
		}
		a.p.mu.Lock()
		c, ok := a.p.cache[a.org]
		a.p.mu.Unlock()
		if ok && c.ver == ver {
			st = c.st // read-only use by fn; mutate always decodes its own copy
			return nil
		}
		var body []byte
		if err := tx.QueryRow(ctx, `SELECT body, xmin::text FROM records.tenant_doc WHERE tenant_id = $1 AND kind = $2 AND key = ''`, a.org, docAlerts).Scan(&body, &ver); err != nil {
			return err
		}
		got, err := decodeAlerts(body)
		if err != nil {
			return err
		}
		st = got
		a.p.mu.Lock()
		a.p.cache[a.org] = alertsCached{ver: ver, st: got}
		a.p.mu.Unlock()
		return nil
	})
	return st, err
}

func (a *alertsTenant) mutate(fn func(st *alertsState) error) error {
	if a.org == "" {
		return errors.New("alerts store: no tenant")
	}
	ctx := context.Background()
	return tenantDocTx(ctx, a.p.pool, a.org, func(tx pgx.Tx) error {
		if err := a.p.importTenant(ctx, tx, a.org); err != nil {
			return err
		}
		var body []byte
		if err := tx.QueryRow(ctx, `SELECT body FROM records.tenant_doc WHERE tenant_id = $1 AND kind = $2 AND key = '' FOR UPDATE`, a.org, docAlerts).Scan(&body); err != nil {
			return err
		}
		st, err := decodeAlerts(body)
		if err != nil {
			return err
		}
		if err := fn(&st); err != nil {
			return err
		}
		b, err := json.Marshal(&st)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE records.tenant_doc SET body = $3::jsonb, updated_at = now() WHERE tenant_id = $1 AND kind = $2 AND key = ''`, a.org, docAlerts, b); err != nil {
			return err
		}
		return syncAlertTokens(ctx, tx, a.org, &st)
	})
}
