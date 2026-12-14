// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package compliance

// Establishment scope and appropriate government for Resolve.
//
// Establishment types: a location may carry several types; it gets the union
// of the formats each type brings. Besides the types a format declares, a
// type covers the Act it is defined by (a bocw_site covers BOCW, an ismw
// location covers ISMW, a contractor_site covers CLRA). ISMW formats need an
// ismw location: employing contract labour does not by itself mean
// inter-state migrant workmen are employed.
//
// Appropriate government: for CLRA, BOCW and ISMW the rules (and so the
// formats) come from the Central Government when it is the appropriate
// government for the establishment (for example a central public sector
// undertaking, railways, ports, mines, oil fields, banks), and from the State
// Government otherwise. A location with appropriate_government "central"
// therefore uses the Central formats of these Acts and not the state ones;
// any other location keeps the state formats. Under the Labour Codes the same
// choice applies to all four Codes: each Code defines the appropriate
// government the same way (the Central Government for an establishment of or
// under the Central Government, railways, mines, oil fields, major ports, air
// transport, telecommunication, banking, insurance, central public sector
// undertakings and the others it lists; the State Government otherwise), so
// a central-sphere location keeps the Central Code formats even where the
// state's own final Code rules are in force (CS-01, 14 Dec 2026).
//
// When a location's types call for an Act and the library holds no format of
// it for the location's sphere, Resolve reports format_not_supplied instead
// of silently listing nothing.

import (
	"fmt"
	"strings"

	"interim-registers/workforce"
)

// scopeExtraEstTypes extend knownEstTypes (resolve.go).
var scopeExtraEstTypes = []string{"ismw", "plantation", "mine", "motor_transport", "beedi_cigar", "other"}

func init() {
	for _, t := range scopeExtraEstTypes {
		knownEstTypes[t] = true
	}
}

// scopeTypeAct is the Act an establishment type is defined by.
var scopeTypeAct = map[string]string{
	"contractor_site": "clra", "bocw_site": "bocw", "ismw": "ismw", "factory": "factories",
	"shop": "se", "commercial": "se", "plantation": "plantation", "mine": "mines",
	"motor_transport": "mtw", "beedi_cigar": "bcw",
}

// scopeSphereActs are the old-law Acts whose rules come from the appropriate
// government; scopeSphereCode is the Code that replaced them. Every Labour
// Code (codeActs, resolve.go) is a sphere Code: see the note above.
var (
	scopeSphereActs = map[string]bool{"clra": true, "bocw": true, "ismw": true}
	scopeSphereCode = "code_oshwc"
	// scopeGapActs are reported as format_not_supplied when a location's
	// types call for them and no format applies.
	scopeGapActs = map[string]bool{"clra": true, "bocw": true, "ismw": true, "factories": true, "se": true, "plantation": true, "mines": true, "mtw": true, "bcw": true}
	scopeActName = map[string]string{"clra": "Contract Labour (R&A) Act", "bocw": "Building and Other Construction Workers Act", "ismw": "Inter-State Migrant Workmen Act",
		"factories": "Factories Act", "se": "Shops and Establishments Act", "plantation": "Plantations Labour Act", "mines": "Mines Act", "mtw": "Motor Transport Workers Act", "bcw": "Beedi and Cigar Workers Act"}
)

// scopeCentralSphere reports whether the Central Government is the
// appropriate government of loc for act (an old-law sphere Act or any Labour
// Code).
func scopeCentralSphere(loc workforce.Location, act string) bool {
	return strings.EqualFold(loc.AppropriateGovernment, "central") && (scopeSphereActs[act] || act == scopeSphereCode || codeActs[act])
}

// scopeSphereSkip: a state format of a sphere Act does not apply to a
// location whose appropriate government is central.
func scopeSphereSkip(loc workforce.Location, f workforce.FormatEntry) (bool, string) {
	if f.State == "Central" || !scopeCentralSphere(loc, f.ActCode) {
		return false, ""
	}
	return true, fmt.Sprintf("Appropriate government is central for this location: the Central %s rules apply, not the %s rules", strings.ToUpper(f.ActCode), loc.State)
}

// scopeCentralBasis: for a central-sphere location the Central Code rules
// apply whatever the state's own rules status.
func scopeCentralBasis(loc workforce.Location, act string, b codeBasis) codeBasis {
	if !scopeCentralSphere(loc, act) {
		return b
	}
	return codeBasis{detail: "Appropriate government is central: Central Code rules apply"}
}

// scopeTypeMatch decides whether format f fits a location with the known
// types, given whether the declared types already intersect.
func scopeTypeMatch(f workforce.FormatEntry, known []string, declared bool) bool {
	if f.ActCode == "ismw" {
		return contains(known, "ismw")
	}
	if declared {
		return true
	}
	for _, t := range known {
		if scopeTypeAct[t] == f.ActCode {
			return true
		}
	}
	return false
}

// scopeActIndex maps format id to Act code for the gap check.
func scopeActIndex(entries []workforce.FormatEntry) map[string]string {
	m := make(map[string]string, len(entries))
	for _, f := range entries {
		m[f.ID] = f.ActCode
	}
	return m
}

// scopeGaps reports the Acts a location's types call for that no applicable
// format covers in an old-law period (Labour Code periods have their own
// format_not_supplied rows in Resolve).
func scopeGaps(loc workforce.Location, per, regime string, known []string, items []workforce.Applicability, actOf map[string]string, req workforce.BundleRequest) []workforce.Applicability {
	if regime == RegimeLabourCode || len(req.FormatIDs) > 0 {
		return nil
	}
	served := map[string]bool{}
	for _, a := range items {
		if a.State == "applicable" || a.State == "insufficient_evidence" {
			served[actOf[a.FormatID]] = true
		}
	}
	var out []workforce.Applicability
	seen := map[string]bool{}
	for _, t := range known {
		act := scopeTypeAct[t]
		if !scopeGapActs[act] || served[act] || seen[act] {
			continue
		}
		seen[act] = true
		if len(req.ActCodes) > 0 && !contains(req.ActCodes, act) {
			continue
		}
		if req.Inspection != "" && req.Inspection != "labour" && req.Inspection != "factory" {
			continue // PF, ESI and similar presets do not cover these Acts
		}
		sphere, where := "state", loc.State
		if scopeCentralSphere(loc, act) {
			sphere, where = "central", "Central"
		}
		out = append(out, workforce.Applicability{
			FormatID: "format_not_supplied:" + act + ":" + where, LocationID: loc.ID, Period: per, State: "format_not_supplied",
			Reason: fmt.Sprintf("Establishment type %s calls for the %s; no %s format for %s is in the library (appropriate government: %s)", t, scopeActName[act], sphere, where, sphere),
		})
	}
	return out
}
