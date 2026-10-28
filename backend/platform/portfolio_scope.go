package platform

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// scopeText keeps an agreement extract: line breaks, punctuation and any
// ordinary letter. It does not keep control characters. The page shows the
// text as written; it is not treated as markup.
func scopeText(s string, max int) (string, bool) {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = strings.TrimSpace(s)
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > max {
		return "", false
	}
	for _, r := range s {
		if r == '\n' || r == '\t' {
			continue
		}
		if r < 0x20 || r == 0x7f {
			return "", false
		}
	}
	return s, true
}

const scopeFileMax = 8 << 20

func scopeFilePath(dir, orgID, entityID, ext string) (string, bool) {
	if !safeScopeID(orgID) || !safeScopeID(entityID) {
		return "", false
	}
	switch ext {
	case ".pdf", ".png", ".jpg", ".webp":
	default:
		return "", false
	}
	return filepath.Join(filepath.Clean(dir), "scope-files", orgID, entityID+ext), true
}

func safeScopeID(id string) bool {
	if id == "" || len(id) > 80 {
		return false
	}
	for _, r := range id {
		if r > 127 || !(r == '_' || r == '-' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')) {
			return false
		}
	}
	return true
}

func sniffScopeFile(b []byte) (string, string, bool) {
	switch {
	case bytes.HasPrefix(b, []byte("%PDF-")):
		return "application/pdf", ".pdf", true
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png", ".png", true
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		return "image/jpeg", ".jpg", true
	case len(b) >= 12 && bytes.Equal(b[0:4], []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP")):
		return "image/webp", ".webp", true
	}
	return "", "", false
}

func (s *Server) handleScopeFile(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	ent, _, ae := s.clientFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	eng, err := s.repo.Engagement(a.Org.ID, ent.ID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return validationErr([]string{"record the engagement before attaching the agreement page"})
		}
		return repoErr(err)
	}
	r.Body = http.MaxBytesReader(w, r.Body, scopeFileMax+64<<10)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		return errf(http.StatusBadRequest, "bad_upload", "send the scope page as a file of at most 8 MB")
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		return errf(http.StatusUnprocessableEntity, "file_required", "Choose the scope page.")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, scopeFileMax+1))
	if err != nil || len(data) == 0 || len(data) > scopeFileMax {
		return errf(http.StatusUnprocessableEntity, "bad_file", "the file must be 1 byte to 8 MB")
	}
	ct, ext, ok := sniffScopeFile(data)
	if !ok {
		return errf(http.StatusUnsupportedMediaType, "unsupported_file", "upload a PDF, PNG, JPEG or WEBP of the scope section")
	}
	path, ok := scopeFilePath(s.cfg.DataDir, a.Org.ID, ent.ID, ext)
	if !ok {
		return errf(http.StatusInternalServerError, "storage", "storage error")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return errf(http.StatusInternalServerError, "storage", "storage error")
	}
	if err := writeFileAtomic(path, data); err != nil {
		return errf(http.StatusInternalServerError, "storage", "storage error")
	}
	for _, old := range []string{".pdf", ".png", ".jpg", ".webp"} {
		if old == ext {
			continue
		}
		if p, ok := scopeFilePath(s.cfg.DataDir, a.Org.ID, ent.ID, old); ok {
			_ = os.Remove(p)
		}
	}
	name := filepath.Base(hdr.Filename)
	if name == "." || name == "/" || len(name) > 120 {
		name = "scope" + ext
	}
	eng.ScopeFileName, eng.ScopeFileType, eng.ScopeFileSize = name, ct, len(data)
	eng.Version++
	eng.UpdatedAt, eng.UpdatedBy = s.now(), a.User.ID
	ch := EntityChange{ID: newID("ech_"), OrgID: a.Org.ID, EntityID: ent.ID, Version: eng.Version, Action: "engagement_updated",
		Note: "Scope page attached. Commercials are not read from this file.", ActorID: a.User.ID, ActorName: a.User.Name, At: s.now()}
	if err := s.repo.PutEngagement(eng, ch, eng.Version-1); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"scope_file_name": name, "scope_file_type": ct, "scope_file_size": len(data)})
	return nil
}

