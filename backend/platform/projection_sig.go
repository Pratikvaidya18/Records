// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"sort"

	"github.com/jackc/pgx/v5"
)

// Login latency fix (Phase 2 step 2). rows_sig.go stopped re-writing every
// employee and month row on each save, but each save still re-projected the
// rest of every tenant: org, locations, datasets, users, sessions, the
// subscription and one set of six statements per issued register output.
// On the staging document (about 10,500 outputs) that was about 64,000
// round trips, 2 s a save and 6.5 s a sign-in (three saves).
//
// A tenant's rows are a pure function of its slice of the document. SaveState
// fingerprints two sections per tenant and leaves a section alone when its
// fingerprint equals that of the last committed save of this process:
//
//	core     the org, locations, datasets, users, sessions and subscription
//	outputs  the issued register outputs and the runs and formats they need
//
// A sign-in changes one tenant's users and sessions, so only that tenant's
// core is re-written and no output is touched. The outputs of a tenant that
// did change are written in four statements, not six per output. As in
// rows_sig.go the fingerprints are updated only after the commit, so a failed
// transaction retries in full, and a revision conflict clears them.

// tenantSig is what one committed save wrote for one tenant.
type tenantSig struct {
	Rows string // employee and month rows (rows_sig.go)
	Core string
	Outs string
}

type projSkipKey struct{}

// projSkip lists, per section, the tenants whose rows are already current.
type projSkip struct {
	Core map[string]bool
	Outs map[string]bool
}

func withProjSkip(ctx context.Context, s projSkip) context.Context {
	return context.WithValue(ctx, projSkipKey{}, s)
}

func projSkipOf(ctx context.Context) projSkip {
	s, _ := ctx.Value(projSkipKey{}).(projSkip)
	return s
}

// tenantSigs fingerprints every tenant of st. A section whose fingerprint is
// empty can never match a stored one, so it is always written.
func tenantSigs(st *fileState, p projected) map[string]tenantSig {
	out := map[string]tenantSig{}
	if st == nil {
		return out
	}
	rows := tenantRowSigs(st)

	core := map[string]*sigBuilder{}
	for id, o := range st.Orgs {
		if o.ID == "" {
			continue
		}
		b := &sigBuilder{}
		b.add("O", o)
		b.add("R", rows[o.ID])
		if sub, ok := st.Subscriptions[o.ID]; ok {
			b.add("S", sub)
		}
		core[o.ID] = b
		_ = id
	}
	for _, k := range sortedMapKeys(st.Users) {
		u := st.Users[k]
		if b := core[u.OrgID]; b != nil {
			b.add("U", u)
			// (e) users: the row also carries doc_rev (docsplit_users.go). A
			// fingerprint taken before the split never matches one taken
			// after, so rows without doc_rev are always rewritten once.
			b.add("V", userRowFormat)
		}
	}
	for _, k := range sortedMapKeys(st.Sessions) {
		s := st.Sessions[k]
		if b := core[s.OrgID]; b != nil {
			b.add("N", s)
		}
	}

	outs := map[string]*sigBuilder{}
	for _, o := range p.Outputs {
		b := outs[o.Tenant]
		if b == nil {
			b = &sigBuilder{}
			outs[o.Tenant] = b
		}
		b.add("P", o)
	}

	for id, b := range core {
		s := tenantSig{Rows: rows[id], Core: b.sum()}
		if rows[id] == "" {
			s.Core = ""
		}
		if ob := outs[id]; ob != nil {
			s.Outs = ob.sum()
		} else {
			s.Outs = (&sigBuilder{}).sum() // no outputs: still a fingerprint
		}
		out[id] = s
	}
	return out
}

func sortedMapKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// skipFor lists the sections of each tenant that last committed with the same
// fingerprint as now.
func skipFor(prev, now map[string]tenantSig) (rows map[string]bool, skip projSkip) {
	rows = map[string]bool{}
	skip = projSkip{Core: map[string]bool{}, Outs: map[string]bool{}}
	for id, n := range now {
		p, ok := prev[id]
		if !ok {
			continue
		}
		if n.Rows != "" && p.Rows == n.Rows {
			rows[id] = true
		}
		if n.Core != "" && p.Core == n.Core {
			skip.Core[id] = true
		}
		if n.Outs != "" && p.Outs == n.Outs {
			skip.Outs[id] = true
		}
	}
	return rows, skip
}

// writeOutputs stores issued register outputs, grouped per tenant: the formats,
// the runs and the outputs of one tenant are three or four statements instead
// of six per output. The statements are the ones writeProjection used before,
// each over an array of rows, with the same ON CONFLICT rules.
func writeOutputs(ctx context.Context, tx pgx.Tx, outs []projectedOutput, skip map[string]bool) error {
	var order []string
	by := map[string][]projectedOutput{}
	for _, o := range outs {
		if skip[o.Tenant] {
			continue
		}
		if _, ok := by[o.Tenant]; !ok {
			order = append(order, o.Tenant)
		}
		by[o.Tenant] = append(by[o.Tenant], o)
	}
	for _, tenant := range order {
		group := by[tenant]
		if err := setTenant(ctx, tx, tenant); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, "SELECT set_config('records.catalogue_write', 'true', true)"); err != nil {
			return err
		}
		var fmtIDs, fmtSHA []string
		seenFmt := map[string]bool{}
		var runIDs, runPeriod []string
		seenRun := map[string]bool{}
		n := len(group)
		oID, oRun, oLoc, oPeriod, oFmt, oSHA, oKey, oDS := make([]string, 0, n), make([]string, 0, n), make([]string, 0, n), make([]string, 0, n), make([]string, 0, n), make([]string, 0, n), make([]string, 0, n), make([]string, 0, n)
		for _, o := range group {
			if !seenFmt[o.Format] {
				seenFmt[o.Format] = true
				fmtIDs = append(fmtIDs, o.Format)
				fmtSHA = append(fmtSHA, o.SHA)
			}
			if !seenRun[o.RunID] {
				seenRun[o.RunID] = true
				runIDs = append(runIDs, o.RunID)
				runPeriod = append(runPeriod, o.Period)
			}
			oID, oRun, oLoc, oPeriod = append(oID, o.ID), append(oRun, o.RunID), append(oLoc, o.Location), append(oPeriod, o.Period)
			oFmt, oSHA, oKey, oDS = append(oFmt, o.Format), append(oSHA, o.SHA), append(oKey, "issued/"+o.ID), append(oDS, o.Dataset)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO records.format (id, act_code, state, form_code, kind, title)
			SELECT f, '-', 'IN', f, 'register', f FROM unnest($1::text[]) AS f ON CONFLICT (id) DO NOTHING`, fmtIDs); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO records.format_version (format_id, version, regime, language, body, source_sha256)
			SELECT f, 1, 'pre_code', 'en', '{}'::jsonb, s FROM unnest($1::text[], $2::text[]) AS t(f, s) ON CONFLICT DO NOTHING`, fmtIDs, fmtSHA); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO records.register_run (tenant_id, id, period_from, period_to, pack_id)
			SELECT $1, r, p, p, 'issued' FROM unnest($2::text[], $3::text[]) AS t(r, p) ON CONFLICT DO NOTHING`, tenant, runIDs, runPeriod); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO records.register_output (tenant_id, id, run_id, location_id, period, format_id, format_version, status, file_sha256, object_key, dataset_id)
			SELECT $1, t.id, t.run_id, t.loc, t.period, t.fmt, 1, 'issued', t.sha, t.key, t.ds
			FROM unnest($2::text[], $3::text[], $4::text[], $5::text[], $6::text[], $7::text[], $8::text[], $9::text[]) AS t(id, run_id, loc, period, fmt, sha, key, ds)
			ON CONFLICT DO NOTHING`, tenant, oID, oRun, oLoc, oPeriod, oFmt, oSHA, oKey, oDS); err != nil {
			return err
		}
	}
	return nil
}
