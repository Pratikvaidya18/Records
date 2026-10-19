// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Credits checkout, invoices, GST and receipts (phase 2, workstream E; owner
// sitemap CL-BILL-01/04/05/06 and ADM-INV-01). TEST MODE only: a "payment"
// succeeds immediately without contacting any provider, every document is
// marked TEST MODE and is not a tax invoice. Invoice and receipt PDFs use the
// pinned Chromium print path (render.PrintHTML), like the advisory report.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"interim-registers/render"
)

const invoiceTestModeLabel = "TEST MODE — no real payment was taken; this is not a tax invoice"

// ---------- invoice configuration (ADM-INV-01, versioned) ----------

type invoiceConfig struct {
	SellerName      string `json:"seller_name"`
	SellerGSTIN     string `json:"seller_gstin"`
	SellerStateCode string `json:"seller_state_code"`
	SellerAddress   string `json:"seller_address"`
	SACCode         string `json:"sac_code"`
	GSTRate         string `json:"gst_rate"` // percent, e.g. 18.00
	NumberPrefix    string `json:"number_prefix"`
	NextNumber      int    `json:"next_number"`
	Footer          string `json:"footer"`
}

func builtinInvoiceConfig() invoiceConfig {
	return invoiceConfig{SellerName: "ComplyMgmt.ai Records (synthetic seller)", SellerGSTIN: "29AAACR0000A1Z5", SellerStateCode: "29",
		SellerAddress: "Synthetic address, Bengaluru, Karnataka 560001", SACCode: "998314", GSTRate: "18.00", NumberPrefix: "TEST-CR", NextNumber: 1,
		Footer: "Illustrative pricing — business to confirm."}
}

var invoicePrefixRe = regexp.MustCompile(`^[A-Z][A-Z0-9-]{1,15}$`)

func validateInvoiceConfig(raw json.RawMessage) (json.RawMessage, map[string]string) {
	var c invoiceConfig
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&c); err != nil {
		return nil, map[string]string{"data": "Send the invoice configuration fields."}
	}
	f := map[string]string{}
	var ok bool
	if c.SellerName, ok = cleanText(c.SellerName, 120); !ok || c.SellerName == "" {
		f["seller_name"] = "Up to 120 characters."
	}
	c.SellerGSTIN = strings.ToUpper(strings.TrimSpace(c.SellerGSTIN))
	if !invoiceGSTINRe.MatchString(c.SellerGSTIN) {
		f["seller_gstin"] = "A 15-character GSTIN."
	} else if c.SellerStateCode != c.SellerGSTIN[:2] {
		f["seller_state_code"] = "Must match the first two digits of the GSTIN."
	}
	if c.SellerAddress, ok = cleanText(c.SellerAddress, 200); !ok || c.SellerAddress == "" {
		f["seller_address"] = "Up to 200 characters on one line."
	}
	if !regexp.MustCompile(`^[0-9]{6}$`).MatchString(c.SACCode) {
		f["sac_code"] = "A 6-digit SAC code."
	}
	if v, err := parseMoney(c.GSTRate); err != nil || v < 0 || v > 2800 {
		f["gst_rate"] = "0.00 to 28.00 percent."
	} else {
		c.GSTRate = fmtMoney(v)
	}
	if !invoicePrefixRe.MatchString(c.NumberPrefix) {
		f["number_prefix"] = "2 to 16 capitals, digits or dashes, starting with a letter."
	}
	if c.NextNumber < 1 || c.NextNumber > 99999999 {
		f["next_number"] = "1 to 99,999,999 (numbers already issued are never reused)."
	}
	if c.Footer, ok = cleanText(c.Footer, 200); !ok {
		f["footer"] = "Up to 200 characters."
	}
	if len(f) > 0 {
		return nil, f
	}
	b, _ := json.Marshal(c)
	return b, nil
}

var invoiceKind = adminConfigKind{kind: "invoice", validate: validateInvoiceConfig,
	builtin: func() json.RawMessage { b, _ := json.Marshal(builtinInvoiceConfig()); return b }}

func (s *Server) invoiceConfig() invoiceConfig {
	if v, ok := s.publishedConfig("invoice"); ok {
		var c invoiceConfig
		if json.Unmarshal(v.Data, &c) == nil && c.NumberPrefix != "" {
			return c
		}
	}
	return builtinInvoiceConfig()
}

