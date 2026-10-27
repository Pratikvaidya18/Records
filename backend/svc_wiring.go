// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package main

import (
	"crypto/rand"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	"interim-registers/compliance"
	"interim-registers/platform"
	"interim-registers/svc"
	"interim-registers/svc/catalog"
	"interim-registers/svc/docreview"
)

// wireServices connects Records to the reusable services
// (docs/project/SERVICES.md). With RECORDS_SVC_URL set, Records calls a
// separate records-svc with the key in RECORDS_SVC_KEY_FILE and signs plan
// entitlements with RECORDS_SVC_ENTITLEMENT_KEY_FILE. Otherwise it hosts the
// services in process under /svc/ (for other modules: accounts from
// RECORDS_SVC_ACCOUNTS_FILE) and calls them through the same client with its
// own service account. The returned handler serves /api/v2/ and /svc/.
func wireServices(srv *platform.Server, eng *compliance.Engine, getenv func(string) string) (http.Handler, func(), error) {
	v2 := srv.Handler()
	if url := getenv("RECORDS_SVC_URL"); url != "" {
		keyFile := getenv("RECORDS_SVC_KEY_FILE")
		if keyFile == "" {
			return nil, nil, errors.New("RECORDS_SVC_URL needs RECORDS_SVC_KEY_FILE (Records' service account key)")
		}
		key, err := os.ReadFile(keyFile) // #nosec G304 -- operator-configured secret file
		if err != nil {
			return nil, nil, fmt.Errorf("RECORDS_SVC_KEY_FILE: %w", err)
		}
		ent, err := catalog.EntitlementKeyFromEnv(getenv)
		if err != nil {
			return nil, nil, err
		}
		if ent == nil {
			return nil, nil, errors.New("RECORDS_SVC_URL needs RECORDS_SVC_ENTITLEMENT_KEY_FILE to sign plan entitlements")
		}
		srv.SetServices(&svc.Client{BaseURL: url, Key: strings.TrimSpace(string(key))}, ent)
		return v2, func() {}, nil
	}
	key, hash := svc.NewKey("sa_records_platform")
	self := svc.Account{ID: "sa_records_platform", Module: "records", Scopes: []string{"validation:*", "reconciliation:*", "docreview:*", "ai:*"}, Tenants: []string{"*"}, KeyHash: hash, RatePerMinute: 6000}
	cfg, err := catalog.HostConfigFromEnv(getenv, self)
	if err != nil {
		return nil, nil, err
	}
	if cfg.EntitlementKey == nil { // in process only: a per-process key
		cfg.EntitlementKey = make([]byte, 32)
		if _, err := rand.Read(cfg.EntitlementKey); err != nil {
			return nil, nil, err
		}
	}
	names, withAI := svcNamesWithoutAI(getenv("RECORDS_SVC_SERVICES"))
	var services []*svc.Service
	if names != "-" {
		if services, err = catalog.Services(eng, names); err != nil {
			return nil, nil, err
		}
	}
	// The AI service (D-026) grounds its answers in Records' own data, so the
	// Records process hosts it; other modules reach it on this host.
	if withAI {
		services = append(services, srv.AIService())
	}
	// workstream DR: the document review service keeps its submissions, files
	// and MySpace cards in Records, so it is hosted only here, in process.
	services = append(services, docreview.New(srv.DocReviewBackend()))
	host, err := svc.NewHost(cfg, services...)
	if err != nil {
		return nil, nil, err
	}
	client := &svc.Client{Key: key, HTTP: svc.InProcess(host)}
	srv.SetServices(client, cfg.EntitlementKey)
	srv.UseAIService(client)
	mux := http.NewServeMux()
	mux.Handle("/svc/", host)
	mux.Handle("/", v2)
	return mux, host.Close, nil
}

// svcNamesWithoutAI splits the AI service off RECORDS_SVC_SERVICES (the
// catalog does not build it: it needs the Records server). "-" means no
// catalog service was named.
func svcNamesWithoutAI(names string) (string, bool) {
	if n := strings.TrimSpace(names); n == "" || n == "all" {
		return n, true
	}
	var rest []string
	withAI := false
	for _, n := range strings.Split(names, ",") {
		if n = strings.TrimSpace(n); n == "ai" {
			withAI = true
		} else if n != "" {
			rest = append(rest, n)
		}
	}
	if len(rest) == 0 {
		return "-", withAI
	}
	return strings.Join(rest, ","), withAI
}
