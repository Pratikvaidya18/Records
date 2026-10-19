// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Credits (phase 2, workstream E; owner sitemap CL-BILL-01..07, CL-RUN-18,
// ADM-PRC-01..03). TEST MODE only: no real payment is ever taken.
//
// An org is on a credits plan once it subscribes to one (TEST-MODE
// checkout). From then on generating a register pack is credit-gated:
//
//	estimate  per item: ceil(weight × act multiplier × regime multiplier),
//	          weight = the format's own weight or the base per register
//	reserve   when the pack is created (402 insufficient_credits otherwise)
//	deduct    when an item is generated (included credits first)
//	release   the reservation of a failed, skipped or cancelled item
//	refund    deducted credits of a pack whose archive could not be built
//
// Each item is charged at most once, so a retried item is never charged
// twice. Orgs without a credits plan keep the plan entitlements and the trial
// download allowance exactly as before. The wallet and its ledger live in the
// administration state (store_admin.go).

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"interim-registers/workforce"
)

// ---------- configuration (part of the versioned pricing config) ----------

type creditPlan struct {
	ID              string `json:"id"`
	Name            string `json:"name"`
	Tier            string `json:"tier"` // validation tier the plan grants
	MonthlyPrice    string `json:"monthly_price"`
	IncludedCredits int    `json:"included_credits"` // per month
	MaxCompanies    int    `json:"max_companies"`
	MaxLocations    int    `json:"max_locations"`
	AutoGeneration  bool   `json:"auto_generation"`
	Exports         bool   `json:"exports"`
}

type creditSKU struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Credits     int    `json:"credits"`
	Price       string `json:"price"`
	GSTCategory string `json:"gst_category"`
}

type consumptionRules struct {
	BasePerRegister      float64            `json:"base_per_register"` // per register per location per period
	ActMultipliers       map[string]float64 `json:"act_multipliers"`
	FormatWeights        map[string]float64 `json:"format_weights"`
	LabourCodeMultiplier float64            `json:"labour_code_multiplier"`
	ReturnPerInstance    int                `json:"return_per_instance"`
}

func builtinCredits() ([]creditPlan, []creditSKU, consumptionRules) {
	return []creditPlan{
			{ID: "credits-starter", Name: "Credits Starter", Tier: workforce.TierBasic, MonthlyPrice: "2999.00", IncludedCredits: 100, MaxCompanies: 1, MaxLocations: 5, AutoGeneration: true, Exports: true},
			{ID: "credits-growth", Name: "Credits Growth", Tier: workforce.TierPremium, MonthlyPrice: "7999.00", IncludedCredits: 400, MaxCompanies: 3, MaxLocations: 25, AutoGeneration: true, Exports: true},
			{ID: "credits-enterprise", Name: "Credits Enterprise", Tier: workforce.TierPlatinum, MonthlyPrice: "19999.00", IncludedCredits: 1200, MaxCompanies: 10, MaxLocations: 100, AutoGeneration: true, Exports: true},
		}, []creditSKU{
			{ID: "cr-100", Name: "100 credits", Credits: 100, Price: "2500.00", GSTCategory: "SAC 998314 · GST 18%"},
			{ID: "cr-500", Name: "500 credits", Credits: 500, Price: "11000.00", GSTCategory: "SAC 998314 · GST 18%"},
			{ID: "cr-2000", Name: "2,000 credits", Credits: 2000, Price: "40000.00", GSTCategory: "SAC 998314 · GST 18%"},
		}, consumptionRules{BasePerRegister: 1, ActMultipliers: map[string]float64{"factories": 1.5, "clra": 1.5}, FormatWeights: map[string]float64{},
			LabourCodeMultiplier: 1, ReturnPerInstance: 2}
}

