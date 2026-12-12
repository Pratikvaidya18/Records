// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestWageBridgeUnconfigured(t *testing.T) {
	t.Setenv("WAGES_BASE_URL", "")
	b := NewWageBridge()
	var calls int
	b.client = &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
		calls++
		t.Errorf("HTTP call %d while WAGES_BASE_URL is unset", calls)
		return nil, errors.New("wages module must not be called")
	})}

	ctx := context.Background()
	check, err := b.CheckMinimumWage(ctx, MinimumWageCheckRequest{TenantID: "ten_1", Period: "2026-08"})
	if !errors.Is(err, ErrWagesUnconfigured) || wageErrCode(err) != CodeWagesUnconfigured {
		t.Fatalf("check error = %v, want wages_unconfigured", err)
	}
	if check.Employees != nil || checkHasRate(check) {
		t.Fatalf("unconfigured check invented a result: %+v", check)
	}

	proposal, err := b.StartRestructure(ctx, WageCalculateRequest{})
	if !errors.Is(err, ErrWagesUnconfigured) || wageErrCode(err) != CodeWagesUnconfigured {
		t.Fatalf("start error = %v, want wages_unconfigured", err)
	}
	if proposal.ID != "" || proposal.Status != "" || proposal.Disclaimer != "" {
		t.Fatalf("unconfigured start invented a proposal: %+v", proposal)
	}

	got, err := b.GetRestructure(ctx, "rst_should_not_fetch")
	if !errors.Is(err, ErrWagesUnconfigured) || wageErrCode(err) != CodeWagesUnconfigured {
		t.Fatalf("get error = %v, want wages_unconfigured", err)
	}
	if got.ID != "" || got.Status != "" {
		t.Fatalf("unconfigured get invented a proposal: %+v", got)
	}
	if calls != 0 {
		t.Fatalf("HTTP calls = %d, want 0", calls)
	}
	assertNoIdentityOrBankFields(t,
		reflect.TypeOf(MinimumWageCheckRequest{}),
		reflect.TypeOf(WageComponent{}),
		reflect.TypeOf(WageCalculateRequest{}),
		reflect.TypeOf(MinimumWageEmployeeResult{}),
		reflect.TypeOf(Restructure{}),
		reflect.TypeOf(RestructureComponent{}),
		reflect.TypeOf(RestructureBases{}),
	)
}

