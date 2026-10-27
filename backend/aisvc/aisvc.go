// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

// Package aisvc is the contract of the ComplyMgmt AI service (/svc/ai/v1,
// openapi.json here, D-026): the request and response types, the Service
// interface, and Client, which calls the service through the shared service
// framework (backend/svc). Records' screens call it through Client like any
// other module (an audit tool, Document Review). Every response carries a confidence, reasons,
// citations and whether a person must confirm it before it is used.
package aisvc

import (
	"context"
	"errors"
	"fmt"

	"interim-registers/svc"
)

// Version is the API version in the path.
const Version = "v1"

// Citation names the source a result rests on.
type Citation struct {
	ID    string `json:"id"`
	Kind  string `json:"kind"` // help | rule | coverage | tool | statute | format | facts
	Title string `json:"title"`
	Ref   string `json:"ref,omitempty"`
	Href  string `json:"href,omitempty"`
}

// Response is the envelope of every endpoint.
type Response[T any] struct {
	Result                 T          `json:"result"`
	Status                 string     `json:"status"` // ok | not_in_sources | out_of_scope | ungrounded | unavailable | rejected
	Confidence             float64    `json:"confidence"`
	Reasons                []string   `json:"reasons"`
	Citations              []Citation `json:"citations"`
	NeedsHumanConfirmation bool       `json:"needs_human_confirmation"`
	Label                  string     `json:"label"`
	Model                  string     `json:"model,omitempty"`
	LatencyMS              int64      `json:"latency_ms"`
}

// ---------- requests and results ----------

// ClassifyDocumentRequest describes a document by its title, text and
// table headings (any may be empty, not all).
type ClassifyDocumentRequest struct {
	Title   string   `json:"title,omitempty"`
	Text    string   `json:"text,omitempty"`
	Headers []string `json:"headers,omitempty"`
	// Types, when given, are the caller's own document types to choose
	// from (for example Document Review's); the result then names one.
	Types      []TypeOption `json:"types,omitempty"`
	OnBehalfOf string       `json:"on_behalf_of,omitempty"` // Records user id; Records' own account only
}

type DocumentCandidate struct {
	Type     string  `json:"type"` // register | return | payroll_data | other
	FormatID string  `json:"format_id,omitempty"`
	Title    string  `json:"title"`
	Act      string  `json:"act,omitempty"`
	State    string  `json:"state,omitempty"`
	Score    float64 `json:"score"`
}

type DocumentType struct {
	Best       DocumentCandidate   `json:"best"`
	Candidates []DocumentCandidate `json:"candidates"`
	Type       string              `json:"type,omitempty"` // one of the request's Types
	TypeScores []TypeScore         `json:"type_scores,omitempty"`
}

// TypeOption is one document type a caller offers, with what it contains.
type TypeOption struct {
	ID          string `json:"id"`
	Description string `json:"description"`
}

type TypeScore struct {
	ID    string  `json:"id"`
	Score float64 `json:"score"`
}

// ExtractRequest is one page image (PNG or JPEG).
type ExtractRequest struct {
	Image      []byte `json:"image"` // base64 in JSON
	MIME       string `json:"mime"`
	OnBehalfOf string `json:"on_behalf_of,omitempty"` // Records user id; Records' own account only
}

type Cell struct {
	Text              string  `json:"text"`
	Confidence        float64 `json:"confidence"`
	NeedsConfirmation bool    `json:"needs_confirmation"`
}

type Table struct {
	Headers []Cell   `json:"headers"`
	Rows    [][]Cell `json:"rows"`
	Notes   []string `json:"notes"`
}

// CheckFormatRequest compares a document's headings with a statutory
// format of the register and returns library.
type CheckFormatRequest struct {
	FormatID   string   `json:"format_id"`
	Headers    []string `json:"headers"`
	OnBehalfOf string   `json:"on_behalf_of,omitempty"` // Records user id; Records' own account only
}

type FormatColumn struct {
	Label      string  `json:"label"`
	Number     string  `json:"number,omitempty"`
	MatchedTo  string  `json:"matched_to,omitempty"`
	Similarity float64 `json:"similarity"`
}

type FormatCheck struct {
	FormatID   string         `json:"format_id"`
	Title      string         `json:"title"`
	Matched    []FormatColumn `json:"matched"`
	Missing    []FormatColumn `json:"missing"`
	Extra      []string       `json:"extra"`
	Coverage   float64        `json:"coverage"`
	Conforming bool           `json:"conforming"`
}

