// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package wagebridge

// State is the service's whole lifecycle state (registered snapshots,
// proposals, approvals and results), so a host can persist it and restore it
// after a restart. Restoring never re-contacts the provider.
type State struct {
	Snapshots map[string]Snapshot `json:"snapshots"`
	Current   map[string]string   `json:"current"`
	Proposals map[string]Proposal `json:"proposals"`
	Approvals map[string]Approval `json:"approvals"`
	Results   map[string]Result   `json:"results"`
	Keys      map[string]string   `json:"keys"`
}

// Export returns a deep copy of the state.
func (s *Service) Export() State {
	s.mu.Lock()
	defer s.mu.Unlock()
	return copyOf(State{Snapshots: s.snapshots, Current: s.current, Proposals: s.proposals, Approvals: s.approvals, Results: s.results, Keys: s.keys})
}

// Restore replaces the state with st (a value from Export).
func (s *Service) Restore(st State) {
	st = copyOf(st)
	s.mu.Lock()
	defer s.mu.Unlock()
	nz := func(m map[string]string) map[string]string {
		if m == nil {
			return map[string]string{}
		}
		return m
	}
	s.snapshots, s.current, s.keys = st.Snapshots, nz(st.Current), nz(st.Keys)
	s.proposals, s.approvals, s.results = st.Proposals, st.Approvals, st.Results
	if s.snapshots == nil {
		s.snapshots = map[string]Snapshot{}
	}
	if s.proposals == nil {
		s.proposals = map[string]Proposal{}
	}
	if s.approvals == nil {
		s.approvals = map[string]Approval{}
	}
	if s.results == nil {
		s.results = map[string]Result{}
	}
}
