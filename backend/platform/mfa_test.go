// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// RFC 6238 appendix B (SHA-1), last six digits.
func TestTOTPRFC6238Vectors(t *testing.T) {
	secret := totpB32.EncodeToString([]byte("12345678901234567890"))
	for _, v := range []struct {
		at   int64
		want string
	}{{59, "287082"}, {1111111109, "081804"}, {1111111111, "050471"}, {1234567890, "005924"}, {2000000000, "279037"}} {
		if got, _ := totpAt(secret, time.Unix(v.at, 0)); got != v.want {
			t.Errorf("T=%d: %s want %s", v.at, got, v.want)
		}
	}
	now := time.Unix(1234567890, 0)
	step, ok := totpVerify(secret, "005924", now, 0)
	if !ok {
		t.Fatal("current code refused")
	}
	if _, ok := totpVerify(secret, "005924", now, step); ok {
		t.Fatal("a used step was accepted again")
	}
	prev, _ := totpAt(secret, now.Add(-30*time.Second))
	if _, ok := totpVerify(secret, prev, now, 0); !ok {
		t.Fatal("one step of drift refused")
	}
	old, _ := totpAt(secret, now.Add(-90*time.Second))
	if _, ok := totpVerify(secret, old, now, 0); ok {
		t.Fatal("a code three steps old was accepted")
	}
}

// QR building blocks against the standard's published values.
func TestQRReedSolomonFormatAndVersion(t *testing.T) {
	// ISO 18004 / Thonky "HELLO WORLD" 1-M data codewords and their 10 EC codewords
	data := []byte{32, 91, 11, 120, 209, 114, 220, 77, 67, 64, 236, 17, 236, 17, 236, 17}
	want := []byte{196, 35, 39, 119, 235, 215, 231, 226, 93, 23}
	if got := qrRSRemainder(data, qrRSDivisor(10)); string(got) != string(want) {
		t.Fatalf("RS: %v", got)
	}
	q, err := qrEncode(totpURI("ComplyMgmt Records", "asha.admin@records.example", "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"))
	if err != nil {
		t.Fatal(err)
	}
	if q.size != q.version*4+17 || q.version < 7 {
		t.Fatalf("version %d size %d", q.version, q.size)
	}
	// format information, level M: read back the 15 bits around the top-left finder
	bits := 0
	read := func(x, y, i int) {
		if q.mod[y][x] {
			bits |= 1 << uint(i)
		}
	}
	for i := 0; i <= 5; i++ {
		read(8, i, i)
	}
	read(8, 7, 6)
	read(8, 8, 7)
	read(7, 8, 8)
	for i := 9; i < 15; i++ {
		read(14-i, 8, i)
	}
	valid := map[int]bool{0x5412: true, 0x5125: true, 0x5E7C: true, 0x5B4B: true, 0x45F9: true, 0x40CE: true, 0x4F97: true, 0x4AA0: true} // M, masks 0–7
	if !valid[bits] {
		t.Fatalf("format bits %015b are not a level-M format word", bits)
	}
	// version information for version 7 is 0x07C94
	if q.version == 7 {
		v := 0
		for i := 0; i < 18; i++ {
			if q.mod[i/3][q.size-11+i%3] {
				v |= 1 << uint(i)
			}
		}
		if v != 0x07C94 {
			t.Fatalf("version bits %x", v)
		}
	}
	if !q.mod[0][0] || !q.mod[0][q.size-1] || !q.mod[q.size-1][0] || q.mod[1][1] || !strings.HasPrefix(q.svg(), "<svg") {
		t.Fatal("finder patterns")
	}
}

type mfaUser struct {
	c      *client
	email  string
	secret string
}

func mfaEnrol(t *testing.T, e *testEnv, c *client, email string) (mfaUser, []string) {
	t.Helper()
	r := c.do("POST", "/auth/mfa/enrol", map[string]any{})
	if r.Status != 200 {
		t.Fatalf("enrol: %d %s", r.Status, r.Body)
	}
	en := r.json(t)
	if !strings.HasPrefix(en["otpauth_uri"].(string), "otpauth://totp/") || !strings.HasPrefix(en["qr_svg"].(string), "<svg") {
		t.Fatalf("enrolment: %v", en)
	}
	secret := en["secret"].(string)
	if r := c.do("POST", "/auth/mfa/enrol/confirm", map[string]any{"code": "000000"}); r.Status != 422 {
		t.Fatalf("wrong confirm code: %d", r.Status)
	}
	code, _ := totpAt(secret, e.clock.Now())
	r = c.do("POST", "/auth/mfa/enrol/confirm", map[string]any{"code": code})
	if r.Status != 200 {
		t.Fatalf("confirm: %d %s", r.Status, r.Body)
	}
	var codes []string
	for _, x := range r.json(t)["recovery_codes"].([]any) {
		codes = append(codes, x.(string))
	}
	return mfaUser{c: c, email: email, secret: secret}, codes
}