// CompletenessRequest checks rows of a document for required fields and,
// with KeyField and ExpectedKeys, for rows (for example employees) missing.
type CompletenessRequest struct {
	Required     []string            `json:"required"`
	Rows         []map[string]string `json:"rows"`
	KeyField     string              `json:"key_field,omitempty"`
	ExpectedKeys []string            `json:"expected_keys,omitempty"`
	OnBehalfOf   string              `json:"on_behalf_of,omitempty"` // Records user id; Records' own account only
}

type RowGap struct {
	Row     int      `json:"row"` // 1-based
	Key     string   `json:"key,omitempty"`
	Missing []string `json:"missing"`
}

type Completeness struct {
	Rows          int      `json:"rows"`
	Complete      int      `json:"complete"`
	RowGaps       []RowGap `json:"row_gaps"`
	EmptyFields   []string `json:"empty_fields"`
	MissingKeys   []string `json:"missing_keys"`
	UnexpectedKey []string `json:"unexpected_keys"`
}

// MapHeadersRequest asks for Records fields for headers (samples only
// decide whether a column is numeric; they are not sent to a model).
type MapHeadersRequest struct {
	Headers       []string   `json:"headers"`
	Samples       [][]string `json:"samples,omitempty"`
	MinSimilarity float64    `json:"min_similarity,omitempty"`
	Exclude       []string   `json:"exclude,omitempty"`      // fields already taken by other columns
	OnBehalfOf    string     `json:"on_behalf_of,omitempty"` // Records user id; Records' own account only
}

type HeaderMatch struct {
	Index        int                 `json:"index"`
	Header       string              `json:"header"`
	Target       string              `json:"target,omitempty"`
	Label        string              `json:"label,omitempty"`
	Similarity   float64             `json:"similarity"`
	Confidence   float64             `json:"confidence"`
	Alternatives []map[string]string `json:"alternatives,omitempty"`
}

type HeaderMapping struct {
	Matches []HeaderMatch `json:"matches"`
	Warming bool          `json:"warming,omitempty"`
}

// AllowanceRequest classifies one pay component.
type AllowanceRequest struct {
	Name       string          `json:"name"`
	Key        string          `json:"key,omitempty"`          // Records earning key it is mapped to, if any
	Pattern    *PaymentPattern `json:"pattern,omitempty"`      // how it is paid, if known
	OnBehalfOf string          `json:"on_behalf_of,omitempty"` // Records user id; Records' own account only
}

type PaymentPattern struct {
	Employees int     `json:"employees"`
	Paid      int     `json:"paid"`
	PaidShare float64 `json:"paid_share"`
	Fixed     bool    `json:"fixed"`
	Months    int     `json:"months"`
	Summary   string  `json:"summary"`
}

type Treatment struct {
	Treatment string `json:"treatment,omitempty"` // Include | Exclude | Conditional
	Class     string `json:"class,omitempty"`     // s.2(y): wages | excluded | review
	Clause    string `json:"clause,omitempty"`
	Cite      string `json:"cite"`
}

type Allowance struct {
	Name         string              `json:"name"`
	Component    string              `json:"component"`
	ComponentKey string              `json:"component_key"`
	Label        string              `json:"component_label"`
	S2Y          Treatment           `json:"s2y"`
	PF           Treatment           `json:"pf"`
	ESI          Treatment           `json:"esi"`
	Basis        string              `json:"basis"`
	Alternatives []map[string]string `json:"alternatives,omitempty"`
}

// AskRequest is a grounded question about Records and the caller's data.
type AskRequest struct {
	Question   string `json:"question"`
	Period     string `json:"period,omitempty"`
	OnBehalfOf string `json:"on_behalf_of,omitempty"` // Records user id; Records' own account only
}

type Answer struct {
	Answer  string     `json:"answer"`
	Tools   []string   `json:"tools_used"`
	Notes   []string   `json:"tool_notes,omitempty"`
	Sources []Citation `json:"sources,omitempty"` // listed when the answer is withheld
}

// Fact is one computed finding a summary may use.
type Fact struct {
	ID       string   `json:"id"`
	Text     string   `json:"text"`
	Citation Citation `json:"citation"`
}

