package main

// Retired legacy register-layout builder (Register Editor decision D7, Pratik,
// 10 Dec 2026). The schema-only /api/register-layouts drafts were never applied
// to employee data; the Register editor (GOV01, /records/workspace/builder,
// /api/v2/gov/layouts) replaces it. The route now answers 410 Gone with the
// editor's location. It still sits behind sign-in (LegacyGate) exactly as
// before. The stored drafts below are kept untouched so no saved data is lost
// when the development store is rewritten.
import (
	"net/http"
)

const registerLayoutRoot = "/api/register-layouts"

// registerLayoutEditorPath is the Register editor screen that replaces the
// legacy builder.
const registerLayoutEditorPath = "/records/workspace/builder"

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

// registerLayoutRetired answers every legacy builder request (any method) with
// 410 Gone and points the caller at the Register editor.
func registerLayoutRetired(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Location", registerLayoutEditorPath)
	reply(w, http.StatusGone, map[string]string{
		"error":       "The legacy register-layout builder has been retired. Use the Register editor.",
		"code":        "REGISTER_LAYOUTS_RETIRED",
		"replacement": registerLayoutEditorPath,
	})
}
