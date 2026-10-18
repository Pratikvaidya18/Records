package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"time"

	cp "interim-registers/internal/collectionplan"
)

// Public requests contain choices and revision preconditions only. All evidence,
// rules, applicability, qualifications and entitlements are assembled server-side.
type collectionPublicRequest struct {
	Catalog                   cp.Pin   `json:"catalog"`
	SelectedPacks             []cp.Pin `json:"selected_packs"`
	Period                    string   `json:"period"`
	BatchID                   string   `json:"batch_id,omitempty"`
	ExpectedRevision          *int     `json:"expected_revision,omitempty"`
	ExpectedValidationVersion *int     `json:"expected_validation_version,omitempty"`
	ExpectedSnapshotID        string   `json:"expected_snapshot_id,omitempty"`
}
type collectionContext struct {
	BatchID           string `json:"batch_id"`
	Revision          int    `json:"revision"`
	ValidationVersion int    `json:"validation_version"`
	Period            string `json:"period"`
	Mode              string `json:"mode"`
	PopulationScope   string `json:"population_scope"`
}
type collectionSourceRef struct {
	TableID   string `json:"table_id"`
	FileName  string `json:"file_name"`
	SheetName string `json:"sheet_name"`
	Row       int    `json:"row"`
}
type collectionRecord struct {
	RecordKey string                `json:"record_key"`
	Sources   []collectionSourceRef `json:"sources"`
}
type collectionResponse struct {
	Plan        cp.Plan            `json:"plan"`
	Context     collectionContext  `json:"context"`
	Records     []collectionRecord `json:"records"`
	Limitations []string           `json:"limitations"`
}

func collectionFailure(w http.ResponseWriter, status int, code, message string) {
	reply(w, status, map[string]string{"code": code, "error": message})
}

func collectionRoute(w http.ResponseWriter, r *http.Request) {
	client := r.URL.Query().Get("client_id")
	if !scopeRE.MatchString(client) {
		collectionFailure(w, 400, "CLIENT_REQUIRED", "An explicit synthetic client namespace is required")
		return
	}
	if r.URL.Path == "/api/collection/responses" {
		collectionResponseRoute(w, r, client)
		return
	}
	if r.URL.Path == "/api/collection/catalog" {
		if r.Method != "GET" {
			collectionFailure(w, 405, "METHOD_NOT_ALLOWED", "Use GET")
			return
		}
		reply(w, 200, collectionCatalogDescription())
		return
	}
	if r.URL.Path != "/api/collection/plan" && r.URL.Path != "/api/collection/template.csv" && r.URL.Path != "/api/collection/missing.csv" {
		fail(w, 404, "Not found")
		return
	}
	if r.Method != "POST" {
		collectionFailure(w, 405, "METHOD_NOT_ALLOWED", "Use POST")
		return
	}
	var req collectionPublicRequest
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		collectionFailure(w, 400, "INVALID_COLLECTION_REQUEST", "Invalid collection request; only catalog/pack choices and source revision preconditions are accepted")
		return
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		collectionFailure(w, 400, "INVALID_COLLECTION_REQUEST", "Exactly one JSON request is required")
		return
	}
	cat := syntheticCollectionCatalog()
	if req.Catalog != cat.Pin {
		collectionFailure(w, 409, "CATALOG_VERSION_CHANGED", "Reload the server catalog and explicitly select current pack versions")
		return
	}
	if !validPeriod(req.Period) || len(req.SelectedPacks) == 0 || len(req.SelectedPacks) > len(cat.Packs) {
		collectionFailure(w, 400, "INVALID_COLLECTION_SELECTION", "Select a reporting month and one or more server-provided pack versions")
		return
	}
	available := map[cp.Pin]bool{}
	for _, p := range cat.Packs {
		available[p.Pin] = true
	}
	seen := map[cp.Pin]bool{}
	for _, pin := range req.SelectedPacks {
		if !available[pin] || seen[pin] {
			collectionFailure(w, 409, "PACK_VERSION_CHANGED", "Unknown, outdated or repeated pack version; review current catalog choices")
			return
		}
		seen[pin] = true
	}
	sort.Slice(req.SelectedPacks, func(i, j int) bool { return req.SelectedPacks[i].ID < req.SelectedPacks[j].ID })
	var batch *Batch
	if req.BatchID != "" {
		batch = store.Batches[req.BatchID]
		if batch == nil || batch.ClientID != client {
			collectionFailure(w, 404, "BATCH_NOT_FOUND", "Batch not found for this client")
			return
		}
		if req.ExpectedRevision == nil || *req.ExpectedRevision != batch.Revision || req.ExpectedValidationVersion == nil || *req.ExpectedValidationVersion != batch.ValidationVersion || req.Period != batch.Period {
			collectionFailure(w, 409, "COLLECTION_SOURCE_CHANGED", "Source or validation revision changed. Reload the batch and deliberately rebuild the plan")
			return
		}
	} else if req.ExpectedRevision != nil || req.ExpectedValidationVersion != nil {
		collectionFailure(w, 400, "INVALID_SOURCE_PRECONDITION", "Revision preconditions require a batch")
		return
	}
	if batch != nil {
		rows := 0
		for _, table := range batch.Tables {
			rows += len(table.Rows)
		}
		if rows > 20000 {
			collectionFailure(w, 422, "COLLECTION_CAPACITY_EXCEEDED", "This bounded development planner supports 20,000 source rows per plan; no rows were truncated or marked ready")
			return
		}
	}
	response, err := buildCollectionResponse(client, req, batch)
	if err != nil {
		collectionFailure(w, 422, "COLLECTION_UNAVAILABLE", err.Error())
		return
	}
	if r.URL.Path == "/api/collection/plan" {
		reply(w, 200, response)
		return
	}
	if req.ExpectedSnapshotID == "" || req.ExpectedSnapshotID != response.Plan.SnapshotID {
		collectionFailure(w, 409, "COLLECTION_SNAPSHOT_CHANGED", "Download requires the current reviewed plan snapshot; rebuild the plan and try deliberately")
		return
	}
	if r.URL.Path == "/api/collection/missing.csv" && batch == nil {
		collectionFailure(w, 422, "COLLECTION_SOURCE_REQUIRED", "Import and review source data before requesting missing record values")
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("X-Collection-Snapshot", response.Plan.SnapshotID)
	w.Header().Set("X-Collection-Catalog", cat.Pin.ID+"@"+cat.Pin.Version)
	writer := csv.NewWriter(w)
	if r.URL.Path == "/api/collection/template.csv" {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="synthetic-inputs-%s-%s.csv"`, cat.Pin.Version, response.Plan.SnapshotID[:12]))
		columns := []string{}
		for _, column := range response.Plan.TemplateColumns {
			columns = append(columns, column.FieldID)
		}
		_ = writer.Write(columns) // Header only; never manufacture populated values.
	} else {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="synthetic-missing-only-%s.csv"`, response.Plan.SnapshotID[:12]))
		_ = writer.Write([]string{"snapshot_id", "catalog_version", "batch_id", "source_revision", "validation_version", "reporting_period", "grain_id", "record_key", "source_rows_reference_only", "field_id", "current_state", "reason", "requested_value"})
		sources := map[string]string{}
		for _, record := range response.Records {
			encoded, _ := json.Marshal(record.Sources)
			sources[record.RecordKey] = string(encoded)
		}
		for _, gap := range response.Plan.Gaps {
			row := []string{response.Plan.SnapshotID, cat.Pin.Version, batch.ID, strconv.Itoa(batch.Revision), strconv.Itoa(batch.ValidationVersion), batch.Period, gap.Key.GrainID, gap.Key.RecordKey, sources[gap.Key.RecordKey], gap.Key.FieldID, string(gap.State), gap.Reason, ""}
			for i := range row {
				row[i] = safeCSV(row[i])
			}
			_ = writer.Write(row)
		}
	}
	writer.Flush()
}

