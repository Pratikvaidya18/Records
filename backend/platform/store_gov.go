// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Persistence for workstream D (phase 2): governance — register layouts
// (GOV01), rule versions (GOV02), sandbox evidence (GOV03), releases and
// library publications (GOV04) and screen/workflow configuration (GOV05).
// Everything lives in fileState.Gov (platform.json, key "gov"). It is
// platform content authored in the kind-"platform" org, not tenant data:
// the governance handlers check the caller's org before any read.

import (
	"encoding/json"
	"sort"
	"time"

	"interim-registers/editor"
	"interim-registers/rrlib"
	"interim-registers/workforce"
)

// The Register Editor model lives in package editor. These aliases keep
// the platform names: same types, same JSON.
type (
	GovLayoutTest         = editor.GovLayoutTest
	GovLayoutTestValue    = editor.GovLayoutTestValue
	GovLayoutPage         = editor.GovLayoutPage
	GovLayoutDraft        = editor.GovLayoutDraft
	GovLayoutTranslation  = editor.GovLayoutTranslation
	GovLayoutRevision     = editor.GovLayoutRevision
	GovLayoutOrigin       = editor.GovLayoutOrigin
	GovLayout             = editor.GovLayout
	GovRule               = editor.GovRule
	GovConfig             = editor.GovConfig
	GovReleaseItem        = editor.GovReleaseItem
	GovReleaseEvent       = editor.GovReleaseEvent
	GovRelease            = editor.GovRelease
	GovLibraryPublication = editor.GovLibraryPublication
	GovPubClip            = editor.GovPubClip
	GovChange             = editor.GovChange
	GovOrgTemplate        = editor.GovOrgTemplate
)

// ---------- sandbox evidence (GOV03) ----------

type GovSandboxRun struct {
	ID          string             `json:"id"`
	ReleaseID   string             `json:"release_id,omitempty"`
	Items       []GovReleaseItem   `json:"items"` // kind, id, revision, hash only
	ContentHash string             `json:"content_hash"`
	Datasets    map[string]string  `json:"dataset_hashes"`
	Status      string             `json:"status"` // passed | failed | error
	Summary     string             `json:"summary"`
	Layouts     []govSandboxLayout `json:"layouts"`
	Rules       *govSandboxRules   `json:"rules,omitempty"`
	Configs     []govSandboxConfig `json:"configs,omitempty"`
	Library     *govSandboxLibrary `json:"library,omitempty"`
	ResultHash  string             `json:"result_hash"`
	RanBy       string             `json:"ran_by"`
	RanByName   string             `json:"ran_by_name"`
	RanAt       time.Time          `json:"ran_at"`
}

// ---------- state ----------

type govState struct {
	Layouts      map[string]GovLayout     `json:"layouts"`
	Rules        map[string]GovRule       `json:"rules"`
	Configs      map[string]GovConfig     `json:"configs"`
	Releases     map[string]GovRelease    `json:"releases"`
	Runs         map[string]GovSandboxRun `json:"runs"`
	Publications []GovLibraryPublication  `json:"publications"`
	// Owner sitemap ADM-LIB/VAR/SCOPE/TPL (gov_rr.go)
	Changes      map[string]GovChange      `json:"changes"`
	Assets       map[string]rrlib.Asset    `json:"assets"`
	OrgTemplates map[string]GovOrgTemplate `json:"org_templates"` // key org_id|register_key
	// CatalogueOverlays are published metadata overrides of existing
	// compliance catalogue rules (gov_catalogue.go). omitempty so older
	// governance JSON still loads. They never add a rule id.
	CatalogueOverlays map[string]GovCatalogueOverlay `json:"catalogue_overlays,omitempty"`
}

func (g *govState) init() {
	if g.Layouts == nil {
		g.Layouts = map[string]GovLayout{}
	}
	if g.Rules == nil {
		g.Rules = map[string]GovRule{}
	}
	if g.Configs == nil {
		g.Configs = map[string]GovConfig{}
	}
	if g.Releases == nil {
		g.Releases = map[string]GovRelease{}
	}
	if g.Runs == nil {
		g.Runs = map[string]GovSandboxRun{}
	}
	if g.Changes == nil {
		g.Changes = map[string]GovChange{}
	}
	if g.Assets == nil {
		g.Assets = map[string]rrlib.Asset{}
	}
	if g.OrgTemplates == nil {
		g.OrgTemplates = map[string]GovOrgTemplate{}
	}
	if g.CatalogueOverlays == nil {
		g.CatalogueOverlays = map[string]GovCatalogueOverlay{}
	}
}

// govRepository is the governance persistence port: one read view and one
// atomic read-modify-write of the governance state (a release publication
// changes a release, its layouts, rules and configuration and the library
// publications together).
type govRepository interface {
	GovRead(fn func(g *govState))
	GovMutate(fn func(g *govState) error) error
	// GovOrgs lists every organisation (id, name, kind) so an author can
	// scope a layout to one tenant. Platform staff only.
	GovOrgs() ([]workforce.Org, error)
	// GovLockedPacks lists final (locked) packs whose bundle printed
	// formatID for a wage period on or after fromPeriod (YYYY-MM), across
	// orgs, without personal data: a back-dated version must not
	// contradict them silently.
	GovLockedPacks(formatID, fromPeriod string) ([]govLockedPack, error)
}

func (f *FileStore) GovRead(fn func(g *govState)) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	fn(&f.st.Gov)
}

func (f *FileStore) GovMutate(fn func(g *govState) error) error {
	return f.mutate(func(st *fileState) (func(), error) {
		before, err := json.Marshal(&st.Gov)
		if err != nil {
			return nil, err
		}
		restore := func() {
			var g govState
			if json.Unmarshal(before, &g) == nil {
				g.init()
				st.Gov = g
			}
		}
		if err := fn(&st.Gov); err != nil {
			restore()
			return nil, err
		}
		return restore, nil
	})
}

func (f *FileStore) GovOrgs() ([]workforce.Org, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := make([]workforce.Org, 0, len(f.st.Orgs))
	for _, o := range f.st.Orgs {
		out = append(out, o)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (f *FileStore) GovLockedPacks(formatID, fromPeriod string) ([]govLockedPack, error) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	out := []govLockedPack{}
	for _, l := range f.st.Scope.Locks {
		b, ok := f.st.Bundles[l.BundleID]
		if !ok {
			continue
		}
		for _, it := range b.Items {
			if it.FormatID == formatID && it.Period >= fromPeriod {
				out = append(out, govLockedPack{OrgID: l.OrgID, BundleID: l.BundleID, Period: it.Period, LockedAt: l.LockedAt})
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].LockedAt.After(out[j].LockedAt) })
	return out, nil
}
