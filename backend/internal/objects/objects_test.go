// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package objects_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"interim-registers/internal/objects"
	"interim-registers/internal/objects/objectstest"
)

func sha(b []byte) string { return objects.SHA256Hex(b) }

func put(t *testing.T, s objects.Store, key string, b []byte) error {
	t.Helper()
	return s.Put(context.Background(), key, bytes.NewReader(b), int64(len(b)), sha(b), "application/pdf")
}

func read(t *testing.T, s objects.Store, key string) ([]byte, objects.Meta, error) {
	t.Helper()
	rc, m, err := s.Open(context.Background(), key)
	if err != nil {
		return nil, m, err
	}
	defer rc.Close()
	b, err := io.ReadAll(rc)
	return b, m, err
}

// conformance runs the Store contract against one implementation.
func conformance(t *testing.T, s objects.Store) {
	ctx := context.Background()
	k := "tenant/org_a/bundles/bdl_1/1.pdf"
	data := []byte("%PDF-1.7 first")
	if err := put(t, s, k, data); err != nil {
		t.Fatalf("put: %v", err)
	}
	got, m, err := read(t, s, k)
	if err != nil || !bytes.Equal(got, data) || m.SHA256 != sha(data) || m.Size != int64(len(data)) || m.ContentType != "application/pdf" {
		t.Fatalf("open: %q %+v %v", got, m, err)
	}
	if st, err := s.Stat(ctx, k); err != nil || st.SHA256 != sha(data) || st.Size != int64(len(data)) {
		t.Fatalf("stat: %+v %v", st, err)
	}
	// Conditional: a second Put on the key fails and keeps the first bytes.
	if err := put(t, s, k, []byte("other")); !errors.Is(err, objects.ErrExists) {
		t.Fatalf("second put: want ErrExists, got %v", err)
	}
	if got, _, _ := read(t, s, k); !bytes.Equal(got, data) {
		t.Fatalf("conditional put overwrote: %q", got)
	}
	// Replace overwrites.
	nb := []byte("replaced")
	if err := s.Replace(ctx, k, bytes.NewReader(nb), int64(len(nb)), sha(nb), "text/plain"); err != nil {
		t.Fatal(err)
	}
	if got, m, _ := read(t, s, k); !bytes.Equal(got, nb) || m.SHA256 != sha(nb) {
		t.Fatalf("replace: %q %+v", got, m)
	}
	// A wrong declared sha256 is refused and stores nothing.
	bad := "tenant/org_a/bundles/bdl_1/2.pdf"
	if err := s.Put(ctx, bad, bytes.NewReader(data), int64(len(data)), sha([]byte("x")), ""); err == nil {
		t.Fatal("bad sha accepted")
	}
	if _, err := s.Stat(ctx, bad); !errors.Is(err, objects.ErrNotFound) {
		t.Fatalf("bad sha left an object: %v", err)
	}
	// Missing keys.
	if _, _, err := s.Open(ctx, "tenant/org_a/missing.pdf"); !errors.Is(err, objects.ErrNotFound) {
		t.Fatalf("missing open: %v", err)
	}
	// Invalid keys are refused before any I/O.
	for _, ik := range []string{"", "/abs", "tenant/../x", "tenant//x", "a/./b", "a/b/", "a b"} {
		if err := put(t, s, ik, data); !errors.Is(err, objects.ErrInvalidKey) {
			t.Fatalf("key %q: want ErrInvalidKey, got %v", ik, err)
		}
	}
	// List with prefix, across pages, in order.
	for _, x := range []string{"tenant/org_a/bundles/bdl_2/1.pdf", "tenant/org_a/bundles/bdl_2/2.pdf", "tenant/org_a/bundles/bdl_2.zip", "tenant/org_b/bundles/bdl_9/1.pdf"} {
		if err := put(t, s, x, []byte(x)); err != nil {
			t.Fatal(err)
		}
	}
	var keys []string
	for m, err := range s.List(ctx, "tenant/org_a/") {
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, m.Key)
	}
	want := "tenant/org_a/bundles/bdl_1/1.pdf,tenant/org_a/bundles/bdl_2.zip,tenant/org_a/bundles/bdl_2/1.pdf,tenant/org_a/bundles/bdl_2/2.pdf"
	if strings.Join(keys, ",") != want {
		t.Fatalf("list org_a:\n got %v\nwant %s", keys, want)
	}
	keys = nil
	for m, err := range s.List(ctx, "tenant/org_a/bundles/bdl_2/") {
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, m.Key)
	}
	if len(keys) != 2 {
		t.Fatalf("list bdl_2/: %v", keys)
	}
	// Delete is idempotent.
	if err := s.Delete(ctx, k); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, k); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Stat(ctx, k); !errors.Is(err, objects.ErrNotFound) {
		t.Fatalf("after delete: %v", err)
	}
	// Racing conditional writers: exactly one wins.
	race := "tenant/org_a/bundles/bdl_3.zip"
	var wg sync.WaitGroup
	var mu sync.Mutex
	wins := 0
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			b := []byte{byte(i)}
			if err := s.Put(ctx, race, bytes.NewReader(b), 1, sha(b), ""); err == nil {
				mu.Lock()
				wins++
				mu.Unlock()
			} else if !errors.Is(err, objects.ErrExists) {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	if wins != 1 {
		t.Fatalf("racing conditional puts: %d winners", wins)
	}
}

