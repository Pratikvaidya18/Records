// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"interim-registers/internal/objects"
)

const evdA = "evd_222222222222222222222222"

// Scope files and return-evidence uploads written by replica A are served by
// replica B (no disk copy there), and stay inside their org.
func TestUploadsTwoInstances(t *testing.T) {
	f, st := fakeS3Store(t)
	a := newObjectArtifacts(st, t.TempDir(), true)
	b := newObjectArtifacts(st, t.TempDir(), false)
	scope, ok := scopeArtifact(orgA, "ent_client-01", ".pdf")
	if !ok {
		t.Fatal("scope name")
	}
	ev, err := rwEvidenceArtifact(orgA, evdA, ".xlsx")
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{scope, ev} {
		if _, err := a.Put(orgA, n, []byte("data of "+n)); err != nil {
			t.Fatalf("%s: %v", n, err)
		}
		got, err := b.Get(orgA, n)
		if err != nil || string(got) != "data of "+n {
			t.Fatalf("replica B %s: %q %v", n, got, err)
		}
		// Org B cannot name org A's upload, on either adapter.
		if _, err := b.Get(orgB, n); err == nil {
			t.Fatalf("cross-org read of %s", n)
		}
		if _, err := (fsArtifacts{root: t.TempDir()}).Get(orgB, n); err == nil {
			t.Fatalf("fs: cross-org read of %s", n)
		}
	}
	if !strings.HasPrefix(f.Keys()[0], "tenant/"+orgA+"/") || len(f.Keys()) != 2 {
		t.Fatalf("keys %v", f.Keys())
	}
	if err := b.Remove(orgA, scope); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Get(orgA, scope); err == nil {
		// A still has its dual-write disk copy: removal must clear it too
		// when it is A that removes; B removed only the shared object.
		t.Log("A serves its own disk copy after B's delete (dual-write); A's delete clears both")
	}
	if err := a.Remove(orgA, scope); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Get(orgA, scope); !errors.Is(err, ErrNotFound) {
		t.Fatalf("after A's delete: %v", err)
	}
	for _, bad := range []string{"scope-files/" + orgA + "/x.exe", "scope-files/" + orgA + "/../x.pdf", "return-evidence/" + orgA + "/evd_1.pdf"} {
		if _, err := a.Put(orgA, bad, []byte("x")); err == nil {
			t.Fatalf("name %q accepted", bad)
		}
	}
}

// Risk 1: with an owner check, the disk fallback for names without an org
// segment (bundles, notice packs) refuses another org's file.
func TestDiskFallbackTenantChecked(t *testing.T) {
	_, st := fakeS3Store(t)
	dir := t.TempDir()
	if _, err := (fsArtifacts{root: dir}).Put(orgA, "bundles/"+bdlA+".zip", []byte("legacy A")); err != nil {
		t.Fatal(err)
	}
	o := newObjectArtifacts(st, dir, false)
	o.owns = func(org, name string) bool { return org == orgA && name == "bundles/"+bdlA+".zip" }
	if _, err := o.Get(orgB, "bundles/"+bdlA+".zip"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("org B read org A's legacy file: %v", err)
	}
	if got, err := o.Get(orgA, "bundles/"+bdlA+".zip"); err != nil || string(got) != "legacy A" {
		t.Fatalf("owner read: %q %v", got, err)
	}
}

// The server's owner check consults the repository and the notices state.
func TestArtifactOwnerUsesRepository(t *testing.T) {
	_, st := fakeS3Store(t)
	e := objectsEnv(t, t.TempDir(), st)
	if e.srv.artifactOwner(orgA, "bundles/"+bdlA+".zip") {
		t.Fatal("unknown bundle owned")
	}
	if e.srv.artifactOwner(orgA, "notices/ntp_333333333333333333333333.zip") {
		t.Fatal("unknown pack owned")
	}
	if e.srv.arts.(*objectArtifacts).owns == nil {
		t.Fatal("server did not install the owner check")
	}
}

func TestBackfillUploads(t *testing.T) {
	dir := t.TempDir()
	legacy := fsArtifacts{root: dir}
	scope, _ := scopeArtifact(orgA, "ent_1", ".png")
	ev, _ := rwEvidenceArtifact(orgA, evdA, ".pdf")
	for _, n := range []string{scope, ev} {
		if _, err := legacy.Put(orgA, n, []byte(n)); err != nil {
			t.Fatal(err)
		}
	}
	f, st := fakeS3Store(t)
	e := objectsEnv(t, dir, st)
	rep, err := e.srv.BackfillArtifacts(context.Background())
	if err != nil || rep.Uploaded != 2 || rep.Failed != 0 {
		t.Fatalf("%+v %v", rep, err)
	}
	want := map[string]bool{"tenant/" + orgA + "/" + scope: true, "tenant/" + orgA + "/" + ev: true}
	for _, k := range f.Keys() {
		delete(want, k)
	}
	if len(want) != 0 {
		t.Fatalf("missing keys %v (have %v)", want, f.Keys())
	}
}

