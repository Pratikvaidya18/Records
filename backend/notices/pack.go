package notices

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Generator produces notices packs. Engine is nil when the PDF engine is
// unavailable (Why says why); DOCX files are still produced then.
type Generator struct {
	Pack   *Pack
	Engine *Engine
	Why    *Unavailable
	// TempDir is where conversions run ("" = os.TempDir()).
	TempDir string
}

// File is one generated file.
type File struct {
	Path   string `json:"path"` // inside the location folder of the ZIP
	Kind   string `json:"kind"` // docx | pdf | poster_pdf | report | manifest | readme
	ItemID string `json:"item_id,omitempty"`
	Lang   string `json:"lang,omitempty"`
	N      int    `json:"n,omitempty"` // display order
	Paper  string `json:"paper,omitempty"`
	Pages  int    `json:"pages,omitempty"`
	SHA256 string `json:"sha256"`
	Size   int    `json:"size"`
	Data   []byte `json:"-"`
}

// ReportRow is one GENERATION_REPORT.csv row.
type ReportRow struct {
	N           int    `json:"n"`
	ItemID      string `json:"item_id"`
	Title       string `json:"title"`
	Lang        string `json:"lang"`
	TextStatus  string `json:"text_status"`
	Reason      string `json:"reason"`
	Files       string `json:"files"`
	BlankFields string `json:"blank_fields"`
	Status      string `json:"status"` // generated | docx_only | skipped | gap
	Note        string `json:"note"`
}

// LocationPack is the output for one location.
type LocationPack struct {
	LocationID   string         `json:"location_id"`
	LocationName string         `json:"location_name"`
	Address      string         `json:"address"`
	State        string         `json:"state"`
	Folder       string         `json:"folder"`
	Applicable   Applicability  `json:"applicability"`
	Files        []File         `json:"files"`
	Report       []ReportRow    `json:"report"`
	PDF          bool           `json:"pdf"`
	PDFNote      string         `json:"pdf_note,omitempty"`
	Fonts        map[string]any `json:"fonts,omitempty"`
}

func fileName(n int, it *Item, t *Template, paper, suffix string) string {
	return fmt.Sprintf("%02d_%s_%s_%s_%s%s", n, it.ID, t.Slug, strings.ToUpper(t.Lang), paper, suffix)
}

// MergeValues builds the printable merge values of a resolved location.
func MergeValues(e Effective) Values {
	v := Values{Fields: map[string]string{}, Lists: e.Lists}
	for k, x := range e.Fields {
		val := x.Value
		if spec, ok := fieldSpec(k); ok && spec.Kind == "date" {
			val = PrintDate(val)
		}
		if spec, ok := fieldSpec(k); ok && spec.Key == "holidays_source" {
			if val == HolidaySourceCalendar {
				val = holidaySourceLabel(e)
			} else {
				val = "Own list"
			}
		}
		v.Fields[k] = val
	}
	var parts []string
	for _, k := range []string{"establishment_name", "establishment_address"} {
		if s := e.get(k); s != "" {
			parts = append(parts, s)
		}
	}
	v.Fields["establishment_name_address"] = strings.Join(parts, ", ")
	var hol []string
	for _, h := range e.Lists["holidays"] {
		hol = append(hol, PrintDate(h["date"])+" – "+h["holiday"])
	}
	v.Fields["holiday_list"] = strings.Join(hol, "; ")
	// every scalar field the templates know resolves, blank when unknown
	for _, f := range Fields {
		if _, ok := v.Fields[f.Key]; !ok {
			v.Fields[f.Key] = ""
		}
	}
	return v
}

// holidaySourceLabel prints the calendar choice with the year it resolved
// to and where the calendar came from: the pack's per-year file (Karma's
// calendar, owner_supplied_unverified) or the organisation's configured
// entries.
func holidaySourceLabel(e Effective) string {
	y := e.get("calendar_year")
	src := e.ListSources["holidays"]
	switch {
	case strings.Contains(src, "owner_supplied_unverified"):
		return "Karma calendar " + y + " (state) — owner_supplied_unverified"
	case strings.HasPrefix(src, "calendar: "):
		return strings.TrimSpace("Holiday calendar " + y + " (configured in Records)")
	}
	return strings.TrimSpace("Holiday calendar " + y + " (not configured)")
}

