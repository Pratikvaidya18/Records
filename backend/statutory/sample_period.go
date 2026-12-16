package statutory

import (
	"archive/zip"
	"bytes"
	"io"
	"regexp"
	"strings"
	"time"

	"interim-registers/workforce"
)

// Sample wage periods left in owner formats (staging smoke test, 16 Dec 2026).
//
// Owner workbooks and documents were filled for one sample month, and that
// month stayed in the printed text: the Delhi S&E Form H day columns are
// grouped under "For the Wage Period Ending June 2024", the BOCW Form XIV/XV
// header reads "for the month of May,2025", the Karnataka Form IV overtime
// header "Month June Year 2025", and several XLSX templates keep "Month
// November, 2024", "Period -November 2024" or the nil note "No Deduction done
// in November- 2024". Whatever wage period a run is generated for, those
// texts printed the sample month.
//
// The fix replaces only the sample date part with the run's wage period (its
// end month and year, the same text as calc.period, "September 2026"). The
// surrounding wording is kept as in the source. Only text that names a wage
// period is touched: a phrase such as "wage period", "month" or "period"
// before the date, a nil-deduction note, or a header field whose whole label
// is the sample month. Sample data values (for example the Assam leave
// register's "January-2023" rows or a sample joining date) and Gazette or
// notification dates ("dated 5 Nov 2026") are left alone.

const sampleMonthNames = "(?:January|February|March|April|May|June|July|August|September|October|November|December|Jan|Feb|Mar|Apr|Jun|Jul|Aug|Sept|Sep|Oct|Nov|Dec)"

var (
	// samplePeriodRe: a month name and a year, e.g. "June 2024", "May,2025",
	// "November- 2024", "May, 2025".
	samplePeriodRe = regexp.MustCompile("(?i)\\b" + sampleMonthNames + "\\.?(?:[ \\x{00a0}\\t]*[,-])?[ \\x{00a0}\\t]*-?[ \\x{00a0}\\t]*(?:19|20)\\d{2}\\b")
	// bareSampleRe: a header label that is only a full month name and year ("November 2024").
	bareSampleRe = regexp.MustCompile(`(?i)^(?:January|February|March|April|May|June|July|August|September|October|November|December)[ \x{00a0}]+(?:19|20)\d{2}$`)
	// sampleMonthYearRe: "Month June Year 2025".
	sampleMonthYearRe = regexp.MustCompile("(?i)\\b(month[ \\x{00a0}]+)(" + sampleMonthNames + ")([ \\x{00a0}]+year[ \\x{00a0}]+)((?:19|20)\\d{2})\\b")
	periodCueRe       = regexp.MustCompile("(?i)wage[ \\x{00a0}]+period|\\bmonth\\b|\\bperiod\\b|deduction[s]?[ \\x{00a0}]+done[ \\x{00a0}]+in\\b")
	notPeriodRe       = regexp.MustCompile("(?i)\\bdated\\b|gazette|notification|\\bdraft\\b|\\brules\\b")
)

// wagePeriodText is the run's wage period as printed by calc.period
// ("September 2026"); "" when the period is not a month.
func wagePeriodText(period string) string {
	t, err := time.Parse("2006-01", strings.TrimSpace(period))
	if err != nil {
		return ""
	}
	return t.Format("January 2006")
}

// replaceSamplePeriod replaces sample wage-period dates in s with periodTxt.
// wholeLabel allows a label that is only the sample month ("November 2024").
func replaceSamplePeriod(s, periodTxt string, wholeLabel bool) string {
	if periodTxt == "" || s == "" || notPeriodRe.MatchString(s) {
		return s
	}
	pt, err := time.Parse("January 2006", periodTxt)
	if err != nil {
		return s
	}
	cue := periodCueRe.MatchString(s) || (wholeLabel && bareSampleRe.MatchString(strings.TrimSpace(s)))
	if !cue {
		return s
	}
	out := sampleMonthYearRe.ReplaceAllStringFunc(s, func(m string) string {
		g := sampleMonthYearRe.FindStringSubmatch(m)
		return g[1] + pt.Format("January") + g[3] + pt.Format("2006")
	})
	out = samplePeriodRe.ReplaceAllString(out, periodTxt)
	return out
}

