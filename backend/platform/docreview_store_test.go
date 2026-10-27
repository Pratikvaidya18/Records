// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// drServerAt starts a Records server with the services on dir and store.
func drServerAt(t *testing.T, dir string, sc StoreConfig) *drKit {
	t.Helper()
	t.Setenv("RECORDS_SVC_ALLOW_INSECURE_CALLBACKS", "1")
	clock := &testClock{t: time.Date(2026, 10, 18, 9, 0, 0, 0, time.UTC)}
	rend := &fakeRenderer{}
	if sc.Kind == "" {
		sc.Kind = "file"
	}
	srv, err := NewServer(Config{DataDir: dir, Clock: clock.Now, TestModePayments: true, Store: sc}, drLib(), rend, drComp{})
	if err != nil {
		t.Fatal(err)
	}
	return drKitFor(t, &testEnv{t: t, srv: srv, rend: rend, clock: clock, dir: dir}, true)
}

// The document review state survives a restart on both stores, and on
// PostgreSQL each submission is its own row under the tenant's org_id, so
// row-level security separates tenants.
func TestDocReviewStoreBothStores(t *testing.T) {
	for _, store := range []string{"file", "postgres"} {
		t.Run(store, func(t *testing.T) {
			var sc StoreConfig
			if store == "postgres" {
				sc = pgTestStore(t, pgRandomNamespace())
			}
			dir := t.TempDir()
			k := drServerAt(t, dir, sc)
			a := k.client().mustRegister("dr.store.a@example.com")
			b := k.client().mustRegister("dr.store.b@example.com")
			modA, modB := k.module("audit_tool", a.org, "free"), k.module("notices", b.org, "free")
			subA := modA.must("open", map[string]any{"title": "Store A", "period": "2026-09", "checklist": drChecklist()[:4]})["id"].(string)
			subB := modB.must("open", map[string]any{"title": "Store B", "period": "2026-09", "checklist": drChecklist()[:4]})["id"].(string)
			modA.must("upload", map[string]any{"submission_id": subA, "label": "pf_ecr", "file_name": "ecr.txt", "content_base64": base64.StdEncoding.EncodeToString([]byte(drECR))})
			modA.must("review", map[string]any{"submission_id": subA})

			if store == "postgres" {
				pg := k.srv.pg
				ctx := context.Background()
				conn, err := pg.pool.Acquire(ctx)
				if err != nil {
					t.Fatal(err)
				}
				tx, err := conn.Begin(ctx)
				if err != nil {
					t.Fatal(err)
				}
				count := func(org, section string) int {
					if _, err := tx.Exec(ctx, "SELECT set_config('records.org_id', $1, true)", org); err != nil {
						t.Fatal(err)
					}
					var n int
					if err := tx.QueryRow(ctx, "SELECT count(*) FROM records_platform.entities WHERE ns = $1 AND section = $2 AND key <> ''", pg.ns, section).Scan(&n); err != nil {
						t.Fatal(err)
					}
					return n
				}
				if n := count(a.org, "docreview.submissions"); n != 1 {
					t.Errorf("tenant A sees %d submissions", n)
				}
				if n := count(b.org, "docreview.submissions"); n != 1 {
					t.Errorf("tenant B sees %d submissions", n)
				}
				if n := count(a.org, "docreview.documents"); n != 1 {
					t.Errorf("tenant A sees %d documents", n)
				}
				if n := count(b.org, "docreview.documents"); n != 0 {
					t.Errorf("tenant B sees tenant A's documents: %d", n)
				}
				if n := count("", "docreview.submissions"); n != 0 {
					t.Errorf("no tenant set: %d rows", n)
				}
				_ = tx.Rollback(ctx)
				conn.Release()
			} else if _, err := os.Stat(filepath.Join(dir, drLegacyFile)); err == nil {
				t.Errorf("state written to the legacy file")
			}

			// restart on the same store: everything is still there
			k.http.Close()
			k.srv.Close()
			k2 := drServerAt(t, dir, sc)
			mod2 := k2.module("audit_tool", a.org, "free")
			v := mod2.must("status", map[string]any{"submission_id": subA})
			if drNum(drStatus(v), "round") != 1 || drItemStatus(v, "pf_ecr") != "ok" {
				t.Fatalf("after restart: %v", v["status"])
			}
			if tr := mod2.must("trail", map[string]any{"submission_id": subA}); tr["intact"] != true {
				t.Fatalf("trail after restart: %v", tr)
			}
			if _, err := mod2.call("status", map[string]any{"submission_id": subB}); drStatusOf(err) != 404 {
				t.Errorf("tenant A finds tenant B's submission after restart: %v", err)
			}
		})
	}
}