var (
	creditSKUIDRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,39}$`)
	creditActCodeRe = regexp.MustCompile(`^[a-z0-9_]{1,40}$`)
)

func validateCredits(c *pricingConfig, f map[string]string) {
	if len(c.CreditPlans) < 1 || len(c.CreditPlans) > 6 {
		f["credit_plans"] = "1 to 6 credit plans."
	}
	seen := map[string]bool{}
	for i := range c.CreditPlans {
		p := &c.CreditPlans[i]
		k := "credit_plans." + strconv.Itoa(i)
		if !creditSKUIDRe.MatchString(p.ID) || seen[p.ID] || contains(pricingPlanIDs, p.ID) {
			f[k+".id"] = "A unique id: lower-case letters, digits and dashes."
		}
		seen[p.ID] = true
		if n, ok := cleanText(p.Name, 40); !ok || len([]rune(n)) < 2 {
			f[k+".name"] = "2 to 40 characters."
		} else {
			p.Name = n
		}
		if !validTier(p.Tier) {
			f[k+".tier"] = "Choose free, basic, premium or platinum."
		}
		if v, err := parseMoney(p.MonthlyPrice); err != nil || v <= 0 || v > 100000000 {
			f[k+".monthly_price"] = "A monthly price above 0.00 (up to ₹10,00,000.00)."
		} else {
			p.MonthlyPrice = fmtMoney(v)
		}
		if p.IncludedCredits < 0 || p.IncludedCredits > 1000000 {
			f[k+".included_credits"] = "0 to 1,000,000 credits a month."
		}
		if p.MaxCompanies < 1 || p.MaxCompanies > 1000 || p.MaxLocations < 1 || p.MaxLocations > 100000 {
			f[k+".limits"] = "Companies 1–1,000 and locations 1–100,000."
		}
	}
	if len(c.SKUs) < 1 || len(c.SKUs) > 12 {
		f["skus"] = "1 to 12 credit packs."
	}
	for i := range c.SKUs {
		s := &c.SKUs[i]
		k := "skus." + strconv.Itoa(i)
		if !creditSKUIDRe.MatchString(s.ID) || seen[s.ID] {
			f[k+".id"] = "A unique id: lower-case letters, digits and dashes."
		}
		seen[s.ID] = true
		if n, ok := cleanText(s.Name, 40); !ok || len([]rune(n)) < 2 {
			f[k+".name"] = "2 to 40 characters."
		} else {
			s.Name = n
		}
		if s.Credits < 1 || s.Credits > 1000000 {
			f[k+".credits"] = "1 to 1,000,000 credits."
		}
		if v, err := parseMoney(s.Price); err != nil || v <= 0 || v > 100000000 {
			f[k+".price"] = "A price above 0.00."
		} else {
			s.Price = fmtMoney(v)
		}
		if g, ok := cleanText(s.GSTCategory, 60); !ok || g == "" {
			f[k+".gst_category"] = "Name the GST category (e.g. SAC 998314 · GST 18%)."
		} else {
			s.GSTCategory = g
		}
	}
	r := &c.Consumption
	if r.BasePerRegister < 0.1 || r.BasePerRegister > 100 {
		f["consumption.base_per_register"] = "0.1 to 100 credits."
	}
	if r.LabourCodeMultiplier < 0.1 || r.LabourCodeMultiplier > 10 {
		f["consumption.labour_code_multiplier"] = "0.1 to 10."
	}
	if r.ReturnPerInstance < 0 || r.ReturnPerInstance > 1000 {
		f["consumption.return_per_instance"] = "0 to 1,000 credits."
	}
	if len(r.ActMultipliers) > 60 || len(r.FormatWeights) > 3000 {
		f["consumption"] = "Too many multipliers or weights."
	}
	for k, v := range r.ActMultipliers {
		if !creditActCodeRe.MatchString(k) || v < 0.1 || v > 10 {
			f["consumption.act_multipliers."+k] = "An Act code with a multiplier of 0.1 to 10."
		}
	}
	for k, v := range r.FormatWeights {
		if len(k) < 2 || len(k) > 120 || strings.ContainsAny(k, " <>\"'") || v < 0 || v > 100 {
			f["consumption.format_weights."+k] = "A format id with a weight of 0 to 100 credits."
		}
	}
	if r.ActMultipliers == nil {
		r.ActMultipliers = map[string]float64{}
	}
	if r.FormatWeights == nil {
		r.FormatWeights = map[string]float64{}
	}
}

// creditsConfig is the published credit configuration (or the built-in one).
func (s *Server) creditsConfig() ([]creditPlan, []creditSKU, consumptionRules) {
	c, _ := s.activePricing()
	bp, bs, br := builtinCredits()
	if len(c.CreditPlans) == 0 {
		c.CreditPlans = bp
	}
	if len(c.SKUs) == 0 {
		c.SKUs = bs
	}
	if c.Consumption.BasePerRegister == 0 {
		c.Consumption = br
	}
	return c.CreditPlans, c.SKUs, c.Consumption
}

// creditItemCost is the credits one bundle item costs under rules r.
func creditItemCost(r consumptionRules, it BundleItem) int {
	w := r.BasePerRegister
	if fw, ok := r.FormatWeights[it.FormatID]; ok {
		w = fw
	}
	if m, ok := r.ActMultipliers[strings.ToLower(it.ActCode)]; ok {
		w *= m
	}
	if it.Regime == "labour_code" {
		w *= r.LabourCodeMultiplier
	}
	return int(math.Ceil(w - 1e-9))
}

// ---------- state ----------

// CreditSubscription is an org's credits plan for a purchased term. There is
// no automatic renewal: when the term ends, generation is blocked until the
// org renews (no unrequested recurring charge).
type CreditSubscription struct {
	OrgID           string     `json:"org_id"`
	PlanID          string     `json:"plan_id"`
	PlanName        string     `json:"plan_name"`
	Tier            string     `json:"tier"`
	IncludedMonthly int        `json:"included_monthly"`
	MaxCompanies    int        `json:"max_companies"`
	MaxLocations    int        `json:"max_locations"`
	StartedAt       time.Time  `json:"started_at"`
	EndsAt          time.Time  `json:"ends_at"`
	CancelledAt     *time.Time `json:"cancelled_at,omitempty"`
	InvoiceID       string     `json:"invoice_id"`
}

func (c CreditSubscription) active(now time.Time) bool {
	return c.CancelledAt == nil && !now.Before(c.StartedAt) && now.Before(c.EndsAt)
}

// Wallet is an org's credits. Available = Included + Purchased - Reserved.
type Wallet struct {
	OrgID          string    `json:"org_id"`
	Included       int       `json:"included"`        // this month's included credits remaining
	IncludedPeriod string    `json:"included_period"` // YYYY-MM the included credits belong to
	Purchased      int       `json:"purchased"`
	Reserved       int       `json:"reserved"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (w Wallet) available() int { return w.Included + w.Purchased - w.Reserved }

