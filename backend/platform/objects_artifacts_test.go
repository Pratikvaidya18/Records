// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"interim-registers/compliance"
	"interim-registers/internal/objects"
	"interim-registers/internal/objects/objectstest"
	"interim-registers/returnsout"
)

const (
	orgA = "org_aaaaaaaaaaaaaaaaaaaaaaaa"
	orgB = "org_bbbbbbbbbbbbbbbbbbbbbbbb"
	bdlA = "bdl_111111111111111111111111"
)

func fakeS3Store(t *testing.T) (*objectstest.FakeS3, objects.Store) {
	t.Helper()
	f := objectstest.NewFakeS3("records", "test-access")
	t.Cleanup(f.Close)
	st, err := objects.NewS3Store(objects.S3Config{Endpoint: f.URL, Bucket: "records", Region: "auto", AccessKey: "test-access", SecretKey: "test-only-not-secret", PathStyle: true})
	if err != nil {
		t.Fatal(err)
	}
	return f, st
}

// A file written by replica A is served by replica B, which has no disk copy.
func TestObjectArtifactsTwoInstances(t *testing.T) {
	f, st := fakeS3Store(t)
	dirA, dirB := t.TempDir(), t.TempDir()
	a := newObjectArtifacts(st, dirA, true)
	b := newObjectArtifacts(st, dirB, false)
	pdf := []byte("%PDF-1.7 replica A")
	sha, err := a.Put(orgA, itemArtifact(bdlA, 1, "pdf"), pdf)
	if err != nil || sha != sha256Hex(pdf) {
		t.Fatal(sha, err)
	}
	got, err := b.Get(orgA, itemArtifact(bdlA, 1, "pdf"))
	if err != nil || !bytes.Equal(got, pdf) {
		t.Fatalf("replica B: %q %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(dirB, "bundles")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("replica B wrote to its own disk")
	}
	if _, err := os.Stat(filepath.Join(dirA, "bundles", bdlA, "1.pdf")); err != nil {
		t.Fatal("dual-write did not keep the disk copy on A")
	}
	if ks := f.Keys(); len(ks) != 1 || ks[0] != "tenant/"+orgA+"/bundles/"+bdlA+"/1.pdf" {
		t.Fatalf("keys %v", ks)
	}
	// Re-render with different bytes replaces (old overwrite semantics); same bytes is a no-op.
	if _, err := a.Put(orgA, itemArtifact(bdlA, 1, "pdf"), pdf); err != nil {
		t.Fatal(err)
	}
	pdf2 := []byte("%PDF-1.7 re-rendered")
	if _, err := b.Put(orgA, itemArtifact(bdlA, 1, "pdf"), pdf2); err != nil {
		t.Fatal(err)
	}
	if got, _ := a.Get(orgA, itemArtifact(bdlA, 1, "pdf")); !bytes.Equal(got, pdf2) {
		t.Fatalf("A after B's re-render: %q", got)
	}
	// Delete from B removes it for A too.
	if err := b.RemoveAll(orgA, "bundles/"+bdlA+"/"); err != nil {
		t.Fatal(err)
	}
	if len(f.Keys()) != 0 {
		t.Fatalf("after RemoveAll: %v", f.Keys())
	}
}

func TestObjectArtifactsTenantIsolation(t *testing.T) {
	_, st := fakeS3Store(t)
	o := newObjectArtifacts(st, t.TempDir(), true)
	o.fallback = false // after a clean backfill: the tenant prefix is the only path
	if _, err := o.Put(orgA, "bundles/"+bdlA+".zip", []byte("zip A")); err != nil {
		t.Fatal(err)
	}
	// Another org asking for the same bundle id gets nothing.
	if _, err := o.Get(orgB, "bundles/"+bdlA+".zip"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant get: %v", err)
	}
	if err := o.Remove(orgB, "bundles/"+bdlA+".zip"); err != nil {
		t.Fatal(err)
	}
	if got, err := o.Get(orgA, "bundles/"+bdlA+".zip"); err != nil || string(got) != "zip A" {
		t.Fatalf("org B's delete touched org A: %q %v", got, err)
	}
	// A returns/ name naming another org is refused by both adapters.
	ret := returnArtifact(orgA, "ret_00000000000000000001", "", "")
	for _, a := range []ArtifactStore{o, fsArtifacts{root: t.TempDir()}} {
		if _, err := a.Put(orgB, ret, []byte("x")); err == nil {
			t.Fatalf("%T: cross-org returns put accepted", a)
		}
		if _, err := a.Get(orgB, ret); err == nil {
			t.Fatalf("%T: cross-org returns get accepted", a)
		}
		if err := a.RemoveAll(orgB, "returns/"+orgA+"/"); err == nil {
			t.Fatalf("%T: cross-org returns delete accepted", a)
		}
		for _, bad := range []string{"../x", "bundles/../../etc/passwd", "bundles/" + bdlA + "/1.exe"} {
			if _, err := a.Put(orgA, bad, []byte("x")); err == nil {
				t.Fatalf("%T: name %q accepted", a, bad)
			}
		}
		if _, err := a.Put("../org", "bundles/"+bdlA+".zip", []byte("x")); err == nil {
			t.Fatalf("%T: bad org accepted", a)
		}
	}
}

// A legacy disk file is served while the backfill has not reached it, and is
// copied up on that read.
func TestObjectArtifactsDiskFallback(t *testing.T) {
	f, st := fakeS3Store(t)
	dir := t.TempDir()
	if _, err := (fsArtifacts{root: dir}).Put(orgA, "bundles/"+bdlA+".zip", []byte("legacy zip")); err != nil {
		t.Fatal(err)
	}
	o := newObjectArtifacts(st, dir, false)
	got, err := o.Get(orgA, "bundles/"+bdlA+".zip")
	if err != nil || string(got) != "legacy zip" {
		t.Fatal(string(got), err)
	}
	if len(f.Keys()) != 1 {
		t.Fatalf("not copied up: %v", f.Keys())
	}
	// A corrupted object is refused, never served.
	f.Corrupt(f.Keys()[0], []byte("tampered!!"))
	if _, err := o.Get(orgA, "bundles/"+bdlA+".zip"); !errors.Is(err, objects.ErrChecksum) {
		t.Fatalf("corrupt object: %v", err)
	}
}

func objectsEnv(t *testing.T, dir string, st objects.Store) *testEnv {
	t.Helper()
	clock := &testClock{t: returnsEnvClock}
	rend := &fakeRenderer{}
	eng := compliance.MustNew()
	srv, err := NewServer(Config{DataDir: dir, Clock: clock.Now, TestModePayments: true, Objects: st}, newFakeLib(), rend, eng)
	if err != nil {
		t.Fatal(err)
	}
	srv.SetReturnGenerator(returnsout.New(eng, rend, returnsout.Config{TemplatesDir: "../../formats/returns_karma_v0.9"}))
	mux := http.NewServeMux()
	mux.Handle("/api/v2/", srv.Handler())
	hs := httptest.NewServer(mux)
	t.Cleanup(func() { hs.Close(); srv.Close() })
	return &testEnv{t: t, srv: srv, http: hs, rend: rend, clock: clock}
}

// End to end: return files generated on a disk-only server are backfilled
// (idempotently, sha-verified) and then downloaded through the API by a
// server that has no disk copy at all.
func TestArtifactBackfillAndServeFromStore(t *testing.T) {
	dir := t.TempDir()
	e := objectsEnv(t, dir, nil)
	if err := e.srv.SeedDemo(); err != nil {
		t.Fatal(err)
	}
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	id := returnItem(t, admin, "2026-08", "2026-09", "Pune plant", "EPF", "2026-08")
	res := admin.do("POST", "/returns/"+id+"/generate", map[string]any{})
	if res.Status != 200 {
		t.Fatalf("generate %d %s", res.Status, res.Body)
	}
	files := res.json(t)["files"].([]any)
	name := files[0].(map[string]any)["name"].(string)
	fm := files[0].(map[string]any)
	art := returnArtifact(admin.org, id, res.json(t)["generation_id"].(string), name)
	_ = fm
	before, err := e.srv.arts.Get(admin.org, art)
	if err != nil || len(before) == 0 {
		t.Fatalf("disk artefact: %v", err)
	}

	f, st := fakeS3Store(t)
	e2 := objectsEnv(t, dir, st)
	rep, err := e2.srv.BackfillArtifacts(context.Background())
	if err != nil || rep.Uploaded == 0 || rep.Failed != 0 || rep.Conflicts != 0 {
		t.Fatalf("backfill: %+v %v", rep, err)
	}
	for _, k := range f.Keys() {
		if !strings.HasPrefix(k, "tenant/"+admin.org+"/returns/"+admin.org+"/") {
			t.Fatalf("key outside the tenant prefix: %s", k)
		}
	}
	again, err := e2.srv.BackfillArtifacts(context.Background())
	if err != nil || again.Uploaded != 0 || again.Already != rep.Uploaded {
		t.Fatalf("second backfill not idempotent: %+v %v", again, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "objects-backfill-report.json")); err != nil {
		t.Fatal("no backfill report")
	}
	// Drop every disk copy: the store alone must serve the download.
	if err := os.RemoveAll(filepath.Join(dir, "returns")); err != nil {
		t.Fatal(err)
	}
	oa := e2.srv.arts.(*objectArtifacts)
	oa.fallback = false
	after, err := e2.srv.arts.Get(admin.org, art)
	if err != nil || !bytes.Equal(after, before) {
		t.Fatalf("read from store: %v (equal=%t)", err, bytes.Equal(after, before))
	}
	// The API still answers from the store (here: the approval gate, not a 500).
	admin2 := e2.login(personaEmail("company_admin"), DemoPassword)
	if d := admin2.do("GET", "/returns/"+id+"/files/"+name, nil); d.Status >= 500 {
		t.Fatalf("download after disk removal %d %s", d.Status, d.Body)
	}
	// Another org cannot reach it.
	if _, err := e2.srv.arts.Get(orgB, art); err == nil {
		t.Fatal("cross-org read of a returns artefact")
	}
}

func TestBackfillNeedsObjectStore(t *testing.T) {
	e := objectsEnv(t, t.TempDir(), nil)
	if _, err := e.srv.BackfillArtifacts(context.Background()); err == nil {
		t.Fatal("backfill ran without an object store")
	}
}
