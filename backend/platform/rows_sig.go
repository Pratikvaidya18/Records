// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
)

// Login latency fix (Phase 2 step 1). Every document save used to delete and
// re-insert every tenant's employee and month_fact rows one at a time, so a
// sign-in (three saves) took seconds on a staging-sized document. A tenant's
// rows are a pure function of its locations and datasets (writeScreenRows),
// so SaveState fingerprints those per tenant and leaves a tenant's rows alone
// when the fingerprint equals the one of the last committed save of this
// process. The first save after start rewrites everything once; a failed
// transaction keeps the old fingerprints, so the next save retries.

type rowsSkipKey struct{}

func withRowsSkip(ctx context.Context, skip map[string]bool) context.Context {
	return context.WithValue(ctx, rowsSkipKey{}, skip)
}

func rowsSkip(ctx context.Context) map[string]bool {
	m, _ := ctx.Value(rowsSkipKey{}).(map[string]bool)
	return m
}

// tenantRowSigs fingerprints, per tenant, everything writeScreenRows reads to
// write that tenant's employee and month_fact rows: its locations and its
// datasets (employees, months, ids), in a stable order.
func tenantRowSigs(st *fileState) map[string]string {
	out := map[string]string{}
	if st == nil {
		return out
	}
	hs := map[string]*sigBuilder{}
	get := func(org string) *sigBuilder {
		b := hs[org]
		if b == nil {
			b = &sigBuilder{}
			hs[org] = b
		}
		return b
	}
	locKeys := make([]string, 0, len(st.Locations))
	for k := range st.Locations {
		locKeys = append(locKeys, k)
	}
	sort.Strings(locKeys)
	for _, k := range locKeys {
		l := st.Locations[k]
		get(l.OrgID).add("L", l)
	}
	dsKeys := make([]string, 0, len(st.Datasets))
	for k := range st.Datasets {
		dsKeys = append(dsKeys, k)
	}
	sort.Strings(dsKeys)
	for _, k := range dsKeys {
		d := st.Datasets[k]
		get(d.OrgID).add("D", d)
	}
	for _, o := range st.Orgs {
		if o.ID == "" {
			continue
		}
		b := get(o.ID)
		out[o.ID] = b.sum()
	}
	return out
}

type sigBuilder struct {
	parts [][]byte
	bad   bool
}

func (b *sigBuilder) add(tag string, v any) {
	j, err := json.Marshal(v)
	if err != nil {
		b.bad = true
		return
	}
	b.parts = append(b.parts, []byte(tag), j)
}

func (b *sigBuilder) sum() string {
	if b.bad {
		return "" // never equal to a stored fingerprint: always rewrite
	}
	h := sha256.New()
	for _, p := range b.parts {
		var n [8]byte
		l := len(p)
		for i := 0; i < 8; i++ {
			n[i] = byte(l >> (8 * i))
		}
		h.Write(n[:])
		h.Write(p)
	}
	return hex.EncodeToString(h.Sum(nil))
}
