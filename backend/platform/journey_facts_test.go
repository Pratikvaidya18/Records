// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.
package platform

import (
	"testing"
	"time"

	"interim-registers/workforce"
)

func TestEntityBundleRefKeepsPeriodAndDownload(t *testing.T) {
	when := time.Date(2026, 10, 2, 9, 0, 0, 0, time.UTC)
	ref := entityBundleRefFrom(Bundle{
		ID: "bdl_syn", Status: "done", Done: 4, Total: 4, CreatedAt: when, Downloaded: true,
		Request: workforce.BundleRequest{DatasetID: "ds-1", PeriodFrom: "2026-09", PeriodTo: "2026-09"},
	})
	if ref.ID != "bdl_syn" || ref.Status != "done" || ref.Done != 4 || ref.Total != 4 || !ref.CreatedAt.Equal(when) {
		t.Fatalf("summary %+v", ref)
	}
	if ref.PeriodFrom != "2026-09" || ref.PeriodTo != "2026-09" || !ref.Downloaded {
		t.Fatalf("period and download must travel with the client summary, got %+v", ref)
	}
	pending := entityBundleRefFrom(Bundle{ID: "bdl_wait", Status: "partial", Request: workforce.BundleRequest{PeriodFrom: "2026-08", PeriodTo: "2026-08"}})
	if pending.Downloaded {
		t.Fatal("a pack that was never fetched must stay not downloaded")
	}
	if pending.PeriodFrom != "2026-08" {
		t.Fatalf("period %q", pending.PeriodFrom)
	}
}
