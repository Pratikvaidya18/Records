package main

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
)

var (
	draftRendererOnce    sync.Once
	draftRendererMissing string
)

// requireDraftRenderer skips a test that renders through render.Generate when
// the draft renderer cannot start on this machine. The default engine runs
// python3 with openpyxl and PyMuPDF (fitz); RECORDS_PDF_ENGINE=chromium needs
// only openpyxl in python3. The skip says what is missing, so it is never silent.
func requireDraftRenderer(t *testing.T) {
	t.Helper()
	draftRendererOnce.Do(func() {
		modules := "fitz, openpyxl"
		if os.Getenv("RECORDS_PDF_ENGINE") == "chromium" {
			modules = "openpyxl"
		}
		out, err := exec.Command("python3", "-c", "import "+modules).CombinedOutput()
		if err != nil {
			lines := strings.Split(strings.TrimSpace(string(bytes.TrimSpace(out))), "\n")
			draftRendererMissing = "python3 -c 'import " + modules + "' failed: " + strings.TrimSpace(lines[len(lines)-1])
			if len(out) == 0 {
				draftRendererMissing = "python3 -c 'import " + modules + "' failed: " + err.Error()
			}
		}
	})
	if draftRendererMissing != "" {
		t.Skipf("needs the draft renderer (python3 with PyMuPDF and openpyxl), not available on this machine: %s", draftRendererMissing)
	}
}
