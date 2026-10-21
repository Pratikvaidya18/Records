// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Workstream U: intake formats, password-protected files and control totals
// on every tabular upload (BRD R05.03–R05.08, R05.11, R05.17).
//
// The router passes each tabular upload route (intakeRoutes) through
// intakeServe before its handler runs:
//
//   - Password-protected files (encrypted OOXML in a CFB container,
//     encrypted ZIP entries, PDFs with an /Encrypt dictionary) are refused
//     with the named error password_protected and guidance. Records never
//     asks for or stores a file password.
//   - Legacy .xls, .xlsb and .ods workbooks are converted to .xlsx by the
//     pinned LibreOffice (RECORDS_SOFFICE_PATH and RECORDS_SOFFICE_SHA256, as
//     for notices) in a fresh profile with macros disabled, no network and a
//     time limit; without the pin the upload is refused with
//     conversion_unavailable and the advice to save as .xlsx.
//   - Tables in DOCX, HTML and text PDFs (pdftotext -layout, then a column
//     detector) become an .xlsx with one sheet per table, which then goes
//     through the same handler, so the mapping flow reads them like any
//     client workbook. Scanned PDFs and images need OCR, which is not
//     installed: they are refused with ocr_unavailable (GAPS: R05.07).
//   - Control totals: data rows per sheet and sums of money columns are
//     computed for the file the handler reads. When the uploader states
//     expected_rows or expected_totals (form fields), they are compared and
//     a mismatch refuses the upload before anything is saved. The totals are
//     returned in the response ("intake") and the X-Records-Intake header.
//
// The handlers themselves are unchanged: they receive an .xlsx (or the
// original file) exactly as if it had been uploaded.

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"log"
	"math"
	"math/big"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const (
	intakeConvertLimit = 90 * time.Second
	intakeMaxTables    = 20
	intakeMaxRows      = 20000
	intakePDFPages     = 200
)

// intakeRoutes are the tabular upload routes (path patterns as registered).
var intakeRoutes = map[string]bool{
	"datasets/upload": true, "entities/{id}/locations/upload": true, "onboarding/imports": true, "mapping/uploads": true,
	"masters/{name}/upload": true, "gov/layouts/import": true, "restructure/import": true, "templates/check": true,
}

func intakeRouteKey(segs []string) string { return strings.Join(segs, "/") }

func intakeCovers(segs []string) bool {
	k := intakeRouteKey(segs)
	if intakeRoutes[k] {
		return true
	}
	return len(segs) == 3 && segs[0] == "bulk" && segs[2] == "imports"
}

// intakeSem bounds concurrent conversions (LibreOffice and pdftotext).
var intakeSem = make(chan struct{}, 2)

// ---------- the supported-input list ----------

type intakeFormat struct {
	Format string `json:"format"`
	Ext    string `json:"extensions"`
	Status string `json:"status"` // supported | converted | needs_converter | not_available
	How    string `json:"how"`
}

func intakeFormats(ocrOK, vlmOK bool) []intakeFormat {
	ocr, hand := "not_available", "not_available"
	if ocrOK {
		ocr = "converted"
	}
	if vlmOK {
		hand = "converted"
	}
	conv := "converted"
	if _, ok := intakeSoffice(); !ok {
		conv = "needs_converter"
	}
	pdf := "converted"
	if _, err := exec.LookPath("pdftotext"); err != nil {
		pdf = "needs_converter"
	}
	return []intakeFormat{
		{"Excel workbook", ".xlsx", "supported", "Read directly. Macros, formulas and error cells are refused; values only."},
		{"CSV", ".csv", "supported", "UTF-8, comma separated, first row is the header."},
		{"Legacy Excel", ".xls", conv, "Converted to .xlsx by the pinned LibreOffice with macros disabled, then read as .xlsx."},
		{"Excel binary", ".xlsb", conv, "Converted to .xlsx by the pinned LibreOffice with macros disabled."},
		{"OpenDocument spreadsheet", ".ods", conv, "Converted to .xlsx by the pinned LibreOffice with macros disabled."},
		{"Word document tables", ".docx", "converted", "Each table becomes a sheet; use the mapping screen to match its columns."},
		{"HTML tables", ".html, .htm", "converted", "Each <table> becomes a sheet; scripts and styles are ignored."},
		{"PDF with text", ".pdf", pdf, "Text is extracted with its layout and table columns are detected; check the preview, as layouts vary."},
		{"Scanned PDF or image", ".pdf, .png, .jpg, .tif", ocr, "Read by OCR (Tesseract 5, pinned) when configured; every cell keeps its confidence and low-confidence values need a person's confirmation on the mapping screen. Scan at 300 dpi, straight, with good contrast."},
		{"Handwriting", ".pdf, .png, .jpg", hand, "Only through the vision-language model when one is configured (upload with ocr_engine=vlm); every value needs confirmation."},
		{"Password-protected file", "any", "not_available", "Remove the password in the source program and upload again; Records never asks for file passwords."},
	}
}

func (s *Server) handleIntakeFormats(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	if a == nil { // public route: a signed-in caller sees its own organisation's limits (D-028)
		a, _ = s.authenticateActing(r)
	}
	org := settingOrgOf(a)
	lim := s.uploadLimits(org)
	writeJSON(w, http.StatusOK, map[string]any{"formats": intakeFormats(s.ocrAvailable()), "max_bytes": s.kUploadMax(org), "max_columns": lim.Cols, "max_rows": lim.Rows, "max_cells": lim.Cells,
		"control_totals": "Optional at upload: expected_rows (a number, or Sheet=N;Sheet2=M) and expected_totals (Column=amount or Sheet.Column=amount, separated by ;). A mismatch refuses the upload and saves nothing.",
		"limits":         map[string]any{"pdf_pages": intakePDFPages, "tables": intakeMaxTables, "rows_per_table": intakeMaxRows}})
	return nil
}