// FieldSource says where a MERGEFIELD's value comes from (for the field
// mapping table and its coverage test). ok is false for an unknown name.
func FieldSource(name string) (string, bool) {
	switch name {
	case "establishment_name_address":
		return "computed: establishment_name, establishment_address", true
	case "holiday_list":
		return "computed: holidays list (date – holiday; …)", true
	case "state":
		return "location.state", true
	}
	if src, n, col, ok := listField(name); ok {
		if src == "est" {
			if _, ok := fieldSpec(col); ok {
				return fmt.Sprintf("notice data field %s (establishment row, row %d)", col, n), true
			}
			return "", false
		}
		l, _ := listSpec(src)
		for _, c := range l.Columns {
			if c.Key == col {
				s := fmt.Sprintf("notice data list %s, row %d, column %s", src, n, col)
				switch src {
				case "holidays":
					s += " (or the holiday calendar for the year when chosen)"
				case "workers":
					s += " (or active employees from the latest dataset)"
				}
				return s, true
			}
		}
		return "", false
	}
	if f, ok := fieldSpec(name); ok {
		if f.Default != "" {
			return "notice data field " + name + "; default: " + f.Default, true
		}
		return "notice data field " + name, true
	}
	return "", false
}

// Generate produces the notices of one location. now dates the files.
func (g *Generator) Generate(ctx context.Context, src Source, opts Options, now time.Time) (*LocationPack, error) {
	if !src.CalendarResolved && src.CalendarYear == 0 && CalendarYearOf(src.Data.Fields) == 0 {
		src.CalendarYear = now.Year() // the notices are dated now: their holiday list is this year's
	}
	eff := g.Pack.ResolveSource(src)
	app := g.Pack.Decide(eff, opts)
	vals := MergeValues(eff)
	lp := &LocationPack{LocationID: src.Location.ID, LocationName: src.Location.Name, Address: eff.get("establishment_address"),
		State: src.Location.State, Applicable: app, PDF: g.Engine != nil}
	footer := "Location: " + src.Location.Name
	if a := eff.get("establishment_address"); a != "" {
		footer += " · " + strings.ReplaceAll(a, "\n", ", ")
	}
	// The tool line follows the register footer setting: off by default, so a
	// displayed notice carries the location and address only (team gap 8).
	if FooterNote {
		footer += " · generated by Records " + now.Format("02-01-2006")
	}
	if g.Engine == nil && g.Why != nil {
		lp.PDFNote = g.Why.Error()
	}
	tmp, err := os.MkdirTemp(g.TempDir, "records-notices-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)

	type job struct {
		row     int
		n       int
		it      *Item
		t       *Template
		docx    string // base name without extension
		poster  string
		lang    string
		blank   []string
		docData []byte
		tpl     []byte
		footer  string
	}
	var jobs []*job
	n := 0
	for _, ap := range app.Items {
		it := g.Pack.Items[ap.ItemID]
		for _, lc := range ap.Languages {
			row := ReportRow{ItemID: it.ID, Title: it.Title, Lang: lc.Lang, TextStatus: lc.TextStatus, Reason: ap.Reason + " · " + lc.Why}
			if !lc.Include {
				row.Status, row.Note = "skipped", lc.Skipped
				lp.Report = append(lp.Report, row)
				continue
			}
			if g.Engine != nil {
				if miss := g.Engine.FontMissing(lc.Lang); miss != "" {
					row.Status = "skipped"
					row.Note = fmt.Sprintf("font %s is not installed (fonts-noto-core); %s is not rendered so that no missing-glyph boxes are printed", miss, LangName(lc.Lang))
					lp.Report = append(lp.Report, row)
					continue
				}
			}
			t, tb, err := g.Pack.Template(it.ID, lc.Lang)
			if err != nil {
				return nil, err
			}
			n++
			row.N = n
			footer := footer
			if line := wageRatesEnteredLine(it, eff, src); line != "" {
				footer += " · " + line
			}
			if line := holidayGapLine(t, eff); line != "" {
				footer += " · " + line
			}
			out, rep, err := Fill(tb, vals, footer)
			if err != nil {
				return nil, fmt.Errorf("%s %s: %w", it.ID, lc.Lang, err)
			}
			row.BlankFields = compactBlank(rep.Blank)
			j := &job{row: len(lp.Report), n: n, it: it, t: t, lang: lc.Lang, blank: rep.Blank, docData: out, tpl: tb, footer: footer}
			j.docx = fileName(n, it, t, "A4", "")
			if err := os.WriteFile(filepath.Join(tmp, j.docx+".docx"), out, 0o600); err != nil {
				return nil, err
			}
			lp.Files = append(lp.Files, mkFile(j.docx+".docx", "docx", it.ID, lc.Lang, n, "A4", out))
			if it.Poster && g.Engine != nil {
				pb, err := FillPoster(tb, vals, footer)
				if err != nil {
					return nil, fmt.Errorf("%s %s poster: %w", it.ID, lc.Lang, err)
				}
				j.poster = fileName(n, it, t, "A3", "_poster")
				if err := os.WriteFile(filepath.Join(tmp, j.poster+".docx"), pb, 0o600); err != nil {
					return nil, err
				}
			}
			lp.Report = append(lp.Report, row)
			jobs = append(jobs, j)
		}
	}
	if g.Engine != nil && len(jobs) > 0 {
		var inputs []string
		for _, j := range jobs {
			inputs = append(inputs, filepath.Join(tmp, j.docx+".docx"))
			if j.poster != "" {
				inputs = append(inputs, filepath.Join(tmp, j.poster+".docx"))
			}
		}
		pdfs, err := g.Engine.Convert(ctx, tmp, inputs)
		if err != nil {
			return nil, err
		}
		// a poster that ran onto a second page is re-set slightly smaller
		var refit []string
		for _, j := range jobs {
			if pdf, ok := pdfs[j.poster]; ok && j.poster != "" {
				if chk, err := g.Engine.Check(ctx, tmp, pdf, "A3", j.lang, 12); err == nil && chk.Pages > 1 {
					pb, err := fillPosterAt(j.tpl, vals, j.footer, PosterFitScale)
					if err != nil {
						return nil, err
					}
					if err := os.WriteFile(filepath.Join(tmp, j.poster+"_fit.docx"), pb, 0o600); err != nil {
						return nil, err
					}
					refit = append(refit, filepath.Join(tmp, j.poster+"_fit.docx"))
				}
			}
		}
		if len(refit) > 0 {
			fit, err := g.Engine.Convert(ctx, tmp, refit)
			if err != nil {
				return nil, err
			}
			for _, j := range jobs {
				if pdf, ok := fit[j.poster+"_fit"]; ok {
					if chk, err := g.Engine.Check(ctx, tmp, pdf, "A3", j.lang, 12); err == nil && chk.Pages == 1 {
						pdfs[j.poster] = pdf
					}
				}
			}
		}
		for _, j := range jobs {
			row := &lp.Report[j.row]
			files := []string{j.docx + ".docx"}
			status, notes := "generated", []string{}
			for _, v := range []struct{ base, paper, kind string }{{j.docx, "A4", "pdf"}, {j.poster, "A3", "poster_pdf"}} {
				if v.base == "" {
					continue
				}
				pdf, ok := pdfs[v.base]
				if !ok {
					status = "docx_only"
					notes = append(notes, v.paper+" PDF: LibreOffice produced no PDF")
					continue
				}
				chk, err := g.Engine.Check(ctx, tmp, pdf, v.paper, j.lang, 12)
				if err != nil {
					status = "docx_only"
					notes = append(notes, v.paper+" PDF failed its check and is not included: "+err.Error())
					continue
				}
				f := mkFile(v.base+".pdf", v.kind, j.it.ID, j.lang, j.n, v.paper, pdf)
				f.Pages = chk.Pages
				lp.Files = append(lp.Files, f)
				files = append(files, v.base+".pdf")
				notes = append(notes, fmt.Sprintf("%s PDF %d page(s); fonts %s", v.paper, chk.Pages, strings.Join(chk.Fonts, ", ")))
			}
			row.Files, row.Status, row.Note = strings.Join(files, " "), status, strings.Join(notes, "; ")
		}
	} else {
		for _, j := range jobs {
			row := &lp.Report[j.row]
			row.Files, row.Status = j.docx+".docx", "docx_only"
			if lp.PDFNote != "" {
				row.Note = lp.PDFNote
			}
		}
	}
	for _, gap := range app.Gaps {
		lp.Report = append(lp.Report, ReportRow{ItemID: "GAP", Reason: gap, Status: "gap"})
	}
	if s := eff.ListSources["holidays"]; strings.HasPrefix(s, "calendar") {
		lp.Report = append(lp.Report, ReportRow{ItemID: "NOTE", Reason: "Holiday list taken from " + strings.TrimPrefix(s, "calendar: "), Status: "note"})
	}
	if s := eff.ListSources["wage_rates"]; strings.HasPrefix(s, "rates: ") {
		lp.Report = append(lp.Report, ReportRow{ItemID: "NOTE", Reason: "Wage rates taken from " + strings.TrimPrefix(s, "rates: "), Status: "note"})
	}
	if s := eff.ListSources["workers"]; strings.HasPrefix(s, "dataset") {
		lp.Report = append(lp.Report, ReportRow{ItemID: "NOTE", Reason: "Workers listed from " + s, Status: "note"})
	}
	if g.Engine != nil {
		lp.Fonts = map[string]any{"font_dirs": g.Engine.FontDirs}
	}
	sort.SliceStable(lp.Files, func(i, k int) bool {
		if lp.Files[i].N != lp.Files[k].N {
			return lp.Files[i].N < lp.Files[k].N
		}
		return lp.Files[i].Path < lp.Files[k].Path
	})
	rep := reportCSV(lp, src, eff)
	lp.Files = append(lp.Files, mkFile("GENERATION_REPORT.csv", "report", "", "", 0, "", rep))
	return lp, nil
}

// holidayGapLine is the advisory printed in the footer of a notice whose
// holiday table is blank because no holiday list exists for the year (for
// example "Holiday list: holiday calendar for 2027 not configured"), so the
// printed notice says why its table is empty and is not displayed as is.
func holidayGapLine(t *Template, e Effective) string {
	why, ok := strings.CutPrefix(e.ListSources["holidays"], "gap: ")
	if !ok || t == nil {
		return ""
	}
	for _, f := range t.Fields {
		if src, _, _, ok := listField(f); (ok && src == "holidays") || f == "holiday_list" {
			return "Holiday list: " + why
		}
	}
	return ""
}

func mkFile(path, kind, item, lang string, n int, paper string, data []byte) File {
	return File{Path: path, Kind: kind, ItemID: item, Lang: lang, N: n, Paper: paper, SHA256: sha256Hex(data), Size: len(data), Data: data}
}

func csvCell(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

func reportCSV(lp *LocationPack, src Source, e Effective) []byte {
	var b bytes.Buffer
	b.WriteString("\ufeff")
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"n", "location", "state", "sphere", "item_id", "title", "lang", "text_status", "reason", "files", "blank_fields", "status", "note"})
	for _, r := range lp.Report {
		n := ""
		if r.N > 0 {
			n = strconv.Itoa(r.N)
		}
		row := []string{n, src.Location.Name, src.Location.State, e.get("sphere"), r.ItemID, r.Title, r.Lang, r.TextStatus, r.Reason, r.Files, r.BlankFields, r.Status, r.Note}
		for i := range row {
			row[i] = csvCell(row[i])
		}
		_ = w.Write(row)
	}
	w.Flush()
	return b.Bytes()
}