func TestFSStoreConformance(t *testing.T) {
	s, err := objects.NewFSStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	conformance(t, s)
}

func TestS3StoreConformanceFake(t *testing.T) {
	f := objectstest.NewFakeS3("records-test", "test-access")
	defer f.Close()
	s, err := objects.NewS3Store(objects.S3Config{Endpoint: f.URL, Bucket: "records-test", Region: "auto", AccessKey: "test-access", SecretKey: "test-only-not-secret", PathStyle: true})
	if err != nil {
		t.Fatal(err)
	}
	conformance(t, s)
}

// TestS3StoreMinIO runs the contract against a real S3 server (MinIO, R2 or
// AWS). It needs RECORDS_TEST_S3_ENDPOINT, _BUCKET (existing, empty),
// _ACCESS_KEY_ID and _SECRET_ACCESS_KEY; otherwise it skips.
func TestS3StoreMinIO(t *testing.T) {
	ep := os.Getenv("RECORDS_TEST_S3_ENDPOINT")
	if ep == "" {
		t.Skip("RECORDS_TEST_S3_ENDPOINT not set")
	}
	s, err := objects.NewS3Store(objects.S3Config{Endpoint: ep, Bucket: os.Getenv("RECORDS_TEST_S3_BUCKET"), Region: "us-east-1",
		AccessKey: os.Getenv("RECORDS_TEST_S3_ACCESS_KEY_ID"), SecretKey: os.Getenv("RECORDS_TEST_S3_SECRET_ACCESS_KEY"), PathStyle: true,
		Prefix: "run-" + time.Now().Format("150405.000000") + "/"})
	if err != nil {
		t.Fatal(err)
	}
	conformance(t, s)
	// A wrong secret is rejected by the real server (signature check).
	bad, _ := objects.NewS3Store(objects.S3Config{Endpoint: ep, Bucket: os.Getenv("RECORDS_TEST_S3_BUCKET"), Region: "us-east-1",
		AccessKey: os.Getenv("RECORDS_TEST_S3_ACCESS_KEY_ID"), SecretKey: "wrong-wrong-wrong", PathStyle: true})
	if _, err := bad.Stat(context.Background(), "tenant/x/y"); err == nil || errors.Is(err, objects.ErrNotFound) {
		t.Fatalf("wrong secret not rejected: %v", err)
	}
}

