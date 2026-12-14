// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package objects

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"iter"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// FSStore keeps each object as <root>/<key> with a sidecar
// <root>/<key>.meta.json holding its sha256 and content type. Writes go to a
// temp file that is fsynced, checked against the declared sha256 and then
// published: a conditional Put publishes with link(2), which fails when the
// key exists, so two writers racing on one key cannot both win.
type FSStore struct{ root string }

// NewFSStore returns a store rooted at dir (created if missing).
func NewFSStore(dir string) (*FSStore, error) {
	if dir == "" {
		return nil, errors.New("objects: fs store needs a directory")
	}
	dir = filepath.Clean(dir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	return &FSStore{root: dir}, nil
}

const metaSuffix = ".meta.json"

type fsMeta struct {
	SHA256      string `json:"sha256"`
	ContentType string `json:"content_type,omitempty"`
}

func (s *FSStore) path(key string) (string, error) {
	if !ValidKey(key) || strings.HasSuffix(key, metaSuffix) {
		return "", fmt.Errorf("%w: %q", ErrInvalidKey, key)
	}
	return filepath.Join(s.root, filepath.FromSlash(key)), nil
}

func (s *FSStore) Put(ctx context.Context, key string, r io.Reader, size int64, sha, ct string) error {
	return s.put(ctx, key, r, size, sha, ct, false)
}

func (s *FSStore) Replace(ctx context.Context, key string, r io.Reader, size int64, sha, ct string) error {
	return s.put(ctx, key, r, size, sha, ct, true)
}

func (s *FSStore) put(ctx context.Context, key string, r io.Reader, size int64, sha, ct string, overwrite bool) error {
	if err := checkPutArgs(key, size, sha); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	p, err := s.path(key)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	if !overwrite {
		if _, err := os.Lstat(p); err == nil {
			return ErrExists
		}
	}
	tmp, err := writeTemp(filepath.Dir(p), r, size, sha)
	if err != nil {
		return err
	}
	defer os.Remove(tmp)
	mb, _ := json.Marshal(fsMeta{SHA256: sha, ContentType: ct})
	mtmp, err := writeTemp(filepath.Dir(p), strings.NewReader(string(mb)), int64(len(mb)), SHA256Hex(mb))
	if err != nil {
		return err
	}
	defer os.Remove(mtmp)
	if overwrite {
		// Sidecar first: a reader that sees the new bytes also sees their sha.
		if err := os.Rename(mtmp, p+metaSuffix); err != nil {
			return err
		}
		if err := os.Rename(tmp, p); err != nil {
			return err
		}
		return syncDir(filepath.Dir(p))
	}
	if err := os.Link(tmp, p); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return ErrExists
		}
		return err
	}
	if err := os.Rename(mtmp, p+metaSuffix); err != nil {
		_ = os.Remove(p)
		return err
	}
	return syncDir(filepath.Dir(p))
}

// writeTemp copies exactly size bytes of r into a fresh temp file in dir and
// checks their sha256; it returns the temp file's path.
func writeTemp(dir string, r io.Reader, size int64, sha string) (string, error) {
	f, err := os.CreateTemp(dir, ".tmp-obj-*")
	if err != nil {
		return "", err
	}
	name := f.Name()
	ok := false
	defer func() {
		if !ok {
			f.Close()
			os.Remove(name)
		}
	}()
	if err := f.Chmod(0o600); err != nil {
		return "", err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(f, h), io.LimitReader(r, size+1))
	if err != nil {
		return "", err
	}
	if n != size {
		return "", fmt.Errorf("objects: got %d bytes, declared %d", n, size)
	}
	if hex.EncodeToString(h.Sum(nil)) != sha {
		return "", ErrChecksum
	}
	if err := f.Sync(); err != nil {
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	ok = true
	return name, nil
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer d.Close()
	_ = d.Sync()
	return nil
}

func (s *FSStore) Stat(ctx context.Context, key string) (Meta, error) {
	p, err := s.path(key)
	if err != nil {
		return Meta{}, err
	}
	return s.stat(key, p)
}

func (s *FSStore) stat(key, p string) (Meta, error) {
	fi, err := os.Stat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return Meta{}, ErrNotFound
	}
	if err != nil {
		return Meta{}, err
	}
	if !fi.Mode().IsRegular() {
		return Meta{}, ErrNotFound
	}
	m := Meta{Key: key, Size: fi.Size(), Created: fi.ModTime().UTC()}
	if b, err := os.ReadFile(p + metaSuffix); err == nil {
		var fm fsMeta
		if json.Unmarshal(b, &fm) == nil {
			m.SHA256, m.ContentType = fm.SHA256, fm.ContentType
		}
	}
	return m, nil
}

func (s *FSStore) Open(ctx context.Context, key string) (io.ReadCloser, Meta, error) {
	p, err := s.path(key)
	if err != nil {
		return nil, Meta{}, err
	}
	m, err := s.stat(key, p)
	if err != nil {
		return nil, Meta{}, err
	}
	f, err := os.Open(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, Meta{}, ErrNotFound
	}
	if err != nil {
		return nil, Meta{}, err
	}
	return f, m, nil
}

func (s *FSStore) Delete(ctx context.Context, key string) error {
	p, err := s.path(key)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.Remove(p + metaSuffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (s *FSStore) List(ctx context.Context, prefix string) iter.Seq2[Meta, error] {
	return func(yield func(Meta, error) bool) {
		if !validPrefix(prefix) && !ValidKey(prefix) {
			yield(Meta{}, fmt.Errorf("%w: prefix %q", ErrInvalidKey, prefix))
			return
		}
		// Walk the deepest directory the prefix names, then filter.
		base := s.root
		if i := strings.LastIndex(prefix, "/"); i >= 0 {
			base = filepath.Join(s.root, filepath.FromSlash(prefix[:i]))
		}
		var keys []string
		err := filepath.WalkDir(base, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				if errors.Is(err, fs.ErrNotExist) {
					return nil
				}
				return err
			}
			if d.IsDir() || strings.HasSuffix(p, metaSuffix) || strings.HasPrefix(d.Name(), ".tmp-") {
				return nil
			}
			rel, err := filepath.Rel(s.root, p)
			if err != nil {
				return err
			}
			k := filepath.ToSlash(rel)
			if strings.HasPrefix(k, prefix) && ValidKey(k) {
				keys = append(keys, k)
			}
			return nil
		})
		if err != nil {
			yield(Meta{}, err)
			return
		}
		sort.Strings(keys)
		for _, k := range keys {
			if err := ctx.Err(); err != nil {
				yield(Meta{}, err)
				return
			}
			m, err := s.stat(k, filepath.Join(s.root, filepath.FromSlash(k)))
			if errors.Is(err, ErrNotFound) {
				continue // deleted while listing
			}
			if !yield(m, err) || err != nil {
				return
			}
		}
	}
}
