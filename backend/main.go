package main

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"interim-registers/decimal"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const label = "DEMONSTRATION ONLY — data-quality preview; not a government-approved register or return"

var limitations = []string{"Data-quality checks only; legal applicability and statutory templates are not qualified.", "Development storage and client scoping are not production authentication or authorization. Use synthetic data only.", "CSV UTF-8 and plain XLSX cell values supported. Formulas, macros, encryption and external links rejected.", "Guided intake requires explicit header, table-range and exclusion review; legacy upload retains first-header/one-table limitations.", "Monthly totals and daily attendance supported; payroll components, shifts, crosswalks, transfers and effective dating remain unqualified."}

type Row struct {
	RowNumber int               `json:"row_number"`
	Values    map[string]string `json:"values"`
}
type Table struct {
	SynonymLearningReceipts    []SynonymLearningReceipt `json:"synonym_learning_receipts,omitempty"`
	TemplateOrigin             *NamedTemplateReference  `json:"template_origin,omitempty"`
	SavedTemplate              *NamedTemplateReference  `json:"saved_template,omitempty"`
	TemplateOnly               bool                     `json:"template_only,omitempty"`
	SourceKind                 string                   `json:"source_kind,omitempty"`
	RawCells                   map[string]SourceCell    `json:"raw_cells,omitempty"`
	Formats                    *SheetFormats            `json:"source_formats,omitempty"`
	StructuralFingerprint      string                   `json:"structural_schema_fingerprint,omitempty"`
	SourceSelectionFingerprint string                   `json:"source_selection_fingerprint,omitempty"`
	ProfileSuggestions         []ProfileSuggestion      `json:"profile_suggestions,omitempty"`
	ProfileReviewReasons       []string                 `json:"profile_review_reasons,omitempty"`
	MappingProposals           []MappingProposal        `json:"mapping_proposals,omitempty"`
	MappingOrigin              *ProfileReference        `json:"mapping_origin,omitempty"`
	SavedProfile               *ProfileReference        `json:"saved_profile,omitempty"`

	SourceGridHash  string            `json:"source_grid_hash,omitempty"`
	SourceSheetHash string            `json:"source_sheet_hash,omitempty"`
	SourceColumns   []SourceColumn    `json:"source_columns,omitempty"`
	SourceSelection *HeaderSelection  `json:"source_selection,omitempty"`
	SourceID        string            `json:"source_id,omitempty"`
	IntakeID        string            `json:"intake_id,omitempty"`
	ID              string            `json:"id"`
	FileName        string            `json:"file_name"`
	SheetName       string            `json:"sheet_name"`
	TableName       string            `json:"table_name"`
	FileHash        string            `json:"file_hash"`
	Headers         []string          `json:"headers"`
	Rows            []Row             `json:"rows"`
	Mappings        map[string]string `json:"mappings"`
	Grain           string            `json:"grain"`
	Collapse        bool              `json:"collapse_repeated_payroll"`
	ProfileReused   bool              `json:"profile_reused"`
	Approved        bool              `json:"approved"`
	Fingerprint     string            `json:"schema_fingerprint"`
}
type Finding struct {
	Code        string `json:"code"`
	Severity    string `json:"severity"`
	Blocking    bool   `json:"blocking"`
	Message     string `json:"message"`
	TableID     string `json:"table_id"`
	Row         int    `json:"row"`
	Field       string `json:"field"`
	NextStep    string `json:"next_step"`
	RuleVersion string `json:"rule_version"`
	// Output blockers name the affected record and its source evidence so the
	// user can see exactly which fact is missing.
	EmployeeID string   `json:"employee_id,omitempty"`
	Sources    []string `json:"sources,omitempty"`
}
type Fact struct {
	ExactValues     map[string]string `json:"exact_values,omitempty"`
	MinorValues     decimal.UnitsMap  `json:"minor_values,omitempty"`
	FieldCurrencies map[string]string `json:"field_currencies,omitempty"`
	Currency        string            `json:"currency,omitempty"`
	EmployeeID      string            `json:"employee_id"`
	EmployeeName    string            `json:"employee_name"`
	Establishment   string            `json:"establishment"`
	Period          string            `json:"period"`
	Gross           *float64          `json:"gross_wages"`
	Attendance      *float64          `json:"attendance_days"`
	Leave           *float64          `json:"leave_days"`
	Sources         []string          `json:"sources"`
	FormValues      map[string]string `json:"form_values,omitempty"`
}
type Preview struct {
	TotalExact    string  `json:"total_gross_wages_exact"`
	TotalMinor    int64   `json:"total_gross_wages_minor,string"`
	NumericPolicy string  `json:"numeric_policy"`
	Label         string  `json:"label"`
	Version       int     `json:"version"`
	Rows          []Fact  `json:"rows"`
	Total         float64 `json:"total_gross_wages"`
	GeneratedAt   string  `json:"generated_at"`
	ManifestHash  string  `json:"manifest_hash"`
}
type Batch struct {
	CollectionResponses []CollectionResponseReceipt `json:"collection_responses,omitempty"`
	ID                  string                      `json:"id"`
	ClientID            string                      `json:"client_id"`
	Period              string                      `json:"period"`
	CreatedAt           string                      `json:"created_at"`
	Status              string                      `json:"status"`
	Tables              []Table                     `json:"tables"`
	Findings            []Finding                   `json:"findings"`
	Canonical           []Fact                      `json:"canonical"`
	Preview             *Preview                    `json:"preview"`
	Limitations         []string                    `json:"limitations"`
	Revision            int                         `json:"revision"`
	ValidationVersion   int                         `json:"validation_version"`
	History             []Preview                   `json:"history"`
	Reports             [][]Finding                 `json:"validation_history"`
	AcknowledgedAt      string                      `json:"acknowledged_at,omitempty"`
	Outputs             []Output                    `json:"outputs"`
	OutputBlockers      []Finding                   `json:"output_blockers"`
}
type Profile struct {
	Mappings map[string]string `json:"mappings"`
	Grain    string            `json:"grain"`
	Collapse bool              `json:"collapse_repeated_payroll"`
	Version  int               `json:"version"`
}
type Store struct {
	RegisterLayouts      RegisterLayoutStore                  `json:"register_layouts,omitempty"`
	FormTCompleteReviews map[string]FormTCompleteSourceReview `json:"form_t_complete_source_reviews,omitempty"`
	FormTSourceReviews   map[string]FormTLocalSourceReview    `json:"form_t_source_reviews,omitempty"`
	MappingSynonyms      MappingSynonymStore                  `json:"mapping_synonyms,omitempty"`
	NamedTemplates       NamedTemplateStore                   `json:"named_mapping_templates,omitempty"`
	MappingProfiles      map[string][]MappingProfileVersion   `json:"mapping_profiles,omitempty"`
	Intakes              map[string]*Intake                   `json:"intakes,omitempty"`
	Artifacts            map[string]ArtifactBytes             `json:"artifacts"`
	Batches              map[string]*Batch                    `json:"batches"`
	Profiles             map[string]Profile                   `json:"profiles"`
}

