// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package rrlib

import (
	"testing"

	"interim-registers/library"
)

func TestLoadAndMatch(t *testing.T) {
	l, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	regs, rets := 0, 0
	for _, o := range l.Obligations {
		if o.Kind == "register" {
			regs++
		} else {
			rets++
		}
	}
	if regs != 1519 || rets != 134 || len(l.Assets) != 2170 || l.Source.Status != "owner_supplied_unverified" || len(l.Source.SHA256) != 64 {
		t.Fatalf("counts %d %d %d %+v", regs, rets, len(l.Assets), l.Source)
	}
	cat, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	ix := NewIndex(cat.All())
	counts := map[string]int{}
	for _, o := range l.Obligations {
		cands, st := ix.Match(o, DefaultMatch, 5)
		counts[st]++
		if st == StatusHigh && !(cands[0].FormMatch && cands[0].StateMatch) {
			t.Fatalf("%s linked without form and state match", o.Key)
		}
	}
	t.Logf("status counts: %v", counts)
	if counts[StatusHigh] == 0 || counts[StatusNotFound] == 0 {
		t.Fatalf("matching produced %v", counts)
	}
	if got := FormIDs("EoC Form A / Form XIII"); len(got) != 2 || got[0] != "a" || got[1] != "xiii" {
		t.Fatalf("form ids %v", got)
	}
	if DefaultMatch.Validate() != nil || (MatchConfig{WeightForm: 1, High: 0.5, Review: 0.6, Low: 0.1}).Validate() == nil {
		t.Fatal("config validation")
	}
}
