// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Audience copies for a contractor's principal employer (BRD R04.05,
// journey 4). A principal-employer login (role principal_employer, scoped to
// the client sites) sees the contracts at its sites, the masked worker list
// and audience copies of the registers prepared for those sites. It never
// reaches the contractor's statutory registers, datasets or other sites.
//
// An audience copy is rendered again from the same facts with personal data
// removed before rendering (not covered afterwards), so the removed values
// do not exist in the file. Every copy says, in its footer and file name,
// that it is an audience copy and not the statutory register: the statutory
// documents themselves are never altered.
//
//	GET /api/v2/audience/bundles                 output.audience
//	GET /api/v2/audience/bundles/{id}.zip        output.audience
//	GET /api/v2/audience/bundles/{id}/items/{n}.pdf  output.audience

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"interim-registers/workforce"
)

const (
	audiencePrincipalEmployer = "principal_employer"
	audienceRoleID            = "principal_employer"
	audienceStatusText        = "AUDIENCE COPY for the principal employer · not the statutory register · personal data removed"
	audienceMaxItems          = 60
	audienceTimeout           = 2 * time.Minute
)

// audienceEmployee keeps only what a principal employer needs to verify who
// worked at its site and in what capacity; everything else is removed.
func audienceEmployee(e workforce.Employee) workforce.Employee {
	return workforce.Employee{Code: e.Code, Name: e.Name, Gender: e.Gender, DOJ: e.DOJ, DOL: e.DOL, Designation: e.Designation,
		Department: e.Department, SkillCategory: e.SkillCategory, Nature: e.Nature, EngagedVia: e.EngagedVia, Contractor: e.Contractor,
		NatureOfWork: e.NatureOfWork, LocationID: e.LocationID}
}

// audienceRequest turns a statutory render request into an audience copy.
func audienceRequest(req workforce.RenderRequest) workforce.RenderRequest {
	emps := make([]workforce.Employee, len(req.Employees))
	for i, e := range req.Employees {
		emps[i] = audienceEmployee(e)
	}
	req.Employees = emps
	req.Watermark = true
	req.Status = audienceStatusText
	return req
}

// renderAudienceCopy renders one item for an audience (called by renderItem
// when the item carries an audience).
func (s *Server) renderAudienceCopy(ctx context.Context, req workforce.RenderRequest) (*workforce.RenderResult, error) {
	return safeRender(ctx, s.rend, audienceRequest(req))
}

// audienceItems are the done items of b a caller may receive copies of.
func audienceItems(a *authCtx, b Bundle) []BundleItem {
	var out []BundleItem
	for _, it := range b.Items {
		if it.Status == "done" && a.inScope(it.LocationID) {
			out = append(out, it)
		}
	}
	return out
}

