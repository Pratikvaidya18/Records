// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Online payment for credits (owner sitemap CL-BILL-04/06) through a payment
// gateway adapter. Razorpay is the implementation; it is enabled only when
// RECORDS_RAZORPAY_KEY_ID, RECORDS_RAZORPAY_KEY_SECRET and
// RECORDS_RAZORPAY_WEBHOOK_SECRET are all set. Without them online payment
// is reported as not configured and invoices can still be paid by bank
// transfer, recorded by the platform billing administrator.
//
// Flow: POST /billing/payments/orders creates a payment intent and a gateway
// order for the quoted total (integer paise); the browser opens the gateway
// checkout; POST /billing/payments/verify checks the gateway's signature
// (HMAC-SHA256 of order_id|payment_id with the key secret, constant-time) and
// fulfils the intent. The webhook (POST /billing/payments/razorpay/webhook)
// verifies X-Razorpay-Signature over the raw body and is idempotent by event
// id; payment.captured fulfils the intent (whichever of webhook and browser
// callback arrives first wins, the other is a no-op), payment.failed marks it
// failed and refund events take the refunded credits back.

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"
)

// PaymentOrder is a gateway order.
type PaymentOrder struct {
	ID          string `json:"id"`
	AmountPaise int64  `json:"amount"`
	Currency    string `json:"currency"`
	Receipt     string `json:"receipt"`
	Status      string `json:"status"`
}

// PaymentProvider is a payment gateway.
type PaymentProvider interface {
	Name() string
	// KeyID is the public key the browser checkout needs ("" when unset).
	KeyID() string
	CreateOrder(ctx context.Context, amountPaise int64, currency, receipt string, notes map[string]string) (PaymentOrder, error)
	// VerifyPayment checks the checkout callback signature.
	VerifyPayment(orderID, paymentID, signature string) bool
	// VerifyWebhook checks a webhook signature over the raw body.
	VerifyWebhook(body []byte, signature string) bool
}

// ---------- Razorpay ----------

const razorpayDefaultBase = "https://api.razorpay.com"

// RazorpayConfig holds the gateway settings; keys come only from the
// environment.
type RazorpayConfig struct {
	KeyID, KeySecret, WebhookSecret string
	BaseURL                         string // tests point this at a fake server
	HTTPClient                      *http.Client
}

// RazorpayConfigFromEnv reads the keys; ok is false unless all three are set.
func RazorpayConfigFromEnv(getenv func(string) string) (RazorpayConfig, bool) {
	c := RazorpayConfig{KeyID: strings.TrimSpace(getenv("RECORDS_RAZORPAY_KEY_ID")), KeySecret: getenv("RECORDS_RAZORPAY_KEY_SECRET"),
		WebhookSecret: getenv("RECORDS_RAZORPAY_WEBHOOK_SECRET"), BaseURL: strings.TrimRight(getenv("RECORDS_RAZORPAY_API_BASE"), "/")}
	if c.BaseURL == "" {
		c.BaseURL = razorpayDefaultBase
	}
	return c, c.KeyID != "" && c.KeySecret != "" && c.WebhookSecret != ""
}

type razorpayProvider struct{ cfg RazorpayConfig }

// NewRazorpay returns the Razorpay adapter.
func NewRazorpay(cfg RazorpayConfig) PaymentProvider {
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: 20 * time.Second}
	}
	if cfg.BaseURL == "" {
		cfg.BaseURL = razorpayDefaultBase
	}
	return &razorpayProvider{cfg: cfg}
}

func (p *razorpayProvider) Name() string  { return "razorpay" }
func (p *razorpayProvider) KeyID() string { return p.cfg.KeyID }

func paymentHMAC(secret string, msg []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write(msg)
	return hex.EncodeToString(m.Sum(nil))
}

func paymentSignatureOK(secret string, msg []byte, sig string) bool {
	want := paymentHMAC(secret, msg)
	return len(sig) == len(want) && hmac.Equal([]byte(strings.ToLower(sig)), []byte(want))
}

func (p *razorpayProvider) VerifyPayment(orderID, paymentID, signature string) bool {
	return paymentSignatureOK(p.cfg.KeySecret, []byte(orderID+"|"+paymentID), signature)
}

func (p *razorpayProvider) VerifyWebhook(body []byte, signature string) bool {
	return paymentSignatureOK(p.cfg.WebhookSecret, body, signature)
}