// CreditTxn is one ledger line. Credits is the change to the balance
// (purchase/grant positive, deduct negative); reserve/release change
// Reserved only.
type CreditTxn struct {
	ID        string    `json:"id"`
	OrgID     string    `json:"org_id"`
	At        time.Time `json:"at"`
	Type      string    `json:"type"` // grant | purchase | reserve | deduct | release | refund | expire
	Credits   int       `json:"credits"`
	Items     int       `json:"items,omitempty"`
	BundleID  string    `json:"bundle_id,omitempty"`
	ReturnID  string    `json:"return_id,omitempty"`
	InvoiceID string    `json:"invoice_id,omitempty"`
	Period    string    `json:"period,omitempty"`
	Note      string    `json:"note,omitempty"`
	By        string    `json:"by,omitempty"`
	Available int       `json:"available_after"`
}

// Reservation tracks one pack's credits per item so each is charged once.
type Reservation struct {
	BundleID string         `json:"bundle_id"`
	OrgID    string         `json:"org_id"`
	Period   string         `json:"period"`
	Cost     map[int]int    `json:"cost"`  // item n → credits
	State    map[int]string `json:"state"` // item n → reserved | charged | released | refunded
	Created  time.Time      `json:"created_at"`
}

type creditState struct {
	Subs         map[string]CreditSubscription `json:"subs"`
	Wallets      map[string]Wallet             `json:"wallets"`
	Ledger       map[string][]CreditTxn        `json:"ledger"`
	Reservations map[string]Reservation        `json:"reservations"` // bundle id
	Invoices     map[string][]CreditInvoice    `json:"invoices"`     // org id
	InvoiceSeq   int                           `json:"invoice_seq"`
	Settings     map[string]BillingSettings    `json:"settings"`
	Queries      map[string][]BillingQuery     `json:"queries"`
	Idempotency  map[string]string             `json:"idempotency"` // org|key → invoice id
	ReturnCharge map[string]bool               `json:"return_charges"`
}

func (c *creditState) fill() {
	if c.Subs == nil {
		c.Subs = map[string]CreditSubscription{}
	}
	if c.Wallets == nil {
		c.Wallets = map[string]Wallet{}
	}
	if c.Ledger == nil {
		c.Ledger = map[string][]CreditTxn{}
	}
	if c.Reservations == nil {
		c.Reservations = map[string]Reservation{}
	}
	if c.Invoices == nil {
		c.Invoices = map[string][]CreditInvoice{}
	}
	if c.Settings == nil {
		c.Settings = map[string]BillingSettings{}
	}
	if c.Queries == nil {
		c.Queries = map[string][]BillingQuery{}
	}
	if c.Idempotency == nil {
		c.Idempotency = map[string]string{}
	}
	if c.ReturnCharge == nil {
		c.ReturnCharge = map[string]bool{}
	}
}

const creditMaxLedger = 2000

func (c *creditState) post(t CreditTxn) {
	t.ID = newID("ctx_")
	t.Available = c.Wallets[t.OrgID].available()
	l := append(c.Ledger[t.OrgID], t)
	if len(l) > creditMaxLedger {
		l = l[len(l)-creditMaxLedger:]
	}
	c.Ledger[t.OrgID] = l
}

// refreshIncluded grants this month's included credits of an active
// subscription (unused included credits of a past month expire).
func (c *creditState) refreshIncluded(orgID string, now time.Time) {
	sub, ok := c.Subs[orgID]
	w := c.Wallets[orgID]
	w.OrgID = orgID
	period := now.Format("2006-01")
	if w.IncludedPeriod == period {
		return
	}
	if w.Included > 0 {
		left := w.Included
		w.Included = 0
		c.Wallets[orgID] = w
		c.post(CreditTxn{OrgID: orgID, At: now, Type: "expire", Credits: -left, Period: w.IncludedPeriod, Note: "unused included credits of the month expired"})
	}
	w.IncludedPeriod = period
	if ok && sub.active(now) {
		w.Included = sub.IncludedMonthly
	}
	w.UpdatedAt = now
	c.Wallets[orgID] = w
	if ok && sub.active(now) && sub.IncludedMonthly > 0 {
		c.post(CreditTxn{OrgID: orgID, At: now, Type: "grant", Credits: sub.IncludedMonthly, Period: period, Note: "included credits of " + sub.PlanName})
	}
}

// ---------- server helpers ----------

// creditSub returns the org's credits subscription (ok false: not on credits).
func (s *Server) creditSub(orgID string) (CreditSubscription, bool) {
	var sub CreditSubscription
	var ok bool
	_ = s.repo.AdminRead(func(st *adminState) { sub, ok = st.Credits.Subs[orgID] })
	return sub, ok
}

// creditsMode reports whether pack generation is credit-gated for the org.
func (s *Server) creditsMode(orgID string) bool { _, ok := s.creditSub(orgID); return ok }

