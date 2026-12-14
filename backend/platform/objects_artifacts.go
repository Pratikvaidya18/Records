// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Object storage for artefacts (Phase 2 step 2, docs/architecture/phase2-next.md (d)).
//
// With RECORDS_OBJECT_STORE unset the server keeps fsArtifacts exactly as
// before: files under DataDir/bundles, DataDir/returns, DataDir/notices.
//
// With a store configured, objectArtifacts keys every artefact as
// tenant/<org>/<name> (name unchanged: bundles/<id>/<n>.pdf, bundles/<id>.zip,
// returns/<org>/<ret>/..., notices/<id>.zip), so any replica can serve any
// artefact and an org can only ever reach its own prefix.
//   - Writes go to the object store first (conditional; an identical object
//     already there is success, a different one is replaced, matching the
//     old overwrite-on-rerender behaviour), then, while dual-write is on, to
//     the legacy disk path as well, so a rollback to disk loses nothing.
//   - Reads come from the object store; a miss falls back to the legacy disk
//     file (the backfill may not have reached it yet) and copies it up.
//   - Downloads stay proxied through the API handlers, after the approval
//     gate, receipts and RBAC; there are no public or presigned URLs.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"interim-registers/internal/objects"
)

const artifactOpTimeout = 2 * time.Minute

// checkArtifactName validates name and, for returns/<org>/..., that the org
// segment is orgID.
func checkArtifactName(orgID, name string) error {
	if !artifactNameRe.MatchString(name) {
		return fmt.Errorf("platform: invalid artefact name %q", name)
	}
	if !validOrgID(orgID) {
		return fmt.Errorf("platform: invalid artefact org %q", orgID)
	}
	if seg, ok := artifactOrgSegment(name); ok && seg != orgID {
		return fmt.Errorf("platform: artefact %q does not belong to org %q", name, orgID)
	}
	return nil
}

// artifactOrgSegment returns the org a name carries in its path
// (returns/, scope-files/, return-evidence/). Bundle and notice names carry
// none; their owner is in the repository or the notices state.
func artifactOrgSegment(name string) (string, bool) {
	for _, p := range []string{"returns/", "scope-files/", "return-evidence/"} {
		if rest, ok := strings.CutPrefix(name, p); ok {
			seg, _, _ := strings.Cut(rest, "/")
			return seg, true
		}
	}
	return "", false
}

// artifactPrefixOK accepts the prefixes RemoveAll is used with.
func artifactPrefixOK(orgID, prefix string) bool {
	if !validOrgID(orgID) {
		return false
	}
	if id, ok := strings.CutPrefix(prefix, "bundles/"); ok {
		return validID(strings.TrimSuffix(id, "/"))
	}
	return prefix == "returns/"+orgID+"/" || prefix == "scope-files/"+orgID+"/" || prefix == "return-evidence/"+orgID+"/"
}

// artifactOwner is objectArtifacts.owns for a server: a bundle must be in
// the org's repository rows, a notices pack in the org's notices state.
func (s *Server) artifactOwner(orgID, name string) bool {
	switch {
	case strings.HasPrefix(name, "bundles/"):
		id := strings.TrimPrefix(name, "bundles/")
		if i := strings.IndexAny(id, "./"); i >= 0 {
			id = id[:i]
		}
		_, err := s.repo.Bundle(orgID, id)
		return err == nil
	case strings.HasPrefix(name, "notices/"):
		st, aerr := s.noticeStore()
		if aerr != nil {
			return false
		}
		_, err := st.pack(orgID, strings.TrimSuffix(strings.TrimPrefix(name, "notices/"), ".zip"))
		return err == nil
	}
	return false
}

func (a fsArtifacts) Remove(orgID, name string) error {
	p, err := a.resolve(orgID, name)
	if err != nil {
		return err
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (a fsArtifacts) RemoveAll(orgID, prefix string) error {
	if !artifactPrefixOK(orgID, prefix) {
		return fmt.Errorf("platform: invalid artefact prefix %q", prefix)
	}
	return os.RemoveAll(filepath.Join(a.root, filepath.FromSlash(strings.TrimSuffix(prefix, "/"))))
}

type objectArtifacts struct {
	st     objects.Store
	legacy fsArtifacts // disk copy (dual-write) and read fallback
	dual   bool
	// fallback serves legacy disk files the backfill has not copied yet.
	// The legacy bundle layout has no org segment, so a fallback read relies
	// on the caller's repository ownership check (as before this change);
	// turn it off (RECORDS_OBJECT_DISK_FALLBACK=off) once the backfill
	// reports no failures, and the store's tenant prefix is then the only
	// path to an artefact.
	fallback bool
	// owns, when set, confirms that orgID owns a bundle or notices pack
	// before a disk fallback read of a name that carries no org segment, so
	// the disk fallback is tenant-checked for every artefact kind.
	owns func(orgID, name string) bool
}

func newObjectArtifacts(st objects.Store, dataDir string, dualWrite bool) *objectArtifacts {
	return &objectArtifacts{st: st, legacy: fsArtifacts{root: filepath.Clean(dataDir)}, dual: dualWrite, fallback: true}
}

func artifactKey(orgID, name string) (string, error) {
	if err := checkArtifactName(orgID, name); err != nil {
		return "", err
	}
	return objects.TenantKey(orgID, name)
}

func contentTypeFor(name string) string {
	if t := mime.TypeByExtension(path.Ext(name)); t != "" {
		return t
	}
	return "application/octet-stream"
}

func opCtx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), artifactOpTimeout)
}

