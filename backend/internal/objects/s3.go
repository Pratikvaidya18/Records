// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package objects

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"iter"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

// S3Config configures an S3-compatible store (AWS S3, Cloudflare R2, MinIO).
type S3Config struct {
	Endpoint  string // https://s3.<region>.amazonaws.com, https://<acct>.r2.cloudflarestorage.com, http://127.0.0.1:9000
	Bucket    string
	Region    string // "auto" for R2
	AccessKey string
	SecretKey string
	PathStyle bool   // bucket in the path (MinIO, R2) instead of the host name
	SSE       string // "", "AES256" or "aws:kms": x-amz-server-side-encryption on writes
	Prefix    string // optional key prefix inside the bucket, e.g. "staging/"
	Client    *http.Client
}

// String never includes the credentials.
func (c S3Config) String() string {
	return fmt.Sprintf("s3(endpoint=%s bucket=%s region=%s path_style=%t prefix=%q)", c.Endpoint, c.Bucket, c.Region, c.PathStyle, c.Prefix)
}

// S3Store implements Store over the S3 REST API with AWS Signature V4 using
// only the standard library. Every request is signed with the payload's
// sha256 (x-amz-content-sha256), so the service rejects a body that does not
// match the declared hash; the hash is also kept as x-amz-meta-sha256.
// Conditional writes use If-None-Match: *.
type S3Store struct {
	cfg  S3Config
	base *url.URL
	now  func() time.Time
}

// NewS3Store validates cfg and returns the store. It makes no request.
func NewS3Store(cfg S3Config) (*S3Store, error) {
	if cfg.Endpoint == "" || cfg.Bucket == "" || cfg.AccessKey == "" || cfg.SecretKey == "" {
		return nil, errors.New("objects: s3 store needs endpoint, bucket, access key and secret")
	}
	u, err := url.Parse(strings.TrimRight(cfg.Endpoint, "/"))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" || (u.Path != "" && u.Path != "/") {
		return nil, fmt.Errorf("objects: s3 endpoint must be an http(s) origin, got %q", cfg.Endpoint)
	}
	if cfg.Region == "" {
		cfg.Region = "us-east-1"
	}
	if cfg.Prefix != "" && !validPrefix(cfg.Prefix) {
		return nil, fmt.Errorf("objects: s3 prefix %q must be key-shaped and end in /", cfg.Prefix)
	}
	if cfg.Client == nil {
		cfg.Client = &http.Client{Timeout: 5 * time.Minute}
	}
	u.Path = ""
	return &S3Store{cfg: cfg, base: u, now: time.Now}, nil
}

func (s *S3Store) String() string { return s.cfg.String() }

func (s *S3Store) objectURL(key string, q url.Values) *url.URL {
	u := *s.base
	path := "/"
	if key != "" {
		path += s.cfg.Prefix + key
	}
	if s.cfg.PathStyle {
		u.Path = "/" + s.cfg.Bucket + path
	} else {
		u.Host = s.cfg.Bucket + "." + u.Host
		u.Path = path
	}
	u.RawQuery = canonicalQuery(q)
	return &u
}

const emptySHA = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"

// do signs and sends one request. body may be nil; it must be re-readable
// (bytes.Reader) to be retried.
func (s *S3Store) do(ctx context.Context, method, key string, q url.Values, hdr http.Header, body io.ReadSeeker, payloadSHA string) (*http.Response, error) {
	if payloadSHA == "" {
		payloadSHA = emptySHA
	}
	var last error
	for attempt := 0; attempt < 3; attempt++ {
		if attempt > 0 {
			if body != nil {
				if _, err := body.Seek(0, io.SeekStart); err != nil {
					return nil, err
				}
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(time.Duration(attempt*attempt) * 200 * time.Millisecond):
			}
		}
		u := s.objectURL(key, q)
		var rb io.Reader
		if body != nil {
			rb = body
		}
		req, err := http.NewRequestWithContext(ctx, method, u.String(), rb)
		if err != nil {
			return nil, err
		}
		for k, v := range hdr {
			req.Header[k] = v
		}
		if body != nil {
			n, _ := body.Seek(0, io.SeekEnd)
			body.Seek(0, io.SeekStart)
			req.ContentLength = n
		}
		signV4(req, u, payloadSHA, s.cfg.AccessKey, s.cfg.SecretKey, s.cfg.Region, s.now().UTC())
		resp, err := s.cfg.Client.Do(req)
		if err != nil {
			last = err
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			continue
		}
		if resp.StatusCode >= 500 || resp.StatusCode == 429 {
			last = s3Error(resp)
			continue
		}
		return resp, nil
	}
	return nil, last
}

