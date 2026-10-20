// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"encoding/json"
	"os"
	"testing"
)

// mfaQRCases are enrolment links of different lengths (QR versions 5 to 10).
var mfaQRCases = []struct{ issuer, account, secret string }{
	{"Rec", "a@x.in", "JBSWY3DPEHPK3PXP"},
	{"ComplyMgmt Records", "asha.admin@records.example", "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"},
	{"ComplyMgmt Records UAT (Karma Management)", "platform_admin.demo+settings-review@records.example", "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQGEZDGNBV"},
}

const mfaQRFixture = "../../frontend/tests/fixtures/mfa-qr.json"

// TestQRFixturesMatchEncoder keeps frontend/tests/fixtures/mfa-qr.json equal
// to what the server draws; the vitest v2-mfa-qr.test.js decodes those SVGs
// with jsQR and must get back the exact otpauth:// address.
// RECORDS_UPDATE_QR_FIXTURES=1 rewrites the file.
func TestQRFixturesMatchEncoder(t *testing.T) {
	type fx struct {
		URI     string `json:"uri"`
		Version int    `json:"version"`
		SVG     string `json:"svg"`
	}
	var want []fx
	versions := map[int]bool{}
	for _, c := range mfaQRCases {
		uri := totpURI(c.issuer, c.account, c.secret)
		q, err := qrEncode(uri)
		if err != nil {
			t.Fatal(err)
		}
		versions[q.version] = true
		want = append(want, fx{URI: uri, Version: q.version, SVG: q.svg()})
	}
	if len(versions) < 3 {
		t.Fatalf("cases cover versions %v; want three different sizes", versions)
	}
	b, _ := json.MarshalIndent(want, "", " ")
	b = append(b, '\n')
	if os.Getenv("RECORDS_UPDATE_QR_FIXTURES") == "1" {
		if err := os.WriteFile(mfaQRFixture, b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(mfaQRFixture)
	if err != nil || string(got) != string(b) {
		t.Fatalf("frontend/tests/fixtures/mfa-qr.json is out of date; run with RECORDS_UPDATE_QR_FIXTURES=1")
	}
}
