package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

const bundleNotice = `UNQUALIFIED DEVELOPMENT DRAFT - SYNTHETIC DATA ONLY

This package contains a prepared draft and its manifest. It is not a legally
qualified register, has not been certified, signed or filed, and must not be
used as statutory evidence. Review status in manifest.json is the status at
download time; it is not client or legal approval of statutory sufficiency.

Verify file integrity with SHA256SUMS (sha256sum -c SHA256SUMS).
`

// outputBundle packages one stored output version. Every member is the exact
// stored, hash-verified artifact; nothing is re-rendered. Entry timestamps use
// the output's generation time so the same version yields identical bytes.
func outputBundle(b *Batch, o *Output, a ArtifactBytes) ([]byte, string, error) {
	if len(a.PDF) == 0 || hash(a.PDF) != o.PDFHash || len(a.XLSX) == 0 || hash(a.XLSX) != o.XLSXHash {
		return nil, "", errors.New("artifact integrity")
	}
	manifest, e := json.MarshalIndent(o, "", "  ")
	if e != nil {
		return nil, "", e
	}
	at, e := time.Parse(time.RFC3339, o.GeneratedAt)
	if e != nil {
		at = time.Date(1980, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	base := fmt.Sprintf("draft-%s-v%d", b.ID, o.Version)
	members := []struct {
		name string
		data []byte
	}{
		{base + ".pdf", a.PDF},
		{base + ".xlsx", a.XLSX},
		{"manifest.json", append(manifest, '\n')},
		{"README-LIMITATIONS.txt", []byte(bundleNotice)},
	}
	var sums strings.Builder
	for _, m := range members {
		fmt.Fprintf(&sums, "%s  %s\n", hash(m.data), m.name)
	}
	members = append(members, struct {
		name string
		data []byte
	}{"SHA256SUMS", []byte(sums.String())})
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for _, m := range members {
		f, e := z.CreateHeader(&zip.FileHeader{Name: m.name, Method: zip.Deflate, Modified: at.UTC()})
		if e != nil {
			return nil, "", e
		}
		if _, e := f.Write(m.data); e != nil {
			return nil, "", e
		}
	}
	if e := z.Close(); e != nil {
		return nil, "", e
	}
	return buf.Bytes(), hash(buf.Bytes()), nil
}
