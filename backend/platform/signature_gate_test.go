// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"

	"interim-registers/pdfdoc"
	"interim-registers/signing"
)

// The other flows' tests lock and deliver unsigned fake registers; they run
// with the gate in "warn". The gate's own tests switch it to "enforce", the
// production default.
func init() { signingEnforcementDefault = "warn" }

func enforceSignatures(t *testing.T) {
	t.Helper()
	signingEnforcementDefault = "enforce"
	t.Cleanup(func() { signingEnforcementDefault = "warn"; empDocSigner = signing.FromEnv })
}

func (c *client) handSign(t *testing.T, bundleID string, n int, scan []byte) resp {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "signed-pages.pdf")
	_, _ = fw.Write(scan)
	_ = mw.WriteField("signatory", "Asha Rao")
	_ = mw.Close()
	return c.raw("POST", "/bundles/"+bundleID+"/items/"+itoa(n)+"/hand-signed", &buf, mw.FormDataContentType(), map[string]string{"X-CSRF-Token": c.csrf})
}

func TestUnsignedRegistersBlockLockUntilSignedDigitallyOrByHand(t *testing.T) {
	enforceSignatures(t)
	_, c := statutoryFakeEnv(t)
	ds, pune := dsAndLocation(t, c, "Pune plant")
	r := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09", "location_ids": []string{pune}})
	id := r.json(t)["id"].(string)
	waitBundleDone(t, c, id)
	lock := func() resp {
		return c.do("POST", "/bundles/"+id+"/lock", map[string]any{"confirm": true, "comment": "Final for inspection"})
	}
	if r := lock(); r.Status != http.StatusConflict || !strings.Contains(string(r.Body), "unsigned_registers") {
		t.Fatalf("lock of unsigned pack: %d %s", r.Status, r.Body)
	}
	sig := c.do("GET", "/bundles/"+id+"/signatures", nil).json(t)
	total := len(sig["registers"].([]any))
	if sig["blocked"] != true || sig["unsigned"] != float64(total) || sig["enforcement"] != "enforce" {
		t.Fatalf("signatures %v", sig)
	}
	// Relaxing to "warn" needs a second approver: the request alone does not unblock.
	if r := c.do("PUT", "/settings/signing.enforcement", map[string]any{"scope": "org", "value": "warn", "reason": "Pilot without signatures"}); r.Status >= 300 {
		t.Fatalf("request warn: %d %s", r.Status, r.Body)
	}
	if r := lock(); r.Status != http.StatusConflict {
		t.Fatalf("a pending change unblocked the lock: %d", r.Status)
	}
	// Sign every register digitally (hand signing: TestHandSignedScanCountsAsSigned).
	empDocSigner = func() signing.Signer { return empDocTestSigner(t) }
	var v SignedBundleVersion
	r = c.do("POST", "/bundles/"+id+"/sign", map[string]any{})
	_ = json.Unmarshal(r.Body, &v)
	if r.Status != http.StatusOK || v.Signed != total {
		t.Fatalf("sign: %d %s", r.Status, r.Body)
	}
	// Every register prints a signature block; forms without a captured line are signed as the employer.
	for _, reg := range v.Registers {
		if reg.Signatory.Capacity == "" || (reg.Signatory.Source == "default" && reg.Signatory.Party != "employer") {
			t.Errorf("register %d signatory %+v", reg.N, reg.Signatory)
		}
	}
	if r := lock(); r.Status != http.StatusCreated {
		t.Fatalf("lock after signing: %d %s", r.Status, r.Body)
	}
	recs := c.do("GET", "/registers-of-record?location_id="+pune, nil).json(t)
	list := recs["registers"].([]any)
	if len(list) != total {
		t.Fatalf("registers of record %d, want %d", len(list), total)
	}
	first := list[0].(map[string]any)
	if first["signed"] != "digital" || first["keep_until"] == "" || first["signatory"] == "" {
		t.Errorf("record %v", first)
	}
	dl := c.do("GET", strings.TrimPrefix(first["download"].(string), "/api/v2"), nil)
	if dl.Status != http.StatusOK || !signing.VerifyPDF(dl.Body).AllValid {
		t.Errorf("register of record download %d", dl.Status)
	}
}

func TestHandSignedScanCountsAsSigned(t *testing.T) {
	enforceSignatures(t)
	_, c := statutoryFakeEnv(t)
	ds, ggn := dsAndLocation(t, c, "Gurugram sales office")
	r := c.do("POST", "/bundles", map[string]any{"dataset_id": ds, "period_from": "2026-09", "period_to": "2026-09", "location_ids": []string{ggn}})
	id := r.json(t)["id"].(string)
	waitBundleDone(t, c, id)
	sig := c.do("GET", "/bundles/"+id+"/signatures", nil).json(t)
	regs := sig["registers"].([]any)
	if r := c.handSign(t, id, 1, []byte("not a scan")); r.Status != http.StatusUnprocessableEntity {
		t.Errorf("non-scan accepted: %d", r.Status)
	}
	scan := pdfdoc.SimplePDF([][]string{{"Signed pages (SYNTHETIC scan)"}})
	for _, x := range regs {
		n := int(x.(map[string]any)["n"].(float64))
		if r := c.handSign(t, id, n, scan); r.Status != http.StatusCreated {
			t.Fatalf("hand-signed %d: %d %s", n, r.Status, r.Body)
		}
	}
	sig = c.do("GET", "/bundles/"+id+"/signatures", nil).json(t)
	if sig["blocked"] != false || sig["unsigned"] != float64(0) {
		t.Fatalf("after scans: %v", sig)
	}
	if r := c.do("POST", "/bundles/"+id+"/lock", map[string]any{"confirm": true, "comment": "Signed by hand"}); r.Status != http.StatusCreated {
		t.Fatalf("lock: %d %s", r.Status, r.Body)
	}
	recs := c.do("GET", "/registers-of-record?location_id="+ggn, nil).json(t)["registers"].([]any)
	if len(recs) != len(regs) || recs[0].(map[string]any)["signed"] != "hand" || recs[0].(map[string]any)["signatory"] != "Asha Rao" {
		t.Errorf("records %v", recs)
	}
}
