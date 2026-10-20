// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"bytes"
	"mime/multipart"
	"strings"
	"testing"
)

// A request carrying more than the import cap in extra parts must be refused
// before it is spooled to disk, not only when the "file" part is too big.
func TestGovUploadsCapWholeRequest(t *testing.T) {
	e := newGovEnv(t)
	author := e.persona("author.demo@records.example")
	for path, limit := range map[string]int{"/gov/layouts/import": govMaxImportBytes, "/gov/rr/assets/zip": govMaxZipBytes} {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		pad, _ := mw.CreateFormFile("pad", "pad.bin")
		pad.Write([]byte(strings.Repeat("x", limit+128<<10)))
		fw, _ := mw.CreateFormFile("file", "small.txt")
		fw.Write([]byte("tiny"))
		mw.Close()
		r := author.raw("POST", path, &buf, mw.FormDataContentType(), map[string]string{"X-CSRF-Token": author.csrf})
		if r.Status != 400 || !strings.Contains(string(r.Body), "invalid_upload") {
			t.Errorf("%s: %d %s, want 400 invalid_upload", path, r.Status, truncate(string(r.Body), 200))
		}
	}
}