// SummaryRequest drafts a plain-language summary strictly from facts.
type SummaryRequest struct {
	Facts      []Fact `json:"facts"`
	Context    string `json:"context,omitempty"` // one line, e.g. the period and overall rating
	Audience   string `json:"audience,omitempty"`
	MaxWords   int    `json:"max_words,omitempty"`
	OnBehalfOf string `json:"on_behalf_of,omitempty"` // Records user id; Records' own account only
}

type SummaryParagraph struct {
	FactID string `json:"fact_id"`
	Text   string `json:"text"`
}

type Summary struct {
	Summary    string             `json:"summary"`
	Paragraphs []SummaryParagraph `json:"paragraphs"`
}

// Service is the AI service. Implementations: the in-process one in
// Records (platform/ai_service.go) and HTTPClient.
type Service interface {
	ClassifyDocument(ctx context.Context, r ClassifyDocumentRequest) (Response[DocumentType], error)
	Extract(ctx context.Context, r ExtractRequest) (Response[Table], error)
	CheckFormat(ctx context.Context, r CheckFormatRequest) (Response[FormatCheck], error)
	CheckCompleteness(ctx context.Context, r CompletenessRequest) (Response[Completeness], error)
	MapHeaders(ctx context.Context, r MapHeadersRequest) (Response[HeaderMapping], error)
	ClassifyAllowance(ctx context.Context, r AllowanceRequest) (Response[Allowance], error)
	Ask(ctx context.Context, r AskRequest) (Response[Answer], error)
	Summarise(ctx context.Context, r SummaryRequest) (Response[Summary], error)
}

// Service name, version and operation names: POST /svc/ai/v1/<operation>
// (docs/project/SERVICES.md).
const (
	Name                = "ai"
	OpClassifyDocument  = "classify-document"
	OpExtract           = "extract"
	OpCheckFormat       = "check-format"
	OpCheckCompleteness = "check-completeness"
	OpMapHeaders        = "map-headers"
	OpClassifyAllowance = "classify-allowance"
	OpAsk               = "qa"
	OpSummarise         = "summarise"
)

// Error is a refusal from the service (off, rate-limited, invalid input).
type Error struct {
	Status int    `json:"-"`
	Code   string `json:"code"`
	Msg    string `json:"message"`
}

func (e *Error) Error() string { return fmt.Sprintf("ai service %d %s: %s", e.Status, e.Code, e.Msg) }

// Client calls the service through the shared service client (an external
// module's key and base URL, or Records' in-process host).
type Client struct {
	C       *svc.Client
	Options func(ctx context.Context) svc.CallOptions
}

var _ Service = (*Client)(nil)

func call[T any](ctx context.Context, c *Client, op string, in any) (Response[T], error) {
	var out Response[T]
	err := c.C.Call(ctx, Name, op, c.Options(ctx), in, &out)
	var ae *svc.APIError
	if errors.As(err, &ae) {
		return out, &Error{Status: ae.Status, Code: ae.Code, Msg: ae.Message}
	}
	return out, err
}

func (c *Client) ClassifyDocument(ctx context.Context, r ClassifyDocumentRequest) (Response[DocumentType], error) {
	return call[DocumentType](ctx, c, OpClassifyDocument, r)
}
func (c *Client) Extract(ctx context.Context, r ExtractRequest) (Response[Table], error) {
	return call[Table](ctx, c, OpExtract, r)
}
func (c *Client) CheckFormat(ctx context.Context, r CheckFormatRequest) (Response[FormatCheck], error) {
	return call[FormatCheck](ctx, c, OpCheckFormat, r)
}
func (c *Client) CheckCompleteness(ctx context.Context, r CompletenessRequest) (Response[Completeness], error) {
	return call[Completeness](ctx, c, OpCheckCompleteness, r)
}
func (c *Client) MapHeaders(ctx context.Context, r MapHeadersRequest) (Response[HeaderMapping], error) {
	return call[HeaderMapping](ctx, c, OpMapHeaders, r)
}
func (c *Client) ClassifyAllowance(ctx context.Context, r AllowanceRequest) (Response[Allowance], error) {
	return call[Allowance](ctx, c, OpClassifyAllowance, r)
}
func (c *Client) Ask(ctx context.Context, r AskRequest) (Response[Answer], error) {
	return call[Answer](ctx, c, OpAsk, r)
}
func (c *Client) Summarise(ctx context.Context, r SummaryRequest) (Response[Summary], error) {
	return call[Summary](ctx, c, OpSummarise, r)
}
