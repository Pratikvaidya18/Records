// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Pricing and entitlement configuration (phase 2, workstream E; ADM02).
//
// A pricing configuration names, for each of the four plans, its display
// name, the validation tier it grants, the illustrative price per employee
// per month and its marketing lines, plus the trial download allowance of new
// accounts. It is versioned (admin_config.go). Publishing changes what new
// checkouts and new registrations get; existing orders keep their recorded
// unit price, existing entitlements keep their tier and dates, and existing
// trial allowances are not changed. Payments stay in TEST MODE.

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"interim-registers/workforce"
)

type pricingPlan struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Tier          string   `json:"tier"`
	PriceINRMonth string   `json:"price_inr_month"`
	Includes      []string `json:"includes"`
}

type pricingConfig struct {
	TrialDownloads int           `json:"trial_downloads"`
	Plans          []pricingPlan `json:"plans"`
	// Credits (ADM-PRC-01..03, admin_credits.go): plans with included
	// monthly credits, credit packs (SKUs) and consumption rules.
	CreditPlans []creditPlan     `json:"credit_plans"`
	SKUs        []creditSKU      `json:"skus"`
	Consumption consumptionRules `json:"consumption"`
}

var pricingPlanIDs = []string{"starter", "basic", "premium", "platinum"}

const pricingMaxPricePaise = 1000000 // ₹10,000.00 per employee per month

func builtinPricing() pricingConfig {
	c := pricingConfig{TrialDownloads: trialBundleCap}
	for _, p := range plans {
		c.Plans = append(c.Plans, pricingPlan{ID: p.ID, Name: p.Name, Tier: p.Tier, PriceINRMonth: p.PriceINRMonth, Includes: append([]string(nil), p.Includes...)})
	}
	c.CreditPlans, c.SKUs, c.Consumption = builtinCredits()
	return c
}

func validatePricing(raw json.RawMessage) (json.RawMessage, map[string]string) {
	var c pricingConfig
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return nil, map[string]string{"data": "Send {trial_downloads, plans:[{id, name, tier, price_inr_month, includes}]}."}
	}
	f := map[string]string{}
	if c.TrialDownloads < 0 || c.TrialDownloads > 50 {
		f["trial_downloads"] = "Between 0 and 50 downloads."
	}
	if len(c.Plans) != len(pricingPlanIDs) {
		f["plans"] = "Exactly four plans: starter, basic, premium and platinum."
		return nil, f
	}
	seenID, seenTier, seenName := map[string]bool{}, map[string]bool{}, map[string]bool{}
	type ranked struct {
		id    string
		rank  int
		paise int64
	}
	var rs []ranked
	for i := range c.Plans {
		p := &c.Plans[i]
		k := "plans." + strconv.Itoa(i)
		if !contains(pricingPlanIDs, p.ID) || seenID[p.ID] {
			f[k+".id"] = "Unknown or repeated plan id."
			continue
		}
		seenID[p.ID] = true
		k = "plans." + p.ID
		name, ok := cleanText(p.Name, 40)
		if !ok || len([]rune(name)) < 2 {
			f[k+".name"] = "2 to 40 characters."
		} else if seenName[strings.ToLower(name)] {
			f[k+".name"] = "Each plan needs its own name."
		}
		seenName[strings.ToLower(name)] = true
		p.Name = name
		if !validTier(p.Tier) {
			f[k+".tier"] = "Choose free, basic, premium or platinum."
		} else if seenTier[p.Tier] {
			f[k+".tier"] = "Each tier is offered by exactly one plan."
		}
		seenTier[p.Tier] = true
		paise, err := parseMoney(p.PriceINRMonth)
		switch {
		case err != nil || paise < 0:
			f[k+".price_inr_month"] = "A price in rupees with up to 2 decimals, e.g. 20.00."
		case paise > pricingMaxPricePaise:
			f[k+".price_inr_month"] = "At most ₹10,000.00 per employee per month."
		case p.Tier == workforce.TierFree && paise != 0:
			f[k+".price_inr_month"] = "The free tier costs 0.00: mandatory checks are never charged."
		case p.Tier != workforce.TierFree && paise == 0:
			f[k+".price_inr_month"] = "A paid tier needs a price above 0.00."
		default:
			p.PriceINRMonth = fmtMoney(paise)
		}
		if len(p.Includes) < 1 || len(p.Includes) > 8 {
			f[k+".includes"] = "1 to 8 lines."
		}
		for j, line := range p.Includes {
			l, ok := cleanText(line, 160)
			if !ok || l == "" || cmsHTMLLikeRe.MatchString(l) {
				f[k+".includes"] = fmt.Sprintf("Line %d: plain text up to 160 characters.", j+1)
			}
			p.Includes[j] = l
		}
		rs = append(rs, ranked{p.ID, tierRank[p.Tier], paise})
	}
	if len(f) == 0 {
		for _, a := range rs {
			for _, b := range rs {
				if a.rank < b.rank && a.paise > b.paise {
					f["plans."+b.id+".price_inr_month"] = "A higher tier cannot cost less than a lower tier."
				}
			}
		}
	}
	validateCredits(&c, f)
	if len(f) > 0 {
		return nil, f
	}
	out, _ := json.Marshal(c)
	return out, nil
}

