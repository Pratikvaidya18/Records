// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Plan checkout quote (ADM03). The Billing page shows exactly what POST
// /checkout will charge because both use planCheckoutQuote: the billable
// headcount (never fewer than the org's declared or uploaded employees), unit
// price × headcount × months, and GST on the subtotal, in integer paise.

import (
	"encoding/json"
	"net/http"

	"interim-registers/workforce"
)

const planGSTLabel = "GST 18% (illustrative — business to confirm)"

// planQuote is the priced plan purchase.
type planQuote struct {
	plan          plan
	PlanID        string `json:"plan_id"`
	PlanName      string `json:"plan_name"`
	Tier          string `json:"tier"`
	Months        int    `json:"months"`
	Headcount     int    `json:"headcount"`
	UnitPrice     string `json:"unit_price_inr_employee_month"`
	Subtotal      string `json:"subtotal"`
	GSTLabel      string `json:"gst_label"`
	GSTRate       string `json:"gst_rate_percent"`
	GST           string `json:"gst"`
	Amount        string `json:"amount"`
	Currency      string `json:"currency"`
	subtotalPaise int64
	gstPaise      int64
	requestHash   string
}

// planCheckoutQuote validates a plan purchase and prices it.
func (s *Server) planCheckoutQuote(orgID string, req checkoutReq) (planQuote, *apiError) {
	p, ok := s.currentPlan(req.PlanID) // published pricing applies to new checkouts
	if !ok {
		return planQuote{}, errf(http.StatusUnprocessableEntity, "invalid_plan", "unknown plan_id %q", req.PlanID)
	}
	if req.Tier == "" {
		req.Tier = p.Tier
	}
	if req.Tier != p.Tier {
		return planQuote{}, errf(http.StatusUnprocessableEntity, "invalid_tier", "plan %s is tier %s, not %q", p.ID, p.Tier, req.Tier)
	}
	if p.Tier == workforce.TierFree {
		return planQuote{}, errf(http.StatusUnprocessableEntity, "invalid_plan", "the Starter plan is free; nothing to purchase")
	}
	if req.Months < 1 || req.Months > 36 {
		return planQuote{}, errf(http.StatusUnprocessableEntity, "invalid_months", "months must be between 1 and 36")
	}
	if req.Headcount < 0 || req.Headcount > 1000000 {
		return planQuote{}, errf(http.StatusUnprocessableEntity, "invalid_headcount", "headcount must be between 0 and 1000000")
	}
	// A client headcount is accepted only when it is higher (buying ahead of
	// hiring), never to pay for fewer employees than the org has.
	hc, err := s.billableHeadcount(orgID)
	if err != nil {
		return planQuote{}, repoErr(err)
	}
	if req.Headcount > hc {
		hc = req.Headcount
	}
	if hc < 1 {
		hc = 1
	}
	unit, err := parseMoney(p.PriceINRMonth)
	if err != nil {
		return planQuote{}, errf(http.StatusInternalServerError, "invalid_price", "plan %s has no valid price", p.ID)
	}
	subtotal := unit * int64(hc) * int64(req.Months)
	gst := roundDiv(subtotal*18, 100)
	fp, _ := json.Marshal(checkoutReq{PlanID: p.ID, Tier: req.Tier, Months: req.Months, Headcount: hc})
	return planQuote{plan: p, PlanID: p.ID, PlanName: p.Name, Tier: p.Tier, Months: req.Months, Headcount: hc, UnitPrice: p.PriceINRMonth,
		Subtotal: fmtMoney(subtotal), GSTLabel: planGSTLabel, GSTRate: "18", GST: fmtMoney(gst), Amount: fmtMoney(subtotal + gst), Currency: "INR",
		subtotalPaise: subtotal, gstPaise: gst, requestHash: sha256Hex(fp)}, nil
}

// POST /checkout/quote {plan_id, months, headcount?} — the exact charge of
// POST /checkout with the same body; nothing is stored.
func (s *Server) handleCheckoutQuote(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req checkoutReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	q, e := s.planCheckoutQuote(a.Org.ID, req)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, map[string]any{"quote": q, "test_mode": s.cfg.TestModePayments,
		"headcount_rule": "Billed for the larger of the employees declared on your locations and the most employees in any one dataset."})
	return nil
}
