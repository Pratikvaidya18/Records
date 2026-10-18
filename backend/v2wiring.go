package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"interim-registers/compliance"
	"interim-registers/library"
	"interim-registers/platform"
	"interim-registers/statutory"
)

// buildV2 wires the v2 product API: the embedded format catalogue, the
// compliance engine, the Karma statutory renderer and the platform server.
// Its data lives under DATA_DIR/v2, separate from the legacy workspace store.
func buildV2(dataDir string, getenv func(string) string) (http.Handler, func(), error) {
	lib, err := library.Load()
	if err != nil {
		return nil, nil, fmt.Errorf("format catalogue: %w", err)
	}
	engine, err := compliance.New()
	if err != nil {
		return nil, nil, fmt.Errorf("compliance parameters: %w", err)
	}
	formats := getenv("RECORDS_FORMATS_DIR")
	if formats == "" {
		formats = filepath.Join("..", "formats", "source")
	}
	if formats, err = filepath.Abs(formats); err != nil {
		return nil, nil, err
	}
	if info, err := os.Stat(formats); err != nil || !info.IsDir() {
		return nil, nil, fmt.Errorf("RECORDS_FORMATS_DIR %q is not a directory", formats)
	}
	renderer := statutory.New(statutory.Config{FormatsDir: formats})
	v2dir := filepath.Join(dataDir, "v2")
	if err := os.MkdirAll(v2dir, 0o700); err != nil {
		return nil, nil, err
	}
	srv, err := platform.NewServer(platform.Config{
		DataDir:          v2dir,
		Clock:            time.Now,
		SecureCookies:    getenv("RECORDS_SECURE_COOKIES") == "true",
		TestModePayments: true,
	}, lib, renderer, engine)
	if err != nil {
		return nil, nil, err
	}
	return srv.Handler(), srv.Close, nil
}
