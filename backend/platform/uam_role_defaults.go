// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	_ "embed"
	"encoding/json"
)

// The default access-matrix ticks of a role are data, not code branches
// (Pratik, 11 Dec 2026): uam_role_defaults.v1.json lists, per role id, the
// matrix rows that start ticked. applyGrant uses them for a person who has
// no saved ticks of their own and whose organisation has not saved a role
// override; the access screens show them as the pre-filled ticks.

//go:embed uam_role_defaults.v1.json
var uamRoleDefaultsJSON []byte

type uamRoleDefaults struct {
	Version int `json:"version"`
	Roles   map[string]struct {
		Rows []string `json:"rows"`
	} `json:"roles"`
}

var seededUAMDefaults = func() uamRoleDefaults {
	var d uamRoleDefaults
	if err := json.Unmarshal(uamRoleDefaultsJSON, &d); err != nil {
		panic("platform: uam_role_defaults.v1.json: " + err.Error())
	}
	known := map[string]bool{}
	for _, r := range uamRows {
		known[r.ID] = true
	}
	for role, def := range d.Roles {
		for _, row := range def.Rows {
			if !known[row] {
				panic("platform: uam_role_defaults.v1.json: role " + role + " names unknown matrix row " + row)
			}
		}
	}
	return d
}()

// seededRoleTicks is the seeded default tick set of a role (every action on
// for each listed row); empty when the role has no seeded defaults.
func seededRoleTicks(role string) map[string]map[string]bool {
	def, ok := seededUAMDefaults.Roles[role]
	if !ok {
		return nil
	}
	out := map[string]map[string]bool{}
	for _, row := range def.Rows {
		out[row] = map[string]bool{}
		for _, act := range uamActions {
			out[row][act.ID] = true
		}
	}
	return out
}
