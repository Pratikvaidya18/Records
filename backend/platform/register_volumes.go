// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Register volumes (workstream O1): with the "pages numbered through the
// year" print profile, a register kept as a bound, serially numbered book
// runs on from month to month. The ledger records, per organisation,
// register, location, contractor and year, the volume and the pages each
// wage period occupies, so a month printed again keeps its pages and the next
// month starts on the following page. A volume closes when the next register
// would not fit its certified size; the next opens with its own certificate.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"interim-registers/statutory"
	"interim-registers/workforce"
)

// VolumeRange is the pages one wage period occupies in a volume.
type VolumeRange struct {
	Period     string `json:"period"`
	From       int    `json:"from"`
	To         int    `json:"to"`
	BundleID   string `json:"bundle_id"`
	Superseded bool   `json:"superseded,omitempty"` // printed again with a different page count; the pages stay void in the book
}

// RegisterVolume is one bound volume of one register.
type RegisterVolume struct {
	Key        string        `json:"key"`
	FormatID   string        `json:"format_id"`
	FormCode   string        `json:"form_code"`
	LocationID string        `json:"location_id"`
	Contractor string        `json:"contractor,omitempty"`
	Year       string        `json:"year"`
	Number     int           `json:"volume"`
	Size       int           `json:"size"`
	NextPage   int           `json:"next_page"`
	OpenedOn   string        `json:"opened_on"`
	Closed     bool          `json:"closed"`
	Ranges     []VolumeRange `json:"ranges"`
}

var (
	volFileMu sync.Mutex
	volKeyMu  sync.Map // key → *sync.Mutex: one register's months render one at a time
)

func (s *Server) volPath(orgID string) (string, error) {
	if orgID == "" || strings.ContainsAny(orgID, `/\.`) {
		return "", ErrNotFound
	}
	return filepath.Join(s.cfg.DataDir, "register_volumes", orgID+".json"), nil
}

func (s *Server) volLoad(orgID string) ([]RegisterVolume, error) {
	p, err := s.volPath(orgID)
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(p) // #nosec G304 -- validated org id
	if errors.Is(err, os.ErrNotExist) {
		return []RegisterVolume{}, nil
	}
	if err != nil {
		return nil, err
	}
	var out []RegisterVolume
	if err := json.Unmarshal(b, &out); err != nil {
		return nil, fmt.Errorf("register volumes: %w", err)
	}
	return out, nil
}

func (s *Server) volSave(orgID string, vols []RegisterVolume) error {
	p, err := s.volPath(orgID)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	b, err := json.MarshalIndent(vols, "", " ")
	if err != nil {
		return err
	}
	if err := os.WriteFile(p+".tmp", b, 0o600); err != nil {
		return err
	}
	return os.Rename(p+".tmp", p)
}