// creditTier is the validation tier an active credits plan grants ("" none).
func (s *Server) creditTier(orgID string) string {
	if sub, ok := s.creditSub(orgID); ok && sub.active(s.now()) {
		return sub.Tier
	}
	return ""
}

func creditErrInsufficient(required, available int) *apiError {
	return &apiError{Status: http.StatusPaymentRequired, Code: "insufficient_credits",
		Msg:   fmt.Sprintf("this needs %d credits and %d are available; buy credits to continue", required, available),
		Extra: map[string]any{"required": required, "available": available, "checkout": "/records/workspace/billing/checkout"}}
}

var creditErrSubInactive = &apiError{Status: http.StatusPaymentRequired, Code: "subscription_inactive",
	Msg: "Subscription inactive. You can view scope but cannot generate outputs."}

// estimateBundle prices the items of b.
func (s *Server) estimateBundle(b Bundle) (int, map[int]int) {
	_, _, rules := s.creditsConfig()
	cost := map[int]int{}
	total := 0
	for _, it := range b.Items {
		c := creditItemCost(rules, it)
		cost[it.N] = c
		total += c
	}
	return total, cost
}

// reserveCredits reserves a new pack's credits (credits orgs only).
func (s *Server) reserveCredits(a *authCtx, b Bundle) *apiError {
	if !s.creditsMode(b.OrgID) {
		return nil
	}
	total, cost := s.estimateBundle(b)
	now := s.now()
	var aerr *apiError
	err := s.repo.AdminMutate(func(st *adminState) error {
		c := &st.Credits
		sub := c.Subs[b.OrgID]
		if !sub.active(now) {
			aerr = creditErrSubInactive
			return errNoChange
		}
		c.refreshIncluded(b.OrgID, now)
		w := c.Wallets[b.OrgID]
		if w.available() < total {
			aerr = creditErrInsufficient(total, w.available())
			return errNoChange
		}
		w.Reserved += total
		w.UpdatedAt = now
		c.Wallets[b.OrgID] = w
		state := map[int]string{}
		for n := range cost {
			state[n] = "reserved"
		}
		c.Reservations[b.ID] = Reservation{BundleID: b.ID, OrgID: b.OrgID, Period: b.Request.PeriodFrom, Cost: cost, State: state, Created: now}
		c.post(CreditTxn{OrgID: b.OrgID, At: now, Type: "reserve", Credits: total, Items: len(cost), BundleID: b.ID, Period: b.Request.PeriodFrom, By: a.User.Email})
		return nil
	})
	if aerr != nil {
		s.notify(b.OrgID, "billing", "Pack not generated: "+aerr.Msg, "", "/records/workspace/billing/wallet")
		return aerr
	}
	return repoErr(err)
}

// rereserve reserves credits again for items an operator retries.
func (s *Server) rereserve(b Bundle, ns []int) *apiError {
	if !s.creditsMode(b.OrgID) {
		return nil
	}
	now := s.now()
	var aerr *apiError
	err := s.repo.AdminMutate(func(st *adminState) error {
		c := &st.Credits
		r, ok := c.Reservations[b.ID]
		if !ok {
			return nil // created before credits: free
		}
		need := 0
		for _, n := range ns {
			if r.State[n] == "released" {
				need += r.Cost[n]
			}
		}
		c.refreshIncluded(b.OrgID, now)
		w := c.Wallets[b.OrgID]
		if w.available() < need {
			aerr = creditErrInsufficient(need, w.available())
			return errNoChange
		}
		for _, n := range ns {
			if r.State[n] == "released" {
				r.State[n] = "reserved"
			}
		}
		w.Reserved += need
		c.Wallets[b.OrgID] = w
		c.Reservations[b.ID] = r
		if need > 0 {
			c.post(CreditTxn{OrgID: b.OrgID, At: now, Type: "reserve", Credits: need, Items: len(ns), BundleID: b.ID, Period: r.Period, Note: "retry"})
		}
		return nil
	})
	if aerr != nil {
		return aerr
	}
	return repoErr(err)
}

