package main

// Register layouts are schema-only, client-scoped development drafts. Nothing
// in this file applies a layout to employee data, renders, approves, or publishes
// it. The main handler owns the mutex, snapshot rollback, and atomic save boundary.
import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const registerLayoutRoot = "/api/register-layouts"
const registerLayoutSchema = "register-layout-v1"
const registerLayoutRequestLimit = 128 << 10

//go:embed register_layout_catalogue.v1.json
var registerLayoutCatalogueJSON []byte

// The embedded catalogue is trusted build input. Additional provenance and
// display metadata remain in the catalogue response, without becoming executable
// instructions or authorization for any runtime operation.
type registerLayoutCatalogue struct {
	SchemaVersion string `json:"schema_version"`
	Entries       []struct {
		ID string `json:"id"`
	} `json:"entries"`
	Fields   []registerLayoutField `json:"fields"`
	Starters []struct {
		ID      string `json:"id"`
		Version int    `json:"version"`
	} `json:"starters"`
}

type registerLayoutField struct {
	Key      string `json:"key"`
	Type     string `json:"type"`
	Unit     string `json:"unit"`
	AllowSum bool   `json:"allow_sum"`
}

type RegisterLayoutHeading struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

type RegisterLayoutColumn struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Type  string `json:"type"`
	Field string `json:"field"`
	Total string `json:"total"`
	Unit  string `json:"unit"`
}

type RegisterLayoutOrigin struct {
	Kind    string `json:"kind"`
	ID      string `json:"id"`
	Version int    `json:"version"`
}

type RegisterLayoutDraft struct {
	SchemaVersion string                  `json:"schema_version"`
	CatalogueID   string                  `json:"catalogue_id"`
	Title         string                  `json:"title"`
	Language      string                  `json:"language"`
	IntendedScope string                  `json:"intended_scope"`
	EffectiveFrom string                  `json:"effective_from"`
	EffectiveTo   string                  `json:"effective_to"`
	Headings      []RegisterLayoutHeading `json:"headings"`
	Columns       []RegisterLayoutColumn  `json:"columns"`
	Origin        RegisterLayoutOrigin    `json:"origin"`
	Notes         string                  `json:"notes"`
}

type RegisterLayoutReview struct {
	Decision    string `json:"decision"`
	Acknowledge bool   `json:"acknowledge"`
	Note        string `json:"note"`
}

type RegisterLayoutVersion struct {
	ID             string                `json:"id"`
	Version        int                   `json:"version"`
	ClientID       string                `json:"client_id"`
	Draft          RegisterLayoutDraft   `json:"draft"`
	Status         string                `json:"status"`
	CreatedAt      string                `json:"created_at"`
	LegalQualified bool                  `json:"legal_qualified"`
	Published      bool                  `json:"published"`
	Review         *RegisterLayoutReview `json:"review,omitempty"`
}

type RegisterLayoutStore map[string][]RegisterLayoutVersion

type registerLayoutWriteRequest struct {
	ExpectedVersion *int                 `json:"expected_version"`
	Draft           *RegisterLayoutDraft `json:"draft"`
}

type registerLayoutReviewRequest struct {
	ExpectedVersion *int   `json:"expected_version"`
	Decision        string `json:"decision"`
	Acknowledge     bool   `json:"acknowledge"`
	Note            string `json:"note"`
}

type registerLayoutError struct {
	status        int
	code, message string
}

func (e *registerLayoutError) Error() string { return e.message }

func layoutError(status int, code, message string) error {
	return &registerLayoutError{status: status, code: code, message: message}
}

func replyRegisterLayoutError(w http.ResponseWriter, err error) {
	if e, ok := err.(*registerLayoutError); ok {
		reply(w, e.status, map[string]string{"error": e.message, "code": e.code})
		return
	}
	fail(w, 500, "Register layout operation failed")
}

func loadRegisterLayoutCatalogue() (registerLayoutCatalogue, error) {
	var catalogue registerLayoutCatalogue
	if err := json.Unmarshal(registerLayoutCatalogueJSON, &catalogue); err != nil || catalogue.SchemaVersion != "register-layout-catalogue-v1" || len(catalogue.Entries) == 0 || len(catalogue.Fields) == 0 {
		return catalogue, layoutError(500, "LAYOUT_CATALOGUE_UNAVAILABLE", "Embedded register layout catalogue is invalid")
	}
	return catalogue, nil
}

