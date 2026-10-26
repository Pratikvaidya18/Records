// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Declarative portal upload files. A return's definition names the format
// (CSV, delimited text, fixed width or XML), the records (one per table row,
// or one from the fields) and each column's source and format; one writer
// serves every return. A value that does not fit (too long for its width,
// holding the delimiter, not a whole number where one is required) is
// refused with a named error: nothing is cut, rounded or padded with zeros
// it did not have. Every file is parsed back and compared with what was meant.

import (
	"bytes"
	"encoding/csv"
	"encoding/xml"
	"fmt"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

type RFUploadCol struct {
	Name     string `json:"name"`
	From     string `json:"from"`
	Width    int    `json:"width,omitempty"`
	Align    string `json:"align,omitempty"`
	Pad      string `json:"pad,omitempty"`
	Format   string `json:"format,omitempty"`
	Required bool   `json:"required,omitempty"`
}

type RFUpload struct {
	Format     string        `json:"format"`
	FileName   string        `json:"file_name"`
	Delimiter  string        `json:"delimiter,omitempty"`
	Header     bool          `json:"header,omitempty"`
	CRLF       bool          `json:"crlf,omitempty"`
	Rows       string        `json:"rows"`
	HeadRecord []RFUploadCol `json:"head_record,omitempty"`
	Columns    []RFUploadCol `json:"columns"`
	XMLRoot    string        `json:"xml_root,omitempty"`
	XMLRow     string        `json:"xml_row,omitempty"`
}

// rfUploadData is what a file is written from.
type rfUploadData struct {
	Values   map[string]string
	Tables   map[string][][]string
	Period   string // YYYY-MM
	Form     string
	Location string
}

var (
	rfXMLNameRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]{0,63}$`)
	rfFileRe    = regexp.MustCompile(`[^A-Za-z0-9._-]+`)
)

// rfValidateUpload checks a definition's upload block.
func rfValidateUpload(u RFUpload, sp RFSpec) []string {
	var errs []string
	add := func(f string, a ...any) { errs = append(errs, fmt.Sprintf(f, a...)) }
	switch u.Format {
	case "csv", "txt", "fixed", "xml":
	default:
		add("upload.format must be csv, txt, fixed or xml")
	}
	if u.Format == "txt" && u.Delimiter == "" {
		add("upload.delimiter is required for txt")
	}
	if u.Format == "xml" && (!rfXMLNameRe.MatchString(u.XMLRoot) || !rfXMLNameRe.MatchString(u.XMLRow)) {
		add("upload.xml_root and xml_row must be XML names")
	}
	tables := map[string]int{}
	for _, t := range sp.Tables {
		tables[t.ID] = len(t.Columns)
	}
	fields := map[string]bool{}
	for _, f := range sp.Fields {
		fields[f.ID] = true
	}
	ncols := -1
	if u.Rows != "fields" {
		n, ok := tables[strings.TrimPrefix(u.Rows, "table:")]
		if !strings.HasPrefix(u.Rows, "table:") || !ok {
			add("upload.rows must be fields or table:<id> of the spec")
		}
		ncols = n
	}
	if len(u.Columns) == 0 || len(u.Columns) > 200 {
		add("upload.columns: 1 to 200 columns")
	}
	check := func(where string, c RFUploadCol, head bool) {
		kind, arg, _ := strings.Cut(c.From, ":")
		switch kind {
		case "field":
			if !fields[arg] {
				add("%s: field %q is not in the spec", where, arg)
			}
		case "col", "sum":
			n, err := strconv.Atoi(arg)
			if err != nil || n < 1 || n > ncols || (head && kind == "col") {
				add("%s: column %q is not in the record's table", where, arg)
			}
		case "const", "period", "serial", "count":
		default:
			add("%s: unknown source %q", where, c.From)
		}
		if u.Format == "fixed" && (c.Width < 1 || c.Width > 500) {
			add("%s: fixed width needs a width of 1 to 500", where)
		}
		if u.Format == "xml" && !rfXMLNameRe.MatchString(c.Name) {
			add("%s: %q is not an XML name", where, c.Name)
		}
		if c.Format != "" && c.Format != "int" && c.Format != "money" && !strings.HasPrefix(c.Format, "date:") {
			add("%s: format is int, money or date:<pattern>", where)
		}
	}
	for i, c := range u.Columns {
		check(fmt.Sprintf("upload.columns.%d", i), c, false)
	}
	for i, c := range u.HeadRecord {
		check(fmt.Sprintf("upload.head_record.%d", i), c, true)
	}
	return errs
}

// rfFormat applies a column format to a value; ok is false with a reason.
func rfFormat(v, format string) (string, string) {
	v = strings.TrimSpace(v)
	if v == "" {
		return "", ""
	}
	switch {
	case format == "":
		return v, ""
	case format == "int":
		r, ok := new(big.Rat).SetString(v)
		if !ok || !r.IsInt() {
			return "", "is not a whole number: " + v
		}
		return r.Num().String(), ""
	case format == "money":
		r, ok := new(big.Rat).SetString(v)
		if !ok {
			return "", "is not an amount: " + v
		}
		if new(big.Rat).Mul(r, big.NewRat(100, 1)).IsInt() {
			return r.FloatString(2), ""
		}
		return "", "has more than 2 decimals: " + v
	case strings.HasPrefix(format, "date:"):
		return rfDate(v, strings.TrimPrefix(format, "date:"))
	}
	return "", "unknown format " + format
}

var rfDateIn = []*regexp.Regexp{regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})$`), regexp.MustCompile(`^(\d{2})[-/.](\d{2})[-/.](\d{4})$`)}

