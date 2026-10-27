// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Return outputs from a form definition: the prescribed printed form (PDF,
// or HTML where no print engine is configured), an XLSX working copy and,
// for a return filed online, the portal upload file. Each output is checked:
// the printed layout carries every field and column of the definition in
// order, the workbook reads back to the values, and the upload file parses
// back to the records written.

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"strings"
	"time"
)

type rfOutput struct {
	Name        string `json:"name"`
	ContentType string `json:"content_type"`
	Kind        string `json:"kind"` // printed | workbook | upload
	SHA256      string `json:"sha256"`
	Data        []byte `json:"-"`
}

type rfCheck struct {
	Check  string `json:"check"`
	Pass   bool   `json:"pass"`
	Detail string `json:"detail,omitempty"`
}

type rfOutputs struct {
	Files   []rfOutput `json:"files"`
	Checks  []rfCheck  `json:"checks"`
	Printed bool       `json:"printed_pdf"`
}

func (o *rfOutputs) check(name string, pass bool, detail string) {
	o.Checks = append(o.Checks, rfCheck{Check: name, Pass: pass, Detail: truncate(detail, 600)})
}

func (o *rfOutputs) add(name, ctype, kind string, data []byte) {
	o.Files = append(o.Files, rfOutput{Name: name, ContentType: ctype, Kind: kind, SHA256: sha256Hex(data), Data: data})
}

// Passed reports whether every check passed.
func (o rfOutputs) Passed() bool {
	for _, c := range o.Checks {
		if !c.Pass {
			return false
		}
	}
	return true
}

// rfPagesFor splits n rows into pages of per rows (at least one page).
func rfPagesFor(n, per int) [][2]int {
	var out [][2]int
	for i := 0; i < n || i == 0; i += per {
		out = append(out, [2]int{i, min(i+per, n)})
	}
	return out
}

// rfPrintedPages lays out the prescribed form.
func rfPrintedPages(r RDReturn, f wbForm, data *wbData, period string, values map[string]string, tables map[string][][]string) []string {
	land := r.Layout != nil && r.Layout.Orientation == "landscape"
	perField, perRow := 24, 22
	if land {
		perField, perRow = 15, 14
	}
	title := svcOrDash(f.Title)
	if r.Layout != nil && r.Layout.Title != "" {
		title = r.Layout.Title
	}
	head := fmt.Sprintf(`<h1>%s</h1><p class="sm">%s · %s, %s · %s</p>`, html.EscapeString(title), html.EscapeString(f.Form),
		html.EscapeString(data.loc.Name), html.EscapeString(data.loc.State), html.EscapeString(wbPeriodLabel(f, period)))
	if r.Layout != nil {
		for _, h := range r.Layout.HeaderLines {
			head += `<p>` + html.EscapeString(h) + `</p>`
		}
	}
	var pages []string
	for pi, pr := range rfPagesFor(len(f.Fields), perField) {
		var b strings.Builder
		if pi == 0 {
			b.WriteString(head)
		}
		b.WriteString(`<table><tr><th style="width:7%">Sl.</th><th style="width:50%">Particulars</th><th>Entry</th></tr>`)
		for i := pr[0]; i < pr[1]; i++ {
			x := f.Fields[i]
			fmt.Fprintf(&b, `<tr><td>%d</td><td data-f="%s">%s</td><td>%s</td></tr>`, i+1, html.EscapeString(x.ID), html.EscapeString(x.Label), html.EscapeString(values[x.ID]))
		}
		b.WriteString(`</table>`)
		pages = append(pages, b.String())
	}
	for _, t := range f.Tables {
		rows := wbNonBlankRows(tables[t.ID])
		for pi, pr := range rfPagesFor(len(rows), perRow) {
			var b strings.Builder
			cont := ""
			if pi > 0 {
				cont = " (continued)"
			}
			fmt.Fprintf(&b, `<h2>%s%s</h2><table><tr>`, html.EscapeString(t.Title), cont)
			for _, c := range t.Columns {
				fmt.Fprintf(&b, `<th data-c="%s">%s</th>`, html.EscapeString(t.ID+"."+c.Letter), html.EscapeString(c.Label))
			}
			b.WriteString(`</tr>`)
			for _, row := range rows[pr[0]:pr[1]] {
				b.WriteString(`<tr>`)
				for j := range t.Columns {
					v := ""
					if j < len(row) {
						v = row[j]
					}
					fmt.Fprintf(&b, `<td>%s</td>`, html.EscapeString(v))
				}
				b.WriteString(`</tr>`)
			}
			b.WriteString(`</table>`)
			pages = append(pages, b.String())
		}
	}
	decl := `<h2>Declaration</h2><p>Certified that the particulars given above are true to the best of my knowledge and belief.</p><p style="margin-top:30pt">Place: ____________ &nbsp; Date: ____________</p><p style="margin-top:24pt">Signature of the employer / authorised signatory, with name, designation and seal</p>`
	if r.Layout != nil {
		for _, l := range r.Layout.FooterLines {
			decl += `<p class="sm">` + html.EscapeString(l) + `</p>`
		}
	}
	return append(pages, decl)
}

