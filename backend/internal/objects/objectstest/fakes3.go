// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Package objectstest provides an in-process fake of the S3 REST subset that
// objects.S3Store uses (path-style PUT with If-None-Match, GET, HEAD, DELETE,
// ListObjectsV2), for tests that cannot reach a real MinIO.
package objectstest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

type object struct {
	data []byte
	hdr  http.Header
	mod  time.Time
}

// FakeS3 is one bucket behind an httptest server.
type FakeS3 struct {
	*httptest.Server
	Bucket, AccessKey string
	mu                sync.Mutex
	objs              map[string]object
	Requests          int
}

// NewFakeS3 starts the server; call Close when done.
func NewFakeS3(bucket, accessKey string) *FakeS3 {
	f := &FakeS3{Bucket: bucket, AccessKey: accessKey, objs: map[string]object{}}
	f.Server = httptest.NewServer(http.HandlerFunc(f.serve))
	return f
}

// Keys lists the stored keys.
func (f *FakeS3) Keys() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var ks []string
	for k := range f.objs {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// Corrupt overwrites an object's bytes without updating its metadata.
func (f *FakeS3) Corrupt(key string, data []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	o := f.objs[key]
	o.data = data
	f.objs[key] = o
}

func fail(w http.ResponseWriter, code int, s3code string) {
	w.WriteHeader(code)
	fmt.Fprintf(w, "<Error><Code>%s</Code></Error>", s3code)
}

func (f *FakeS3) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	f.Requests++
	f.mu.Unlock()
	auth := r.Header.Get("Authorization")
	if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential="+f.AccessKey+"/") || !strings.Contains(auth, "Signature=") || r.Header.Get("X-Amz-Date") == "" {
		fail(w, 403, "AccessDenied")
		return
	}
	path := strings.TrimPrefix(r.URL.Path, "/")
	bucket, key, _ := strings.Cut(path, "/")
	if bucket != f.Bucket {
		fail(w, 404, "NoSuchBucket")
		return
	}
	if key == "" && r.Method == http.MethodGet {
		f.list(w, r)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	switch r.Method {
	case http.MethodPut:
		b, _ := io.ReadAll(r.Body)
		s := sha256.Sum256(b)
		if hex.EncodeToString(s[:]) != r.Header.Get("X-Amz-Content-Sha256") {
			fail(w, 400, "XAmzContentSHA256Mismatch")
			return
		}
		if _, ok := f.objs[key]; ok && r.Header.Get("If-None-Match") == "*" {
			fail(w, 412, "PreconditionFailed")
			return
		}
		h := http.Header{}
		h.Set("Content-Type", r.Header.Get("Content-Type"))
		h.Set("X-Amz-Meta-Sha256", r.Header.Get("X-Amz-Meta-Sha256"))
		f.objs[key] = object{data: b, hdr: h, mod: time.Now().UTC()}
		w.WriteHeader(200)
	case http.MethodGet, http.MethodHead:
		o, ok := f.objs[key]
		if !ok {
			fail(w, 404, "NoSuchKey")
			return
		}
		for k, v := range o.hdr {
			w.Header()[k] = v
		}
		w.Header().Set("Content-Length", strconv.Itoa(len(o.data)))
		w.Header().Set("Last-Modified", o.mod.Format(http.TimeFormat))
		w.WriteHeader(200)
		if r.Method == http.MethodGet {
			w.Write(o.data)
		}
	case http.MethodDelete:
		delete(f.objs, key)
		w.WriteHeader(204)
	default:
		fail(w, 405, "MethodNotAllowed")
	}
}

type listXML struct {
	XMLName               xml.Name `xml:"ListBucketResult"`
	IsTruncated           bool
	NextContinuationToken string `xml:",omitempty"`
	Contents              []contentXML
}

type contentXML struct {
	Key          string
	Size         int
	LastModified string
}

// list pages two keys at a time so that continuation is exercised.
func (f *FakeS3) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	prefix, after := q.Get("prefix"), q.Get("continuation-token")
	f.mu.Lock()
	var ks []string
	for k := range f.objs {
		if strings.HasPrefix(k, prefix) && k > after {
			ks = append(ks, k)
		}
	}
	sort.Strings(ks)
	out := listXML{}
	for i, k := range ks {
		if i == 2 {
			out.IsTruncated, out.NextContinuationToken = true, ks[1]
			break
		}
		o := f.objs[k]
		out.Contents = append(out.Contents, contentXML{Key: k, Size: len(o.data), LastModified: o.mod.Format(time.RFC3339)})
	}
	f.mu.Unlock()
	w.Header().Set("Content-Type", "application/xml")
	xml.NewEncoder(w).Encode(out)
}