// putObject stores data under key: conditional first; an identical object
// already there is success; a different one is replaced.
func (o *objectArtifacts) putObject(ctx context.Context, key, name string, data []byte, sha string) error {
	ct := contentTypeFor(name)
	err := o.st.Put(ctx, key, bytes.NewReader(data), int64(len(data)), sha, ct)
	if !errors.Is(err, objects.ErrExists) {
		return err
	}
	if m, serr := o.st.Stat(ctx, key); serr == nil && m.SHA256 == sha && m.Size == int64(len(data)) {
		return nil
	}
	return o.st.Replace(ctx, key, bytes.NewReader(data), int64(len(data)), sha, ct)
}

func (o *objectArtifacts) Put(orgID, name string, data []byte) (string, error) {
	key, err := artifactKey(orgID, name)
	if err != nil {
		return "", err
	}
	sha := sha256Hex(data)
	ctx, cancel := opCtx()
	defer cancel()
	if err := o.putObject(ctx, key, name, data, sha); err != nil {
		return "", fmt.Errorf("object store put %s: %w", name, err)
	}
	if o.dual {
		if _, err := o.legacy.Put(orgID, name, data); err != nil {
			return "", err
		}
	}
	return sha, nil
}

func (o *objectArtifacts) Get(orgID, name string) ([]byte, error) {
	key, err := artifactKey(orgID, name)
	if err != nil {
		return nil, err
	}
	ctx, cancel := opCtx()
	defer cancel()
	rc, m, err := o.st.Open(ctx, key)
	if err == nil {
		defer rc.Close()
		b, rerr := io.ReadAll(rc)
		if rerr != nil {
			return nil, rerr
		}
		if m.SHA256 != "" && sha256Hex(b) != m.SHA256 {
			return nil, fmt.Errorf("object store %s: %w", name, objects.ErrChecksum)
		}
		return b, nil
	}
	if !errors.Is(err, objects.ErrNotFound) {
		return nil, fmt.Errorf("object store get %s: %w", name, err)
	}
	if !o.fallback {
		return nil, ErrNotFound
	}
	if _, carries := artifactOrgSegment(name); !carries && o.owns != nil && !o.owns(orgID, name) {
		return nil, ErrNotFound
	}
	// Not migrated yet: serve the disk copy and copy it up.
	b, ferr := o.legacy.Get(orgID, name)
	if ferr != nil {
		return nil, ferr
	}
	if perr := o.putObject(ctx, key, name, b, sha256Hex(b)); perr != nil {
		log.Printf("artefact %s served from disk; copy to object store failed: %v", name, perr)
	}
	return b, nil
}

func (o *objectArtifacts) Remove(orgID, name string) error {
	key, err := artifactKey(orgID, name)
	if err != nil {
		return err
	}
	ctx, cancel := opCtx()
	defer cancel()
	if err := o.st.Delete(ctx, key); err != nil {
		return err
	}
	return o.legacy.Remove(orgID, name)
}

func (o *objectArtifacts) RemoveAll(orgID, prefix string) error {
	if !artifactPrefixOK(orgID, prefix) {
		return fmt.Errorf("platform: invalid artefact prefix %q", prefix)
	}
	tp, err := objects.TenantPrefix(orgID)
	if err != nil {
		return err
	}
	ctx, cancel := opCtx()
	defer cancel()
	var keys []string
	for m, err := range o.st.List(ctx, tp+prefix) {
		if err != nil {
			return err
		}
		keys = append(keys, m.Key)
	}
	for _, k := range keys {
		if err := o.st.Delete(ctx, k); err != nil {
			return err
		}
	}
	return o.legacy.RemoveAll(orgID, prefix)
}

// ---------- backfill ----------