func (s *Server) handleAudienceBundles(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	bs, err := s.repo.ListBundles(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	type view struct {
		ID        string    `json:"id"`
		Status    string    `json:"status"`
		Period    string    `json:"period"`
		Items     int       `json:"items"`
		Sites     []string  `json:"sites"`
		CreatedAt time.Time `json:"created_at"`
	}
	out := []view{}
	for _, b := range bs {
		full, err := s.repo.Bundle(a.Org.ID, b.ID)
		if err != nil {
			continue
		}
		its := audienceItems(a, full)
		if len(its) == 0 {
			continue
		}
		sites := map[string]bool{}
		for _, it := range its {
			sites[it.LocationName] = true
		}
		period := full.Request.PeriodFrom
		if full.Request.PeriodTo != full.Request.PeriodFrom {
			period += " to " + full.Request.PeriodTo
		}
		out = append(out, view{ID: full.ID, Status: full.Status, Period: period, Items: len(its), Sites: sortedKeys(sites), CreatedAt: full.CreatedAt})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	page, next := entityPage(out, r, func(v view) string { return v.ID }, 50, 200)
	writeJSON(w, http.StatusOK, map[string]any{"items": page, "next": next, "audience": audiencePrincipalEmployer,
		"notice": "Audience copies are prepared for the principal employer with personal data removed. They are not the statutory registers."})
	return nil
}

func (s *Server) audienceBundle(a *authCtx, id string) (Bundle, []BundleItem, *apiError) {
	b, err := s.repo.Bundle(a.Org.ID, id)
	if err != nil {
		return b, nil, repoErr(err)
	}
	its := audienceItems(a, b)
	if len(its) == 0 {
		return b, nil, errNotFoundAPI
	}
	return b, its, nil
}

func audienceFileName(it BundleItem) string {
	return strings.TrimSuffix(it.PDFPath, ".pdf") + " - AUDIENCE COPY.pdf"
}

func (s *Server) handleAudienceItemPDF(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	b, its, ae := s.audienceBundle(a, p["id"])
	if ae != nil {
		return ae
	}
	n, _ := strconv.Atoi(strings.TrimSuffix(p["n"], ".pdf"))
	for _, it := range its {
		if it.N != n {
			continue
		}
		res, err := s.audienceRender(b, it)
		if err != nil {
			return errf(http.StatusBadGateway, "render_failed", "the audience copy could not be prepared: %s", truncate(err.Error(), 200))
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, sanitizeName(audienceFileName(it))))
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(res.PDF)
		return nil
	}
	return errNotFoundAPI
}

func (s *Server) audienceRender(b Bundle, it BundleItem) (*workforce.RenderResult, error) {
	it.audience = audiencePrincipalEmployer
	return s.renderItem(b, it)
}

func (s *Server) handleAudienceZip(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	b, its, ae := s.audienceBundle(a, strings.TrimSuffix(p["id"], ".zip"))
	if ae != nil {
		return ae
	}
	if len(its) > audienceMaxItems {
		return errf(http.StatusUnprocessableEntity, "too_many_items", "%d registers; download audience copies one site or period at a time (at most %d)", len(its), audienceMaxItems)
	}
	ctx, cancel := context.WithTimeout(r.Context(), audienceTimeout)
	defer cancel()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	readme := []string{"AUDIENCE COPIES FOR THE PRINCIPAL EMPLOYER", "",
		"These files are copies of registers prepared by the contractor, rendered again for the principal employer.",
		"Personal data (dates of birth, family names, addresses, identity, bank and social security numbers) was removed before rendering.",
		"They are NOT the statutory registers and must not be filed or produced as such. The contractor keeps the statutory registers.", "",
		"Bundle " + b.ID + ", prepared " + s.now().Format("2006-01-02 15:04 MST") + ".", ""}
	for _, it := range its {
		if ctx.Err() != nil {
			return errf(http.StatusGatewayTimeout, "timeout", "preparing the audience copies took too long; download fewer at a time")
		}
		res, err := s.audienceRender(b, it)
		if err != nil {
			readme = append(readme, "Not included: "+it.PDFPath+" ("+truncate(err.Error(), 120)+")")
			continue
		}
		f, err := zw.Create(audienceFileName(it))
		if err != nil {
			return errf(http.StatusInternalServerError, "zip_failed", "the archive could not be written")
		}
		if _, err := f.Write(res.PDF); err != nil {
			return errf(http.StatusInternalServerError, "zip_failed", "the archive could not be written")
		}
		readme = append(readme, "Included: "+audienceFileName(it))
	}
	f, err := zw.Create("README - AUDIENCE COPY.txt")
	if err == nil {
		_, err = f.Write([]byte(strings.Join(readme, "\r\n") + "\r\n"))
	}
	if err != nil || zw.Close() != nil {
		return errf(http.StatusInternalServerError, "zip_failed", "the archive could not be written")
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="audience-copy-%s.zip"`, b.ID))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
	return nil
}

func (s *Server) registerAudienceRoutes() {
	rt := s.router
	rt.addCap("GET", "/audience/bundles", "output.audience", s.handleAudienceBundles)
	rt.addCap("GET", "/audience/bundles/{id}", "output.audience", s.handleAudienceZip)
	rt.addCap("GET", "/audience/bundles/{id}/items/{n}", "output.audience", s.handleAudienceItemPDF)
}
