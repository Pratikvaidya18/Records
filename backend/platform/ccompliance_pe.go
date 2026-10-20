// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// One principal-employer account across contractor tenants (workstream Y).
//
// A principal employer that is itself a Records company tenant sees the
// compliance of contractors who keep their records in their own contractor
// tenants, but only with each contractor's consent:
//
//  1. the principal employer's administrator issues a one-time link code
//     (POST /cc/pe/link-codes, cc.pe.manage; valid 7 days, only its sha256
//     is stored);
//  2. the contractor's administrator redeems it in its own tenant, choosing
//     the contracts it shares (POST /cc/links, cc.invite) — that is the
//     consent, recorded with who gave it and when;
//  3. the principal employer then reads those contracts only: dashboard,
//     drill-down, documents (download and accept/reject) and the XLSX report;
//  4. either side revokes the link at any time (DELETE /cc/pe/links/{id} or
//     /cc/links/{id}); the principal employer loses access at once.
//
// Every issue, consent, change and revocation is written to the audit log
// of both tenants.

import (
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

const ccLinkCodeTTL = 7 * 24 * time.Hour

// CCLink is a contractor tenant's consent to share contracts with one
// principal-employer tenant.
type CCLink struct {
	ID               string     `json:"id"`
	PEOrgID          string     `json:"pe_org_id"`
	PEOrgName        string     `json:"pe_org_name"`
	ContractorOrgID  string     `json:"contractor_org_id"`
	ContractorName   string     `json:"contractor_name"`
	ContractIDs      []string   `json:"contract_ids"`
	IssuedBy         string     `json:"issued_by"`
	ConsentedBy      string     `json:"consented_by"`
	ConsentedAt      time.Time  `json:"consented_at"`
	RevokedAt        *time.Time `json:"revoked_at,omitempty"`
	RevokedBy        string     `json:"revoked_by,omitempty"`
	RevokedByOrgKind string     `json:"revoked_by_side,omitempty"`
}

// ccLinkCode is an unredeemed code (stored under its sha256).
type ccLinkCode struct {
	PEOrgID   string    `json:"pe_org_id"`
	PEOrgName string    `json:"pe_org_name"`
	IssuedBy  string    `json:"issued_by"`
	Expires   time.Time `json:"expires"`
}

func (s *Server) registerCCPERoutes() {
	rt := s.router
	rt.addCap("POST", "/cc/pe/link-codes", "cc.pe.manage", s.handleCCPECode)
	rt.addCap("GET", "/cc/pe/links", "cc.pe", s.handleCCPELinks)
	rt.addCap("DELETE", "/cc/pe/links/{id}", "cc.pe.manage", s.handleCCPERevoke)
	rt.addCap("GET", "/cc/pe/dashboard", "cc.pe", s.handleCCPEDashboard)
	rt.addCap("GET", "/cc/pe/report.xlsx", "cc.pe", s.handleCCPEReport)
	rt.addCap("GET", "/cc/pe/links/{id}/contracts/{cid}", "cc.pe", s.handleCCPEContract)
	rt.addCap("GET", "/cc/pe/documents/{id}/download", "cc.pe", s.handleCCPEDownload)
	rt.addCap("POST", "/cc/pe/documents/{id}/review", "cc.pe.manage", s.handleCCPEReview)
	rt.addCap("POST", "/cc/links", "cc.invite", s.handleCCConsent)
	rt.addCap("GET", "/cc/links", "cc.read", s.handleCCContractorLinks)
	rt.addCap("DELETE", "/cc/links/{id}", "cc.invite", s.handleCCContractorRevoke)
}

func (s *Server) requirePE(a *authCtx) *apiError {
	if !contains(companyKinds, a.Org.Kind) {
		return errf(http.StatusNotFound, "not_a_principal_employer", "contractor links are held by company organisations")
	}
	return nil
}

func ccCodeHash(code string) string {
	return sha256Hex([]byte(strings.ToUpper(strings.TrimSpace(code))))
}

func (s *Server) handleCCPECode(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	if e := s.requirePE(a); e != nil {
		return e
	}
	code := "PE-" + strings.ToUpper(strings.NewReplacer("-", "X", "_", "Y").Replace(randomToken(9)))
	exp := s.now().Add(ccLinkCodeTTL)
	st, err := s.ccStore()
	if err != nil {
		return repoErr(err)
	}
	err = st.mutate(func(x *ccState) error {
		now := s.now()
		for h, c := range x.LinkCodes {
			if c.Expires.Before(now) {
				delete(x.LinkCodes, h)
			}
		}
		x.LinkCodes[ccCodeHash(code)] = ccLinkCode{PEOrgID: a.Org.ID, PEOrgName: a.Org.Name, IssuedBy: a.User.ID, Expires: exp}
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	s.auditSystem(a.Org.ID, "cc.link_code.issue", "", "expires "+exp.Format(time.RFC3339))
	writeJSON(w, http.StatusCreated, map[string]any{"code": code, "expires_at": exp,
		"note": "Give this code to the contractor's administrator. It works once, for 7 days; the contractor chooses which contracts to share."})
	return nil
}

func (s *Server) ccLinks(match func(CCLink) bool) []CCLink {
	st, err := s.ccStore()
	if err != nil {
		return nil
	}
	out := []CCLink{}
	st.read(func(x *ccState) {
		for _, l := range x.Links {
			if match(l) {
				out = append(out, l)
			}
		}
	})
	sort.Slice(out, func(i, j int) bool { return out[i].ConsentedAt.After(out[j].ConsentedAt) })
	return out
}

func (s *Server) handleCCPELinks(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	if e := s.requirePE(a); e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": s.ccLinks(func(l CCLink) bool { return l.PEOrgID == a.Org.ID })})
	return nil
}

// ccRevoke ends a link from either side.
func (s *Server) ccRevoke(a *authCtx, id string, mine func(CCLink) bool) (CCLink, *apiError) {
	st, err := s.ccStore()
	if err != nil {
		return CCLink{}, repoErr(err)
	}
	var l CCLink
	var found bool
	now := s.now()
	err = st.mutate(func(x *ccState) error {
		l, found = x.Links[id]
		if !found || !mine(l) {
			found = false
			return nil
		}
		if l.RevokedAt == nil {
			l.RevokedAt, l.RevokedBy, l.RevokedByOrgKind = &now, a.User.ID, a.Org.Kind
			x.Links[id] = l
		}
		return nil
	})
	if err != nil {
		return l, repoErr(err)
	}
	if !found {
		return l, errNotFoundAPI
	}
	detail := "revoked by " + a.Org.Kind + " side"
	s.auditSystem(l.PEOrgID, "cc.link.revoke", l.ID, detail)
	s.auditSystem(l.ContractorOrgID, "cc.link.revoke", l.ID, detail)
	return l, nil
}

func (s *Server) handleCCPERevoke(w http.ResponseWriter, _ *http.Request, p params, a *authCtx) *apiError {
	if e := s.requirePE(a); e != nil {
		return e
	}
	l, e := s.ccRevoke(a, p["id"], func(l CCLink) bool { return l.PEOrgID == a.Org.ID })
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, l)
	return nil
}

func (s *Server) handleCCContractorRevoke(w http.ResponseWriter, _ *http.Request, p params, a *authCtx) *apiError {
	if e := s.requireContractor(a); e != nil {
		return e
	}
	l, e := s.ccRevoke(a, p["id"], func(l CCLink) bool { return l.ContractorOrgID == a.Org.ID })
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, l)
	return nil
}

func (s *Server) handleCCContractorLinks(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	if e := s.requireContractor(a); e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": s.ccLinks(func(l CCLink) bool { return l.ContractorOrgID == a.Org.ID })})
	return nil
}

// handleCCConsent redeems a code: the contractor's consent to share the
// listed contracts with that principal employer.
func (s *Server) handleCCConsent(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := s.requireContractor(a); e != nil {
		return e
	}
	var req struct {
		Code        string   `json:"code"`
		ContractIDs []string `json:"contract_ids"`
	}
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	if len(req.ContractIDs) == 0 || len(req.ContractIDs) > 500 {
		return errf(http.StatusBadRequest, "contracts_required", "choose 1 to 500 contracts to share")
	}
	for _, id := range req.ContractIDs {
		if _, e := s.contractFromPath(a, id); e != nil {
			return errf(http.StatusBadRequest, "unknown_contract", "contract %s is not one of yours", truncate(id, 40))
		}
	}
	st, err := s.ccStore()
	if err != nil {
		return repoErr(err)
	}
	var l CCLink
	var bad *apiError
	now := s.now()
	err = st.mutate(func(x *ccState) error {
		h := ccCodeHash(req.Code)
		c, ok := x.LinkCodes[h]
		if !ok || c.Expires.Before(now) {
			bad = errf(http.StatusBadRequest, "invalid_code", "the link code is unknown, used or expired; ask the principal employer for a new one")
			return nil
		}
		if c.PEOrgID == a.Org.ID {
			bad = errf(http.StatusBadRequest, "invalid_code", "a code cannot link an organisation to itself")
			return nil
		}
		delete(x.LinkCodes, h) // one use
		ids := append([]string(nil), req.ContractIDs...)
		sort.Strings(ids)
		l = CCLink{ID: newID("ccl_"), PEOrgID: c.PEOrgID, PEOrgName: c.PEOrgName, ContractorOrgID: a.Org.ID, ContractorName: a.Org.Name,
			ContractIDs: ids, IssuedBy: c.IssuedBy, ConsentedBy: a.User.ID, ConsentedAt: now}
		x.Links[l.ID] = l
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	if bad != nil {
		return bad
	}
	detail := fmt.Sprintf("%d contract(s) shared by %s with %s", len(l.ContractIDs), l.ContractorName, l.PEOrgName)
	s.auditSystem(l.ContractorOrgID, "cc.link.consent", l.ID, detail)
	s.auditSystem(l.PEOrgID, "cc.link.consent", l.ID, detail)
	writeJSON(w, http.StatusCreated, l)
	return nil
}

// ---------- the principal employer's reads ----------

// ccPELink returns the caller's active link by id.
func (s *Server) ccPELink(a *authCtx, id string) (CCLink, *apiError) {
	for _, l := range s.ccLinks(func(l CCLink) bool { return l.ID == id && l.PEOrgID == a.Org.ID && l.RevokedAt == nil }) {
		return l, nil
	}
	return CCLink{}, errNotFoundAPI
}

// ccPEContracts lists a link's shared contracts that still exist.
func ccPEContracts(l CCLink, d *ccOrgData) []Contract {
	var out []Contract
	for _, c := range d.contracts {
		if contains(l.ContractIDs, c.ID) {
			out = append(out, c)
		}
	}
	return out
}

type ccPEContractor struct {
	LinkID   string   `json:"link_id"`
	Name     string   `json:"name"`
	RAG      string   `json:"rag"`
	Missing  int      `json:"missing"`
	Expiring int      `json:"expiring"`
	Trend    []string `json:"trend"`
	Count    int      `json:"contracts"`
}

type ccPERow struct {
	CCContractStatus
	LinkID         string `json:"link_id"`
	ContractorName string `json:"contractor_name"`
	Recommendation string `json:"recommendation"`
}

func (s *Server) ccPEDashboard(a *authCtx, period string) (map[string]any, *ccDashboard, error) {
	periods := ccTrendPeriods(period)
	db := &ccDashboard{Period: period, OrgName: a.Org.Name, Contracts: []CCContractStatus{}, Sites: []ccSiteView{}, Counts: map[string]int{"green": 0, "amber": 0, "red": 0},
		Expiring: []map[string]string{}, Trend: map[string][]string{}, Periods: periods, Recommend: map[string]CCRecommendation{}}
	contractors := []ccPEContractor{}
	rows := []ccPERow{}
	sites := map[string]*ccSiteView{}
	for _, l := range s.ccLinks(func(l CCLink) bool { return l.PEOrgID == a.Org.ID && l.RevokedAt == nil }) {
		d, err := s.ccLoad(l.ContractorOrgID)
		if err != nil {
			return nil, nil, err
		}
		ct := ccPEContractor{LinkID: l.ID, Name: l.ContractorName, RAG: "green", Trend: make([]string, len(periods))}
		for _, c := range ccPEContracts(l, d) {
			for i, p := range periods {
				if ccActive(c, p) {
					ct.Trend[i] = ccWorse(ccOr(ct.Trend[i], "green"), s.ccStatus(l.ContractorOrgID, d, c, p).RAG)
				}
			}
			if !ccActive(c, period) {
				continue
			}
			st := s.ccStatus(l.ContractorOrgID, d, c, period)
			rec := ccRecommend(st, d.set)
			rows = append(rows, ccPERow{CCContractStatus: st, LinkID: l.ID, ContractorName: l.ContractorName, Recommendation: rec.Action})
			db.Contracts = append(db.Contracts, st)
			db.Recommend[st.ContractID] = rec
			db.Counts[st.RAG]++
			ct.Count++
			ct.RAG = ccWorse(ct.RAG, st.RAG)
			ct.Missing += st.Missing
			for _, i := range st.Issues {
				if i.Check == "licence_validity" && st.LicenceValidTo != "" {
					ct.Expiring++
					db.Expiring = append(db.Expiring, map[string]string{"contract_id": c.ID, "contractor": l.ContractorName, "location_name": st.LocationName, "work_order": c.WorkOrder, "valid_to": st.LicenceValidTo, "message": i.Message})
					break
				}
			}
			key := strings.ToLower(st.LocationName)
			sv := sites[key]
			if sv == nil {
				sv = &ccSiteView{LocationID: key, LocationName: st.LocationName, RAG: "green", Trend: []string{}}
				sites[key] = sv
			}
			sv.RAG = ccWorse(sv.RAG, st.RAG)
			sv.Contracts++
			sv.Issues += len(st.Issues)
			sv.Missing += st.Missing
		}
		if ct.Count > 0 {
			contractors = append(contractors, ct)
		}
	}
	sort.Slice(contractors, func(i, j int) bool {
		if ccRAGRank[contractors[i].RAG] != ccRAGRank[contractors[j].RAG] {
			return ccRAGRank[contractors[i].RAG] > ccRAGRank[contractors[j].RAG]
		}
		return contractors[i].Name < contractors[j].Name
	})
	sort.SliceStable(rows, func(i, j int) bool { return ccRAGRank[rows[i].RAG] > ccRAGRank[rows[j].RAG] })
	for _, v := range sites {
		db.Sites = append(db.Sites, *v)
	}
	sort.Slice(db.Sites, func(i, j int) bool { return db.Sites[i].LocationName < db.Sites[j].LocationName })
	return map[string]any{"period": period, "trend_periods": periods, "contractors": contractors, "contracts": rows, "sites": db.Sites, "counts": db.Counts,
		"expiring": db.Expiring, "note": "Only contracts each contractor has chosen to share are shown. " + ccAdvisory}, db, nil
}

func (s *Server) handleCCPEDashboard(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := s.requirePE(a); e != nil {
		return e
	}
	period, e := s.ccPeriod(r)
	if e != nil {
		return e
	}
	body, _, err := s.ccPEDashboard(a, period)
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, body)
	return nil
}

func (s *Server) handleCCPEReport(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := s.requirePE(a); e != nil {
		return e
	}
	period, e := s.ccPeriod(r)
	if e != nil {
		return e
	}
	_, db, err := s.ccPEDashboard(a, period)
	if err != nil {
		return repoErr(err)
	}
	data, err := writeXLSX(ccReportSheets(db))
	if err != nil {
		return errf(http.StatusInternalServerError, "export_failed", "the workbook could not be written")
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="contractor-compliance-%s.xlsx"`, period))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return nil
}

func (s *Server) handleCCPEContract(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := s.requirePE(a); e != nil {
		return e
	}
	period, e := s.ccPeriod(r)
	if e != nil {
		return e
	}
	l, e := s.ccPELink(a, p["id"])
	if e != nil {
		return e
	}
	d, err := s.ccLoad(l.ContractorOrgID)
	if err != nil {
		return repoErr(err)
	}
	for _, c := range ccPEContracts(l, d) {
		if c.ID != p["cid"] {
			continue
		}
		st := s.ccStatus(l.ContractorOrgID, d, c, period)
		docs := []CCDocument{}
		for _, x := range d.docs {
			if x.ContractID == c.ID {
				docs = append(docs, x)
			}
		}
		sort.Slice(docs, func(i, j int) bool { return docs[i].UploadedAt.After(docs[j].UploadedAt) })
		trend := []map[string]string{}
		for _, tp := range ccTrendPeriods(period) {
			rag := ""
			if ccActive(c, tp) {
				rag = s.ccStatus(l.ContractorOrgID, d, c, tp).RAG
			}
			trend = append(trend, map[string]string{"period": tp, "rag": rag})
		}
		writeJSON(w, http.StatusOK, map[string]any{"status": st, "trend": trend, "recommendation": ccRecommend(st, d.set), "documents": docs, "contractor": l.ContractorName,
			"contract": map[string]any{"id": c.ID, "work_order": c.WorkOrder, "principal_employer_name": c.PrincipalEmployerName, "start_date": c.StartDate, "end_date": c.EndDate,
				"nature_of_work": c.NatureOfWork, "headcount_cap": c.HeadcountCap, "location_name": st.LocationName}})
		return nil
	}
	return errNotFoundAPI
}

// ccPEDoc finds a document of a contract shared with the caller.
func (s *Server) ccPEDoc(a *authCtx, id string) (CCDocument, *apiError) {
	st, err := s.ccStore()
	if err != nil {
		return CCDocument{}, repoErr(err)
	}
	var d CCDocument
	var ok bool
	st.read(func(x *ccState) { d, ok = x.Documents[id] })
	if !ok {
		return d, errNotFoundAPI
	}
	if len(s.ccLinks(func(l CCLink) bool {
		return l.PEOrgID == a.Org.ID && l.RevokedAt == nil && l.ContractorOrgID == d.OrgID && contains(l.ContractIDs, d.ContractID)
	})) == 0 {
		return d, errNotFoundAPI
	}
	return d, nil
}

func (s *Server) handleCCPEDownload(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := s.requirePE(a); e != nil {
		return e
	}
	d, e := s.ccPEDoc(a, p["id"])
	if e != nil {
		return e
	}
	return s.ccServeDoc(w, d)
}

func (s *Server) handleCCPEReview(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := s.requirePE(a); e != nil {
		return e
	}
	return s.ccReviewDoc(w, r, a, func() (CCDocument, *apiError) { return s.ccPEDoc(a, p["id"]) })
}
