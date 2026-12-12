// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"net/http"
	"strings"
)

// groupNameKey is a group name for comparison: case and runs of spaces do not
// make two names different.
func groupNameKey(n string) string {
	return strings.ToLower(strings.Join(strings.Fields(n), " "))
}

// refuseDuplicateGroup refuses a new group whose name the user already has on
// another group they belong to (their home group or a membership). Other
// customers' groups are not consulted, so a name is never revealed as taken by
// someone else.
func (s *Server) refuseDuplicateGroup(userID, name string) *apiError {
	key := groupNameKey(name)
	seen := map[string]bool{}
	var orgIDs []string
	if home, err := s.repo.UserByID(userID); err == nil && home.OrgID != "" {
		orgIDs = append(orgIDs, home.OrgID)
	}
	if ms, err := s.repo.ListMemberships(userID); err == nil {
		for _, m := range ms {
			orgIDs = append(orgIDs, m.OrgID)
		}
	}
	for _, id := range orgIDs {
		if seen[id] {
			continue
		}
		seen[id] = true
		if o, err := s.repo.Org(id); err == nil && groupNameKey(o.Name) == key {
			return &apiError{Status: http.StatusConflict, Code: "duplicate_group",
				Msg: "You already have a group named " + quote(o.Name) + ". Choose a different name, or switch to that group."}
		}
	}
	return nil
}
