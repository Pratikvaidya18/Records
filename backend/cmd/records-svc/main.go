// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Command records-svc runs the reusable services (validation,
// reconciliation) as a separate process, with the same code Records hosts in
// process. Configuration (docs/project/SERVICES.md):
//
//	RECORDS_SVC_LISTEN                 address (default 127.0.0.1:8090)
//	RECORDS_SVC_SERVICES               "all" or a comma list (default all)
//	RECORDS_SVC_ACCOUNTS_FILE          service accounts (JSON; key hashes only) — required
//	RECORDS_SVC_ENTITLEMENT_KEY_FILE   key that verifies plan entitlements (base64)
//	RECORDS_SVC_AUDIT_DIR              audit log directory (default: process log)
package main

import (
	"log"
	"net/http"
	"os"
	"time"

	"interim-registers/compliance"
	"interim-registers/svc"
	"interim-registers/svc/catalog"
)

func main() {
	if os.Getenv("RECORDS_SVC_ACCOUNTS_FILE") == "" {
		log.Fatal("records-svc: RECORDS_SVC_ACCOUNTS_FILE is required")
	}
	eng, err := compliance.New()
	if err != nil {
		log.Fatalf("records-svc: compliance parameters: %v", err)
	}
	services, err := catalog.Services(eng, os.Getenv("RECORDS_SVC_SERVICES"))
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := catalog.HostConfigFromEnv(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	host, err := svc.NewHost(cfg, services...)
	if err != nil {
		log.Fatal(err)
	}
	defer host.Close()
	mux := http.NewServeMux()
	mux.Handle("/svc/", host)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok\n"))
	})
	addr := os.Getenv("RECORDS_SVC_LISTEN")
	if addr == "" {
		addr = "127.0.0.1:8090"
	}
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 60 * time.Second, WriteTimeout: 5 * time.Minute, IdleTimeout: 60 * time.Second}
	log.Printf("records-svc: %d service(s) on http://%s", len(services), addr)
	log.Fatal(srv.ListenAndServe())
}
