// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// R12.04: an approval records the versions of everything its artefact was
// built from: the dataset version, the mapping template version, the
// component classification set, the rule release and the layout versions.
// When any of them changes after the request, the approval is superseded:
// it cannot be decided, it no longer releases downloads, and the screen
// names what changed. The artefact hash check (stale) still applies.

import (
	"sort"
	"strconv"
	"strings"

	"interim-registers/compliance"
)

// coverKeys in display order, with labels.
var coverKeys = []struct{ Key, Label string }{
	{"dataset", "Dataset version"},
	{"mapping_template", "Mapping template version"},
	{"classification_set", "Component classifications"},
	{"rule_release", "Rule release"},
	{"layout", "Layout versions"},
}

// subjectNow is a subject's current version and inputs.
type subjectNow struct {
	hash   string
	covers map[string]string
}

func (s *Server) currentOf(a *authCtx, typ, id string) subjectNow {
	sub, e := s.resolveSubject(a, typ, id)
	if e != nil {
		return subjectNow{}
	}
	return subjectNow{hash: sub.VersionHash, covers: sub.Covers}
}

// coverChanges lists the recorded inputs that differ now. An input the
// approval did not record (approvals older than R12.04) is not compared.
func coverChanges(recorded, now map[string]string) []map[string]string {
	out := []map[string]string{}
	for _, k := range coverKeys {
		was, ok := recorded[k.Key]
		if !ok || now == nil {
			continue
		}
		if cur := now[k.Key]; cur != was {
			out = append(out, map[string]string{"input": k.Key, "label": k.Label, "was": was, "now": cur})
		}
	}
	return out
}

// latestDatasetVersion follows request-made versions (ParentID) from id to
// the newest descendant.
func (s *Server) latestDatasetVersion(orgID, id string) (string, string) {
	list, err := s.repo.ListDatasets(orgID)
	if err != nil {
		return id, ""
	}
	hash := map[string]string{}
	children := map[string][]string{}
	created := map[string]int64{}
	for _, d := range list {
		hash[d.ID], created[d.ID] = d.SourceHash, d.CreatedAt.UnixNano()
		if d.ParentID != "" {
			children[d.ParentID] = append(children[d.ParentID], d.ID)
		}
	}
	cur := id
	for seen := 0; seen < 64; seen++ {
		kids := children[cur]
		if len(kids) == 0 {
			break
		}
		sort.Slice(kids, func(i, j int) bool { return created[kids[i]] > created[kids[j]] })
		cur = kids[0]
	}
	return cur, hash[cur]
}

// rootDataset follows ParentID back to the dataset that was uploaded.
func (s *Server) rootDataset(orgID, id string) string {
	cur := id
	for i := 0; i < 64; i++ {
		d, err := s.repo.Dataset(orgID, cur)
		if err != nil || d.ParentID == "" {
			return cur
		}
		cur = d.ParentID
	}
	return cur
}

// mappingCover is the template (and version) the dataset was mapped with,
// as recorded on its staged files, and the template's current version.
func (s *Server) mappingCover(orgID, datasetID string) (used, now string) {
	root := s.rootDataset(orgID, datasetID)
	sessions, err := s.repo.ListMappingSessions(orgID)
	if err != nil {
		return "none", "none"
	}
	for _, m := range sessions {
		if m.DatasetID != root || m.TemplateID == "" {
			continue
		}
		used = m.TemplateID + "@v" + strconv.Itoa(m.TemplateVersion)
		t, err := s.repo.MappingTemplate(orgID, m.TemplateID)
		if err != nil {
			return used, m.TemplateID + "@deleted"
		}
		return used, m.TemplateID + "@v" + strconv.Itoa(templateLatest(t))
	}
	return "none", "none"
}

func templateLatest(t MappingTemplate) int {
	v := t.Current
	for _, x := range t.Versions {
		if x.Version > v {
			v = x.Version
		}
	}
	return v
}

// classificationCover fingerprints the decisions that apply to the bundle's
// locations: organisation-wide ones and those of the clients they belong to.
func (s *Server) classificationCover(orgID string, locIDs []string) string {
	ents := map[string]bool{"": true}
	if locs, err := s.repo.ListLocations(orgID); err == nil {
		want := map[string]bool{}
		for _, id := range locIDs {
			want[id] = true
		}
		for _, l := range locs {
			if want[l.ID] {
				ents[l.EntityID] = true
			}
		}
	}
	list, _ := s.repo.ListComponentClasses(orgID)
	parts := []string{"classification-set-v1"}
	for _, c := range list {
		if ents[c.EntityID] {
			parts = append(parts, c.EntityID+"|"+c.Key+"|"+c.Class+"|"+c.Clause)
		}
	}
	sort.Strings(parts[1:])
	return bHashParts(parts...)
}

// ruleCover fingerprints the rule catalogue and the published parameter
// overlay in force.
func (s *Server) ruleCover() string {
	s.gov.mu.RLock()
	overlay := govHashJSON(s.gov.overlay)
	s.gov.mu.RUnlock()
	return compliance.Rules().Version + "+" + overlay[:min(16, len(overlay))]
}

// layoutCover fingerprints the layout of every format in the bundle as the
// organisation's library resolves it now.
func (s *Server) layoutCover(orgID string, formatIDs []string) string {
	lib := s.libFor(orgID)
	ids := append([]string{}, formatIDs...)
	sort.Strings(ids)
	parts := []string{"layout-set-v1"}
	prev := ""
	for _, id := range ids {
		if id == prev {
			continue
		}
		prev = id
		if e, ok := lib.Get(id); ok {
			parts = append(parts, id+"="+govHashJSON(e))
		} else {
			parts = append(parts, id+"=missing")
		}
	}
	return bHashParts(parts...)
}

// bundleCovers are the bundle's inputs now, and a reason when the bundle
// was already built from outdated inputs (a newer dataset version, or a
// newer mapping template version than the one used).
func (s *Server) bundleCovers(orgID string, b Bundle) (map[string]string, string) {
	latest, hash := s.latestDatasetVersion(orgID, b.Request.DatasetID)
	used, nowTpl := s.mappingCover(orgID, b.Request.DatasetID)
	var formats []string
	for _, it := range b.Items {
		formats = append(formats, it.FormatID)
	}
	covers := map[string]string{
		"dataset":            latest + "@" + hash,
		"mapping_template":   nowTpl,
		"classification_set": s.classificationCover(orgID, bundleLocations(b)),
		"rule_release":       s.ruleCover(),
		"layout":             s.layoutCover(orgID, formats),
	}
	var issues []string
	if latest != b.Request.DatasetID {
		issues = append(issues, "the dataset has a newer version ("+latest+")")
	}
	if used != nowTpl {
		issues = append(issues, "the mapping template changed since the data was mapped ("+used+" → "+nowTpl+")")
	}
	return covers, strings.Join(issues, "; ")
}

func coverLabels(ch []map[string]string) string {
	var out []string
	for _, c := range ch {
		out = append(out, strings.ToLower(c["label"]))
	}
	return strings.Join(out, ", ")
}