func mfaLogin(t *testing.T, e *testEnv, email, password string) (*client, map[string]any) {
	t.Helper()
	c := e.client()
	r := c.do("POST", "/auth/login", map[string]any{"email": email, "password": password})
	if r.Status != 200 {
		t.Fatalf("login: %d %s", r.Status, r.Body)
	}
	return c, r.json(t)
}

func TestMFAEnrolSignInRecoveryAndRateLimit(t *testing.T) {
	e := platformEnv(t)
	adm := e.client().mustRegister("mfa-admin@example.com")
	u, codes := mfaEnrol(t, e, adm, "mfa-admin@example.com")
	if len(codes) != 10 {
		t.Fatalf("recovery codes: %v", codes)
	}
	st := adm.do("GET", "/auth/mfa", nil).json(t)
	if st["enrolled"] != true || st["required"] != true {
		t.Fatalf("status: %v", st)
	}
	// the password alone no longer opens a session
	c, body := mfaLogin(t, e, u.email, "correct horse battery")
	if body["mfa_required"] != true || body["user"] != nil {
		t.Fatalf("password alone signed in: %v", body)
	}
	if r := c.do("GET", "/me", nil); r.Status != 401 {
		t.Fatalf("session before second factor: %d", r.Status)
	}
	ch := body["challenge"].(string)
	if r := c.do("POST", "/auth/mfa/verify", map[string]any{"challenge": ch, "code": "123456"}); r.Status != 401 {
		t.Fatalf("wrong code: %d", r.Status)
	}
	e.clock.Advance(31 * time.Second)
	code, _ := totpAt(u.secret, e.clock.Now())
	r := c.do("POST", "/auth/mfa/verify", map[string]any{"challenge": ch, "code": code})
	if r.Status != 200 || r.json(t)["mfa_method"] != "totp" {
		t.Fatalf("verify: %d %s", r.Status, r.Body)
	}
	c.csrf = r.json(t)["csrf"].(string)
	if r := c.do("GET", "/me", nil); r.Status != 200 {
		t.Fatalf("no session after the second factor: %d", r.Status)
	}
	// the same code cannot be replayed; a recovery code works once
	c2, b2 := mfaLogin(t, e, u.email, "correct horse battery")
	if r := c2.do("POST", "/auth/mfa/verify", map[string]any{"challenge": b2["challenge"], "code": code}); r.Status != 401 {
		t.Fatalf("replayed code: %d", r.Status)
	}
	if r := c2.do("POST", "/auth/mfa/verify", map[string]any{"challenge": b2["challenge"], "code": codes[0]}); r.Status != 200 {
		t.Fatalf("recovery code: %d %s", r.Status, r.Body)
	}
	c3, b3 := mfaLogin(t, e, u.email, "correct horse battery")
	if r := c3.do("POST", "/auth/mfa/verify", map[string]any{"challenge": b3["challenge"], "code": codes[0]}); r.Status != 401 {
		t.Fatalf("recovery code reused: %d", r.Status)
	}
	// five wrong codes lock this user and IP out
	for i := 0; i < 6; i++ {
		c3.do("POST", "/auth/mfa/verify", map[string]any{"challenge": b3["challenge"], "code": "000000"})
	}
	_, b4 := mfaLogin(t, e, u.email, "correct horse battery")
	good, _ := totpAt(u.secret, e.clock.Now().Add(30*time.Second)) // next step: within the drift window, not yet used
	if r := c3.do("POST", "/auth/mfa/verify", map[string]any{"challenge": b4["challenge"], "code": good}); r.Status != 429 {
		t.Fatalf("not rate limited: %d %s", r.Status, r.Body)
	}
	// audit: enrolment, failures and the recovery code are recorded
	log := string(c.do("GET", "/audit?q=mfa", nil).Body)
	for _, want := range []string{"mfa.enrolled", "mfa.failed", "mfa.recovery_code_used"} {
		if !strings.Contains(log, want) {
			t.Errorf("audit lacks %s", want)
		}
	}
	// required by policy: cannot be turned off
	e.clock.Advance(2 * time.Minute)
	now, _ := totpAt(u.secret, e.clock.Now())
	if r := c.do("POST", "/auth/mfa/disable", map[string]any{"code": now}); r.Status != 409 {
		t.Fatalf("required factor turned off: %d", r.Status)
	}
}

