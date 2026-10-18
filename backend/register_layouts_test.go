package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func registerLayoutTestSetup(t *testing.T) {
	t.Helper()
	previousStore, previousDir := store, dataDir
	store = Store{}
	dataDir = t.TempDir()
	t.Cleanup(func() { store, dataDir = previousStore, previousDir })
}

func registerLayoutTestDraft() RegisterLayoutDraft {
	return RegisterLayoutDraft{
		SchemaVersion: registerLayoutSchema, CatalogueID: "REGISTER_MASTER:2",
		Title: "Development wage layout", Language: "en", IntendedScope: "client",
		EffectiveFrom: "2026-10-01", Headings: []RegisterLayoutHeading{{ID: "heading-1", Label: "Wages"}},
		Columns: []RegisterLayoutColumn{
			{ID: "employee", Label: "Employee identifier", Type: "text", Field: "employee_id", Total: "count", Unit: ""},
			{ID: "gross", Label: "Gross wages", Type: "decimal", Field: "gross_wages", Total: "sum", Unit: "INR"},
		},
		Origin: RegisterLayoutOrigin{Kind: "blank"}, Notes: "Schema metadata only",
	}
}

func registerLayoutTestJSON(t *testing.T, value any) []byte {
	t.Helper()
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func registerLayoutTestRequest(method, path string, raw []byte) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	handler(w, httptest.NewRequest(method, path, bytes.NewReader(raw)))
	return w
}

func registerLayoutTestWrite(t *testing.T, method, path string, expected int, draft RegisterLayoutDraft, status int) RegisterLayoutVersion {
	t.Helper()
	w := registerLayoutTestRequest(method, path, registerLayoutTestJSON(t, map[string]any{"expected_version": expected, "draft": draft}))
	if w.Code != status {
		t.Fatalf("%s %s: got %d, want %d: %s", method, path, w.Code, status, w.Body.String())
	}
	var version RegisterLayoutVersion
	if status < 300 {
		if err := json.Unmarshal(w.Body.Bytes(), &version); err != nil {
			t.Fatal(err)
		}
	}
	return version
}

func registerLayoutTestReview(t *testing.T, layoutID, client string, expected int, status int) RegisterLayoutVersion {
	t.Helper()
	w := registerLayoutTestRequest("POST", registerLayoutRoot+"/"+layoutID+"/review?client_id="+client, registerLayoutTestJSON(t, map[string]any{
		"expected_version": expected, "decision": "request_review", "acknowledge": true, "note": "Check this development-only schema",
	}))
	if w.Code != status {
		t.Fatalf("review: got %d, want %d: %s", w.Code, status, w.Body.String())
	}
	var version RegisterLayoutVersion
	if status < 300 {
		if err := json.Unmarshal(w.Body.Bytes(), &version); err != nil {
			t.Fatal(err)
		}
	}
	return version
}