// settleCredits charges generated items, releases failed or cancelled ones
// and refunds a pack whose archive failed. Safe to call repeatedly.
func (s *Server) settleCredits(orgID, bundleID string) {
	b, err := s.repo.Bundle(orgID, bundleID)
	if err != nil {
		return
	}
	now := s.now()
	_ = s.repo.AdminMutate(func(st *adminState) error {
		c := &st.Credits
		r, ok := c.Reservations[bundleID]
		if !ok {
			return errNoChange
		}
		archiveFailed := b.Status == "failed" && b.ZipSHA256 == "" && b.Done > 0
		var charged, released, refunded, nc, nr, nf int
		w := c.Wallets[orgID]
		for _, it := range b.Items {
			cost := r.Cost[it.N]
			switch {
			case r.State[it.N] == "reserved" && it.Status == "done":
				w.Reserved -= cost
				take := cost
				if w.Included >= take {
					w.Included -= take
				} else {
					take -= w.Included
					w.Included = 0
					w.Purchased -= take
				}
				r.State[it.N] = "charged"
				charged += cost
				nc++
			case r.State[it.N] == "reserved" && (it.Status == "failed" || it.Status == "cancelled"):
				w.Reserved -= cost
				r.State[it.N] = "released"
				released += cost
				nr++
			}
			if archiveFailed && r.State[it.N] == "charged" {
				w.Purchased += cost
				r.State[it.N] = "refunded"
				refunded += cost
				nf++
			}
		}
		if w.Reserved < 0 {
			w.Reserved = 0
		}
		w.UpdatedAt = now
		c.Wallets[orgID] = w
		c.Reservations[bundleID] = r
		if charged > 0 {
			c.post(CreditTxn{OrgID: orgID, At: now, Type: "deduct", Credits: -charged, Items: nc, BundleID: bundleID, Period: r.Period, Note: "registers generated"})
		}
		if released > 0 {
			c.post(CreditTxn{OrgID: orgID, At: now, Type: "release", Credits: released, Items: nr, BundleID: bundleID, Period: r.Period, Note: "failed, skipped or cancelled registers are not charged"})
		}
		if refunded > 0 {
			c.post(CreditTxn{OrgID: orgID, At: now, Type: "refund", Credits: refunded, Items: nf, BundleID: bundleID, Period: r.Period, Note: "the pack archive could not be built"})
		}
		if charged+released+refunded == 0 {
			return errNoChange
		}
		return nil
	})
}

// settleStale settles packs left unsettled (e.g. interrupted by a restart).
func (s *Server) settleStale(orgID string) {
	var ids []string
	_ = s.repo.AdminRead(func(st *adminState) {
		for id, r := range st.Credits.Reservations {
			if orgID != "" && r.OrgID != orgID {
				continue
			}
			for _, v := range r.State {
				if v == "reserved" {
					ids = append(ids, id+"|"+r.OrgID)
					break
				}
			}
		}
	})
	for _, x := range ids {
		id, org, _ := strings.Cut(x, "|")
		if b, err := s.repo.Bundle(org, id); err == nil && contains(opsTerminalBundle, b.Status) {
			s.settleCredits(org, id)
		} else if errors.Is(err, ErrNotFound) {
			s.releaseMissing(org, id)
		}
	}
}

// releaseMissing releases the reservation of a pack that no longer exists.
func (s *Server) releaseMissing(orgID, bundleID string) {
	now := s.now()
	_ = s.repo.AdminMutate(func(st *adminState) error {
		c := &st.Credits
		r, ok := c.Reservations[bundleID]
		if !ok {
			return errNoChange
		}
		n, sum := 0, 0
		for k, v := range r.State {
			if v == "reserved" {
				r.State[k] = "released"
				sum += r.Cost[k]
				n++
			}
		}
		w := c.Wallets[orgID]
		w.Reserved -= sum
		if w.Reserved < 0 {
			w.Reserved = 0
		}
		c.Wallets[orgID] = w
		c.Reservations[bundleID] = r
		c.post(CreditTxn{OrgID: orgID, At: now, Type: "release", Credits: sum, Items: n, BundleID: bundleID, Note: "pack removed before it finished"})
		return nil
	})
}

// onBundleFinished settles credits and notifies the org (bundles.go).
func (s *Server) onBundleFinished(b Bundle) {
	s.settleCredits(b.OrgID, b.ID)
	x, err := s.repo.Bundle(b.OrgID, b.ID)
	if err != nil {
		return
	}
	title := fmt.Sprintf("Register pack ready: %d of %d registers generated", x.Done, x.Total)
	switch x.Status {
	case "partial":
		title = fmt.Sprintf("Register pack partly generated: %d generated, %d failed", x.Done, x.Failed)
	case "failed":
		title = "Register pack failed: no registers generated"
	case "cancelled":
		title = "Register pack cancelled by operations"
	}
	s.notify(b.OrgID, "system", title, x.Request.PeriodFrom+" to "+x.Request.PeriodTo, "/records/workspace/runs/"+x.ID+"/preview")
	if w, ok := s.wallet(b.OrgID); ok {
		if sub, on := s.creditSub(b.OrgID); on && w.available() < max(10, sub.IncludedMonthly/10) {
			s.notify(b.OrgID, "billing", fmt.Sprintf("Credits running low: %d available", w.available()), "", "/records/workspace/billing/wallet")
		}
	}
}

// returnCreditGate checks and returnCharge deducts credits for a generated
// return file (credits orgs only; each generation is charged once).
func (s *Server) returnCreditGate(a *authCtx) *apiError {
	if !s.creditsMode(a.Org.ID) {
		return nil
	}
	sub, _ := s.creditSub(a.Org.ID)
	if !sub.active(s.now()) {
		return creditErrSubInactive
	}
	_, _, rules := s.creditsConfig()
	w, _ := s.wallet(a.Org.ID)
	if w.available() < rules.ReturnPerInstance {
		return creditErrInsufficient(rules.ReturnPerInstance, w.available())
	}
	return nil
}