func rfDate(v, pattern string) (string, string) {
	var y, m, d string
	if g := rfDateIn[0].FindStringSubmatch(v); g != nil {
		y, m, d = g[1], g[2], g[3]
	} else if g := rfDateIn[1].FindStringSubmatch(v); g != nil {
		d, m, y = g[1], g[2], g[3]
	} else {
		return "", "is not a date: " + v
	}
	return strings.NewReplacer("DD", d, "MM", m, "YYYY", y).Replace(pattern), ""
}

func rfPeriod(period, pattern string) string {
	y, m, _ := strings.Cut(period, "-")
	return strings.NewReplacer("MM", m, "YYYY", y).Replace(pattern)
}

// rfRecordValues resolves the columns of one record.
func rfRecordValues(cols []RFUploadCol, d rfUploadData, row []string, rows [][]string, serial int) ([]string, []string) {
	out := make([]string, len(cols))
	var errs []string
	for i, c := range cols {
		kind, arg, _ := strings.Cut(c.From, ":")
		var v string
		switch kind {
		case "field":
			v = d.Values[arg]
		case "col":
			if n, _ := strconv.Atoi(arg); n >= 1 && n <= len(row) {
				v = row[n-1]
			}
		case "const":
			v = arg
		case "period":
			v = rfPeriod(d.Period, arg)
		case "serial":
			v = strconv.Itoa(serial)
		case "count":
			v = strconv.Itoa(len(rows))
		case "sum":
			n, _ := strconv.Atoi(arg)
			total := new(big.Rat)
			for _, r := range rows {
				if n <= len(r) && strings.TrimSpace(r[n-1]) != "" {
					x, ok := new(big.Rat).SetString(strings.TrimSpace(r[n-1]))
					if !ok {
						errs = append(errs, fmt.Sprintf("%s: total withheld, %q is not a number", c.Name, r[n-1]))
						break
					}
					total.Add(total, x)
				}
			}
			v = wbRatStr(total, 2)
		}
		f, why := rfFormat(v, c.Format)
		if why != "" {
			errs = append(errs, fmt.Sprintf("%s %s", c.Name, why))
		}
		if f == "" && c.Required {
			errs = append(errs, c.Name+" is required and blank")
		}
		out[i] = f
	}
	return out, errs
}