func TestNoticesSQLMirror(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "storage", "notices.sql"))
	if err != nil {
		t.Fatal(err)
	}
	if noticesStatement(string(b)) != noticesStatement(noticesSQL+";\n"+noticesImportedSQL) {
		t.Fatalf("storage/notices.sql and noticesSQL differ:\n%s\n%s", noticesStatement(string(b)), noticesStatement(noticesSQL))
	}
}

func pgObjEnv(t *testing.T, dsn string, st objects.Store) *testEnv {
	t.Helper()
	dir := t.TempDir()
	clock := &testClock{t: time.Now().UTC()}
	srv, err := NewServer(Config{DataDir: dir, Clock: clock.Now, TestModePayments: true, DatabaseURL: dsn, Objects: st}, newFakeLib(), &fakeRenderer{}, fakeCompliance{})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	e := &testEnv{t: t, srv: srv, http: hs, clock: clock, dir: dir}
	t.Cleanup(func() { hs.Close(); srv.Close(); srv.repo.(*FileStore).postgres().Close() })
	return e
}

// Two servers on one database: notices state written by A is read by B, and
// concurrent changes from both replicas are all kept (row lock).
func TestNoticesStateTwoInstancesPG(t *testing.T) {
	dsn := pgTestDSN(t)
	_, st := fakeS3Store(t)
	a, b := pgObjEnv(t, dsn, st), pgObjEnv(t, dsn, st)
	na, ae := a.srv.noticeStore()
	nb, be := b.srv.noticeStore()
	if ae != nil || be != nil {
		t.Fatal(ae, be)
	}
	if na.pg == nil || nb.pg == nil {
		t.Fatal("notices state is not on records.notice_state")
	}
	run := fmt.Sprintf("%d", time.Now().UnixNano())
	org := "org_" + fmt.Sprintf("%024x", time.Now().UnixNano())
	if err := na.putData(NoticeDataRecord{OrgID: org, LocationID: "loc_" + run}); err != nil {
		t.Fatal(err)
	}
	if _, ok := nb.data(org, "loc_"+run); !ok {
		t.Fatal("replica B does not see replica A's notices data")
	}
	var wg sync.WaitGroup
	const per = 10
	for i := 0; i < per; i++ {
		for j, n := range []*noticeStore{na, nb} {
			wg.Add(1)
			go func(i, j int, n *noticeStore) {
				defer wg.Done()
				id := fmt.Sprintf("ntp_%012x%012x", j, i)
				if err := n.mutate(func(x *noticeState) error {
					x.Packs[id] = NoticePack{ID: id, OrgID: org, Status: "queued"}
					return nil
				}); err != nil {
					t.Error(err)
				}
			}(i, j, n)
		}
	}
	wg.Wait()
	for _, n := range []*noticeStore{na, nb} {
		if got := len(n.packs(org)); got != 2*per {
			t.Fatalf("packs seen: %d, want %d (a concurrent change was lost)", got, 2*per)
		}
	}
	// A pack's ZIP written through A downloads through B.
	pk := NoticePack{ID: "ntp_ffffffffffffffffffffffff", OrgID: org, Status: "queued"}
	if err := na.mutate(func(x *noticeState) error { x.Packs[pk.ID] = pk; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := a.srv.arts.Put(org, "notices/"+pk.ID+".zip", []byte("PK zip")); err != nil {
		t.Fatal(err)
	}
	if got, err := b.srv.arts.Get(org, "notices/"+pk.ID+".zip"); err != nil || string(got) != "PK zip" {
		t.Fatalf("replica B zip: %q %v", got, err)
	}
	if !b.srv.artifactOwner(org, "notices/"+pk.ID+".zip") || b.srv.artifactOwner(orgB, "notices/"+pk.ID+".zip") {
		t.Fatal("owner check on replica B")
	}
	// Scope file uploaded through A is served by B.
	scope, _ := scopeArtifact(org, "ent_x", ".pdf")
	if _, err := a.srv.arts.Put(org, scope, []byte("%PDF scope")); err != nil {
		t.Fatal(err)
	}
	if got, err := b.srv.arts.Get(org, scope); err != nil || string(got) != "%PDF scope" {
		t.Fatalf("replica B scope: %q %v", got, err)
	}
}