func (s *Server) returnCharge(a *authCtx, retID, genID string) {
	if !s.creditsMode(a.Org.ID) {
		return
	}
	_, _, rules := s.creditsConfig()
	now := s.now()
	_ = s.repo.AdminMutate(func(st *adminState) error {
		c := &st.Credits
		key := a.Org.ID + "|" + genID
		if c.ReturnCharge[key] || rules.ReturnPerInstance == 0 {
			return errNoChange
		}
		c.ReturnCharge[key] = true
		c.refreshIncluded(a.Org.ID, now)
		w := c.Wallets[a.Org.ID]
		take := rules.ReturnPerInstance
		if w.Included >= take {
			w.Included -= take
		} else {
			w.Purchased -= take - w.Included
			w.Included = 0
		}
		c.Wallets[a.Org.ID] = w
		c.post(CreditTxn{OrgID: a.Org.ID, At: now, Type: "deduct", Credits: -rules.ReturnPerInstance, Items: 1, ReturnID: retID, Note: "return file generated", By: a.User.Email})
		return nil
	})
}

// wallet returns the org's wallet with this month's included credits.
func (s *Server) wallet(orgID string) (Wallet, bool) {
	if s.creditsMode(orgID) {
		var need bool
		now := s.now()
		_ = s.repo.AdminRead(func(st *adminState) { need = st.Credits.Wallets[orgID].IncludedPeriod != now.Format("2006-01") })
		if need {
			_ = s.repo.AdminMutate(func(st *adminState) error { st.Credits.refreshIncluded(orgID, now); return nil })
		}
	}
	var w Wallet
	var ok bool
	_ = s.repo.AdminRead(func(st *adminState) { w, ok = st.Credits.Wallets[orgID] })
	w.OrgID = orgID
	return w, ok
}

// ---------- handlers: wallet, estimate, usage ----------

func (s *Server) walletView(orgID string) map[string]any {
	s.settleStale(orgID)
	w, _ := s.wallet(orgID)
	sub, on := s.creditSub(orgID)
	plans, skus, rules := s.creditsConfig()
	out := map[string]any{"credits_mode": on, "wallet": w, "available": w.available(), "test_mode": true, "skus": skus, "credit_plans": plans,
		"rules": rules, "microcopy": "Credits deduct only on successful generation.",
		"expiry": "Included credits are for the calendar month and expire at its end; purchased credits do not expire in this build."}
	if on {
		out["subscription"] = sub
		out["subscription_active"] = sub.active(s.now())
	}
	return out
}

// GET /billing/wallet
func (s *Server) handleWallet(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	writeJSON(w, http.StatusOK, s.walletView(a.Org.ID))
	return nil
}

// POST /billing/credits/estimate {dataset_id, period_from, period_to, ...}
// prices a pack before it is created (CL-RUN-18). Nothing is stored.
func (s *Server) handleCreditEstimate(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req workforce.BundleRequest
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	_, locs, e := s.checkBundleRequest(a, &req)
	if e != nil {
		return e
	}
	apps, e := s.resolve(locs, req)
	if e != nil {
		return e
	}
	b := Bundle{OrgID: a.Org.ID}
	for _, ap := range apps {
		if ap.State != "applicable" {
			continue
		}
		entry, ok := s.lib.Get(ap.FormatID)
		if !ok {
			continue
		}
		b.Items = append(b.Items, BundleItem{N: len(b.Items) + 1, FormatID: ap.FormatID, ActCode: entry.ActCode, Regime: s.comp.Regime(ap.Period)})
	}
	total, cost := s.estimateBundle(b)
	byAct := map[string]int{}
	for _, it := range b.Items {
		byAct[strings.ToUpper(it.ActCode)] += cost[it.N]
	}
	view := s.walletView(a.Org.ID)
	view["registers"], view["required"], view["by_act"] = len(b.Items), total, byAct
	if mode, _ := view["credits_mode"].(bool); mode {
		view["sufficient"] = view["available"].(int) >= total && view["subscription_active"] == true
	} else {
		view["sufficient"] = true
		view["note"] = "This organisation is not on a credits plan: generation is not credit-gated (plan entitlement and trial allowance apply)."
	}
	writeJSON(w, http.StatusOK, view)
	return nil
}

