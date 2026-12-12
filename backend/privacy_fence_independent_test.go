package main

import (
	"strings"
	"testing"

	"interim-registers/privacy"
)

func TestIndependentPrivacyClosureGraph(t *testing.T) {
	for _, kind := range []string{"baseline", "cycle", "missing", "duplicate", "unreachable", "nonhex", "resource_identity"} {
		t.Run(kind, func(t *testing.T) {
			root := PrivacyVersionRef{ID: "source", Revision: 1, Digest: strings.Repeat("a", 64)}
			child := PrivacyVersionRef{ID: "history", Revision: 1, Digest: strings.Repeat("b", 64)}
			s := PrivacySnapshot{Source: root, Roots: []PrivacyVersionRef{root}, Versions: []PrivacyVersion{{Ref: root, Resource: privacy.Resource{ID: "source"}, Dependencies: []PrivacyVersionRef{child}}, {Ref: child, Resource: privacy.Resource{ID: "history"}}}}
			switch kind {
			case "cycle":
				s.Versions[1].Dependencies = []PrivacyVersionRef{root}
			case "missing":
				s.Versions = s.Versions[:1]
			case "duplicate":
				s.Versions = append(s.Versions, s.Versions[1])
			case "unreachable":
				s.Versions[0].Dependencies = nil
			case "nonhex":
				s.Versions[1].Ref.Digest = strings.Repeat("z", 64)
				s.Versions[0].Dependencies[0] = s.Versions[1].Ref
			case "resource_identity":
				s.Versions[1].Resource.ID = "other"
			}
			_, err := privacyClosure(s)
			if (err == nil) != (kind == "baseline") {
				t.Fatalf("allowed=%t, expected baseline only: %v", err == nil, err)
			}
		})
	}
}

func TestIndependentSourcePinsDenyBeforePreparation(t *testing.T) {
	for _, kind := range []string{"revision", "digest", "not_root", "crosspartition"} {
		t.Run(kind, func(t *testing.T) {
			f, l, _, _, _ := integratedPrivacyFixture(t)
			switch kind {
			case "revision":
				l.snapshot.Source.Revision++
			case "digest":
				l.snapshot.Source.Digest = strings.Repeat("e", 64)
			case "not_root":
				l.snapshot.Source.ID = "not-a-root"
			case "crosspartition":
				l.snapshot.Versions[0].Resource.Binding.Organization = "another"
			}
			w := f.request("POST", "/api/batches/synthetic-b/prepare", "maker", "", "")
			if w.Code != 403 || f.renderCalls != 0 || len(f.versions) != 1 || len(f.objects) != 0 {
				t.Fatalf("invalid pin escaped before effect: code=%d renders=%d versions=%d objects=%d", w.Code, f.renderCalls, len(f.versions), len(f.objects))
			}
		})
	}
}
