// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package render

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"time"
)

// Staging re-test (0413a6d): with four register bundles running at once, one
// Form XX failed with "PDF_MISSING: chromium produced no PDF" - Chromium
// exited cleanly and wrote nothing (the rest of the log was dbus noise).
// Every print has its own temp directory and profile, so no path is shared;
// the load itself is the suspect. Each print is now limited to a number of
// Chromium processes at a time (RECORDS_PDF_CONCURRENCY, default half the CPUs,
// between 2 and 4), and a clean exit with no file is retried once in a fresh
// profile before it is reported.

var (
	pdfSlotsOnce sync.Once
	pdfSlots     chan struct{}
)

func pdfSlotCount() int {
	if v, err := strconv.Atoi(os.Getenv("RECORDS_PDF_CONCURRENCY")); err == nil && v >= 1 && v <= 64 {
		return v
	}
	n := runtime.NumCPU() / 2
	if n < 2 {
		n = 2
	}
	if n > 4 {
		n = 4
	}
	return n
}

// acquirePDFSlot waits for a free Chromium slot (or ctx) and returns the
// release. Callers take it before starting their own timeout, so waiting for a
// slot never eats the time a print is allowed.
func acquirePDFSlot(ctx context.Context) (func(), error) {
	pdfSlotsOnce.Do(func() { pdfSlots = make(chan struct{}, pdfSlotCount()) })
	select {
	case pdfSlots <- struct{}{}:
		return func() { <-pdfSlots }, nil
	case <-ctx.Done():
		return nil, fmt.Errorf("PDF_BUSY: waited for a free print slot: %w", ctx.Err())
	}
}

// tail keeps the end of Chromium's output: the start is usually dbus noise.
func tail(b []byte, n int) string {
	if len(b) > n {
		return "…" + string(b[len(b)-n:])
	}
	return string(b)
}

// printChromium runs Chromium on dir/draft.html and reads dir/draft.pdf. A
// clean exit that leaves no PDF is retried once with a fresh profile.
func printChromium(ctx context.Context, eng *pdfEngine, dir string, env []string, root bool) ([]byte, error) {
	var out []byte
	var err error
	for attempt := 1; attempt <= 2; attempt++ {
		out, err = runGroup(ctx, dir, env, eng.Resolved, chromiumArgs(dir, root)...)
		if err != nil {
			return nil, fmt.Errorf("chromium PDF engine failed: %w: %.1000s", err, out)
		}
		pdf, rerr := os.ReadFile(filepath.Join(dir, "draft.pdf"))
		if rerr == nil {
			return pdf, nil
		}
		if attempt == 2 || ctx.Err() != nil {
			return nil, fmt.Errorf("PDF_MISSING: chromium produced no PDF after %d attempt(s): %w: %s", attempt, rerr, tail(out, 500))
		}
		_ = os.RemoveAll(filepath.Join(dir, "chromium-profile"))
		if merr := os.MkdirAll(filepath.Join(dir, "chromium-profile"), 0700); merr != nil {
			return nil, merr
		}
		select {
		case <-time.After(500 * time.Millisecond):
		case <-ctx.Done():
		}
	}
	return nil, fmt.Errorf("PDF_MISSING: chromium produced no PDF: %s", tail(out, 500))
}