func cloneRegisterLayoutDraft(d RegisterLayoutDraft) RegisterLayoutDraft {
	d.Headings = append([]RegisterLayoutHeading(nil), d.Headings...)
	d.Columns = append([]RegisterLayoutColumn(nil), d.Columns...)
	return d
}

func cloneRegisterLayoutVersion(v RegisterLayoutVersion) RegisterLayoutVersion {
	v.Draft = cloneRegisterLayoutDraft(v.Draft)
	if v.Review != nil {
		r := *v.Review
		v.Review = &r
	}
	return v
}

func registerLayoutHead(s RegisterLayoutStore, client, layoutID string) (RegisterLayoutVersion, error) {
	versions := s[layoutID]
	if len(versions) == 0 {
		return RegisterLayoutVersion{}, layoutError(404, "LAYOUT_NOT_FOUND", "Register layout not found for this client")
	}
	v := versions[len(versions)-1]
	if v.ID != layoutID || v.ClientID != client {
		return RegisterLayoutVersion{}, layoutError(404, "LAYOUT_NOT_FOUND", "Register layout not found for this client")
	}
	return cloneRegisterLayoutVersion(v), nil
}

// Plain Unicode text is stored as text, never interpreted as HTML or a formula.
// Strings are not silently rewritten, preserving reviewer-visible metadata.
func registerLayoutText(s string, max int, required bool) bool {
	if !utf8.ValidString(s) || utf8.RuneCountInString(s) > max || required && strings.TrimSpace(s) == "" {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func registerLayoutDate(value string) bool {
	if value == "" {
		return true
	}
	parsed, err := time.Parse("2006-01-02", value)
	return err == nil && parsed.Format("2006-01-02") == value && parsed.Year() >= 1
}

func validateRegisterLayoutDraft(d RegisterLayoutDraft, catalogue registerLayoutCatalogue, s RegisterLayoutStore, client string) error {
	bad := func(message string) error { return layoutError(400, "INVALID_LAYOUT_DRAFT", message) }
	if d.SchemaVersion != registerLayoutSchema {
		return bad("schema_version must be register-layout-v1")
	}
	knownCatalogue := false
	for _, entry := range catalogue.Entries {
		knownCatalogue = knownCatalogue || entry.ID == d.CatalogueID
	}
	if !knownCatalogue {
		return bad("catalogue_id must identify a supplied register catalogue row")
	}
	if !registerLayoutText(d.Title, 200, true) || !registerLayoutText(d.Notes, 2000, false) {
		return bad("Use a title of 1–200 characters and notes of at most 2000 characters, without control characters")
	}
	if d.Language != "en" && d.Language != "kn" && d.Language != "hi" {
		return bad("language must be en, kn, or hi")
	}
	if d.IntendedScope != "client" && d.IntendedScope != "global_candidate" {
		return bad("intended_scope must be client or global_candidate; both remain client-scoped drafts")
	}
	if !registerLayoutDate(d.EffectiveFrom) || !registerLayoutDate(d.EffectiveTo) || d.EffectiveTo != "" && (d.EffectiveFrom == "" || d.EffectiveTo < d.EffectiveFrom) {
		return bad("Use valid YYYY-MM-DD dates; an end date requires a start date and cannot precede it")
	}
	if len(d.Headings) < 1 || len(d.Headings) > 12 || len(d.Columns) < 1 || len(d.Columns) > 64 {
		return bad("A draft requires 1–12 headings and 1–64 columns")
	}
	headingIDs := map[string]bool{}
	for _, h := range d.Headings {
		if !scopeRE.MatchString(h.ID) || headingIDs[h.ID] || !registerLayoutText(h.Label, 200, true) {
			return bad("Headings require unique 1–64 character identifiers and labels of 1–200 characters without controls")
		}
		headingIDs[h.ID] = true
	}
	fields := map[string]registerLayoutField{}
	for _, f := range catalogue.Fields {
		fields[f.Key] = f
	}
	columnIDs := map[string]bool{}
	for _, c := range d.Columns {
		if !scopeRE.MatchString(c.ID) || headingIDs[c.ID] || columnIDs[c.ID] || !registerLayoutText(c.Label, 200, true) {
			return bad("Columns require 1–64 character identifiers distinct from all headings and columns, and labels of 1–200 characters without controls")
		}
		columnIDs[c.ID] = true
		if c.Type != "text" && c.Type != "date" && c.Type != "decimal" {
			return bad("Column type must be text, date, or decimal; expressions are unavailable")
		}
		if c.Unit != "" && c.Unit != "INR" && c.Unit != "days" && c.Unit != "count" {
			return bad("Column unit must be empty, INR, days, or count")
		}
		if c.Type != "decimal" && c.Unit != "" {
			return bad("Only decimal columns can declare a numeric unit")
		}
		if c.Total != "none" && c.Total != "sum" && c.Total != "count" {
			return bad("Column total must be none, sum, or count; formulas are unavailable")
		}
		field, mapped := fields[c.Field]
		if c.Field != "" && (!mapped || c.Type != field.Type || c.Unit != field.Unit) {
			return bad("Each mapped column must match its internal field's declared type and unit")
		}
		if c.Total == "sum" && (!mapped || !field.AllowSum || c.Type != "decimal" || c.Unit == "" || c.Unit != field.Unit) {
			return bad("Sum requires an explicitly mapped summable decimal field with the same nonempty canonical unit")
		}
		if c.Total == "count" && !mapped {
			return bad("Count requires an explicit internal field mapping")
		}
	}
	switch d.Origin.Kind {
	case "blank":
		if d.Origin.ID != "" || d.Origin.Version != 0 {
			return bad("A blank origin must have an empty id and version zero")
		}
	case "starter":
		for _, starter := range catalogue.Starters {
			if starter.ID == d.Origin.ID && starter.Version == d.Origin.Version && starter.Version > 0 {
				return nil
			}
		}
		return bad("Starter origin must identify an exact supplied starter version")
	case "draft":
		if !scopeRE.MatchString(d.Origin.ID) || d.Origin.Version < 1 {
			return bad("Draft origin requires a valid id and positive version")
		}
		versions := s[d.Origin.ID]
		if d.Origin.Version > len(versions) {
			return bad("Draft origin is unavailable for this client")
		}
		origin := versions[d.Origin.Version-1]
		if origin.ID != d.Origin.ID || origin.Version != d.Origin.Version || origin.ClientID != client {
			return bad("Draft origin is unavailable for this client")
		}
	default:
		return bad("Origin kind must be blank, starter, or draft")
	}
	return nil
}

// Reject both unknown and case-aliased keys recursively. Go's ordinary typed
// decoder alone accepts case-insensitive field names, so it is insufficient for
// this schema-only endpoint. Duplicate keys are rejected before this pass.
func registerLayoutExactJSON(raw json.RawMessage, shape reflect.Type) error {
	if bytes.Equal(bytes.TrimSpace(raw), []byte("null")) {
		return fmt.Errorf("null is not a layout value")
	}
	for shape.Kind() == reflect.Pointer {
		shape = shape.Elem()
	}
	switch shape.Kind() {
	case reflect.Struct:
		var object map[string]json.RawMessage
		if err := json.Unmarshal(raw, &object); err != nil {
			return err
		}
		allowed := map[string]reflect.Type{}
		for i := 0; i < shape.NumField(); i++ {
			field := shape.Field(i)
			allowed[strings.Split(field.Tag.Get("json"), ",")[0]] = field.Type
		}
		for key, value := range object {
			fieldType, ok := allowed[key]
			if !ok {
				return fmt.Errorf("unsupported layout property")
			}
			if err := registerLayoutExactJSON(value, fieldType); err != nil {
				return err
			}
		}
	case reflect.Slice:
		var values []json.RawMessage
		if err := json.Unmarshal(raw, &values); err != nil {
			return err
		}
		for _, value := range values {
			if err := registerLayoutExactJSON(value, shape.Elem()); err != nil {
				return err
			}
		}
	}
	return nil
}

func decodeRegisterLayoutRequest(w http.ResponseWriter, r *http.Request, request any) error {
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, registerLayoutRequestLimit))
	if err != nil {
		return layoutError(400, "INVALID_LAYOUT_REQUEST", "Layout request exceeds its bounded JSON size or could not be read")
	}
	if !utf8.Valid(raw) || !collectionUniqueJSON(raw) || registerLayoutExactJSON(raw, reflect.TypeOf(request)) != nil {
		return layoutError(400, "INVALID_LAYOUT_REQUEST", "Use one JSON object with only the exact supported properties; duplicate, null, and unknown values are rejected")
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(request); err != nil {
		return layoutError(400, "INVALID_LAYOUT_REQUEST", "Layout request contains an invalid value or unsupported property")
	}
	return nil
}

func registerLayoutRoute(w http.ResponseWriter, r *http.Request, layouts *RegisterLayoutStore) {
	if r.URL.Path == registerLayoutRoot+"/catalogue" {
		if r.Method != http.MethodGet {
			fail(w, 405, "Use GET")
			return
		}
		if _, err := loadRegisterLayoutCatalogue(); err != nil {
			replyRegisterLayoutError(w, err)
			return
		}
		reply(w, 200, json.RawMessage(registerLayoutCatalogueJSON))
		return
	}
	clientValues := r.URL.Query()["client_id"]
	if len(clientValues) != 1 || !scopeRE.MatchString(clientValues[0]) {
		fail(w, 400, "One explicit client_id (letters, digits, hyphen, underscore) is required")
		return
	}
	client := clientValues[0]
	if r.URL.Path == registerLayoutRoot {
		switch r.Method {
		case http.MethodGet:
			out := []RegisterLayoutVersion{}
			for key := range *layouts {
				if head, err := registerLayoutHead(*layouts, client, key); err == nil {
					out = append(out, head)
				}
			}
			sort.Slice(out, func(i, j int) bool {
				if out[i].CreatedAt == out[j].CreatedAt {
					return out[i].ID < out[j].ID
				}
				return out[i].CreatedAt > out[j].CreatedAt
			})
			reply(w, 200, map[string]any{"layouts": out})
		case http.MethodPost:
			registerLayoutWrite(w, r, layouts, client, "")
		default:
			fail(w, 405, "Use GET or POST")
		}
		return
	}
	path := strings.TrimPrefix(r.URL.Path, registerLayoutRoot+"/")
	parts := strings.Split(path, "/")
	if len(parts) < 1 || len(parts) > 2 || !scopeRE.MatchString(parts[0]) || len(parts) == 2 && parts[1] != "review" {
		fail(w, 404, "Register layout route not found")
		return
	}
	head, err := registerLayoutHead(*layouts, client, parts[0])
	if err != nil {
		replyRegisterLayoutError(w, err)
		return
	}
	if len(parts) == 2 {
		if r.Method != http.MethodPost {
			fail(w, 405, "Use POST")
			return
		}
		registerLayoutRequestReview(w, r, layouts, client, head)
		return
	}
	switch r.Method {
	case http.MethodGet:
		versions := []RegisterLayoutVersion{}
		for _, version := range (*layouts)[head.ID] {
			// Fail closed if a manually corrupted development store mixes owners.
			if version.ClientID != client || version.ID != head.ID {
				fail(w, 500, "Register layout history is inconsistent")
				return
			}
			versions = append(versions, cloneRegisterLayoutVersion(version))
		}
		reply(w, 200, map[string]any{"versions": versions})
	case http.MethodPut:
		registerLayoutWrite(w, r, layouts, client, head.ID)
	default:
		fail(w, 405, "Use GET or PUT")
	}
}

func registerLayoutWrite(w http.ResponseWriter, r *http.Request, layouts *RegisterLayoutStore, client, layoutID string) {
	var req registerLayoutWriteRequest
	if err := decodeRegisterLayoutRequest(w, r, &req); err != nil {
		replyRegisterLayoutError(w, err)
		return
	}
	if req.ExpectedVersion == nil || req.Draft == nil || *req.ExpectedVersion < 0 {
		fail(w, 400, "An explicit expected_version and draft are required")
		return
	}
	version := 1
	status := http.StatusCreated
	if layoutID == "" {
		if *req.ExpectedVersion != 0 {
			replyRegisterLayoutError(w, layoutError(409, "LAYOUT_VERSION_CONFLICT", "A new layout requires expected_version zero"))
			return
		}
		layoutID = id()
		for _, exists := (*layouts)[layoutID]; exists; _, exists = (*layouts)[layoutID] {
			layoutID = id()
		}
	} else {
		head, err := registerLayoutHead(*layouts, client, layoutID)
		if err != nil {
			replyRegisterLayoutError(w, err)
			return
		}
		if *req.ExpectedVersion != head.Version {
			replyRegisterLayoutError(w, layoutError(409, "LAYOUT_VERSION_CONFLICT", "Layout changed; reload its latest version before saving"))
			return
		}
		version = head.Version + 1
		status = http.StatusOK
	}
	catalogue, err := loadRegisterLayoutCatalogue()
	if err == nil {
		err = validateRegisterLayoutDraft(*req.Draft, catalogue, *layouts, client)
	}
	if err != nil {
		replyRegisterLayoutError(w, err)
		return
	}
	v := RegisterLayoutVersion{ID: layoutID, Version: version, ClientID: client, Draft: cloneRegisterLayoutDraft(*req.Draft), Status: "draft", CreatedAt: now(), LegalQualified: false, Published: false}
	if *layouts == nil {
		*layouts = RegisterLayoutStore{}
	}
	(*layouts)[layoutID] = append((*layouts)[layoutID], v)
	if err := save(); err != nil {
		fail(w, 500, "Cannot persist register layout draft")
		return
	}
	reply(w, status, cloneRegisterLayoutVersion(v))
}

func registerLayoutRequestReview(w http.ResponseWriter, r *http.Request, layouts *RegisterLayoutStore, client string, head RegisterLayoutVersion) {
	var req registerLayoutReviewRequest
	if err := decodeRegisterLayoutRequest(w, r, &req); err != nil {
		replyRegisterLayoutError(w, err)
		return
	}
	if req.ExpectedVersion == nil || *req.ExpectedVersion < 1 {
		fail(w, 400, "An explicit positive expected_version is required")
		return
	}
	if *req.ExpectedVersion != head.Version {
		replyRegisterLayoutError(w, layoutError(409, "LAYOUT_VERSION_CONFLICT", "Layout changed; reload its latest version before requesting review"))
		return
	}
	if req.Decision != "request_review" || !req.Acknowledge || !registerLayoutText(req.Note, 2000, true) {
		fail(w, 400, "Only request_review is available; explicit acknowledgement and a note of 1–2000 characters without controls are required")
		return
	}
	if head.Status != "draft" {
		replyRegisterLayoutError(w, layoutError(409, "LAYOUT_REVIEW_ALREADY_REQUESTED", "Review is already requested; save a new draft version before requesting another review"))
		return
	}
	catalogue, err := loadRegisterLayoutCatalogue()
	if err == nil {
		err = validateRegisterLayoutDraft(head.Draft, catalogue, *layouts, client)
	}
	if err != nil {
		replyRegisterLayoutError(w, err)
		return
	}
	if head.Draft.EffectiveFrom == "" {
		replyRegisterLayoutError(w, layoutError(422, "LAYOUT_REVIEW_BLOCKED", "Declare an effective start date before requesting development review"))
		return
	}
	for _, column := range head.Draft.Columns {
		if column.Field == "" {
			replyRegisterLayoutError(w, layoutError(422, "LAYOUT_REVIEW_BLOCKED", "Map every column to a compatible internal field before requesting development review"))
			return
		}
	}
	v := cloneRegisterLayoutVersion(head)
	v.Version++
	v.Status = "review_requested"
	v.CreatedAt = now()
	v.LegalQualified = false
	v.Published = false
	v.Review = &RegisterLayoutReview{Decision: "request_review", Acknowledge: true, Note: req.Note}
	(*layouts)[head.ID] = append((*layouts)[head.ID], v)
	if err := save(); err != nil {
		fail(w, 500, "Cannot persist register layout review request")
		return
	}
	reply(w, 200, cloneRegisterLayoutVersion(v))
}