type s3ErrBody struct {
	Code string `xml:"Code"`
}

// s3Error drains resp and describes it without echoing request details.
func s3Error(resp *http.Response) error {
	defer resp.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	var e s3ErrBody
	_ = xml.Unmarshal(b, &e)
	if e.Code == "" {
		e.Code = http.StatusText(resp.StatusCode)
	}
	return fmt.Errorf("objects: s3 %s %d %s", resp.Request.Method, resp.StatusCode, e.Code)
}

func (s *S3Store) Put(ctx context.Context, key string, r io.Reader, size int64, sha, ct string) error {
	return s.put(ctx, key, r, size, sha, ct, false)
}

func (s *S3Store) Replace(ctx context.Context, key string, r io.Reader, size int64, sha, ct string) error {
	return s.put(ctx, key, r, size, sha, ct, true)
}

func (s *S3Store) put(ctx context.Context, key string, r io.Reader, size int64, sha, ct string, overwrite bool) error {
	if err := checkPutArgs(key, size, sha); err != nil {
		return err
	}
	// Artefacts are bounded (a bundle ZIP is a few MB), so buffer them: the
	// hash is checked before anything is sent and retries can re-read.
	data, err := io.ReadAll(io.LimitReader(r, size+1))
	if err != nil {
		return err
	}
	if int64(len(data)) != size {
		return fmt.Errorf("objects: got %d bytes, declared %d", len(data), size)
	}
	if SHA256Hex(data) != sha {
		return ErrChecksum
	}
	h := http.Header{}
	if ct == "" {
		ct = "application/octet-stream"
	}
	h.Set("Content-Type", ct)
	h.Set("X-Amz-Meta-Sha256", sha)
	if !overwrite {
		h.Set("If-None-Match", "*")
	}
	if s.cfg.SSE != "" {
		h.Set("X-Amz-Server-Side-Encryption", s.cfg.SSE)
	}
	resp, err := s.do(ctx, http.MethodPut, key, nil, h, bytes.NewReader(data), sha)
	if err != nil {
		return err
	}
	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated, http.StatusNoContent:
		resp.Body.Close()
		return nil
	case http.StatusPreconditionFailed, http.StatusConflict:
		resp.Body.Close()
		return ErrExists
	}
	return s3Error(resp)
}

func metaFrom(key string, h http.Header) Meta {
	m := Meta{Key: key, SHA256: strings.ToLower(h.Get("X-Amz-Meta-Sha256")), ContentType: h.Get("Content-Type")}
	m.Size, _ = strconv.ParseInt(h.Get("Content-Length"), 10, 64)
	if t, err := http.ParseTime(h.Get("Last-Modified")); err == nil {
		m.Created = t.UTC()
	}
	return m
}

func (s *S3Store) Stat(ctx context.Context, key string) (Meta, error) {
	if !ValidKey(key) {
		return Meta{}, fmt.Errorf("%w: %q", ErrInvalidKey, key)
	}
	resp, err := s.do(ctx, http.MethodHead, key, nil, nil, nil, "")
	if err != nil {
		return Meta{}, err
	}
	resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return Meta{}, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return Meta{}, fmt.Errorf("objects: s3 HEAD %d", resp.StatusCode)
	}
	return metaFrom(key, resp.Header), nil
}

func (s *S3Store) Open(ctx context.Context, key string) (io.ReadCloser, Meta, error) {
	if !ValidKey(key) {
		return nil, Meta{}, fmt.Errorf("%w: %q", ErrInvalidKey, key)
	}
	resp, err := s.do(ctx, http.MethodGet, key, nil, nil, nil, "")
	if err != nil {
		return nil, Meta{}, err
	}
	if resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		return nil, Meta{}, ErrNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return nil, Meta{}, s3Error(resp)
	}
	return resp.Body, metaFrom(key, resp.Header), nil
}

func (s *S3Store) Delete(ctx context.Context, key string) error {
	if !ValidKey(key) {
		return fmt.Errorf("%w: %q", ErrInvalidKey, key)
	}
	resp, err := s.do(ctx, http.MethodDelete, key, nil, nil, nil, "")
	if err != nil {
		return err
	}
	if resp.StatusCode == http.StatusNoContent || resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusNotFound {
		resp.Body.Close()
		return nil
	}
	return s3Error(resp)
}