// The per-organisation policy is sensitive (a second administrator approves
// it); when it blocks unenrolled users they can only enrol; an
// administrator resets another member's factor, never their own.
func TestMFAPolicyGateAndReset(t *testing.T) {
	e := platformEnv(t)
	a1 := e.client().mustRegister("mfa-pol@example.com")
	if r := a1.do("POST", "/members", map[string]any{"name": "Second Admin", "email": "mfa-pol2@example.com", "role": "company_admin", "initial_password": "a-long-password-2"}); r.Status != 201 {
		t.Fatalf("member: %d %s", r.Status, r.Body)
	}
	a2, b := mfaLogin(t, e, "mfa-pol2@example.com", "a-long-password-2")
	a2.csrf = b["csrf"].(string)
	uid := b["user"].(map[string]any)["id"].(string)
	r := settingsPut(a1, "security.mfa_enforce_unenrolled", map[string]any{"scope": "org", "value": true, "reason": "rollout complete"})
	if r.Status != 202 {
		t.Fatalf("sensitive policy applied at once: %d %s", r.Status, r.Body)
	}
	id := r.json(t)["id"].(string)
	if r := a1.do("POST", "/settings/changes/"+id+"/decision", map[string]any{"decision": "approve"}); r.Status != 403 {
		t.Fatalf("self-approval: %d", r.Status)
	}
	if r := a2.do("POST", "/settings/changes/"+id+"/decision", map[string]any{"decision": "approve"}); r.Status != 200 {
		t.Fatalf("second administrator: %d %s", r.Status, r.Body)
	}
	// both administrators are required and unenrolled: only enrolment is open
	if r := a2.do("GET", "/locations", nil); r.Status != 403 || !strings.Contains(string(r.Body), "mfa_enrolment_required") {
		t.Fatalf("gate: %d %s", r.Status, r.Body)
	}
	if r := a2.do("GET", "/me", nil); r.Status != 200 {
		t.Fatalf("/me closed: %d", r.Status)
	}
	mfaEnrol(t, e, a2, "mfa-pol2@example.com")
	if r := a2.do("GET", "/locations", nil); r.Status != 200 {
		t.Fatalf("enrolled user still blocked: %d", r.Status)
	}
	// reset: not self; another administrator may (once enrolled themselves)
	if r := a2.do("POST", "/auth/mfa/reset/"+uid, map[string]any{}); r.Status != 409 {
		t.Fatalf("self reset: %d", r.Status)
	}
	mfaEnrol(t, e, a1, "mfa-pol@example.com")
	if r := a1.do("POST", "/auth/mfa/reset/"+uid, map[string]any{}); r.Status != 200 {
		t.Fatalf("reset: %d %s", r.Status, r.Body)
	}
	if e.srv.mfaEnrolled(uid) {
		t.Fatal("reset kept the factor")
	}
	other := e.client().mustRegister("mfa-other@example.com")
	if r := other.do("POST", "/auth/mfa/reset/"+uid, map[string]any{}); r.Status != 404 {
		t.Fatalf("cross-tenant reset: %d", r.Status)
	}
}

type gatewayCapture struct {
	mu   sync.Mutex
	reqs []map[string]any
	hdrs []http.Header
}

func newGateway(t *testing.T) (*httptest.Server, *gatewayCapture) {
	g := &gatewayCapture{}
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		g.mu.Lock()
		g.reqs, g.hdrs = append(g.reqs, m), append(g.hdrs, r.Header.Clone())
		g.mu.Unlock()
		_, _ = w.Write([]byte(`{"id":"msg-1"}`))
	}))
	old := providerHTTPClient
	providerHTTPClient = ts.Client()
	t.Cleanup(func() { ts.Close(); providerHTTPClient = old })
	return ts, g
}