// renderWithProfile renders a bundle item under the organisation's print
// profile (bundles.go renderItem). Volume numbering applies to registers;
// cards and slips keep document numbering.
func (s *Server) renderWithProfile(ctx context.Context, b Bundle, it BundleItem, page *GovLayoutPage, req workforce.RenderRequest) (*workforce.RenderResult, error) {
	p := s.printProfileFor(b.OrgID)
	if !p.VolumeMode() || req.Entry.Kind != "register" {
		if p.VolumeMode() {
			p.Numbering = "document"
		}
		ctx, key := s.withProfile(ctx, p, page)
		return s.renderOrReuse(govRenderPage(ctx, page), b, it, key, req)
	}
	year := strings.SplitN(it.Period, "-", 2)[0]
	key := strings.Join([]string{it.FormatID, it.LocationID, strings.ToLower(it.Contractor), year}, "|")
	mu, _ := volKeyMu.LoadOrStore(b.OrgID+"|"+key, &sync.Mutex{})
	mu.(*sync.Mutex).Lock()
	defer mu.(*sync.Mutex).Unlock()

	volFileMu.Lock()
	vols, err := s.volLoad(b.OrgID)
	volFileMu.Unlock()
	if err != nil {
		return nil, err
	}
	cur := -1 // the open volume of this register
	for i, v := range vols {
		if v.Key == key && !v.Closed {
			cur = i
		}
	}
	// A period printed before keeps its pages when its page count is unchanged.
	reuseVol, reuseRange := -1, -1
	for i, v := range vols {
		if v.Key != key {
			continue
		}
		for j, r := range v.Ranges {
			if r.Period == it.Period && !r.Superseded {
				reuseVol, reuseRange = i, j
			}
		}
	}
	render := func(volume, start int, openedOn string) (*workforce.RenderResult, error) {
		q := p
		q.Volume, q.StartPage, q.OpenedOn = volume, start, openedOn
		c, k := s.withProfile(ctx, q, page)
		return s.renderOrReuse(govRenderPage(c, page), b, it, k, req)
	}
	if reuseVol >= 0 {
		v := vols[reuseVol]
		r := v.Ranges[reuseRange]
		res, err := render(v.Number, r.From, v.OpenedOn)
		if err != nil || res.Pages == r.To-r.From+1 {
			return res, err
		}
		vols[reuseVol].Ranges[reuseRange].Superseded = true // printed again with another length: allocate afresh
		if cur < 0 || vols[cur].Closed {
			cur = reuseVol
		}
	}
	opened := s.now().Format("02 Jan 2006")
	if cur < 0 {
		vols = append(vols, RegisterVolume{Key: key, FormatID: it.FormatID, FormCode: it.FormCode, LocationID: it.LocationID, Contractor: it.Contractor,
			Year: year, Number: 1 + volCount(vols, key), Size: p.VolumePages, NextPage: 1, OpenedOn: opened})
		cur = len(vols) - 1
	}
	v := vols[cur]
	res, err := render(v.Number, v.NextPage, v.OpenedOn)
	if err != nil {
		return nil, err
	}
	if v.NextPage > 1 && v.NextPage-1+res.Pages > v.Size {
		// Does not fit: close this volume and open the next with its certificate.
		vols[cur].Closed = true
		vols = append(vols, RegisterVolume{Key: key, FormatID: it.FormatID, FormCode: it.FormCode, LocationID: it.LocationID, Contractor: it.Contractor,
			Year: year, Number: 1 + volCount(vols, key), Size: p.VolumePages, NextPage: 1, OpenedOn: opened})
		cur = len(vols) - 1
		v = vols[cur]
		if res, err = render(v.Number, 1, v.OpenedOn); err != nil {
			return nil, err
		}
	}
	vols[cur].Ranges = append(vols[cur].Ranges, VolumeRange{Period: it.Period, From: v.NextPage, To: v.NextPage - 1 + res.Pages, BundleID: b.ID})
	vols[cur].NextPage = v.NextPage + res.Pages
	volFileMu.Lock()
	defer volFileMu.Unlock()
	latest, err := s.volLoad(b.OrgID) // other registers may have moved on meanwhile
	if err != nil {
		return nil, err
	}
	merged := latest[:0:0]
	for _, x := range latest {
		if x.Key != key {
			merged = append(merged, x)
		}
	}
	for _, x := range vols {
		if x.Key == key {
			merged = append(merged, x)
		}
	}
	if err := s.volSave(b.OrgID, merged); err != nil {
		return nil, err
	}
	return res, nil
}

func volCount(vols []RegisterVolume, key string) int {
	n := 0
	for _, v := range vols {
		if v.Key == key {
			n++
		}
	}
	return n
}

// withProfile puts p on the render context and returns what the reuse hash
// must include.
func (s *Server) withProfile(ctx context.Context, p statutory.PrintProfile, page any) (context.Context, any) {
	if p.ID == "standard" || p.ID == "" {
		return ctx, page
	}
	return statutory.WithPrintProfile(ctx, p), struct {
		Page    any
		Profile statutory.PrintProfile
		By      string
		Volume  int
		Start   int
		Opened  string
	}{page, p, p.OpenedBy, p.Volume, p.StartPage, p.OpenedOn}
}

// GET /register-volumes: the organisation's bound volumes and their pages.
func (s *Server) handleRegisterVolumes(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	vols, err := s.volLoad(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	out := []RegisterVolume{}
	for _, v := range vols {
		if a.inScope(v.LocationID) {
			out = append(out, v)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Key+fmt.Sprint(out[i].Number) < out[j].Key+fmt.Sprint(out[j].Number)
	})
	writeJSON(w, http.StatusOK, map[string]any{"volumes": out, "profile": s.printProfileFor(a.Org.ID).ID})
	return nil
}
