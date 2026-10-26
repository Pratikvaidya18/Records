// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package svc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"
)

// Client calls services over their HTTP API. Every caller uses it: an
// external module with its own key and base URL, and Records itself with
// InProcess (same requests, same checks, no network).
type Client struct {
	BaseURL string // "https://svc.example" or "" with InProcess
	Key     string // "<account id>.<secret>"
	HTTP    *http.Client
}

// InProcess returns an HTTP client that serves requests with h directly.
func InProcess(h http.Handler) *http.Client {
	return &http.Client{Transport: inProcess{h}, Timeout: 5 * time.Minute}
}

type inProcess struct{ h http.Handler }

func (t inProcess) RoundTrip(r *http.Request) (*http.Response, error) {
	rec := httptest.NewRecorder()
	t.h.ServeHTTP(rec, r)
	return rec.Result(), nil
}

// CallOptions are the per-call headers.
type CallOptions struct {
	Tenant         string // required
	Entitlement    string // signed entitlement token, optional
	IdempotencyKey string
	RequestID      string
}

// APIError is a non-2xx answer.
type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string { return fmt.Sprintf("svc %d %s: %s", e.Status, e.Code, e.Message) }

func (c *Client) base() string {
	if c.BaseURL == "" {
		return "http://in-process"
	}
	return strings.TrimRight(c.BaseURL, "/")
}

func (c *Client) do(ctx context.Context, method, path string, o CallOptions, in, out any) (int, error) {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return 0, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base()+path, body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Key)
	req.Header.Set(HeaderTenant, o.Tenant)
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if o.Entitlement != "" {
		req.Header.Set(HeaderEntitlement, o.Entitlement)
	}
	if o.IdempotencyKey != "" {
		req.Header.Set(HeaderIdempotency, o.IdempotencyKey)
	}
	if o.RequestID != "" {
		req.Header.Set(HeaderRequestID, o.RequestID)
	}
	hc := c.HTTP
	if hc == nil {
		hc = &http.Client{Timeout: 5 * time.Minute}
	}
	resp, err := hc.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64<<20))
	if err != nil {
		return resp.StatusCode, err
	}
	if resp.StatusCode/100 != 2 {
		var e struct {
			Error Error `json:"error"`
		}
		_ = json.Unmarshal(b, &e)
		return resp.StatusCode, &APIError{Status: resp.StatusCode, Code: e.Error.Code, Message: e.Error.Message}
	}
	if out != nil {
		if err := json.Unmarshal(b, out); err != nil {
			return resp.StatusCode, fmt.Errorf("svc: decode %s: %w", path, err)
		}
	}
	return resp.StatusCode, nil
}

// Call runs service/op synchronously (POST /svc/<service>/v1/<op>).
func (c *Client) Call(ctx context.Context, service, op string, o CallOptions, in, out any) error {
	_, err := c.do(ctx, http.MethodPost, "/svc/"+service+"/v1/"+op, o, in, out)
	return err
}

// Submit starts an asynchronous job.
func (c *Client) Submit(ctx context.Context, service, op string, o CallOptions, in any, callbackURL string) (JobStatus, error) {
	var js JobStatus
	_, err := c.do(ctx, http.MethodPost, "/svc/"+service+"/v1/jobs", o, map[string]any{"operation": op, "input": in, "callback_url": callbackURL}, &js)
	return js, err
}

// Job reads a job's status.
func (c *Client) Job(ctx context.Context, service, id string, o CallOptions) (JobStatus, error) {
	var js JobStatus
	_, err := c.do(ctx, http.MethodGet, "/svc/"+service+"/v1/jobs/"+id, o, nil, &js)
	return js, err
}

// Wait polls a job until it finishes or ctx ends.
func (c *Client) Wait(ctx context.Context, service, id string, o CallOptions, every time.Duration) (JobStatus, error) {
	for {
		js, err := c.Job(ctx, service, id, o)
		if err != nil {
			return js, err
		}
		if js.Status == "succeeded" || js.Status == "failed" {
			return js, nil
		}
		select {
		case <-ctx.Done():
			return js, errors.New("svc: job did not finish in time")
		case <-time.After(every):
		}
	}
}
