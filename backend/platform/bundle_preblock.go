// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Register-blocking rules decided before rendering (gaps PG-L09). The
// validation that blocks registers is known when the bundle is created, so
// blocked items are marked then and never reach the render workers: a
// bundle whose every item is blocked finishes at once as "blocked" (no
// credits reserved, no queue slot held); otherwise only the rest are queued.

import (
	"fmt"
	"strings"
)

// preblockBundle marks the items that owner register-blocking rules refuse.
// It reports whether every item is blocked; the bundle is then finished.
func (s *Server) preblockBundle(b *Bundle) bool {
	lib := s.libFor(b.OrgID)
	blocked := 0
	reasons := []string{}
	for i := range b.Items {
		it := &b.Items[i]
		entry, ok := lib.Get(it.FormatID)
		if !ok {
			continue
		}
		err := s.bundleRegisterBlock(*b, *it, entry)
		if err == nil {
			continue
		}
		it.Status, it.Error = "failed", truncate(err.Error(), 500)
		it.Blocked = quickBlockedReason(err)
		b.Failed++
		blocked++
		if r := strings.TrimPrefix(it.Blocked, "blocked — "); !contains(reasons, r) && len(reasons) < 5 {
			reasons = append(reasons, r)
		}
	}
	if blocked == 0 || blocked < len(b.Items) {
		return false
	}
	now := s.now()
	b.Status, b.FinishedAt = "blocked", &now
	b.Error = truncate("every register is blocked by validation rules: "+strings.Join(reasons, "; "), 1000)
	s.notify(b.OrgID, "system", fmt.Sprintf("Register pack blocked: all %d registers are blocked by validation rules", b.Total),
		"Fix the data the rules name, then generate again.", "/records/workspace/runs/"+b.ID+"/preview")
	return true
}
