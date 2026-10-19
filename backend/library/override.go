// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package library

import (
	"errors"
	"fmt"
	"sort"

	"interim-registers/workforce"
)

// Override replaces entries with the same id and adds the others. It is
// for governed publications from the register builder, which may supersede
// a catalogue entry (for example a format extracted without bound columns)
// under its own id so that bundles and presets keep working. It fails,
// leaving the catalogue unchanged, if any entry is invalid or listed twice.
// Call it on a Clone: the embedded catalogues must never change.
func (c *Catalogue) Override(entries []workforce.FormatEntry) error {
	seen := map[string]bool{}
	var errs []error
	for _, e := range entries {
		if seen[e.ID] {
			errs = append(errs, fmt.Errorf("duplicate id %q", e.ID))
		}
		seen[e.ID] = true
		if err := ValidateEntry(e); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("library: override: %w", errors.Join(errs...))
	}
	all := make([]workforce.FormatEntry, 0, len(c.entries)+len(entries))
	for _, e := range c.entries {
		if !seen[e.ID] {
			all = append(all, e)
		}
	}
	all = append(all, entries...)
	sort.SliceStable(all, func(i, j int) bool { return less(all[i], all[j]) })
	byID := make(map[string]int, len(all))
	for i, e := range all {
		byID[e.ID] = i
	}
	c.entries, c.byID = all, byID
	return nil
}