// rfLayoutCheck confirms the printed document carries every field and table
// column of the definition, in the definition's order.
func rfLayoutCheck(doc string, f wbForm) string {
	at := 0
	for _, x := range f.Fields {
		i := strings.Index(doc[at:], `data-f="`+html.EscapeString(x.ID)+`"`)
		if i < 0 {
			return "field " + x.ID + " is missing or out of order"
		}
		at += i
	}
	for _, t := range f.Tables {
		for _, c := range t.Columns {
			i := strings.Index(doc[at:], `data-c="`+html.EscapeString(t.ID+"."+c.Letter)+`"`)
			if i < 0 {
				return "column " + t.ID + "." + c.Letter + " is missing or out of order"
			}
			at += i
		}
	}
	return ""
}

// rfWorkbookCheck reads the working copy back and finds every field value
// next to its label and every table row.
func rfWorkbookCheck(data []byte, f wbForm, values map[string]string, tables map[string][][]string) string {
	book, err := readXLSX(data)
	if err != nil {
		return "the workbook does not read back: " + err.Error()
	}
	rows := book.Sheets["Return"]
	got := map[string]string{}
	var lines []string
	for _, r := range rows {
		var cells []string
		for _, c := range r {
			cells = append(cells, c.V)
		}
		lines = append(lines, rfJoinRow(cells))
		if len(r) >= 2 {
			got[r[0].V] = r[1].V
		}
	}
	for _, x := range f.Fields {
		if got[x.Label] != values[x.ID] && strings.TrimSpace(values[x.ID]) != "" {
			return fmt.Sprintf("field %s reads back as %q, not %q", x.ID, got[x.Label], values[x.ID])
		}
	}
	for _, t := range f.Tables {
		for _, r := range wbNonBlankRows(tables[t.ID]) {
			if !rfHasLine(lines, rfJoinRow(r)) {
				return "a row of table " + t.ID + " does not read back"
			}
		}
	}
	return ""
}