func TestRegisterLayoutCatalogueIsSuppliedMetadataOnly(t *testing.T) {
	registerLayoutTestSetup(t)
	w := registerLayoutTestRequest("GET", registerLayoutRoot+"/catalogue", nil)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var catalogue struct {
		SchemaVersion string `json:"schema_version"`
		Entries       []struct {
			ID                string `json:"id"`
			LegalQualified    bool   `json:"legal_qualified"`
			GenerationEnabled bool   `json:"generation_enabled"`
		} `json:"entries"`
		Fields   []registerLayoutField `json:"fields"`
		Starters []struct {
			ID         string                 `json:"id"`
			Version    int                    `json:"version"`
			SourceKind string                 `json:"source_kind"`
			Columns    []RegisterLayoutColumn `json:"columns"`
		} `json:"starters"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &catalogue); err != nil {
		t.Fatal(err)
	}
	if catalogue.SchemaVersion != "register-layout-catalogue-v1" || len(catalogue.Entries) != 1519 || len(catalogue.Fields) != 28 || len(catalogue.Starters) != 6 {
		t.Fatal("supplied catalogue reconciliation changed")
	}
	seen := map[string]bool{}
	for _, entry := range catalogue.Entries {
		if entry.ID == "" || seen[entry.ID] || entry.LegalQualified || entry.GenerationEnabled {
			t.Fatal("duplicate row or qualification leaked", entry)
		}
		seen[entry.ID] = true
	}
	for _, starter := range catalogue.Starters {
		if starter.ID == "" || starter.Version != 1 || starter.SourceKind != "column_metadata_only" {
			t.Fatal("starter provenance lost")
		}
		for _, column := range starter.Columns {
			if column.Field != "" || column.Total != "none" || column.Type != "text" || column.Unit != "" {
				t.Fatal("catalogue source labels were converted into unreviewed internal mappings")
			}
		}
	}
	if w.Header().Get("Cache-Control") != "no-store" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("normal API response protections missing")
	}
	if got := registerLayoutTestRequest("POST", registerLayoutRoot+"/catalogue", []byte(`{}`)); got.Code != 405 {
		t.Fatal("catalogue became writable")
	}
}

func TestRegisterLayoutValidationBoundaries(t *testing.T) {
	catalogue, err := loadRegisterLayoutCatalogue()
	if err != nil {
		t.Fatal(err)
	}
	valid := registerLayoutTestDraft()
	if err := validateRegisterLayoutDraft(valid, catalogue, nil, "client-a"); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name   string
		change func(*RegisterLayoutDraft)
	}{
		{"schema", func(d *RegisterLayoutDraft) { d.SchemaVersion = "register-layout-v2" }},
		{"unknown catalogue", func(d *RegisterLayoutDraft) { d.CatalogueID = "REGISTER_MASTER:999999" }},
		{"empty title", func(d *RegisterLayoutDraft) { d.Title = "  " }},
		{"title limit", func(d *RegisterLayoutDraft) { d.Title = strings.Repeat("ಕ", 201) }},
		{"title controls", func(d *RegisterLayoutDraft) { d.Title = "Two\nlines" }},
		{"notes controls", func(d *RegisterLayoutDraft) { d.Notes = "metadata\tvalue" }},
		{"notes limit", func(d *RegisterLayoutDraft) { d.Notes = strings.Repeat("x", 2001) }},
		{"language", func(d *RegisterLayoutDraft) { d.Language = "fr" }},
		{"scope", func(d *RegisterLayoutDraft) { d.IntendedScope = "global" }},
		{"date format", func(d *RegisterLayoutDraft) { d.EffectiveFrom = "2026-1-1" }},
		{"date invalid", func(d *RegisterLayoutDraft) { d.EffectiveFrom = "2026-02-30" }},
		{"date zero year", func(d *RegisterLayoutDraft) { d.EffectiveFrom = "0000-01-01" }},
		{"date reversed", func(d *RegisterLayoutDraft) { d.EffectiveTo = "2026-09-30" }},
		{"end without start", func(d *RegisterLayoutDraft) { d.EffectiveFrom = ""; d.EffectiveTo = "2026-10-31" }},
		{"no headings", func(d *RegisterLayoutDraft) { d.Headings = nil }},
		{"many headings", func(d *RegisterLayoutDraft) {
			for len(d.Headings) < 13 {
				d.Headings = append(d.Headings, RegisterLayoutHeading{ID: fmt.Sprint("h", len(d.Headings)), Label: "Heading"})
			}
		}},
		{"duplicate heading", func(d *RegisterLayoutDraft) { d.Headings = append(d.Headings, d.Headings[0]) }},
		{"invalid heading id", func(d *RegisterLayoutDraft) { d.Headings[0].ID = "unsafe.id" }},
		{"heading controls", func(d *RegisterLayoutDraft) { d.Headings[0].Label = "Label\u0000" }},
		{"no columns", func(d *RegisterLayoutDraft) { d.Columns = nil }},
		{"many columns", func(d *RegisterLayoutDraft) {
			for len(d.Columns) < 65 {
				d.Columns = append(d.Columns, RegisterLayoutColumn{ID: fmt.Sprint("c", len(d.Columns)), Label: "Column", Type: "text", Total: "none"})
			}
		}},
		{"duplicate column", func(d *RegisterLayoutDraft) { d.Columns = append(d.Columns, d.Columns[0]) }},
		{"invalid column id", func(d *RegisterLayoutDraft) { d.Columns[0].ID = "../../other" }},
		{"column controls", func(d *RegisterLayoutDraft) { d.Columns[0].Label = "Label\r" }},
		{"unknown field", func(d *RegisterLayoutDraft) { d.Columns[0].Field = "person.salary" }},
		{"type mismatch", func(d *RegisterLayoutDraft) { d.Columns[0].Type = "decimal" }},
		{"unknown type", func(d *RegisterLayoutDraft) { d.Columns[0].Type = "expression" }},
		{"unit mismatch", func(d *RegisterLayoutDraft) { d.Columns[1].Unit = "days" }},
		{"unit currency unsupported", func(d *RegisterLayoutDraft) { d.Columns[1].Unit = "USD" }},
		{"missing sum unit", func(d *RegisterLayoutDraft) { d.Columns[1].Unit = "" }},
		{"sum text", func(d *RegisterLayoutDraft) { d.Columns[0].Total = "sum" }},
		{"sum rate", func(d *RegisterLayoutDraft) { d.Columns[1].Field = "daily_or_piece_rate" }},
		{"sum unmapped", func(d *RegisterLayoutDraft) { d.Columns[1].Field = "" }},
		{"count unmapped", func(d *RegisterLayoutDraft) { d.Columns[0].Field = "" }},
		{"formula total", func(d *RegisterLayoutDraft) { d.Columns[1].Total = "=SUM(A1:A9)" }},
		{"blank origin forged", func(d *RegisterLayoutDraft) { d.Origin.ID = "other" }},
		{"unknown origin", func(d *RegisterLayoutDraft) { d.Origin.Kind = "approved_template" }},
		{"unknown starter", func(d *RegisterLayoutDraft) {
			d.Origin = RegisterLayoutOrigin{Kind: "starter", ID: "invented", Version: 1}
		}},
		{"stale starter", func(d *RegisterLayoutDraft) {
			d.Origin = RegisterLayoutOrigin{Kind: "starter", ID: "catalogue-field-map-1", Version: 2}
		}},
		{"unknown draft origin", func(d *RegisterLayoutDraft) {
			d.Origin = RegisterLayoutOrigin{Kind: "draft", ID: "foreign", Version: 1}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			draft := cloneRegisterLayoutDraft(valid)
			tc.change(&draft)
			if err := validateRegisterLayoutDraft(draft, catalogue, nil, "client-a"); err == nil {
				t.Fatal("invalid draft accepted")
			}
		})
	}
	for _, language := range []string{"en", "kn", "hi"} {
		draft := cloneRegisterLayoutDraft(valid)
		draft.Language = language
		draft.Title = strings.Repeat("ಕ", 200)
		draft.Headings[0].Label = "ವೇತನ / वेतन"
		draft.Columns[0].Label = "ಉದ್ಯೋಗಿ / कर्मचारी"
		draft.Notes = strings.Repeat("क", 2000)
		draft.EffectiveFrom = ""
		draft.Columns[0].Field, draft.Columns[0].Total = "", "none"
		if err := validateRegisterLayoutDraft(draft, catalogue, nil, "client-a"); err != nil {
			t.Fatal("valid incomplete multilingual draft rejected:", err)
		}
	}
	draft := cloneRegisterLayoutDraft(valid)
	draft.Columns[1].Field, draft.Columns[1].Unit = "days_worked", "days"
	draft.Origin = RegisterLayoutOrigin{Kind: "starter", ID: "catalogue-field-map-1", Version: 1}
	if err := validateRegisterLayoutDraft(draft, catalogue, nil, "client-a"); err != nil {
		t.Fatal("valid day-unit sum/starter rejected:", err)
	}
}

func TestRegisterLayoutStrictJSONRejectsDataAndExecutableProperties(t *testing.T) {
	registerLayoutTestSetup(t)
	base := registerLayoutTestJSON(t, map[string]any{"expected_version": 0, "draft": registerLayoutTestDraft()})
	cases := map[string][]byte{
		"unknown root":          bytes.Replace(base, []byte(`"expected_version":0`), []byte(`"expected_version":0,"published":true`), 1),
		"owner spoof":           bytes.Replace(base, []byte(`"expected_version":0`), []byte(`"expected_version":0,"client_id":"client-b"`), 1),
		"unknown draft":         bytes.Replace(base, []byte(`"schema_version":`), []byte(`"employee_rows":[{"name":"PRIVATE-EMPLOYEE"}],"schema_version":`), 1),
		"sample leakage":        bytes.Replace(base, []byte(`"schema_version":`), []byte(`"sample_rows":[{"gross_wages":923456.78}],"schema_version":`), 1),
		"column expression":     bytes.Replace(base, []byte(`"field":"gross_wages"`), []byte(`"field":"gross_wages","formula":"=HYPERLINK(\"https://example.invalid\")"`), 1),
		"column eval":           bytes.Replace(base, []byte(`"field":"gross_wages"`), []byte(`"field":"gross_wages","eval":"fetch('/private')"`), 1),
		"heading html property": bytes.Replace(base, []byte(`"label":"Wages"`), []byte(`"label":"Wages","html":"<script>alert(1)</script>"`), 1),
		"origin unknown":        bytes.Replace(base, []byte(`"kind":"blank"`), []byte(`"kind":"blank","qualified":true`), 1),
		"duplicate":             bytes.Replace(base, []byte(`"expected_version":0`), []byte(`"expected_version":0,"expected_version":1`), 1),
		"nested duplicate":      bytes.Replace(base, []byte(`"field":"gross_wages"`), []byte(`"field":"gross_wages","field":"basic_wages"`), 1),
		"escaped duplicate":     bytes.Replace(base, []byte(`"field":"gross_wages"`), []byte(`"field":"gross_wages","\u0066ield":"basic_wages"`), 1),
		"case alias":            bytes.Replace(base, []byte(`"title":`), []byte(`"TITLE":`), 1),
		"case duplicate":        bytes.Replace(base, []byte(`"title":`), []byte(`"Title":"Other","title":`), 1),
		"null draft":            []byte(`{"expected_version":0,"draft":null}`),
		"null nested":           bytes.Replace(base, []byte(`"notes":"Schema metadata only"`), []byte(`"notes":null`), 1),
		"missing CAS":           bytes.Replace(base, []byte(`,"expected_version":0`), nil, 1),
		"null CAS":              bytes.Replace(base, []byte(`"expected_version":0`), []byte(`"expected_version":null`), 1),
		"negative CAS":          bytes.Replace(base, []byte(`"expected_version":0`), []byte(`"expected_version":-1`), 1),
		"overflow CAS":          bytes.Replace(base, []byte(`"expected_version":0`), []byte(`"expected_version":999999999999999999999999999999999999`), 1),
		"trailing object":       append(append([]byte(nil), base...), []byte(`{}`)...),
		"array root":            []byte(`[]`),
		"null root":             []byte(`null`),
		"oversize":              []byte(`{"notes":"` + strings.Repeat("x", registerLayoutRequestLimit) + `"}`),
		"invalid UTF-8":         bytes.Replace(base, []byte("Development wage layout"), []byte{0xff}, 1),
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			w := registerLayoutTestRequest("POST", registerLayoutRoot+"?client_id=client-a", raw)
			if w.Code != 400 {
				t.Fatalf("got %d: %s", w.Code, w.Body.String())
			}
			if len(store.RegisterLayouts) != 0 {
				t.Fatal("invalid request mutated store")
			}
			if bytes.Contains(w.Body.Bytes(), []byte("PRIVATE-EMPLOYEE")) {
				t.Fatal("error echoed injected data")
			}
		})
	}
}

func TestRegisterLayoutCatalogueFieldContractAndInclusiveLimits(t *testing.T) {
	catalogue, err := loadRegisterLayoutCatalogue()
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]bool{}
	for _, key := range fields {
		known[key] = true
	}
	for _, field := range catalogue.Fields {
		if !known[field.Key] {
			t.Fatal("catalogue introduced a field outside the actual internal API", field.Key)
		}
		delete(known, field.Key)
		draft := registerLayoutTestDraft()
		draft.Columns = []RegisterLayoutColumn{{ID: "field", Label: "Declared field", Type: field.Type, Field: field.Key, Unit: field.Unit, Total: "count"}}
		if err := validateRegisterLayoutDraft(draft, catalogue, nil, "client-a"); err != nil {
			t.Fatal("declared canonical field cannot be explicitly counted", field.Key, err)
		}
		draft.Columns[0].Total = "sum"
		err := validateRegisterLayoutDraft(draft, catalogue, nil, "client-a")
		if field.AllowSum && err != nil || !field.AllowSum && err == nil {
			t.Fatal("declared summability policy was not enforced", field.Key, err)
		}
	}
	if len(known) != 0 {
		t.Fatal("catalogue omitted actual API fields", known)
	}
	draft := registerLayoutTestDraft()
	for len(draft.Headings) < 12 {
		draft.Headings = append(draft.Headings, RegisterLayoutHeading{ID: fmt.Sprint("h", len(draft.Headings)), Label: strings.Repeat("क", 200)})
	}
	for len(draft.Columns) < 64 {
		draft.Columns = append(draft.Columns, RegisterLayoutColumn{ID: fmt.Sprint("c", len(draft.Columns)), Label: strings.Repeat("ಕ", 200), Type: "text", Total: "none"})
	}
	draft.EffectiveTo = draft.EffectiveFrom
	if err := validateRegisterLayoutDraft(draft, catalogue, nil, "client-a"); err != nil {
		t.Fatal("inclusive limits rejected", err)
	}
	for _, starter := range catalogue.Starters {
		draft.Origin = RegisterLayoutOrigin{Kind: "starter", ID: starter.ID, Version: starter.Version}
		if err := validateRegisterLayoutDraft(draft, catalogue, nil, "client-a"); err != nil {
			t.Fatal("supplied starter identity cannot be used for selected catalogue row", starter.ID, err)
		}
	}
}

func TestRegisterLayoutImmutableVersionsReviewAndReload(t *testing.T) {
	registerLayoutTestSetup(t)
	draft := registerLayoutTestDraft()
	first := registerLayoutTestWrite(t, "POST", registerLayoutRoot+"?client_id=client-a", 0, draft, 201)
	if first.Version != 1 || first.Status != "draft" || first.ClientID != "client-a" || first.ID == "" || first.CreatedAt == "" || first.LegalQualified || first.Published || first.Review != nil {
		t.Fatalf("bad creation: %+v", first)
	}
	firstRaw := registerLayoutTestJSON(t, store.RegisterLayouts[first.ID][0])
	draft.Title = "Edited title"
	draft.Columns[1].Label = "Changed wages"
	second := registerLayoutTestWrite(t, "PUT", registerLayoutRoot+"/"+first.ID+"?client_id=client-a", 1, draft, 200)
	if second.ID != first.ID || second.Version != 2 || !bytes.Equal(firstRaw, registerLayoutTestJSON(t, store.RegisterLayouts[first.ID][0])) {
		t.Fatal("edit overwrote an immutable version")
	}
	head, err := registerLayoutHead(store.RegisterLayouts, "client-a", first.ID)
	if err != nil {
		t.Fatal(err)
	}
	head.Draft.Columns[0].Label = "Changed outside store"
	if store.RegisterLayouts[first.ID][1].Draft.Columns[0].Label == head.Draft.Columns[0].Label {
		t.Fatal("read alias exposed stored draft")
	}
	third := registerLayoutTestReview(t, first.ID, "client-a", 2, 200)
	if third.Version != 3 || third.Status != "review_requested" || third.Review == nil || !third.Review.Acknowledge || third.LegalQualified || third.Published || !bytes.Equal(registerLayoutTestJSON(t, second.Draft), registerLayoutTestJSON(t, third.Draft)) {
		t.Fatal("review changed draft or bypassed development gate")
	}
	registerLayoutTestReview(t, first.ID, "client-a", 3, 409)
	fourth := registerLayoutTestWrite(t, "PUT", registerLayoutRoot+"/"+first.ID+"?client_id=client-a", 3, third.Draft, 200)
	if fourth.Version != 4 || fourth.Status != "draft" || fourth.Review != nil || fourth.LegalQualified || fourth.Published {
		t.Fatal("post-review save inherited review/qualification state")
	}
	if store.RegisterLayouts[first.ID][2].Review == nil {
		t.Fatal("post-review save erased historical request")
	}
	historyBefore := registerLayoutTestJSON(t, store.RegisterLayouts)
	disk, err := os.ReadFile(filepath.Join(dataDir, "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	var reloaded Store
	if err := json.Unmarshal(disk, &reloaded); err != nil {
		t.Fatal(err)
	}
	store = reloaded
	if !bytes.Equal(historyBefore, registerLayoutTestJSON(t, store.RegisterLayouts)) {
		t.Fatal("reload lost immutable layout history")
	}
	w := registerLayoutTestRequest("GET", registerLayoutRoot+"/"+first.ID+"?client_id=client-a", nil)
	var history struct {
		Versions []RegisterLayoutVersion `json:"versions"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &history) != nil || len(history.Versions) != 4 {
		t.Fatal("history unavailable after reload", w.Body.String())
	}
	for i, v := range history.Versions {
		if v.Version != i+1 || v.LegalQualified || v.Published {
			t.Fatal("history version invariant lost")
		}
	}
	w = registerLayoutTestRequest("GET", registerLayoutRoot+"?client_id=client-a", nil)
	var listing struct {
		Layouts []RegisterLayoutVersion `json:"layouts"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &listing) != nil || len(listing.Layouts) != 1 || listing.Layouts[0].Version != 4 {
		t.Fatal("list is not current heads only", w.Body.String())
	}
}

func TestRegisterLayoutReviewRequiresMappingDatesAndAcknowledgement(t *testing.T) {
	registerLayoutTestSetup(t)
	draft := registerLayoutTestDraft()
	draft.Columns[0].Field, draft.Columns[0].Total = "", "none"
	first := registerLayoutTestWrite(t, "POST", registerLayoutRoot+"?client_id=client-a", 0, draft, 201)
	registerLayoutTestReview(t, first.ID, "client-a", 1, 422)
	draft.Columns[0].Field, draft.Columns[0].Total, draft.EffectiveFrom = "employee_id", "count", ""
	registerLayoutTestWrite(t, "PUT", registerLayoutRoot+"/"+first.ID+"?client_id=client-a", 1, draft, 200)
	registerLayoutTestReview(t, first.ID, "client-a", 2, 422)
	draft.EffectiveFrom = "2026-10-01"
	registerLayoutTestWrite(t, "PUT", registerLayoutRoot+"/"+first.ID+"?client_id=client-a", 2, draft, 200)
	cases := []map[string]any{
		{"expected_version": 3, "decision": "reviewed", "acknowledge": true, "note": "Review"},
		{"expected_version": 3, "decision": "approve", "acknowledge": true, "note": "Review"},
		{"expected_version": 3, "decision": "publish", "acknowledge": true, "note": "Review"},
		{"expected_version": 3, "decision": "request_review", "acknowledge": false, "note": "Review"},
		{"expected_version": 3, "decision": "request_review", "note": "Review"},
		{"expected_version": 3, "decision": "request_review", "acknowledge": true, "note": " "},
		{"expected_version": 3, "decision": "request_review", "acknowledge": true, "note": "Bad\nline"},
		{"expected_version": 3, "decision": "request_review", "acknowledge": true, "note": strings.Repeat("x", 2001)},
		{"expected_version": 3, "decision": "request_review", "acknowledge": true, "note": "Review", "legal_qualified": true},
		{"decision": "request_review", "acknowledge": true, "note": "Review"},
	}
	before := registerLayoutTestJSON(t, store.RegisterLayouts)
	for _, request := range cases {
		w := registerLayoutTestRequest("POST", registerLayoutRoot+"/"+first.ID+"/review?client_id=client-a", registerLayoutTestJSON(t, request))
		if w.Code != 400 || !bytes.Equal(before, registerLayoutTestJSON(t, store.RegisterLayouts)) {
			t.Fatalf("invalid review mutated store: %s", w.Body.String())
		}
	}
	registerLayoutTestReview(t, first.ID, "client-a", 3, 200)
}

func TestRegisterLayoutOwnershipOriginsAndGlobalCandidateIsolation(t *testing.T) {
	registerLayoutTestSetup(t)
	draft := registerLayoutTestDraft()
	draft.IntendedScope = "global_candidate"
	first := registerLayoutTestWrite(t, "POST", registerLayoutRoot+"?client_id=client-a", 0, draft, 201)
	for _, method := range []string{"GET", "PUT"} {
		w := registerLayoutTestRequest(method, registerLayoutRoot+"/"+first.ID+"?client_id=client-b", registerLayoutTestJSON(t, map[string]any{"expected_version": 1, "draft": draft}))
		if w.Code != 404 || strings.Contains(w.Body.String(), draft.Title) {
			t.Fatal("foreign layout exposed", w.Code, w.Body.String())
		}
	}
	registerLayoutTestReview(t, first.ID, "client-b", 1, 404)
	w := registerLayoutTestRequest("GET", registerLayoutRoot+"?client_id=client-b", nil)
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"layouts":[]}` {
		t.Fatal("global_candidate became globally visible", w.Body.String())
	}
	for _, query := range []string{"", "?client_id=", "?client_id=client.a", "?client_id=client-a&client_id=client-b"} {
		if w := registerLayoutTestRequest("GET", registerLayoutRoot+query, nil); w.Code != 400 {
			t.Fatal("client namespace validation failed", query, w.Code)
		}
	}
	draft.Origin = RegisterLayoutOrigin{Kind: "draft", ID: first.ID, Version: 1}
	registerLayoutTestWrite(t, "POST", registerLayoutRoot+"?client_id=client-b", 0, draft, 400)
	clone := registerLayoutTestWrite(t, "POST", registerLayoutRoot+"?client_id=client-a", 0, draft, 201)
	if clone.ID == first.ID || clone.Draft.Origin.ID != first.ID || len(store.RegisterLayouts[first.ID]) != 1 {
		t.Fatal("cloning changed source identity/history")
	}
	draft.Origin.Version = 2
	registerLayoutTestWrite(t, "POST", registerLayoutRoot+"?client_id=client-a", 0, draft, 400)
	for _, suffix := range []string{"/publish", "/approve", "/render", "/preview.pdf", "/outputs"} {
		w := registerLayoutTestRequest("POST", registerLayoutRoot+"/"+first.ID+suffix+"?client_id=client-a", []byte(`{}`))
		if w.Code != 404 {
			t.Fatal("unsupported runtime action was exposed", suffix, w.Code)
		}
	}
}

func TestRegisterLayoutCASRejectsStaleWritesAndConcurrentReview(t *testing.T) {
	registerLayoutTestSetup(t)
	first := registerLayoutTestWrite(t, "POST", registerLayoutRoot+"?client_id=client-a", 0, registerLayoutTestDraft(), 201)
	registerLayoutTestWrite(t, "POST", registerLayoutRoot+"?client_id=client-a", 1, first.Draft, 409)
	write := registerLayoutTestJSON(t, map[string]any{"expected_version": 1, "draft": first.Draft})
	review := registerLayoutTestJSON(t, map[string]any{"expected_version": 1, "decision": "request_review", "acknowledge": true, "note": "Development review only"})
	var wg sync.WaitGroup
	statuses := make(chan int, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if i%2 == 0 {
				statuses <- registerLayoutTestRequest("PUT", registerLayoutRoot+"/"+first.ID+"?client_id=client-a", write).Code
			} else {
				statuses <- registerLayoutTestRequest("POST", registerLayoutRoot+"/"+first.ID+"/review?client_id=client-a", review).Code
			}
		}(i)
	}
	wg.Wait()
	close(statuses)
	ok, stale := 0, 0
	for status := range statuses {
		if status == 200 {
			ok++
		} else if status == 409 {
			stale++
		} else {
			t.Fatal("unexpected concurrent status", status)
		}
	}
	if ok != 1 || stale != 11 || len(store.RegisterLayouts[first.ID]) != 2 {
		t.Fatalf("CAS lost update: ok=%d stale=%d versions=%d", ok, stale, len(store.RegisterLayouts[first.ID]))
	}
	registerLayoutTestWrite(t, "PUT", registerLayoutRoot+"/"+first.ID+"?client_id=client-a", 1, first.Draft, 409)
	registerLayoutTestReview(t, first.ID, "client-a", 1, 409)
}

