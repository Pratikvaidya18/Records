// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package statutory

import (
	"os/exec"
	"testing"
)

// TestXLSXFillPythonRegression runs test_xlsx_fill.py (python3 -m unittest), so
// the helper's own regression tests are part of the normal Go test run.
func TestXLSXFillPythonRegression(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 is not installed")
	}
	if out, err := exec.Command(py, "-c", "import openpyxl").CombinedOutput(); err != nil {
		t.Skipf("openpyxl is not installed: %s", out)
	}
	cmd := exec.Command(py, "-B", "-m", "unittest", "-v", "test_xlsx_fill")
	cmd.Env = append(cmd.Environ(), "PYTHONDONTWRITEBYTECODE=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("python tests failed: %v\n%s", err, out)
	}
}
