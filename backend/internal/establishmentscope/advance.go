package establishmentscope

import (
	"sort"
	"time"
)

type versionKey struct {
	ID       string
	Revision int64
}
type versionEntry struct {
	Ref        Ref
	Kind       string
	Valid      Interval
	State      ReviewState
	Supersedes Ref
}

func snapshotVersions(s Snapshot) map[versionKey]versionEntry {
	out := map[versionKey]versionEntry{}
	put := func(m Metadata, kind string) {
		value := versionEntry{Ref: m.Ref, Kind: kind, Valid: m.Valid, State: m.State}
		if m.Supersedes != nil {
			value.Supersedes = *m.Supersedes
		}
		out[versionKey{m.Ref.ID, m.Ref.Revision}] = value
	}
	for _, v := range s.Entities {
		put(v.Meta, "entity")
	}
	for _, v := range s.Geographies {
		put(v.Meta, "geography")
	}
	for _, v := range s.Establishments {
		put(v.Meta, "establishment")
	}
	for _, v := range s.Aliases {
		put(v.Meta, "alias")
	}
	return out
}

// Advance creates another detached registry and retains content pins for every
// locally observed immutable version, including records absent from the selected
// next view. This is in-memory history checking, not durable admission or proof
// of a complete historical repository. The original registry is never changed.
func (r *Registry) Advance(next Snapshot) (*Registry, error) {
	if r == nil || !r.initialized || next.Scope != r.snapshot.Scope || next.Ref.ID != r.snapshot.Ref.ID || next.Ref.Revision <= r.snapshot.Ref.Revision {
		return nil, ErrStale
	}
	oldAt, e1 := time.Parse(time.RFC3339Nano, r.snapshot.AsOf)
	newAt, e2 := time.Parse(time.RFC3339Nano, next.AsOf)
	if e1 != nil || e2 != nil || newAt.Before(oldAt) {
		return nil, ErrStale
	}
	candidate, e := New(next)
	if e != nil {
		return nil, e
	}
	kinds := map[string]string{}
	highest := map[string]int64{}
	combined := make(map[versionKey]versionEntry, len(r.history)+len(candidate.history))
	for key, value := range r.history {
		combined[key] = value
		kinds[key.ID] = value.Kind
		if key.Revision > highest[key.ID] {
			highest[key.ID] = key.Revision
		}
	}
	for key, value := range candidate.history {
		if old, ok := r.history[key]; ok {
			if old != value {
				return nil, ErrSnapshot
			}
			continue
		}
		if (kinds[key.ID] != "" && kinds[key.ID] != value.Kind) || key.Revision <= highest[key.ID] {
			return nil, ErrSnapshot
		}
		combined[key] = value
	}
	if len(combined) > MaxHistoryVersions {
		return nil, ErrSnapshot
	}
	byID := map[string][]versionEntry{}
	for _, v := range combined {
		byID[v.Ref.ID] = append(byID[v.Ref.ID], v)
	}
	for _, versions := range byID {
		sort.Slice(versions, func(i, j int) bool { return versions[i].Ref.Revision < versions[j].Ref.Revision })
		for i, v := range versions {
			if _, known := r.history[versionKey{v.Ref.ID, v.Ref.Revision}]; known {
				continue
			}
			// A newly observed revision of a known identity must name the exact
			// predecessor. Disjoint effective intervals remain distinct; lineage alone
			// does not imply that a previous interval was legally/factually replaced.
			if i == 0 {
				if v.Supersedes != (Ref{}) {
					return nil, ErrSnapshot
				}
			} else if v.Supersedes != versions[i-1].Ref {
				return nil, ErrSnapshot
			}
		}
		if !selectedVersionsCurrent(versions, candidate.history) {
			return nil, ErrSnapshot
		}
	}
	candidate.history = combined
	return candidate, nil
}

// Reject a selected old interval after a newer reviewed/revoked overlapping
// interval was observed, even if that newer version is omitted from the next
// view. Historical disjoint intervals remain selectable. Proposed revisions do
// not displace reviewed facts. This is local-history currentness only.
func selectedVersionsCurrent(versions []versionEntry, selected map[versionKey]versionEntry) bool {
	if len(versions) < 2 {
		return true
	}
	dates := make([]string, 0, len(versions)*2)
	for _, v := range versions {
		dates = append(dates, v.Valid.Start, v.Valid.End)
	}
	sort.Strings(dates)
	unique := dates[:0]
	for _, date := range dates {
		if len(unique) == 0 || unique[len(unique)-1] != date {
			unique = append(unique, date)
		}
	}
	indexes := make(map[string]int, len(unique))
	for i, date := range unique {
		indexes[date] = i
	}
	size := len(unique) - 1
	covered := make([]bool, size*4+4)
	occupied := make([]bool, size*4+4)
	var query func(int, int, int, int, int) bool
	query = func(node, lo, hi, start, end int) bool {
		if end <= lo || hi <= start || !occupied[node] {
			return false
		}
		if covered[node] || (start <= lo && hi <= end) {
			return true
		}
		if hi-lo == 1 {
			return false
		}
		mid := (lo + hi) / 2
		return query(node*2, lo, mid, start, end) || query(node*2+1, mid, hi, start, end)
	}
	var mark func(int, int, int, int, int)
	mark = func(node, lo, hi, start, end int) {
		if end <= lo || hi <= start || covered[node] {
			return
		}
		if start <= lo && hi <= end {
			covered[node] = true
			occupied[node] = true
			return
		}
		mid := (lo + hi) / 2
		mark(node*2, lo, mid, start, end)
		mark(node*2+1, mid, hi, start, end)
		covered[node] = covered[node*2] && covered[node*2+1]
		occupied[node] = occupied[node*2] || occupied[node*2+1]
	}
	for i := len(versions) - 1; i >= 0; i-- {
		v := versions[i]
		start, end := indexes[v.Valid.Start], indexes[v.Valid.End]
		if _, ok := selected[versionKey{v.Ref.ID, v.Ref.Revision}]; ok && query(1, 0, size, start, end) {
			return false
		}
		if v.State == Reviewed || v.State == Revoked {
			mark(1, 0, size, start, end)
		}
	}
	return true
}