// ---------- router hook ----------

// intakeServe runs the route's handler, first normalising a tabular upload
// and checking its control totals (see the file comment).
func (s *Server) intakeServe(w http.ResponseWriter, r *http.Request, rte *route, p params, a *authCtx) {
	run := func(w http.ResponseWriter, r *http.Request) {
		if e := rte.h(w, r, p, a); e != nil {
			writeErr(w, e)
		}
	}
	if r.Method == http.MethodPost { // OCR values awaiting confirmation never reach a conversion (ocr.go)
		if e := s.ocrGate(a, intakeRouteKey(rte.segs), p["id"]); e != nil {
			writeErr(w, e)
			return
		}
	}
	if r.Method != http.MethodPost || !intakeCovers(rte.segs) {
		run(w, r)
		return
	}
	mt, mp, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" || mp["boundary"] == "" {
		run(w, r)
		return
	}
	lim := s.uploadLimits(settingOrgOf(a))    // workstream U: the organisation's column, row and cell caps (D-028)
	maxBytes := s.kUploadMax(settingOrgOf(a)) // workstream K: per organisation (D-028)
	body, err := io.ReadAll(io.LimitReader(r.Body, maxBytes+1<<20+1))
	if err != nil {
		writeErr(w, errf(http.StatusBadRequest, "invalid_upload", "the upload could not be read"))
		return
	}
	if int64(len(body)) > maxBytes+1<<20 {
		r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(body), r.Body)) // the handler applies its own size limit
		run(w, r)
		return
	}
	r.Body = io.NopCloser(bytes.NewReader(body))
	form, err := intakeParseForm(body, mp["boundary"], maxBytes)
	if err != nil || form.file == nil {
		run(w, r)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 2*intakeConvertLimit)
	defer cancel()
	res, ae := intakeNormalise(ctx, form.filename, form.file)
	var ocr *OCRRecord
	if ae != nil && ae.Code == "ocr_unavailable" && (res.format == "image" || res.format == "pdf") {
		res, ocr, ae = s.intakeOCR(ctx, a, form.filename, res.format, form.file, form.fields["ocr_engine"] == "vlm")
	}
	if ae != nil {
		writeErr(w, ae)
		return
	}
	mappingUpload := intakeRouteKey(rte.segs) == "mapping/uploads"
	if ocr != nil && ocr.Flagged > 0 && !mappingUpload {
		e := errf(http.StatusUnprocessableEntity, "ocr_needs_confirmation", "%d value(s) read by OCR need confirmation; upload the scan on the column mapping screen, confirm the flagged values there, then convert", ocr.Flagged)
		e.Extra = map[string]any{"ocr": ocrSummary(ocr)}
		writeErr(w, e)
		return
	}
	info := map[string]any{"format": res.format, "filename": res.filename}
	if res.from != "" {
		info["converted_from"] = res.from
		info["conversion"] = res.how
	}
	if len(res.pages) > 0 {
		info["source_pages"] = res.pages
	}
	if ocr != nil {
		info["ocr"] = ocrSummary(ocr)
	}
	ct := intakeControlTotals(res.filename, res.data, lim)
	if ct != nil {
		cmp, diffs := intakeCompare(ct, form.fields["expected_rows"], form.fields["expected_totals"])
		ct.Status, ct.Differences = cmp, diffs
		info["control_totals"] = ct
		if cmp == "mismatch" {
			e := errf(http.StatusUnprocessableEntity, "control_totals_mismatch", "the file does not match the control totals you entered (%s); nothing was saved", strings.Join(diffs, "; "))
			e.Extra = map[string]any{"intake": info}
			writeErr(w, e)
			return
		}
		if cmp == "invalid" {
			e := errf(http.StatusBadRequest, "invalid_control_totals", "expected_rows must be a number or Sheet=N pairs, and expected_totals Column=amount pairs (%s)", strings.Join(diffs, "; "))
			writeErr(w, e)
			return
		}
	}
	if res.from != "" {
		nb, ctype, err := intakeRebuildForm(form, res.filename, res.data)
		if err != nil {
			writeErr(w, errf(http.StatusInternalServerError, "internal", "could not prepare the converted file"))
			return
		}
		r.Body = io.NopCloser(bytes.NewReader(nb))
		r.ContentLength = int64(len(nb))
		r.Header.Set("Content-Type", ctype)
		r.Header.Set("Content-Length", strconv.Itoa(len(nb)))
	}
	if b, err := json.Marshal(intakeHeaderSummary(info)); err == nil {
		w.Header().Set("X-Records-Intake", string(b))
	}
	iw := &intakeWriter{ResponseWriter: w, info: info}
	run(iw, r.WithContext(context.WithValue(r.Context(), intakeCtxKey{}, info)))
	if ocr != nil && iw.status < 300 {
		var created struct {
			ID string `json:"id"`
		}
		if mappingUpload && json.Unmarshal(iw.buf.Bytes(), &created) == nil {
			ocr.UploadID = created.ID
		}
		if err := s.ocrSave(ocr); err != nil {
			log.Printf("platform: save ocr record %s: %v", ocr.ID, err)
		}
	}
	iw.flush()
}

type intakeCtxKey struct{}

// intakeInfo returns the intake summary of the current upload, if any.
func intakeInfo(r *http.Request) map[string]any {
	v, _ := r.Context().Value(intakeCtxKey{}).(map[string]any)
	return v
}