func (p *razorpayProvider) CreateOrder(ctx context.Context, amountPaise int64, currency, receipt string, notes map[string]string) (PaymentOrder, error) {
	body, err := json.Marshal(map[string]any{"amount": amountPaise, "currency": currency, "receipt": receipt, "notes": notes})
	if err != nil {
		return PaymentOrder{}, fmt.Errorf("razorpay order body: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.cfg.BaseURL+"/v1/orders", bytes.NewReader(body))
	if err != nil {
		return PaymentOrder{}, fmt.Errorf("razorpay order request: %w", err)
	}
	req.SetBasicAuth(p.cfg.KeyID, p.cfg.KeySecret)
	req.Header.Set("Content-Type", "application/json")
	res, err := p.cfg.HTTPClient.Do(req)
	if err != nil {
		return PaymentOrder{}, fmt.Errorf("razorpay create order: %w", err)
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return PaymentOrder{}, fmt.Errorf("razorpay order response: %w", err)
	}
	if res.StatusCode != http.StatusOK {
		return PaymentOrder{}, fmt.Errorf("razorpay create order: HTTP %d", res.StatusCode)
	}
	var o PaymentOrder
	if err := json.Unmarshal(raw, &o); err != nil || o.ID == "" {
		return PaymentOrder{}, fmt.Errorf("razorpay order response is not an order")
	}
	if o.AmountPaise != amountPaise || !strings.EqualFold(o.Currency, currency) {
		return PaymentOrder{}, fmt.Errorf("razorpay order %s: amount or currency differs from the request", o.ID)
	}
	return o, nil
}

// ---------- server wiring ----------

// SetPaymentProvider enables online payment (nil disables it).
func (s *Server) SetPaymentProvider(p PaymentProvider) { s.admin.payments = p }

func (s *Server) paymentProvider() PaymentProvider { return s.admin.payments }

// PaymentIntent is one attempt to pay a quote online.
type PaymentIntent struct {
	ID              string            `json:"id"`
	OrgID           string            `json:"org_id"`
	Provider        string            `json:"provider"`
	ProviderOrderID string            `json:"provider_order_id"`
	PaymentID       string            `json:"payment_id,omitempty"`
	AmountPaise     int64             `json:"amount_paise"`
	Currency        string            `json:"currency"`
	Request         checkoutCreditReq `json:"request"`
	// Quote is the invoice as priced when the order was created; the paid
	// invoice uses it, so a later price change cannot alter what was paid for.
	Quote CreditInvoice `json:"quote"`
	// Kind is "credits" (the default) or "plan". A plan purchase stores the
	// quoted request and is fulfilled as an entitlement, not as credits.
	Kind          string      `json:"kind,omitempty"`
	Plan          checkoutReq `json:"plan_request,omitempty"`
	PlanHash      string      `json:"plan_hash,omitempty"`
	Status        string      `json:"status"` // created | paid | failed | amount_mismatch | refunded | partially_refunded
	InvoiceID     string      `json:"invoice_id,omitempty"`
	Error         string      `json:"error,omitempty"`
	RefundedPaise int64       `json:"refunded_paise,omitempty"`
	CreatedBy     string      `json:"created_by"`
	CreatedAt     time.Time   `json:"created_at"`
	UpdatedAt     time.Time   `json:"updated_at"`
}

type paymentState struct {
	Intents map[string]PaymentIntent `json:"intents"`
	Events  map[string]time.Time     `json:"events"` // webhook event ids already processed
}

func (p *paymentState) fill() {
	if p.Intents == nil {
		p.Intents = map[string]PaymentIntent{}
	}
	if p.Events == nil {
		p.Events = map[string]time.Time{}
	}
}

func paymentTotalPaise(inv CreditInvoice) (int64, error) {
	v, err := parseMoney(inv.Total)
	if err != nil || v <= 0 {
		return 0, fmt.Errorf("invoice total %q is not a positive amount", inv.Total)
	}
	return v, nil
}

// GET /billing/payments/config
func (s *Server) handlePaymentConfig(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	p := s.paymentProvider()
	out := map[string]any{"online": p != nil, "test_mode": s.cfg.TestModePayments, "bank_transfer": true}
	if p != nil {
		out["provider"], out["key_id"] = p.Name(), p.KeyID()
	} else {
		out["reason"] = "Online payment not configured"
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// POST /billing/payments/orders {checkout request} → gateway order
func (s *Server) handleCreatePaymentOrder(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	p := s.paymentProvider()
	if p == nil {
		return errf(http.StatusServiceUnavailable, "online_payment_not_configured", "Online payment not configured")
	}
	var req checkoutCreditReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	req.PaymentMethod = "test_card" // the quote validates it; the gateway decides the real method
	inv, e := s.quote(a, &req)
	if e != nil {
		return e
	}
	req.PaymentMethod = "razorpay"
	amount, err := paymentTotalPaise(inv)
	if err != nil {
		return errf(http.StatusUnprocessableEntity, "invalid_amount", "%s", err.Error())
	}
	now := s.now()
	pi := PaymentIntent{ID: newID("pi_"), OrgID: a.Org.ID, Provider: p.Name(), AmountPaise: amount, Currency: "INR", Request: req, Quote: inv,
		Status: "created", CreatedBy: a.User.Email, CreatedAt: now, UpdatedAt: now}
	o, err := p.CreateOrder(r.Context(), amount, "INR", pi.ID, map[string]string{"org_id": a.Org.ID, "intent_id": pi.ID})
	if err != nil {
		return errf(http.StatusBadGateway, "gateway_unavailable", "the payment gateway did not create an order; nothing was charged, try again")
	}
	pi.ProviderOrderID = o.ID
	if err := s.repo.AdminMutate(func(st *adminState) error { st.Payments.Intents[pi.ID] = pi; return nil }); err != nil {
		return repoErr(err)
	}
	s.journalCreatedRazorpayOrder(r.Context(), pi)
	writeJSON(w, http.StatusCreated, map[string]any{"intent_id": pi.ID, "provider": p.Name(), "key_id": p.KeyID(), "order_id": o.ID,
		"amount": amount, "currency": "INR", "name": inv.Seller.SellerName, "description": inv.Lines[0].Description,
		"prefill": map[string]string{"email": a.User.Email, "name": a.User.Name}, "quote": inv})
	return nil
}

// POST /billing/payments/plan-orders — a plan purchase through Razorpay.
// The entitlement is not created until the signature or the webhook verifies.
func (s *Server) handleCreatePlanPaymentOrder(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	p := s.paymentProvider()
	if p == nil {
		return errf(http.StatusServiceUnavailable, "online_payment_not_configured", "Online payment not configured")
	}
	var req checkoutReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	q, qe := s.planCheckoutQuote(a.Org.ID, req)
	if qe != nil {
		return qe
	}
	amount := q.subtotalPaise + q.gstPaise
	if amount <= 0 {
		return errf(http.StatusUnprocessableEntity, "invalid_amount", "the plan total is not a positive amount")
	}
	now := s.now()
	pi := PaymentIntent{ID: newID("pi_"), OrgID: a.Org.ID, Provider: p.Name(), AmountPaise: amount, Currency: "INR",
		Kind: "plan", Plan: checkoutReq{PlanID: q.PlanID, Tier: q.Tier, Months: q.Months, Headcount: q.Headcount}, PlanHash: q.requestHash,
		Status: "created", CreatedBy: a.User.Email, CreatedAt: now, UpdatedAt: now}
	o, err := p.CreateOrder(r.Context(), amount, "INR", pi.ID, map[string]string{"org_id": a.Org.ID, "intent_id": pi.ID, "kind": "plan"})
	if err != nil {
		return errf(http.StatusBadGateway, "gateway_unavailable", "the payment gateway did not create an order; nothing was charged, try again")
	}
	pi.ProviderOrderID = o.ID
	if err := s.repo.AdminMutate(func(st *adminState) error { st.Payments.Intents[pi.ID] = pi; return nil }); err != nil {
		return repoErr(err)
	}
	s.journalCreatedRazorpayOrder(r.Context(), pi)
	writeJSON(w, http.StatusCreated, map[string]any{"intent_id": pi.ID, "provider": p.Name(), "key_id": p.KeyID(), "order_id": o.ID,
		"amount": amount, "currency": "INR", "name": "Karma Management", "description": q.PlanName,
		"prefill": map[string]string{"email": a.User.Email, "name": a.User.Name}, "quote": q})
	return nil
}

var paymentIDRe = regexp.MustCompile(`^[A-Za-z0-9_]{6,64}$`)

// POST /billing/payments/verify {intent_id, razorpay_order_id, razorpay_payment_id, razorpay_signature}
func (s *Server) handleVerifyPayment(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	p := s.paymentProvider()
	if p == nil {
		return errf(http.StatusServiceUnavailable, "online_payment_not_configured", "Online payment not configured")
	}
	var in struct {
		IntentID  string `json:"intent_id"`
		OrderID   string `json:"razorpay_order_id"`
		PaymentID string `json:"razorpay_payment_id"`
		Signature string `json:"razorpay_signature"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	if !paymentIDRe.MatchString(in.OrderID) || !paymentIDRe.MatchString(in.PaymentID) || len(in.Signature) != 64 {
		return errf(http.StatusBadRequest, "invalid_payment_reference", "the payment reference is malformed")
	}
	pi, ok := s.paymentIntent(in.IntentID)
	if !ok || pi.OrgID != a.Org.ID || pi.ProviderOrderID != in.OrderID {
		return errNotFoundAPI
	}
	if !p.VerifyPayment(in.OrderID, in.PaymentID, in.Signature) {
		s.auditSystem(a.Org.ID, "payment.signature_rejected", pi.ID, "checkout callback signature did not verify")
		return errf(http.StatusBadRequest, "signature_invalid", "the payment could not be verified; nothing was credited")
	}
	if pi.Kind == "plan" {
		o, e := s.fulfilPlanIntent(pi.ID, in.PaymentID, pi.AmountPaise)
		if e != nil {
			return e
		}
		writeJSON(w, http.StatusOK, map[string]any{"id": o.ID, "amount": o.Amount, "status": o.Status, "test_mode": false, "invoice_number": o.InvoiceNumber, "order": o})
		return nil
	}
	inv, e := s.fulfilIntent(pi.ID, in.PaymentID, pi.AmountPaise, a.User.Email)
	if e != nil {
		return e
	}
	writeJSON(w, http.StatusOK, map[string]any{"invoice": inv, "wallet": s.walletView(a.Org.ID)})
	return nil
}

func (s *Server) paymentIntent(id string) (PaymentIntent, bool) {
	var pi PaymentIntent
	var ok bool
	_ = s.repo.AdminRead(func(st *adminState) { pi, ok = st.Payments.Intents[id] })
	return pi, ok
}

func (s *Server) intentByOrder(orderID string) (PaymentIntent, bool) {
	var pi PaymentIntent
	var ok bool
	_ = s.repo.AdminRead(func(st *adminState) {
		for _, x := range st.Payments.Intents {
			if x.ProviderOrderID == orderID {
				pi, ok = x, true
			}
		}
	})
	return pi, ok
}

// fulfilIntent issues the invoice and credits the wallet once. A second call
// (browser callback after the webhook, or the reverse) returns the invoice
// already issued. paidPaise must equal the intent amount.
func (s *Server) fulfilIntent(intentID, paymentID string, paidPaise int64, by string) (CreditInvoice, *apiError) {
	pi, ok := s.paymentIntent(intentID)
	if !ok {
		return CreditInvoice{}, errNotFoundAPI
	}
	inv := pi.Quote
	plan := s.creditPlanByID(inv.PlanID)
	now := s.now()
	var out CreditInvoice
	var aerr *apiError
	err := s.repo.AdminMutate(func(st *adminState) error {
		x := st.Payments.Intents[intentID]
		switch {
		case x.InvoiceID != "":
			if prev := creditFindInvoice(&st.Credits, x.OrgID, x.InvoiceID); prev != nil {
				out = *prev
			}
			return errNoChange
		case paidPaise != x.AmountPaise:
			x.Status, x.Error, x.UpdatedAt = "amount_mismatch", fmt.Sprintf("paid %d paise, expected %d", paidPaise, x.AmountPaise), now
			st.Payments.Intents[intentID] = x
			aerr = errf(http.StatusConflict, "amount_mismatch", "the amount paid does not match the order; nothing was credited and billing support will review it")
			return nil
		}
		c := &st.Credits
		number, receipt := creditNextNumber(c, inv.Seller, now)
		inv.ID, inv.OrgID, inv.Number, inv.Date, inv.Status, inv.CreatedBy = newID("inv_"), x.OrgID, number, now, "paid", by
		inv.TestMode, inv.Label = false, "Paid online through "+x.Provider
		inv.Payment = Payment{ID: newID("pay_"), Method: x.Provider, Status: "captured", Amount: inv.Total, At: now, ReceiptNo: receipt, ProviderRef: paymentID}
		c.Invoices[x.OrgID] = append(c.Invoices[x.OrgID], inv)
		creditApply(c, x.OrgID, inv, plan, now, by)
		x.Status, x.PaymentID, x.InvoiceID, x.UpdatedAt = "paid", paymentID, inv.ID, now
		st.Payments.Intents[intentID] = x
		out = inv
		return nil
	})
	if aerr != nil {
		s.auditSystem(pi.OrgID, "payment.amount_mismatch", pi.ID, aerr.Msg)
		return CreditInvoice{}, aerr
	}
	if err != nil && !errors.Is(err, errNoChange) {
		return CreditInvoice{}, repoErr(err)
	}
	if err == nil {
		s.auditSystem(pi.OrgID, "payment.captured", pi.ID, "invoice "+out.Number+" issued")
		s.notifyPaid(pi.OrgID, out, "online")
	}
	return out, nil
}

// fulfilPlanIntent grants the plan once the Razorpay amount matches the quote.
// A second call returns the order already issued.
func (s *Server) fulfilPlanIntent(intentID, paymentID string, paidPaise int64) (Order, *apiError) {
	pi, ok := s.paymentIntent(intentID)
	if !ok || pi.Kind != "plan" {
		return Order{}, errNotFoundAPI
	}
	if pi.Status == "paid" && pi.InvoiceID != "" {
		return s.planOrder(pi.OrgID, pi.InvoiceID)
	}
	if paidPaise != pi.AmountPaise {
		now := s.now()
		_ = s.repo.AdminMutate(func(st *adminState) error {
			x := st.Payments.Intents[intentID]
			x.Status, x.Error, x.UpdatedAt = "amount_mismatch", fmt.Sprintf("paid %d paise, expected %d", paidPaise, pi.AmountPaise), now
			st.Payments.Intents[intentID] = x
			return nil
		})
		s.auditSystem(pi.OrgID, "payment.amount_mismatch", pi.ID, "plan payment amount did not match")
		return Order{}, errf(http.StatusConflict, "amount_mismatch", "the amount paid does not match the order; the plan was not activated")
	}
	q, qe := s.planCheckoutQuote(pi.OrgID, pi.Plan)
	if qe != nil {
		return Order{}, qe
	}
	if q.requestHash != pi.PlanHash || q.subtotalPaise+q.gstPaise != pi.AmountPaise {
		return Order{}, errf(http.StatusConflict, "quote_changed", "the plan price changed after the payment started; the plan was not activated")
	}
	if err := s.repo.AdminMutate(func(st *adminState) error {
		x := st.Payments.Intents[intentID]
		if x.InvoiceID != "" {
			return errNoChange
		}
		if x.Status == "fulfilling" {
			return errPaymentBusy
		}
		x.Status, x.UpdatedAt = "fulfilling", s.now()
		st.Payments.Intents[intentID] = x
		return nil
	}); errors.Is(err, errNoChange) {
		pi, _ = s.paymentIntent(intentID)
		return s.planOrder(pi.OrgID, pi.InvoiceID)
	} else if errors.Is(err, errPaymentBusy) {
		return Order{}, errf(http.StatusConflict, "payment_in_progress", "this payment is already being confirmed")
	} else if err != nil {
		return Order{}, repoErr(err)
	}
	now := s.now()
	o := Order{
		ID: newID("ord_"), OrgID: pi.OrgID, PlanID: q.PlanID, Tier: q.Tier, Months: q.Months, Headcount: q.Headcount,
		Currency: "INR", UnitPrice: q.UnitPrice, Subtotal: q.Subtotal,
		GST: GSTLine{Label: q.GSTLabel, Rate: q.GSTRate, Amount: q.GST}, Amount: q.Amount,
		Status: "paid", TestMode: false, Label: "Paid online through " + pi.Provider, PriceNote: priceNote,
		RequestHash: q.requestHash, CreatedAt: now,
	}
	e := Entitlement{ID: newID("ent_"), OrgID: pi.OrgID, Tier: q.Tier, ValidFrom: now, ValidUntil: now.AddDate(0, q.Months, 0), OrderID: o.ID, TestMode: false}
	o.EntitlementID = e.ID
	o, err := s.repo.CreateOrder(o, e, func(seq int) string {
		return fmt.Sprintf("INV-%s-%06d", now.Format("200601"), seq)
	})
	if err != nil {
		_ = s.repo.AdminMutate(func(st *adminState) error {
			x := st.Payments.Intents[intentID]
			if x.Status == "fulfilling" {
				x.Status = "created"
				st.Payments.Intents[intentID] = x
			}
			return nil
		})
		return Order{}, repoErr(err)
	}
	if err := s.repo.AdminMutate(func(st *adminState) error {
		x := st.Payments.Intents[intentID]
		if x.InvoiceID != "" {
			return errNoChange
		}
		x.Status, x.PaymentID, x.InvoiceID, x.UpdatedAt = "paid", paymentID, o.ID, now
		st.Payments.Intents[intentID] = x
		return nil
	}); err != nil && !errors.Is(err, errNoChange) {
		return Order{}, repoErr(err)
	}
	s.auditSystem(pi.OrgID, "payment.captured", pi.ID, "plan order "+o.ID+" issued")
	return o, nil
}

var errPaymentBusy = errors.New("platform: payment in progress")

func (s *Server) planOrder(orgID, id string) (Order, *apiError) {
	orders, err := s.repo.ListOrders(orgID)
	if err != nil {
		return Order{}, repoErr(err)
	}
	for _, o := range orders {
		if o.ID == id {
			return o, nil
		}
	}
	return Order{}, errNotFoundAPI
}

// ---------- webhook ----------

type razorpayEvent struct {
	Event   string `json:"event"`
	Payload struct {
		Payment struct {
			Entity struct {
				ID          string `json:"id"`
				OrderID     string `json:"order_id"`
				Amount      int64  `json:"amount"`
				Currency    string `json:"currency"`
				ErrorCode   string `json:"error_code"`
				Description string `json:"error_description"`
			} `json:"entity"`
		} `json:"payment"`
		Refund struct {
			Entity struct {
				ID        string `json:"id"`
				PaymentID string `json:"payment_id"`
				Amount    int64  `json:"amount"`
			} `json:"entity"`
		} `json:"refund"`
	} `json:"payload"`
}

// POST /billing/payments/razorpay/webhook (public; signed)
func (s *Server) handleRazorpayWebhook(w http.ResponseWriter, r *http.Request, _ params, _ *authCtx) *apiError {
	p := s.paymentProvider()
	if p == nil {
		return errf(http.StatusServiceUnavailable, "online_payment_not_configured", "Online payment not configured")
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, maxJSONBody+1))
	if err != nil || len(body) > maxJSONBody {
		return errf(http.StatusBadRequest, "bad_request", "unreadable webhook body")
	}
	if !p.VerifyWebhook(body, r.Header.Get("X-Razorpay-Signature")) {
		return errf(http.StatusUnauthorized, "signature_invalid", "webhook signature did not verify")
	}
	eventID := strings.TrimSpace(r.Header.Get("X-Razorpay-Event-Id"))
	if !paymentIDRe.MatchString(eventID) {
		return errf(http.StatusBadRequest, "missing_event_id", "X-Razorpay-Event-Id is required")
	}
	var ev razorpayEvent
	if err := json.Unmarshal(body, &ev); err != nil {
		return errf(http.StatusBadRequest, "invalid_json", "webhook body is not JSON")
	}
	seen := false
	err = s.repo.AdminMutate(func(st *adminState) error {
		if _, ok := st.Payments.Events[eventID]; ok {
			seen = true
			return errNoChange
		}
		st.Payments.Events[eventID] = s.now()
		paymentPruneEvents(st.Payments.Events, 5000)
		return nil
	})
	if seen {
		writeJSON(w, http.StatusOK, map[string]any{"status": "duplicate", "event_id": eventID})
		return nil
	}
	if err != nil {
		return repoErr(err)
	}
	status := s.applyRazorpayEvent(ev)
	s.journalRazorpayOutcome(r.Context(), ev, status)
	writeJSON(w, http.StatusOK, map[string]any{"status": status, "event_id": eventID})
	return nil
}

// paymentPruneEvents keeps the newest n processed event ids.
func paymentPruneEvents(m map[string]time.Time, n int) {
	if len(m) <= n {
		return
	}
	type kv struct {
		k string
		t time.Time
	}
	all := make([]kv, 0, len(m))
	for k, t := range m {
		all = append(all, kv{k, t})
	}
	sort.Slice(all, func(i, j int) bool { return all[i].t.Before(all[j].t) })
	for _, x := range all[:len(all)-n] {
		delete(m, x.k)
	}
}

func (s *Server) applyRazorpayEvent(ev razorpayEvent) string {
	pay := ev.Payload.Payment.Entity
	switch ev.Event {
	case "payment.captured":
		pi, ok := s.intentByOrder(pay.OrderID)
		if !ok {
			return "unknown_order"
		}
		if !strings.EqualFold(pay.Currency, pi.Currency) {
			pay.Amount = -1 // a currency mismatch is an amount mismatch
		}
		if pi.Kind == "plan" {
			if _, e := s.fulfilPlanIntent(pi.ID, pay.ID, pay.Amount); e != nil {
				return e.Code
			}
			return "fulfilled"
		}
		if _, e := s.fulfilIntent(pi.ID, pay.ID, pay.Amount, "razorpay-webhook"); e != nil {
			return e.Code
		}
		return "fulfilled"
	case "payment.failed":
		pi, ok := s.intentByOrder(pay.OrderID)
		if !ok {
			return "unknown_order"
		}
		s.markIntent(pi.ID, func(x *PaymentIntent) bool {
			if x.InvoiceID != "" {
				return false // a later success already fulfilled it
			}
			x.Status, x.PaymentID, x.Error = "failed", pay.ID, truncate(strings.TrimSpace(pay.ErrorCode+" "+pay.Description), 200)
			return true
		})
		s.notify(pi.OrgID, "billing", "Online payment failed", "Nothing was charged or credited. You can try again or pay by bank transfer.", "/records/workspace/billing/payments")
		return "failed_recorded"
	case "refund.processed", "refund.created":
		return s.applyRefund(ev.Payload.Refund.Entity.PaymentID, ev.Payload.Refund.Entity.Amount)
	}
	return "ignored"
}

func (s *Server) markIntent(id string, fn func(x *PaymentIntent) bool) {
	now := s.now()
	_ = s.repo.AdminMutate(func(st *adminState) error {
		x, ok := st.Payments.Intents[id]
		if !ok || !fn(&x) {
			return errNoChange
		}
		x.UpdatedAt = now
		st.Payments.Intents[id] = x
		return nil
	})
}

// applyRefund takes back the credits a refund pays for (in proportion for a
// partial refund; never below zero) and marks the invoice.
func (s *Server) applyRefund(paymentID string, refundPaise int64) string {
	var pi PaymentIntent
	found := false
	_ = s.repo.AdminRead(func(st *adminState) {
		for _, x := range st.Payments.Intents {
			if x.PaymentID == paymentID && x.InvoiceID != "" {
				pi, found = x, true
			}
		}
	})
	if !found || refundPaise <= 0 {
		return "unknown_payment"
	}
	now := s.now()
	_ = s.repo.AdminMutate(func(st *adminState) error {
		x := st.Payments.Intents[pi.ID]
		left := x.AmountPaise - x.RefundedPaise
		if refundPaise > left {
			refundPaise = left
		}
		if refundPaise <= 0 {
			return errNoChange
		}
		x.RefundedPaise += refundPaise
		x.Status = "partially_refunded"
		if x.RefundedPaise >= x.AmountPaise {
			x.Status = "refunded"
		}
		x.UpdatedAt = now
		st.Payments.Intents[pi.ID] = x
		c := &st.Credits
		invs := c.Invoices[x.OrgID]
		for i := range invs {
			if invs[i].ID != x.InvoiceID {
				continue
			}
			invs[i].Status = x.Status
			take := int(int64(invs[i].Credits) * refundPaise / x.AmountPaise)
			wl := c.Wallets[x.OrgID]
			if take > wl.Purchased {
				take = wl.Purchased
			}
			wl.Purchased -= take
			c.Wallets[x.OrgID] = wl
			c.post(CreditTxn{OrgID: x.OrgID, At: now, Type: "payment_refund", Credits: -take, InvoiceID: x.InvoiceID,
				Note: fmt.Sprintf("payment refunded: ₹%s", fmtMoney(refundPaise))})
		}
		c.Invoices[x.OrgID] = invs
		return nil
	})
	s.auditSystem(pi.OrgID, "payment.refunded", pi.ID, "₹"+fmtMoney(refundPaise)+" refunded")
	s.notify(pi.OrgID, "billing", "Payment refunded: ₹"+fmtMoney(refundPaise), "The credits it paid for were taken back.", "/records/workspace/billing/payments")
	return "refund_recorded"
}

// ---------- bank transfer (manual) ----------

// POST /billing/payments/bank-transfer {checkout request} → an unpaid invoice
// to pay by bank transfer; credits follow when the platform records the
// payment.
func (s *Server) handleBankTransferInvoice(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	var req checkoutCreditReq
	if e := decodeJSON(r, &req); e != nil {
		return e
	}
	req.PaymentMethod = "test_card"
	inv, e := s.quote(a, &req)
	if e != nil {
		return e
	}
	now := s.now()
	err := s.repo.AdminMutate(func(st *adminState) error {
		c := &st.Credits
		number, _ := creditNextNumber(c, inv.Seller, now)
		inv.ID, inv.Number, inv.Date, inv.Status, inv.CreatedBy = newID("inv_"), number, now, "unpaid", a.User.Email
		inv.TestMode, inv.Label = false, "Unpaid — pay by bank transfer quoting the invoice number; credits are added when the payment is recorded"
		inv.Payment = Payment{Method: "bank_transfer", Status: "awaiting_transfer", Amount: inv.Total}
		c.Invoices[a.Org.ID] = append(c.Invoices[a.Org.ID], inv)
		return nil
	})
	if err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"invoice": inv})
	return nil
}

// POST /admin/billing/invoices/{id}/record-payment {org_id, reference, paid_on, amount}
// — the platform billing administrator records a received bank transfer.
func (s *Server) handleRecordBankPayment(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if e := adminPlatformOnly(a); e != nil {
		return e
	}
	var in struct {
		OrgID     string `json:"org_id"`
		Reference string `json:"reference"`
		PaidOn    string `json:"paid_on"`
		Amount    string `json:"amount"`
	}
	if e := decodeJSON(r, &in); e != nil {
		return e
	}
	ref, ok := cleanText(in.Reference, 60)
	f := map[string]string{}
	if !ok || len(ref) < 4 {
		f["reference"] = "The bank reference (UTR), 4 to 60 characters."
	}
	if !validDate(in.PaidOn) {
		f["paid_on"] = "The date the transfer arrived (YYYY-MM-DD)."
	}
	if len(f) > 0 {
		return &apiError{Status: http.StatusUnprocessableEntity, Code: "validation_failed", Msg: "check the highlighted fields", Extra: map[string]any{"fields": f}}
	}
	now := s.now()
	var out CreditInvoice
	var aerr *apiError
	var planID string
	_ = s.repo.AdminRead(func(st *adminState) {
		if x := creditFindInvoice(&st.Credits, in.OrgID, p["id"]); x != nil {
			planID = x.PlanID
		}
	})
	plan := s.creditPlanByID(planID)
	err := s.repo.AdminMutate(func(st *adminState) error {
		c := &st.Credits
		invs := c.Invoices[in.OrgID]
		for i := range invs {
			if invs[i].ID != p["id"] {
				continue
			}
			if invs[i].Status != "unpaid" {
				aerr = errf(http.StatusConflict, "not_unpaid", "invoice %s is %s", invs[i].Number, invs[i].Status)
				return errNoChange
			}
			if in.Amount != invs[i].Total {
				aerr = &apiError{Status: http.StatusUnprocessableEntity, Code: "amount_mismatch", Msg: "the amount received must equal the invoice total",
					Extra: map[string]any{"fields": map[string]string{"amount": "Expected " + invs[i].Total}}}
				return errNoChange
			}
			_, receipt := creditNextNumber(c, invs[i].Seller, now)
			invs[i].Status = "paid"
			invs[i].Payment = Payment{ID: newID("pay_"), Method: "bank_transfer", Status: "received", Amount: invs[i].Total, At: now, ReceiptNo: receipt, ProviderRef: ref}
			c.Invoices[in.OrgID] = invs
			creditApply(c, in.OrgID, invs[i], plan, now, a.User.Email)
			out = invs[i]
			return nil
		}
		aerr = errNotFoundAPI
		return errNoChange
	})
	if aerr != nil {
		return aerr
	}
	if err != nil {
		return repoErr(err)
	}
	s.auditSystem(in.OrgID, "payment.bank_transfer_recorded", out.ID, "invoice "+out.Number+" paid by bank transfer")
	s.notifyPaid(in.OrgID, out, "bank transfer")
	writeJSON(w, http.StatusOK, map[string]any{"invoice": out})
	return nil
}

// GET /admin/billing/unpaid — unpaid bank-transfer invoices of every org.
func (s *Server) handleUnpaidInvoices(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if e := adminPlatformOnly(a); e != nil {
		return e
	}
	names := s.orgNames()
	out := []map[string]any{}
	_ = s.repo.AdminRead(func(st *adminState) {
		for org, invs := range st.Credits.Invoices {
			for _, x := range invs {
				if x.Status == "unpaid" {
					out = append(out, map[string]any{"org_id": org, "org_name": names[org], "invoice": x})
				}
			}
		}
	})
	writeJSON(w, http.StatusOK, map[string]any{"items": out})
	return nil
}
