package access

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// In-memory replay store and ephemeral private keys exist only in tests.
type fixtureReplay struct {
	mu   sync.Mutex
	seen map[string]bool
	err  error
}

func (f *fixtureReplay) Consume(_ context.Context, key string, _ time.Time) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return false, f.err
	}
	if f.seen[key] {
		return false, nil
	}
	f.seen[key] = true
	return true, nil
}
func signHandoff(t *testing.T, h Handoff, key ed25519.PrivateKey) string {
	t.Helper()
	b, e := json.Marshal(h)
	if e != nil {
		t.Fatal(e)
	}
	payload := "ephemeral." + base64.RawURLEncoding.EncodeToString(b)
	return payload + "." + base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, []byte("records-handoff-v1:"+payload)))
}
func handoffFixture(t *testing.T) (HandoffVerifier, Handoff, ed25519.PrivateKey) {
	t.Helper()
	pub, priv, e := ed25519.GenerateKey(rand.Reader)
	if e != nil {
		t.Fatal(e)
	}
	v := HandoffVerifier{Issuer: "myspace", Audience: "records", Keys: map[string]ed25519.PublicKey{"ephemeral": pub}, Replays: &fixtureReplay{seen: map[string]bool{}}, MaxTTL: time.Minute}
	return v, Handoff{Issuer: "myspace", Audience: "records", Subject: "alice", Nonce: "session-bound-nonce", ID: "unique", IssuedAt: testNow.Unix(), ExpiresAt: testNow.Add(time.Minute).Unix()}, priv
}
func TestHandoffValidation(t *testing.T) {
	cases := map[string]func(*Handoff){"issuer": func(h *Handoff) { h.Issuer = "evil" }, "audience": func(h *Handoff) { h.Audience = "billing" }, "nonce": func(h *Handoff) { h.Nonce = "wrong" }, "expired": func(h *Handoff) { h.ExpiresAt = testNow.Unix() }, "future": func(h *Handoff) { h.IssuedAt = testNow.Add(time.Second).Unix() }, "long ttl": func(h *Handoff) { h.ExpiresAt = testNow.Add(time.Hour).Unix() }, "empty subject": func(h *Handoff) { h.Subject = "" }, "empty id": func(h *Handoff) { h.ID = "" }}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			v, h, key := handoffFixture(t)
			change(&h)
			if _, e := v.Verify(context.Background(), signHandoff(t, h, key), "session-bound-nonce", testNow); e == nil {
				t.Fatal("invalid handoff allowed")
			}
		})
	}
	v, h, key := handoffFixture(t)
	token := signHandoff(t, h, key)
	for _, bad := range []string{"", "eyJhbGciOiJub25lIn0.e30.", token + "tampered", "unknown." + token} {
		if _, e := v.Verify(context.Background(), bad, h.Nonce, testNow); e == nil {
			t.Fatal("unsigned or invalid token accepted")
		}
	}
	if _, e := v.Verify(context.Background(), token, "", testNow); e == nil {
		t.Fatal("missing initiating nonce")
	}
	if _, e := v.Verify(context.Background(), token, h.Nonce, testNow); e != nil {
		t.Fatal(e)
	}
	if _, e := v.Verify(context.Background(), token, h.Nonce, testNow); e == nil {
		t.Fatal("replayed token")
	}
}
func TestHandoffReplayAtomic(t *testing.T) {
	v, h, key := handoffFixture(t)
	token := signHandoff(t, h, key)
	var count atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, e := v.Verify(context.Background(), token, h.Nonce, testNow); e == nil {
				count.Add(1)
			}
		}()
	}
	wg.Wait()
	if count.Load() != 1 {
		t.Fatalf("accepted %d", count.Load())
	}
}
func TestHandoffFailsClosed(t *testing.T) {
	v, h, key := handoffFixture(t)
	token := signHandoff(t, h, key)
	v.Replays.(*fixtureReplay).err = errors.New("offline")
	if _, e := v.Verify(context.Background(), token, h.Nonce, testNow); e == nil {
		t.Fatal("store unavailable")
	}
	for _, v := range []HandoffVerifier{{}, {Issuer: "a", Audience: "b", MaxTTL: time.Minute}, {Issuer: "a", Audience: "b", MaxTTL: time.Hour}} {
		if v.ValidateConfiguration() == nil {
			t.Fatal("empty verifier configuration")
		}
	}
}

func TestSignedMalformedHandoffRejected(t *testing.T) {
	v, h, key := handoffFixture(t)
	valid, _ := json.Marshal(h)
	for _, data := range []string{"{", string(valid) + " {}", string(valid[:len(valid)-1]) + `,"roles":["admin"]}`} {
		payload := "ephemeral." + base64.RawURLEncoding.EncodeToString([]byte(data))
		token := payload + "." + base64.RawURLEncoding.EncodeToString(ed25519.Sign(key, []byte("records-handoff-v1:"+payload)))
		if _, err := v.Verify(context.Background(), token, h.Nonce, testNow); err == nil {
			t.Fatal("malformed or expanded claims accepted")
		}
	}
}
