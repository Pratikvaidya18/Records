// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// One-way migration of a file DATA_DIR into a PostgreSQL namespace, with a
// verification report. The DATA_DIR is only read: nothing is deleted or
// changed, so the files remain the fallback until cut-over. Binary files
// (PDF, XLSX, ZIP, evidence, uploads) stay where they are: the byte store
// remains the DATA_DIR volume, so only metadata moves.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// MigrationSection is the row count and content hash of one state section.
type MigrationSection struct {
	Section    string `json:"section"`
	Rows       int    `json:"rows"`
	SourceHash string `json:"source_sha256"`
	TargetHash string `json:"target_sha256"`
	OK         bool   `json:"ok"`
}

// MigrationDocument is one metadata document copied as it was.
type MigrationDocument struct {
	Name       string `json:"name"`
	Bytes      int    `json:"bytes"`
	Lines      int    `json:"lines,omitempty"`
	SourceHash string `json:"source_sha256"`
	TargetHash string `json:"target_sha256"`
	OK         bool   `json:"ok"`
}

// MigrationReport is the verification report of MigrateDataDir.
type MigrationReport struct {
	DataDir        string              `json:"data_dir"`
	Namespace      string              `json:"namespace"`
	StartedAt      time.Time           `json:"started_at"`
	FinishedAt     time.Time           `json:"finished_at"`
	StateHash      string              `json:"state_sha256"` // canonical JSON of the whole platform state, source
	StateHashAfter string              `json:"state_sha256_after"`
	Sections       []MigrationSection  `json:"sections"`
	Documents      []MigrationDocument `json:"documents"`
	BinaryFiles    int                 `json:"binary_files_left_in_byte_store"`
	BinaryBytes    int64               `json:"binary_bytes_left_in_byte_store"`
	OK             bool                `json:"ok"`
	Problems       []string            `json:"problems"`
}

// isMetadataDoc reports whether a DATA_DIR file is a metadata document the
// server reads through readDoc (moved) rather than a binary (left in place).
func isMetadataDoc(rel string) bool {
	base := filepath.Base(rel)
	if strings.HasPrefix(base, ".tmp-") || strings.HasSuffix(base, ".tmp") {
		return false
	}
	return strings.HasSuffix(base, ".json") || strings.HasSuffix(base, ".jsonl")
}

