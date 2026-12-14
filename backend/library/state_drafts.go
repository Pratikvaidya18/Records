package library

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"

	"interim-registers/workforce"
)

// stateDraftsJSON lists the state Labour Code sheets used in place of the
// Central fallback while the state's rules are a draft or are final but not
// in force (owner instruction, 14 Dec 2026), and the state sheets of those
// states and Codes that are not used, with the reason. It also carries the
// formats built for this purpose from the rules' text.
//
//go:embed state_drafts.v1.json
var stateDraftsJSON []byte

// StateDraftsSchema is the expected value of state_drafts.v1.json's schema.
const StateDraftsSchema = "records-state-drafts-v1"

// StateDraftUse is one sheet of a set and how it was checked.
type StateDraftUse struct {
	ID    string `json:"id"`
	Check string `json:"check"`
}

// StateDraftSkip is a state sheet of the set that is not used.
type StateDraftSkip struct {
	ID       string `json:"id"`
	Reason   string `json:"reason"`
	Unprefer bool   `json:"unprefer,omitempty"` // also drop it from default selection (wrong columns)
}

// StateDraftSet is one state and Code.
type StateDraftSet struct {
	State   string `json:"state"`
	ActCode string `json:"act_code"`
	workforce.StateDraftRef
	Use     []StateDraftUse  `json:"use"`
	NotUsed []StateDraftSkip `json:"not_used"`
}

type stateDraftsFile struct {
	Schema  string                  `json:"schema"`
	Sets    []StateDraftSet         `json:"sets"`
	Formats []workforce.FormatEntry `json:"formats"`
}

func parseStateDrafts(data []byte) (stateDraftsFile, error) {
	var f stateDraftsFile
	if err := json.Unmarshal(data, &f); err != nil {
		return f, fmt.Errorf("library: decode state drafts: %w", err)
	}
	if f.Schema != StateDraftsSchema {
		return f, fmt.Errorf("library: state drafts schema %q, want %q", f.Schema, StateDraftsSchema)
	}
	return f, nil
}

// StateDraftSets returns the sets of state_drafts.v1.json (for reports and
// tests).
func StateDraftSets() ([]StateDraftSet, error) {
	f, err := parseStateDrafts(stateDraftsJSON)
	return f.Sets, err
}

// sameStateName compares state names across the spellings the catalogue
// uses ("Delhi", "New Delhi", "NCT of Delhi").
func sameStateName(a, b string) bool {
	n := func(s string) string {
		s = strings.ToLower(strings.TrimSpace(s))
		s = strings.TrimPrefix(s, "nct of ")
		return strings.TrimPrefix(s, "new ")
	}
	return n(a) == n(b)
}

// applyStateDrafts merges the formats of the state drafts file and marks the
// listed sheets. Every id must exist and belong to the set's state and Code.
func (c *Catalogue) applyStateDrafts(data []byte) error {
	f, err := parseStateDrafts(data)
	if err != nil {
		return err
	}
	if len(f.Formats) > 0 {
		if err := c.Merge(f.Formats); err != nil {
			return fmt.Errorf("state drafts: %w", err)
		}
	}
	at := func(set StateDraftSet, id string) (*workforce.FormatEntry, error) {
		i, ok := c.byID[id]
		if !ok {
			return nil, fmt.Errorf("state drafts: %s %s: no format %q", set.State, set.ActCode, id)
		}
		e := &c.entries[i]
		if e.ActCode != set.ActCode || !sameStateName(e.State, set.State) || e.Regime != "labour_code" {
			return nil, fmt.Errorf("state drafts: %q is %s %s %s, not %s %s labour_code", id, e.State, e.ActCode, e.Regime, set.State, set.ActCode)
		}
		return e, nil
	}
	var errs []string
	for _, set := range f.Sets {
		if set.Status != "draft" && set.Status != "final_pending" {
			errs = append(errs, fmt.Sprintf("%s %s: status %q", set.State, set.ActCode, set.Status))
		}
		if len(set.Use) > 0 && (set.Published == "" || set.Notification == "" || set.SourceURL == "") {
			errs = append(errs, fmt.Sprintf("%s %s: a set in use needs published, notification and source_url", set.State, set.ActCode))
		}
		for _, u := range set.Use {
			e, err := at(set, u.ID)
			if err != nil {
				errs = append(errs, err.Error())
				continue
			}
			ref := set.StateDraftRef
			ref.Check = u.Check
			e.StateDraft = &ref
		}
		for _, s := range set.NotUsed {
			e, err := at(set, s.ID)
			if err != nil {
				errs = append(errs, err.Error())
				continue
			}
			if e.StateDraft != nil {
				errs = append(errs, fmt.Sprintf("state drafts: %q is both used and not used", s.ID))
			}
			e.StateDraftSkip = s.Reason
			if s.Unprefer {
				no := false
				e.Preferred = &no
			}
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("library: %s", strings.Join(errs, "; "))
	}
	return nil
}