func assembleCollectionRequest(client string, public collectionPublicRequest, batch *Batch) (cp.Request, collectionResponse, error) {
	cat := syntheticCollectionCatalog()
	if batch != nil {
		if _, err := collectionSupplementIndex(batch); err != nil {
			return cp.Request{}, collectionResponse{}, err
		}
	}
	ctx := collectionContext{Period: public.Period, Mode: "synthetic-only", PopulationScope: "unknown-until-reviewed-source; never a complete workforce assertion"}
	validationVersion := "unvalidated"
	if batch != nil {
		ctx.BatchID = batch.ID
		ctx.Revision = batch.Revision
		ctx.ValidationVersion = batch.ValidationVersion
		validationVersion = fmt.Sprintf("%s/source:%d/validation:%d", collectionAdapterVersion, batch.Revision, batch.ValidationVersion)
	}
	start, _ := time.Parse("2006-01", public.Period)
	period := cp.Period{Start: start.Format("2006-01-02"), End: start.AddDate(0, 1, 0).Format("2006-01-02")}
	request := cp.Request{Schema: cp.SchemaVersion, Catalog: cat, SelectedPacks: public.SelectedPacks, PurchasedPacks: []cp.Pin{}, ValidationVersion: validationVersion, Universe: cp.Universe{Complete: false}, Targets: []cp.Target{}}
	response := collectionResponse{Context: ctx, Records: []collectionRecord{}, Limitations: collectionLimitations}
	if batch != nil {
		adaptCollectionSource(&request, &response, batch, client, period)
	}
	if len(request.Targets) == 0 {
		request.Targets = []cp.Target{collectionTarget(client, "unresolved-source-scope", period)}
	}
	for _, target := range request.Targets {
		for _, reg := range cat.Registers {
			applicability := cp.Applicable
			if reg.Pin.ID == "synthetic-undetermined-register" {
				applicability = cp.ApplicabilityUnknown
			}
			request.Assessments = append(request.Assessments, cp.Assessment{DecisionVersion: "synthetic-example-decisions-v1", Register: reg.Pin, Target: target, Applicability: applicability, ApplicabilityEvidence: "compiled-synthetic-example-only", Qualification: cp.NotQualified, QualificationEvidence: "no-legal-qualification", Generator: cp.Unsupported})
		}
	}
	return request, response, nil
}

func buildCollectionResponse(client string, public collectionPublicRequest, batch *Batch) (collectionResponse, error) {
	request, response, err := assembleCollectionRequest(client, public, batch)
	if err != nil {
		return response, err
	}
	// Stable hash commits the exact authoritative source snapshot, current catalog,
	// selection and adapter policy. No client-submitted evidence participates.
	raw, err := json.Marshal(struct {
		Request cp.Request
		Batch   *Batch
		Adapter string
	}{request, batch, collectionAdapterVersion})
	if err != nil {
		return response, err
	}
	request.SnapshotID = hash(raw)
	response.Plan, err = cp.Build(request)
	return response, err
}
func collectionTarget(client, est string, period cp.Period) cp.Target {
	return cp.Target{Scope: cp.Scope{TenantID: "synthetic-development", ClientID: client, EntityID: "unqualified-source-entity", EstablishmentID: est}, Period: period}
}
