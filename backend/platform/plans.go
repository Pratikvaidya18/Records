package platform

import (
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"interim-registers/workforce"
)

var randRead = rand.Read

const priceNote = "illustrative — business to confirm"

type plan struct {
	ID            string         `json:"id"`
	Name          string         `json:"name"`
	Tier          string         `json:"tier"`
	PriceINRMonth string         `json:"price_inr_month"`
	PriceBasis    string         `json:"price_basis"`
	PriceNote     string         `json:"price_note"`
	Includes      []string       `json:"includes"`
	Limits        map[string]any `json:"limits"`
}

type tierInfo struct {
	Tier   string   `json:"tier"`
	Name   string   `json:"name"`
	Checks []string `json:"checks"`
}

const priceBasis = "per employee per month (INR, excl. GST)"

var plans = []plan{
	{ID: "starter", Name: "Starter", Tier: workforce.TierFree, PriceINRMonth: "0.00", PriceBasis: priceBasis, PriceNote: priceNote,
		Includes: []string{"Free (mandatory) validation checks", "Format library browsing and blank previews", fmt.Sprintf("Trial: %d bundle downloads", trialBundleCap)},
		Limits:   map[string]any{"bundle_downloads": trialBundleCap, "validation_tier": "free"}},
	{ID: "basic", Name: "Basic", Tier: workforce.TierBasic, PriceINRMonth: "20.00", PriceBasis: priceBasis, PriceNote: priceNote,
		Includes: []string{"Everything in Starter", "Basic statutory checks (field completeness, PF, ESI)", "Unlimited bundle downloads"},
		Limits:   map[string]any{"bundle_downloads": "unlimited", "validation_tier": "basic"}},
	{ID: "premium", Name: "Premium", Tier: workforce.TierPremium, PriceINRMonth: "40.00", PriceBasis: priceBasis, PriceNote: priceNote,
		Includes: []string{"Everything in Basic", "Deep checks (minimum wage, OT, equal remuneration, PT/LWF, leave)"},
		Limits:   map[string]any{"bundle_downloads": "unlimited", "validation_tier": "premium"}},
	{ID: "platinum", Name: "Platinum", Tier: workforce.TierPlatinum, PriceINRMonth: "60.00", PriceBasis: priceBasis, PriceNote: priceNote,
		Includes: []string{"Everything in Premium", "Code on Wages s.2(y) 50% restructuring analysis (proposals only)"},
		Limits:   map[string]any{"bundle_downloads": "unlimited", "validation_tier": "platinum"}},
}

// tiers mirrors the "Validation tiers" table of CONTRACTS_V2.md (descriptive).
var tiers = []tierInfo{
	{Tier: workforce.TierFree, Name: "Free (mandatory)", Checks: []string{
		"Identity", "Duplicates", "Missing vs zero",
		"Arithmetic: gross = Σ earnings", "Arithmetic: total deductions = Σ deductions", "Arithmetic: net = gross − deductions",
		"Attendance days within the calendar", "Dates (DOJ ≤ period, DOL)", "Attendance code totals vs days worked", "Negative values"}},
	{Tier: workforce.TierBasic, Name: "Basic", Checks: []string{
		"Statutory field completeness per applicable format (missing facts per register)",
		"PF base and contribution using the effective-dated ceiling and rates",
		"ESI eligibility and contribution", "Consistency between PF/ESI numbers and deductions"}},
	{Tier: workforce.TierPremium, Name: "Premium (deep)", Checks: []string{
		"Minimum wage compliance against effective-dated state/category tables (only where a sourced table is loaded)",
		"OT computation (double rate) vs OT hours", "Equal remuneration flags",
		"PT slab and LWF applicability by state (only where sourced)", "Leave/attendance reconciliation"}},
	{Tier: workforce.TierPlatinum, Name: "Platinum (restructuring)", Checks: []string{
		"Code on Wages s.2(y) 50% rule", "Excluded components beyond 50% of total remuneration added back to wages",
		"PF/ESI/gratuity base impact per employee", "Restructure proposal (proposals only, with caveats)"}},
}

func (s *Server) paymentsMode() string {
	if s.cfg.TestModePayments {
		return "test_mode"
	}
	return "disabled"
}

func planByID(id string) (plan, bool) {
	for _, p := range plans {
		if p.ID == id {
			return p, true
		}
	}
	return plan{}, false
}