// Email API and DLT SMS adapters: nothing leaves until live sending is
// approved; then the code goes out through the provider and signs the user in.
func TestMFAOTPThroughEmailAPIAndSMSAdapters(t *testing.T) {
	t.Setenv("RECORDS_TEST_EMAIL_KEY", "k-email")
	t.Setenv("RECORDS_TEST_SMS_KEY", "k-sms")
	ts, g := newGateway(t)
	e := newGovEnv(t)
	adm := e.persona(adminEmail("platform_admin"))
	checker := e.persona("checker.demo@records.example")
	providerPut(t, adm, checker, "email", map[string]any{"enabled": true, "mode": "api", "fields": map[string]string{"api_url": ts.URL + "/send", "api_key": "env:RECORDS_TEST_EMAIL_KEY", "auth_header": "X-Api-Key", "from": "records@records.example"}})
	providerPut(t, adm, checker, "sms", map[string]any{"enabled": true, "mode": "http_api", "fields": map[string]string{"gateway": "other", "api_url": ts.URL + "/sms", "api_key": "env:RECORDS_TEST_SMS_KEY",
		"sender_id": "CMPLMG", "principal_entity_id": "1101234567890123456", "template_ids": "otp=1107160000000000002"}})
	providerPut(t, adm, checker, "hosting", map[string]any{"enabled": true, "mode": "deployment", "fields": map[string]string{"public_base_url": "https://records-uat.example"}})
	if e.srv.publicBaseURL() != "https://records-uat.example" {
		t.Fatalf("base url: %s", e.srv.publicBaseURL())
	}
	if e.srv.alertsNotifiers()["email"].Configured() || e.srv.smsNotifier().Configured() {
		t.Fatal("adapters live without RECORDS_NOTIFY_LIVE")
	}
	user := e.client().mustRegister("mfa-otp@example.com")
	u, _ := mfaEnrol(t, e, user, "mfa-otp@example.com")
	c, b := mfaLogin(t, e, u.email, "correct horse battery")
	if r := c.do("POST", "/auth/mfa/otp", map[string]any{"challenge": b["challenge"], "channel": "email"}); r.Status != 409 {
		t.Fatalf("OTP sent while not live: %d", r.Status)
	}
	t.Setenv("RECORDS_NOTIFY_LIVE", "1")
	e.srv.alerts.mu.Lock()
	e.srv.alerts.notifiers = nil // adapters read the live switch when built (start-up in production)
	e.srv.alerts.mu.Unlock()
	c, b = mfaLogin(t, e, u.email, "correct horse battery")
	if !strings.Contains(string(mustJSON(b["methods"])), "email_otp") {
		t.Fatalf("methods: %v", b["methods"])
	}
	if r := c.do("POST", "/auth/mfa/otp", map[string]any{"challenge": b["challenge"], "channel": "email"}); r.Status != 200 {
		t.Fatalf("otp: %d %s", r.Status, r.Body)
	}
	if len(g.reqs) != 1 || g.hdrs[0].Get("X-Api-Key") != "k-email" || g.reqs[0]["to"] != u.email {
		t.Fatalf("email API request: %v %v", g.reqs, g.hdrs)
	}
	text := g.reqs[0]["text"].(string)
	i := strings.Index(text, "code is ")
	otp := text[i+8 : i+14]
	if r := c.do("POST", "/auth/mfa/verify", map[string]any{"challenge": b["challenge"], "code": otp}); r.Status != 200 || r.json(t)["mfa_method"] != "otp" {
		t.Fatalf("otp verify: %d %s", r.Status, r.Body)
	}
	// SMS: the DLT fields travel with every message; an unregistered template is refused
	n := e.srv.smsNotifier()
	if _, err := n.Send(t.Context(), OutboxMessage{Template: "otp", Body: "Your code is 123456"}, "+919800000001"); err != nil {
		t.Fatal(err)
	}
	last := g.reqs[len(g.reqs)-1]
	if last["sender"] != "CMPLMG" || last["template_id"] != "1107160000000000002" || last["entity_id"] != "1101234567890123456" || g.hdrs[len(g.hdrs)-1].Get("Authorization") != "Bearer k-sms" {
		t.Fatalf("sms payload: %v", last)
	}
	if _, err := n.Send(t.Context(), OutboxMessage{Template: "marketing", Body: "x"}, "+919800000001"); err == nil {
		t.Fatal("unregistered DLT template sent")
	}
	// OCR settings for workstream U
	providerPut(t, adm, checker, "ocr", map[string]any{"enabled": true, "mode": "vision", "fields": map[string]string{"languages": "eng+hin", "vision_url": "https://vision.example/ocr", "vision_key": "env:RECORDS_TEST_SMS_KEY"}})
	if o, ok := e.srv.OCRSettings(); !ok || o.Languages != "eng+hin" || o.VisionKey != "k-sms" {
		t.Fatalf("ocr: %+v", o)
	}
}