type listResult struct {
	IsTruncated           bool   `xml:"IsTruncated"`
	NextContinuationToken string `xml:"NextContinuationToken"`
	Contents              []struct {
		Key          string `xml:"Key"`
		Size         int64  `xml:"Size"`
		LastModified string `xml:"LastModified"`
	} `xml:"Contents"`
}

func (s *S3Store) List(ctx context.Context, prefix string) iter.Seq2[Meta, error] {
	return func(yield func(Meta, error) bool) {
		if !validPrefix(prefix) && !ValidKey(prefix) {
			yield(Meta{}, fmt.Errorf("%w: prefix %q", ErrInvalidKey, prefix))
			return
		}
		cont := ""
		for {
			q := url.Values{"list-type": {"2"}, "prefix": {s.cfg.Prefix + prefix}}
			if cont != "" {
				q.Set("continuation-token", cont)
			}
			resp, err := s.do(ctx, http.MethodGet, "", q, nil, nil, "")
			if err != nil {
				yield(Meta{}, err)
				return
			}
			if resp.StatusCode != http.StatusOK {
				yield(Meta{}, s3Error(resp))
				return
			}
			var lr listResult
			err = xml.NewDecoder(io.LimitReader(resp.Body, 32<<20)).Decode(&lr)
			resp.Body.Close()
			if err != nil {
				yield(Meta{}, fmt.Errorf("objects: s3 list: %w", err))
				return
			}
			for _, c := range lr.Contents {
				k := strings.TrimPrefix(c.Key, s.cfg.Prefix)
				m := Meta{Key: k, Size: c.Size}
				if t, err := time.Parse(time.RFC3339, c.LastModified); err == nil {
					m.Created = t.UTC()
				}
				if !yield(m, nil) {
					return
				}
			}
			if !lr.IsTruncated || lr.NextContinuationToken == "" {
				return
			}
			cont = lr.NextContinuationToken
		}
	}
}

// ---------- Signature V4 ----------

func uriEncode(s string, keepSlash bool) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if ('A' <= c && c <= 'Z') || ('a' <= c && c <= 'z') || ('0' <= c && c <= '9') || c == '-' || c == '_' || c == '.' || c == '~' || (keepSlash && c == '/') {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func canonicalQuery(q url.Values) string {
	if len(q) == 0 {
		return ""
	}
	keys := make([]string, 0, len(q))
	for k := range q {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		vs := append([]string(nil), q[k]...)
		sort.Strings(vs)
		for _, v := range vs {
			parts = append(parts, uriEncode(k, false)+"="+uriEncode(v, false))
		}
	}
	return strings.Join(parts, "&")
}

func hmacSHA(key []byte, s string) []byte {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(s))
	return m.Sum(nil)
}

// signV4 adds x-amz-date, x-amz-content-sha256 and Authorization to req.
// Every header already on req, plus host, is signed.
func signV4(req *http.Request, u *url.URL, payloadSHA, ak, sk, region string, t time.Time) {
	amzDate := t.Format("20060102T150405Z")
	day := t.Format("20060102")
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", payloadSHA)
	hdrs := map[string]string{"host": u.Host}
	for k, v := range req.Header {
		hdrs[strings.ToLower(k)] = strings.Join(strings.Fields(strings.Join(v, ",")), " ")
	}
	names := make([]string, 0, len(hdrs))
	for k := range hdrs {
		names = append(names, k)
	}
	sort.Strings(names)
	var ch strings.Builder
	for _, k := range names {
		ch.WriteString(k + ":" + hdrs[k] + "\n")
	}
	signed := strings.Join(names, ";")
	path := u.EscapedPath()
	if p, err := url.PathUnescape(path); err == nil {
		path = uriEncode(p, true)
	}
	if path == "" {
		path = "/"
	}
	creq := strings.Join([]string{req.Method, path, u.RawQuery, ch.String(), signed, payloadSHA}, "\n")
	sum := sha256.Sum256([]byte(creq))
	scope := day + "/" + region + "/s3/aws4_request"
	sts := "AWS4-HMAC-SHA256\n" + amzDate + "\n" + scope + "\n" + hex.EncodeToString(sum[:])
	k := hmacSHA([]byte("AWS4"+sk), day)
	k = hmacSHA(k, region)
	k = hmacSHA(k, "s3")
	k = hmacSHA(k, "aws4_request")
	sig := hex.EncodeToString(hmacSHA(k, sts))
	req.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+ak+"/"+scope+", SignedHeaders="+signed+", Signature="+sig)
}