// rfUploadRecords are the records of the file, before encoding.
func rfUploadRecords(u RFUpload, d rfUploadData) ([][]string, []string) {
	var recs [][]string
	var errs []string
	rows := [][]string{}
	if u.Rows != "fields" {
		rows = wbNonBlankRows(d.Tables[strings.TrimPrefix(u.Rows, "table:")])
	}
	if len(u.HeadRecord) > 0 {
		r, e := rfRecordValues(u.HeadRecord, d, nil, rows, 0)
		recs, errs = append(recs, r), append(errs, e...)
	}
	if u.Rows == "fields" {
		r, e := rfRecordValues(u.Columns, d, nil, rows, 1)
		return append(recs, r), append(errs, e...)
	}
	for i, row := range rows {
		r, e := rfRecordValues(u.Columns, d, row, rows, i+1)
		recs = append(recs, r)
		for _, x := range e {
			errs = append(errs, fmt.Sprintf("row %d: %s", i+1, x))
		}
	}
	return recs, errs
}

func rfPadTo(v string, c RFUploadCol) (string, string) {
	n := utf8.RuneCountInString(v)
	if n > c.Width {
		return "", fmt.Sprintf("%s: %q is longer than its width %d", c.Name, v, c.Width)
	}
	pad := c.Pad
	if pad == "" {
		pad = " "
	}
	fill := strings.Repeat(pad, c.Width-n)
	if c.Align == "right" {
		return fill + v, ""
	}
	return v + fill, ""
}

// rfWriteUpload encodes the file. hasHead says the first record uses the
// head_record columns.
func rfWriteUpload(u RFUpload, recs [][]string) ([]byte, []string) {
	nl := "\n"
	if u.CRLF {
		nl = "\r\n"
	}
	var errs []string
	var b bytes.Buffer
	hasHead := len(u.HeadRecord) > 0
	colsOf := func(i int) []RFUploadCol {
		if hasHead && i == 0 {
			return u.HeadRecord
		}
		return u.Columns
	}
	switch u.Format {
	case "csv":
		w := csv.NewWriter(&b)
		if u.Delimiter != "" {
			w.Comma, _ = utf8.DecodeRuneInString(u.Delimiter)
		}
		w.UseCRLF = u.CRLF
		if u.Header {
			_ = w.Write(rfNames(u.Columns))
		}
		for _, r := range recs {
			_ = w.Write(r)
		}
		w.Flush()
	case "txt":
		if u.Header {
			b.WriteString(strings.Join(rfNames(u.Columns), u.Delimiter) + nl)
		}
		for i, r := range recs {
			for j, v := range r {
				if strings.Contains(v, u.Delimiter) || strings.ContainsAny(v, "\r\n") {
					errs = append(errs, fmt.Sprintf("record %d %s: %q holds the delimiter or a line break", i+1, colsOf(i)[j].Name, v))
				}
			}
			b.WriteString(strings.Join(r, u.Delimiter) + nl)
		}
	case "fixed":
		for i, r := range recs {
			cols := colsOf(i)
			for j, v := range r {
				p, why := rfPadTo(v, cols[j])
				if why != "" {
					errs = append(errs, fmt.Sprintf("record %d %s", i+1, why))
				}
				b.WriteString(p)
			}
			b.WriteString(nl)
		}
	case "xml":
		b.WriteString(xml.Header + "<" + u.XMLRoot + ">" + nl)
		for i, r := range recs {
			cols := colsOf(i)
			el := u.XMLRow
			if hasHead && i == 0 {
				el = "Header"
			}
			b.WriteString("  <" + el + ">")
			for j, v := range r {
				var e bytes.Buffer
				_ = xml.EscapeText(&e, []byte(v))
				b.WriteString("<" + cols[j].Name + ">" + e.String() + "</" + cols[j].Name + ">")
			}
			b.WriteString("</" + el + ">" + nl)
		}
		b.WriteString("</" + u.XMLRoot + ">" + nl)
	}
	return b.Bytes(), errs
}