// ManifestEntry is one file of the ZIP manifest.
type ManifestEntry struct {
	Path         string `json:"path"`
	SHA256       string `json:"sha256"`
	Size         int    `json:"size"`
	Kind         string `json:"kind"`
	ItemID       string `json:"item_id,omitempty"`
	Lang         string `json:"lang,omitempty"`
	Pages        int    `json:"pages,omitempty"`
	LocationID   string `json:"location_id"`
	LocationName string `json:"location_name"`
	Address      string `json:"address"`
}

// Zip assembles the "Notices pack" ZIP: one folder per location with its
// files numbered in display order and GENERATION_REPORT.csv, MANIFEST.json
// (sha256 of every file) and README.txt at the top.
func Zip(packs []*LocationPack, readme string, meta map[string]any, now time.Time) ([]byte, []ManifestEntry, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	var man []ManifestEntry
	add := func(name string, data []byte) error {
		w, err := zw.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate, Modified: now})
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}
	for _, lp := range packs {
		for _, f := range lp.Files {
			p := lp.Folder + "/" + f.Path
			if err := add(p, f.Data); err != nil {
				return nil, nil, err
			}
			man = append(man, ManifestEntry{Path: p, SHA256: f.SHA256, Size: f.Size, Kind: f.Kind, ItemID: f.ItemID, Lang: f.Lang, Pages: f.Pages,
				LocationID: lp.LocationID, LocationName: lp.LocationName, Address: lp.Address})
		}
	}
	mb, err := json.MarshalIndent(map[string]any{"meta": meta, "files": man}, "", " ")
	if err != nil {
		return nil, nil, err
	}
	if err := add("MANIFEST.json", mb); err != nil {
		return nil, nil, err
	}
	if err := add("README.txt", []byte(readme)); err != nil {
		return nil, nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, nil, err
	}
	return buf.Bytes(), man, nil
}