// A state file from the first release is imported once and removed.
func TestDocReviewImportsLegacyFile(t *testing.T) {
	dir := t.TempDir()
	legacy := `{"version":1,"submissions":{"drs_000000000000000000000abc":{"id":"drs_000000000000000000000abc","org_id":"org_legacy","title":"Legacy","module":"audit_tool","checklist":[],"states":{},"rounds":[],"participants":[],"trail":[],"status":{"state":"draft","compliance":"pending"}}},"documents":{},"jobs":{},"deliveries":{}}`
	if err := os.WriteFile(filepath.Join(dir, drLegacyFile), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	k := drServerAt(t, dir, StoreConfig{})
	st, err := k.srv.drStore()
	if err != nil {
		t.Fatal(err)
	}
	var title string
	st.read(func(x *drState) { title = x.Submissions["drs_000000000000000000000abc"].Title })
	if title != "Legacy" {
		t.Fatalf("legacy submission not imported")
	}
	if _, err := os.Stat(filepath.Join(dir, drLegacyFile)); !os.IsNotExist(err) {
		t.Fatalf("legacy file kept: %v", err)
	}
}

// A review opened by hand from a template (screen DR-01): formats resolved
// in the library, the vendor invited, the card in their MySpace.
func TestDocReviewOpenedByHand(t *testing.T) {
	k := newDREnv(t)
	admin := k.client().mustRegister("dr.hand@example.com")
	tpl := admin.do("GET", "/docreview/templates?state=Karnataka", nil)
	if tpl.Status != 200 {
		t.Fatalf("templates: %d %s", tpl.Status, tpl.Body)
	}
	var cm map[string]any
	for _, x := range tpl.json(t)["templates"].([]any) {
		if x.(map[string]any)["id"] == "contractor_monthly" {
			cm = x.(map[string]any)
		}
	}
	if cm == nil || cm["items"].([]any)[0].(map[string]any)["format_id"] != "dr-central-form-xvii" {
		t.Fatalf("template formats: %v", cm)
	}
	r := admin.do("POST", "/docreview/submissions", map[string]any{"template_id": "contractor_monthly", "period": "2026-09", "items": []string{"wage_register", "pf_ecr", "clra_licence"},
		"participants": []map[string]any{{"email": "hand.vendor@example.com", "name": "Synthetic vendor", "initial_password": "correct horse battery"}}})
	if r.Status != 201 {
		t.Fatalf("open: %d %s", r.Status, r.Body)
	}
	v := r.json(t)
	if len(v["checklist"].([]any)) != 3 || v["module"] != "records" || v["tier"] != "free" {
		t.Fatalf("opened: %v %v %v", len(v["checklist"].([]any)), v["module"], v["tier"])
	}
	vendor := k.login("hand.vendor@example.com", "correct horse battery")
	if c := vendor.do("GET", "/myspace/conversation", nil); !strings.Contains(string(c.Body), v["id"].(string)) {
		t.Fatalf("no card for the vendor")
	}
	if r := admin.do("POST", "/docreview/submissions", map[string]any{"template_id": "nope", "period": "2026-09"}); r.Status != 400 {
		t.Errorf("unknown template: %d", r.Status)
	}
}

// A preparer and a Karma operator under the client's prepare grant may open
// one; an auditor may not. A contract's review takes its workers as roster.
func TestDocReviewOpenRolesAndGrant(t *testing.T) {
	e := seeded(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	prep := e.login(personaEmail("preparer"), DemoPassword)
	aud := e.login(personaEmail("auditor"), DemoPassword)
	op := e.login(svcKarmaEmail("karma_operator"), DemoPassword)
	body := map[string]any{"template_id": "vendor_onboarding", "period": "2026-09", "participants": []map[string]any{{"email": "onb.vendor@example.com", "name": "Synthetic vendor", "initial_password": "correct horse battery"}}}
	if r := aud.do("POST", "/docreview/submissions", body); r.Status != 403 {
		t.Errorf("auditor opened: %d", r.Status)
	}
	if r := prep.do("POST", "/docreview/submissions", body); r.Status != 201 {
		t.Fatalf("preparer: %d %s", r.Status, r.Body)
	}
	if r := op.acting("POST", "/docreview/submissions", admin.org, body); r.Status == 201 {
		t.Fatalf("Karma operator without a grant opened a review")
	}
	svcStatus(t, admin.do("POST", "/support/grants", map[string]any{"grantee_org_id": svcKarmaOrgID(t, e), "scope": "prepare", "hours": 2, "reason": "Karma collects the vendor documents"}), 201, "grant")
	r := op.acting("POST", "/docreview/submissions", admin.org, map[string]any{"template_id": "contractor_monthly", "period": "2026-09"})
	if r.Status != 201 {
		t.Fatalf("Karma operator under grant: %d %s", r.Status, r.Body)
	}
	if note := fmt.Sprint(r.json(t)["checklist"]); !strings.Contains(note, "proof") {
		t.Errorf("a format missing from the library should fall back to a proof: %s", note)
	}

	k := ccSetup(t)
	r = k.adm.do("POST", "/docreview/submissions", map[string]any{"template_id": "contractor_monthly", "period": "2026-09", "contract_id": k.chakan})
	if r.Status != 201 {
		t.Fatalf("contract review: %d %s", r.Status, r.Body)
	}
	if v := r.json(t); !strings.HasPrefix(v["external_ref"].(string), "contract:"+k.chakan) || !strings.Contains(v["title"].(string), "2026-09") {
		t.Errorf("contract review: %v %v", v["external_ref"], v["title"])
	}
	if r := k.adm.do("POST", "/docreview/submissions", map[string]any{"template_id": "contractor_monthly", "period": "2026-09", "contract_id": "con_000000000000000000000000"}); r.Status != 404 {
		t.Errorf("unknown contract: %d", r.Status)
	}
}
