// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Package catalog assembles the reusable services and their host from the
// environment, identically for the records-svc binary and for Records'
// in-process deployment.
package catalog

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"strings"

	"interim-registers/compliance"
	"interim-registers/svc"
	"interim-registers/svc/reconciliation"
	"interim-registers/svc/validation"
)

// Names lists the available services.
var Names = []string{validation.Name, reconciliation.Name}

// Services builds the named services ("" or "all": every one).
func Services(eng *compliance.Engine, names string) ([]*svc.Service, error) {
	var out []*svc.Service
	for _, n := range strings.Split(names, ",") {
		switch strings.TrimSpace(n) {
		case "", "all":
			return []*svc.Service{validation.New(eng), reconciliation.New(eng)}, nil
		case validation.Name:
			out = append(out, validation.New(eng))
		case reconciliation.Name:
			out = append(out, reconciliation.New(eng))
		default:
			return nil, fmt.Errorf("svc: unknown service %q (known: %s)", n, strings.Join(Names, ", "))
		}
	}
	return out, nil
}

// EntitlementKeyFromEnv reads RECORDS_SVC_ENTITLEMENT_KEY_FILE (base64 of ≥ 32 bytes).
func EntitlementKeyFromEnv(getenv func(string) string) ([]byte, error) {
	p := getenv("RECORDS_SVC_ENTITLEMENT_KEY_FILE")
	if p == "" {
		return nil, nil
	}
	b, err := os.ReadFile(p) // #nosec G304 -- operator-configured secret file
	if err != nil {
		return nil, fmt.Errorf("svc: entitlement key: %w", err)
	}
	k, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(b)))
	if err != nil || len(k) < 32 {
		return nil, errors.New("svc: RECORDS_SVC_ENTITLEMENT_KEY_FILE must hold base64 of at least 32 bytes")
	}
	return k, nil
}

// HostConfigFromEnv reads RECORDS_SVC_ACCOUNTS_FILE, RECORDS_SVC_ENTITLEMENT_KEY_FILE,
// RECORDS_SVC_AUDIT_DIR and RECORDS_SVC_ALLOW_INSECURE_CALLBACKS; extra
// accounts (Records' own, in process) are added to the file's.
func HostConfigFromEnv(getenv func(string) string, extra ...svc.Account) (svc.HostConfig, error) {
	var cfg svc.HostConfig
	accounts, err := svc.NewAccounts(nil)
	if err != nil {
		return cfg, err
	}
	if p := getenv("RECORDS_SVC_ACCOUNTS_FILE"); p != "" {
		if accounts, err = svc.LoadAccounts(p); err != nil {
			return cfg, err
		}
	}
	for _, a := range extra {
		if err := accounts.Add(a); err != nil {
			return cfg, err
		}
	}
	cfg.Accounts = accounts
	if cfg.EntitlementKey, err = EntitlementKeyFromEnv(getenv); err != nil {
		return cfg, err
	}
	if d := getenv("RECORDS_SVC_AUDIT_DIR"); d != "" {
		cfg.Audit = &svc.FileAuditor{Dir: d}
	}
	cfg.AllowInsecureCallbacks = getenv("RECORDS_SVC_ALLOW_INSECURE_CALLBACKS") == "1"
	return cfg, nil
}