// compactBlank lists blank scalar fields by name and blank table cells as
// list.column (rows).
func compactBlank(names []string) string {
	var out []string
	cells := map[string][]string{}
	var order []string
	for _, n := range names {
		if src, row, col, ok := listField(n); ok {
			k := src + "." + col
			if _, seen := cells[k]; !seen {
				order = append(order, k)
			}
			cells[k] = append(cells[k], strconv.Itoa(row))
			continue
		}
		out = append(out, n)
	}
	sort.Strings(order)
	for _, k := range order {
		rows := cells[k]
		sort.Slice(rows, func(i, j int) bool { a, _ := strconv.Atoi(rows[i]); b, _ := strconv.Atoi(rows[j]); return a < b })
		out = append(out, k+" (row "+strings.Join(rows, ",")+")")
	}
	return strings.Join(out, " ")
}

// FooterNote adds "generated by Records <date>" to the notice footer. Off by
// default, like the register footer (RECORDS_REGISTER_FOOTER_NOTE=on).
var FooterNote = os.Getenv("RECORDS_REGISTER_FOOTER_NOTE") == "on"

// wageRatesEnteredLine is the source line printed in the footer of a notice
// that has a wage-rate table when the rows come from what the location's
// people entered or uploaded (they win over the minimum-wage tables), so the
// reader can tell. Empty otherwise.
func wageRatesEnteredLine(it *Item, eff Effective, src Source) string {
	if eff.ListSources["wage_rates"] != "notice_data" {
		return ""
	}
	uses := false
	for _, t := range it.TableData {
		if t == "wage_rates" {
			uses = true
		}
	}
	if !uses {
		return ""
	}
	line := "Wage rates: as entered for this location"
	if d, err := time.Parse("2006-01-02", src.WageRatesEnteredOn); err == nil {
		line += " on " + d.Format("02-01-2006")
	}
	return line
}