func intakeHeaderSummary(info map[string]any) map[string]any {
	out := map[string]any{"format": info["format"]}
	if v, ok := info["converted_from"]; ok {
		out["converted_from"] = v
	}
	if ct, ok := info["control_totals"].(*intakeTotals); ok {
		out["rows"], out["status"] = ct.Rows, ct.Status
	}
	return out
}

// intakeWriter adds the intake summary to a JSON object response.
type intakeWriter struct {
	http.ResponseWriter
	info   map[string]any
	status int
	buf    bytes.Buffer
}

func (w *intakeWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
}

func (w *intakeWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.buf.Write(b)
}

func (w *intakeWriter) flush() {
	status := w.status
	if status == 0 {
		status = http.StatusOK
	}
	body := w.buf.Bytes()
	if strings.HasPrefix(w.Header().Get("Content-Type"), "application/json") {
		t := bytes.TrimSpace(body)
		if len(t) >= 2 && t[0] == '{' && t[len(t)-1] == '}' && !bytes.Contains(t[:min(len(t), 64)], []byte(`"intake"`)) {
			if extra, err := json.Marshal(w.info); err == nil {
				inner := bytes.TrimSpace(t[1 : len(t)-1])
				var nb bytes.Buffer
				nb.WriteByte('{')
				if len(inner) > 0 {
					nb.Write(inner)
					nb.WriteByte(',')
				}
				nb.WriteString(`"intake":`)
				nb.Write(extra)
				nb.WriteString("}\n")
				body = nb.Bytes()
			}
		}
	}
	w.Header().Del("Content-Length")
	w.ResponseWriter.WriteHeader(status)
	_, _ = w.ResponseWriter.Write(body)
}

// ---------- multipart ----------

type intakeForm struct {
	order    []string // field names in order, "\x00file" for the file
	fields   map[string]string
	fileName string // form field name of the file
	filename string
	ctype    string
	file     []byte
}

func intakeParseForm(body []byte, boundary string, maxBytes int64) (*intakeForm, error) {
	mr := multipart.NewReader(bytes.NewReader(body), boundary)
	f := &intakeForm{fields: map[string]string{}}
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			return f, nil
		}
		if err != nil {
			return nil, fmt.Errorf("read multipart: %w", err)
		}
		b, err := io.ReadAll(io.LimitReader(part, maxBytes+1))
		if err != nil {
			return nil, fmt.Errorf("read part: %w", err)
		}
		name := part.FormName()
		if part.FileName() != "" && name == "file" && f.file == nil {
			f.fileName, f.filename, f.ctype, f.file = name, part.FileName(), part.Header.Get("Content-Type"), b
			f.order = append(f.order, "\x00file")
			continue
		}
		if len(b) <= 1<<16 {
			f.fields[name] = string(b)
			f.order = append(f.order, name)
		}
	}
}

func intakeRebuildForm(f *intakeForm, filename string, data []byte) ([]byte, string, error) {
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	for _, n := range f.order {
		if n == "\x00file" {
			h := textproto.MIMEHeader{}
			h.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, f.fileName, strings.ReplaceAll(filename, `"`, "")))
			h.Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
			pw, err := mw.CreatePart(h)
			if err != nil {
				return nil, "", err
			}
			if _, err := pw.Write(data); err != nil {
				return nil, "", err
			}
			continue
		}
		if err := mw.WriteField(n, f.fields[n]); err != nil {
			return nil, "", err
		}
	}
	if err := mw.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), mw.FormDataContentType(), nil
}

// ---------- detection and conversion ----------

type intakeResult struct {
	format   string // what the handler receives: xlsx | csv | other
	from     string // original format when converted
	how      string
	filename string
	data     []byte
	pages    []intakePageRef
}

type intakePageRef struct {
	Sheet string `json:"sheet"`
	Page  int    `json:"page"`
	Rows  string `json:"rows"` // spreadsheet rows of the sheet that came from that page
}

var (
	intakeCFBMagic = []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}
	errIntakePwd   = &apiError{Status: http.StatusUnprocessableEntity, Code: "password_protected",
		Msg: "the file is password-protected. Records never asks for file passwords: open it in Excel (or the program that made it), remove the password (File > Info > Protect > Encrypt with password, clear it), save it and upload it again"}
)

func utf16le(s string) []byte {
	b := make([]byte, 0, len(s)*2)
	for _, r := range s {
		b = append(b, byte(r), 0)
	}
	return b
}

// intakeSniff names a file's real format from its bytes (the name is only a hint).
func intakeSniff(name string, b []byte) string {
	ext := strings.ToLower(filepath.Ext(name))
	switch {
	case bytes.HasPrefix(b, intakeCFBMagic):
		if intakeCFBEncrypted(name, b) { // workstream B, PG-L07: OOXML inside an OLE container
			return "encrypted"
		}
		if bytes.Contains(b, utf16le("EncryptedPackage")) || bytes.Contains(b, utf16le("EncryptionInfo")) {
			return "encrypted"
		}
		if bytes.Contains(b, utf16le("Workbook")) || bytes.Contains(b, utf16le("Book")) {
			if bytes.Contains(b, utf16le("FilePass")) {
				return "encrypted"
			}
			return "xls"
		}
		if bytes.Contains(b, utf16le("WordDocument")) {
			return "doc"
		}
		return "ole"
	case bytes.HasPrefix(b, []byte("PK\x03\x04")):
		zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		if err != nil {
			return "unknown"
		}
		kind := "zip"
		for _, f := range zr.File {
			if f.Flags&0x1 != 0 {
				return "encrypted"
			}
			switch strings.ToLower(f.Name) {
			case "xl/workbook.bin":
				kind = "xlsb"
			case "xl/workbook.xml":
				if kind == "zip" {
					kind = "xlsx"
				}
			case "word/document.xml":
				kind = "docx"
			case "content.xml":
				if kind == "zip" && bytes.Contains(b, []byte("application/vnd.oasis.opendocument.spreadsheet")) {
					kind = "ods"
				}
			}
		}
		return kind
	case bytes.HasPrefix(b, []byte("%PDF-")):
		if bytes.Contains(b, []byte("/Encrypt")) {
			return "encrypted"
		}
		return "pdf"
	case bytes.HasPrefix(b, []byte{0x89, 'P', 'N', 'G'}), bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}),
		bytes.HasPrefix(b, []byte("II*\x00")), bytes.HasPrefix(b, []byte("MM\x00*")), bytes.HasPrefix(b, []byte("GIF8")):
		return "image"
	}
	head := strings.ToLower(string(b[:min(len(b), 2048)]))
	if strings.Contains(head, "<html") || strings.Contains(head, "<!doctype html") || strings.Contains(head, "<table") || ext == ".html" || ext == ".htm" {
		return "html"
	}
	if ext == ".csv" || ext == ".txt" {
		return "csv"
	}
	return "unknown"
}

