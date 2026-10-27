// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Bounded-memory validation (GAPS PG-L08, scale): POST /validations groups
// findings while they are emitted and writes every individual finding and
// every member of a grouped finding to a spill file, one JSON line each.
// The report carries export_id; the export streams the spill as CSV.
//
//   GET /validations/exports/{id}.csv[?group=<grouped finding id>]   (validation.run)
//
// Spill files live under DataDir/validation-exports/<org>/, readable only
// by that organisation, and are pruned after a day (at most 20 per org).

import (
	"bufio"
	"crypto/rand"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"interim-registers/compliance"
	"interim-registers/workforce"
)

const (
	validationExportKeep = 20
	validationExportTTL  = 24 * time.Hour
)

var validationExportIDRe = regexp.MustCompile(`^[0-9a-f]{32}$`)

func (s *Server) registerValidationExportRoutes(rt *router) {
	rt.addCap("GET", "/validations/exports/{id}", "validation.run", s.handleValidationExport)
}

func (s *Server) validationExportDir(orgID string) string {
	return filepath.Join(s.cfg.DataDir, "validation-exports", hex.EncodeToString([]byte(orgID)))
}

// validateGrouped validates with streaming groups when the engine can, with
// the members spilled to a file; otherwise it groups in memory.
func (s *Server) validateGrouped(orgID string, comp workforce.Compliance, ds workforce.Dataset, locs []workforce.Location, periods []string, tier string) (workforce.ValidationReport, error) {
	gv, ok := comp.(workforce.GroupedValidator)
	if !ok {
		rep, err := safeCall(func() workforce.ValidationReport { return comp.Validate(ds, locs, periods, tier) })
		if err != nil {
			return rep, err
		}
		return compliance.GroupFindings(rep, ds, compliance.FindingGroupMin), nil
	}
	dir := s.validationExportDir(orgID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return workforce.ValidationReport{}, fmt.Errorf("validation export folder: %w", err)
	}
	s.pruneValidationExports(dir)
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return workforce.ValidationReport{}, fmt.Errorf("validation export id: %w", err)
	}
	id := hex.EncodeToString(b)
	path := filepath.Join(dir, id+".jsonl")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return workforce.ValidationReport{}, fmt.Errorf("validation export file: %w", err)
	}
	var rep workforce.ValidationReport
	var verr error
	_, cerr := safeCall(func() workforce.ValidationReport {
		rep, verr = gv.ValidateGrouped(ds, locs, periods, tier, workforce.GroupOptions{Min: compliance.FindingGroupMin, Spill: f})
		return rep
	})
	if err := f.Close(); verr == nil {
		verr = err
	}
	if cerr != nil || verr != nil {
		_ = os.Remove(path)
		if cerr != nil {
			return rep, cerr
		}
		return rep, fmt.Errorf("validation spill: %w", verr)
	}
	rep.ExportID = id
	return rep, nil
}

// pruneValidationExports removes spill files older than a day and keeps the
// newest few.
func (s *Server) pruneValidationExports(dir string) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type fileAge struct {
		name string
		mod  time.Time
	}
	var fs []fileAge
	for _, e := range ents {
		if info, err := e.Info(); err == nil && strings.HasSuffix(e.Name(), ".jsonl") {
			fs = append(fs, fileAge{e.Name(), info.ModTime()})
		}
	}
	sort.Slice(fs, func(a, b int) bool { return fs[a].mod.After(fs[b].mod) })
	for i, f := range fs {
		if i >= validationExportKeep-1 || time.Since(f.mod) > validationExportTTL {
			_ = os.Remove(filepath.Join(dir, f.name))
		}
	}
}

var validationExportCols = []string{"rule_id", "check", "severity", "tier", "category", "location_id", "period", "employee", "field", "observed", "expected", "message", "group"}

func (s *Server) handleValidationExport(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	id := strings.TrimSuffix(p["id"], ".csv")
	if !validationExportIDRe.MatchString(id) {
		return errf(http.StatusNotFound, "not_found", "export not found")
	}
	group := r.URL.Query().Get("group")
	if len(group) > 300 {
		return errf(http.StatusBadRequest, "invalid_group", "group id too long")
	}
	f, err := os.Open(filepath.Join(s.validationExportDir(a.Org.ID), id+".jsonl"))
	if err != nil {
		return errf(http.StatusNotFound, "not_found", "export not found or expired; run the validation again")
	}
	defer f.Close()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="findings-%s.csv"`, id[:8]))
	cw := csv.NewWriter(w)
	_ = cw.Write(validationExportCols)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		var row compliance.SpillRow
		if json.Unmarshal(sc.Bytes(), &row) != nil {
			continue
		}
		if group != "" && row.Group != group {
			continue
		}
		rec := []string{row.RuleID, row.Check, row.Severity, row.Tier, row.Category, row.LocationID, row.Period, row.Employee, row.Field, row.Observed, row.Expected, row.Message, row.Group}
		for i := range rec {
			rec[i] = csvSafe(rec[i])
		}
		if cw.Write(rec) != nil {
			return nil // client went away
		}
	}
	cw.Flush()
	return nil
}

// govEngineView passes streaming validation through to the published engine.
var _ workforce.GroupedValidator = govEngineView{}

func (v govEngineView) ValidateGrouped(ds workforce.Dataset, locs []workforce.Location, periods []string, tier string, opt workforce.GroupOptions) (workforce.ValidationReport, error) {
	return v.current().ValidateGrouped(ds, locs, periods, tier, opt)
}
