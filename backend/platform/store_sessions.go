// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import "sort"

// Session listing and bulk revocation (auth_sessions.go). The in-memory
// document holds every session in both stores: with Postgres it is loaded
// from and written back to records.platform_document, and every commit
// rewrites records.user_session per tenant (rows.go), so a session removed
// here is gone from the relational table too and SessionByHash stops
// finding it.

// ListUserSessions lists the user's unexpired sessions, oldest first.
func (f *FileStore) ListUserSessions(userID string) ([]Session, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	now := f.clock()
	out := []Session{}
	for _, s := range f.st.Sessions {
		if s.UserID == userID && userID != "" && s.ExpiresAt.After(now) {
			out = append(out, s)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].Hash < out[j].Hash
	})
	return out, nil
}

// DeleteUserSessions removes every session of the user except keep, with
// each session's own work context (as DeleteSession does).
func (f *FileStore) DeleteUserSessions(userID, keep string) (int, error) {
	if userID == "" {
		return 0, nil
	}
	n := 0
	err := f.mutate(func(st *fileState) (func(), error) {
		var undos []func()
		gone := map[string]bool{}
		for k, s := range st.Sessions {
			if s.UserID == userID && k != keep {
				undos = append(undos, restoreKey(st.Sessions, k))
				delete(st.Sessions, k)
				gone[k] = true
			}
		}
		for k, c := range st.Org2.Contexts {
			if c.Session != "" && gone[c.Session] {
				undos = append(undos, restoreKey(st.Org2.Contexts, k))
				delete(st.Org2.Contexts, k)
			}
		}
		n = len(gone)
		return func() {
			for _, u := range undos {
				u()
			}
		}, nil
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}