func TestRegisterLayoutPersistenceFailureRollsBackCreateEditReview(t *testing.T) {
	registerLayoutTestSetup(t)
	workingDir := dataDir
	blocked := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(blocked, []byte("blocked"), 0600); err != nil {
		t.Fatal(err)
	}
	dataDir = blocked
	for i := 0; i < 2; i++ {
		registerLayoutTestWrite(t, "POST", registerLayoutRoot+"?client_id=client-a", 0, registerLayoutTestDraft(), 500)
		if len(store.RegisterLayouts) != 0 {
			t.Fatal("failed creation leaked an uncommitted layout")
		}
	}
	dataDir = workingDir
	first := registerLayoutTestWrite(t, "POST", registerLayoutRoot+"?client_id=client-a", 0, registerLayoutTestDraft(), 201)
	before := registerLayoutTestJSON(t, store)
	diskBefore, err := os.ReadFile(filepath.Join(dataDir, "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	dataDir = blocked
	for i := 0; i < 2; i++ {
		draft := cloneRegisterLayoutDraft(first.Draft)
		draft.Title = "Uncommitted change"
		registerLayoutTestWrite(t, "PUT", registerLayoutRoot+"/"+first.ID+"?client_id=client-a", 1, draft, 500)
		if !bytes.Equal(before, registerLayoutTestJSON(t, store)) {
			t.Fatal("failed edit escaped rollback")
		}
		registerLayoutTestReview(t, first.ID, "client-a", 1, 500)
		if !bytes.Equal(before, registerLayoutTestJSON(t, store)) {
			t.Fatal("failed review escaped rollback")
		}
	}
	diskAfter, err := os.ReadFile(filepath.Join(workingDir, "store.json"))
	if err != nil || !bytes.Equal(diskBefore, diskAfter) {
		t.Fatal("failed save altered last committed bytes")
	}
	dataDir = workingDir
	second := registerLayoutTestReview(t, first.ID, "client-a", 1, 200)
	if second.Version != 2 {
		t.Fatal("failed retries consumed version numbers")
	}
}

func TestRegisterLayoutLiteralLabelsStayInertSchemaText(t *testing.T) {
	registerLayoutTestSetup(t)
	draft := registerLayoutTestDraft()
	draft.Title = `<script>globalThis.layoutExecuted=true</script>`
	draft.Columns[0].Label = `=HYPERLINK("https://example.invalid")`
	first := registerLayoutTestWrite(t, "POST", registerLayoutRoot+"?client_id=client-a", 0, draft, 201)
	if first.Draft.Title != draft.Title || first.Draft.Columns[0].Label != draft.Columns[0].Label {
		t.Fatal("literal text was evaluated or rewritten")
	}
	w := registerLayoutTestRequest("GET", registerLayoutRoot+"/"+first.ID+"?client_id=client-a", nil)
	if w.Code != 200 || strings.Contains(w.Body.String(), "<script>") || w.Header().Get("Content-Type") != "application/json" {
		t.Fatal("literal markup was returned as executable markup")
	}
	if len(store.Batches) != 0 || len(store.Artifacts) != 0 {
		t.Fatal("schema-only layout produced runtime rows or artifacts")
	}
}