// rfProduce makes and checks the outputs of one return.
func (s *Server) rfProduce(ctx context.Context, r RDReturn, f wbForm, data *wbData, period string, values map[string]string, tables map[string][][]string) (rfOutputs, error) {
	var o rfOutputs
	base := rfFileRe.ReplaceAllString(fmt.Sprintf("%s_%s_%s", strings.TrimSpace(f.Form+" "+f.ID), data.loc.Name, period), "_")
	pages := rfPrintedPages(r, f, data, period, values, tables)
	doc, _, err := rdPrintDoc(f.Title+" "+period, pages, rdPageOf(r.Layout))
	if err != nil {
		return o, err
	}
	if why := rfLayoutCheck(string(doc), f); why != "" {
		o.check("layout", false, why)
	} else {
		o.check("layout", true, fmt.Sprintf("%d fields, %d tables, %d pages", len(f.Fields), len(f.Tables), len(pages)))
	}
	pdf, ext, printed, err := rdPrint(ctx, f.Title+" "+period, pages, rdPageOf(r.Layout))
	if err != nil {
		o.check("printed", false, err.Error())
	} else {
		o.Printed = printed
		ct := "text/html; charset=utf-8"
		if printed {
			ct = "application/pdf"
		}
		o.add(base+ext, ct, "printed", pdf)
		o.check("printed", true, map[bool]string{true: "PDF", false: "HTML (no PDF engine configured)"}[printed])
	}
	ver := WorkbenchVersion{Values: values, Tables: tables}
	wb, err := wbGenericXLSX(f, data, period, ver)
	if err != nil {
		o.check("workbook", false, err.Error())
	} else {
		o.add(base+".xlsx", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", "workbook", wb)
		why := rfWorkbookCheck(wb, f, values, tables)
		o.check("workbook", why == "", why)
	}
	if r.Upload != nil {
		name, file, n, errs := rfUploadFile(*r.Upload, rfUploadData{Values: values, Tables: tables, Period: period, Form: f.Form, Location: data.loc.Name})
		o.add(name, map[string]string{"csv": "text/csv", "xml": "application/xml"}[r.Upload.Format]+"", "upload", file)
		if o.Files[len(o.Files)-1].ContentType == "" {
			o.Files[len(o.Files)-1].ContentType = "text/plain; charset=utf-8"
		}
		o.check("upload", len(errs) == 0, strings.Join(append([]string{fmt.Sprintf("%d records", n)}, errs...), "; "))
	}
	return o, nil
}

// POST /workbench/drafts/{id}/outputs: the printed form, working copy and
// upload file of the latest saved version, with their checks, as a ZIP.
func (s *Server) handleWBOutputs(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	d, f, _, e := s.wbScopedDraft(a, p["id"])
	if e != nil {
		return e
	}
	values, tables, n := d.wbCurrent()
	if n == 0 {
		return errf(http.StatusConflict, "not_saved", "save the return before producing its outputs")
	}
	_, by := s.rdUniverseFor(a.Org.ID)
	ret := by[f.ID]
	if ret.ID == "" {
		ret = by["tpl:"+f.ID]
	}
	data, err := s.wbLoadData(a.Org.ID, f, d.LocationID, d.Period)
	if err != nil {
		return repoErr(fmt.Errorf("outputs of %s: %w", d.ID, err))
	}
	select {
	case s.previewSem <- struct{}{}:
		defer func() { <-s.previewSem }()
	default:
		w.Header().Set("Retry-After", "5")
		return errf(http.StatusTooManyRequests, "renderer_busy", "the printer is busy; try again in a few seconds")
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	out, err := s.rfProduce(ctx, ret, f, data, d.Period, values, tables)
	if err != nil {
		return errf(http.StatusInternalServerError, "outputs_failed", "the outputs could not be produced: %s", truncate(err.Error(), 200))
	}
	if ae := s.chargeDownload(a, fmt.Sprintf("%s-v%d", d.ID, n)); ae != nil {
		return ae
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, x := range out.Files {
		fw, err := zw.Create(x.Name)
		if err != nil {
			return errf(http.StatusInternalServerError, "outputs_failed", "zip: %v", err)
		}
		_, _ = fw.Write(x.Data)
	}
	man, _ := json.MarshalIndent(map[string]any{"return_id": ret.ID, "form_status": rdFormStatus(ret), "form_source": ret.FormSource, "version": n,
		"files": out.Files, "checks": out.Checks, "missing_fields": ret.MissingFacts, "note": "Prepared from your data; Records does not file returns."}, "", " ")
	fw, _ := zw.Create("MANIFEST.json")
	_, _ = fw.Write(man)
	if err := zw.Close(); err != nil {
		return errf(http.StatusInternalServerError, "outputs_failed", "zip: %v", err)
	}
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-outputs-v%d.zip"`, rfFileRe.ReplaceAllString(f.Form+"_"+d.Period, "_"), n))
	w.Header().Set("X-Records-Checks", map[bool]string{true: "pass", false: "fail"}[out.Passed()])
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
	return nil
}

// rfJoinRow joins a row's cells without its trailing blanks, which a
// workbook does not store.
func rfJoinRow(cells []string) string {
	n := len(cells)
	for n > 0 && strings.TrimSpace(cells[n-1]) == "" {
		n--
	}
	return strings.Join(cells[:n], "\x1f")
}

func rfHasLine(lines []string, want string) bool {
	for _, l := range lines {
		if l == want {
			return true
		}
	}
	return false
}
