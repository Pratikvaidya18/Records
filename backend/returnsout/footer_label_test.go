package returnsout

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"interim-registers/workforce"
)

// Team gap 8: the owner's returns templates carry "Karma Returns Pack v1.0 ·
// <date>" in the page footer. A generated return workbook must not print it.
func TestReturnWorkbookFooterHasNoPackLabel(t *testing.T) {
	g, _ := gen(t)
	emps := []workforce.Employee{emp("E1", "Asha", "100000000001", "1990-01-01")}
	ms := []workforce.MonthRecord{month("E1", "2026-05", "10000.00", "", "12000.00", "31")}
	res, err := g.Generate(context.Background(), request("pf_ecr", "2026-05", emps, ms))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, f := range res.Files {
		if f.Kind != "statement_xlsx" {
			continue
		}
		p := filepath.Join(t.TempDir(), "x.xlsx")
		if err := os.WriteFile(p, f.Data, 0o600); err != nil {
			t.Fatal(err)
		}
		script := `import sys,openpyxl
wb=openpyxl.load_workbook(sys.argv[1])
for ws in wb.worksheets:
    for hf in (ws.oddFooter,ws.evenFooter,ws.firstFooter,ws.oddHeader,ws.evenHeader,ws.firstHeader):
        for p in (hf.left,hf.center,hf.right):
            if p.text: print(p.text)`
		out, err := exec.Command("python3", "-I", "-c", script, p).Output()
		if err != nil {
			t.Fatalf("openpyxl read: %v", err)
		}
		if strings.Contains(string(out), "Karma Returns Pack") || strings.Contains(string(out), "Karma Registers Pack") {
			t.Errorf("%s prints the pack label: %q", f.Name, out)
		}
		n++
	}
	if n == 0 {
		t.Fatal("no statement workbook generated")
	}
}
