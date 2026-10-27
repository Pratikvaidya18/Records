package statutory

import (
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode"

	"interim-registers/render"
)

//go:embed fonts/*.woff2 fonts/LICENSE-OFL-*.txt fonts/FONTS.md assets/karma-k-watermark.png xlsx_fill.py
var assets embed.FS

// WatermarkSHA256 pins assets/karma-k-watermark.png, a byte-for-byte copy of
// formats/brand/karma-k-watermark.png (754x942 RGBA; the asset itself carries
// an alpha of at most 10/255, about 4%, so it is drawn at opacity 1).
const (
	WatermarkFile   = "assets/karma-k-watermark.png"
	WatermarkSource = "formats/brand/karma-k-watermark.png"
	WatermarkSHA256 = "edd824449e5892fc096842d47b62ccf4be5dce2d9dc3ad5f7c0b18dceae09fa4"
	watermarkW      = 754
	watermarkH      = 942
)

// scriptFont is one vendored OFL Noto face pair (script subset of the
// @fontsource package, see fonts/FONTS.md). Kannada uses the faces already
// pinned in backend/render/fonts.
type scriptFont struct {
	Script    string // devanagari, tamil, ...
	PDFFamily string // /BaseFont family emitted by Chromium
	CSSFamily string
	Lo, Hi    rune
	Regular   string
	Bold      string
	RegSHA    string
	BoldSHA   string
}

const fontsourceVersion = "5.3.0"

var scriptFonts = []scriptFont{
	{"devanagari", "NotoSansDevanagari", "RecDeva", 0x0900, 0x097F, "noto-sans-devanagari-devanagari-400-normal.woff2", "noto-sans-devanagari-devanagari-700-normal.woff2", "f86f14cbd1004f5795689ee9cc70d5d87d915f5135b30283525c1c7b8f0eb192", "6a68069c959d7f3c02f4062dd9be85327448b5d753e95455b1c0320f37f68fc1"},
	{"bengali", "NotoSansBengali", "RecBeng", 0x0980, 0x09FF, "noto-sans-bengali-bengali-400-normal.woff2", "noto-sans-bengali-bengali-700-normal.woff2", "adb805ae2eb639cc5d7276ee0e3798a8092fbfe02a6e5a0e19d82587680b528c", "67ffaf548d85c2022569374b5401cd8d296a2434c2df4b57399c31f9118ce8c3"},
	{"gurmukhi", "NotoSansGurmukhi", "RecGuru", 0x0A00, 0x0A7F, "noto-sans-gurmukhi-gurmukhi-400-normal.woff2", "noto-sans-gurmukhi-gurmukhi-700-normal.woff2", "a66c5f026e9dec312d62e65328b0522efd0235e10f1b36a72e5b803f459f56d2", "3141c980e01b6be011bd1d56293e302a4ab2fa888bf515f46f8777e6479cefbe"},
	{"gujarati", "NotoSansGujarati", "RecGujr", 0x0A80, 0x0AFF, "noto-sans-gujarati-gujarati-400-normal.woff2", "noto-sans-gujarati-gujarati-700-normal.woff2", "6490241c73f384a2462c13ce37381aa836c59a3e5b303d21a39eb52ed4d9a1d7", "14e3750270cb3fcc24381dbe3f4a0dc34be37fd2027c2466cc6fdfadee115ef7"},
	{"oriya", "NotoSansOriya", "RecOrya", 0x0B00, 0x0B7F, "noto-sans-oriya-oriya-400-normal.woff2", "noto-sans-oriya-oriya-700-normal.woff2", "7a8423c635edff22719ec5ec3e49cb2e9dfa048011b1b1f7b2295b15beac57b9", "59e0a342b281aa6d290c6cf84d5fbf17445e542391d3434c8351cbabe757db8f"},
	{"tamil", "NotoSansTamil", "RecTaml", 0x0B80, 0x0BFF, "noto-sans-tamil-tamil-400-normal.woff2", "noto-sans-tamil-tamil-700-normal.woff2", "6b240e875a16a2e0c1c918f9927531c3bf27874768bdaef9f204da88270275c8", "2ec87bed050fbedcb2a3c167d8fd961d37d9aceb8db5d6ca47bbff794115b967"},
	{"telugu", "NotoSansTelugu", "RecTelu", 0x0C00, 0x0C7F, "noto-sans-telugu-telugu-400-normal.woff2", "noto-sans-telugu-telugu-700-normal.woff2", "98b86e85da4f346bad6585b1e8b695696e38d002ed0e874da26c762f488f3d57", "cdffe38832fb6308a2a391087845c1920462bd608c4e65d9798d1df707e7cb41"},
	{"malayalam", "NotoSansMalayalam", "RecMlym", 0x0D00, 0x0D7F, "noto-sans-malayalam-malayalam-400-normal.woff2", "noto-sans-malayalam-malayalam-700-normal.woff2", "4b0f383b9ebf2e7ecc82a06dc5e40efec4bd6d7a4f1a090652028ab856412dfe", "efa8853223b300f62694dd5bd36066742e9bb556297db983deae3e88329ea503"},
}

