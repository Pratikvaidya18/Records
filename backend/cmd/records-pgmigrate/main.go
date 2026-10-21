// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Command records-pgmigrate copies a Records file DATA_DIR (the directory
// holding platform.json, normally <RECORDS_DATA_DIR>/v2) into an empty
// PostgreSQL namespace and prints a verification report (row counts and
// sha256 per state section and per document). The DATA_DIR is only read.
//
//	RECORDS_PG_DSN_FILE=/run/secrets/records_pg_dsn RECORDS_PG_NAMESPACE=records \
//	  records-pgmigrate -data-dir /data/v2 -report /data/pg-migration-report.json
//
// Exit status 0 only when every check passed.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"time"

	"interim-registers/platform"
)

func main() {
	dir := flag.String("data-dir", "", "file DATA_DIR holding platform.json (required)")
	out := flag.String("report", "", "write the JSON report here (default: standard output)")
	flag.Parse()
	if *dir == "" {
		fmt.Fprintln(os.Stderr, "records-pgmigrate: -data-dir is required")
		os.Exit(2)
	}
	sc, err := platform.StoreConfigFromEnv(func(k string) string {
		if k == "RECORDS_STORE" {
			return "postgres"
		}
		return os.Getenv(k)
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "records-pgmigrate:", err)
		os.Exit(2)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	rep, err := platform.MigrateDataDir(ctx, *dir, sc)
	if err != nil {
		fmt.Fprintln(os.Stderr, "records-pgmigrate:", err)
		os.Exit(1)
	}
	b, _ := json.MarshalIndent(rep, "", "  ")
	if *out != "" {
		if err := os.WriteFile(*out, b, 0o600); err != nil {
			fmt.Fprintln(os.Stderr, "records-pgmigrate:", err)
			os.Exit(1)
		}
	} else {
		fmt.Println(string(b))
	}
	rows := 0
	for _, s := range rep.Sections {
		rows += s.Rows
	}
	fmt.Fprintf(os.Stderr, "records-pgmigrate: %d state rows in %d sections, %d documents, %d binary files left in the byte store; state sha256 %s -> %s; ok=%v\n",
		rows, len(rep.Sections), len(rep.Documents), rep.BinaryFiles, rep.StateHash[:16], rep.StateHashAfter[:16], rep.OK)
	if !rep.OK {
		for _, p := range rep.Problems {
			fmt.Fprintln(os.Stderr, "  problem:", p)
		}
		os.Exit(1)
	}
}
