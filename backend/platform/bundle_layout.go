package platform

// Bundle zip layout (Pratik, 15 Dec 2026, refined 13:48 IST): the file name,
// the folder tree Month / State / Location / Act / files, the statutory order
// and the readable Act names. One global mapping serves every Act in the
// library, old-law and Code, Central and state; an Act the map does not know
// falls back to its library title and never to a raw code.

import (
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// maxZipSegment caps every folder name inside a bundle zip.
// maxZipFileBytes is the file-system limit for one file name (255 bytes).
const maxZipSegment = 80
const maxZipFileBytes = 255

// maxZipFileName caps the downloaded zip file name.
const maxZipFileName = 120

// actFolderNames maps a library act_code to its Act folder name: the Act's
// full name with its year, as the library titles it, shortened only where the
// library title is too long for a folder name. An empty value means "use the
// library title" (state Acts such as Shops and Establishments, whose title
// names the state and whose year differs by state; no year is invented).
var actFolderNames = map[string]string{
	"code_wages": "Code on Wages 2019", "code_ss": "Code on Social Security 2020",
	"code_oshwc": "Occupational Safety, Health and Working Conditions Code 2020", "code_ir": "Industrial Relations Code 2020",
	"clra": "Contract Labour (R&A) Act 1970", "mw": "Minimum Wages Act 1948", "pow": "Payment of Wages Act 1936",
	"factories": "Factories Act 1948", "mb": "Maternity Benefit Act 1961", "bonus": "Payment of Bonus Act 1965",
	"bocw": "Building and Other Construction Workers (BOCW) Act 1996", "ismw": "Inter-State Migrant Workmen Act 1979",
	"er": "Equal Remuneration Act 1976", "esi": "Employees' State Insurance Act 1948",
	"pf":          "Employees' Provident Funds and Miscellaneous Provisions Act 1952",
	"apprentices": "Apprentices Act 1961", "clpra": "Child and Adolescent Labour (Prohibition and Regulation) Act 1986",
	"ec": "Employee's Compensation Act 1923", "eecnv": "Employment Exchanges (Compulsory Notification of Vacancies) Act 1959",
	"eoc": "Ease of Compliance Registers Rules 2017", "iesoa": "Industrial Employment (Standing Orders) Act 1946",
	"common": "Common registers",
	"se":     "", "pt": "", "lwf": "", // state Acts: the library title, which names the state
}

// actZipTokens maps a library act_code to its short token in the zip file name.
var actZipTokens = map[string]string{
	"code_wages": "Wages", "code_ss": "SS", "code_oshwc": "OSH", "code_ir": "IR",
	"clra": "CLRA", "se": "S&E", "mw": "MW", "pow": "PoW", "factories": "Factories", "mb": "MB", "bonus": "Bonus",
	"bocw": "BOCW", "ismw": "ISMW", "er": "ER", "esi": "ESI", "pf": "EPF", "pt": "PT", "lwf": "LWF",
	"apprentices": "Apprentices", "clpra": "CLPRA", "ec": "EC", "eecnv": "ExchangesAct", "eoc": "EoC",
	"iesoa": "StandingOrders", "gratuity": "Gratuity", "common": "Common",
}

// zipActRank is the fixed lead order of the Acts in the zip file name.
var zipActRank = map[string]int{"code_wages": 0, "code_ss": 1, "code_oshwc": 2, "code_ir": 3}

var (
	rawCodeLike = regexp.MustCompile(`^[A-Z0-9_]+$`)
	yearComma   = regexp.MustCompile(`,\s*([0-9]{4})\s*$`)
)

// prettyCode turns an unknown act code into words ("code_wages" -> "Code Wages").
func prettyCode(code string) string {
	words := strings.FieldsFunc(code, func(r rune) bool { return r == '_' || r == '-' || r == ' ' })
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + strings.ToLower(w[1:])
	}
	return strings.Join(words, " ")
}

// readableTitle is a library Act title as a folder name: "Code on Wages, 2019"
// becomes "Code on Wages 2019".
func readableTitle(title string) string {
	return strings.TrimSpace(yearComma.ReplaceAllString(strings.TrimSpace(title), " $1"))
}

// actFolderName is the readable Act folder name: the central map, else the
// act's library title, else the code in words. Never a raw code.
func actFolderName(code, title string) string {
	c := strings.ToLower(strings.TrimSpace(code))
	if n := actFolderNames[c]; n != "" {
		return n
	}
	if t := readableTitle(title); t != "" && !rawCodeLike.MatchString(t) {
		return t
	}
	if c == "" {
		return "Other registers"
	}
	return prettyCode(c)
}

