package access

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"io"
	"strings"
	"time"
)

// Handoff is an explicit signed application contract, NOT a JWT/OIDC implementation.
// The parent MySpace application must authenticate its user before issuing it.
// It carries no roles or memberships; consumers must resolve those server-side.
type Handoff struct {
	Issuer    string `json:"iss"`
	Audience  string `json:"aud"`
	Subject   string `json:"sub"`
	Nonce     string `json:"nonce"`
	ID        string `json:"jti"`
	IssuedAt  int64  `json:"iat"`
	ExpiresAt int64  `json:"exp"`
}
type ReplayStore interface {
	// Consume must atomically insert issuer+ID until expiry; return false if already seen.
	// Production requires a shared durable store across replicas and restarts.
	Consume(context.Context, string, time.Time) (bool, error)
}
type HandoffVerifier struct {
	Issuer, Audience string
	Keys             map[string]ed25519.PublicKey
	Replays          ReplayStore
	MaxTTL           time.Duration
}

func (v HandoffVerifier) ValidateConfiguration() error {
	if v.Issuer == "" || v.Audience == "" || v.Replays == nil || v.MaxTTL <= 0 || v.MaxTTL > 2*time.Minute || len(v.Keys) == 0 {
		return ErrConfiguration
	}
	for k, key := range v.Keys {
		if k == "" || len(key) != ed25519.PublicKeySize {
			return ErrConfiguration
		}
	}
	return nil
}

// Verify accepts key-id.payload.signature, with raw base64url and a domain-separated
// Ed25519 signature over key-id.payload. expectedNonce must come from a server-side,
// same-browser initiation session, never a caller-provided query parameter alone.
// Successful verification consumes the handoff; it does not create an access Principal.
func (v HandoffVerifier) Verify(ctx context.Context, token, expectedNonce string, now time.Time) (Handoff, error) {
	deny := func() (Handoff, error) { return Handoff{}, ErrDenied }
	if v.ValidateConfiguration() != nil || expectedNonce == "" || len(token) > 8192 {
		return deny()
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return deny()
	}
	key, ok := v.Keys[parts[0]]
	if !ok {
		return deny()
	}
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || !ed25519.Verify(key, []byte("records-handoff-v1:"+parts[0]+"."+parts[1]), sig) {
		return deny()
	}
	data, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return deny()
	}
	var h Handoff
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&h) != nil || decoder.Decode(new(any)) != io.EOF {
		return deny()
	}
	if h.Issuer != v.Issuer || h.Audience != v.Audience || h.Subject == "" || h.ID == "" || h.Nonce != expectedNonce || h.IssuedAt <= 0 || h.IssuedAt > now.Unix() || h.ExpiresAt <= now.Unix() || h.ExpiresAt <= h.IssuedAt || h.ExpiresAt-h.IssuedAt > int64(v.MaxTTL/time.Second) {
		return deny()
	}
	// JSON encoding gives unambiguous issuer+ID composition even if either contains separators.
	replayKey, _ := json.Marshal([]string{h.Issuer, h.ID})
	consumed, err := v.Replays.Consume(ctx, string(replayKey), time.Unix(h.ExpiresAt, 0))
	if err != nil || !consumed {
		return deny()
	}
	return h, nil
}
