// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Pinned fonts and brand mark of the advisory print (see advisoryfonts/FONTS.md).

import (
	"crypto/sha256"
	"embed"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"sync"

	"interim-registers/render"
	"interim-registers/statutory"
)

//go:embed advisoryfonts/*.ttf advisoryfonts/*.woff2 advisoryfonts/*.png
var advisoryAssets embed.FS

// advisoryFace is one embedded face: CSS family, weight and style, and the
// PDF family name Chromium writes into /BaseFont.
type advisoryFace struct {
	File, CSSFamily, Weight, Style, Format, PDFFamily, SHA string
}

var advisoryFaces = []advisoryFace{
	{"IBMPlexSerif-Regular.ttf", "AdvSerif", "400", "normal", "truetype", "IBMPlexSerif", "77cd233a2af8dc6b1022faea3bb3b01f3c75af68bcf530cb6aeb15982ff3dbb7"},
	{"IBMPlexSerif-Bold.ttf", "AdvSerif", "700", "normal", "truetype", "IBMPlexSerif", "b8d294e9b5c5a0940f167c3ced0f7ef2e3f57082ca3ff096ef30e86e26c1c159"},
	{"IBMPlexSerif-Italic.ttf", "AdvSerif", "400", "italic", "truetype", "IBMPlexSerif", "b11f1048745e715a55c9d837b3f10226ca3d78867b7db7251ddad8f98dcf0f38"},
	{"dm-sans-latin-400-normal.woff2", "AdvSans", "400", "normal", "woff2", "DMSans9pt", "4ab51eb2cd7305d177187908d6397474d4520663f6c6e572feb0a64f4fa80006"},
	{"dm-sans-latin-700-normal.woff2", "AdvSans", "700", "normal", "woff2", "DMSans9pt", "35c5efa0e5daa52ee5c6500f5be354bf751fb65c4e49e1d6806c6eb5883e8fe9"},
	{"manrope-latin-700-normal.woff2", "AdvHead", "700", "normal", "woff2", "ManropeExtraLight", "d2a12c85a831e4b5db341767d0347fa3d1361d22a1fcb3e361a16b6c90080f71"},
	{"manrope-latin-800-normal.woff2", "AdvHead", "800", "normal", "woff2", "ManropeExtraLight", "74c161dbcbce7c3590803cc72dc1f63313c360e13367aba5075a7b7b3818ea49"},
}

type advisoryAssetSet struct {
	css       string // @font-face rules
	watermark string // data: URI of the Karma K
	pdfFonts  []string
}

var (
	advisoryAssetOnce sync.Once
	advisoryAssetVal  advisoryAssetSet
	advisoryAssetErr  error
)

func advisorySHA(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

// advisoryLoadAssets verifies every pinned file once and builds the CSS.
func advisoryLoadAssets() (advisoryAssetSet, error) {
	advisoryAssetOnce.Do(func() { advisoryAssetVal, advisoryAssetErr = advisoryBuildAssets() })
	return advisoryAssetVal, advisoryAssetErr
}

func advisoryBuildAssets() (advisoryAssetSet, error) {
	var out advisoryAssetSet
	var css strings.Builder
	seen := map[string]bool{}
	for _, f := range advisoryFaces {
		b, err := advisoryAssets.ReadFile("advisoryfonts/" + f.File)
		if err != nil {
			return out, fmt.Errorf("read advisory font %s: %w", f.File, err)
		}
		if got := advisorySHA(b); got != f.SHA {
			return out, fmt.Errorf("advisory font %s: sha256 %s, pinned %s", f.File, got, f.SHA)
		}
		mime := map[string]string{"truetype": "font/ttf", "woff2": "font/woff2"}[f.Format]
		fmt.Fprintf(&css, `@font-face{font-family:"%s";font-weight:%s;font-style:%s;src:url(data:%s;base64,%s) format("%s")}`,
			f.CSSFamily, f.Weight, f.Style, mime, base64.StdEncoding.EncodeToString(b), f.Format)
		if !seen[f.PDFFamily] {
			seen[f.PDFFamily] = true
			out.pdfFonts = append(out.pdfFonts, f.PDFFamily)
		}
	}
	raw, _, err := render.PinnedFontFiles()
	if err != nil {
		return out, fmt.Errorf("load pinned fonts: %w", err)
	}
	for _, f := range []struct{ file, family, weight string }{{"NotoSansKannada-Regular.ttf", "AdvKnda", "400"}, {"NotoSansKannada-Bold.ttf", "AdvKnda", "700"},
		{"LiberationSans-Regular.ttf", "AdvFallback", "400"}, {"LiberationSans-Bold.ttf", "AdvFallback", "700"}} {
		if b, ok := raw[f.file]; ok {
			fmt.Fprintf(&css, `@font-face{font-family:"%s";font-weight:%s;src:url(data:font/ttf;base64,%s)}`, f.family, f.weight, base64.StdEncoding.EncodeToString(b))
		}
	}
	out.pdfFonts = append(out.pdfFonts, "NotoSansKannada", "LiberationSans")
	wm, err := advisoryAssets.ReadFile("advisoryfonts/karma-k-watermark.png")
	if err != nil {
		return out, fmt.Errorf("read watermark: %w", err)
	}
	if advisorySHA(wm) != statutory.WatermarkSHA256 {
		return out, fmt.Errorf("advisory watermark does not match the pinned Karma K")
	}
	out.watermark = "data:image/png;base64," + base64.StdEncoding.EncodeToString(wm)
	out.css = css.String()
	return out, nil
}