// actZipToken is the short Act token used in the zip file name.
func actZipToken(code, title string) string {
	c := strings.ToLower(strings.TrimSpace(code))
	if t, ok := actZipTokens[c]; ok {
		return t
	}
	var b strings.Builder
	for _, r := range actFolderName(code, title) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "Other"
	}
	return b.String()
}

// monthFolder is "2026-10 October": it sorts by month and reads well.
func monthFolder(period string) string {
	if t, err := time.Parse("2006-01", period); err == nil {
		return period + " " + t.Month().String()
	}
	return valueOr(period, "No month")
}

// ---------- statutory form order ----------

type formKey struct {
	class   int // 0 numbered (Roman or Arabic), 1 lettered, 2 no form number
	num     int
	letters string
	suffix  string
	title   string
}

var (
	romanRe    = regexp.MustCompile(`^[IVXLCDM]+$`)
	romanSufRe = regexp.MustCompile(`^([IVXLCDM]{2,})([A-Z]{1,2})$`)
	digitSufRe = regexp.MustCompile(`^([0-9]+)([A-Z]*)$`)
	formPrefix = regexp.MustCompile(`(?i)^\s*(form|annexure|schedule)\b[\s.\-:]*(no\b\.?[\s.\-:]*)?`)
)

func romanValue(s string) int {
	val := map[rune]int{'I': 1, 'V': 5, 'X': 10, 'L': 50, 'C': 100, 'D': 500, 'M': 1000}
	rs := []rune(s)
	total := 0
	for i, r := range rs {
		v := val[r]
		if i+1 < len(rs) && val[rs[i+1]] > v {
			total -= v
		} else {
			total += v
		}
	}
	return total
}

// parseFormKey reads a form number such as "Form XVIII-E", "Form 10" or "Form B".
func parseFormKey(formCode, title string) formKey {
	k := formKey{class: 2, title: strings.ToLower(strings.TrimSpace(title))}
	s := strings.TrimSpace(formCode)
	s = formPrefix.ReplaceAllString(s, "")
	end := 0
	for end < len(s) && (s[end] >= '0' && s[end] <= '9' || s[end] >= 'A' && s[end] <= 'Z' || s[end] >= 'a' && s[end] <= 'z') {
		end++
	}
	tok, rest := strings.ToUpper(s[:end]), s[end:]
	if tok == "" {
		return k
	}
	var rb strings.Builder
	for _, r := range strings.ToUpper(rest) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			rb.WriteRune(r)
		}
	}
	k.suffix = rb.String()
	switch {
	case digitSufRe.MatchString(tok):
		m := digitSufRe.FindStringSubmatch(tok)
		n, _ := strconv.Atoi(m[1])
		k.class, k.num, k.suffix = 0, n, m[2]+k.suffix
	case romanRe.MatchString(tok) && (len(tok) > 1 || tok == "I" || tok == "V" || tok == "X"):
		k.class, k.num = 0, romanValue(tok)
	case romanSufRe.MatchString(tok):
		m := romanSufRe.FindStringSubmatch(tok)
		k.class, k.num, k.suffix = 0, romanValue(m[1]), m[2]+k.suffix
	default:
		k.class, k.letters = 1, tok
	}
	return k
}

// formLess orders forms the way the statute numbers them: by number
// (Roman or Arabic), then sub-letter, then title.
func formLess(a, b formKey) bool {
	if a.class != b.class {
		return a.class < b.class
	}
	if a.num != b.num {
		return a.num < b.num
	}
	if a.letters != b.letters {
		if len(a.letters) != len(b.letters) {
			return len(a.letters) < len(b.letters)
		}
		return a.letters < b.letters
	}
	if a.suffix != b.suffix {
		if (a.suffix == "") != (b.suffix == "") {
			return a.suffix == ""
		}
		return a.suffix < b.suffix
	}
	return a.title < b.title
}

// ---------- path segments ----------

