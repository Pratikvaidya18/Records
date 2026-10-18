package establishmentscope

import "sort"

func (r *Registry) validateRequest(q Request) error {
	if r == nil || !r.initialized || q.Scope != r.snapshot.Scope || !validRef(q.Source) || !validInterval(q.Period) || len(q.Rows) == 0 || len(q.Rows) > MaxRows || len(q.AllowedEstablishments) == 0 || len(q.AllowedEstablishments) > MaxVersions {
		return ErrRequest
	}
	if q.ExpectedSnapshot != r.snapshot.Ref {
		return ErrStale
	}
	allowed := map[string]bool{}
	for _, id := range q.AllowedEstablishments {
		if !validID(id) || allowed[id] {
			return ErrRequest
		}
		allowed[id] = true
	}
	seen := map[RowRef]bool{}
	for _, row := range q.Rows {
		if !validID(row.Ref.TableID) || row.Ref.Row < 1 || seen[row.Ref] || !validID(row.SourceSystem) || !validKind(row.Kind) || !validText(row.Alias, 512, true) || !validInterval(row.Interval) || !covers(q.Period, row.Interval) || !validID(row.Grain) || !validText(row.SubjectKey, 256, false) || len(row.SemanticFields) == 0 || len(row.SemanticFields) > MaxFieldsPerRow {
			return ErrRequest
		}
		seen[row.Ref] = true
		fields := map[string]bool{}
		for _, id := range row.SemanticFields {
			if !validID(id) || fields[id] {
				return ErrRequest
			}
			fields[id] = true
		}
	}
	return nil
}
func reviewed(m Metadata) bool { return m.State == Reviewed }
func (r *Registry) segment(v Interval, aliases []AliasVersion, allowed map[string]bool) Segment {
	out := Segment{Interval: v, State: Missing}
	matches := []AliasVersion{}
	pending := false
	for _, a := range aliases {
		if covers(a.Meta.Valid, v) {
			if reviewed(a.Meta) {
				matches = append(matches, a)
			} else {
				pending = true
			}
		}
	}
	if len(matches) == 0 {
		if pending {
			out.State = Unverified
		}
		return out
	}
	if len(matches) > 1 {
		out.State = Ambiguous
		return out
	}
	a := matches[0]
	e := r.establishments[a.Establishment]
	entity := r.entities[e.Entity]
	geo := r.geographies[e.Geography]
	out.Alias = a.Meta.Ref
	if !reviewed(e.Meta) || !reviewed(entity.Meta) || !reviewed(geo.Meta) {
		out.State = Unverified
		return out
	}
	if !allowed[e.Meta.Ref.ID] {
		out.State = OutsideScope
		return out
	}
	out.State = Resolved
	out.Canonical = &Canonical{Entity: e.Entity, Establishment: e.Meta.Ref, Geography: e.Geography}
	return out
}
func severity(s State) int {
	switch s {
	case Bounded:
		return 8
	case OutsideScope:
		return 7
	case Ambiguous:
		return 6
	case Unverified:
		return 5
	case Missing:
		return 4
	case IntervalChange:
		return 3
	case Collision:
		return 2
	case Resolved:
		return 1
	}
	return 9
}
func (r *Registry) resolveRow(row Row, allowed map[string]bool) RowResolution {
	out := RowResolution{Ref: row.Ref, State: Resolved, Segments: []Segment{}}
	candidates := []AliasVersion{}
	boundaries := map[string]bool{row.Interval.Start: true, row.Interval.End: true}
	for _, a := range r.aliases[aliasKey{row.SourceSystem, row.Kind, row.Alias}] {
		if !overlap(a.Meta.Valid, row.Interval) {
			continue
		}
		candidates = append(candidates, a)
		if len(candidates) > MaxMatchesPerRow {
			out.State = Bounded
			return out
		}
		if a.Meta.Valid.Start > row.Interval.Start {
			boundaries[a.Meta.Valid.Start] = true
		}
		if a.Meta.Valid.End < row.Interval.End {
			boundaries[a.Meta.Valid.End] = true
		}
	}
	dates := make([]string, 0, len(boundaries))
	for date := range boundaries {
		dates = append(dates, date)
	}
	sort.Strings(dates)
	var first *Canonical
	changed := false
	for i := 0; i < len(dates)-1; i++ {
		segment := r.segment(Interval{dates[i], dates[i+1]}, candidates, allowed)
		out.Segments = append(out.Segments, segment)
		if severity(segment.State) > severity(out.State) {
			out.State = segment.State
		}
		if segment.Canonical != nil {
			if first == nil {
				copy := *segment.Canonical
				first = &copy
			} else if *first != *segment.Canonical {
				changed = true
			}
		}
	}
	if out.State == Resolved {
		if changed {
			out.State = IntervalChange
		} else {
			out.Canonical = first
		}
	}
	return out
}