// ---------- invoices ----------

type InvoiceLine struct {
	Description string `json:"description"`
	SAC         string `json:"sac"`
	Quantity    int    `json:"quantity"`
	UnitPrice   string `json:"unit_price"`
	Amount      string `json:"amount"`
}

type GSTBreakup struct {
	Kind  string `json:"kind"` // intra (CGST+SGST) | inter (IGST)
	Rate  string `json:"rate_percent"`
	CGST  string `json:"cgst"`
	SGST  string `json:"sgst"`
	IGST  string `json:"igst"`
	Total string `json:"total"`
}

type Payment struct {
	ID          string    `json:"id"`
	Method      string    `json:"method"` // test_card | test_upi | test_netbanking
	Status      string    `json:"status"` // succeeded (TEST MODE)
	Amount      string    `json:"amount"`
	At          time.Time `json:"at"`
	ReceiptNo   string    `json:"receipt_number"`
	TestMode    bool      `json:"test_mode"`
	ProviderRef string    `json:"provider_reference"`
}

type CreditInvoice struct {
	ID           string        `json:"id"`
	OrgID        string        `json:"org_id"`
	Number       string        `json:"number"`
	Date         time.Time     `json:"date"`
	Kind         string        `json:"kind"` // credits | credit_plan
	Lines        []InvoiceLine `json:"lines"`
	Subtotal     string        `json:"subtotal"`
	GST          GSTBreakup    `json:"gst"`
	Total        string        `json:"total"`
	Status       string        `json:"status"` // paid | unpaid | cancelled
	Payment      Payment       `json:"payment"`
	BuyerName    string        `json:"buyer_name"`
	BuyerGSTIN   string        `json:"buyer_gstin,omitempty"`
	BuyerAddress string        `json:"buyer_address,omitempty"`
	PONumber     string        `json:"po_number,omitempty"`
	CostCentre   string        `json:"cost_centre,omitempty"`
	Credits      int           `json:"credits"`
	PlanID       string        `json:"plan_id,omitempty"`
	Months       int           `json:"months,omitempty"`
	Seller       invoiceConfig `json:"seller"`
	TestMode     bool          `json:"test_mode"`
	Label        string        `json:"label"`
	CreatedBy    string        `json:"created_by"`
}

type checkoutCreditReq struct {
	Kind          string `json:"kind"` // sku | plan
	SKUID         string `json:"sku_id"`
	Quantity      int    `json:"quantity"`
	PlanID        string `json:"plan_id"`
	Months        int    `json:"months"`
	GSTIN         string `json:"gstin"`
	BillingAddr   string `json:"billing_address"`
	PaymentMethod string `json:"payment_method"`
	PONumber      string `json:"po_number"`
	CostCentre    string `json:"cost_centre"`
}