var windowsReserved = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[1-9]|lpt[1-9])(\..*)?$`)

// zipSeg makes one safe path segment. Only what Windows does not allow in a
// file name is replaced (< > : " /  | ? * and control characters, each by a
// hyphen); spaces, hyphens, parentheses, ampersands and commas stay. Runs of
// spaces collapse to one, leading and trailing dots and spaces go, ".." is
// shortened to "." and a reserved Windows name gets an underscore. The result
// is at most max characters.
func zipSeg(s string, max int) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '/' || r == rune(92) || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|':
			b.WriteRune('-')
		case unicode.IsSpace(r):
			b.WriteRune(' ')
		case unicode.IsControl(r) || r == utf8.RuneError || r == 0x7f:
			b.WriteRune(' ')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Join(strings.Fields(b.String()), " ")
	for strings.Contains(out, "..") {
		out = strings.ReplaceAll(out, "..", ".")
	}
	out = strings.TrimLeft(out, ". ")
	if max > 0 && utf8.RuneCountInString(out) > max {
		out = string([]rune(out)[:max])
	}
	out = strings.TrimRight(out, ". ")
	if windowsReserved.MatchString(out) {
		out += "_"
		if max > 0 && utf8.RuneCountInString(out) > max {
			out = string([]rune(out)[:max-1]) + "_"
		}
	}
	if out == "" {
		out = "_"
	}
	return out
}

// ---------- client names ----------

var legalTail = map[string]bool{"pvt": true, "private": true, "ltd": true, "limited": true, "llp": true, "inc": true, "corp": true, "corporation": true, "co": true, "plc": true, "(india)": true}

// clientShortName is the client's short display name: its common name, or the
// legal name without a trailing legal form (Pvt Ltd, Limited, LLP).
func clientShortName(common, legal string) string {
	if c := strings.Join(strings.Fields(common), " "); c != "" {
		return c
	}
	f := strings.Fields(legal)
	for len(f) > 1 && legalTail[strings.ToLower(strings.Trim(f[len(f)-1], ".,"))] {
		f = f[:len(f)-1]
	}
	out := strings.Trim(strings.Join(f, " "), ".,")
	if out == "" {
		return "Client"
	}
	return out
}

// ---------- the tree ----------

// layoutIn is one bundle item as the tree sees it.
type layoutIn struct {
	Month, State, LocationID, Location string
	ActCode, ActName                   string
	Contractor, FormCode, Title        string
	FormatID                           string
}

// maxContractorInName caps the contractor part of a file name.
const maxContractorInName = 28

// layoutBundlePaths returns, per input and without an extension, its path:
//
//	<YYYY-MM Month>/<State>/<Location>/<Act>/<NN>_<Form No> - <Register name>[ (Contractor - <name>)]
//
// NN is the statutory order of the form within its Act folder, restarting at
// 01. A contractor-split register shares its form's NN; the copies of one form
// sit together, ordered by contractor name. The tree has no client and no
// contractor level.
func layoutBundlePaths(in []layoutIn) []string {
	locDir := map[string]string{} // month/state + location id -> folder
	taken := map[string]string{}  // lower(month/state/folder) -> location id
	dirs := make([]string, len(in))
	for i, x := range in {
		parent := zipSeg(monthFolder(x.Month), maxZipSegment) + "/" + zipSeg(valueOr(x.State, "No state"), maxZipSegment)
		key := parent + "|" + x.LocationID
		folder, ok := locDir[key]
		if !ok {
			base := zipSeg(valueOr(x.Location, "Unnamed location"), maxZipSegment)
			folder = base
			for n := 2; ; n++ {
				owner, used := taken[strings.ToLower(parent+"/"+folder)]
				if !used || owner == x.LocationID {
					break
				}
				suffix := fmt.Sprintf(" (%d)", n)
				folder = zipSeg(base, maxZipSegment-len(suffix)) + suffix
			}
			taken[strings.ToLower(parent+"/"+folder)] = x.LocationID
			locDir[key] = folder
		}
		dirs[i] = parent + "/" + folder + "/" + zipSeg(valueOr(x.ActName, actFolderName(x.ActCode, "")), maxZipSegment)
	}
	groups := map[string][]int{}
	var order []string
	for i, d := range dirs {
		k := strings.ToLower(d)
		if _, ok := groups[k]; !ok {
			order = append(order, k)
		}
		groups[k] = append(groups[k], i)
	}
	out := make([]string, len(in))
	used := map[string]bool{}
	for _, k := range order {
		idx := groups[k]
		keys := make([]formKey, len(in))
		for _, i := range idx {
			keys[i] = parseFormKey(in[i].FormCode, in[i].Title)
		}
		// the distinct forms of this Act folder, in statutory order
		var forms []int
		seen := map[string]bool{}
		for _, i := range idx {
			if !seen[in[i].FormatID] {
				seen[in[i].FormatID] = true
				forms = append(forms, i)
			}
		}
		sort.SliceStable(forms, func(a, b int) bool {
			ka, kb := keys[forms[a]], keys[forms[b]]
			if formLess(ka, kb) || formLess(kb, ka) {
				return formLess(ka, kb)
			}
			return in[forms[a]].FormatID < in[forms[b]].FormatID
		})
		nn := map[string]int{}
		for n, i := range forms {
			nn[in[i].FormatID] = n + 1
		}
		sort.SliceStable(idx, func(a, b int) bool {
			x, y := in[idx[a]], in[idx[b]]
			if nn[x.FormatID] != nn[y.FormatID] {
				return nn[x.FormatID] < nn[y.FormatID]
			}
			return strings.ToLower(x.Contractor) < strings.ToLower(y.Contractor)
		})
		for _, i := range idx {
			x := in[i]
			prefix := fmt.Sprintf("%02d_", nn[x.FormatID])
			head := strings.TrimSpace(x.FormCode)
			if head != "" {
				head += " - "
			}
			title := strings.TrimSpace(x.Title)
			suffix := ""
			if x.Contractor != "" {
				suffix = " (Contractor - " + zipSeg(x.Contractor, maxContractorInName) + ")"
			}
			// The register title is never cut or altered: only sanitised. The
			// 80-character cap applies to folders. Only when the file name would
			// pass the file-system limit of 255 bytes is the title shortened, as a
			// last resort.
			clean := zipSeg(prefix+head+title, 0)
			if len(clean)+len(suffix)+len(".xlsx") > maxZipFileBytes {
				clean = zipSeg(clean, maxZipFileBytes-len(suffix)-len(".xlsx"))
			}
			name := clean + suffix
			base := name
			for n := 2; used[strings.ToLower(dirs[i]+"/"+name)]; n++ {
				name = base + fmt.Sprintf(" (%d)", n)
			}
			used[strings.ToLower(dirs[i]+"/"+name)] = true
			out[i] = dirs[i] + "/" + name
		}
	}
	return out
}

func valueOr(s, def string) string {
	if strings.TrimSpace(s) == "" {
		return def
	}
	return s
}

// ---------- zip file name ----------

// bundleZipName is <Client>_<Acts>_<Period>_<bdl + 4 hex of the id>.zip.
// Acts lead with Wages, SS, OSH, IR; the rest follow alphabetically.
func bundleZipName(client string, tokens map[string]string, from, to, id string) string {
	type act struct {
		rank int
		tok  string
	}
	var acts []act
	seen := map[string]bool{}
	for code, tok := range tokens {
		if seen[tok] {
			continue
		}
		seen[tok] = true
		r, ok := zipActRank[strings.ToLower(code)]
		if !ok {
			r = 4
		}
		acts = append(acts, act{r, tok})
	}
	sort.Slice(acts, func(i, j int) bool {
		if acts[i].rank != acts[j].rank {
			return acts[i].rank < acts[j].rank
		}
		return strings.ToLower(acts[i].tok) < strings.ToLower(acts[j].tok)
	})
	names := make([]string, len(acts))
	for i, a := range acts {
		names[i] = zipSeg(a.tok, 24)
	}
	actPart := strings.Join(names, "-")
	if actPart == "" {
		actPart = "Registers"
	}
	if len(actPart) > 40 {
		cut := 0
		for i := range names {
			if n := len(strings.Join(names[:i+1], "-")); n <= 34 {
				cut = i + 1
			}
		}
		actPart = strings.Join(names[:cut], "-")
		if cut > 0 {
			actPart += "-"
		}
		actPart += "etc"
	}
	period := from
	if from != "" && to != "" && from != to {
		period = from + "_to_" + to
	}
	if period == "" {
		period = to
	}
	short := strings.TrimPrefix(id, "bdl_")
	if len(short) > 4 {
		short = short[:4]
	}
	var sb strings.Builder
	for _, r := range short {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			sb.WriteRune(r)
		}
	}
	tail := "_" + actPart + "_" + period + "_bdl" + sb.String() + ".zip"
	budget := maxZipFileName - len(tail)
	if budget < 8 {
		budget = 8
	}
	c := strings.ReplaceAll(strings.Join(strings.Fields(client), " "), " ", "-")
	c = zipSeg(c, budget)
	return c + tail
}