// GET /billing/usage?type=&from=&to= (CL-BILL-03)
func (s *Server) handleUsage(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	q := r.URL.Query()
	typ := q.Get("type")
	if typ != "" && !contains([]string{"grant", "purchase", "reserve", "deduct", "release", "refund", "expire"}, typ) {
		return errf(http.StatusBadRequest, "invalid_type", "unknown transaction type")
	}
	from, to := q.Get("from"), q.Get("to")
	if (from != "" && !validPeriod(from)) || (to != "" && !validPeriod(to)) {
		return errf(http.StatusBadRequest, "invalid_period", "periods are YYYY-MM")
	}
	s.settleStale(a.Org.ID)
	var ledger []CreditTxn
	var invoices []CreditInvoice
	_ = s.repo.AdminRead(func(st *adminState) {
		ledger = st.Credits.Ledger[a.Org.ID]
		invoices = st.Credits.Invoices[a.Org.ID]
	})
	txns := []CreditTxn{}
	for i := len(ledger) - 1; i >= 0; i-- {
		t := ledger[i]
		p := t.Period
		if p == "" {
			p = t.At.Format("2006-01")
		}
		if (typ != "" && t.Type != typ) || (from != "" && p < from) || (to != "" && p > to) {
			continue
		}
		txns = append(txns, t)
	}
	// one row per pack
	type packRow struct {
		BundleID  string    `json:"bundle_id"`
		Period    string    `json:"period"`
		At        time.Time `json:"at"`
		Attempted int       `json:"registers_attempted"`
		Generated int       `json:"registers_generated"`
		Skipped   int       `json:"registers_skipped"`
		Reserved  int       `json:"credits_reserved"`
		Deducted  int       `json:"credits_deducted"`
		Released  int       `json:"credits_released"`
		Refunded  int       `json:"credits_refunded"`
	}
	rows := map[string]*packRow{}
	var order []string
	for _, t := range ledger {
		if t.BundleID == "" {
			continue
		}
		p := rows[t.BundleID]
		if p == nil {
			p = &packRow{BundleID: t.BundleID, Period: t.Period, At: t.At}
			rows[t.BundleID] = p
			order = append(order, t.BundleID)
		}
		switch t.Type {
		case "reserve":
			p.Reserved += t.Credits
		case "deduct":
			p.Deducted += -t.Credits
		case "release":
			p.Released += t.Credits
		case "refund":
			p.Refunded += t.Credits
		}
	}
	packs := []packRow{}
	for i := len(order) - 1; i >= 0; i-- {
		p := rows[order[i]]
		if (from != "" && p.Period < from) || (to != "" && p.Period > to) {
			continue
		}
		if b, err := s.repo.Bundle(a.Org.ID, p.BundleID); err == nil {
			p.Attempted, p.Generated = b.Total, b.Done
			p.Skipped = b.Total - b.Done + len(b.Skipped)
		}
		packs = append(packs, *p)
	}
	inv := map[string]string{}
	for _, x := range invoices {
		inv[x.ID] = x.Number
	}
	writeJSON(w, http.StatusOK, map[string]any{"transactions": txns, "packs": packs, "invoice_numbers": inv,
		"microcopy": "Reserved credits release automatically if a job fails."})
	return nil
}

// ---------- billing settings (CL-BILL-07) ----------

type BillingContact struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

type PurchaseOrder struct {
	Number      string `json:"number"`
	Description string `json:"description,omitempty"`
	ValidUntil  string `json:"valid_until,omitempty"`
	AmountLimit string `json:"amount_limit,omitempty"`
}

type CostCentre struct {
	Code string `json:"code"`
	Name string `json:"name"`
}

type BillingSettings struct {
	OrgID             string           `json:"org_id"`
	LegalName         string           `json:"legal_name"`
	GSTIN             string           `json:"gstin"`
	BillingAddress    string           `json:"billing_address"`
	Contacts          []BillingContact `json:"contacts"`
	PurchaseOrders    []PurchaseOrder  `json:"purchase_orders"`
	CostCentres       []CostCentre     `json:"cost_centres"`
	DefaultPO         string           `json:"default_po,omitempty"`
	DefaultCostCentre string           `json:"default_cost_centre,omitempty"`
	UpdatedBy         string           `json:"updated_by,omitempty"`
	UpdatedAt         time.Time        `json:"updated_at"`
}

var (
	invoiceGSTINRe      = regexp.MustCompile(`^[0-9]{2}[A-Z]{5}[0-9]{4}[A-Z][1-9A-Z]Z[0-9A-Z]$`)
	billingPORe         = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9/_.-]{0,39}$`)
	billingCCCodeRe     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,19}$`)
	billingContactRoles = []string{"billing", "finance", "approver", "other"}
)

func (s *Server) billingSettings(orgID string) BillingSettings {
	bs := BillingSettings{OrgID: orgID, Contacts: []BillingContact{}, PurchaseOrders: []PurchaseOrder{}, CostCentres: []CostCentre{}}
	_ = s.repo.AdminRead(func(st *adminState) {
		if x, ok := st.Credits.Settings[orgID]; ok {
			bs = x
		}
	})
	return bs
}

