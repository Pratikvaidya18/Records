// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package library

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A format transcribed from Gazette text keeps the transcript in
// formats/source with its sha256, cites where the copy came from, and
// prints every particular of the transcript in order.
func TestGazetteCopyFormatsMatchTheirTranscript(t *testing.T) {
	c := mustLoad(t)
	n := 0
	for _, e := range c.All() {
		if e.Source.Origin != GazetteCopyOrigin {
			continue
		}
		n++
		raw, err := os.ReadFile(filepath.Join("..", "..", "formats", "source", e.Source.Path))
		if err != nil {
			t.Fatalf("%s: transcript: %v", e.ID, err)
		}
		sum := sha256.Sum256(raw)
		if hex.EncodeToString(sum[:]) != e.Source.SHA256 {
			t.Errorf("%s: sha256 does not match the transcript", e.ID)
		}
		if e.Regime != "labour_code" || e.ValidFrom == "" || !strings.Contains(e.Source.Cite, "G.S.R.") || !strings.Contains(e.Source.Cite, "https://") {
			t.Errorf("%s: regime, start date or citation missing: %+v", e.ID, e.Source)
		}
		text := strings.Join(strings.Fields(strings.ReplaceAll(string(raw), "’", "'")), " ")
		last := 0
		for _, h := range e.HeaderFields {
			// The transcript wraps long particulars over lines and puts a space before "]".
			want := strings.ReplaceAll(strings.TrimSuffix(h.Label, ":"), "] ", " ] ")
			i := strings.Index(text, strings.ReplaceAll(want, "Corporation]", "Corporation ]"))
			if i < last {
				t.Errorf("%s: particular %q not in the transcript in order", e.ID, h.Label)
			}
			last = max(last, i)
		}
	}
	if n == 0 {
		t.Fatal("no gazette-copy formats")
	}
}