func TestWageBridgeUnknownRateIsNotZero(t *testing.T) {
	var hits int
	var reqBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits++
		if r.Method != http.MethodPost || r.URL.Path != "/restructure/minimum-wage-checks" {
			http.NotFound(w, r)
			return
		}
		if ct := r.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
			http.Error(w, "content type", http.StatusUnsupportedMediaType)
			return
		}
		reqBody, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"employees": [
				{
					"employee_ref": "emp_unknown",
					"status": "unknown",
					"citation": "no notified rate on file for this zone",
					"effective_from": "2026-04-01",
					"effective_to": "2026-09-30"
				},
				{
					"employee_ref": "emp_met",
					"status": "met",
					"comparable_wage_paise": 1600000,
					"notified_rate_paise": 1576600,
					"citation": "illustrative notified rate",
					"effective_from": "2026-07-01",
					"effective_to": "2026-12-31"
				}
			]
		}`)
	}))
	defer srv.Close()

	t.Setenv("WAGES_BASE_URL", srv.URL)
	b := NewWageBridge()
	res, err := b.CheckMinimumWage(context.Background(), MinimumWageCheckRequest{
		TenantID:            "ten_1",
		Period:              "2026-08",
		StateCode:           "MH",
		Pincode:             "400001",
		Zone:                "I",
		ScheduledEmployment: "Shops and Commercial Establishments",
		SkillCategory:       "skilled",
		Components: []WageComponent{
			{Name: "basic", AmountPaise: 1400000, MWIncludible: MWInclude},
			{Name: "hra", AmountPaise: 200000, MWIncludible: MWExclude},
			{Name: "special", AmountPaise: 0, MWIncludible: MWConditional},
			{Name: "other", AmountPaise: 100, MWIncludible: MWReview},
		},
	})
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	assertJSONHasNoIdentityKeys(t, reqBody)
	if hits != 1 {
		t.Fatalf("server hits = %d, want 1", hits)
	}
	if len(res.Employees) != 2 {
		t.Fatalf("employees = %d", len(res.Employees))
	}
	unknown := res.Employees[0]
	if unknown.EmployeeRef != "emp_unknown" || unknown.Status != WageStatusUnknown {
		t.Fatalf("unknown row = %+v", unknown)
	}
	if unknown.NotifiedRatePaise != nil {
		t.Fatalf("notified rate = %d, unknown must not decode as zero or any rate", *unknown.NotifiedRatePaise)
	}
	if unknown.ComparableWagePaise != nil {
		t.Fatalf("comparable wage = %d, unknown must not decode as zero or any rate", *unknown.ComparableWagePaise)
	}
	encoded, err := json.Marshal(unknown)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(encoded, []byte(`"notified_rate_paise":0`)) || bytes.Contains(encoded, []byte(`"comparable_wage_paise":0`)) {
		t.Fatalf("unknown encoded as zero: %s", encoded)
	}
	met := res.Employees[1]
	if met.Status != WageStatusMet || met.NotifiedRatePaise == nil || *met.NotifiedRatePaise != 1576600 {
		t.Fatalf("met row = %+v", met)
	}
	if met.ComparableWagePaise == nil || *met.ComparableWagePaise != 1600000 {
		t.Fatalf("met comparable = %+v", met.ComparableWagePaise)
	}
}

func TestWageBridgeStartRestructureProposalID(t *testing.T) {
	const wantID = "rst_proposal_1"
	var posts, gets int
	var reqBody []byte
	var mu sync.Mutex
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/restructure/calculate":
			body, _ := io.ReadAll(r.Body)
			mu.Lock()
			posts++
			reqBody = body
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"request_id":          wantID,
				"recommended_profile": "ctc_neutral",
				"warnings":            []string{"confirm the notified rate for this scheduled employment"},
				"scenarios":           []any{},
			})
		case r.Method == http.MethodGet && r.URL.Path == "/restructure/calculations/"+wantID:
			mu.Lock()
			gets++
			mu.Unlock()
			_ = json.NewEncoder(w).Encode(map[string]any{
				"request_id":          wantID,
				"recommended_profile": "ctc_neutral",
				"warnings":            []string{"confirm the notified rate for this scheduled employment"},
			})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	t.Setenv("WAGES_BASE_URL", srv.URL+"/")
	b := NewWageBridge()
	got, err := b.StartRestructure(context.Background(), WageCalculateRequest{
		EmployeeID:          "emp_opaque_1",
		GrossAnnualRupees:   600000,
		CTCAnnualRupees:     660000,
		NetAnnualRupees:     480000,
		StateCode:           "MH",
		Pincode:             "400001",
		SkillCategory:       "skilled",
		ScheduledEmployment: "Shops and Commercial Establishments",
		EffectiveDate:       "2026-08-01",
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	mu.Lock()
	body := append([]byte(nil), reqBody...)
	postN := posts
	mu.Unlock()
	assertJSONHasNoIdentityKeys(t, body)
	if got.ID != wantID {
		t.Fatalf("proposal id = %q, want %q", got.ID, wantID)
	}
	if got.Status != RestructureProposal {
		t.Fatalf("status = %q, want proposal", got.Status)
	}
	if postN != 1 {
		t.Fatalf("posts = %d, want 1", postN)
	}
	if got.Disclaimer != wageProposalDisclaimer {
		t.Fatalf("disclaimer = %q", got.Disclaimer)
	}
	if len(got.Assumptions) != 1 {
		t.Fatalf("assumptions = %+v", got.Assumptions)
	}

	again, err := b.GetRestructure(context.Background(), wantID)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if again.ID != wantID || again.Status != RestructureProposal {
		t.Fatalf("get = %+v", again)
	}
	mu.Lock()
	getN := gets
	mu.Unlock()
	if getN != 1 {
		t.Fatalf("gets = %d, want 1", getN)
	}
}

func wageErrCode(err error) string {
	var we *WageError
	if errors.As(err, &we) {
		return we.Code
	}
	return ""
}

func checkHasRate(r MinimumWageCheckResponse) bool {
	for _, e := range r.Employees {
		if e.ComparableWagePaise != nil || e.NotifiedRatePaise != nil || e.Status != "" {
			return true
		}
	}
	return false
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func assertNoIdentityOrBankFields(t *testing.T, types ...reflect.Type) {
	t.Helper()
	banned := []string{
		"aadhaar", "aadhar", "passport", "ifsc", "uan", "esic", "voter", "micr", "upi",
		"bank", "accountnumber", "account_number", "pannumber", "pan_number", "pancard",
	}
	seen := map[reflect.Type]bool{}
	var walk func(reflect.Type)
	walk = func(typ reflect.Type) {
		if typ == nil || seen[typ] {
			return
		}
		for typ.Kind() == reflect.Pointer {
			typ = typ.Elem()
		}
		if typ.Kind() != reflect.Struct || seen[typ] {
			return
		}
		seen[typ] = true
		for i := 0; i < typ.NumField(); i++ {
			f := typ.Field(i)
			name := strings.ToLower(f.Name + " " + f.Tag.Get("json"))
			for _, b := range banned {
				if strings.Contains(name, b) {
					t.Errorf("%s.%s looks like an identity-document or bank field", typ.Name(), f.Name)
				}
			}
			walk(f.Type)
		}
	}
	for _, typ := range types {
		walk(typ)
	}
}

func assertJSONHasNoIdentityKeys(t *testing.T, raw []byte) {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("request json: %v", err)
	}
	banned := []string{"aadhaar", "aadhar", "passport", "ifsc", "uan", "esic", "voter", "micr", "upi", "bank", "pan", "account_number"}
	var walk func(any)
	walk = func(n any) {
		switch x := n.(type) {
		case map[string]any:
			for k, child := range x {
				lk := strings.ToLower(k)
				for _, b := range banned {
					if lk == b || strings.Contains(lk, b) {
						t.Errorf("request JSON key %q is not allowed on the wages bridge", k)
					}
				}
				walk(child)
			}
		case []any:
			for _, child := range x {
				walk(child)
			}
		}
	}
	walk(v)
}

func TestWageBridgeNotFoundIsErrorNotZeroRate(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		switch r.URL.Path {
		case wageCheckPath:
			_, _ = io.WriteString(w, `{
				"employees": [{
					"employee_ref": "emp_404",
					"status": "met",
					"notified_rate_paise": 0,
					"comparable_wage_paise": 0
				}]
			}`)
		default:
			_, _ = io.WriteString(w, `{
				"request_id": "rst_404",
				"status": "accepted",
				"components": [{"name": "basic", "amount_paise": 0}],
				"bases": {"pf_paise": 0, "esi_paise": 0, "gratuity_paise": 0}
			}`)
		}
	}))
	defer srv.Close()

	t.Setenv("WAGES_BASE_URL", srv.URL)
	b := NewWageBridge()
	ctx := context.Background()

	check, err := b.CheckMinimumWage(ctx, MinimumWageCheckRequest{
		TenantID: "ten_1",
		Period:   "2026-08",
		Components: []WageComponent{
			{Name: "basic", AmountPaise: 100, MWIncludible: MWInclude},
		},
	})
	if wageErrCode(err) != "wages_http" {
		t.Fatalf("check error = %v, want wages_http", err)
	}
	var we *WageError
	if !errors.As(err, &we) || we.HTTPStatus != http.StatusNotFound {
		t.Fatalf("check error = %v, want HTTP 404", err)
	}
	if check.Employees != nil || checkHasRate(check) {
		t.Fatalf("404 decoded as a rate: %+v", check)
	}

	proposal, err := b.StartRestructure(ctx, WageCalculateRequest{
		GrossAnnualRupees: 600000,
		CTCAnnualRupees:   660000,
		NetAnnualRupees:   480000,
	})
	if wageErrCode(err) != "wages_http" {
		t.Fatalf("start error = %v, want wages_http", err)
	}
	if !errors.As(err, &we) || we.HTTPStatus != http.StatusNotFound {
		t.Fatalf("start error = %v, want HTTP 404", err)
	}
	assertNotAcceptedOrZeroPay(t, proposal)

	got, err := b.GetRestructure(ctx, "rst_404")
	if wageErrCode(err) != "wages_http" {
		t.Fatalf("get error = %v, want wages_http", err)
	}
	assertNotAcceptedOrZeroPay(t, got)
}

func TestWageBridgeCalculateStaysProposal(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != wageCalculatePath {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{
			"request_id": "rst_proposal_only",
			"status": "accepted",
			"warnings": ["not a pay change"],
			"components": [{"name": "basic", "amount_paise": 0}],
			"bases": {"pf_paise": 0, "esi_paise": 0, "gratuity_paise": 0}
		}`)
	}))
	defer srv.Close()

	t.Setenv("WAGES_BASE_URL", srv.URL)
	got, err := NewWageBridge().StartRestructure(context.Background(), WageCalculateRequest{
		GrossAnnualRupees: 600000,
		CTCAnnualRupees:   660000,
		NetAnnualRupees:   480000,
	})
	if err != nil {
		t.Fatalf("start: %v", err)
	}
	if got.ID != "rst_proposal_only" || got.Status != RestructureProposal {
		t.Fatalf("status = %q, want proposal; result %+v", got.Status, got)
	}
	assertNotAcceptedOrZeroPay(t, got)
	if len(got.Components) != 0 {
		t.Fatalf("calculate copied pay figures: %+v", got.Components)
	}
	if got.Bases.PFPaise != nil || got.Bases.ESIPaise != nil || got.Bases.GratuityPaise != nil {
		t.Fatalf("calculate copied bases: %+v", got.Bases)
	}
}

func assertNotAcceptedOrZeroPay(t *testing.T, r Restructure) {
	t.Helper()
	if r.Status == RestructureAccepted {
		t.Fatalf("accepted pay change: %+v", r)
	}
	for _, c := range r.Components {
		if c.AmountPaise != nil && *c.AmountPaise == 0 {
			t.Fatalf("zero component rate: %+v", c)
		}
	}
	for _, p := range []*int64{r.Bases.PFPaise, r.Bases.ESIPaise, r.Bases.GratuityPaise} {
		if p != nil && *p == 0 {
			t.Fatalf("zero statutory base: %+v", r.Bases)
		}
	}
}