func rfNames(cols []RFUploadCol) []string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = c.Name
	}
	return out
}

// rfParseUpload reads a written file back into records.
func rfParseUpload(u RFUpload, data []byte) ([][]string, error) {
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	hasHead := len(u.HeadRecord) > 0
	switch u.Format {
	case "csv":
		r := csv.NewReader(bytes.NewReader(data))
		if u.Delimiter != "" {
			r.Comma, _ = utf8.DecodeRuneInString(u.Delimiter)
		}
		r.FieldsPerRecord = -1
		recs, err := r.ReadAll()
		if err != nil {
			return nil, fmt.Errorf("parse csv: %w", err)
		}
		if u.Header && len(recs) > 0 {
			recs = recs[1:]
		}
		return recs, nil
	case "txt":
		lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
		if u.Header && len(lines) > 0 {
			lines = lines[1:]
		}
		var recs [][]string
		for _, l := range lines {
			recs = append(recs, strings.Split(l, u.Delimiter))
		}
		return recs, nil
	case "fixed":
		var recs [][]string
		for i, l := range strings.Split(strings.TrimSuffix(text, "\n"), "\n") {
			cols := u.Columns
			if hasHead && i == 0 {
				cols = u.HeadRecord
			}
			rs := []rune(l)
			var rec []string
			at := 0
			for _, c := range cols {
				if at+c.Width > len(rs) {
					return nil, fmt.Errorf("parse fixed: record %d is shorter than its layout", i+1)
				}
				pad := c.Pad
				if pad == "" {
					pad = " "
				}
				v := string(rs[at : at+c.Width])
				if c.Align == "right" {
					v = strings.TrimLeft(v, pad)
				} else {
					v = strings.TrimRight(v, pad)
				}
				rec = append(rec, v)
				at += c.Width
			}
			recs = append(recs, rec)
		}
		return recs, nil
	case "xml":
		dec := xml.NewDecoder(bytes.NewReader(data))
		var recs [][]string
		var cur []string
		var text strings.Builder
		depth := 0
		for {
			tok, err := dec.Token()
			if err != nil {
				break
			}
			switch t := tok.(type) {
			case xml.StartElement:
				depth++
				switch depth {
				case 2:
					cur = []string{}
				case 3:
					text.Reset()
				}
			case xml.CharData:
				if depth == 3 {
					text.Write(t)
				}
			case xml.EndElement:
				switch depth {
				case 3:
					cur = append(cur, text.String())
				case 2:
					recs = append(recs, cur)
				}
				depth--
			}
		}
		if depth != 0 {
			return nil, fmt.Errorf("parse xml: unbalanced document")
		}
		return recs, nil
	}
	return nil, fmt.Errorf("unknown upload format %q", u.Format)
}

// rfUploadFile writes the upload file and checks it parses back to the
// records meant.
func rfUploadFile(u RFUpload, d rfUploadData) (name string, data []byte, recs int, errs []string) {
	records, errs := rfUploadRecords(u, d)
	data, werrs := rfWriteUpload(u, records)
	errs = append(errs, werrs...)
	back, err := rfParseUpload(u, data)
	switch {
	case err != nil:
		errs = append(errs, err.Error())
	case len(back) != len(records):
		errs = append(errs, fmt.Sprintf("parse-back: %d records read, %d written", len(back), len(records)))
	default:
		for i := range records {
			if strings.Join(back[i], "\x1f") != strings.Join(records[i], "\x1f") {
				errs = append(errs, fmt.Sprintf("parse-back: record %d differs", i+1))
				break
			}
		}
	}
	name = strings.NewReplacer("{form}", d.Form, "{period}", d.Period, "{location}", d.Location).Replace(u.FileName)
	name = strings.Trim(rfFileRe.ReplaceAllString(name, "_"), "_")
	if name == "" {
		name = "upload." + u.Format
	}
	return name, data, len(records), errs
}
