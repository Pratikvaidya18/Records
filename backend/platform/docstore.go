// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Metadata documents. Every JSON state file under DATA_DIR (platform.json,
// alerts.json, connectors.json, per-org ledgers, job records, ...) is read
// and written through readDoc / writeDoc / appendDocLine with its usual
// path. When a server runs on PostgreSQL (RECORDS_STORE=postgres, see
// docstore_pg.go) the path's DATA_DIR root is registered here and those calls
// go to the database instead of the filesystem; otherwise they are the
// original atomic file operations. Binary files (PDF, XLSX, ZIP, uploaded
// evidence) never go through this layer: they stay in the byte store
// (filesystem under DATA_DIR).

import (
	"bufio"
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

// docStore persists named metadata documents. Names are slash paths relative
// to the DATA_DIR they belong to. A missing document reads as fs.ErrNotExist.
type docStore interface {
	ReadDoc(name string) ([]byte, error)
	WriteDoc(name string, data []byte) error
	DeleteDoc(name string) error
	// ListDocs returns the names under prefix (a directory, "a/b/").
	ListDocs(prefix string) ([]string, error)
	// AppendLine appends one line (without its newline) to a line log;
	// ReadDoc of a line log returns the lines joined by "\n", each terminated.
	AppendLine(name string, line []byte) error
	Kind() string
}

// docRoots maps a cleaned absolute DATA_DIR to the store serving it.
var docRoots sync.Map // string → docStore

func registerDocRoot(dir string, d docStore) {
	if abs, err := filepath.Abs(dir); err == nil {
		docRoots.Store(filepath.Clean(abs), d)
	}
}

func unregisterDocRoot(dir string) {
	if abs, err := filepath.Abs(dir); err == nil {
		docRoots.Delete(filepath.Clean(abs))
	}
}

// docFor finds the registered store whose root contains path and the
// document name relative to it; nil when the path is file-backed.
func docFor(path string) (docStore, string) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, ""
	}
	abs = filepath.Clean(abs)
	var found docStore
	var rel string
	best := -1
	docRoots.Range(func(k, v any) bool {
		root := k.(string)
		if abs == root || strings.HasPrefix(abs, root+string(filepath.Separator)) {
			if len(root) > best {
				r, _ := filepath.Rel(root, abs)
				found, rel, best = v.(docStore), filepath.ToSlash(r), len(root)
			}
		}
		return true
	})
	return found, rel
}

// readDoc reads a metadata document (os.ReadFile semantics).
func readDoc(path string) ([]byte, error) {
	if d, name := docFor(path); d != nil {
		return d.ReadDoc(name)
	}
	return os.ReadFile(path) // #nosec G304 -- callers build paths from DATA_DIR and validated ids
}

// writeDoc writes a metadata document atomically, creating its directory.
func writeDoc(path string, data []byte) error {
	if d, name := docFor(path); d != nil {
		return d.WriteDoc(name, data)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	return writeFileAtomic(path, data)
}

// removeDoc deletes a metadata document; a missing one is not an error.
func removeDoc(path string) error {
	if d, name := docFor(path); d != nil {
		return d.DeleteDoc(name)
	}
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// listDocs lists the documents directly or indirectly under dir, as paths.
func listDocs(dir string) ([]string, error) {
	if d, name := docFor(dir); d != nil {
		prefix := strings.TrimSuffix(name, "/")
		if prefix == "." || prefix == "" {
			prefix = ""
		} else {
			prefix += "/"
		}
		names, err := d.ListDocs(prefix)
		if err != nil {
			return nil, err
		}
		out := make([]string, 0, len(names))
		for _, n := range names {
			out = append(out, filepath.Join(dir, filepath.FromSlash(strings.TrimPrefix(n, prefix))))
		}
		return out, nil
	}
	var out []string
	err := filepath.WalkDir(dir, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if !e.IsDir() {
			out = append(out, p)
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}

// appendDocLine appends one line to a line log (an audit month file).
func appendDocLine(path string, line []byte) error {
	if d, name := docFor(path); d != nil {
		return d.AppendLine(name, line)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600) // #nosec G304 -- DATA_DIR path
	if err != nil {
		return err
	}
	if _, err := f.Write(append(append([]byte{}, line...), '\n')); err != nil {
		f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// docLines splits a line log into its lines.
func docLines(b []byte) [][]byte {
	var out [][]byte
	sc := bufio.NewScanner(bytes.NewReader(b))
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		out = append(out, append([]byte{}, sc.Bytes()...))
	}
	return out
}

// fileDocs is the filesystem docStore (used by the migration tool to read a
// DATA_DIR and by tests; servers on files use the plain paths directly).
type fileDocs struct{ root string }

func (f fileDocs) path(name string) string { return filepath.Join(f.root, filepath.FromSlash(name)) }
func (f fileDocs) Kind() string            { return "file" }
func (f fileDocs) ReadDoc(name string) ([]byte, error) {
	return os.ReadFile(f.path(name)) // #nosec G304 -- relative names under root
}
func (f fileDocs) WriteDoc(name string, data []byte) error {
	p := f.path(name)
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return err
	}
	return writeFileAtomic(p, data)
}
func (f fileDocs) DeleteDoc(name string) error {
	if err := os.Remove(f.path(name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
func (f fileDocs) ListDocs(prefix string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(f.root, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if e.IsDir() {
			return nil
		}
		r, _ := filepath.Rel(f.root, p)
		r = filepath.ToSlash(r)
		if strings.HasPrefix(r, prefix) {
			out = append(out, r)
		}
		return nil
	})
	sort.Strings(out)
	return out, err
}
func (f fileDocs) AppendLine(name string, line []byte) error {
	return appendDocLine(f.path(name), line)
}
