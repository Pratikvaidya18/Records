// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Package objects stores binary artefacts (bundle PDFs and ZIPs, return
// files, notice packs) by key, so that every backend replica can read what
// any other replica wrote.
//
// Two implementations sit behind Store:
//   - fsStore keeps each object as a file under a root directory (dev, tests,
//     or a shared volume);
//   - s3Store speaks the S3 REST API with AWS Signature V4, which covers AWS
//     S3, Cloudflare R2 and MinIO.
//
// Keys are tenant-prefixed: "tenant/<org>/<name>". TenantKey builds them and
// refuses anything that could escape the prefix; callers that hold a key
// check it with KeyInTenant before acting on it.
package objects

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"iter"
	"regexp"
	"strings"
	"time"
)

var (
	// ErrNotFound: no object under the key.
	ErrNotFound = errors.New("objects: not found")
	// ErrExists: a conditional Put found an object already under the key.
	ErrExists = errors.New("objects: already exists")
	// ErrInvalidKey: the key or tenant failed validation.
	ErrInvalidKey = errors.New("objects: invalid key")
	// ErrChecksum: the bytes did not match the declared sha256.
	ErrChecksum = errors.New("objects: sha256 mismatch")
)

// Meta describes a stored object. SHA256 is lowercase hex; List may leave it
// empty (S3 listings do not carry user metadata), Stat and Open fill it.
type Meta struct {
	Key         string
	Size        int64
	SHA256      string
	ContentType string
	Created     time.Time
}

// Store is the object storage port.
type Store interface {
	// Put stores r (exactly size bytes whose sha256 is the given hex) under
	// key only if nothing is stored there yet; otherwise ErrExists. The
	// bytes are verified against sha256 (ErrChecksum) before the object
	// becomes visible.
	Put(ctx context.Context, key string, r io.Reader, size int64, sha256hex, contentType string) error
	// Replace stores like Put but overwrites an existing object. It is for
	// the few mutable pointers (a return's latest.json) and for re-renders.
	Replace(ctx context.Context, key string, r io.Reader, size int64, sha256hex, contentType string) error
	// Open streams the object. The caller closes the reader.
	Open(ctx context.Context, key string) (io.ReadCloser, Meta, error)
	// Stat returns the object's metadata without its bytes.
	Stat(ctx context.Context, key string) (Meta, error)
	// Delete removes the object; a missing object is not an error.
	Delete(ctx context.Context, key string) error
	// List yields every object whose key starts with prefix, in key order.
	List(ctx context.Context, prefix string) iter.Seq2[Meta, error]
}

const maxKeyLen = 900

var (
	orgRe     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
	segmentRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,127}$`)
	sha256Re  = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// ValidKey reports whether key is a well-formed object key: slash-separated
// segments of [A-Za-z0-9._-] that start with an alphanumeric (so no "." or
// ".." segment, no empty segment, no leading or trailing slash).
func ValidKey(key string) bool {
	if key == "" || len(key) > maxKeyLen {
		return false
	}
	for _, seg := range strings.Split(key, "/") {
		if !segmentRe.MatchString(seg) {
			return false
		}
	}
	return true
}

// validPrefix accepts "" or a key-shaped prefix ending in "/".
func validPrefix(p string) bool {
	if p == "" {
		return true
	}
	return strings.HasSuffix(p, "/") && ValidKey(strings.TrimSuffix(p, "/"))
}

// TenantKey returns "tenant/<org>/<name>" after validating org and name.
func TenantKey(org, name string) (string, error) {
	if !orgRe.MatchString(org) {
		return "", fmt.Errorf("%w: tenant %q", ErrInvalidKey, org)
	}
	k := "tenant/" + org + "/" + name
	if !ValidKey(k) {
		return "", fmt.Errorf("%w: %q", ErrInvalidKey, name)
	}
	return k, nil
}

// TenantPrefix returns "tenant/<org>/".
func TenantPrefix(org string) (string, error) {
	if !orgRe.MatchString(org) {
		return "", fmt.Errorf("%w: tenant %q", ErrInvalidKey, org)
	}
	return "tenant/" + org + "/", nil
}

// KeyInTenant reports whether key lies under org's tenant prefix.
func KeyInTenant(key, org string) bool {
	p, err := TenantPrefix(org)
	return err == nil && ValidKey(key) && strings.HasPrefix(key, p)
}

// SHA256Hex is the lowercase hex sha256 of b.
func SHA256Hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func checkPutArgs(key string, size int64, sha string) error {
	if !ValidKey(key) {
		return fmt.Errorf("%w: %q", ErrInvalidKey, key)
	}
	if size < 0 {
		return fmt.Errorf("objects: negative size for %q", key)
	}
	if !sha256Re.MatchString(sha) {
		return fmt.Errorf("objects: sha256 for %q must be 64 lowercase hex characters", key)
	}
	return nil
}
