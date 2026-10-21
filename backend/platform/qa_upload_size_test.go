package platform

import (
	"bytes"
	"testing"
)

// A file over the upload limit (uploads.max_bytes) is answered 413 too_large, not a
// generic 400 (QA scenario SC-050).
func TestUploadOverLimitIs413(t *testing.T) {
	e := newEnv(t)
	a := e.client().mustRegister("big@example.com")
	data := append([]byte("PK\x03\x04"), bytes.Repeat([]byte{0x5a}, maxUploadBytes+128<<10)...)
	r := a.upload("big.xlsx", data)
	if r.Status != 413 || r.json(t)["code"] != "too_large" {
		t.Fatalf("oversized upload: %d %s", r.Status, r.Body)
	}
}