func (s *Server) handlePlans(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	ps, ver := s.currentPlans() // phase 2: published pricing (admin_pricing.go)
	writeJSON(w, http.StatusOK, map[string]any{"plans": ps, "pricing_version": ver, "tiers": tiers, "currency": "INR", "price_note": priceNote, "payments": s.paymentsMode(), "test_mode": s.cfg.TestModePayments})
	return nil
}

// ---------- subscription / entitlement ----------

type subscriptionView struct {
	Status        string        `json:"status"` // trial | active
	Tier          string        `json:"tier"`   // effective tier
	Trial         Subscription  `json:"trial"`
	TrialLeft     int           `json:"trial_bundles_left"`
	Entitlements  []Entitlement `json:"entitlements"`
	TestMode      bool          `json:"test_mode"`
	PaymentsLabel string        `json:"payments_label"`
}

func (s *Server) activeEntitlements(orgID string) ([]Entitlement, error) {
	all, err := s.repo.ListEntitlements(orgID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := []Entitlement{}
	for _, e := range all {
		if !e.ValidFrom.After(now) && e.ValidUntil.After(now) {
			out = append(out, e)
		}
	}
	return out, nil
}

func (s *Server) effectiveTier(orgID string) (string, []Entitlement, error) {
	ents, err := s.activeEntitlements(orgID)
	if err != nil {
		return "", nil, err
	}
	t := workforce.TierFree
	for _, e := range ents {
		if tierRank[e.Tier] > tierRank[t] {
			t = e.Tier
		}
	}
	if ct := s.creditTier(orgID); tierRank[ct] > tierRank[t] { // phase 2: a credits plan grants its tier
		t = ct
	}
	return t, ents, nil
}

func (s *Server) subscriptionView(orgID string) (subscriptionView, error) {
	sub, err := s.repo.Subscription(orgID)
	if err != nil {
		return subscriptionView{}, err
	}
	t, ents, err := s.effectiveTier(orgID)
	if err != nil {
		return subscriptionView{}, err
	}
	v := subscriptionView{Status: "trial", Tier: t, Trial: sub, Entitlements: ents, TestMode: true,
		PaymentsLabel: "TEST MODE — no real payments are taken"}
	if len(ents) > 0 {
		v.Status = "active"
	}
	v.TrialLeft = sub.BundleLimit - sub.BundlesUsed
	if v.TrialLeft < 0 {
		v.TrialLeft = 0
	}
	return v, nil
}

// requireTier returns 402 {required_tier} when the org's entitlement is
// below the requested tier. Free is always allowed.
func (s *Server) requireTier(orgID, tier string) *apiError {
	if tier == workforce.TierFree {
		return nil
	}
	have, _, err := s.effectiveTier(orgID)
	if err != nil {
		return repoErr(err)
	}
	if tierRank[have] >= tierRank[tier] {
		return nil
	}
	return &apiError{Status: http.StatusPaymentRequired, Code: "payment_required",
		Msg:   fmt.Sprintf("the %s tier requires an active %s entitlement (current: %s)", tier, tier, have),
		Extra: map[string]any{"required_tier": tier, "current_tier": have}}
}

// ---------- checkout (TEST MODE) ----------

type checkoutReq struct {
	PlanID    string `json:"plan_id"`
	Tier      string `json:"tier"`
	Months    int    `json:"months"`
	Headcount int    `json:"headcount,omitempty"`
}

func (s *Server) handleCheckout(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if !s.cfg.TestModePayments {
		return errf(http.StatusServiceUnavailable, "payments_disabled", "payments are not enabled on this server (only TEST MODE checkout exists)")
	}
	var req checkoutReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	key := r.Header.Get("Idempotency-Key")
	if len(key) > 128 {
		return errf(http.StatusBadRequest, "invalid_idempotency_key", "Idempotency-Key too long")
	}
	for _, c := range key {
		if c < 0x21 || c > 0x7e {
			return errf(http.StatusBadRequest, "invalid_idempotency_key", "Idempotency-Key must be printable ASCII")
		}
	}
	p, ok := s.currentPlan(req.PlanID) // phase 2: published pricing applies to new checkouts
	if !ok {
		return errf(http.StatusUnprocessableEntity, "invalid_plan", "unknown plan_id %q", req.PlanID)
	}
	if req.Tier == "" {
		req.Tier = p.Tier
	}
	if req.Tier != p.Tier {
		return errf(http.StatusUnprocessableEntity, "invalid_tier", "plan %s is tier %s, not %q", p.ID, p.Tier, req.Tier)
	}
	if p.Tier == workforce.TierFree {
		return errf(http.StatusUnprocessableEntity, "invalid_plan", "the Starter plan is free; nothing to purchase")
	}
	if req.Months < 1 || req.Months > 36 {
		return errf(http.StatusUnprocessableEntity, "invalid_months", "months must be between 1 and 36")
	}
	if req.Headcount < 0 || req.Headcount > 1000000 {
		return errf(http.StatusUnprocessableEntity, "invalid_headcount", "headcount must be between 0 and 1000000")
	}
	// The billable headcount is computed here; a client value is accepted only
	// when it is higher (buying ahead of hiring), never to pay for fewer.
	hc, err := s.billableHeadcount(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	if req.Headcount > hc {
		hc = req.Headcount
	}
	if hc < 1 {
		hc = 1
	}
	fp, _ := json.Marshal(checkoutReq{PlanID: p.ID, Tier: req.Tier, Months: req.Months, Headcount: hc})
	reqHash := sha256Hex(fp)

	s.checkoutMu.Lock()
	defer s.checkoutMu.Unlock()
	if key != "" {
		if prev, err := s.repo.OrderByIdempotencyKey(a.Org.ID, key); err == nil {
			if prev.RequestHash != reqHash {
				return errf(http.StatusConflict, "idempotency_key_reused", "Idempotency-Key was used with a different request")
			}
			w.Header().Set("Idempotent-Replayed", "true")
			var ent Entitlement
			if ents, err := s.repo.ListEntitlements(a.Org.ID); err == nil {
				for _, x := range ents {
					if x.ID == prev.EntitlementID {
						ent = x
					}
				}
			}
			writeCheckout(w, http.StatusOK, prev, ent)
			return nil
		} else if !errors.Is(err, ErrNotFound) {
			return repoErr(err)
		}
	}
	unit, _ := parseMoney(p.PriceINRMonth)
	subtotal := unit * int64(hc) * int64(req.Months)
	gst := roundDiv(subtotal*18, 100)
	now := s.now()
	o := Order{
		ID: newID("ord_"), OrgID: a.Org.ID, PlanID: p.ID, Tier: p.Tier, Months: req.Months, Headcount: hc,
		Currency: "INR", UnitPrice: p.PriceINRMonth, Subtotal: fmtMoney(subtotal),
		GST:    GSTLine{Label: "GST 18% (illustrative — business to confirm)", Rate: "18", Amount: fmtMoney(gst)},
		Amount: fmtMoney(subtotal + gst), Status: "paid_test", TestMode: true,
		Label:     "TEST MODE — no real payment was taken; this invoice is not a tax invoice",
		PriceNote: priceNote, IdempotencyKey: key, RequestHash: reqHash, CreatedAt: now,
	}
	e := Entitlement{ID: newID("ent_"), OrgID: a.Org.ID, Tier: p.Tier, ValidFrom: now,
		ValidUntil: now.AddDate(0, req.Months, 0), OrderID: o.ID, TestMode: true}
	o.EntitlementID = e.ID
	o, err = s.repo.CreateOrder(o, e, func(seq int) string {
		return fmt.Sprintf("TEST-INV-%s-%06d", now.Format("200601"), seq)
	})
	if err != nil {
		return repoErr(err)
	}
	writeCheckout(w, http.StatusCreated, o, e)
	return nil
}

// billableHeadcount is the larger of the org's declared location headcounts
// and the most distinct employees in any one of its datasets.
func (s *Server) billableHeadcount(orgID string) (int, error) {
	locs, err := s.repo.ListLocations(orgID)
	if err != nil {
		return 0, err
	}
	declared := 0
	for _, l := range locs {
		declared += l.Headcount
	}
	ds, err := s.repo.ListDatasets(orgID)
	if err != nil {
		return 0, err
	}
	for _, d := range ds {
		if len(d.Employees) > declared {
			declared = len(d.Employees)
		}
	}
	return declared, nil
}

func writeCheckout(w http.ResponseWriter, status int, o Order, e Entitlement) {
	writeJSON(w, status, map[string]any{
		"id": o.ID, "amount": o.Amount, "status": o.Status, "test_mode": true, "invoice_number": o.InvoiceNumber,
		"order": o, "entitlement": e,
	})
}

func (s *Server) handleOrders(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	orders, err := s.repo.ListOrders(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"orders": orders, "test_mode": true})
	return nil
}
