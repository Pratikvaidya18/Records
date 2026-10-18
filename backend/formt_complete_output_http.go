package main

import (
	"interim-registers/internal/formtsourceoutput"
	"net/http"
	"os"
)

const formTCompleteOutputRoot = formtsourceoutput.BasePath

// This optional synthetic source-output service has its own jobs and review
// ledger. It must run outside the Store mutex; its Provider takes that lock only
// for short source/currentness decisions. No browser facts or paths are accepted.
var formTCompleteOutputService = formtsourceoutput.New(
	formtsourceoutput.ProcessRunner{}, formTCompleteSourceProvider{},
	func() bool { return formTCompleteEnabled() && os.Getenv("RECORDS_FORM_T_SOURCE_OUTPUT") == "enabled" },
	os.TempDir(),
)

func formTCompleteOutputRoute(w http.ResponseWriter, r *http.Request) {
	formTCompleteOutputService.ServeHTTP(w, r)
}