// quote prices a checkout request; it stores nothing.
func (s *Server) quote(a *authCtx, req *checkoutCreditReq) (CreditInvoice, *apiError) {
	plans, skus, _ := s.creditsConfig()
	cfg := s.invoiceConfig()
	bs := s.billingSettings(a.Org.ID)
	f := map[string]string{}
	inv := CreditInvoice{OrgID: a.Org.ID, Kind: "credits", TestMode: true, Label: invoiceTestModeLabel, Seller: cfg, Status: "unpaid"}
	var unit int64
	switch req.Kind {
	case "sku":
		var sku *creditSKU
		for i := range skus {
			if skus[i].ID == req.SKUID {
				sku = &skus[i]
			}
		}
		if req.Quantity == 0 {
			req.Quantity = 1
		}
		if sku == nil {
			f["sku_id"] = "Choose a credit pack."
		} else if req.Quantity < 1 || req.Quantity > 20 {
			f["quantity"] = "1 to 20 packs."
		} else {
			unit, _ = parseMoney(sku.Price)
			inv.Credits = sku.Credits * req.Quantity
			inv.Lines = []InvoiceLine{{Description: sku.Name + " (credits for register and return generation)", SAC: cfg.SACCode, Quantity: req.Quantity,
				UnitPrice: sku.Price, Amount: fmtMoney(unit * int64(req.Quantity))}}
		}
	case "plan":
		var p *creditPlan
		for i := range plans {
			if plans[i].ID == req.PlanID {
				p = &plans[i]
			}
		}
		if req.Months == 0 {
			req.Months = 1
		}
		if p == nil {
			f["plan_id"] = "Choose a credits plan."
		} else if req.Months < 1 || req.Months > 12 {
			f["months"] = "1 to 12 months, paid now (no automatic renewal)."
		} else {
			unit, _ = parseMoney(p.MonthlyPrice)
			inv.Kind, inv.PlanID, inv.Months, inv.Credits = "credit_plan", p.ID, req.Months, p.IncludedCredits
			inv.Lines = []InvoiceLine{{Description: fmt.Sprintf("%s — %d month(s), %d included credits a month, %s validation tier", p.Name, req.Months, p.IncludedCredits, p.Tier),
				SAC: cfg.SACCode, Quantity: req.Months, UnitPrice: p.MonthlyPrice, Amount: fmtMoney(unit * int64(req.Months))}}
		}
	default:
		f["kind"] = "Buy a credit pack (sku) or a credits plan (plan)."
	}
	if req.PaymentMethod == "" {
		req.PaymentMethod = "test_card"
	}
	if !contains([]string{"test_card", "test_upi", "test_netbanking"}, req.PaymentMethod) {
		f["payment_method"] = "TEST MODE methods only: test card, test UPI or test net banking."
	}
	gstin := strings.ToUpper(strings.TrimSpace(req.GSTIN))
	if gstin == "" {
		gstin = bs.GSTIN
	}
	if gstin != "" && !invoiceGSTINRe.MatchString(gstin) {
		f["gstin"] = "A 15-character GSTIN, or leave blank."
	}
	addr := strings.TrimSpace(req.BillingAddr)
	if addr == "" {
		addr = bs.BillingAddress
	}
	if len([]rune(addr)) > 400 || strings.ContainsAny(addr, "<>\x00") {
		f["billing_address"] = "Up to 400 characters."
	}
	po := strings.TrimSpace(req.PONumber)
	if po == "" {
		po = bs.DefaultPO
	}
	if po != "" && !billingPORe.MatchString(po) {
		f["po_number"] = "Letters, digits and / _ . - only."
	}
	cc := strings.TrimSpace(req.CostCentre)
	if cc == "" {
		cc = bs.DefaultCostCentre
	}
	if cc != "" && !billingCCCodeRe.MatchString(cc) {
		f["cost_centre"] = "A cost centre code."
	}
	if len(f) > 0 {
		return inv, &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "check the highlighted fields", Extra: map[string]any{"fields": f}}
	}
	sub := int64(0)
	for _, l := range inv.Lines {
		v, _ := parseMoney(l.Amount)
		sub += v
	}
	rate, _ := parseMoney(cfg.GSTRate) // percent × 100
	tax := roundDiv(sub*rate, 10000)
	g := GSTBreakup{Rate: cfg.GSTRate, Total: fmtMoney(tax), CGST: "0.00", SGST: "0.00", IGST: "0.00"}
	if gstin == "" || gstin[:2] == cfg.SellerStateCode {
		half := tax / 2
		g.Kind, g.CGST, g.SGST = "intra", fmtMoney(half), fmtMoney(tax-half)
	} else {
		g.Kind, g.IGST = "inter", fmtMoney(tax)
	}
	name := bs.LegalName
	if name == "" {
		name = a.Org.Name
	}
	inv.Subtotal, inv.GST, inv.Total = fmtMoney(sub), g, fmtMoney(sub+tax)
	inv.BuyerName, inv.BuyerGSTIN, inv.BuyerAddress, inv.PONumber, inv.CostCentre = name, gstin, addr, po, cc
	return inv, nil
}

// POST /billing/credits/quote — a proforma: amounts and GST, nothing stored.
func (s *Server) handleCreditQuote(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req checkoutCreditReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	inv, e := s.quote(a, &req)
	if e != nil {
		return e
	}
	inv.Number, inv.Label = "PROFORMA", "PROFORMA — "+invoiceTestModeLabel
	writeJSON(w, http.StatusOK, map[string]any{"quote": inv, "payments": s.paymentsMode()})
	return nil
}

