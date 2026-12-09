package platform

import (
	"archive/zip"
	"bytes"
	"io"
	"regexp"
	"strings"
	"testing"
)

var hfRe = regexp.MustCompile(`<(?:odd|even|first)(?:Header|Footer)>(.*?)</`)

// xlsxPartsContain reports whether a page header or footer of any sheet in
// the workbook holds needle.
func xlsxPartsContain(t *testing.T, data []byte, needle string) bool {
	t.Helper()
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if !strings.HasSuffix(f.Name, ".xml") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := io.ReadAll(rc)
		rc.Close()
		for _, m := range hfRe.FindAllSubmatch(b, -1) {
			if bytes.Contains(m[1], []byte(needle)) {
				return true
			}
		}
	}
	return false
}
