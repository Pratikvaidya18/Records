// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Package svc is the framework for ComplyMgmt reusable services: a versioned
// HTTP API per service (/svc/<name>/v1), service accounts per calling module
// with scoped API keys, tenant binding on every call, verified plan
// entitlements, rate limits, audit, idempotency keys and async jobs with
// signed webhook callbacks. The same Host runs inside Records and as the
// separate records-svc binary; every caller, Records included, uses Client.
// See docs/project/SERVICES.md.
package svc

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Account is a calling module's service account.
type Account struct {
	ID     string   `json:"id"`     // key id, "sa_<module>_<n>"
	Module string   `json:"module"` // calling module, e.g. "records", "audit-tool"
	Scopes []string `json:"scopes"` // "<service>:<operation>" or "<service>:*"
	// Tenants the account may act for; "*" only for a platform that serves
	// every tenant of its own (Records).
	Tenants []string `json:"tenants"`
	// KeyHash is the hex sha256 of the key secret; the secret itself is
	// never stored.
	KeyHash string `json:"key_sha256"`
	// RatePerMinute bounds calls (0: 120).
	RatePerMinute int `json:"rate_per_minute,omitempty"`
	// WebhookSecret signs job callbacks to this account (base64, ≥ 32 bytes).
	WebhookSecret string `json:"webhook_secret,omitempty"`
}

var accountIDRe = regexp.MustCompile(`^sa_[a-z0-9_-]{1,48}$`)

// Accounts is the registry of service accounts.
type Accounts struct {
	mu sync.RWMutex
	m  map[string]Account
}

// NewAccounts validates and indexes accounts.
func NewAccounts(list []Account) (*Accounts, error) {
	a := &Accounts{m: map[string]Account{}}
	for _, x := range list {
		if err := a.Add(x); err != nil {
			return nil, err
		}
	}
	return a, nil
}

// Add registers one account.
func (a *Accounts) Add(x Account) error {
	if !accountIDRe.MatchString(x.ID) || x.Module == "" || len(x.Scopes) == 0 || len(x.Tenants) == 0 {
		return fmt.Errorf("svc: account %q needs an id (sa_…), module, scopes and tenants", x.ID)
	}
	if b, err := hex.DecodeString(x.KeyHash); err != nil || len(b) != sha256.Size {
		return fmt.Errorf("svc: account %s: key_sha256 must be a hex sha256", x.ID)
	}
	if x.WebhookSecret != "" {
		if b, err := base64.StdEncoding.DecodeString(x.WebhookSecret); err != nil || len(b) < 32 {
			return fmt.Errorf("svc: account %s: webhook_secret must be base64 of at least 32 bytes", x.ID)
		}
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, dup := a.m[x.ID]; dup {
		return fmt.Errorf("svc: duplicate account %s", x.ID)
	}
	a.m[x.ID] = x
	return nil
}

// LoadAccounts reads a JSON array of accounts (RECORDS_SVC_ACCOUNTS_FILE).
func LoadAccounts(path string) (*Accounts, error) {
	b, err := os.ReadFile(path) // #nosec G304 -- operator-configured file
	if err != nil {
		return nil, fmt.Errorf("svc: accounts: %w", err)
	}
	var list []Account
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&list); err != nil {
		return nil, fmt.Errorf("svc: accounts: %w", err)
	}
	return NewAccounts(list)
}

// NewKey creates an API key for account id: "<id>.<secret>" and the hash
// to store on the account.
func NewKey(id string) (key, hash string) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	secret := base64.RawURLEncoding.EncodeToString(b)
	sum := sha256.Sum256([]byte(secret))
	return id + "." + secret, hex.EncodeToString(sum[:])
}

// authenticate resolves "Bearer <id>.<secret>".
func (a *Accounts) authenticate(header string) (Account, bool) {
	tok, ok := strings.CutPrefix(header, "Bearer ")
	if !ok {
		return Account{}, false
	}
	id, secret, ok := strings.Cut(strings.TrimSpace(tok), ".")
	if !ok || secret == "" {
		return Account{}, false
	}
	a.mu.RLock()
	acc, found := a.m[id]
	a.mu.RUnlock()
	sum := sha256.Sum256([]byte(secret))
	want, _ := hex.DecodeString(acc.KeyHash)
	if !found || subtle.ConstantTimeCompare(sum[:], want) != 1 {
		return Account{}, false
	}
	return acc, true
}

func (x Account) hasScope(service, op string) bool {
	for _, s := range x.Scopes {
		if s == service+":"+op || s == service+":*" {
			return true
		}
	}
	return false
}

func (x Account) allowsTenant(t string) bool {
	for _, a := range x.Tenants {
		if a == "*" || a == t {
			return true
		}
	}
	return false
}

// ---------- entitlements ----------

// Entitlement states the plan tier a tenant holds for a module. It is
// issued and signed by the platform that bills the tenant (Records today)
// and verified by the service; a caller cannot raise its own tier.
type Entitlement struct {
	Tenant  string    `json:"tenant"`
	Tier    string    `json:"tier"` // free | basic | premium | platinum
	Issuer  string    `json:"iss"`
	Expires time.Time `json:"exp"`
}

var tiers = map[string]bool{"free": true, "basic": true, "premium": true, "platinum": true}

// SignEntitlement returns "<payload>.<hmac>" (both base64url).
func SignEntitlement(key []byte, e Entitlement) (string, error) {
	if len(key) < 32 {
		return "", errors.New("svc: entitlement key must be at least 32 bytes")
	}
	if !tiers[e.Tier] || e.Tenant == "" || e.Expires.IsZero() {
		return "", errors.New("svc: entitlement needs tenant, tier and expiry")
	}
	b, err := json.Marshal(e)
	if err != nil {
		return "", err
	}
	p := base64.RawURLEncoding.EncodeToString(b)
	m := hmac.New(sha256.New, key)
	m.Write([]byte(p))
	return p + "." + base64.RawURLEncoding.EncodeToString(m.Sum(nil)), nil
}

// VerifyEntitlement checks the signature, expiry and tenant.
func VerifyEntitlement(key []byte, tok, tenant string, now time.Time) (Entitlement, error) {
	var e Entitlement
	p, sig, ok := strings.Cut(tok, ".")
	if !ok {
		return e, errors.New("malformed entitlement")
	}
	m := hmac.New(sha256.New, key)
	m.Write([]byte(p))
	want := m.Sum(nil)
	got, err := base64.RawURLEncoding.DecodeString(sig)
	if err != nil || !hmac.Equal(got, want) {
		return e, errors.New("entitlement signature does not verify")
	}
	b, err := base64.RawURLEncoding.DecodeString(p)
	if err != nil || json.Unmarshal(b, &e) != nil {
		return e, errors.New("malformed entitlement")
	}
	switch {
	case e.Tenant != tenant:
		return e, errors.New("entitlement is for another tenant")
	case !now.Before(e.Expires):
		return e, errors.New("entitlement has expired")
	case !tiers[e.Tier]:
		return e, errors.New("entitlement tier is unknown")
	}
	return e, nil
}
