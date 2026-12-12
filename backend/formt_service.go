package main

import (
	"interim-registers/internal/formtpreview"
	"net/http"
	"os"
)

// This intentionally stays outside Store, legacy Output and protected collection
// projections. Browser input selects only the fixed server-owned synthetic example.
var formTPreviewService = formtpreview.New(formtpreview.ProcessRunner{}, func() bool {
	return os.Getenv("RECORDS_DEVELOPMENT_MODE") == "synthetic-only"
}, os.TempDir())

func formTSyntheticRoute(w http.ResponseWriter, r *http.Request) { formTPreviewService.ServeHTTP(w, r) }
