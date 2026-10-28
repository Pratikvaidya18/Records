// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

// Wage bridge to newwages.complymgmt.ai (OpenAPI 0.1.0, title comply-wage API).
//
// Live routes this client calls today:
//
//	POST /restructure/calculate
//	GET  /restructure/calculations/{request_id}
//
// The wages service has no public minimum-wage check yet. Records will call
// POST /restructure/minimum-wage-checks when that route is added beside the
// existing restructure routes. Until then a 404 is wages_http, not a rate.
//
// WAGES_BASE_URL empty: every call returns wages_unconfigured and does not
// invent a rate or a proposal. WAGES_ACCESS_TOKEN, when set, is sent as a
// bearer token because the live wages routes require a user JWT.
//
// A calculate result is a proposal. This client does not accept it and does
// not change what was paid. Payloads have no identity-document or bank fields.

const (
	// CodeWagesUnconfigured is returned when WAGES_BASE_URL is empty.
	CodeWagesUnconfigured = "wages_unconfigured"

	wageCheckPath          = "/restructure/minimum-wage-checks"
	wageCalculatePath      = "/restructure/calculate"
	wageCalculationPath    = "/restructure/calculations/"
	wageProposalDisclaimer = "This is a proposal from the wages module, not a change to wages paid, and not legal advice."
	wageBodyLimit          = 1 << 20
)

// ErrWagesUnconfigured is the structured error for an unset wages module.
var ErrWagesUnconfigured = &WageError{
	Code:    CodeWagesUnconfigured,
	Message: "WAGES_BASE_URL is empty; the wages module was not called and no rate or proposal was produced",
}

// WageError is a structured wages-module failure. Code is stable.
type WageError struct {
	Code       string
	Message    string
	HTTPStatus int
}

func (e *WageError) Error() string {
	if e == nil {
		return ""
	}
	if e.Message == "" {
		return e.Code
	}
	return e.Code + ": " + e.Message
}

func (e *WageError) Is(target error) bool {
	var t *WageError
	if !errors.As(target, &t) || t == nil || t.Code == "" {
		return false
	}
	return e != nil && e.Code == t.Code
}

// MWIncludible is how a pay component counts for a minimum-wage comparison.
// The values match the component master: Include, Exclude, Conditional, Review.
type MWIncludible string

const (
	MWInclude     MWIncludible = "Include"
	MWExclude     MWIncludible = "Exclude"
	MWConditional MWIncludible = "Conditional"
	MWReview      MWIncludible = "Review"
)

func (v MWIncludible) valid() bool {
	switch v {
	case MWInclude, MWExclude, MWConditional, MWReview:
		return true
	default:
		return false
	}
}

// WageComponent is one pay head sent to the wages module.
// AmountPaise is an exact integer of paise. There is no identity or bank data.
type WageComponent struct {
	Name         string       `json:"name"`
	AmountPaise  int64        `json:"amount_paise"`
	MWIncludible MWIncludible `json:"mw_includible"`
}

// MinimumWageCheckRequest is the body of POST /restructure/minimum-wage-checks.
// Field names match the wages restructure dimensions. That route is not in
// wages OpenAPI 0.1.0 yet; the wages service will add it later.
// Period is YYYY-MM. Components are the wage structure under check.
type MinimumWageCheckRequest struct {
	TenantID            string          `json:"tenant_id"`
	Period              string          `json:"period"`
	StateCode           string          `json:"state_code,omitempty"`
	Pincode             string          `json:"pincode,omitempty"`
	Zone                string          `json:"mw_zone,omitempty"`
	ScheduledEmployment string          `json:"scheduled_employment,omitempty"`
	Industry            string          `json:"industry,omitempty"`
	SkillCategory       string          `json:"skill_category,omitempty"`
	EffectiveDate       string          `json:"effective_date,omitempty"`
	Components          []WageComponent `json:"components"`
}

// WageCheckStatus is the outcome of one employee comparison.
// unknown means the module did not have a rate. It is not a zero rate.
type WageCheckStatus string

const (
	WageStatusShortfall WageCheckStatus = "shortfall"
	WageStatusMet       WageCheckStatus = "met"
	WageStatusUnknown   WageCheckStatus = "unknown"
)

// MinimumWageEmployeeResult is one employee row from a minimum-wage check.
// ComparableWagePaise and NotifiedRatePaise are omitted when unknown.
// A missing rate is nil, never a zero amount standing in for "not known".
type MinimumWageEmployeeResult struct {
	EmployeeRef         string          `json:"employee_ref"`
	Status              WageCheckStatus `json:"status"`
	ComparableWagePaise *int64          `json:"comparable_wage_paise,omitempty"`
	NotifiedRatePaise   *int64          `json:"notified_rate_paise,omitempty"`
	Citation            string          `json:"citation,omitempty"`
	EffectiveFrom       string          `json:"effective_from,omitempty"`
	EffectiveTo         string          `json:"effective_to,omitempty"`
}