func TestTenantKeys(t *testing.T) {
	k, err := objects.TenantKey("org_a", "bundles/bdl_1/1.pdf")
	if err != nil || k != "tenant/org_a/bundles/bdl_1/1.pdf" {
		t.Fatal(k, err)
	}
	for _, c := range [][2]string{{"", "x"}, {"org/a", "x"}, {"..", "x"}, {"org_a", "../org_b/x"}, {"org_a", "/x"}, {"org_a", ""}} {
		if _, err := objects.TenantKey(c[0], c[1]); !errors.Is(err, objects.ErrInvalidKey) {
			t.Fatalf("%q/%q accepted", c[0], c[1])
		}
	}
	if !objects.KeyInTenant("tenant/org_a/x", "org_a") || objects.KeyInTenant("tenant/org_ab/x", "org_a") || objects.KeyInTenant("tenant/org_b/x", "org_a") {
		t.Fatal("KeyInTenant")
	}
}

func TestFromEnv(t *testing.T) {
	env := func(m map[string]string) func(string) string { return func(k string) string { return m[k] } }
	if s, err := objects.FromEnv(env(nil)); s != nil || err != nil {
		t.Fatalf("unset: %v %v", s, err)
	}
	if _, err := objects.FromEnv(env(map[string]string{"RECORDS_OBJECT_STORE": "fs", "RECORDS_OBJECT_STORE_DIR": "rel"})); err == nil {
		t.Fatal("relative dir accepted")
	}
	if s, err := objects.FromEnv(env(map[string]string{"RECORDS_OBJECT_STORE": "fs", "RECORDS_OBJECT_STORE_DIR": t.TempDir()})); err != nil || s == nil {
		t.Fatal(err)
	}
	base := map[string]string{"RECORDS_OBJECT_STORE": "s3", "RECORDS_S3_ENDPOINT": "https://acct.r2.cloudflarestorage.com", "RECORDS_S3_BUCKET": "b",
		"RECORDS_S3_REGION": "auto", "RECORDS_S3_ACCESS_KEY_ID": "id1"}
	_, err := objects.FromEnv(env(base))
	if err == nil || !strings.Contains(err.Error(), "RECORDS_S3_SECRET_ACCESS_KEY") {
		t.Fatalf("missing secret: %v", err)
	}
	p := t.TempDir() + "/sk"
	os.WriteFile(p, []byte("file-held-value\n"), 0o600)
	base["RECORDS_S3_SECRET_ACCESS_KEY_FILE"] = p
	s, err := objects.FromEnv(env(base))
	if err != nil {
		t.Fatal(err)
	}
	if str := s.(interface{ String() string }).String(); strings.Contains(str, "file-held-value") || strings.Contains(str, "id1") {
		t.Fatal("String leaks credentials")
	}
	base["RECORDS_S3_ENDPOINT"] = "http://example.com"
	if _, err := objects.FromEnv(env(base)); err == nil {
		t.Fatal("plain http to a remote host accepted")
	}
	base["RECORDS_S3_ENDPOINT"] = "http://127.0.0.1:9000"
	if _, err := objects.FromEnv(env(base)); err != nil {
		t.Fatal(err)
	}
	base["RECORDS_OBJECT_STORE"] = "gcs"
	if _, err := objects.FromEnv(env(base)); err == nil {
		t.Fatal("unknown mode accepted")
	}
}

// The signer must match the AWS documented example (S3 SigV4, "GET Object").
func TestSigV4AWSExample(t *testing.T) {
	ak := "AKIA" + "IOSFODNN7EXAMPLE"
	sk := "wJalrXUtnFEMI/K7MDENG" + "/bPxRfiCYEXAMPLEKEY"
	u, _ := url.Parse("https://examplebucket.s3.amazonaws.com/test.txt")
	req, _ := http.NewRequest("GET", u.String(), nil)
	req.Header.Set("Range", "bytes=0-9")
	objects.SignV4ForTest(req, u, "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855", ak, sk, "us-east-1", time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC))
	want := "Signature=f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41"
	if got := req.Header.Get("Authorization"); !strings.HasSuffix(got, want) || !strings.Contains(got, "SignedHeaders=host;range;x-amz-content-sha256;x-amz-date") {
		t.Fatalf("authorization:\n%s", got)
	}
}