func intakeXLSXName(name string) string {
	base := strings.TrimSuffix(filepath.Base(name), filepath.Ext(name))
	if base == "" || base == "." {
		base = "upload"
	}
	return base + ".xlsx"
}

func intakeNormalise(ctx context.Context, name string, data []byte) (intakeResult, *apiError) {
	kind := intakeSniff(name, data)
	res := intakeResult{format: kind, filename: name, data: data}
	switch kind {
	case "xlsx", "csv", "unknown", "zip":
		if kind == "unknown" || kind == "zip" {
			res.format = "other"
		}
		return res, nil
	case "encrypted":
		return res, errIntakePwd
	case "image":
		return res, intakeOCRErr("an image")
	case "doc", "ole":
		return res, errf(http.StatusUnsupportedMediaType, "unsupported_file", "legacy Word (.doc) files are not read; save the document as .docx (or the table as .xlsx) and upload it again")
	case "xls", "xlsb", "ods":
		out, err := intakeSofficeConvert(ctx, kind, data)
		if err != nil {
			return res, err
		}
		return intakeResult{format: "xlsx", from: kind, how: "LibreOffice (pinned), macros disabled", filename: intakeXLSXName(name), data: out}, nil
	case "docx", "html", "pdf":
		var tables [][][]string
		var pages [][]int
		var ae *apiError
		how := ""
		switch kind {
		case "docx":
			tables, ae = intakeDOCXTables(data)
			how = "tables read from the document"
		case "html":
			tables, ae = intakeHTMLTables(data)
			how = "tables read from the page; scripts ignored"
		case "pdf":
			tables, pages, ae = intakePDFTables(ctx, data)
			how = "pdftotext -layout, columns detected from the header line"
		}
		if ae != nil {
			return res, ae
		}
		if len(tables) == 0 {
			return res, errf(http.StatusUnprocessableEntity, "no_tables", "no table was found in the %s; upload the data as .xlsx or .csv", strings.ToUpper(kind))
		}
		var sheets []xlsxSheet
		var refs []intakePageRef
		for i, t := range tables {
			sh := fmt.Sprintf("Table %d", i+1)
			sheets = append(sheets, xlsxSheet{Name: sh, Rows: t, Bold: 1})
			if i < len(pages) {
				refs = append(refs, intakePageRuns(sh, pages[i])...)
			}
		}
		out, err := writeXLSX(sheets)
		if err != nil {
			return res, errf(http.StatusInternalServerError, "internal", "could not convert the file")
		}
		return intakeResult{format: "xlsx", from: kind, how: how, filename: intakeXLSXName(name), data: out, pages: refs}, nil
	}
	return res, nil
}

func intakeOCRErr(what string) *apiError {
	return errf(http.StatusUnprocessableEntity, "ocr_unavailable", "%s needs text recognition (OCR), which is not installed on this server; export or type the data into the template (.xlsx or .csv) and upload that", what)
}

// intakePageRuns compresses a table's row→page list into runs.
func intakePageRuns(sheet string, pages []int) []intakePageRef {
	var out []intakePageRef
	start := 0
	for i := 1; i <= len(pages); i++ {
		if i == len(pages) || pages[i] != pages[start] {
			out = append(out, intakePageRef{Sheet: sheet, Page: pages[start], Rows: fmt.Sprintf("%d-%d", start+2, i+1)})
			start = i
		}
	}
	return out
}

// ---------- LibreOffice ----------

var intakeHex64 = regexp.MustCompile(`^[0-9a-f]{64}$`)