// UnmarshalJSON keeps an unknown outcome from being stored as a zero rate.
// Omission, null, and a literal 0 beside status unknown all decode as nil.
// A non-zero rate beside unknown is rejected rather than shown as a rate.
func (r *MinimumWageEmployeeResult) UnmarshalJSON(data []byte) error {
	var raw struct {
		EmployeeRef         string          `json:"employee_ref"`
		Status              WageCheckStatus `json:"status"`
		ComparableWagePaise json.RawMessage `json:"comparable_wage_paise"`
		NotifiedRatePaise   json.RawMessage `json:"notified_rate_paise"`
		Citation            string          `json:"citation"`
		EffectiveFrom       string          `json:"effective_from"`
		EffectiveTo         string          `json:"effective_to"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	comp, err := decodeOptionalPaise(raw.ComparableWagePaise)
	if err != nil {
		return fmt.Errorf("comparable_wage_paise: %w", err)
	}
	note, err := decodeOptionalPaise(raw.NotifiedRatePaise)
	if err != nil {
		return fmt.Errorf("notified_rate_paise: %w", err)
	}
	if raw.Status == WageStatusUnknown {
		if (comp != nil && *comp != 0) || (note != nil && *note != 0) {
			return errors.New("status unknown must not include a notified or comparable rate")
		}
		comp, note = nil, nil
	}
	*r = MinimumWageEmployeeResult{
		EmployeeRef:         raw.EmployeeRef,
		Status:              raw.Status,
		ComparableWagePaise: comp,
		NotifiedRatePaise:   note,
		Citation:            raw.Citation,
		EffectiveFrom:       raw.EffectiveFrom,
		EffectiveTo:         raw.EffectiveTo,
	}
	return nil
}

// MinimumWageCheckResponse is the decoded minimum-wage check.
type MinimumWageCheckResponse struct {
	Employees []MinimumWageEmployeeResult `json:"employees"`
}

// RestructureStatus is the lifecycle of a wages-module proposal.
// This bridge can observe accepted and rejected, but it cannot cause them.
type RestructureStatus string

const (
	RestructureProposal RestructureStatus = "proposal"
	RestructureAccepted RestructureStatus = "accepted"
	RestructureRejected RestructureStatus = "rejected"
)

// RestructureComponent is one proposed pay head. AmountPaise is null when
// the module did not state an amount; null is not stored as zero.
type RestructureComponent struct {
	Name         string       `json:"name"`
	AmountPaise  *int64       `json:"amount_paise"`
	MWIncludible MWIncludible `json:"mw_includible,omitempty"`
}

// RestructureBases are statutory bases in paise. A nil pointer is JSON null:
// the base is not known, and it must not be read as zero paise.
type RestructureBases struct {
	PFPaise       *int64 `json:"pf_paise"`
	ESIPaise      *int64 `json:"esi_paise"`
	GratuityPaise *int64 `json:"gratuity_paise"`
}

// Restructure is a wages-module proposal (or a later observed decision).
// Disclaimer is returned for the caller to store with the proposal. This
// bridge does not persist it and does not accept the proposal.
type Restructure struct {
	ID          string                 `json:"id"`
	Status      RestructureStatus      `json:"status"`
	Assumptions []string               `json:"assumptions"`
	Components  []RestructureComponent `json:"components"`
	Bases       RestructureBases       `json:"bases"`
	Disclaimer  string                 `json:"disclaimer"`
}

// WageCalculateRequest is POST /restructure/calculate on the wages service.
// Amounts are annual rupees, as that API requires. EmployeeID is an opaque
// code, not an identity document. Exactly one of gross or basic is required,
// and both CTC and net must be greater than zero.
type WageCalculateRequest struct {
	EmployeeID             string `json:"employee_id,omitempty"`
	GrossAnnualRupees      int64  `json:"gross_annual_rupees,omitempty"`
	BasicAnnualRupees      int64  `json:"basic_annual_rupees,omitempty"`
	CTCAnnualRupees        int64  `json:"ctc_annual_rupees"`
	NetAnnualRupees        int64  `json:"net_annual_rupees"`
	StateCode              string `json:"state_code,omitempty"`
	Pincode                string `json:"pincode,omitempty"`
	SkillCategory          string `json:"skill_category,omitempty"`
	ScheduledEmployment    string `json:"scheduled_employment,omitempty"`
	EffectiveDate          string `json:"effective_date,omitempty"`
	Industry               string `json:"industry,omitempty"`
	EstablishmentHeadcount int    `json:"establishment_headcount,omitempty"`
}

// wageCalculateWire is the part of RestructureCalculateResponse this bridge
// stores. The full scenario sheets stay on the wages service.
type wageCalculateWire struct {
	RequestID          string   `json:"request_id"`
	ID                 string   `json:"id"`
	Warnings           []string `json:"warnings"`
	RecommendedProfile string   `json:"recommended_profile"`
}

// WageBridge calls the wages module. The zero client is unconfigured.
type WageBridge struct {
	baseURL string
	token   string
	client  *http.Client
}

// NewWageBridge reads WAGES_BASE_URL. An empty value leaves the client
// unconfigured; calls then fail with wages_unconfigured and make no HTTP request.
func NewWageBridge() *WageBridge {
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("WAGES_BASE_URL")), "/")
	return &WageBridge{
		baseURL: base,
		token:   strings.TrimSpace(os.Getenv("WAGES_ACCESS_TOKEN")),
		client:  &http.Client{Timeout: 20 * time.Second},
	}
}

func (b *WageBridge) unconfigured() error {
	if b == nil || b.baseURL == "" {
		return ErrWagesUnconfigured
	}
	return nil
}

var wagePeriodRe = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

func validateWagePeriod(period string) error {
	if !wagePeriodRe.MatchString(period) {
		return &WageError{Code: "invalid_request", Message: "period must be YYYY-MM"}
	}
	return nil
}

func validateWageComponents(cs []WageComponent) error {
	for _, c := range cs {
		if strings.TrimSpace(c.Name) == "" {
			return &WageError{Code: "invalid_request", Message: "component name is required"}
		}
		if c.AmountPaise < 0 {
			return &WageError{Code: "invalid_request", Message: "amount_paise must not be negative"}
		}
		if !c.MWIncludible.valid() {
			return &WageError{Code: "invalid_request", Message: "mw_includible must be Include, Exclude, Conditional or Review"}
		}
	}
	return nil
}

// CheckMinimumWage posts the check and decodes each employee outcome.
// On failure the returned response is empty: no rate is filled in.
func (b *WageBridge) CheckMinimumWage(ctx context.Context, req MinimumWageCheckRequest) (MinimumWageCheckResponse, error) {
	if err := b.unconfigured(); err != nil {
		return MinimumWageCheckResponse{}, err
	}
	if strings.TrimSpace(req.TenantID) == "" {
		return MinimumWageCheckResponse{}, &WageError{Code: "invalid_request", Message: "tenant_id is required"}
	}
	if err := validateWagePeriod(req.Period); err != nil {
		return MinimumWageCheckResponse{}, err
	}
	if err := validateWageComponents(req.Components); err != nil {
		return MinimumWageCheckResponse{}, err
	}
	runID := wageHandoffRunID(req.TenantID, req.Period)
	noteWageHandoff(ctx, req.TenantID, runID, "sent")
	var out MinimumWageCheckResponse
	if err := b.doJSON(ctx, http.MethodPost, wageCheckPath, req, &out); err != nil {
		noteWageHandoff(ctx, req.TenantID, runID, "failed")
		return MinimumWageCheckResponse{}, err
	}
	if err := out.validate(); err != nil {
		noteWageHandoff(ctx, req.TenantID, runID, "failed")
		return MinimumWageCheckResponse{}, err
	}
	noteWageHandoff(ctx, req.TenantID, runID, "returned")
	return out, nil
}

func (r MinimumWageCheckResponse) validate() error {
	for _, e := range r.Employees {
		switch e.Status {
		case WageStatusShortfall, WageStatusMet, WageStatusUnknown:
		default:
			return &WageError{Code: "wages_bad_response", Message: "wage check status must be shortfall, met or unknown"}
		}
		if strings.TrimSpace(e.EmployeeRef) == "" {
			return &WageError{Code: "wages_bad_response", Message: "wage check employee_ref is required"}
		}
		if e.Status == WageStatusUnknown && (e.ComparableWagePaise != nil || e.NotifiedRatePaise != nil) {
			return &WageError{Code: "wages_bad_response", Message: "unknown wage check must not carry a rate"}
		}
	}
	return nil
}

// StartRestructure posts POST /restructure/calculate and treats the stored
// request as a proposal. It does not accept the proposal.
func (b *WageBridge) StartRestructure(ctx context.Context, req WageCalculateRequest) (Restructure, error) {
	if err := b.unconfigured(); err != nil {
		return Restructure{}, err
	}
	if req.GrossAnnualRupees <= 0 && req.BasicAnnualRupees <= 0 {
		return Restructure{}, &WageError{Code: "invalid_request", Message: "gross_annual_rupees or basic_annual_rupees is required"}
	}
	if req.GrossAnnualRupees > 0 && req.BasicAnnualRupees > 0 {
		return Restructure{}, &WageError{Code: "invalid_request", Message: "send gross_annual_rupees or basic_annual_rupees, not both"}
	}
	if req.CTCAnnualRupees <= 0 || req.NetAnnualRupees <= 0 {
		return Restructure{}, &WageError{Code: "invalid_request", Message: "ctc_annual_rupees and net_annual_rupees must be greater than zero"}
	}
	var wire wageCalculateWire
	if err := b.doJSON(ctx, http.MethodPost, wageCalculatePath, req, &wire); err != nil {
		return Restructure{}, err
	}
	return wire.asProposal()
}

// GetRestructure reads GET /restructure/calculations/{request_id}.
// It does not change the proposal.
func (b *WageBridge) GetRestructure(ctx context.Context, id string) (Restructure, error) {
	if err := b.unconfigured(); err != nil {
		return Restructure{}, err
	}
	id = strings.TrimSpace(id)
	if id == "" || strings.Contains(id, "/") || strings.Contains(id, "..") {
		return Restructure{}, &WageError{Code: "invalid_request", Message: "restructure id is required"}
	}
	var wire wageCalculateWire
	if err := b.doJSON(ctx, http.MethodGet, wageCalculationPath+url.PathEscape(id), nil, &wire); err != nil {
		return Restructure{}, err
	}
	if strings.TrimSpace(wire.RequestID) == "" && strings.TrimSpace(wire.ID) == "" {
		wire.RequestID = id
	}
	return wire.asProposal()
}

func (w wageCalculateWire) asProposal() (Restructure, error) {
	id := strings.TrimSpace(w.RequestID)
	if id == "" {
		id = strings.TrimSpace(w.ID)
	}
	if id == "" {
		return Restructure{}, &WageError{Code: "wages_bad_response", Message: "restructure response has no request_id"}
	}
	return Restructure{
		ID:          id,
		Status:      RestructureProposal,
		Assumptions: append([]string(nil), w.Warnings...),
		Disclaimer:  wageProposalDisclaimer,
	}, nil
}

func (b *WageBridge) doJSON(ctx context.Context, method, path string, body any, dest any) error {
	if err := b.unconfigured(); err != nil {
		return err
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var rdr io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return &WageError{Code: "invalid_request", Message: "could not encode wages request"}
		}
		rdr = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, b.baseURL+path, rdr)
	if err != nil {
		return &WageError{Code: "invalid_request", Message: "could not build wages request"}
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	if b.token != "" {
		req.Header.Set("Authorization", "Bearer "+b.token)
	}
	res, err := b.client.Do(req)
	if err != nil {
		return &WageError{Code: "wages_unreachable", Message: "wages module was not reached"}
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(res.Body, wageBodyLimit+1))
	if err != nil {
		return &WageError{Code: "wages_bad_response", Message: "could not read wages response"}
	}
	if len(raw) > wageBodyLimit {
		return &WageError{Code: "wages_bad_response", Message: "wages response is too large"}
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		code, msg := wageHTTPError(res.StatusCode, raw)
		return &WageError{Code: code, Message: msg, HTTPStatus: res.StatusCode}
	}
	if dest == nil {
		return nil
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return &WageError{Code: "wages_bad_response", Message: "wages response was empty"}
	}
	if err := json.Unmarshal(raw, dest); err != nil {
		return &WageError{Code: "wages_bad_response", Message: "wages response was not the expected JSON"}
	}
	return nil
}

func wageHTTPError(status int, raw []byte) (string, string) {
	var api struct {
		Code    string `json:"code"`
		Error   string `json:"error"`
		Message string `json:"message"`
	}
	_ = json.Unmarshal(raw, &api)
	code := strings.TrimSpace(api.Code)
	if code == "" {
		code = "wages_http"
	}
	msg := strings.TrimSpace(api.Error)
	if msg == "" {
		msg = strings.TrimSpace(api.Message)
	}
	if msg == "" {
		msg = fmt.Sprintf("wages service returned HTTP %d", status)
	}
	return code, msg
}

// decodeOptionalPaise treats omission and null as unknown (nil).
// A JSON number, including 0, is a known amount and is returned as a pointer.
func decodeOptionalPaise(raw json.RawMessage) (*int64, error) {
	if len(bytes.TrimSpace(raw)) == 0 || bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var n json.Number
	if err := dec.Decode(&n); err != nil {
		return nil, err
	}
	if dec.More() {
		return nil, errors.New("trailing data")
	}
	v, err := n.Int64()
	if err != nil {
		return nil, errors.New("amount must be integer paise")
	}
	return &v, nil
}
