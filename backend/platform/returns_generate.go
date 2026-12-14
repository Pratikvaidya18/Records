package platform

// Generated return files (POST /returns/{id}/generate, GET
// /returns/{id}/files/{name}). A calendar item is turned into the upload or
// statement file for its obligation, location and wage period, computed from
// one of the org's datasets by the injected workforce.ReturnGenerator
// (package returnsout). Files are stored like bundle artefacts and their
// download is charged like a bundle download (chargeDownload, once per
// generation). Generating or downloading never changes the recorded filing
// status: Records does not file returns.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"time"

	"interim-registers/workforce"
)

// SetReturnGenerator injects the return file generator. Without one the
// generate endpoint answers 501.
func (s *Server) SetReturnGenerator(g workforce.ReturnGenerator) { s.retgen = g }

// returnGeneration is the stored record of the latest generation for one
// return item (artefact returns/<org>/<ret>/latest.json).
type returnGeneration struct {
	GenerationID  string                       `json:"generation_id"`
	ReturnID      string                       `json:"return_id"`
	OrgID         string                       `json:"org_id"`
	LocationID    string                       `json:"location_id"`
	Period        string                       `json:"period"`
	RuleKey       string                       `json:"rule_key"`
	DatasetID     string                       `json:"dataset_id"`
	DatasetName   string                       `json:"dataset_name"`
	EPFCeiling    string                       `json:"epf_ceiling,omitempty"`
	EPFWagesBasis string                       `json:"epf_wages_basis,omitempty"`
	CreatedAt     time.Time                    `json:"created_at"`
	CreatedBy     string                       `json:"created_by"`
	Result        workforce.ReturnOutputResult `json:"result"`
}

func returnArtifact(orgID, retID, genID, name string) string {
	if genID == "" {
		return "returns/" + orgID + "/" + retID + "/latest.json"
	}
	return "returns/" + orgID + "/" + retID + "/" + genID + "/" + name
}

var returnFileNameRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,120}$`)

// findReturn resolves a calendar item id of the caller's org within the
// caller's location scope (nil when unknown or out of scope).
func (s *Server) findReturn(a *authCtx, id string) (*workforce.ReturnDue, *apiError) {
	first, last := s.now().AddDate(-3, 0, 0), s.now().AddDate(0, 2, 0)
	find := func(from, to string) (*workforce.ReturnDue, *apiError) {
		items, _, e := s.calendar(a.Org.ID, from, to)
		if e != nil {
			return nil, e
		}
		for i := range items {
			if items[i].ID == id && a.inScope(items[i].LocationID) {
				return &items[i], nil
			}
		}
		return nil, nil
	}
	if it, e := find(first.Format("2006-01"), last.Format("2006-01")); it != nil || e != nil {
		return it, e
	}
	// An owner-calendar row is folded into the researched item with the same
	// due date only when that item's wage period is inside the range, so a
	// list that starts at the due month shows the row as its own item. Look
	// in the short windows the pages use (one month before to two after).
	for m := last; !m.Before(first); m = m.AddDate(0, -1, 0) {
		if it, e := find(m.AddDate(0, -1, 0).Format("2006-01"), m.AddDate(0, 2, 0).Format("2006-01")); it != nil || e != nil {
			return it, e
		}
		if it, e := find(m.Format("2006-01"), m.AddDate(0, 3, 0).Format("2006-01")); it != nil || e != nil {
			return it, e
		}
	}
	return nil, nil
}

func generationID(orgID, retID, datasetID, ceiling string) string {
	h := sha256.Sum256([]byte(strings.Join([]string{"returns-output-v1", orgID, retID, datasetID, ceiling}, "|")))
	return "rgn_" + hex.EncodeToString(h[:12])
}

func (s *Server) handleGenerateReturn(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	if s.retgen == nil {
		return errf(http.StatusNotImplemented, "returns_generation_unavailable", "return file generation is not available in this build")
	}
	var in struct {
		DatasetID     string `json:"dataset_id"`
		EPFCeiling    string `json:"epf_ceiling"`
		EPFWagesBasis string `json:"epf_wages_basis"` // "" / basic_da (default) or code_2y (returnsout/ecr.go)
	}
	if r.ContentLength != 0 {
		if e := decodeJSON(r, &in); e != nil {
			return e
		}
	}
	in.DatasetID, in.EPFCeiling, in.EPFWagesBasis = strings.TrimSpace(in.DatasetID), strings.TrimSpace(in.EPFCeiling), strings.TrimSpace(in.EPFWagesBasis)
	if in.EPFWagesBasis == "basic_da" {
		in.EPFWagesBasis = ""
	}
	item, e := s.findReturn(a, p["id"])
	if e != nil {
		return e
	}
	if item == nil {
		return errNotFoundAPI
	}
	key, ok := s.retgen.RuleKey(*item)
	if !ok || !s.retgen.Supports(key) {
		key = "statement"
	}
	var ds workforce.Dataset
	if in.DatasetID == "" {
		list, err := s.repo.ListDatasets(a.Org.ID)
		if err != nil {
			return repoErr(err)
		}
		if len(list) == 0 {
			return errf(http.StatusUnprocessableEntity, "no_dataset", "the organisation has no dataset; load the sample or upload data first")
		}
		var found bool
		if ds, found = defaultReturnDataset(list, item.LocationID, item.Period); !found {
			return errf(http.StatusUnprocessableEntity, "no_dataset_for_location", "no dataset holds data for this location; upload its employees and wages first (another location's data is not used)")
		}
	} else {
		var err error
		if ds, err = s.repo.Dataset(a.Org.ID, in.DatasetID); err != nil {
			return repoErr(err)
		}
		if !datasetHoldsLocation(ds, item.LocationID) {
			// The dataset may belong to another client of the organisation:
			// its name is not echoed (team finding: data leak).
			return errf(http.StatusUnprocessableEntity, "dataset_location_mismatch", "the chosen dataset holds no data for this location; pick a dataset that does")
		}
	}
	loc, err := s.repo.Location(a.Org.ID, item.LocationID)
	if err != nil {
		return repoErr(err)
	}
	org, err := s.repo.Org(a.Org.ID)
	if err != nil {
		return repoErr(err)
	}
	// Statements are rendered by the shared renderer: bound like previews.
	if strings.HasPrefix(key, "pt_") {
		select {
		case s.previewSem <- struct{}{}:
			defer func() { <-s.previewSem }()
		default:
			w.Header().Set("Retry-After", "5")
			return errf(http.StatusTooManyRequests, "renderer_busy", "the statement renderer is busy; try again in a few seconds")
		}
	}
	ctx, cancel := context.WithTimeout(r.Context(), 90*time.Second)
	defer cancel()
	retEntry, retNote := s.returnLayoutForPeriod(a.Org.ID, *item) // the editor version in force for the return's period
	req := workforce.ReturnOutputRequest{Return: *item, RuleKey: key, Org: org, Location: loc,
		Dataset: filterDataset(ds, []workforce.Location{loc}, nil), EPFCeiling: in.EPFCeiling, EPFWagesBasis: in.EPFWagesBasis, PreparedAt: s.now(),
		Entry: retEntry}
	if e := s.returnCreditGate(a); e != nil { // phase 2: credits orgs (admin_credits.go)
		return e
	}
	res, gerr := safeGenerate(ctx, s.retgen, req)
	if gerr != nil {
		var re *workforce.ReturnRequestError
		if errors.As(gerr, &re) {
			return errf(http.StatusBadRequest, re.Code, "%s", re.Msg)
		}
		return errf(http.StatusInternalServerError, "generation_failed", "the return file could not be generated: %s", truncate(gerr.Error(), 300))
	}
	if retNote != "" { // warn: the editor layout has no version for this period, so the built-in layout was used
		if res.Note != "" {
			res.Note += " "
		}
		res.Note += "Editor layout not used: " + retNote + "."
	}
	gen := returnGeneration{GenerationID: generationID(a.Org.ID, item.ID, ds.ID, in.EPFCeiling+genBasisKey(in.EPFWagesBasis)), ReturnID: item.ID, OrgID: a.Org.ID,
		LocationID: item.LocationID, Period: item.Period, RuleKey: key, DatasetID: ds.ID, DatasetName: ds.Name, EPFCeiling: in.EPFCeiling, EPFWagesBasis: in.EPFWagesBasis,
		CreatedAt: s.now(), CreatedBy: a.User.ID, Result: *res}
	s.returnsMu.Lock()
	defer s.returnsMu.Unlock()
	for i, f := range res.Files {
		if !returnFileNameRe.MatchString(f.Name) {
			return errf(http.StatusInternalServerError, "generation_failed", "generated file name %q is not storable", f.Name)
		}
		sha, err := s.arts.Put(a.Org.ID, returnArtifact(a.Org.ID, item.ID, gen.GenerationID, f.Name), f.Data)
		if err != nil {
			return repoErr(err)
		}
		gen.Result.Files[i].SHA256, gen.Result.Files[i].Data = sha, nil
	}
	meta, err := json.Marshal(gen)
	if err != nil {
		return storageErr(err)
	}
	if _, err := s.arts.Put(a.Org.ID, returnArtifact(a.Org.ID, item.ID, "", ""), meta); err != nil {
		return repoErr(err)
	}
	s.returnCharge(a, item.ID, gen.GenerationID) // phase 2: credits deducted on success only
	writeJSON(w, http.StatusOK, s.generationView(gen, *item))
	return nil
}

func safeGenerate(ctx context.Context, g workforce.ReturnGenerator, req workforce.ReturnOutputRequest) (res *workforce.ReturnOutputResult, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			res, err = nil, fmt.Errorf("generator panic: %v", rec)
		}
	}()
	res, err = g.Generate(ctx, req)
	if err == nil && res == nil {
		err = errors.New("generator returned no result")
	}
	return res, err
}

func (s *Server) generationView(g returnGeneration, item workforce.ReturnDue) map[string]any {
	files := make([]map[string]any, 0, len(g.Result.Files))
	for _, f := range g.Result.Files {
		files = append(files, map[string]any{"name": f.Name, "content_type": f.ContentType, "size": f.Size, "sha256": f.SHA256,
			"kind": f.Kind, "variant": f.Variant, "lines": f.Lines, "description": f.Description,
			"download_url": apiPrefix + "/returns/" + g.ReturnID + "/files/" + f.Name})
	}
	r := g.Result
	return map[string]any{
		"return": item, "generation_id": g.GenerationID, "rule_key": g.RuleKey,
		"dataset_id": g.DatasetID, "dataset_name": g.DatasetName, "epf_ceiling": g.EPFCeiling, "created_at": g.CreatedAt,
		"format": r.Format, "format_title": r.FormatTitle, "format_version": r.FormatVersion, "status": r.Status,
		"files": files, "lines": r.Lines, "findings": r.Findings, "field_rules": r.FieldRules, "parameters": r.Parameters,
		"totals": r.Totals, "note": workforce.ReturnOutputNote,
		"filing_status_unchanged": "Generating or downloading a file does not mark the return prepared or filed; record that yourself after you file on the portal.",
	}
}

func (s *Server) loadGeneration(orgID, retID string) (returnGeneration, error) {
	var g returnGeneration
	b, err := s.arts.Get(orgID, returnArtifact(orgID, retID, "", ""))
	if err != nil {
		return g, err
	}
	if err := json.Unmarshal(b, &g); err != nil {
		return g, err
	}
	if g.OrgID != orgID || g.ReturnID != retID {
		return g, ErrNotFound
	}
	return g, nil
}

// handleGetReturnGeneration returns the latest generation of a return item.
func (s *Server) handleGetReturnGeneration(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	g, e := s.scopedGeneration(a, p["id"])
	if e != nil {
		return e
	}
	item := workforce.ReturnDue{ID: g.ReturnID, LocationID: g.LocationID, Period: g.Period}
	if it, _ := s.findReturn(a, g.ReturnID); it != nil {
		item = *it
	}
	writeJSON(w, http.StatusOK, s.generationView(g, item))
	return nil
}

func (s *Server) scopedGeneration(a *authCtx, retID string) (returnGeneration, *apiError) {
	if !strings.HasPrefix(retID, "ret_") || len(retID) != 24 || !isLowerHex(retID[4:]) {
		return returnGeneration{}, errNotFoundAPI
	}
	g, err := s.loadGeneration(a.Org.ID, retID)
	if err != nil {
		return g, errNotFoundAPI
	}
	if !a.inScope(g.LocationID) {
		return g, errNotFoundAPI
	}
	return g, nil
}

func isLowerHex(s string) bool {
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

func (s *Server) handleReturnFile(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	g, e := s.scopedGeneration(a, p["id"])
	if e != nil {
		return e
	}
	var file *workforce.ReturnOutputFile
	for i := range g.Result.Files {
		if g.Result.Files[i].Name == p["name"] {
			file = &g.Result.Files[i]
		}
	}
	if file == nil || !returnFileNameRe.MatchString(file.Name) {
		return errNotFoundAPI
	}
	data, err := s.arts.Get(a.Org.ID, returnArtifact(a.Org.ID, g.ReturnID, g.GenerationID, file.Name))
	if err != nil {
		return repoErr(err)
	}
	if sha256Hex(data) != file.SHA256 {
		return errf(http.StatusInternalServerError, "integrity", "stored return file failed its integrity check")
	}
	if e := s.requireApprovedReturnDownload(a, p["id"]); e != nil { // item 3: downloads gated on approval
		return e
	}
	// A return file is charged like a bundle download: once per generation
	// (the same return, dataset and basis), after which every file of it is free.
	if e := s.chargeDownload(a, g.GenerationID); e != nil {
		return e
	}
	w.Header().Set("Content-Type", file.ContentType)
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, file.Name))
	w.Header().Set("X-Content-SHA256", file.SHA256)
	w.Header().Set("X-Records-Note", workforce.ReturnOutputNote)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
	return nil
}

// defaultReturnDataset picks, newest first (ListDatasets is ordered by
// creation time), the dataset holding month records for the item's location
// and period; failing that the newest with any record for the location. An
// upload covering one site must not hide the dataset that holds another
// site's wages. ok is false when no dataset holds the location: the return
// must not be prepared from another location's data (it printed empty files
// marked ready_with_warnings).
func defaultReturnDataset(list []workforce.Dataset, locationID, period string) (workforce.Dataset, bool) {
	for _, exact := range []bool{true, false} {
		for i := len(list) - 1; i >= 0; i-- {
			for _, m := range list[i].Months {
				if m.LocationID == locationID && (!exact || m.Period == period) {
					return list[i], true
				}
			}
		}
	}
	for i := len(list) - 1; i >= 0; i-- {
		if datasetHoldsLocation(list[i], locationID) {
			return list[i], true
		}
	}
	return workforce.Dataset{}, false
}

// datasetHoldsLocation: a month record or an employee at the location.
func datasetHoldsLocation(ds workforce.Dataset, locationID string) bool {
	for _, m := range ds.Months {
		if m.LocationID == locationID {
			return true
		}
	}
	for _, e := range ds.Employees {
		if e.LocationID == locationID {
			return true
		}
	}
	return false
}

// genBasisKey keeps a code_2y ECR apart from the default one in the
// generation id; the default adds nothing, so existing ids are unchanged.
func genBasisKey(b string) string {
	if b == "" {
		return ""
	}
	return "|" + b
}
