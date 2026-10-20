// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Penalty reference library (phase 2 workstream N). Reference material only:
// each entry names the provision, the old-law Act and its Labour Code
// equivalent where one exists, a penalty summary and the public sources it
// came from. Provenance is records_research_unverified and every view says
// "verify with your adviser". Records never computes a client's liability;
// overdue items show "possible exposure: <provision summary>".

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
)

//go:embed alerts_penalties.v1.json
var penaltyLibraryJSON []byte

// PenaltySource is one public source of an entry.
type PenaltySource struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// PenaltyEntry is one provision of the reference library.
type PenaltyEntry struct {
	ID              string          `json:"id"`
	Family          string          `json:"family"`
	Obligation      string          `json:"obligation"`
	ActOld          string          `json:"act_old"`
	ProvisionOld    string          `json:"provision_old"`
	ActCode         string          `json:"act_code"`
	ProvisionCode   string          `json:"provision_code"`
	PenaltySummary  string          `json:"penalty_summary"`
	PenaltyDetail   string          `json:"penalty_detail"`
	Unsourced       bool            `json:"unsourced,omitempty"`
	UnsourcedReason string          `json:"unsourced_reason,omitempty"`
	Sources         []PenaltySource `json:"sources"`
	Provenance      string          `json:"provenance"`
	Verify          string          `json:"verify"`
}

type penaltyLibrary struct {
	Version      int               `json:"version"`
	ResearchedOn string            `json:"researched_on"`
	Provenance   string            `json:"provenance"`
	Disclaimer   string            `json:"disclaimer"`
	Families     map[string]string `json:"families"`
	Entries      []PenaltyEntry    `json:"entries"`
}

const (
	penaltyProvenance = "records_research_unverified"
	penaltyVerify     = "verify with your adviser"
)

var (
	penaltyOnce sync.Once
	penaltyLib  penaltyLibrary
	penaltyErr  error
)

// penalties parses the embedded library once.
func penalties() (penaltyLibrary, error) {
	penaltyOnce.Do(func() {
		penaltyErr = json.Unmarshal(penaltyLibraryJSON, &penaltyLib)
		if penaltyErr != nil {
			penaltyErr = fmt.Errorf("parse penalty library: %w", penaltyErr)
			return
		}
		for i := range penaltyLib.Entries {
			penaltyLib.Entries[i].Provenance = penaltyProvenance
			penaltyLib.Entries[i].Verify = penaltyVerify
			if penaltyLib.Entries[i].Sources == nil {
				penaltyLib.Entries[i].Sources = []PenaltySource{}
			}
		}
	})
	return penaltyLib, penaltyErr
}

// penaltyExposure is the one-line "possible exposure" text for a family:
// the first sourced entry with a summary. Empty when nothing is sourced.
func penaltyExposure(family string) string {
	lib, err := penalties()
	if err != nil || family == "" {
		return ""
	}
	for _, e := range lib.Entries {
		if e.Family == family && !e.Unsourced && e.PenaltySummary != "" {
			// Old law first (most periods on file are pre-code), then the
			// Labour Code provision where one is named.
			prov := strings.TrimSpace(e.ProvisionOld + ", " + e.ActOld)
			prov = strings.Trim(prov, ", ")
			if e.ProvisionCode != "" && e.ActCode != "" {
				if prov != "" {
					prov += "; "
				}
				prov += "Labour Code: " + e.ProvisionCode + ", " + e.ActCode
			}
			return "Possible exposure: " + e.PenaltySummary + " (" + strings.TrimSpace(prov) + "). Reference only — " + penaltyVerify + "."
		}
	}
	return ""
}

// penaltyFamilyForAct maps a returns-calendar act code to a family.
func penaltyFamilyForAct(act string) string {
	a := strings.ToLower(act)
	switch {
	case strings.Contains(a, "epf") || a == "pf":
		return "pf_late"
	case strings.Contains(a, "esi"):
		return "esi_late"
	case strings.Contains(a, "pt") || strings.Contains(a, "professional"):
		return "pt_late"
	case strings.Contains(a, "lwf") || strings.Contains(a, "welfare"):
		return "lwf_late"
	}
	return "return_not_filed"
}

// GET /alerts/penalties?family=&q=
func (s *Server) handlePenalties(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	lib, err := penalties()
	if err != nil {
		return errf(http.StatusInternalServerError, "penalties_unavailable", "the penalty reference library could not be loaded")
	}
	fam := r.URL.Query().Get("family")
	if fam != "" && lib.Families[fam] == "" {
		return errf(http.StatusBadRequest, "invalid_family", "unknown penalty family")
	}
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	items := []PenaltyEntry{}
	for _, e := range lib.Entries {
		if fam != "" && e.Family != fam {
			continue
		}
		if q != "" && !strings.Contains(strings.ToLower(e.Obligation+" "+e.ActOld+" "+e.ActCode+" "+e.ProvisionOld+" "+e.ProvisionCode+" "+e.PenaltySummary+" "+e.Family), q) {
			continue
		}
		items = append(items, e)
	}
	fams := make([]map[string]string, 0, len(lib.Families))
	for k, v := range lib.Families {
		fams = append(fams, map[string]string{"id": k, "label": v})
	}
	sort.Slice(fams, func(i, j int) bool { return fams[i]["id"] < fams[j]["id"] })
	owner := ownerPenaltyRows()
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "families": fams, "provenance": penaltyProvenance, "verify": penaltyVerify,
		"researched_on": lib.ResearchedOn, "disclaimer": lib.Disclaimer, "owner_matrix": owner})
	return nil
}

// ownerPenaltyMatrixLoader reads the owner's penalty matrix (G_PENALTY_MATRIX
// of the PanIndia Returns Universe workbook), encoded by workstream R. It is
// nil until that encoding is present; the owner rows are shown beside the
// public-source entries with provenance owner_supplied_unverified.
var ownerPenaltyMatrixLoader func() (rows []map[string]any, source string, err error)

func ownerPenaltyRows() map[string]any {
	if ownerPenaltyMatrixLoader == nil {
		return map[string]any{"available": false, "rows": []map[string]any{},
			"note": "The owner's penalty matrix is not loaded in this build."}
	}
	rows, src, err := ownerPenaltyMatrixLoader()
	if err != nil {
		return map[string]any{"available": false, "rows": []map[string]any{}, "note": "The owner's penalty matrix could not be read."}
	}
	if rows == nil {
		rows = []map[string]any{}
	}
	return map[string]any{"available": true, "rows": rows, "source": src, "provenance": "owner_supplied_unverified", "verify": penaltyVerify}
}
