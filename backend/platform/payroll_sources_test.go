// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestPayrollHandoffsAreNotConnected(t *testing.T) {
	need := map[string]bool{"keka": false, "greythr": false, "opportune": false, "osource": false}
	seen := map[string]bool{}
	for _, s := range PayrollHandoffs() {
		if s.ID == "" || s.Name == "" {
			t.Fatalf("blank source: %+v", s)
		}
		if seen[s.ID] {
			t.Fatalf("duplicate source %s", s.ID)
		}
		seen[s.ID] = true
		if s.Status != payrollNotConnected {
			t.Fatalf("%s status = %s, want %s", s.ID, s.Status, payrollNotConnected)
		}
		if _, ok := need[s.ID]; ok {
			need[s.ID] = true
		}
	}
	for id, ok := range need {
		if !ok {
			t.Fatalf("missing payroll source %s", id)
		}
	}
	if len(payrollHandoffFields) < 6 {
		t.Fatalf("handoff fields = %d", len(payrollHandoffFields))
	}
}

func TestPayrollConnectionStoresVendorNotRawSecret(t *testing.T) {
	typ := reflect.TypeOf(payrollConnection{})
	var vendor, secretRef bool
	for i := 0; i < typ.NumField(); i++ {
		f := typ.Field(i)
		name := strings.ToLower(f.Name)
		tag := strings.ToLower(strings.Split(f.Tag.Get("json"), ",")[0])
		for _, n := range []string{name, tag} {
			if n == "secret" || n == "token" || n == "password" {
				t.Fatalf("field %s stores a raw secret", f.Name)
			}
		}
		if tag == "vendor" {
			vendor = true
		}
		if tag == "secret_ref" {
			secretRef = true
		}
	}
	if !vendor || !secretRef {
		t.Fatal("a payroll connection must store vendor and secret_ref, not the secret")
	}

	for _, key := range []string{"secret", "token", "password", "Secret", "TOKEN", "Password"} {
		got, err := acceptPayrollConnection(map[string]any{"vendor": "keka", "secret_ref": "vault:keka", key: "raw-value"})
		if err == nil || got.Vendor != "" || got.SecretRef != "" {
			t.Fatalf("field %s was stored: %+v %v", key, got, err)
		}
	}
	got, err := acceptPayrollConnection(map[string]any{"vendor": "keka", "secret_ref": "vault:keka", "status": "draft"})
	if err != nil || got.Vendor != "keka" || got.SecretRef != "vault:keka" || got.Status != "draft" {
		t.Fatalf("vendor connection: %+v %v", got, err)
	}
	raw, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	var stored map[string]any
	if err := json.Unmarshal(raw, &stored); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"secret", "token", "password"} {
		if _, ok := stored[key]; ok {
			t.Fatalf("stored json has %s", key)
		}
	}
	if stored["vendor"] != "keka" || stored["secret_ref"] != "vault:keka" {
		t.Fatalf("stored json = %s", raw)
	}

	sqlBytes, err := os.ReadFile("../storage/gaps.sql")
	if err != nil {
		t.Fatal(err)
	}
	cols := payrollConnectionColumns(t, string(sqlBytes))
	need := map[string]bool{"vendor": false, "secret_ref": false}
	for _, col := range cols {
		if col == "secret" || col == "token" || col == "password" {
			t.Fatalf("payroll_connection column %s stores a raw secret", col)
		}
		if _, ok := need[col]; ok {
			need[col] = true
		}
	}
	for col, ok := range need {
		if !ok {
			t.Fatalf("payroll_connection missing column %s", col)
		}
	}
}

func payrollConnectionColumns(t *testing.T, sql string) []string {
	t.Helper()
	const marker = "CREATE TABLE IF NOT EXISTS records.payroll_connection"
	i := strings.Index(sql, marker)
	if i < 0 {
		t.Fatal("payroll_connection table missing")
	}
	rest := sql[i:]
	j := strings.Index(rest, ");")
	if j < 0 {
		t.Fatal("payroll_connection table is not closed")
	}
	var cols []string
	for _, line := range strings.Split(rest[:j], "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "CREATE") || strings.HasPrefix(line, "PRIMARY") || strings.HasPrefix(line, ")") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		cols = append(cols, strings.ToLower(strings.TrimSuffix(fields[0], ",")))
	}
	return cols
}