// POST /billing/credits/checkout (Idempotency-Key) — TEST MODE purchase.
func (s *Server) handleCreditCheckout(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if !s.cfg.TestModePayments {
		return errf(http.StatusServiceUnavailable, "payments_disabled", "TEST MODE checkout is not enabled on this server")
	}
	var req checkoutCreditReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if len(key) > 128 {
		return errf(http.StatusBadRequest, "invalid_idempotency_key", "Idempotency-Key too long")
	}
	inv, e := s.quote(a, &req)
	if e != nil {
		return e
	}
	plan := s.creditPlanByID(inv.PlanID)
	now := s.now()
	inv.ID, inv.Date, inv.CreatedBy, inv.Status = newID("inv_"), now, a.User.Email, "paid"
	var replay *CreditInvoice
	err := s.repo.AdminMutate(func(st *adminState) error {
		c := &st.Credits
		if key != "" {
			if id, ok := c.Idempotency[a.Org.ID+"|"+key]; ok {
				replay = creditFindInvoice(c, a.Org.ID, id)
				return errNoChange
			}
		}
		number, receipt := creditNextNumber(c, inv.Seller, now)
		inv.Number = number
		inv.Payment = Payment{ID: newID("pay_"), Method: req.PaymentMethod, Status: "succeeded", Amount: inv.Total, At: now,
			ReceiptNo: receipt, TestMode: true, ProviderRef: "TEST-" + strings.ToUpper(randomToken(6))}
		c.Invoices[a.Org.ID] = append(c.Invoices[a.Org.ID], inv)
		if key != "" {
			c.Idempotency[a.Org.ID+"|"+key] = inv.ID
		}
		creditApply(c, a.Org.ID, inv, plan, now, a.User.Email)
		return nil
	})
	if replay != nil {
		w.Header().Set("Idempotent-Replayed", "true")
		writeJSON(w, http.StatusOK, map[string]any{"invoice": replay, "wallet": s.walletView(a.Org.ID)})
		return nil
	}
	if err != nil {
		return repoErr(err)
	}
	s.notifyPaid(a.Org.ID, inv, "TEST MODE")
	writeJSON(w, http.StatusCreated, map[string]any{"invoice": inv, "wallet": s.walletView(a.Org.ID)})
	return nil
}

// creditPlanByID returns the published credits plan with id ("" or unknown:
// the zero plan).
func (s *Server) creditPlanByID(id string) creditPlan {
	plans, _, _ := s.creditsConfig()
	for _, p := range plans {
		if p.ID == id {
			return p
		}
	}
	return creditPlan{}
}

func creditFindInvoice(c *creditState, orgID, id string) *CreditInvoice {
	for _, x := range c.Invoices[orgID] {
		if x.ID == id {
			x := x
			return &x
		}
	}
	return nil
}

// creditNextNumber takes the next invoice and receipt number. Issued numbers
// are never reused: the sequence is the larger of the configured next number
// and the last issued + 1.
func creditNextNumber(c *creditState, cfg invoiceConfig, now time.Time) (string, string) {
	seq := c.InvoiceSeq + 1
	if cfg.NextNumber > seq {
		seq = cfg.NextNumber
	}
	c.InvoiceSeq = seq
	return fmt.Sprintf("%s-%s-%06d", cfg.NumberPrefix, now.Format("2006"), seq), fmt.Sprintf("%s-R-%06d", cfg.NumberPrefix, seq)
}