// intakeSoffice returns the pinned LibreOffice executable when configured
// and unchanged.
func intakeSoffice() (string, bool) {
	path, pin := os.Getenv("RECORDS_SOFFICE_PATH"), os.Getenv("RECORDS_SOFFICE_SHA256")
	if path == "" || !filepath.IsAbs(path) || !intakeHex64.MatchString(pin) {
		return "", false
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", false
	}
	f, err := os.Open(resolved)
	if err != nil {
		return "", false
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil || hex.EncodeToString(h.Sum(nil)) != pin {
		return "", false
	}
	return resolved, true
}

// intakeMacroOff makes the fresh profile refuse every macro.
const intakeMacroOff = `<?xml version="1.0" encoding="UTF-8"?>
<oor:items xmlns:oor="http://openoffice.org/2001/registry" xmlns:xs="http://www.w3.org/2001/XMLSchema" xmlns:xsi="http://www.w3.org/2001/XMLSchema-instance">
<item oor:path="/org.openoffice.Office.Common/Security/Scripting"><prop oor:name="MacroSecurityLevel" oor:op="fuse"><value>3</value></prop></item>
<item oor:path="/org.openoffice.Office.Common/Security/Scripting"><prop oor:name="DisableMacrosExecution" oor:op="fuse"><value>true</value></prop></item>
<item oor:path="/org.openoffice.Office.Common/Security"><prop oor:name="BlockUntrustedRefererLinks" oor:op="fuse"><value>true</value></prop></item>
<item oor:path="/org.openoffice.Office.Calc/Formula/Load"><prop oor:name="OOXMLRecalcMode" oor:op="fuse"><value>1</value></prop></item>
</oor:items>
`

func intakeSofficeConvert(ctx context.Context, kind string, data []byte) ([]byte, *apiError) {
	bin, ok := intakeSoffice()
	if !ok {
		return nil, errf(http.StatusUnprocessableEntity, "conversion_unavailable",
			"%s files are converted by the pinned LibreOffice, which is not configured on this server (RECORDS_SOFFICE_PATH and RECORDS_SOFFICE_SHA256); save the file as .xlsx and upload it again", strings.ToUpper(kind))
	}
	select {
	case intakeSem <- struct{}{}:
		defer func() { <-intakeSem }()
	case <-ctx.Done():
		return nil, errf(http.StatusServiceUnavailable, "busy", "the converter is busy; try again shortly")
	}
	work, err := os.MkdirTemp("", "records-intake-")
	if err != nil {
		return nil, errf(http.StatusInternalServerError, "internal", "could not prepare the conversion")
	}
	defer os.RemoveAll(work)
	prof := filepath.Join(work, "profile", "user")
	if err := os.MkdirAll(prof, 0o700); err != nil {
		return nil, errf(http.StatusInternalServerError, "internal", "could not prepare the conversion")
	}
	if err := os.WriteFile(filepath.Join(prof, "registrymodifications.xcu"), []byte(intakeMacroOff), 0o600); err != nil {
		return nil, errf(http.StatusInternalServerError, "internal", "could not prepare the conversion")
	}
	in := filepath.Join(work, "upload."+kind)
	if err := os.WriteFile(in, data, 0o600); err != nil {
		return nil, errf(http.StatusInternalServerError, "internal", "could not prepare the conversion")
	}
	out := filepath.Join(work, "out")
	if err := os.Mkdir(out, 0o700); err != nil {
		return nil, errf(http.StatusInternalServerError, "internal", "could not prepare the conversion")
	}
	cctx, cancel := context.WithTimeout(ctx, intakeConvertLimit)
	defer cancel()
	args := []string{"--headless", "--norestore", "--nolockcheck", "--nodefault", "--nologo",
		"-env:UserInstallation=file://" + filepath.ToSlash(filepath.Join(work, "profile")),
		"--convert-to", "xlsx:Calc MS Excel 2007 XML", "--outdir", out, in}
	env := []string{"PATH=/usr/bin:/bin", "HOME=" + work, "TMPDIR=" + work, "LANG=C.UTF-8", "SAL_USE_VCLPLUGIN=svp"}
	for attempt := 0; attempt < 2; attempt++ { // a fresh profile may only initialise on the first run
		if _, err := intakeRun(cctx, work, env, bin, args...); cctx.Err() != nil {
			return nil, errf(http.StatusUnprocessableEntity, "conversion_failed", "the %s file took too long to convert; save it as .xlsx and upload it again", strings.ToUpper(kind))
		} else if err == nil {
			if b, rerr := os.ReadFile(filepath.Join(out, "upload.xlsx")); rerr == nil && len(b) > 0 {
				return b, nil
			}
		}
	}
	return nil, errf(http.StatusUnprocessableEntity, "conversion_failed", "the %s file could not be converted; save it as .xlsx and upload it again", strings.ToUpper(kind))
}

func intakeRun(ctx context.Context, dir string, env []string, name string, args ...string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Dir, cmd.Env = dir, env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	cmd.WaitDelay = 2 * time.Second
	var buf bytes.Buffer
	cmd.Stdout = &buf
	err := cmd.Run()
	if cmd.Process != nil {
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
	if err != nil {
		return buf.Bytes(), fmt.Errorf("run %s: %w", filepath.Base(name), err)
	}
	return buf.Bytes(), nil
}

// ---------- DOCX ----------

func intakeDOCXTables(data []byte) ([][][]string, *apiError) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errf(http.StatusUnprocessableEntity, "invalid_upload", "the .docx file could not be opened")
	}
	for _, f := range zr.File {
		l := strings.ToLower(f.Name)
		if strings.Contains(l, "vbaproject") || strings.Contains(l, "activex") {
			return nil, errf(http.StatusUnprocessableEntity, "invalid_upload", "%s", errMacro.Error())
		}
	}
	for _, f := range zr.File {
		if f.Name != "word/document.xml" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			break
		}
		b, err := io.ReadAll(io.LimitReader(rc, xlsxMaxPart+1))
		rc.Close()
		if err != nil || len(b) > xlsxMaxPart {
			return nil, errf(http.StatusUnprocessableEntity, "invalid_upload", "the document is too large")
		}
		return intakeMarkupTables(b, "tbl", "tr", "tc", false), nil
	}
	return nil, errf(http.StatusUnprocessableEntity, "invalid_upload", "the .docx file has no document body")
}

// ---------- HTML ----------

func intakeHTMLTables(data []byte) ([][][]string, *apiError) {
	if len(data) > xlsxMaxPart {
		return nil, errf(http.StatusUnprocessableEntity, "invalid_upload", "the page is too large")
	}
	return intakeMarkupTables(data, "table", "tr", "td", true), nil
}

