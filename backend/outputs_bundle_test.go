package main

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"
)

func bundleFixture() (*Batch, *Output, ArtifactBytes) {
	a := ArtifactBytes{PDF: []byte("%PDF-1.7 synthetic"), XLSX: []byte("PK synthetic workbook")}
	o := &Output{Version: 2, TemplateID: "data-quality-summary-v2", GeneratedAt: "2026-10-18T10:00:00Z", PDFHash: hash(a.PDF), XLSXHash: hash(a.XLSX), ReviewStatus: "not_reviewed"}
	return &Batch{ID: "b1"}, o, a
}

func TestOutputBundleContainsExactArtifactsAndChecksums(t *testing.T) {
	b, o, a := bundleFixture()
	raw, digest, e := outputBundle(b, o, a)
	if e != nil || digest != hash(raw) {
		t.Fatalf("bundle failed: %v", e)
	}
	z, e := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if e != nil {
		t.Fatal(e)
	}
	got := map[string][]byte{}
	for _, f := range z.File {
		r, _ := f.Open()
		got[f.Name], _ = io.ReadAll(r)
		r.Close()
	}
	if !bytes.Equal(got["draft-b1-v2.pdf"], a.PDF) || !bytes.Equal(got["draft-b1-v2.xlsx"], a.XLSX) {
		t.Fatal("bundle members are not the exact stored artifacts")
	}
	if !strings.Contains(string(got["manifest.json"]), `"template_id": "data-quality-summary-v2"`) {
		t.Fatal("manifest missing")
	}
	if !strings.Contains(string(got["README-LIMITATIONS.txt"]), "UNQUALIFIED") {
		t.Fatal("limitations notice missing")
	}
	sums := string(got["SHA256SUMS"])
	for name, data := range got {
		if name != "SHA256SUMS" && !strings.Contains(sums, hash(data)+"  "+name+"\n") {
			t.Fatalf("checksum missing for %s", name)
		}
	}
	again, _, _ := outputBundle(b, o, a)
	if !bytes.Equal(raw, again) {
		t.Fatal("same version must produce identical bundle bytes")
	}
}

func TestOutputBundleRefusesTamperedArtifacts(t *testing.T) {
	b, o, a := bundleFixture()
	a.PDF = append([]byte{}, a.PDF...)
	a.PDF[0] = 'X'
	if _, _, e := outputBundle(b, o, a); e == nil {
		t.Fatal("tampered PDF must not be bundled")
	}
	b, o, a = bundleFixture()
	a.XLSX = nil
	if _, _, e := outputBundle(b, o, a); e == nil {
		t.Fatal("missing XLSX must not be bundled")
	}
}
