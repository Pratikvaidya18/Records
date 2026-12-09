// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package notices

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Every vendored notice font matches its FONTS_MANIFEST.json hash and has its
// OFL licence beside it; Noto Sans Kannada (kn notices) is bundled here too,
// so Kannada notices do not depend on backend/render/fonts being present.
func TestNoticeFontsManifest(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("fonts", "FONTS_MANIFEST.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]struct {
		From   string `json:"from"`
		SHA256 string `json:"sha256"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	for _, need := range []string{"NotoSansKannada-Regular.ttf", "NotoSansKannada-Bold.ttf"} {
		if _, ok := m[need]; !ok {
			t.Errorf("%s not in FONTS_MANIFEST.json", need)
		}
	}
	for name, e := range m {
		b, err := os.ReadFile(filepath.Join("fonts", name))
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		sum := sha256.Sum256(b)
		if hex.EncodeToString(sum[:]) != e.SHA256 {
			t.Errorf("%s: sha256 differs from the manifest", name)
		}
		script := strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(name, "NotoSans"), "-Regular.ttf"), "-Bold.ttf")
		lic := filepath.Join("fonts", "LICENSE-OFL-noto-sans-"+strings.ToLower(script)+".txt")
		if l, err := os.ReadFile(lic); err != nil || !strings.Contains(string(l), "SIL Open Font License, Version 1.1") {
			t.Errorf("%s: OFL licence %s missing", name, lic)
		}
	}
}
