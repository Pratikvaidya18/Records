package render

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// A fake chromium that finds its --print-to-pdf target from the arguments: it
// writes nothing the first time (a clean exit with no PDF, as seen on staging
// under load) and a PDF the second time.
func fakeChrome(t *testing.T, writeOnAttempt int) (*pdfEngine, string, []string) {
	t.Helper()
	dir := t.TempDir()
	counter := filepath.Join(dir, "count")
	script := `#!/bin/sh
for a in "$@"; do case "$a" in --print-to-pdf=*) out="${a#--print-to-pdf=}";; esac; done
n=$(cat ` + counter + ` 2>/dev/null || echo 0); n=$((n+1)); echo $n > ` + counter + `
echo "[1:1:ERROR:dbus/bus.cc:408] Failed to connect to the bus" >&2
if [ "$n" -ge ` + itoa(writeOnAttempt) + ` ]; then printf '%%PDF-1.4\n' > "$out"; fi
exit 0
`
	exe := filepath.Join(dir, "fake-chrome")
	if err := os.WriteFile(exe, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	work := t.TempDir()
	for _, d := range []string{"chromium-profile", "home", "cache", "config"} {
		os.MkdirAll(filepath.Join(work, d), 0700)
	}
	os.WriteFile(filepath.Join(work, "draft.html"), []byte("<html></html>"), 0600)
	return &pdfEngine{Name: EngineChromium, Resolved: exe}, work, []string{"PATH=/usr/bin:/bin"}
}

func itoa(n int) string { return string(rune('0' + n)) }

func TestPrintChromiumRetriesACleanExitWithNoPDF(t *testing.T) {
	eng, work, env := fakeChrome(t, 2)
	pdf, err := printChromium(context.Background(), eng, work, env, false)
	if err != nil || !strings.HasPrefix(string(pdf), "%PDF-") {
		t.Fatalf("second attempt should produce the PDF: %q %v", pdf, err)
	}
	if n, _ := os.ReadFile(filepath.Join(filepath.Dir(eng.Resolved), "count")); strings.TrimSpace(string(n)) != "2" {
		t.Fatalf("attempts %q", n)
	}
}

func TestPrintChromiumReportsMissingPDFWithTheLogTail(t *testing.T) {
	eng, work, env := fakeChrome(t, 9)
	_, err := printChromium(context.Background(), eng, work, env, false)
	if err == nil || !strings.Contains(err.Error(), "PDF_MISSING") || !strings.Contains(err.Error(), "after 2 attempt") {
		t.Fatalf("want PDF_MISSING after 2 attempts, got %v", err)
	}
}

// Prints are bounded: with one slot a second print waits, and gives up when
// its context ends rather than starting a second Chromium.
func TestPDFSlotsBoundConcurrentPrints(t *testing.T) {
	pdfSlotsOnce.Do(func() { pdfSlots = make(chan struct{}, pdfSlotCount()) })
	old := pdfSlots
	pdfSlots = make(chan struct{}, 2)
	defer func() { pdfSlots = old }()
	var running, peak int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rel, err := acquirePDFSlot(context.Background())
			if err != nil {
				t.Error(err)
				return
			}
			n := atomic.AddInt32(&running, 1)
			for {
				p := atomic.LoadInt32(&peak)
				if n <= p || atomic.CompareAndSwapInt32(&peak, p, n) {
					break
				}
			}
			time.Sleep(20 * time.Millisecond)
			atomic.AddInt32(&running, -1)
			rel()
		}()
	}
	wg.Wait()
	if peak != 2 {
		t.Fatalf("peak concurrent prints %d, want 2", peak)
	}
	r1, _ := acquirePDFSlot(context.Background())
	r2, _ := acquirePDFSlot(context.Background())
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if _, err := acquirePDFSlot(ctx); err == nil || !strings.Contains(err.Error(), "PDF_BUSY") {
		t.Fatalf("third print should wait and time out: %v", err)
	}
	r1()
	r2()
}

func TestPDFSlotCountFromEnvironment(t *testing.T) {
	t.Setenv("RECORDS_PDF_CONCURRENCY", "3")
	if pdfSlotCount() != 3 {
		t.Fatal("env not honoured")
	}
	t.Setenv("RECORDS_PDF_CONCURRENCY", "0")
	if n := pdfSlotCount(); n < 2 || n > 4 {
		t.Fatalf("default %d", n)
	}
}
