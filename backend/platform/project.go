package platform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"

	"github.com/jackc/pgx/v5"

	"interim-registers/workforce"
)

var (
	periodShape = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}$`)
	shaShape    = regexp.MustCompile(`^[a-f0-9]{64}$`)
)

// projected is what one saved document means as rows. Issued registers are
// included. Drafts without a file hash are not.
type projected struct {
	Tenants   int
	Locations int
	Datasets  int
	Sessions  int
	Outputs   []projectedOutput
}

type projectedOutput struct {
	Tenant   string
	ID       string
	RunID    string
	Location string
	Period   string
	Format   string
	Dataset  string
	SHA      string
}

func projectState(st *fileState) projected {
	var p projected
	if st == nil {
		return p
	}
	orgs := map[string]workforce.Org{}
	for _, o := range st.Orgs {
		if o.ID == "" {
			continue
		}
		orgs[o.ID] = o
		p.Tenants++
	}
	locs := map[string]map[string]bool{}
	for _, l := range st.Locations {
		if _, ok := orgs[l.OrgID]; !ok || l.ID == "" {
			continue
		}
		if locs[l.OrgID] == nil {
			locs[l.OrgID] = map[string]bool{}
		}
		locs[l.OrgID][l.ID] = true
		p.Locations++
	}
	knownDS := map[string]map[string]bool{}
	for _, d := range st.Datasets {
		if _, ok := orgs[d.OrgID]; !ok || d.ID == "" {
			continue
		}
		if knownDS[d.OrgID] == nil {
			knownDS[d.OrgID] = map[string]bool{}
		}
		knownDS[d.OrgID][d.ID] = true
		p.Datasets++
	}
	for _, s := range st.Sessions {
		if _, ok := orgs[s.OrgID]; ok && s.Hash != "" && s.UserID != "" {
			p.Sessions++
		}
	}
	for _, b := range st.Bundles {
		if _, ok := orgs[b.OrgID]; !ok {
			continue
		}
		ds := ""
		if knownDS[b.OrgID][b.Request.DatasetID] {
			ds = b.Request.DatasetID
		}
		for _, it := range b.Items {
			if !shaShape.MatchString(it.PDFSHA256) || !periodShape.MatchString(it.Period) {
				continue
			}
			if !locs[b.OrgID][it.LocationID] || it.FormatID == "" || ds == "" {
				continue
			}
			sum := sha256.Sum256([]byte(b.OrgID + "|" + b.ID + "|" + it.FormatID + "|" + it.LocationID + "|" + it.Period + "|" + it.PDFSHA256))
			p.Outputs = append(p.Outputs, projectedOutput{
				Tenant: b.OrgID, ID: "out_" + hex.EncodeToString(sum[:8]),
				RunID: b.ID, Location: it.LocationID, Period: it.Period,
				Format: it.FormatID, Dataset: ds, SHA: it.PDFSHA256,
			})
		}
	}
	return p
}

func (d *pgDocs) project(ctx context.Context, st *fileState, rev int64) error {
	p := projectState(st)
	if p.Tenants == 0 {
		return nil
	}
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// Under the document row lock, and only when st is still the committed
	// revision: a replica starting while another commits must not write its
	// older rows over the newer ones (users live in the rows, docsplit_users.go).
	var cur int64
	switch err := tx.QueryRow(ctx, `SELECT revision FROM records.platform_document WHERE id = 'state' FOR UPDATE`).Scan(&cur); {
	case err == nil && cur != rev:
		return nil // the newer commit wrote its own projection
	case err != nil && !errors.Is(err, pgx.ErrNoRows):
		return err
	}
	if err := writeProjection(withDocRev(ctx, rev), tx, st, p); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	d.sigs = tenantSigs(st, p) // a full projection: the first save need not repeat it
	return nil
}

func writeProjection(ctx context.Context, tx pgx.Tx, st *fileState, p projected) error {
	skip := projSkipOf(ctx) // sections already current (projection_sig.go)
	for _, o := range st.Orgs {
		if o.ID == "" || skip.Core[o.ID] {
			continue
		}
		kind := o.Kind
		switch kind {
		case "company", "consultant", "contractor", "managed_service", "platform":
		default:
			kind = "company"
		}
		name := o.Name
		if name == "" {
			name = o.ID
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('records.tenant', $1, true)`, o.ID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO records.tenant (id, name, kind) VALUES ($1, $2, $3) ON CONFLICT (id) DO UPDATE SET name = EXCLUDED.name`, o.ID, name, kind); err != nil {
			return err
		}
	}
	for _, l := range st.Locations {
		if l.OrgID == "" || l.ID == "" || skip.Core[l.OrgID] {
			continue
		}
		state, city, name := l.State, l.City, l.Name
		if state == "" {
			state = "NA"
		}
		if city == "" {
			city = "NA"
		}
		if name == "" {
			name = l.ID
		}
		if _, err := tx.Exec(ctx, "SELECT set_config('records.tenant', $1, true)", l.OrgID); err != nil {
			return err
		}
		// entity_key: the location's client; names are unique per client
		// (location_tenant_entity_name_key).
		if _, err := tx.Exec(ctx, `INSERT INTO records.location (tenant_id, id, name, state, city, entity_key) VALUES ($1, $2, $3, $4, $5, $6)
			ON CONFLICT (tenant_id, id) DO UPDATE SET name = EXCLUDED.name, state = EXCLUDED.state, city = EXCLUDED.city, entity_key = EXCLUDED.entity_key`,
			l.OrgID, l.ID, name, state, city, l.EntityID); err != nil {
			return err
		}
	}
	for _, ds := range st.Datasets {
		if ds.OrgID == "" || ds.ID == "" || skip.Core[ds.OrgID] {
			continue
		}
		origin := ds.Origin
		switch origin {
		case "sample", "upload", "api":
		default:
			origin = "upload"
		}
		var hash any
		if shaShape.MatchString(ds.SourceHash) {
			hash = ds.SourceHash
		}
		if _, err := tx.Exec(ctx, "SELECT set_config('records.tenant', $1, true)", ds.OrgID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO records.dataset (tenant_id, id, origin, source_sha256) VALUES ($1, $2, $3, $4)
			ON CONFLICT (tenant_id, id) DO UPDATE SET origin = EXCLUDED.origin, source_sha256 = EXCLUDED.source_sha256`, ds.OrgID, ds.ID, origin, hash); err != nil {
			return err
		}
	}
	if err := writeScreenRows(ctx, tx, st); err != nil {
		return err
	}
	return writeOutputs(ctx, tx, p.Outputs, skip.Outs)
}