// intakeMarkupTables collects table cell text from WordprocessingML or HTML.
// Nested tables are flattened into their outer cell.
func intakeMarkupTables(b []byte, tableTag, rowTag, cellTag string, html bool) [][][]string {
	d := xml.NewDecoder(bytes.NewReader(b))
	if html {
		d.Strict, d.AutoClose, d.Entity = false, xml.HTMLAutoClose, xml.HTMLEntity
	}
	var tables [][][]string
	depth, skip := 0, 0
	var cur [][]string
	var row []string
	var cell strings.Builder
	inCell := false
	isCell := func(n string) bool { return n == cellTag || (html && n == "th") }
	for {
		tok, err := d.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			n := strings.ToLower(t.Name.Local)
			switch {
			case html && (n == "script" || n == "style"):
				skip++
			case n == tableTag:
				depth++
				if depth == 1 {
					cur = nil
				}
			case depth == 1 && n == rowTag:
				row = nil
			case depth == 1 && isCell(n):
				inCell = true
				cell.Reset()
			case inCell && (n == "p" || n == "br" || n == "tab" || n == "div"):
				if cell.Len() > 0 {
					cell.WriteByte(' ')
				}
			}
		case xml.EndElement:
			n := strings.ToLower(t.Name.Local)
			switch {
			case html && (n == "script" || n == "style"):
				if skip > 0 {
					skip--
				}
			case n == tableTag:
				if depth == 1 && len(cur) >= 2 && len(tables) < intakeMaxTables {
					tables = append(tables, intakeSquare(cur))
				}
				if depth > 0 {
					depth--
				}
			case depth == 1 && n == rowTag:
				if len(row) > 0 && len(cur) < intakeMaxRows {
					cur = append(cur, row)
				}
			case depth == 1 && isCell(n):
				inCell = false
				row = append(row, strings.Join(strings.Fields(cell.String()), " "))
			}
		case xml.CharData:
			if inCell && skip == 0 {
				cell.Write(t)
			}
		}
	}
	return tables
}

// intakeSquare pads rows to the widest row and drops fully blank rows.
func intakeSquare(rows [][]string) [][]string {
	w := 0
	for _, r := range rows {
		w = max(w, len(r))
	}
	w = min(w, xlsxLimits().Cols)
	var out [][]string
	for _, r := range rows {
		if len(r) > w {
			r = r[:w]
		}
		blank := true
		for _, c := range r {
			if c != "" {
				blank = false
			}
		}
		if blank {
			continue
		}
		for len(r) < w {
			r = append(r, "")
		}
		out = append(out, r)
	}
	return out
}

// ---------- PDF ----------

var intakeGapRe = regexp.MustCompile(`\S+(?: \S+)*`)

func intakePDFTables(ctx context.Context, data []byte) ([][][]string, [][]int, *apiError) {
	bin, err := exec.LookPath("pdftotext")
	if err != nil {
		return nil, nil, errf(http.StatusUnprocessableEntity, "conversion_unavailable", "PDF text extraction (pdftotext) is not installed on this server; export the table as .xlsx or .csv")
	}
	select {
	case intakeSem <- struct{}{}:
		defer func() { <-intakeSem }()
	case <-ctx.Done():
		return nil, nil, errf(http.StatusServiceUnavailable, "busy", "the converter is busy; try again shortly")
	}
	work, err := os.MkdirTemp("", "records-intake-")
	if err != nil {
		return nil, nil, errf(http.StatusInternalServerError, "internal", "could not prepare the conversion")
	}
	defer os.RemoveAll(work)
	in := filepath.Join(work, "upload.pdf")
	if err := os.WriteFile(in, data, 0o600); err != nil {
		return nil, nil, errf(http.StatusInternalServerError, "internal", "could not prepare the conversion")
	}
	cctx, cancel := context.WithTimeout(ctx, intakeConvertLimit)
	defer cancel()
	out, err := intakeRun(cctx, work, []string{"PATH=/usr/bin:/bin", "HOME=" + work, "LANG=C.UTF-8"}, bin,
		"-layout", "-enc", "UTF-8", "-l", strconv.Itoa(intakePDFPages), "-q", in, "-")
	if err != nil {
		if strings.Contains(strings.ToLower(string(out)), "password") {
			return nil, nil, errIntakePwd
		}
		return nil, nil, errf(http.StatusUnsupportedMediaType, "unsupported_file", "the PDF could not be read; export the table as .xlsx or .csv")
	}
	text := string(out)
	if len(strings.Join(strings.Fields(text), "")) < 20 {
		return nil, nil, intakeOCRErr("this PDF has no text layer (a scan), so it")
	}
	tables, pages := intakeLayoutTables(text)
	return tables, pages, nil
}

type intakeSpan struct {
	start int
	text  string
}

func intakeSpans(line string) []intakeSpan {
	var out []intakeSpan
	for _, m := range intakeGapRe.FindAllStringIndex(line, -1) {
		out = append(out, intakeSpan{start: len([]rune(line[:m[0]])), text: line[m[0]:m[1]]})
	}
	return out
}

