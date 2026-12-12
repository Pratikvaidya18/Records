// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

import (
	"encoding/json"
	"fmt"
	"time"
)

// Layered parameter registry (governance, workstream D). Published rule
// versions are an ordered overlay on the embedded params.v1.json: each
// overlay version supersedes, for its own effective interval, whatever was
// in force for the same key, jurisdiction and category (embedded or an
// earlier overlay). Earlier versions are trimmed or split around it, never
// edited in place: the embedded registry is not mutated, and dropping the
// overlay restores it exactly.

// ValidateParam applies the checks LoadRegistry makes to one parameter
// (provenance, dates and their order, decimal value, slabs, rounding).
func ValidateParam(p Param) error {
	b, err := json.Marshal(Registry{Version: "check", Params: []Param{p}})
	if err != nil {
		return err
	}
	_, err = LoadRegistry(b)
	return err
}

func shiftDate(d string, days int) string {
	t, err := time.Parse("2006-01-02", d)
	if err != nil {
		return d
	}
	return t.AddDate(0, 0, days).Format("2006-01-02")
}

func lowerBound(d string) string {
	if d == "" {
		return "0000-01-01"
	}
	return d
}

func upperBound(d string) string {
	if d == "" {
		return "9999-12-31"
	}
	return d
}

// Overlay returns a new registry: base with overlay applied in order. The
// result is validated like the embedded file (no overlapping intervals).
func Overlay(base *Registry, overlay []Param) (*Registry, error) {
	list := append([]Param(nil), base.Params...)
	for i, o := range overlay {
		if err := ValidateParam(o); err != nil {
			return nil, fmt.Errorf("overlay[%d]: %w", i, err)
		}
		from, to := lowerBound(o.EffectiveFrom), upperBound(o.EffectiveTo)
		next := make([]Param, 0, len(list)+2)
		for _, p := range list {
			same := p.Key == o.Key && p.Jurisdiction == o.Jurisdiction && p.Category == o.Category
			if !same || upperBound(p.EffectiveTo) < from || lowerBound(p.EffectiveFrom) > to {
				next = append(next, p)
				continue
			}
			if lowerBound(p.EffectiveFrom) < from {
				left := p
				left.EffectiveTo = shiftDate(o.EffectiveFrom, -1)
				next = append(next, left)
			}
			if o.EffectiveTo != "" && upperBound(p.EffectiveTo) > to {
				right := p
				right.EffectiveFrom = shiftDate(o.EffectiveTo, 1)
				next = append(next, right)
			}
		}
		list = append(next, o)
	}
	b, err := json.Marshal(Registry{Version: base.Version + "+overlay", Note: base.Note, Params: list})
	if err != nil {
		return nil, err
	}
	return LoadRegistry(b)
}

// WithOverlay returns a new engine over base layered with overlay. The
// receiver is unchanged.
func (e *Engine) WithOverlay(overlay []Param) (*Engine, error) {
	reg, err := Overlay(e.reg, overlay)
	if err != nil {
		return nil, err
	}
	return NewWithRegistry(reg)
}

// Versions returns every version of a parameter, oldest first.
func (r *Registry) Versions(key, jurisdiction, category string) []Param {
	return r.Within(key, jurisdiction, category, "0000-01-01", "9999-12-31")
}
