package render

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"os"
	"strings"
	"testing"
)

func printDoc(t *testing.T, pages int, body string) []byte {
	t.Helper()
	raw, _, err := PinnedFontFiles()
	if err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html><head><meta charset="utf-8"><meta http-equiv="Content-Security-Policy" content="` + PrintCSP + `"><style>`)
	fmt.Fprintf(&b, `@font-face{font-family:"L";src:url(data:font/ttf;base64,%s)}`, base64.StdEncoding.EncodeToString(raw["LiberationSans-Regular.ttf"]))
	fmt.Fprintf(&b, `@font-face{font-family:"K";src:url(data:font/ttf;base64,%s)}`, base64.StdEncoding.EncodeToString(raw["NotoSansKannada-Regular.ttf"]))
	b.WriteString(`@page p{size:595.28pt 841.89pt;margin:0} body{margin:0;font-family:"L","K"} .pg{page:p;width:595.28pt;height:841.89pt;overflow:hidden;break-after:page} .pg:last-child{break-after:auto}</style></head><body>`)
	for i := 0; i < pages; i++ {
		fmt.Fprintf(&b, `<div class="pg">Page %d %s</div>`, i+1, body)
	}
	b.WriteString(`</body></html>`)
	return []byte(b.String())
}

func TestCheckPrintableHTML(t *testing.T) {
	good := printDoc(t, 1, "ok")
	if err := CheckPrintableHTML(good); err != nil {
		t.Fatal(err)
	}
	g := string(good)
	for name, bad := range map[string]string{
		"script":     strings.Replace(g, "ok", "<script>alert(1)</script>", 1),
		"handler":    strings.Replace(g, `<div class="pg">`, `<div class="pg" onload="x()">`, 1),
		"js url":     strings.Replace(g, "ok", `<a href="javascript:x()">x</a>`, 1),
		"remote img": strings.Replace(g, "ok", `<img src="https://example.com/a.png">`, 1),
		"relative":   strings.Replace(g, "ok", `<img src="a.png">`, 1),
		"css url":    strings.Replace(g, "body{margin:0;", "body{background:url(https://example.com/x.png);margin:0;", 1),
		"file url":   strings.Replace(g, "body{margin:0;", "body{background:url(file:///etc/passwd);margin:0;", 1),
		"import":     strings.Replace(g, "<style>", "<style>@import 'x.css';", 1),
		"no csp":     strings.Replace(g, PrintCSP, "default-src *", 1),
		"two csp":    strings.Replace(g, "<style>", `<meta http-equiv="Content-Security-Policy" content="`+PrintCSP+`"><style>`, 1),
	} {
		if CheckPrintableHTML([]byte(bad)) == nil {
			t.Errorf("%s accepted", name)
		}
	}
}

func TestCheckPrintableHTMLAllowsEscapedText(t *testing.T) {
	g := string(printDoc(t, 1, "TEXTMARKER"))
	for _, text := range []string{"Plot 4 (Onsite=Gate 2)", "Disciplinary action = warning", "data=2025", "url(1)", "href = x", "javascript: none", "&lt;script&gt;"} {
		if err := CheckPrintableHTML([]byte(strings.Replace(g, "TEXTMARKER", html.EscapeString(text), 1))); err != nil {
			t.Errorf("%q rejected: %v", text, err)
		}
	}
	// Unescaped markup injected next to the text is still caught.
	if CheckPrintableHTML([]byte(strings.Replace(g, "TEXTMARKER", `x<img src="a.png">`, 1))) == nil {
		t.Error("injected markup accepted")
	}
}

func fakePDF(pages int, boxes []string, fonts []string, extra string) []byte {
	var b strings.Builder
	b.WriteString("%PDF-1.4\n")
	fmt.Fprintf(&b, "1 0 obj << /Type /Pages /Count %d >> endobj\n", pages)
	for i := 0; i < pages; i++ {
		fmt.Fprintf(&b, "%d 0 obj << /Type /Page /MediaBox [0 0 %s] >> endobj\n", i+2, boxes[i%len(boxes)])
	}
	for _, f := range fonts {
		fmt.Fprintf(&b, "<< /Type /Font /BaseFont /%s >>\n", f)
	}
	b.WriteString(extra)
	b.WriteString(strings.Repeat(" ", 100) + "\n%%EOF\n")
	return []byte(b.String())
}

func TestVerifyPrintedPDF(t *testing.T) {
	plan := PrintPlan{Pages: []PageSize{A4Landscape, A4Landscape}, AllowedFonts: []string{"LiberationSans", "NotoSansTamil"}, RequiredFonts: []string{"LiberationSans", "NotoSansTamil"}}
	fonts := []string{"AAAAAA+LiberationSans", "BAAAAA+LiberationSans-Bold", "CAAAAA+NotoSansTamil-Regular"}
	if _, got, err := VerifyPrintedPDF(fakePDF(2, []string{"841.92 594.96"}, fonts, ""), plan); err != nil || len(got) != 3 {
		t.Fatalf("valid PDF rejected: %v %v", err, got)
	}
	cases := map[string][]byte{
		"page count":     fakePDF(3, []string{"841.92 594.96"}, fonts, ""),
		"page size":      fakePDF(2, []string{"594.96 841.92"}, fonts, ""),
		"foreign font":   fakePDF(2, []string{"841.92 594.96"}, append(fonts, "DAAAAA+DejaVuSans"), ""),
		"type3":          fakePDF(2, []string{"841.92 594.96"}, fonts, "<< /Subtype /Type3 >>\n"),
		"missing tamil":  fakePDF(2, []string{"841.92 594.96"}, fonts[:2], ""),
		"object streams": fakePDF(2, []string{"841.92 594.96"}, fonts, "<< /Type /ObjStm >>\n"),
		"not pdf":        []byte(strings.Repeat("x", 200)),
	}
	for name, pdf := range cases {
		if _, _, err := VerifyPrintedPDF(pdf, plan); err == nil {
			t.Errorf("%s accepted", name)
		}
	}
	mixed := PrintPlan{Pages: []PageSize{A4Portrait, A3Landscape}, AllowedFonts: []string{"LiberationSans"}}
	if _, _, err := VerifyPrintedPDF(fakePDF(2, []string{"1191.12 841.92", "594.96 841.92"}, fonts[:1], ""), mixed); err != nil {
		t.Errorf("mixed sizes in any order: %v", err)
	}
}

func TestPrintHTMLRequiresPinnedChromium(t *testing.T) {
	plan := PrintPlan{Pages: []PageSize{A4Portrait}, AllowedFonts: []string{"LiberationSans"}}
	doc := printDoc(t, 1, "x")
	for _, env := range []map[string]string{
		{"RECORDS_PDF_ENGINE": ""},
		{"RECORDS_PDF_ENGINE": "pymupdf"},
		{"RECORDS_PDF_ENGINE": "chromium", "RECORDS_CHROMIUM_PATH": "/nonexistent"},
		{"RECORDS_PDF_ENGINE": "chromium", "RECORDS_CHROMIUM_PATH": "/bin/sh", "RECORDS_CHROMIUM_SHA256": ""},
	} {
		for k, v := range env {
			t.Setenv(k, v)
		}
		_, _, err := PrintHTML(context.Background(), doc, plan)
		var be *BlockedError
		if !errors.As(err, &be) || be.Blockers[0].Code != "PDF_ENGINE_UNAVAILABLE" {
			t.Errorf("%v: got %v", env, err)
		}
	}
}

func TestPinnedMetrics(t *testing.T) {
	m, err := PinnedMetrics()
	if err != nil {
		t.Fatal(err)
	}
	if w, ok := m.RuneWidth('A', false); !ok || w < 0.6 || w > 0.7 {
		t.Errorf("A advance %v", w)
	}
	// The pinned Liberation Sans has no U+20B9 rupee sign.
	if m.LatinHasGlyph('₹') || !m.HasGlyph('ಕ') || m.LatinHasGlyph('ಕ') || m.HasGlyph('க') {
		t.Error("glyph coverage")
	}
	_, hashes, err := PinnedFontFiles()
	if err != nil || hashes["LiberationSans-Regular.ttf"] != pinnedFontSHA256["LiberationSans-Regular.ttf"] {
		t.Errorf("pinned font files %v", err)
	}
}

func TestPrintHTMLChromium(t *testing.T) {
	chrome := os.Getenv("RECORDS_PDF_ENGINE_TEST_CHROMIUM")
	if chrome == "" {
		t.Skip("set RECORDS_PDF_ENGINE_TEST_CHROMIUM to the Chromium executable path")
	}
	t.Setenv("RECORDS_PDF_ENGINE", "chromium")
	t.Setenv("RECORDS_CHROMIUM_PATH", chrome)
	raw, err := os.ReadFile(chrome)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("RECORDS_CHROMIUM_SHA256", Hash(raw))
	plan := PrintPlan{Pages: []PageSize{A4Portrait, A4Portrait, A4Portrait}, AllowedFonts: []string{"LiberationSans", "NotoSansKannada"}, RequiredFonts: []string{"LiberationSans", "NotoSansKannada"}}
	pdf, info, err := PrintHTML(context.Background(), printDoc(t, 3, "ಕನ್ನಡ text"), plan)
	if err != nil {
		t.Fatal(err)
	}
	if info.Engine != "chromium" || !info.Pinned || info.Planned != 3 || len(info.PageSizes) != 3 || len(info.HTMLSHA256) != 64 {
		t.Fatalf("info %+v", info)
	}
	if text, ok := pdfText(t, pdf); ok && (!strings.Contains(text, "Page 3") || !strings.Contains(text, "ಕನ್ನಡ")) {
		t.Errorf("text %q", text)
	}
	// A wrong plan fails closed.
	plan.Pages = plan.Pages[:2]
	if _, _, err := PrintHTML(context.Background(), printDoc(t, 3, "x"), plan); err == nil || !strings.Contains(err.Error(), "PDF_PAGE_COUNT_MISMATCH") {
		t.Errorf("page mismatch: %v", err)
	}
}