func (s *Server) handleScopeFileGet(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	ent, _, ae := s.clientFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	eng, err := s.repo.Engagement(a.Org.ID, ent.ID)
	if err != nil || eng.ScopeFileType == "" {
		return errNotFoundAPI
	}
	ext := map[string]string{"application/pdf": ".pdf", "image/png": ".png", "image/jpeg": ".jpg", "image/webp": ".webp"}[eng.ScopeFileType]
	path, ok := scopeFilePath(s.cfg.DataDir, a.Org.ID, ent.ID, ext)
	if !ok {
		return errNotFoundAPI
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return errNotFoundAPI
	}
	w.Header().Set("Content-Type", eng.ScopeFileType)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Disposition", "inline; filename=\""+strings.ReplaceAll(eng.ScopeFileName, "\"", "")+"\"")
	w.Header().Set("Cache-Control", "private, no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(b)
	return nil
}

func (s *Server) handleScopeFileDelete(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	ent, _, ae := s.clientFromPath(a, p["id"])
	if ae != nil {
		return ae
	}
	eng, err := s.repo.Engagement(a.Org.ID, ent.ID)
	if err != nil || eng.ScopeFileType == "" {
		return errNotFoundAPI
	}
	ext := map[string]string{"application/pdf": ".pdf", "image/png": ".png", "image/jpeg": ".jpg", "image/webp": ".webp"}[eng.ScopeFileType]
	if path, ok := scopeFilePath(s.cfg.DataDir, a.Org.ID, ent.ID, ext); ok {
		_ = os.Remove(path)
	}
	eng.ScopeFileName, eng.ScopeFileType, eng.ScopeFileSize = "", "", 0
	eng.Version++
	eng.UpdatedAt, eng.UpdatedBy = s.now(), a.User.ID
	ch := EntityChange{ID: newID("ech_"), OrgID: a.Org.ID, EntityID: ent.ID, Version: eng.Version, Action: "engagement_updated",
		Note: "Scope page removed.", ActorID: a.User.ID, ActorName: a.User.Name, At: s.now()}
	if err := s.repo.PutEngagement(eng, ch, eng.Version-1); err != nil {
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, map[string]any{"removed": true})
	return nil
}

func (s *Server) handleOrgScopeFile(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	return s.saveScopeFile(w, r, a, "org")
}

func (s *Server) handleOrgScopeFileGet(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	return s.readScopeFile(w, a, "org", "application/octet-stream", "scope")
}

// saveScopeFile stores one scope page for an entity id ("org" for the organisation).
func (s *Server) saveScopeFile(w http.ResponseWriter, r *http.Request, a *authCtx, entityID string) *apiError {
	r.Body = http.MaxBytesReader(w, r.Body, scopeFileMax+64<<10)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		return errf(http.StatusBadRequest, "bad_upload", "send the scope page as a file of at most 8 MB")
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		return errf(http.StatusUnprocessableEntity, "file_required", "Choose the scope page.")
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, scopeFileMax+1))
	if err != nil || len(data) == 0 || len(data) > scopeFileMax {
		return errf(http.StatusUnprocessableEntity, "bad_file", "the file must be 1 byte to 8 MB")
	}
	ct, ext, ok := sniffScopeFile(data)
	if !ok {
		return errf(http.StatusUnsupportedMediaType, "unsupported_file", "upload a PDF, PNG, JPEG or WEBP of the scope section")
	}
	path, ok := scopeFilePath(s.cfg.DataDir, a.Org.ID, entityID, ext)
	if !ok {
		return errf(http.StatusInternalServerError, "storage", "storage error")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return errf(http.StatusInternalServerError, "storage", "storage error")
	}
	if err := writeFileAtomic(path, data); err != nil {
		return errf(http.StatusInternalServerError, "storage", "storage error")
	}
	for _, old := range []string{".pdf", ".png", ".jpg", ".webp"} {
		if old == ext {
			continue
		}
		if p, ok := scopeFilePath(s.cfg.DataDir, a.Org.ID, entityID, old); ok {
			_ = os.Remove(p)
		}
	}
	name := filepath.Base(hdr.Filename)
	if name == "." || name == "/" || len(name) > 120 {
		name = "scope" + ext
	}
	_ = ct
	writeJSON(w, http.StatusOK, map[string]any{"scope_file_name": name, "scope_file_type": ct})
	return nil
}

func (s *Server) readScopeFile(w http.ResponseWriter, a *authCtx, entityID, fallbackType, fallbackName string) *apiError {
	for _, ext := range []string{".pdf", ".png", ".jpg", ".webp"} {
		path, ok := scopeFilePath(s.cfg.DataDir, a.Org.ID, entityID, ext)
		if !ok {
			continue
		}
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		ct := map[string]string{".pdf": "application/pdf", ".png": "image/png", ".jpg": "image/jpeg", ".webp": "image/webp"}[ext]
		w.Header().Set("Content-Type", ct)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "private, no-store")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(b)
		return nil
	}
	return errNotFoundAPI
}