const (
	scriptLatin   = "latin"
	scriptKannada = "kannada"
)

func sha(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

// readPinned reads an embedded asset and verifies its SHA-256 pin.
func readPinned(name, want string) ([]byte, error) {
	b, err := assets.ReadFile(name)
	if err != nil {
		return nil, err
	}
	if got := sha(b); got != want {
		return nil, fmt.Errorf("PINNED_ASSET_MISMATCH: %s sha256 %s, pinned %s", name, got, want)
	}
	return b, nil
}

// classifyRune returns the script whose pinned font renders r, or "" when no
// pinned font covers it (the caller then blocks with script_font_unavailable).
func classifyRune(m *render.FontMetrics, r rune) string {
	if r == 0x200C || r == 0x200D {
		return "joiner"
	}
	if m.LatinHasGlyph(r) {
		return scriptLatin
	}
	if r == 0x20B9 {
		// The pinned Liberation Sans has no rupee sign; the vendored Devanagari
		// subset does (its unicode-range includes U+20B9).
		return "devanagari"
	}
	if r >= 0x0C80 && r <= 0x0CFF && m.HasGlyph(r) {
		return scriptKannada
	}
	for _, f := range scriptFonts {
		// The vendored @fontsource subset's unicode-range covers the whole block.
		if r >= f.Lo && r <= f.Hi && (unicode.IsPrint(r) || unicode.Is(unicode.Mn, r) || unicode.Is(unicode.Mc, r)) {
			return f.Script
		}
	}
	return ""
}

func scriptFontByName(s string) (scriptFont, bool) {
	for _, f := range scriptFonts {
		if f.Script == s {
			return f, true
		}
	}
	return scriptFont{}, false
}

// PrintFonts is the pinned font set a printed document needs for its text:
// @font-face rules, the CSS font-family stack and the PDF families the
// printed file may and must embed.
type PrintFonts struct {
	CSS      string
	Stack    string
	Allowed  []string
	Required []string
	Scripts  []string
}

// PinnedPrintFonts picks, for text, the pinned faces that render every
// character the way registers do (classifyRune): Liberation Sans for Latin,
// the vendored Noto faces for Indic scripts, Noto Sans Kannada for Kannada.
// A character no pinned face covers is an error naming it, so a document is
// never printed in a fallback font.
func PinnedPrintFonts(text string) (PrintFonts, error) {
	var pf PrintFonts
	m, err := render.PinnedMetrics()
	if err != nil {
		return pf, err
	}
	used := map[string]bool{}
	for _, r := range text {
		if r < 0x80 || unicode.IsSpace(r) || unicode.IsControl(r) {
			continue
		}
		s := classifyRune(m, r)
		if s == "" {
			return pf, fmt.Errorf("script_font_unavailable: no pinned font covers %U %q", r, r)
		}
		used[s] = true
	}
	latin, _, err := render.PinnedFontFiles()
	if err != nil {
		return pf, err
	}
	var css strings.Builder
	face := func(family, weight, mime, format string, b []byte) {
		fmt.Fprintf(&css, "@font-face{font-family:\"%s\";font-weight:%s;font-style:normal;font-display:block;src:url(data:%s;base64,%s) format(\"%s\")}\n",
			family, weight, mime, base64.StdEncoding.EncodeToString(b), format)
	}
	face("RecLatin", "400", "font/ttf", "truetype", latin["LiberationSans-Regular.ttf"])
	face("RecLatin", "700", "font/ttf", "truetype", latin["LiberationSans-Bold.ttf"])
	stack := []string{`"RecLatin"`}
	pf.Allowed, pf.Required = []string{"LiberationSans"}, []string{"LiberationSans"}
	for _, f := range scriptFonts {
		if !used[f.Script] {
			continue
		}
		reg, err := readPinned("fonts/"+f.Regular, f.RegSHA)
		if err != nil {
			return pf, err
		}
		bold, err := readPinned("fonts/"+f.Bold, f.BoldSHA)
		if err != nil {
			return pf, err
		}
		face(f.CSSFamily, "400", "font/woff2", "woff2", reg)
		face(f.CSSFamily, "700", "font/woff2", "woff2", bold)
		stack = append(stack, `"`+f.CSSFamily+`"`)
		pf.Allowed, pf.Required, pf.Scripts = append(pf.Allowed, f.PDFFamily), append(pf.Required, f.PDFFamily), append(pf.Scripts, f.Script)
	}
	if used[scriptKannada] {
		face("RecKannada", "400", "font/ttf", "truetype", latin["NotoSansKannada-Regular.ttf"])
		face("RecKannada", "700", "font/ttf", "truetype", latin["NotoSansKannada-Bold.ttf"])
		stack = append(stack, `"RecKannada"`)
		pf.Allowed, pf.Required, pf.Scripts = append(pf.Allowed, "NotoSansKannada"), append(pf.Required, "NotoSansKannada"), append(pf.Scripts, scriptKannada)
	}
	pf.CSS, pf.Stack = css.String(), strings.Join(stack, ",")
	return pf, nil
}
