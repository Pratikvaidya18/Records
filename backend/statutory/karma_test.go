package statutory

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os/exec"
	"strings"
	"testing"

	"interim-registers/library"
	"interim-registers/render"
)

// Karma Registers Pack entries render in template mode from formats/
// (karma_registers_v1/...): only the filled sheet is kept, header values go in
// the value area, and the K-watermark header picture survives openpyxl.
func TestKarmaPackTemplateFill(t *testing.T) {
	if exec.Command("python3", "-I", "-c", "import openpyxl").Run() != nil {
		t.Skip("python3 with openpyxl unavailable")
	}
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	fake := func(ctx context.Context, html []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
		return []byte("%PDF-1.4 fake"), render.PrintInfo{Engine: "fake", Planned: len(p.Pages)}, nil
	}
	r := New(Config{FormatsDir: formatsSourceDir(t), Print: fake})
	for _, tc := range []struct {
		id    string
		sheet string
		cells map[string]string
		women bool
	}{
		{"karma-lc-central-code-wages-iv-register-of-wages-overtime-advances-fine", "IV REGISTER OF WAGES, OVERTIME,",
			map[string]string{"A6": "str:Name of the Establishment:General", "D6": "str:" + "Karma Demo Manufacturing Pvt Ltd - Bengaluru Site (SYNTHETIC):General",
				"D11": "str:September 2026:General", "C16": "str:Asha Synthetic:General", "AB16": "float:13200.5:0.00", "A41": "str:Total:General"}, false},
		{"karma-lc-central-code-ss-xxii-register-of-women-employees", "XXII REGISTER OF WOMEN EMPLOYEE",
			map[string]string{"B13": "str:Bharat Synthetic:General", "B14": "str:" + kannadaName + ":General", "B15": "str:Farhan Synthetic:General"}, true},
	} {
		t.Run(tc.id, func(t *testing.T) {
			e, ok := lib.Get(tc.id)
			if !ok {
				t.Fatalf("no entry %s", tc.id)
			}
			if e.Source.Sheet != tc.sheet {
				t.Fatalf("sheet %q", e.Source.Sheet)
			}
			req := syntheticRequest(e)
			res, err := r.Render(context.Background(), req)
			if err != nil {
				t.Fatal(err)
			}
			if res.Manifest["xlsx_mode"] != "template" {
				t.Fatalf("xlsx mode %v %v", res.Manifest["xlsx_mode"], res.Manifest["xlsx_mode_reason"])
			}
			zr, err := zip.NewReader(bytes.NewReader(res.XLSX), int64(len(res.XLSX)))
			if err != nil {
				t.Fatal(err)
			}
			files := map[string]string{}
			for _, f := range zr.File {
				rc, _ := f.Open()
				b, _ := io.ReadAll(rc)
				rc.Close()
				files[f.Name] = string(b)
			}
			if _, ok := files["xl/worksheets/sheet2.xml"]; ok {
				t.Error("other pack sheets kept in the output workbook")
			}
			s := files["xl/worksheets/sheet1.xml"]
			if !strings.Contains(s, "&amp;C&amp;G") || !strings.Contains(s, `<legacyDrawingHF`) || !strings.Contains(files["xl/worksheets/_rels/sheet1.xml.rels"], "vmlDrawingKarmaHF.vml") {
				t.Error("K-watermark header picture not restored")
			}
			if files["xl/drawings/vmlDrawingKarmaHF.vml"] == "" || !strings.Contains(files["xl/drawings/_rels/vmlDrawingKarmaHF.vml.rels"], "../media/karma_hf_") {
				t.Error("header picture parts missing")
			}
			got := xlsxCells(t, res.XLSX, tc.sheet, karmaKeys(tc.cells))
			for c, want := range tc.cells {
				if got[c] != want {
					t.Errorf("%s = %q, want %q", c, got[c], want)
				}
			}
			if tc.women {
				// syntheticRequest: odd-indexed employees are F; men are not listed.
				for _, m := range res.Missing {
					if m.Binding == "emp.gender" {
						t.Errorf("gender reported missing: %+v", m)
					}
				}
			}
		})
	}
}

func karmaKeys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// An organisation with the watermark turned off gets neither the PDF K mark
// nor the Karma Pack workbook's K header picture.
func TestKarmaPackNoWatermark(t *testing.T) {
	if exec.Command("python3", "-I", "-c", "import openpyxl").Run() != nil {
		t.Skip("python3 with openpyxl unavailable")
	}
	lib, err := library.Load()
	if err != nil {
		t.Fatal(err)
	}
	var html []byte
	fake := func(ctx context.Context, h []byte, p render.PrintPlan) ([]byte, render.PrintInfo, error) {
		html = h
		return []byte("%PDF-1.4 fake"), render.PrintInfo{Engine: "fake", Planned: len(p.Pages)}, nil
	}
	r := New(Config{FormatsDir: formatsSourceDir(t), Print: fake})
	e, ok := lib.Get("karma-lc-central-code-wages-iv-register-of-wages-overtime-advances-fine")
	if !ok {
		t.Fatal("no Form IV entry")
	}
	req := syntheticRequest(e)
	req.Watermark = false
	res, err := r.Render(context.Background(), req)
	if err != nil {
		t.Fatal(err)
	}
	if res.Manifest["watermark"] != false || res.Manifest["watermark_sha256"] == WatermarkSHA256 {
		t.Errorf("manifest watermark %v %v", res.Manifest["watermark"], res.Manifest["watermark_sha256"])
	}
	if strings.Contains(string(html), `class="wm"`) || strings.Contains(string(html), "data:image/png") {
		t.Error("PDF HTML still has the watermark")
	}
	zr, err := zip.NewReader(bytes.NewReader(res.XLSX), int64(len(res.XLSX)))
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range zr.File {
		if strings.Contains(f.Name, "vmlDrawingKarmaHF") || strings.Contains(f.Name, "karma_hf_") {
			t.Errorf("header picture part %s present", f.Name)
		}
		if f.Name == "xl/worksheets/sheet1.xml" {
			rc, _ := f.Open()
			b, _ := io.ReadAll(rc)
			rc.Close()
			if strings.Contains(string(b), "<legacyDrawingHF") {
				t.Error("header picture reference present")
			}
		}
	}
}