var pricingKind = adminConfigKind{kind: "pricing", validate: validatePricing,
	builtin: func() json.RawMessage { b, _ := json.Marshal(builtinPricing()); return b }}

// activePricing is the published pricing configuration, or the built-in one
// (version 0).
func (s *Server) activePricing() (pricingConfig, int) {
	if v, ok := s.publishedConfig("pricing"); ok {
		var c pricingConfig
		if json.Unmarshal(v.Data, &c) == nil && len(c.Plans) == len(pricingPlanIDs) {
			return c, v.Version
		}
	}
	return builtinPricing(), 0
}

// currentPlans are the plans offered to new checkouts.
func (s *Server) currentPlans() ([]plan, int) {
	c, ver := s.activePricing()
	if ver == 0 {
		return plans, 0
	}
	out := make([]plan, 0, len(c.Plans))
	for _, p := range c.Plans {
		limits := map[string]any{"bundle_downloads": "unlimited", "validation_tier": p.Tier}
		if p.Tier == workforce.TierFree {
			limits["bundle_downloads"] = c.TrialDownloads
		}
		out = append(out, plan{ID: p.ID, Name: p.Name, Tier: p.Tier, PriceINRMonth: p.PriceINRMonth, PriceBasis: priceBasis, PriceNote: priceNote,
			Includes: append([]string(nil), p.Includes...), Limits: limits})
	}
	return out, ver
}

func (s *Server) currentPlan(id string) (plan, bool) {
	ps, _ := s.currentPlans()
	for _, p := range ps {
		if p.ID == id {
			return p, true
		}
	}
	return plan{}, false
}

// trialAllowance is the trial download allowance given to new accounts.
func (s *Server) trialAllowance() int {
	c, _ := s.activePricing()
	return c.TrialDownloads
}

// GET /admin/pricing/impact: what publishing affects (existing entitlements
// and orders are listed by count only; they never change).
func (s *Server) handlePricingImpact(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	orgs, err := s.repo.ListOrgs()
	if err != nil {
		return repoErr(err)
	}
	now := s.now()
	ents, orders := 0, 0
	byTier := map[string]int{}
	for _, o := range orgs {
		es, _ := s.repo.ListEntitlements(o.ID)
		for _, e := range es {
			if !e.ValidFrom.After(now) && e.ValidUntil.After(now) {
				ents++
				byTier[e.Tier]++
			}
		}
		ords, _ := s.repo.ListOrders(o.ID)
		orders += len(ords)
	}
	_, ver := s.activePricing()
	writeJSON(w, http.StatusOK, map[string]any{"active_entitlements": ents, "active_by_tier": byTier, "orders": orders, "published_version": ver,
		"payments": s.paymentsMode(),
		"policy":   "Publishing applies to new checkouts and new registrations only. Existing orders keep their price, existing entitlements keep their tier and end date, and existing trial allowances do not change. Payments run in TEST MODE; no real payment is taken."})
	return nil
}
