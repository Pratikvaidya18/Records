// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Time-based one-time passwords (RFC 6238 over RFC 4226 HOTP): HMAC-SHA1,
// 30-second steps, 6 digits, one step of clock drift either way, the
// standard library only. Recovery codes are random, shown once and stored
// as SHA-256 hashes.

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" // #nosec G505 -- RFC 6238 default; authenticator apps expect SHA-1
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
	"time"
)

const (
	totpPeriod = 30
	totpDigits = 6
	totpDrift  = 1
)

var totpB32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// totpNewSecret is 20 random bytes in base32 (RFC 4226 recommends 160 bits).
func totpNewSecret() (string, error) {
	b := make([]byte, 20)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("totp secret: %w", err)
	}
	return totpB32.EncodeToString(b), nil
}

// hotp is RFC 4226 section 5.3 with dynamic truncation.
func hotp(key []byte, counter uint64) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	m := hmac.New(sha1.New, key)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	code := (uint32(sum[off])&0x7f)<<24 | uint32(sum[off+1])<<16 | uint32(sum[off+2])<<8 | uint32(sum[off+3])
	return fmt.Sprintf("%06d", code%1000000)
}

// totpAt is the code for time t.
func totpAt(secret string, t time.Time) (string, error) {
	key, err := totpB32.DecodeString(strings.ToUpper(secret))
	if err != nil {
		return "", err
	}
	return hotp(key, uint64(t.Unix())/totpPeriod), nil
}

// totpVerify checks code at t within the drift window and returns the step
// it matched, so a step already used can be refused (no replay).
func totpVerify(secret, code string, t time.Time, lastStep int64) (int64, bool) {
	code = strings.TrimSpace(code)
	if len(code) != totpDigits {
		return 0, false
	}
	key, err := totpB32.DecodeString(strings.ToUpper(secret))
	if err != nil {
		return 0, false
	}
	now := t.Unix() / totpPeriod
	for d := -totpDrift; d <= totpDrift; d++ {
		step := now + int64(d)
		if step <= lastStep || step < 0 {
			continue
		}
		if subtle.ConstantTimeCompare([]byte(hotp(key, uint64(step))), []byte(code)) == 1 {
			return step, true
		}
	}
	return 0, false
}

// totpURI is the otpauth:// enrolment address authenticator apps read.
func totpURI(issuer, account, secret string) string {
	label := url.PathEscape(issuer) + ":" + url.PathEscape(account)
	q := url.Values{"secret": {secret}, "issuer": {issuer}, "algorithm": {"SHA1"}, "digits": {"6"}, "period": {"30"}}
	return "otpauth://totp/" + label + "?" + q.Encode()
}

// mfaRecoveryCodes returns n codes (xxxx-xxxx-xxxx) and their hashes.
func mfaRecoveryCodes(n int) ([]string, []string, error) {
	codes, hashes := make([]string, 0, n), make([]string, 0, n)
	for i := 0; i < n; i++ {
		b := make([]byte, 6)
		if _, err := rand.Read(b); err != nil {
			return nil, nil, err
		}
		h := hex.EncodeToString(b)
		c := h[0:4] + "-" + h[4:8] + "-" + h[8:12]
		codes = append(codes, c)
		hashes = append(hashes, mfaHash(c))
	}
	return codes, hashes, nil
}

func mfaHash(code string) string {
	s := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(code))))
	return hex.EncodeToString(s[:])
}
