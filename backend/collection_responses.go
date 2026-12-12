package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	cp "interim-registers/internal/collectionplan"
	"io"
	"net/http"
	"sort"
	"strings"
)

type collectionUpdate struct {
	RecordKey string `json:"record_key"`
	FieldID   string `json:"field_id"`
	Value     string `json:"value"`
}
type collectionResponseRequest struct {
	collectionPublicRequest
	Updates []collectionUpdate `json:"updates"`
}
type CollectionSupplementValue struct {
	RecordKey string `json:"record_key"`
	FieldID   string `json:"field_id"`
	Value     string `json:"value"`
	TableID   string `json:"table_id"`
	Row       int    `json:"row"`
}
type CollectionResponseReceipt struct {
	ID                string                      `json:"id"`
	RequestHash       string                      `json:"request_hash"`
	RawRequest        []byte                      `json:"raw_request"`
	RawSHA256         string                      `json:"raw_sha256"`
	ContentHash       string                      `json:"content_hash"`
	SourceDigest      string                      `json:"source_digest"`
	SnapshotID        string                      `json:"snapshot_id"`
	Catalog           cp.Pin                      `json:"catalog"`
	SourceRevision    int                         `json:"source_revision"`
	ValidationVersion int                         `json:"validation_version"`
	NewRevision       int                         `json:"new_revision"`
	CreatedAt         string                      `json:"created_at"`
	Values            []CollectionSupplementValue `json:"values"`
}
type collectionSourceCell struct {
	TableID string
	Row     int
}
type collectionOverlay struct {
	Value       CollectionSupplementValue
	ReceiptID   string
	ContentHash string
}

func collectionTablesDigest(b *Batch) string {
	raw, _ := json.Marshal(struct {
		BatchID, ClientID, Period string
		Tables                    []Table
	}{b.ID, b.ClientID, b.Period, b.Tables})
	return hash(raw)
}
func collectionReceiptHash(receipt CollectionResponseReceipt) string {
	receipt.ContentHash = ""
	raw, _ := json.Marshal(receipt)
	return hash(raw)
}
func collectionSupplementIndex(b *Batch) (map[collectionSourceCell][]collectionOverlay, error) {
	index := map[collectionSourceCell][]collectionOverlay{}
	if len(b.CollectionResponses) == 0 {
		return index, nil
	}
	digest := collectionTablesDigest(b)
	rows := map[collectionSourceCell]Row{}
	tables := map[string]Table{}
	for _, table := range b.Tables {
		tables[table.ID] = table
		for _, row := range table.Rows {
			rows[collectionSourceCell{table.ID, row.RowNumber}] = row
		}
	}
	seen := map[string]bool{}
	for _, receipt := range b.CollectionResponses {
		if receipt.SourceDigest != digest || receipt.ContentHash != collectionReceiptHash(receipt) || receipt.RawSHA256 != hash(receipt.RawRequest) {
			return nil, fmt.Errorf("Supplemental source evidence or its original mapping/source binding changed; review and re-import before continuing")
		}
		for _, value := range receipt.Values {
			key := value.TableID + "/" + fmt.Sprint(value.Row) + "/" + value.FieldID
			table, ok := tables[value.TableID]
			if !ok || !table.Approved || table.TemplateOnly || table.Grain != "monthly" || seen[key] || collectionJoinField(value.FieldID) {
				return nil, fmt.Errorf("Supplemental source authority is invalid or duplicated")
			}
			seen[key] = true
			row, found := rows[collectionSourceCell{value.TableID, value.Row}]
			if !found {
				return nil, fmt.Errorf("Supplement source row is unavailable")
			}
			for source, field := range table.Mappings {
				if field == value.FieldID && strings.TrimSpace(row.Values[source]) != "" {
					return nil, fmt.Errorf("Supplement cannot replace a populated source value")
				}
			}
			cell := collectionSourceCell{value.TableID, value.Row}
			index[cell] = append(index[cell], collectionOverlay{value, receipt.ID, receipt.ContentHash})
		}
	}
	return index, nil
}
func collectionJoinField(field string) bool {
	return field == "employee_id" || field == "establishment" || field == "period" || field == "date"
}
func collectionApplyOverlay(values map[string]string, overlays []collectionOverlay) {
	for _, overlay := range overlays {
		values[overlay.Value.FieldID] = strings.TrimSpace(overlay.Value.Value)
	}
}
func collectionSourceRowsWithinLimit(b *Batch) bool {
	rows := 0
	for _, table := range b.Tables {
		rows += len(table.Rows)
	}
	return rows <= 20000
}