// MigrateDataDir copies dataDir into the PostgreSQL namespace of sc, which
// must be empty, and verifies the copy.
func MigrateDataDir(ctx context.Context, dataDir string, sc StoreConfig) (*MigrationReport, error) {
	if sc.Kind != "postgres" || sc.DSN == "" {
		return nil, errors.New("migrate: a PostgreSQL store configuration is required")
	}
	abs, err := filepath.Abs(dataDir)
	if err != nil {
		return nil, err
	}
	if d, _ := docFor(filepath.Join(abs, "platform.json")); d != nil {
		return nil, errors.New("migrate: the DATA_DIR is open by a server in this process")
	}
	if _, err := os.Stat(filepath.Join(abs, "platform.json")); err != nil {
		return nil, fmt.Errorf("migrate: %s has no platform.json: %w", abs, err)
	}
	sc.NamespaceFromDataDir = false
	rep := &MigrationReport{DataDir: abs, Namespace: sc.Namespace, StartedAt: time.Now().UTC(), Problems: []string{}}
	pg, err := openPGDocs(ctx, sc, abs)
	if err != nil {
		return nil, err
	}
	defer pg.close()
	var n int
	if err := pg.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM records_platform.entities WHERE ns = $1) + (SELECT count(*) FROM records_platform.documents WHERE ns = $1) + (SELECT count(*) FROM records_platform.document_lines WHERE ns = $1)`, pg.ns).Scan(&n); err != nil {
		return nil, err
	}
	if n > 0 {
		return nil, fmt.Errorf("migrate: namespace %q already holds %d rows; migrate into an empty namespace", pg.ns, n)
	}

	// 1. platform state, read with the file store itself (same validation).
	src, err := OpenFileStore(abs, time.Now)
	if err != nil {
		return nil, fmt.Errorf("migrate: read platform.json: %w", err)
	}
	rows, err := stateRows(&src.st)
	if err != nil {
		return nil, err
	}
	all := make([]pgRow, 0, len(rows))
	for _, r := range rows {
		all = append(all, r)
	}
	if err := pg.saveEntities(all, nil); err != nil {
		return nil, fmt.Errorf("migrate: write state: %w", err)
	}
	before, err := json.Marshal(&src.st)
	if err != nil {
		return nil, err
	}
	rep.StateHash = sha256Hex(before)

	// 2. metadata documents and line logs; binaries are counted and left.
	type docFile struct {
		rel  string
		data []byte
	}
	var docs []docFile
	err = filepath.WalkDir(abs, func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(abs, p)
		rel = filepath.ToSlash(rel)
		if rel == "platform.json" {
			return nil
		}
		if !isMetadataDoc(rel) {
			if info, err := e.Info(); err == nil {
				rep.BinaryFiles++
				rep.BinaryBytes += info.Size()
			}
			return nil
		}
		b, err := os.ReadFile(p) // #nosec G304 -- walking the operator's DATA_DIR
		if err != nil {
			return err
		}
		docs = append(docs, docFile{rel, b})
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("migrate: walk %s: %w", abs, err)
	}
	sort.Slice(docs, func(i, j int) bool { return docs[i].rel < docs[j].rel })
	for _, d := range docs {
		md := MigrationDocument{Name: d.rel, Bytes: len(d.data), SourceHash: sha256Hex(d.data)}
		if strings.HasSuffix(d.rel, ".jsonl") {
			lines := docLines(d.data)
			md.Lines = len(lines)
			for _, l := range lines {
				if err := pg.AppendLine(d.rel, l); err != nil {
					return nil, fmt.Errorf("migrate: %s: %w", d.rel, err)
				}
			}
		} else if err := pg.WriteDoc(d.rel, d.data); err != nil {
			return nil, fmt.Errorf("migrate: %s: %w", d.rel, err)
		}
		rep.Documents = append(rep.Documents, md)
	}

	// 3. verification: read everything back from PostgreSQL.
	back, err := pg.loadEntities()
	if err != nil {
		return nil, err
	}
	var st fileState
	if err := stateFromRows(back, &st); err != nil {
		return nil, fmt.Errorf("migrate: rebuild state: %w", err)
	}
	fsBack := &FileStore{st: st}
	fsBack.initMaps()
	after, err := json.Marshal(&fsBack.st)
	if err != nil {
		return nil, err
	}
	rep.StateHashAfter = sha256Hex(after)
	if rep.StateHashAfter != rep.StateHash {
		rep.Problems = append(rep.Problems, "platform state differs after the round trip")
	}
	// per-section check on the rebuilt state (hashes recomputed, not read)
	rebuilt, err := stateRows(&fsBack.st)
	if err != nil {
		return nil, err
	}
	backRows := make([]pgRow, 0, len(rebuilt))
	for _, r := range rebuilt {
		backRows = append(backRows, r)
	}
	if len(back) != len(rows) {
		rep.Problems = append(rep.Problems, fmt.Sprintf("%d state rows written, %d read back", len(rows), len(back)))
	}
	rep.Sections = migrationSections(rows, backRows)
	for _, s := range rep.Sections {
		if !s.OK {
			rep.Problems = append(rep.Problems, "section "+s.Section+" differs")
		}
	}
	for i := range rep.Documents {
		d := &rep.Documents[i]
		b, err := pg.ReadDoc(d.Name)
		if err != nil {
			rep.Problems = append(rep.Problems, d.Name+": "+err.Error())
			continue
		}
		if d.Lines > 0 {
			src := docs[i].data
			if !bytes.HasSuffix(src, []byte("\n")) {
				src = append(append([]byte{}, src...), '\n')
			}
			d.SourceHash = sha256Hex(src) // a log's lines are each newline-terminated
		}
		d.TargetHash = sha256Hex(b)
		d.OK = d.TargetHash == d.SourceHash
		if !d.OK {
			rep.Problems = append(rep.Problems, d.Name+" differs")
		}
	}
	rep.OK = len(rep.Problems) == 0
	rep.FinishedAt = time.Now().UTC()
	return rep, nil
}

func migrationSections(src map[string]pgRow, back []pgRow) []MigrationSection {
	type agg struct {
		n    int
		keys []string
		sha  map[string]string
	}
	collect := func(rows []pgRow) map[string]*agg {
		m := map[string]*agg{}
		for _, r := range rows {
			a := m[r.section]
			if a == nil {
				a = &agg{sha: map[string]string{}}
				m[r.section] = a
			}
			a.n++
			a.keys = append(a.keys, r.key)
			a.sha[r.key] = r.sha
		}
		return m
	}
	srcRows := make([]pgRow, 0, len(src))
	for _, r := range src {
		srcRows = append(srcRows, r)
	}
	a, b := collect(srcRows), collect(back)
	digest := func(x *agg) string {
		if x == nil {
			return ""
		}
		sort.Strings(x.keys)
		var buf bytes.Buffer
		for _, k := range x.keys {
			buf.WriteString(k + "\x00" + x.sha[k] + "\n")
		}
		return sha256Hex(buf.Bytes())
	}
	var names []string
	for s := range a {
		names = append(names, s)
	}
	for s := range b {
		if a[s] == nil {
			names = append(names, s)
		}
	}
	sort.Strings(names)
	out := make([]MigrationSection, 0, len(names))
	for _, s := range names {
		ms := MigrationSection{Section: s, SourceHash: digest(a[s]), TargetHash: digest(b[s])}
		if a[s] != nil {
			ms.Rows = a[s].n
		}
		ms.OK = ms.SourceHash == ms.TargetHash && a[s] != nil && b[s] != nil && a[s].n == b[s].n
		out = append(out, ms)
	}
	return out
}