// withRunWagePeriod returns e with sample wage periods in its printed headings
// replaced by the run's period. The catalogue entry is copied, never mutated.
func withRunWagePeriod(e workforce.FormatEntry, period string) workforce.FormatEntry {
	pt := wagePeriodText(period)
	if pt == "" {
		return e
	}
	cols := append([]workforce.Column(nil), e.Columns...)
	for i := range cols {
		cols[i].Group = replaceSamplePeriod(cols[i].Group, pt, false)
		cols[i].Label = replaceSamplePeriod(cols[i].Label, pt, false)
	}
	e.Columns = cols
	hf := append([]workforce.HeaderField(nil), e.HeaderFields...)
	for i := range hf {
		hf[i].Label = replaceSamplePeriod(hf[i].Label, pt, true)
	}
	e.HeaderFields = hf
	fix := func(lines []string) []string {
		out := append([]string(nil), lines...)
		for i := range out {
			out[i] = replaceSamplePeriod(out[i], pt, false)
		}
		return out
	}
	e.TitleLines = fix(e.TitleLines)
	e.FooterLines = fix(e.FooterLines)
	e.Title = replaceSamplePeriod(e.Title, pt, false)
	return e
}

var xmlTextRe = regexp.MustCompile("(?s)(<t(?:\\s[^>]*)?>)(.*?)(</t>)")

// templateWithRunWagePeriod rewrites sample wage periods in the text of an
// XLSX template copy (shared strings and inline strings) before it is filled,
// so template-mode workbooks print the run's period in cells the fill does
// not overwrite. Only the text nodes change; the file on disk is untouched.
// A rich-text string can split the heading across runs ("Month" | " : April
// 2024"), so each shared or inline string is handled as a whole: when its
// joined text changes, the new text is written into its first run and the
// other runs are emptied.
func templateWithRunWagePeriod(tmpl []byte, period string) []byte {
	pt := wagePeriodText(period)
	if pt == "" || len(tmpl) == 0 {
		return tmpl
	}
	zr, err := zip.NewReader(bytes.NewReader(tmpl), int64(len(tmpl)))
	if err != nil {
		return tmpl
	}
	changed := false
	type part struct {
		h    zip.FileHeader
		data []byte
	}
	var parts []part
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return tmpl
		}
		data, err := io.ReadAll(rc)
		rc.Close()
		if err != nil {
			return tmpl
		}
		n := f.Name
		if n == "xl/sharedStrings.xml" || (strings.HasPrefix(n, "xl/worksheets/") && strings.HasSuffix(n, ".xml")) {
			nd := rewriteXMLStrings(data, pt)
			if !bytes.Equal(nd, data) {
				changed = true
			}
			data = nd
		}
		parts = append(parts, part{f.FileHeader, data})
	}
	if !changed {
		return tmpl
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, p := range parts {
		// CreateHeader keeps the original compression method; the sizes and
		// CRC are recomputed on Close.
		w, err := zw.CreateHeader(&p.h)
		if err != nil {
			return tmpl
		}
		if _, err := w.Write(p.data); err != nil {
			return tmpl
		}
	}
	if err := zw.Close(); err != nil {
		return tmpl
	}
	return buf.Bytes()
}

var xmlStringRe = regexp.MustCompile("(?s)<si>.*?</si>|<is>.*?</is>")

func rewriteXMLStrings(data []byte, pt string) []byte {
	return xmlStringRe.ReplaceAllFunc(data, func(si []byte) []byte {
		runs := xmlTextRe.FindAllSubmatchIndex(si, -1)
		if len(runs) == 0 {
			return si
		}
		var joined strings.Builder
		for _, r := range runs {
			joined.WriteString(unescapeXML(string(si[r[4]:r[5]])))
		}
		txt := joined.String()
		nw := replaceSamplePeriod(txt, pt, false)
		if nw == txt {
			return si
		}
		var out bytes.Buffer
		prev := 0
		for i, r := range runs {
			out.Write(si[prev:r[4]])
			if i == 0 {
				out.WriteString(escapeXML(nw))
			}
			prev = r[5]
		}
		out.Write(si[prev:])
		res := out.Bytes()
		first := xmlTextRe.FindSubmatchIndex(res)
		if first != nil && !strings.Contains(string(res[first[2]:first[3]]), "xml:space") {
			res = append(append(append([]byte{}, res[:first[2]]...), []byte("<t xml:space=\"preserve\">")...), res[first[3]:]...)
		}
		return res
	})
}

func unescapeXML(s string) string {
	r := strings.NewReplacer("&lt;", "<", "&gt;", ">", "&quot;", "\"", "&apos;", "'", "&amp;", "&")
	return r.Replace(s)
}

func escapeXML(s string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	return r.Replace(s)
}