func collectionResponseRoute(w http.ResponseWriter, r *http.Request, client string) {
	if r.Method != "POST" {
		collectionFailure(w, 405, "METHOD_NOT_ALLOWED", "Use POST")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 1<<20))
	if err != nil {
		collectionFailure(w, 400, "INVALID_COLLECTION_RESPONSE", "Response exceeds 1 MiB")
		return
	}
	var req collectionResponseRequest
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err = decoder.Decode(&req); err != nil {
		collectionFailure(w, 400, "INVALID_COLLECTION_RESPONSE", "Use only the reviewed source/plan pins and string-valued field updates")
		return
	}
	var trailing any
	if decoder.Decode(&trailing) != io.EOF {
		collectionFailure(w, 400, "INVALID_COLLECTION_RESPONSE", "Exactly one JSON response is required")
		return
	}
	cat := syntheticCollectionCatalog()
	if req.Catalog != cat.Pin {
		collectionFailure(w, 409, "CATALOG_VERSION_CHANGED", "Reload the current synthetic catalog")
		return
	}
	available := map[cp.Pin]bool{}
	for _, p := range cat.Packs {
		available[p.Pin] = true
	}
	seenPacks := map[cp.Pin]bool{}
	if len(req.SelectedPacks) == 0 || len(req.SelectedPacks) > len(cat.Packs) {
		collectionFailure(w, 400, "INVALID_COLLECTION_SELECTION", "Choose current pack versions")
		return
	}
	for _, pin := range req.SelectedPacks {
		if !available[pin] || seenPacks[pin] {
			collectionFailure(w, 409, "PACK_VERSION_CHANGED", "Review current pack versions")
			return
		}
		seenPacks[pin] = true
	}
	if len(req.Updates) == 0 || len(req.Updates) > 500 {
		collectionFailure(w, 400, "INVALID_COLLECTION_RESPONSE", "Supply 1 to 500 explicitly reviewed missing values")
		return
	}
	b := store.Batches[req.BatchID]
	if b == nil || b.ClientID != client {
		collectionFailure(w, 404, "BATCH_NOT_FOUND", "Batch not found for this client")
		return
	}
	if !collectionSourceRowsWithinLimit(b) {
		collectionFailure(w, 422, "COLLECTION_CAPACITY_EXCEEDED", "Planner supports at most 20,000 source rows; no response was applied")
		return
	}
	sort.Slice(req.SelectedPacks, func(i, j int) bool { return req.SelectedPacks[i].ID < req.SelectedPacks[j].ID })
	sort.Slice(req.Updates, func(i, j int) bool {
		if req.Updates[i].RecordKey != req.Updates[j].RecordKey {
			return req.Updates[i].RecordKey < req.Updates[j].RecordKey
		}
		return req.Updates[i].FieldID < req.Updates[j].FieldID
	})
	canonical, _ := json.Marshal(req)
	requestHash := hash(canonical)
	if _, err := collectionSupplementIndex(b); err != nil {
		collectionFailure(w, 409, "SUPPLEMENT_SOURCE_CHANGED", err.Error())
		return
	}
	// Exact successful retries are read-only, even when their original preconditions
	// are now old. Different requests must pass the current revision and gap checks.
	for _, receipt := range b.CollectionResponses {
		if receipt.RequestHash == requestHash {
			collectionResponseResult(w, 200, b, req.collectionPublicRequest, receipt, true)
			return
		}
	}
	if req.ExpectedRevision == nil || *req.ExpectedRevision != b.Revision || req.ExpectedValidationVersion == nil || *req.ExpectedValidationVersion != b.ValidationVersion || req.Period != b.Period {
		collectionFailure(w, 409, "COLLECTION_SOURCE_CHANGED", "Reload the run and rebuild the plan; no values were applied")
		return
	}
	current, err := buildCollectionResponse(client, req.collectionPublicRequest, b)
	if err != nil {
		collectionFailure(w, 422, "COLLECTION_UNAVAILABLE", err.Error())
		return
	}
	if req.ExpectedSnapshotID == "" || req.ExpectedSnapshotID != current.Plan.SnapshotID {
		collectionFailure(w, 409, "COLLECTION_SNAPSHOT_CHANGED", "The reviewed plan changed; no values were applied")
		return
	}
	gaps := map[string]cp.Gap{}
	for _, gap := range current.Plan.Gaps {
		gaps[gap.Key.RecordKey+"/"+gap.Key.FieldID] = gap
	}
	records := map[string]collectionRecord{}
	for _, record := range current.Records {
		records[record.RecordKey] = record
	}
	values := []CollectionSupplementValue{}
	seen := map[string]bool{}
	for _, update := range req.Updates {
		key := update.RecordKey + "/" + update.FieldID
		gap, exists := gaps[key]
		record := records[update.RecordKey]
		if seen[key] {
			collectionFailure(w, 400, "DUPLICATE_RESPONSE_FIELD", "Each record/field may be supplied once")
			return
		}
		seen[key] = true
		if !exists || collectionJoinField(update.FieldID) || (gap.State != cp.Missing && gap.State != cp.Unmapped) {
			collectionFailure(w, 422, "RESPONSE_FIELD_NOT_FILLABLE", "Only current missing or unmapped non-identity fields can be filled; confirmed, invalid or conflicting values require separate source review")
			return
		}
		joined := len(gap.JoinContext) == 3
		for _, join := range gap.JoinContext {
			joined = joined && join.State == cp.Confirmed && join.ReuseConfirmed
		}
		if !joined || len(record.Sources) != 1 {
			collectionFailure(w, 422, "RESPONSE_SOURCE_AUTHORITY_REQUIRED", "This fill-only slice requires confirmed join keys and exactly one reviewed monthly source row; ambiguous or multi-source records need source-authority review")
			return
		}
		if strings.TrimSpace(update.Value) == "" || len(update.Value) > 1000 || !validSourceIdentifier(update.Value) {
			collectionFailure(w, 422, "INVALID_RESPONSE_VALUE", "Provide an explicit nonblank value of at most 1,000 UTF-8 bytes without control characters")
			return
		}
		source := record.Sources[0]
		values = append(values, CollectionSupplementValue{update.RecordKey, update.FieldID, update.Value, source.TableID, source.Row})
	}
	// Preserve exact raw response bytes and a hash-pinned, append-only authority
	// decision. Original source bytes/cells and named templates remain unchanged.
	receipt := CollectionResponseReceipt{ID: id(), RequestHash: requestHash, RawRequest: append([]byte{}, raw...), RawSHA256: hash(raw), SourceDigest: collectionTablesDigest(b), SnapshotID: current.Plan.SnapshotID, Catalog: cat.Pin, SourceRevision: b.Revision, ValidationVersion: b.ValidationVersion, NewRevision: b.Revision + 1, CreatedAt: now(), Values: values}
	receipt.ContentHash = collectionReceiptHash(receipt)
	encoded, _ := json.Marshal(b)
	var candidate Batch
	if json.Unmarshal(encoded, &candidate) != nil {
		collectionFailure(w, 500, "RESPONSE_SNAPSHOT_FAILED", "Cannot snapshot source state")
		return
	}
	candidate.CollectionResponses = append(candidate.CollectionResponses, receipt)
	candidate.Revision++
	candidate.OutputBlockers = nil
	validate(&candidate)
	nextReq := req.collectionPublicRequest
	nextReq.ExpectedRevision = &candidate.Revision
	nextReq.ExpectedValidationVersion = &candidate.ValidationVersion
	nextReq.ExpectedSnapshotID = ""
	next, err := buildCollectionResponse(client, nextReq, &candidate)
	if err != nil {
		collectionFailure(w, 422, "RESPONSE_VALIDATION_FAILED", err.Error())
		return
	}
	confirmed := map[string]bool{}
	for _, key := range next.Plan.PreserveConfirmed {
		confirmed[key.RecordKey+"/"+key.FieldID] = true
	}
	for key := range seen {
		if !confirmed[key] {
			collectionFailure(w, 422, "RESPONSE_VALIDATION_FAILED", "The proposed values did not pass current numeric, currency, range or source checks. Review dependent missing fields and retry deliberately; no values were saved")
			return
		}
	}
	store.Batches[b.ID] = &candidate
	if err = save(); err != nil {
		store.Batches[b.ID] = b
		collectionFailure(w, 500, "RESPONSE_PERSISTENCE_FAILED", "Could not save supplemental evidence; no in-memory values were committed")
		return
	}
	reply(w, 201, map[string]any{"batch": &candidate, "collection": next, "receipt": receipt, "duplicate": false})
}
func collectionResponseResult(w http.ResponseWriter, status int, b *Batch, req collectionPublicRequest, receipt CollectionResponseReceipt, duplicate bool) {
	req.ExpectedRevision = &b.Revision
	req.ExpectedValidationVersion = &b.ValidationVersion
	req.ExpectedSnapshotID = ""
	result, err := buildCollectionResponse(b.ClientID, req, b)
	if err != nil {
		collectionFailure(w, 409, "SUPPLEMENT_SOURCE_CHANGED", err.Error())
		return
	}
	reply(w, status, map[string]any{"batch": b, "collection": result, "receipt": receipt, "duplicate": duplicate})
}