// Resolve accounts for every input row exactly once. It does not alter source
// values, collapse duplicates, infer dates, prorate totals or issue access grants.
func (r *Registry) Resolve(q Request) (Result, error) {
	if e := r.validateRequest(q); e != nil {
		return Result{}, e
	}
	out := Result{Schema: SchemaVersion, TestOnly: true, Scope: q.Scope, Snapshot: r.snapshot.Ref, Source: q.Source, Rows: make([]RowResolution, 0, len(q.Rows))}
	allowed := map[string]bool{}
	for _, id := range q.AllowedEstablishments {
		allowed[id] = true
	}
	rows := append([]Row(nil), q.Rows...)
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].Ref.TableID != rows[j].Ref.TableID {
			return rows[i].Ref.TableID < rows[j].Ref.TableID
		}
		return rows[i].Ref.Row < rows[j].Ref.Row
	})
	segments := 0
	for _, row := range rows {
		resolved := r.resolveRow(row, allowed)
		if segments+len(resolved.Segments) > MaxSegmentsTotal {
			resolved.State = Bounded
			resolved.Canonical = nil
			resolved.Segments = []Segment{}
		}
		segments += len(resolved.Segments)
		out.Rows = append(out.Rows, resolved)
	}
	markCollisions(rows, out.Rows)
	out.Counts.Total = len(out.Rows)
	for _, row := range out.Rows {
		switch row.State {
		case Resolved:
			out.Counts.Resolved++
		case Missing:
			out.Counts.Missing++
		case Ambiguous:
			out.Counts.Ambiguous++
		case Unverified:
			out.Counts.Unverified++
		case OutsideScope:
			out.Counts.OutsideScope++
		case IntervalChange:
			out.Counts.IntervalChange++
		case Collision:
			out.Counts.Collision++
		case Bounded:
			out.Counts.Bounded++
		}
	}
	out.Complete = out.Counts.Total == out.Counts.Resolved
	pinRequest := q
	pinRequest.Rows = rows
	pinRequest.AllowedEstablishments = append([]string(nil), q.AllowedEstablishments...)
	sort.Strings(pinRequest.AllowedEstablishments)
	for i := range pinRequest.Rows {
		pinRequest.Rows[i].SemanticFields = append([]string(nil), rows[i].SemanticFields...)
		sort.Strings(pinRequest.Rows[i].SemanticFields)
	}
	out.Digest = digest(struct {
		Request Request
		Result  Result
	}{pinRequest, out})
	return out, nil
}
func markCollisions(rows []Row, resolutions []RowResolution) {
	type key struct{ entity, establishment, subject, field string }
	groups := map[key][]int{}
	for i, row := range rows {
		resolved := resolutions[i]
		if resolved.State != Resolved || resolved.Canonical == nil {
			continue
		}
		for _, field := range row.SemanticFields {
			k := key{resolved.Canonical.Entity.ID, resolved.Canonical.Establishment.ID, row.SubjectKey, field}
			groups[k] = append(groups[k], i)
		}
	}
	collisions := map[int]bool{}
	for _, indices := range groups {
		sort.Slice(indices, func(a, b int) bool {
			i, j := indices[a], indices[b]
			if rows[i].Interval.Start != rows[j].Interval.Start {
				return rows[i].Interval.Start < rows[j].Interval.Start
			}
			return i < j
		})
		maxEnd := ""
		maxIndex := -1
		for _, i := range indices {
			if maxIndex >= 0 && rows[i].Interval.Start < maxEnd {
				collisions[i] = true
				collisions[maxIndex] = true
			}
			if rows[i].Interval.End > maxEnd {
				maxEnd = rows[i].Interval.End
				maxIndex = i
			}
		}
	}
	for i := range collisions {
		resolutions[i].State = Collision
		resolutions[i].Canonical = nil
	}
}

// ResolveV1 is a data-only compatibility projection. It never implements an
// authenticated CollectionScopeResolver or bypasses that handler's privacy lease.
// It recomputes rather than trusting a caller-constructed Result.
func (r *Registry) ResolveV1(q Request) ([]V1Row, Result, error) {
	result, e := r.Resolve(q)
	if e != nil {
		return nil, result, e
	}
	if !result.Complete {
		return nil, result, ErrIncompatible
	}
	source := map[RowRef]Row{}
	for _, row := range q.Rows {
		source[row.Ref] = row
	}
	type target struct{ entity, site string }
	byLabel := map[string]target{}
	byTarget := map[target]string{}
	represented := map[string]bool{}
	out := make([]V1Row, 0, len(result.Rows))
	for _, row := range result.Rows {
		canonical := row.Canonical
		label := source[row.Ref].Alias
		if canonical == nil || source[row.Ref].Kind != EstablishmentLabel {
			return nil, result, ErrIncompatible
		}
		t := target{canonical.Entity.ID, canonical.Establishment.ID}
		if previous, ok := byLabel[label]; ok && previous != t {
			return nil, result, ErrIncompatible
		}
		if previous, ok := byTarget[t]; ok && previous != label {
			return nil, result, ErrIncompatible
		}
		byLabel[label] = t
		byTarget[t] = label
		represented[t.site] = true
		out = append(out, V1Row{row.Ref.TableID, row.Ref.Row, t.entity, t.site})
	}
	if len(represented) != len(q.AllowedEstablishments) {
		return nil, result, ErrIncompatible
	}
	return out, result, nil
}
