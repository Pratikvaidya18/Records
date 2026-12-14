// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package objects

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// FromEnv builds the configured store, or returns nil when
// RECORDS_OBJECT_STORE is unset (artefacts then stay in DataDir as before).
//
//	RECORDS_OBJECT_STORE           "" | fs | s3
//	RECORDS_OBJECT_STORE_DIR       fs: absolute directory (e.g. a shared volume)
//	RECORDS_S3_ENDPOINT            s3: https origin (http only for loopback)
//	RECORDS_S3_BUCKET, RECORDS_S3_REGION ("auto" for R2; default us-east-1)
//	RECORDS_S3_ACCESS_KEY_ID[_FILE], RECORDS_S3_SECRET_ACCESS_KEY[_FILE]
//	RECORDS_S3_PATH_STYLE          true|false (default: false for amazonaws.com, else true)
//	RECORDS_S3_SSE                 "" | AES256 | aws:kms
//	RECORDS_S3_PREFIX              optional key prefix ending in "/"
//
// Errors never contain credential values.
func FromEnv(getenv func(string) string) (Store, error) {
	switch mode := strings.TrimSpace(getenv("RECORDS_OBJECT_STORE")); mode {
	case "":
		return nil, nil
	case "fs":
		dir := strings.TrimSpace(getenv("RECORDS_OBJECT_STORE_DIR"))
		if dir == "" || !filepath.IsAbs(dir) {
			return nil, fmt.Errorf("RECORDS_OBJECT_STORE=fs needs an absolute RECORDS_OBJECT_STORE_DIR")
		}
		return NewFSStore(dir)
	case "s3":
		ak, err := secretEnv(getenv, "RECORDS_S3_ACCESS_KEY_ID")
		if err != nil {
			return nil, err
		}
		sk, err := secretEnv(getenv, "RECORDS_S3_SECRET_ACCESS_KEY")
		if err != nil {
			return nil, err
		}
		cfg := S3Config{
			Endpoint:  strings.TrimSpace(getenv("RECORDS_S3_ENDPOINT")),
			Bucket:    strings.TrimSpace(getenv("RECORDS_S3_BUCKET")),
			Region:    strings.TrimSpace(getenv("RECORDS_S3_REGION")),
			AccessKey: ak, SecretKey: sk,
			SSE:    strings.TrimSpace(getenv("RECORDS_S3_SSE")),
			Prefix: strings.TrimSpace(getenv("RECORDS_S3_PREFIX")),
		}
		u, err := url.Parse(cfg.Endpoint)
		if err != nil || u.Host == "" {
			return nil, fmt.Errorf("RECORDS_S3_ENDPOINT must be an http(s) origin")
		}
		if u.Scheme == "http" && !loopback(u.Hostname()) {
			return nil, fmt.Errorf("RECORDS_S3_ENDPOINT must use https unless it is a loopback address")
		}
		switch v := strings.TrimSpace(getenv("RECORDS_S3_PATH_STYLE")); v {
		case "":
			cfg.PathStyle = !strings.HasSuffix(u.Hostname(), "amazonaws.com")
		case "true":
			cfg.PathStyle = true
		case "false":
		default:
			return nil, fmt.Errorf("RECORDS_S3_PATH_STYLE must be true or false")
		}
		switch cfg.SSE {
		case "", "AES256", "aws:kms":
		default:
			return nil, fmt.Errorf("RECORDS_S3_SSE must be empty, AES256 or aws:kms")
		}
		return NewS3Store(cfg)
	default:
		return nil, fmt.Errorf("RECORDS_OBJECT_STORE must be empty, fs or s3, not %q", mode)
	}
}

func loopback(h string) bool {
	if h == "localhost" {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

// secretEnv reads NAME, or the file named by NAME_FILE (preferred for
// deployments: the value stays out of the process environment listing).
func secretEnv(getenv func(string) string, name string) (string, error) {
	if p := strings.TrimSpace(getenv(name + "_FILE")); p != "" {
		b, err := os.ReadFile(p)
		if err != nil {
			return "", fmt.Errorf("%s_FILE could not be read", name)
		}
		if v := strings.TrimSpace(string(b)); v != "" {
			return v, nil
		}
		return "", fmt.Errorf("%s_FILE is empty", name)
	}
	if v := strings.TrimSpace(getenv(name)); v != "" {
		return v, nil
	}
	return "", fmt.Errorf("RECORDS_OBJECT_STORE=s3 needs %s or %s_FILE", name, name)
}