// ArtifactBackfillReport counts what BackfillArtifacts did. Problems lists
// artefact names (never contents) that need an operator's look.
type ArtifactBackfillReport struct {
	Started   time.Time `json:"started"`
	Finished  time.Time `json:"finished"`
	Scanned   int       `json:"scanned"`
	Uploaded  int       `json:"uploaded"`
	Already   int       `json:"already_present"`
	Orphans   int       `json:"orphans_skipped"`
	Conflicts int       `json:"conflicts"`
	Failed    int       `json:"failed"`
	Problems  []string  `json:"problems,omitempty"`
}

// BackfillArtifacts copies every legacy artefact under DataDir (bundles/,
// returns/, notices/, scope-files/, return-evidence/) into the object store. It is idempotent and resumable:
// an object already present with the same sha256 is skipped, a different one
// is reported as a conflict and left alone, and every upload is re-read with
// Stat and checked for size and sha256. Disk files are never changed. The
// report is also written to DataDir/objects-backfill-report.json.
func (s *Server) BackfillArtifacts(ctx context.Context) (ArtifactBackfillReport, error) {
	rep := ArtifactBackfillReport{Started: s.now()}
	oa, ok := s.arts.(*objectArtifacts)
	if !ok {
		return rep, errors.New("platform: no object store is configured (RECORDS_OBJECT_STORE)")
	}
	owner := map[string]string{} // bundle id or notices pack id -> org
	orgs, err := s.repo.ListOrgs()
	if err != nil {
		return rep, err
	}
	for _, o := range orgs {
		bs, err := s.repo.ListBundles(o.ID)
		if err != nil {
			return rep, err
		}
		for _, b := range bs {
			owner["bundles/"+b.ID] = o.ID
		}
	}
	if st, err := s.noticeStore(); err == nil {
		for _, p := range st.packs("") {
			owner["notices/"+p.ID] = p.OrgID
		}
	}
	root := oa.legacy.root
	var names []string
	for _, top := range []string{"bundles", "returns", "notices", "scope-files", "return-evidence"} {
		_ = filepath.WalkDir(filepath.Join(root, top), func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || strings.HasPrefix(d.Name(), ".tmp") {
				return nil
			}
			if rel, err := filepath.Rel(root, p); err == nil {
				names = append(names, filepath.ToSlash(rel))
			}
			return nil
		})
	}
	sort.Strings(names)
	problem := func(format string, a ...any) {
		if len(rep.Problems) < 500 {
			rep.Problems = append(rep.Problems, fmt.Sprintf(format, a...))
		}
	}
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		if !artifactNameRe.MatchString(name) {
			continue // not an artefact (e.g. notices.json lives at the top level)
		}
		rep.Scanned++
		var org string
		seg, carries := artifactOrgSegment(name)
		switch {
		case carries:
			org = seg
		case strings.HasPrefix(name, "notices/"):
			org = owner[strings.TrimSuffix(name, ".zip")]
		default:
			id := strings.TrimPrefix(name, "bundles/")
			if i := strings.IndexAny(id, "./"); i >= 0 {
				id = id[:i]
			}
			org = owner["bundles/"+id]
		}
		if org == "" {
			rep.Orphans++
			continue
		}
		data, err := oa.legacy.Get(org, name)
		if err != nil {
			rep.Failed++
			problem("%s: read failed", name)
			continue
		}
		key, err := artifactKey(org, name)
		if err != nil {
			rep.Failed++
			problem("%s: %v", name, err)
			continue
		}
		sha := sha256Hex(data)
		m, err := oa.st.Stat(ctx, key)
		switch {
		case err == nil && m.SHA256 == sha && m.Size == int64(len(data)):
			rep.Already++
			continue
		case err == nil:
			rep.Conflicts++
			problem("%s: object store copy differs from disk; left unchanged", name)
			continue
		case !errors.Is(err, objects.ErrNotFound):
			rep.Failed++
			problem("%s: stat failed: %v", name, err)
			continue
		}
		if err := oa.st.Put(ctx, key, bytes.NewReader(data), int64(len(data)), sha, contentTypeFor(name)); err != nil && !errors.Is(err, objects.ErrExists) {
			rep.Failed++
			problem("%s: upload failed: %v", name, err)
			continue
		}
		if m, err := oa.st.Stat(ctx, key); err != nil || m.SHA256 != sha || m.Size != int64(len(data)) {
			rep.Failed++
			problem("%s: verification after upload failed", name)
			continue
		}
		rep.Uploaded++
	}
	rep.Finished = s.now()
	if b, err := json.MarshalIndent(rep, "", "  "); err == nil {
		_ = writeFileAtomic(filepath.Join(root, "objects-backfill-report.json"), b)
	}
	return rep, nil
}