var store = Store{Batches: map[string]*Batch{}, Profiles: map[string]Profile{}, Artifacts: map[string]ArtifactBytes{}}
var mu sync.Mutex
var dataDir = "data"
var fields = []string{"employee_id", "employee_name", "establishment", "period", "date", "gross_wages", "attendance_days", "leave_days", "currency", "money_scale"}
var formFields = []string{"employee_register_reference", "designation", "days_worked", "daily_or_piece_rate", "basic_wages", "dearness_allowance", "overtime_wages", "other_cash_allowances", "benefit_value", "total_wages", "pf", "esi", "fines", "damage_loss_deductions", "other_deductions", "total_deductions", "net_paid", "remarks"}

func init() { fields = append(fields, formFields...) }

var currencyRE = regexp.MustCompile(`^[A-Z]{3}$`)
var scopeRE = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func now() string          { return time.Now().UTC().Format(time.RFC3339) }
func hash(b []byte) string { x := sha256.Sum256(b); return hex.EncodeToString(x[:]) }
func id() string {
	b := make([]byte, 12)
	if _, e := rand.Read(b); e != nil {
		panic(e)
	}
	return hex.EncodeToString(b)
}
func save() error {
	b, e := json.MarshalIndent(store, "", "  ")
	if e != nil {
		return e
	}
	if e = os.MkdirAll(dataDir, 0700); e != nil {
		return e
	}
	tmp := filepath.Join(dataDir, "store.tmp")
	if e = os.WriteFile(tmp, b, 0600); e != nil {
		return e
	}
	return os.Rename(tmp, filepath.Join(dataDir, "store.json"))
}
func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, e string) {
	reply(w, status, map[string]string{"error": e})
}
func validPeriod(s string) bool { _, e := time.Parse("2006-01", s); return e == nil }
func normalize(s string) string {
	return strings.NewReplacer(" ", "_", "-", "_", ".", "_").Replace(strings.ToLower(strings.TrimSpace(s)))
}
func suggest(h string) string {
	h = normalize(h)
	aliases := map[string]string{"emp_id": "employee_id", "employee_code": "employee_id", "staff_id": "employee_id", "name": "employee_name", "employee": "employee_name", "site": "establishment", "location": "establishment", "month": "period", "wage_month": "period", "gross": "gross_wages", "gross_salary": "gross_wages", "salary": "gross_wages", "paid_days": "attendance_days", "present_days": "attendance_days", "leave": "leave_days"}
	if v := aliases[h]; v != "" {
		return v
	}
	for _, f := range fields {
		if h == f {
			return f
		}
	}
	return ""
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}
func handler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	origin := r.Header.Get("Origin")
	if origin == "http://localhost:5173" || origin == "http://127.0.0.1:5173" {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.Header().Set("Access-Control-Allow-Methods", "GET,POST,PUT,OPTIONS")
	}
	if r.Method == "OPTIONS" {
		w.WriteHeader(204)
		return
	}
	if r.URL.Path == "/api/health" {
		reply(w, 200, map[string]any{"status": "ok", "mode": "synthetic-development", "legal_qualification": false, "store": storeMode()})
		return
	}
	if r.URL.Path == "/api/fields" {
		out := []map[string]string{}
		for _, f := range fields {
			out = append(out, map[string]string{"key": f, "label": strings.ReplaceAll(f, "_", " ")})
		}
		reply(w, 200, map[string]any{"fields": out, "grains": []string{"monthly", "daily"}})
		return
	}
	if r.URL.Path == "/api/source-evidence" || strings.HasPrefix(r.URL.Path, "/api/source-evidence/") {
		sourceEvidenceRoute(w, r)
		return
	}
	if r.URL.Path == "/api/form-t-synthetic" || strings.HasPrefix(r.URL.Path, "/api/form-t-synthetic/") {
		formTSyntheticRoute(w, r)
		return
	}
	if r.URL.Path == formTCompleteOutputRoot || strings.HasPrefix(r.URL.Path, formTCompleteOutputRoot+"/") {
		formTCompleteOutputRoute(w, r)
		return
	}
	mu.Lock()
	defer mu.Unlock()
	// Collection planning is read-only; response writes implement their own atomic transaction.
	if strings.HasPrefix(r.URL.Path, "/api/collection/") {
		collectionRoute(w, r)
		return
	}
	// All mutations use a deep snapshot. Any server/persistence failure restores
	// in-memory state before releasing the lock, so a retry cannot expose an
	// artifact/profile/revision that failed to commit to disk.
	if r.Method == "POST" || r.Method == "PUT" {
		snapshot, err := json.Marshal(store)
		if err != nil {
			fail(w, 500, "Cannot snapshot development store")
			return
		}
		tracked := &statusWriter{ResponseWriter: w, status: 200}
		w = tracked
		defer func() {
			if tracked.status >= 500 {
				var previous Store
				if err := json.Unmarshal(snapshot, &previous); err != nil {
					panic(err)
				}
				store = previous
			}
		}()
	}
	if r.URL.Path == registerLayoutRoot || strings.HasPrefix(r.URL.Path, registerLayoutRoot+"/") {
		registerLayoutRoute(w, r, &store.RegisterLayouts)
		return
	}
	if r.URL.Path == formTCompleteHTTPRoot || strings.HasPrefix(r.URL.Path, formTCompleteHTTPRoot+"/") {
		formTCompleteSourceRoute(w, r)
		return
	}
	if r.URL.Path == formTDevRoot || strings.HasPrefix(r.URL.Path, formTDevRoot+"/") {
		formTSourceReadinessRoute(w, r)
		return
	}
	if r.URL.Path == "/api/mapping-synonyms" || strings.HasPrefix(r.URL.Path, "/api/mapping-synonyms/") {
		mappingSynonymRoute(w, r)
		return
	}
	if r.URL.Path == "/api/mapping-templates" || strings.HasPrefix(r.URL.Path, "/api/mapping-templates/") {
		namedTemplateRoute(w, r, &store.NamedTemplates, store.Batches)
		return
	}
	if strings.HasPrefix(r.URL.Path, "/api/intakes") {
		intakeRoute(w, r)
		return
	}
	if r.URL.Path == "/api/batches" && r.Method == "POST" {
		upload(w, r)
		return
	}
	client := r.URL.Query().Get("client_id")
	if !scopeRE.MatchString(client) {
		fail(w, 400, "An explicit client_id (letters, digits, hyphen, underscore) is required")
		return
	}
	if r.URL.Path == "/api/batches" && r.Method == "GET" {
		out := []*Batch{}
		for _, b := range store.Batches {
			if b.ClientID == client && matchesBatch(r, b) {
				out = append(out, b)
			}
		}
		sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
		reply(w, 200, map[string]any{"batches": out})
		return
	}
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	if len(parts) < 3 || parts[0] != "api" || parts[1] != "batches" {
		fail(w, 404, "Not found")
		return
	}
	b := store.Batches[parts[2]]
	if b == nil || b.ClientID != client {
		fail(w, 404, "Batch not found for this client")
		return
	}
	if len(parts) == 3 && r.Method == "GET" {
		reply(w, 200, b)
		return
	}
	if len(parts) >= 4 && parts[3] == "outputs" {
		outputRoute(w, r, b, parts[4:])
		return
	}
	if len(parts) != 4 {
		fail(w, 404, "Not found")
		return
	}
	switch parts[3] {
	case "output-readiness":
		if r.Method != "GET" {
			fail(w, 405, "Use GET")
			return
		}
		outputReadinessRoute(w, b)
	case "mapping":
		if r.Method != "PUT" {
			fail(w, 405, "Use PUT")
			return
		}
		mapping(w, r, b)
	case "validate":
		if r.Method != "POST" {
			fail(w, 405, "Use POST")
			return
		}
		validate(b)
		if e := save(); e != nil {
			fail(w, 500, e.Error())
			return
		}
		reply(w, 200, b)
	case "preview":
		if r.Method != "POST" {
			fail(w, 405, "Use POST")
			return
		}
		var req struct {
			Ack bool `json:"acknowledge_warnings"`
		}
		if e := json.NewDecoder(io.LimitReader(r.Body, 1024)).Decode(&req); e != nil && e != io.EOF {
			fail(w, 400, "Invalid preview request")
			return
		}
		if _, err := collectionSupplementIndex(b); err != nil {
			collectionFailure(w, 409, "SUPPLEMENT_SOURCE_CHANGED", err.Error())
			return
		}
		if b.Preview != nil && b.Preview.NumericPolicy == decimal.Version && !requiresFormatReimport(b) {
			reply(w, 200, b)
			return
		} // unchanged manifest retry
		validate(b)
		blocked, warnings := false, false
		for _, f := range b.Findings {
			blocked = blocked || f.Blocking
			warnings = warnings || f.Severity == "warning"
		}
		if blocked || warnings && !req.Ack {
			if !blocked {
				b.Status = "awaiting_acknowledgement"
			}
			if e := save(); e != nil {
				fail(w, 500, e.Error())
				return
			}
			reply(w, 422, b)
			return
		}
		raw, _ := json.Marshal(struct {
			Tables              []Table
			Period              string
			Revision            int
			CollectionResponses []CollectionResponseReceipt `json:"collection_responses,omitempty"`
		}{b.Tables, b.Period, b.Revision, b.CollectionResponses})
		p := Preview{Label: label, Version: len(b.History) + 1, Rows: append([]Fact{}, b.Canonical...), GeneratedAt: now(), ManifestHash: hash(raw)}
		for _, f := range p.Rows {
			if f.Gross != nil {
				n, e := decimal.Add(p.TotalMinor, f.MinorValues["gross_wages"])
				if e != nil {
					fail(w, 422, "Exact wage total exceeds bounded aggregate range")
					return
				}
				p.TotalMinor = n
			}
		}
		p.TotalExact = decimal.Format(p.TotalMinor, decimal.MoneyScale)
		p.NumericPolicy = decimal.Version
		p.Total, _ = strconv.ParseFloat(p.TotalExact, 64)
		b.Preview = &p
		b.History = append(b.History, p)
		b.Status = "preview_ready"
		if req.Ack {
			b.AcknowledgedAt = now()
		}
		if e := save(); e != nil {
			fail(w, 500, e.Error())
			return
		}
		reply(w, 200, b)
	case "export.csv":
		if r.Method != "GET" {
			fail(w, 405, "Use GET")
			return
		}
		if _, err := collectionSupplementIndex(b); err != nil {
			collectionFailure(w, 409, "SUPPLEMENT_SOURCE_CHANGED", err.Error())
			return
		}
		if b.Preview == nil || b.Preview.NumericPolicy != decimal.Version || requiresFormatReimport(b) {
			fail(w, 409, "Generate a current source-format and numeric-policy preview first; older XLSX sources must be re-imported")
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="demonstration-preview.csv"`)
		cw := csv.NewWriter(w)
		cw.Write([]string{label})
		cw.Write([]string{"Employee ID", "Employee name", "Establishment", "Period", "Gross wages", "Attendance days", "Leave days"})
		for _, f := range b.Preview.Rows {
			cw.Write([]string{safeCSV(f.EmployeeID), safeCSV(f.EmployeeName), safeCSV(f.Establishment), f.Period, exactValue(f, "gross_wages", f.Gross), exactValue(f, "attendance_days", f.Attendance), exactValue(f, "leave_days", f.Leave)})
		}
		cw.Flush()
	case "anomalies.csv":
		if r.Method != "GET" {
			fail(w, 405, "Use GET")
			return
		}
		w.Header().Set("Content-Type", "text/csv; charset=utf-8")
		w.Header().Set("Content-Disposition", `attachment; filename="data-quality-anomalies.csv"`)
		cw := csv.NewWriter(w)
		cw.Write([]string{"Batch", "Validation version", "Code", "Severity", "Blocking", "Table", "Row", "Field", "Message", "Next step", "Rule version"})
		for _, f := range b.Findings {
			cw.Write([]string{b.ID, strconv.Itoa(b.ValidationVersion), f.Code, f.Severity, strconv.FormatBool(f.Blocking), f.TableID, strconv.Itoa(f.Row), safeCSV(f.Field), safeCSV(f.Message), safeCSV(f.NextStep), f.RuleVersion})
		}
		cw.Flush()
	default:
		fail(w, 404, "Not found")
	}
}
func safeCSV(s string) string {
	if strings.ContainsAny(strings.TrimLeft(s, " \t\r\n")[:min(1, len(strings.TrimLeft(s, " \t\r\n")))], "=+-@") {
		return "'" + s
	}
	return s
}
func num(p *float64) string {
	if p == nil {
		return ""
	}
	return strconv.FormatFloat(*p, 'f', -1, 64)
}
func upload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 20<<20)
	if e := r.ParseMultipartForm(20 << 20); e != nil {
		fail(w, 400, "Upload exceeds 20 MiB or is malformed")
		return
	}
	if r.MultipartForm != nil {
		defer r.MultipartForm.RemoveAll()
	}
	client, period := requestClient(r), r.FormValue("period")
	if !scopeRE.MatchString(client) || !validPeriod(period) {
		fail(w, 400, "client_id and explicit reporting period YYYY-MM are required")
		return
	}
	files := r.MultipartForm.File["files[]"]
	files = append(files, r.MultipartForm.File["files"]...)
	if len(files) == 0 || len(files) > 12 {
		fail(w, 400, "Upload 1–12 CSV/XLSX files")
		return
	}
	b := &Batch{ID: id(), ClientID: client, Period: period, CreatedAt: now(), Status: "mapping_required", Tables: []Table{}, Findings: []Finding{}, Canonical: []Fact{}, Limitations: limitations, Revision: 1, History: []Preview{}, Reports: [][]Finding{}}
	seen := map[string]bool{}
	rawFiles := map[string][]byte{}
	for _, f := range files {
		in, e := f.Open()
		if e != nil {
			fail(w, 400, e.Error())
			return
		}
		raw, e := io.ReadAll(io.LimitReader(in, (8<<20)+1))
		in.Close()
		if e != nil || len(raw) > 8<<20 {
			fail(w, 400, "Each file must be at most 8 MiB")
			return
		}
		digest := hash(raw)
		if seen[digest] {
			continue
		}
		seen[digest] = true
		name := filepath.Base(f.Filename)
		tables, e := parseFile(name, raw)
		if e != nil {
			fail(w, 400, name+": "+e.Error())
			return
		}
		for i := range tables {
			t := &tables[i]
			t.ID = id()
			t.FileName = name
			t.FileHash = digest
			t.Mappings = map[string]string{}
			for _, h := range t.Headers {
				t.Mappings[h] = suggest(h)
			}
			sorted := append([]string{}, t.Headers...)
			sort.Strings(sorted)
			t.Fingerprint = hash([]byte(strings.Join(sorted, "\x00") + "\x00units:" + unitFingerprint(*t)))
			if p, ok := store.Profiles[client+":"+t.Fingerprint]; ok {
				t.Mappings = p.Mappings
				t.Grain = p.Grain
				t.Collapse = p.Collapse
				t.ProfileReused = true
				t.Approved = false // Mapping reuse is suggested; semantics/grain require explicit review in this slice.
			}
			b.Tables = append(b.Tables, *t)
		}
		rawFiles[digest] = raw
	}
	if len(b.Tables) == 0 {
		fail(w, 400, "No nonempty tables found")
		return
	}
	if e := os.MkdirAll(filepath.Join(dataDir, "sources", client, b.ID), 0700); e != nil {
		fail(w, 500, e.Error())
		return
	}
	for digest, raw := range rawFiles {
		if e := os.WriteFile(filepath.Join(dataDir, "sources", client, b.ID, digest), raw, 0600); e != nil {
			fail(w, 500, e.Error())
			return
		}
	}
	store.Batches[b.ID] = b
	if e := save(); e != nil {
		delete(store.Batches, b.ID)
		fail(w, 500, e.Error())
		return
	}
	reply(w, 201, b)
}
func mapping(w http.ResponseWriter, r *http.Request, b *Batch) {
	var req struct {
		ExpectedRevision *int `json:"expected_revision"`
		Tables           []struct {
			TableID           string                  `json:"table_id"`
			SynonymLearning   []SynonymLearningInput  `json:"synonym_learning,omitempty"`
			Profile           *ProfileReference       `json:"profile_reference,omitempty"`
			TemplateReference *NamedTemplateReference `json:"template_reference,omitempty"`
			TemplateAction    *NamedTemplateAction    `json:"template_action,omitempty"`
			Mappings          map[string]string       `json:"mappings"`
			Grain             string                  `json:"grain"`
			Collapse          bool                    `json:"collapse_repeated_payroll"`
		} `json:"tables"`
		Save bool `json:"save_profile"`
	}
	if e := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); e != nil {
		fail(w, 400, "Invalid mapping JSON")
		return
	}
	// Every mapping write, including an explicitly manual one, must be based on
	// the current immutable-source batch revision. The handler lock makes this
	// check and the subsequent commit atomic across concurrent requests.
	if req.ExpectedRevision == nil || *req.ExpectedRevision != b.Revision {
		fail(w, 409, "Missing or stale expected_revision; reload the batch and review mappings before retrying")
		return
	}
	updated := append([]Table{}, b.Tables...)
	namedInputs := []NamedTemplateInput{}
	synonymInputs := []SynonymCommitInput{}
	seen := map[string]bool{}
	for _, m := range req.Tables {
		idx := -1
		for i, t := range updated {
			if t.ID == m.TableID {
				idx = i
			}
		}
		if idx < 0 || seen[m.TableID] {
			fail(w, 400, "Unknown or duplicate table_id")
			return
		}
		seen[m.TableID] = true
		if m.Profile != nil && m.TemplateReference != nil {
			fail(w, 400, "Choose one legacy profile or named template reference")
			return
		}
		if req.Save && (m.TemplateReference != nil || m.TemplateAction != nil && m.TemplateAction.Mode != "" && m.TemplateAction.Mode != "none") {
			fail(w, 400, "Named template review cannot also request implicit legacy profile saving")
			return
		}
		if updated[idx].TemplateOnly {
			fail(w, 400, "Template-only source is schema reference; upload populated data before approving processing mappings")
			return
		}
		if m.Grain != "daily" && m.Grain != "monthly" {
			fail(w, 400, "Declare daily or monthly grain")
			return
		}
		used := map[string]bool{}
		for h, f := range m.Mappings {
			known := false
			for _, k := range updated[idx].Headers {
				known = known || k == h
			}
			if !known {
				fail(w, 400, "Mapping references unknown source header")
				return
			}
			if f == "" {
				continue
			}
			valid := false
			for _, k := range fields {
				valid = valid || k == f
			}
			if !valid || used[f] {
				fail(w, 400, "Invalid or duplicate canonical mapping: "+f)
				return
			}
			used[f] = true
		}
		if err := validateProfileReference(b.ClientID, updated[idx], m.Profile); err != nil {
			fail(w, 409, err.Error())
			return
		}
		updated[idx].MappingOrigin = m.Profile
		updated[idx].SavedProfile = nil
		updated[idx].Mappings = m.Mappings
		updated[idx].Grain = m.Grain
		updated[idx].Collapse = m.Collapse
		updated[idx].Approved = true
		updated[idx].StructuralFingerprint = structuralSchemaFingerprint(updated[idx])
		updated[idx].ProfileReused = false
		namedInputs = append(namedInputs, NamedTemplateInput{Table: updated[idx], Reference: m.TemplateReference, Action: m.TemplateAction})
		synonymInputs = append(synonymInputs, SynonymCommitInput{Table: updated[idx], Learn: m.SynonymLearning})
	}
	if len(req.Tables) == 0 {
		fail(w, 400, "At least one table mapping is required")
		return
	}
	namedPlan, namedErr := prepareNamedTemplateCommit(b.ClientID, b.ID, b.Revision+1, namedInputs, store.NamedTemplates)
	if namedErr != nil {
		replyNamedTemplateError(w, namedErr)
		return
	}
	for i := range updated {
		if result, ok := namedPlan.Results[updated[i].ID]; ok {
			updated[i].TemplateOrigin = result.Origin
			updated[i].SavedTemplate = result.Saved
		}
	}
	// Learning is a pure preflight of these exact manually confirmed mappings.
	// Any invalid context or stale dictionary version rejects the whole commit.
	for i := range synonymInputs {
		for _, t := range updated {
			if t.ID == synonymInputs[i].Table.ID {
				synonymInputs[i].Table = t
			}
		}
	}
	synonymPlan, synonymErr := prepareSynonymCommit(b.ClientID, b.ID, b.Revision+1, synonymInputs, store.MappingSynonyms)
	if synonymErr != nil {
		replyNamedTemplateError(w, synonymErr)
		return
	}
	for i := range updated {
		if seen[updated[i].ID] {
			updated[i].SynonymLearningReceipts = synonymPlan.Results[updated[i].ID]
		}
	}
	store.MappingSynonyms = synonymPlan.Store
	store.NamedTemplates = namedPlan.Store
	b.OutputBlockers = nil
	b.Tables = updated
	b.Revision++
	b.Preview = nil
	b.Canonical = []Fact{}
	b.Findings = []Finding{}
	b.Status = "mapped"
	b.AcknowledgedAt = ""
	if req.Save {
		for i := range b.Tables {
			t := &b.Tables[i]
			if t.Approved && seen[t.ID] {
				saveMappingProfile(b, t)
				key := b.ClientID + ":" + t.Fingerprint
				p := store.Profiles[key]
				store.Profiles[key] = Profile{t.Mappings, t.Grain, t.Collapse, p.Version + 1}
			}
		}
	}
	if e := save(); e != nil {
		fail(w, 500, e.Error())
		return
	}
	reply(w, 200, b)
}
func storeMode() string {
	if databaseDSN(os.Getenv) != "" && !strings.HasPrefix(databaseDSN(os.Getenv), "invalid://") {
		return "postgres"
	}
	return "file"
}
func main() {
	var limitErr error
	intakeLimits, limitErr = configuredIntakeLimits(os.Getenv)
	if limitErr != nil {
		log.Fatal(limitErr)
	}
	// There is deliberately no production identity/privacy configuration in this binary.
	// Never silently expose the legacy client_id partitioning as authorization.
	if os.Getenv("RECORDS_DEVELOPMENT_MODE") != "synthetic-only" {
		log.Fatal("production service unconfigured; legacy synthetic API requires RECORDS_DEVELOPMENT_MODE=synthetic-only")
	}

	if s := os.Getenv("DATA_DIR"); s != "" {
		dataDir = s
	}
	if raw, e := os.ReadFile(filepath.Join(dataDir, "store.json")); e == nil {
		if e = json.Unmarshal(raw, &store); e != nil {
			log.Fatal(e)
		}
	}
	addr, addrErr := listenAddress(os.Getenv)
	if addrErr != nil {
		log.Fatal(addrErr)
	}
	v2, closeV2, v2Err := buildV2(dataDir, os.Getenv)
	if v2Err != nil {
		log.Fatal(v2Err)
	}
	defer closeV2()
	srv := &http.Server{Addr: addr, Handler: rootHandler(v2, legacyGate(http.HandlerFunc(handler)), os.Getenv("RECORDS_STATIC_DIR")), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second, WriteTimeout: 120 * time.Second, IdleTimeout: 60 * time.Second}
	log.Printf("Synthetic development API on http://%s", srv.Addr)
	log.Fatal(srv.ListenAndServe())
}

func exactValue(f Fact, key string, legacy *float64) string {
	if v, ok := f.ExactValues[key]; ok {
		return v
	}
	return num(legacy)
}