// intakeLayoutTables finds tables in layout text: a header line with at
// least two columns (separated by two or more spaces) followed by lines whose
// cells start near the header's columns. A header repeated on a later page
// continues the same table.
func intakeLayoutTables(text string) ([][][]string, [][]int) {
	var tables [][][]string
	var head []intakeSpan
	var cur [][]string
	headerKey := ""
	flush := func() {
		if len(cur) >= 2 && len(tables) < intakeMaxTables {
			tables = append(tables, cur)
		}
		cur, head, headerKey = nil, nil, ""
	}
	for _, page := range strings.Split(text, "\f") {
		blankRun := 0
		for _, line := range strings.Split(page, "\n") {
			spans := intakeSpans(line)
			if len(spans) == 0 {
				blankRun++
				if blankRun >= 2 && head != nil && len(cur) > 1 {
					flush()
				}
				continue
			}
			blankRun = 0
			key := strings.Join(strings.Fields(line), " ")
			if head != nil && key == headerKey {
				continue // header repeated on a new page
			}
			if head == nil {
				if len(spans) >= 2 {
					head, headerKey = spans, key
					row := make([]string, len(spans))
					for i, sp := range spans {
						row[i] = sp.text
					}
					cur = [][]string{row}
				}
				continue
			}
			if len(spans) < 2 {
				if len(cur) > 1 {
					flush()
				} else {
					head, cur = nil, nil
				}
				continue
			}
			row := make([]string, len(head))
			for _, sp := range spans {
				best := 0
				for i := range head {
					if head[i].start <= sp.start+2 {
						best = i
					}
				}
				if row[best] != "" {
					row[best] += " "
				}
				row[best] += sp.text
			}
			if len(cur) < intakeMaxRows {
				cur = append(cur, row)
			}
		}
	}
	flush()
	return tables, intakeRowPages(text, tables)
}

// intakeRowPages finds, for each data row, the page its first cell came from.
func intakeRowPages(text string, tables [][][]string) [][]int {
	pages := strings.Split(text, "\f")
	out := make([][]int, len(tables))
	for ti, t := range tables {
		p := 0
		for _, row := range t[1:] {
			for p < len(pages) && row[0] != "" && !strings.Contains(pages[p], row[0]) {
				p++
			}
			if p >= len(pages) {
				p = len(pages) - 1
			}
			out[ti] = append(out[ti], p+1)
		}
	}
	return out
}

// ---------- control totals ----------

type intakeSheetTotals struct {
	Sheet string            `json:"sheet"`
	Rows  int               `json:"rows"`
	Money map[string]string `json:"money_totals"`
}

type intakeTotals struct {
	Rows        int                 `json:"rows"`
	Sheets      []intakeSheetTotals `json:"sheets"`
	Status      string              `json:"status"` // not_provided | matched | mismatch
	Differences []string            `json:"differences,omitempty"`
}

var intakeMoneyWords = map[string]bool{"amount": true, "amt": true, "wage": true, "wages": true, "salary": true, "gross": true, "net": true, "basic": true,
	"da": true, "hra": true, "allowance": true, "allowances": true, "pay": true, "paid": true, "earning": true, "earnings": true, "deduction": true,
	"deductions": true, "pf": true, "epf": true, "eps": true, "esi": true, "bonus": true, "rate": true, "cost": true, "fare": true, "fine": true,
	"fines": true, "advance": true, "ctc": true, "arrears": true, "incentive": true, "encashment": true, "lwf": true, "pt": true, "tds": true,
	"contribution": true, "total": true, "inr": true, "rs": true}
var intakeNotMoney = map[string]bool{"date": true, "code": true, "no": true, "number": true, "days": true, "day": true, "hours": true, "id": true,
	"mode": true, "type": true, "name": true, "period": true, "month": true, "year": true, "basis": true, "percent": true, "percentage": true, "units": true}
var intakeWordRe = regexp.MustCompile(`[a-z]+`)

func intakeMoneyHeader(h string) bool {
	words := intakeWordRe.FindAllString(strings.ToLower(h), -1)
	money := false
	for _, w := range words {
		if intakeNotMoney[w] {
			return false
		}
		if intakeMoneyWords[w] {
			money = true
		}
	}
	return money
}

// intakeColSum sums one money column exactly: whole paise in an int64 while
// values have at most two decimals, big.Rat for anything else.
type intakeColSum struct {
	paise int64
	rat   *big.Rat
	any   bool
}

func (c *intakeColSum) add(v string) {
	v = strings.ReplaceAll(strings.TrimSpace(v), ",", "")
	if v == "" {
		return
	}
	if p, ok := intakePaise(v); ok && c.rat == nil && (p >= 0 && c.paise <= math.MaxInt64/2 || p < 0 && c.paise >= math.MinInt64/2) {
		c.paise += p
		c.any = true
		return
	}
	q, ok := new(big.Rat).SetString(v)
	if !ok {
		return
	}
	if c.rat == nil {
		c.rat = new(big.Rat).SetFrac64(c.paise, 100)
	}
	c.rat.Add(c.rat, q)
	c.any = true
}

func (c *intakeColSum) String() string {
	if c.rat != nil {
		return c.rat.FloatString(2)
	}
	return new(big.Rat).SetFrac64(c.paise, 100).FloatString(2)
}

// intakePaise parses [-]digits[.d[d]] into paise.
func intakePaise(v string) (int64, bool) {
	neg := strings.HasPrefix(v, "-")
	if neg {
		v = v[1:]
	}
	whole, frac, _ := strings.Cut(v, ".")
	if whole == "" && frac == "" || len(frac) > 2 || len(whole) > 15 {
		return 0, false
	}
	var n int64
	for _, ch := range whole + frac + strings.Repeat("0", 2-len(frac)) {
		if ch < '0' || ch > '9' {
			return 0, false
		}
		n = n*10 + int64(ch-'0')
	}
	if neg {
		n = -n
	}
	return n, true
}

// intakeSheetPass accumulates one sheet's control totals row by row.
type intakeSheetPass struct {
	st     intakeSheetTotals
	head   []string
	money  []bool
	sums   map[int]*intakeColSum
	header bool
}

