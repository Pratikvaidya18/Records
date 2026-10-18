package access

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"
)

// Independent security QA: trusted key IDs cannot substitute signing keys or domains.
func TestIndependentHandoffKeyAndDomainTamper(t *testing.T) {
	v, h, key := handoffFixture(t)
	token := signHandoff(t, h, key)
	parts := strings.Split(token, ".")
	_, evil, _ := ed25519.GenerateKey(rand.Reader)
	forged := parts[0] + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString(ed25519.Sign(evil, []byte("records-handoff-v1:"+parts[0]+"."+parts[1])))
	wrongDomain := parts[0] + "." + parts[1] + "." + base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, []byte(parts[0]+"."+parts[1])))
	v.Keys["alias"] = v.Keys["ephemeral"]
	alias := "alias." + parts[1] + "." + parts[2]
	for _, bad := range []string{forged, wrongDomain, alias, "unknown." + parts[1] + "." + parts[2]} {
		if _, err := v.Verify(context.Background(), bad, h.Nonce, testNow); err == nil {
			t.Fatal("accepted key/domain substitution")
		}
	}
	if _, err := v.Verify(context.Background(), token, h.Nonce, testNow); err != nil {
		t.Fatal("invalid attempts consumed valid token:", err)
	}
}

func TestIndependentRevocationAfterSuccessfulUse(t *testing.T) {
	s, _, d, p, r := fixture(t)
	if err := s.Authorize(context.Background(), p, Read, r, testNow); err != nil {
		t.Fatal(err)
	}
	d.grants[0].Revoked = true
	if err := s.Authorize(context.Background(), p, Read, r, testNow); err == nil {
		t.Fatal("cached grant survived revocation")
	}
	d.grants[0].Revoked = false
	d.active = false
	if err := s.Authorize(context.Background(), p, Read, r, testNow); err == nil {
		t.Fatal("cached principal survived session revocation")
	}
}
