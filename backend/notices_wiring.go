package main

import (
	"log"
	"os"
	"path/filepath"

	"interim-registers/notices"
	"interim-registers/platform"
)

// wireNotices enables statutory notices packs (decision D-016): the
// owner-supplied pack in RECORDS_NOTICES_DIR (default formats/notices_karma_v1.0
// next to the register formats) and the pinned LibreOffice PDF engine
// (RECORDS_SOFFICE_PATH + RECORDS_SOFFICE_SHA256). Without the engine the
// packs still hold the DOCX files and say "PDF engine unavailable". A missing
// or unverifiable pack leaves notices disabled; the rest of the API runs.
func wireNotices(srv *platform.Server, formatsDir string, getenv func(string) string) {
	dir := getenv("RECORDS_NOTICES_DIR")
	if dir == "" {
		dir = filepath.Join(filepath.Dir(formatsDir), "notices_karma_v1.0")
	}
	pack, err := notices.LoadPack(dir)
	if err != nil {
		log.Printf("notices: disabled: %v", err)
		return
	}
	// the repository's pinned fonts (Liberation Sans, Noto Sans Kannada)
	var extra []string
	repoFonts := filepath.Join(filepath.Dir(formatsDir), "..", "backend", "render", "fonts")
	if fi, err := os.Stat(repoFonts); err == nil && fi.IsDir() {
		if abs, err := filepath.Abs(repoFonts); err == nil {
			extra = append(extra, abs)
		}
	}
	// Noto Sans for the other Indic scripts: TTF converted unchanged from the
	// statutory renderer's pinned @fontsource WOFF2 files (OFL; hashes in
	// backend/notices/fonts/FONTS_MANIFEST.json), so no system font package
	// is needed.
	noticeFonts := filepath.Join(filepath.Dir(formatsDir), "..", "backend", "notices", "fonts")
	if fi, err := os.Stat(noticeFonts); err == nil && fi.IsDir() {
		if abs, err := filepath.Abs(noticeFonts); err == nil {
			extra = append(extra, abs)
		}
	}
	eng, why := notices.NewEngine(getenv, extra)
	g := &notices.Generator{Pack: pack, Engine: eng, Why: why}
	if why != nil {
		log.Printf("notices: %v", why)
	} else {
		var missing []string
		for _, c := range notices.LangCodes() {
			if f := eng.FontMissing(c); f != "" && (len(missing) == 0 || missing[len(missing)-1] != f) {
				missing = append(missing, f)
			}
		}
		if len(missing) > 0 {
			log.Printf("notices: fonts not installed (languages using them are skipped): %v", missing)
		}
	}
	if err := srv.SetNoticeGenerator(g); err != nil {
		log.Printf("notices: disabled: %v", err)
	}
}