// creditApply gives the org what a paid invoice bought: purchased credits, or
// a credits plan term with this month's included credits.
func creditApply(c *creditState, orgID string, inv CreditInvoice, p creditPlan, now time.Time, by string) {
	c.refreshIncluded(orgID, now)
	wl := c.Wallets[orgID]
	wl.OrgID = orgID
	if inv.Kind != "credit_plan" {
		wl.Purchased += inv.Credits
		wl.UpdatedAt = now
		c.Wallets[orgID] = wl
		c.post(CreditTxn{OrgID: orgID, At: now, Type: "purchase", Credits: inv.Credits, InvoiceID: inv.ID, Note: inv.Lines[0].Description, By: by})
		return
	}
	sub := CreditSubscription{OrgID: orgID, PlanID: p.ID, PlanName: p.Name, Tier: p.Tier, IncludedMonthly: p.IncludedCredits,
		MaxCompanies: p.MaxCompanies, MaxLocations: p.MaxLocations, StartedAt: now, EndsAt: now.AddDate(0, inv.Months, 0), InvoiceID: inv.ID}
	if old, ok := c.Subs[orgID]; ok && old.active(now) && old.PlanID == p.ID {
		// a renewal of the same plan extends its term
		sub.StartedAt, sub.EndsAt = old.StartedAt, old.EndsAt.AddDate(0, inv.Months, 0)
		c.Subs[orgID] = sub
		return
	}
	c.Subs[orgID] = sub
	if wl.IncludedPeriod == now.Format("2006-01") && wl.Included < p.IncludedCredits {
		add := p.IncludedCredits - wl.Included
		wl.Included = p.IncludedCredits
		c.Wallets[orgID] = wl
		c.post(CreditTxn{OrgID: orgID, At: now, Type: "grant", Credits: add, InvoiceID: inv.ID, Period: now.Format("2006-01"), Note: "included credits of " + p.Name, By: by})
	}
}

// notifyPaid tells the org a payment succeeded.
func (s *Server) notifyPaid(orgID string, inv CreditInvoice, how string) {
	what := fmt.Sprintf("%d credits added", inv.Credits)
	if inv.Kind == "credit_plan" {
		what = "credits plan active"
	}
	s.notify(orgID, "billing", "Payment received ("+how+"): "+what, "Invoice "+inv.Number+" · ₹"+inv.Total, "/records/workspace/billing/invoices")
}

// orderAsInvoice presents a TEST-MODE plan order (plans.go) as an invoice.
func (s *Server) orderAsInvoice(o Order, orgName string) CreditInvoice {
	cfg := s.invoiceConfig()
	sub, _ := parseMoney(o.Subtotal)
	gst, _ := parseMoney(o.GST.Amount)
	half := gst / 2
	return CreditInvoice{ID: o.ID, OrgID: o.OrgID, Number: o.InvoiceNumber, Date: o.CreatedAt, Kind: "plan_order",
		Lines: []InvoiceLine{{Description: fmt.Sprintf("%s plan — %d employee(s) × %d month(s)", adminTitleWord(o.PlanID), o.Headcount, o.Months), SAC: cfg.SACCode,
			Quantity: o.Headcount * o.Months, UnitPrice: o.UnitPrice, Amount: fmtMoney(sub)}},
		Subtotal: o.Subtotal, GST: GSTBreakup{Kind: "intra", Rate: o.GST.Rate + ".00", CGST: fmtMoney(half), SGST: fmtMoney(gst - half), IGST: "0.00", Total: o.GST.Amount},
		Total: o.Amount, Status: "paid", BuyerName: orgName, Seller: cfg, TestMode: true, Label: o.Label,
		Payment: Payment{ID: "pay-" + o.ID, Method: "test_card", Status: "succeeded", Amount: o.Amount, At: o.CreatedAt, ReceiptNo: o.InvoiceNumber + "-R", TestMode: true, ProviderRef: "TEST-" + o.ID}}
}

func (s *Server) allInvoices(a *authCtx) []CreditInvoice {
	var out []CreditInvoice
	_ = s.repo.AdminRead(func(st *adminState) { out = append(out, st.Credits.Invoices[a.Org.ID]...) })
	if orders, err := s.repo.ListOrders(a.Org.ID); err == nil {
		for _, o := range orders {
			out = append(out, s.orderAsInvoice(o, a.Org.Name))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Date.After(out[j].Date) })
	return out
}

// GET /billing/invoices (CL-BILL-05) and payments (CL-BILL-06)
func (s *Server) handleInvoices(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	inv := s.allInvoices(a)
	if inv == nil {
		inv = []CreditInvoice{}
	}
	pays := []map[string]any{}
	for _, x := range inv {
		pays = append(pays, map[string]any{"invoice_id": x.ID, "invoice_number": x.Number, "payment": x.Payment})
	}
	writeJSON(w, http.StatusOK, map[string]any{"invoices": inv, "payments": pays, "test_mode": true, "label": invoiceTestModeLabel})
	return nil
}