// GET /billing/settings
func (s *Server) handleGetBillingSettings(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	bs := s.billingSettings(a.Org.ID)
	if bs.LegalName == "" {
		bs.LegalName = a.Org.Name
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": bs, "note": "Synthetic data only. No email is sent to billing contacts in this build."})
	return nil
}

// PUT /billing/settings
func (s *Server) handlePutBillingSettings(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in BillingSettings
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	f := map[string]string{}
	var ok bool
	if in.LegalName, ok = cleanText(in.LegalName, 160); !ok || in.LegalName == "" {
		f["legal_name"] = "The legal name on invoices (up to 160 characters)."
	}
	in.GSTIN = strings.ToUpper(strings.TrimSpace(in.GSTIN))
	if in.GSTIN != "" && !invoiceGSTINRe.MatchString(in.GSTIN) {
		f["gstin"] = "A 15-character GSTIN, e.g. 29ABCDE1234F1Z5 (synthetic)."
	}
	addr := strings.ReplaceAll(in.BillingAddress, "\r\n", "\n")
	if len([]rune(addr)) > 400 || strings.ContainsAny(addr, "<>\x00") {
		f["billing_address"] = "Up to 400 characters."
	}
	in.BillingAddress = strings.TrimSpace(addr)
	if len(in.Contacts) > 10 {
		f["contacts"] = "Up to 10 contacts."
	}
	for i := range in.Contacts {
		c := &in.Contacts[i]
		n, ok1 := cleanText(c.Name, 80)
		em, ok2 := normaliseEmail(c.Email)
		if !ok1 || n == "" || !ok2 || !contains(billingContactRoles, c.Role) {
			f["contacts."+strconv.Itoa(i)] = "Name, a valid email and a role (billing, finance, approver or other)."
		}
		c.Name, c.Email = n, em
	}
	if len(in.PurchaseOrders) > 20 {
		f["purchase_orders"] = "Up to 20 purchase orders."
	}
	seenPO := map[string]bool{}
	for i := range in.PurchaseOrders {
		p := &in.PurchaseOrders[i]
		p.Number = strings.TrimSpace(p.Number)
		d, okd := cleanText(p.Description, 120)
		bad := !billingPORe.MatchString(p.Number) || seenPO[p.Number] || !okd || (p.ValidUntil != "" && !validDate(p.ValidUntil))
		if p.AmountLimit != "" {
			if v, err := parseMoney(p.AmountLimit); err != nil || v <= 0 {
				bad = true
			} else {
				p.AmountLimit = fmtMoney(v)
			}
		}
		if bad {
			f["purchase_orders."+strconv.Itoa(i)] = "A unique PO number (letters, digits, / _ . -), optional description, valid-until date and amount limit."
		}
		seenPO[p.Number] = true
		p.Description = d
	}
	if len(in.CostCentres) > 50 {
		f["cost_centres"] = "Up to 50 cost centres."
	}
	seenCC := map[string]bool{}
	for i := range in.CostCentres {
		c := &in.CostCentres[i]
		n, okn := cleanText(c.Name, 80)
		if !billingCCCodeRe.MatchString(c.Code) || seenCC[c.Code] || !okn || n == "" {
			f["cost_centres."+strconv.Itoa(i)] = "A unique code and a name."
		}
		seenCC[c.Code] = true
		c.Name = n
	}
	if in.DefaultPO != "" && !seenPO[in.DefaultPO] {
		f["default_po"] = "Choose one of the purchase orders."
	}
	if in.DefaultCostCentre != "" && !seenCC[in.DefaultCostCentre] {
		f["default_cost_centre"] = "Choose one of the cost centres."
	}
	if len(f) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "check the highlighted fields", Extra: map[string]any{"fields": f}}
	}
	in.OrgID, in.UpdatedBy, in.UpdatedAt = a.Org.ID, a.User.Email, s.now()
	if in.Contacts == nil {
		in.Contacts = []BillingContact{}
	}
	if in.PurchaseOrders == nil {
		in.PurchaseOrders = []PurchaseOrder{}
	}
	if in.CostCentres == nil {
		in.CostCentres = []CostCentre{}
	}
	if err := s.repo.AdminMutate(func(st *adminState) error { st.Credits.Settings[a.Org.ID] = in; return nil }); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"settings": in})
	return nil
}

// ---------- billing queries (raised from invoices; ops billing queue) ----------

type BillingQuery struct {
	ID        string    `json:"id"`
	OrgID     string    `json:"org_id"`
	InvoiceID string    `json:"invoice_id,omitempty"`
	Subject   string    `json:"subject"`
	Message   string    `json:"message"`
	Status    string    `json:"status"` // open | answered | closed
	CreatedBy string    `json:"created_by"`
	CreatedAt time.Time `json:"created_at"`
}

// POST /billing/queries {invoice_id?, subject, message}
func (s *Server) handleCreateBillingQuery(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var in struct {
		InvoiceID string `json:"invoice_id"`
		Subject   string `json:"subject"`
		Message   string `json:"message"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	subj, ok1 := cleanText(in.Subject, 120)
	msg := strings.TrimSpace(in.Message)
	if !ok1 || len(subj) < 3 || len([]rune(msg)) < 5 || len([]rune(msg)) > 2000 || strings.ContainsRune(msg, 0) {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "a subject and a message are required",
			Extra: map[string]any{"fields": map[string]string{"subject": "3 to 120 characters.", "message": "5 to 2,000 characters."}}}
	}
	q := BillingQuery{ID: newID("bq_"), OrgID: a.Org.ID, InvoiceID: in.InvoiceID, Subject: subj, Message: msg, Status: "open", CreatedBy: a.User.Email, CreatedAt: s.now()}
	if err := s.repo.AdminMutate(func(st *adminState) error {
		st.Credits.Queries[a.Org.ID] = append(st.Credits.Queries[a.Org.ID], q)
		return nil
	}); err != nil {
		return repoErr(err)
	}
	s.notify(a.Org.ID, "billing", "Billing query raised: "+subj, "The billing team sees it in its queue. No email is sent in this build.", "/records/workspace/billing/invoices")
	writeJSON(w, http.StatusCreated, q)
	return nil
}

// GET /billing/queries
func (s *Server) handleListBillingQueries(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	out := []BillingQuery{}
	_ = s.repo.AdminRead(func(st *adminState) {
		for org, qs := range st.Credits.Queries {
			if org == a.Org.ID || (a.Org.Kind == "platform" && a.Grant == nil && a.can("billing.manage_platform")) {
				out = append(out, qs...)
			}
		}
	})
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}