func (p *intakeSheetPass) row(r []xcell) {
	if intakeBlankRow(r) {
		return
	}
	if !p.header {
		p.header = true
		for _, x := range r {
			p.head = append(p.head, strings.TrimSuffix(strings.TrimSpace(x.V), "*"))
			p.money = append(p.money, intakeMoneyHeader(x.V))
		}
		return
	}
	p.st.Rows++
	for j, x := range r {
		if j >= len(p.money) || !p.money[j] || x.V == "" {
			continue
		}
		c := p.sums[j]
		if c == nil {
			c = &intakeColSum{}
			p.sums[j] = c
		}
		c.add(x.V)
	}
}

func (p *intakeSheetPass) done() intakeSheetTotals {
	for j, c := range p.sums {
		if c.any {
			p.st.Money[p.head[j]] = c.String()
		}
	}
	return p.st
}

// intakeControlTotals reads the file once, a row at a time, for rows per
// sheet and money-column sums.
func intakeControlTotals(name string, data []byte, limits ...xlsxLimitSet) *intakeTotals {
	lim := xlsxLimitOr(limits)
	ct := &intakeTotals{Sheets: []intakeSheetTotals{}, Status: "not_provided"}
	passes := map[string]*intakeSheetPass{}
	var order []string
	pass := func(sheet string) *intakeSheetPass {
		p, ok := passes[sheet]
		if !ok {
			p = &intakeSheetPass{st: intakeSheetTotals{Sheet: sheet, Money: map[string]string{}}, sums: map[int]*intakeColSum{}}
			passes[sheet] = p
			order = append(order, sheet)
		}
		return p
	}
	if bytes.HasPrefix(data, []byte("PK\x03\x04")) {
		book, err := readXLSXWith(data, func(n string) bool { return !bulkInfoSheet(n) }, func(sheet string, _ int, row []xcell) error {
			pass(sheet).row(row)
			return nil
		}, lim)
		if err != nil {
			return nil
		}
		for _, n := range book.Order {
			if !bulkInfoSheet(n) {
				pass(n)
			}
		}
	} else if ext := strings.ToLower(filepath.Ext(name)); ext == ".csv" || ext == ".txt" {
		raw, err := csvToRaw(data, lim)
		if err != nil {
			return nil
		}
		p := pass("CSV")
		for _, r := range raw.rows {
			p.row(r)
		}
	} else {
		return nil
	}
	for _, n := range order {
		st := passes[n].done()
		ct.Rows += st.Rows
		ct.Sheets = append(ct.Sheets, st)
	}
	return ct
}

func intakeBlankRow(r []xcell) bool {
	for _, x := range r {
		if strings.TrimSpace(x.V) != "" {
			return false
		}
	}
	return true
}

// intakeCompare checks the uploader's expected rows and totals.
func intakeCompare(ct *intakeTotals, expRows, expTotals string) (string, []string) {
	expRows, expTotals = strings.TrimSpace(expRows), strings.TrimSpace(expTotals)
	if expRows == "" && expTotals == "" {
		return "not_provided", nil
	}
	var diffs, bad []string
	sheetRows := map[string]int{}
	for _, s := range ct.Sheets {
		sheetRows[strings.ToLower(s.Sheet)] = s.Rows
	}
	if expRows != "" {
		if n, err := strconv.Atoi(expRows); err == nil {
			if n != ct.Rows {
				diffs = append(diffs, fmt.Sprintf("expected %d rows, read %d", n, ct.Rows))
			}
		} else {
			for _, pair := range bulkSplit(expRows) {
				k, v, ok := strings.Cut(pair, "=")
				n, err := strconv.Atoi(strings.TrimSpace(v))
				if !ok || err != nil {
					bad = append(bad, "expected_rows "+quote(pair))
					continue
				}
				got, has := sheetRows[strings.ToLower(strings.TrimSpace(k))]
				if !has {
					diffs = append(diffs, "no sheet "+quote(strings.TrimSpace(k)))
				} else if got != n {
					diffs = append(diffs, fmt.Sprintf("sheet %s: expected %d rows, read %d", strings.TrimSpace(k), n, got))
				}
			}
		}
	}
	for _, pair := range bulkSplit(strings.ReplaceAll(expTotals, ",", ";")) {
		k, v, ok := strings.Cut(pair, "=")
		want, okN := new(big.Rat).SetString(strings.TrimSpace(v))
		if !ok || !okN {
			bad = append(bad, "expected_totals "+quote(pair))
			continue
		}
		k = strings.TrimSpace(k)
		sheet, col := "", k
		if s, c, ok := strings.Cut(k, "."); ok && sheetRows[strings.ToLower(s)] >= 0 {
			if _, isSheet := sheetRows[strings.ToLower(s)]; isSheet {
				sheet, col = s, c
			}
		}
		got, found := new(big.Rat), false
		for _, s := range ct.Sheets {
			if sheet != "" && !strings.EqualFold(s.Sheet, sheet) {
				continue
			}
			for name, sum := range s.Money {
				if strings.EqualFold(name, col) {
					q, _ := new(big.Rat).SetString(sum)
					got.Add(got, q)
					found = true
				}
			}
		}
		if !found {
			diffs = append(diffs, "no money column "+quote(k))
		} else if got.Cmp(want) != 0 {
			diffs = append(diffs, fmt.Sprintf("%s: expected %s, read %s", k, want.FloatString(2), got.FloatString(2)))
		}
	}
	if len(bad) > 0 {
		sort.Strings(bad)
		return "invalid", bad
	}
	if len(diffs) > 0 {
		return "mismatch", diffs
	}
	return "matched", nil
}