func (s *Server) findInvoice(a *authCtx, id string) (CreditInvoice, bool) {
	for _, x := range s.allInvoices(a) {
		if x.ID == id {
			return x, true
		}
	}
	return CreditInvoice{}, false
}

// GET /billing/invoices/{id}/invoice.pdf and /receipt.pdf
func (s *Server) handleInvoicePDF(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	inv, ok := s.findInvoice(a, p["id"])
	if !ok {
		return errNotFoundAPI
	}
	doc := p["doc"]
	if doc != "invoice.pdf" && doc != "receipt.pdf" {
		return errNotFoundAPI
	}
	h, err := invoiceHTML(inv, doc == "receipt.pdf")
	if err != nil {
		return errf(http.StatusInternalServerError, "render_failed", "the document could not be laid out")
	}
	select {
	case s.previewSem <- struct{}{}:
		defer func() { <-s.previewSem }()
	default:
		w.Header().Set("Retry-After", "5")
		return errf(http.StatusTooManyRequests, "renderer_busy", "the PDF printer is busy; try again in a few seconds")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()
	pdf, _, err := render.PrintHTML(ctx, h, render.PrintPlan{AllowedFonts: []string{"LiberationSans"}, Pages: []render.PageSize{render.A4Portrait}})
	if err != nil {
		var be *render.BlockedError
		if errors.As(err, &be) {
			return errf(http.StatusServiceUnavailable, "pdf_engine_unavailable", "PDF printing is not configured on this server; the invoice is shown on screen")
		}
		return errf(http.StatusInternalServerError, "print_failed", "the document could not be printed: %s", truncate(err.Error(), 200))
	}
	name := strings.TrimSuffix(doc, ".pdf")
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-%s.pdf"`, name, sanitizeName(inv.Number)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(pdf)
	return nil
}

func invoiceHTML(inv CreditInvoice, receipt bool) ([]byte, error) {
	raw, _, err := render.PinnedFontFiles()
	if err != nil {
		return nil, err
	}
	e := html.EscapeString
	var b bytes.Buffer
	b.WriteString(`<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="` + render.PrintCSP + `"><title>Invoice</title><style>`)
	fmt.Fprintf(&b, `@font-face{font-family:"L";src:url(data:font/ttf;base64,%s)}`, base64.StdEncoding.EncodeToString(raw["LiberationSans-Regular.ttf"]))
	if bold, ok := raw["LiberationSans-Bold.ttf"]; ok {
		fmt.Fprintf(&b, `@font-face{font-family:"L";font-weight:700;src:url(data:font/ttf;base64,%s)}`, base64.StdEncoding.EncodeToString(bold))
	}
	b.WriteString(`@page p{size:595.28pt 841.89pt;margin:0}body{margin:0;font-family:"L";color:#1d2733;font-kerning:none;font-variant-ligatures:none}
.pg{page:p;width:595.28pt;height:841.89pt;overflow:hidden;box-sizing:border-box;padding:40pt 44pt;position:relative}
h1{font-size:20pt;margin:0 0 2pt}p{font-size:9.5pt;margin:0 0 3pt;line-height:1.35}.m{color:#5a6676}
.tm{display:block;font-weight:700;font-size:11pt;color:#8a3b12;border:1.2pt solid #e6671a;padding:5pt 8pt;margin:8pt 0 12pt;background:#fff4ee}
.cols{display:flex;justify-content:space-between;gap:20pt;margin:10pt 0}.cols div{width:48%}
table{border-collapse:collapse;width:100%;font-size:9pt;margin-top:8pt}td,th{border:0.5pt solid #c9d1da;padding:4pt 5pt;text-align:left}th{background:#f3f5f8}
.r{text-align:right}.tot td{font-weight:700}.ft{position:absolute;left:44pt;right:44pt;bottom:26pt;font-size:8pt;color:#5a6676;border-top:0.5pt solid #c9d1da;padding-top:4pt}
</style></head><body><div class="pg">`)
	title := "Invoice"
	if receipt {
		title = "Payment receipt"
	}
	fmt.Fprintf(&b, `<h1>%s</h1><p class="m">%s %s · %s</p><span class="tm">%s</span>`, e(title), e(map[bool]string{true: "Receipt", false: "Invoice"}[receipt]),
		e(map[bool]string{true: inv.Payment.ReceiptNo, false: inv.Number}[receipt]), e(inv.Date.Format("02 Jan 2006")), e(invoiceTestModeLabel))
	fmt.Fprintf(&b, `<div class="cols"><div><p><b>From</b></p><p>%s</p><p>%s</p><p>GSTIN %s</p></div><div><p><b>Billed to</b></p><p>%s</p><p>%s</p><p>%s</p></div></div>`,
		e(inv.Seller.SellerName), e(inv.Seller.SellerAddress), e(inv.Seller.SellerGSTIN), e(inv.BuyerName), e(inv.BuyerAddress),
		e(map[bool]string{true: "GSTIN " + inv.BuyerGSTIN, false: "GSTIN not provided"}[inv.BuyerGSTIN != ""]))
	if inv.PONumber != "" || inv.CostCentre != "" {
		fmt.Fprintf(&b, `<p>PO number: %s · Cost centre: %s</p>`, e(invoiceDash(inv.PONumber)), e(invoiceDash(inv.CostCentre)))
	}
	if receipt {
		fmt.Fprintf(&b, `<table><tr><th>Payment</th><th>Method</th><th>Reference</th><th>Status</th><th class="r">Amount (INR)</th></tr><tr><td>%s</td><td>%s</td><td>%s</td><td>%s (TEST MODE)</td><td class="r">%s</td></tr></table><p style="margin-top:8pt">Against invoice %s.</p>`,
			e(inv.Payment.At.Format("02 Jan 2006 15:04")), e(inv.Payment.Method), e(inv.Payment.ProviderRef), e(inv.Payment.Status), e(inv.Payment.Amount), e(inv.Number))
	} else {
		b.WriteString(`<table><tr><th>Description</th><th>SAC</th><th class="r">Qty</th><th class="r">Unit (INR)</th><th class="r">Amount (INR)</th></tr>`)
		for _, l := range inv.Lines {
			fmt.Fprintf(&b, `<tr><td>%s</td><td>%s</td><td class="r">%d</td><td class="r">%s</td><td class="r">%s</td></tr>`, e(l.Description), e(l.SAC), l.Quantity, e(l.UnitPrice), e(l.Amount))
		}
		fmt.Fprintf(&b, `<tr><td colspan="4" class="r">Subtotal</td><td class="r">%s</td></tr>`, e(inv.Subtotal))
		if inv.GST.Kind == "inter" {
			fmt.Fprintf(&b, `<tr><td colspan="4" class="r">IGST %s%%</td><td class="r">%s</td></tr>`, e(inv.GST.Rate), e(inv.GST.IGST))
		} else {
			fmt.Fprintf(&b, `<tr><td colspan="4" class="r">CGST</td><td class="r">%s</td></tr><tr><td colspan="4" class="r">SGST</td><td class="r">%s</td></tr>`, e(inv.GST.CGST), e(inv.GST.SGST))
		}
		fmt.Fprintf(&b, `<tr class="tot"><td colspan="4" class="r">Total</td><td class="r">%s</td></tr></table><p style="margin-top:8pt">Status: %s (TEST MODE)</p>`, e(inv.Total), e(inv.Status))
	}
	fmt.Fprintf(&b, `<div class="ft">%s · %s · Records · ComplyMgmt.ai</div></div></body></html>`, e(inv.Seller.Footer), e(invoiceTestModeLabel))
	return b.Bytes(), nil
}

func invoiceDash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

// GET /admin/billing/invoice-preview — the invoice layout with sample values
// for the invoice configuration screen (no PDF engine needed).
func (s *Server) handleInvoiceNumberPreview(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	cfg := s.invoiceConfig()
	var seq int
	_ = s.repo.AdminRead(func(st *adminState) { seq = st.Credits.InvoiceSeq })
	next := seq + 1
	if cfg.NextNumber > next {
		next = cfg.NextNumber
	}
	writeJSON(w, http.StatusOK, map[string]any{"last_issued": seq, "next_number": fmt.Sprintf("%s-%s-%06d", cfg.NumberPrefix, s.now().Format("2006"), next),
		"config": cfg, "rule": "Numbers already issued are never reused: the next number is the larger of the configured next number and the last issued + 1."})
	return nil
}

func adminTitleWord(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
