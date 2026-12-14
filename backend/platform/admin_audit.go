// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Audit log (phase 2, workstream E; ADM04).
//
// Every mutating API call, and every call made under a support access grant,
// is appended to an append-only log: one JSONL file per org per month,
// DATA_DIR/audit/<org_id>/<YYYY-MM>.jsonl. A line records who (actor, org,
// grant), what (method, route pattern, subject id), the outcome (status,
// error code, duration) and when (time, request id). Request and response
// bodies are never stored.
//
// Tamper evidence: each line carries "prev", the sha256 of the previous
// line's bytes (the first line of a file chains to a genesis value derived
// from the org and month), and a sequence number. A small head file
// (<YYYY-MM>.head.json) holds the count and the hash of the last line, so a
// truncated, edited, reordered or deleted line is detected by verify.

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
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

	"github.com/jackc/pgx/v5/pgxpool"
)

// AuditEntry is one line of the audit log.
type AuditEntry struct {
	Seq        int64     `json:"seq"`
	Time       time.Time `json:"time"`
	RequestID  string    `json:"request_id"`
	OrgID      string    `json:"org_id"`                 // the org whose data or settings were touched
	ActorID    string    `json:"actor_id,omitempty"`     // user id, or "system"
	ActorEmail string    `json:"actor_email,omitempty"`  // for reading the log; never a password or token
	ActorRole  string    `json:"actor_role,omitempty"`   // role id
	ActorOrgID string    `json:"actor_org_id,omitempty"` // the actor's own org (differs under a grant)
	OnBehalfOf string    `json:"on_behalf_of,omitempty"` // the client org the actor acted in under a grant
	GrantID    string    `json:"grant_id,omitempty"`
	Method     string    `json:"method"`
	Route      string    `json:"route"` // route pattern, e.g. /bundles/{id}
	SubjectID  string    `json:"subject_id,omitempty"`
	Status     int       `json:"status"`
	ErrorCode  string    `json:"error_code,omitempty"`
	DurationMS int64     `json:"duration_ms"`
	Action     string    `json:"action,omitempty"` // system events (retention, deletion)
	Detail     string    `json:"detail,omitempty"` // short system detail; never payroll or identity data
	Prev       string    `json:"prev"`
}

type auditHead struct {
	Seq  int64  `json:"seq"`
	Last string `json:"last"`
}

type auditLog struct {
	mu    sync.Mutex
	dir   string
	heads map[string]auditHead // org|month
	// pg is set when the server has Postgres: the chain lives in
	// records.audit_event / audit_head (docsplit_audit.go).
	pg *pgxpool.Pool
}

func newAuditLog(dataDir string) *auditLog {
	return &auditLog{dir: filepath.Join(dataDir, "audit"), heads: map[string]auditHead{}}
}

var auditMonthRe = regexp.MustCompile(`^20[0-9]{2}-(0[1-9]|1[0-2])$`)

func (l *auditLog) paths(orgID, month string) (string, string, error) {
	if !validOrgID(orgID) || !auditMonthRe.MatchString(month) {
		return "", "", fmt.Errorf("audit: invalid org %q or month %q", orgID, month)
	}
	d := filepath.Join(l.dir, orgID)
	return filepath.Join(d, month+".jsonl"), filepath.Join(d, month+".head.json"), nil
}

func auditGenesis(orgID, month string) string {
	h := sha256.Sum256([]byte("records-audit-genesis|" + orgID + "|" + month))
	return hex.EncodeToString(h[:])
}

func auditLineHash(line []byte) string {
	h := sha256.Sum256(line)
	return hex.EncodeToString(h[:])
}

// head returns the chain head of a file, from the head file, or by scanning
// the log when the head file is missing (first use after an upgrade).
func (l *auditLog) head(orgID, month string) (auditHead, error) {
	key := orgID + "|" + month
	if h, ok := l.heads[key]; ok {
		return h, nil
	}
	logPath, headPath, err := l.paths(orgID, month)
	if err != nil {
		return auditHead{}, err
	}
	h := auditHead{Last: auditGenesis(orgID, month)}
	if b, err := os.ReadFile(headPath); err == nil {
		if err := json.Unmarshal(b, &h); err != nil {
			return auditHead{}, fmt.Errorf("audit: corrupt head %s: %w", headPath, err)
		}
	} else if errors.Is(err, os.ErrNotExist) {
		if f, err := os.Open(logPath); err == nil {
			sc := bufio.NewScanner(f)
			sc.Buffer(make([]byte, 64*1024), 1<<20)
			for sc.Scan() {
				h.Seq++
				h.Last = auditLineHash(sc.Bytes())
			}
			f.Close()
		}
	} else {
		return auditHead{}, err
	}
	l.heads[key] = h
	return h, nil
}

// append writes e (Seq and Prev are assigned here) and returns it.
func (l *auditLog) append(e AuditEntry) (AuditEntry, error) {
	if l.pg != nil {
		return l.pgAppend(e)
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	month := e.Time.UTC().Format("2006-01")
	logPath, headPath, err := l.paths(e.OrgID, month)
	if err != nil {
		return e, err
	}
	h, err := l.head(e.OrgID, month)
	if err != nil {
		return e, err
	}
	e.Seq, e.Prev = h.Seq+1, h.Last
	line, err := json.Marshal(e)
	if err != nil {
		return e, err
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o700); err != nil {
		return e, fmt.Errorf("audit: create directory for %s: %w", e.OrgID, err)
	}
	f, err := os.OpenFile(logPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return e, err
	}
	_, werr := f.Write(append(line, '\n'))
	if werr == nil {
		werr = f.Sync()
	}
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return e, fmt.Errorf("audit: append to %s %s: %w", e.OrgID, month, werr)
	}
	nh := auditHead{Seq: e.Seq, Last: auditLineHash(line)}
	hb, _ := json.Marshal(nh)
	if err := writeFileAtomic(headPath, hb); err != nil {
		delete(l.heads, e.OrgID+"|"+month) // rescan next time
		return e, fmt.Errorf("audit: write head of %s %s: %w", e.OrgID, month, err)
	}
	l.heads[e.OrgID+"|"+month] = nh
	return e, nil
}

// months lists the months that have a log file for orgID, newest first.
func (l *auditLog) months(orgID string) []string {
	if l.pg != nil {
		return l.pgMonths(orgID)
	}
	if !validOrgID(orgID) {
		return nil
	}
	ents, _ := os.ReadDir(filepath.Join(l.dir, orgID))
	var out []string
	for _, e := range ents {
		if m := strings.TrimSuffix(e.Name(), ".jsonl"); m != e.Name() && auditMonthRe.MatchString(m) {
			out = append(out, m)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(out)))
	return out
}

// orgs lists every org with an audit directory.
func (l *auditLog) orgs() []string {
	if l.pg != nil {
		return l.pgOrgs()
	}
	ents, _ := os.ReadDir(l.dir)
	var out []string
	for _, e := range ents {
		if e.IsDir() && validOrgID(e.Name()) {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

// read returns the entries of one file in order.
func (l *auditLog) read(orgID, month string) ([]AuditEntry, error) {
	if l.pg != nil {
		return l.pgRead(orgID, month)
	}
	logPath, _, err := l.paths(orgID, month)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(logPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []AuditEntry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		var e AuditEntry
		if json.Unmarshal(sc.Bytes(), &e) == nil {
			out = append(out, e)
		}
	}
	return out, sc.Err()
}

// rawFile returns a log file's bytes (privacy export).
func (l *auditLog) rawFile(orgID, month string) ([]byte, error) {
	if l.pg != nil {
		return l.pgRawFile(orgID, month)
	}
	logPath, _, err := l.paths(orgID, month)
	if err != nil {
		return nil, err
	}
	return os.ReadFile(logPath)
}

// AuditVerification is the result of checking one log file's chain.
type AuditVerification struct {
	OrgID   string `json:"org_id"`
	Month   string `json:"month"`
	Lines   int64  `json:"lines"`
	OK      bool   `json:"ok"`
	BadSeq  int64  `json:"bad_seq,omitempty"` // first line that fails
	Problem string `json:"problem,omitempty"`
}

// verify recomputes the chain of one file and compares it with its head.
func (l *auditLog) verify(orgID, month string) AuditVerification {
	if l.pg != nil {
		return l.pgVerify(orgID, month)
	}
	v := AuditVerification{OrgID: orgID, Month: month}
	logPath, headPath, err := l.paths(orgID, month)
	if err != nil {
		v.Problem = err.Error()
		return v
	}
	l.mu.Lock() // a consistent view against concurrent appends
	defer l.mu.Unlock()
	f, err := os.Open(logPath)
	if err != nil {
		v.Problem = "log file missing"
		return v
	}
	defer f.Close()
	prev := auditGenesis(orgID, month)
	br := bufio.NewReader(f)
	for {
		line, err := br.ReadBytes('\n')
		if len(line) == 0 && err == io.EOF {
			break
		}
		if err != nil && err != io.EOF {
			v.Problem = "read error"
			return v
		}
		if !bytes.HasSuffix(line, []byte("\n")) {
			v.BadSeq, v.Problem = v.Lines+1, "incomplete last line"
			return v
		}
		line = bytes.TrimSuffix(line, []byte("\n"))
		v.Lines++
		var e AuditEntry
		if json.Unmarshal(line, &e) != nil {
			v.BadSeq, v.Problem = v.Lines, "line is not valid JSON"
			return v
		}
		if e.Seq != v.Lines {
			v.BadSeq, v.Problem = v.Lines, fmt.Sprintf("sequence %d where %d was expected (line removed or reordered)", e.Seq, v.Lines)
			return v
		}
		if e.Prev != prev {
			v.BadSeq, v.Problem = v.Lines, "hash chain broken: the previous line was changed or removed"
			return v
		}
		if e.OrgID != orgID {
			v.BadSeq, v.Problem = v.Lines, "line belongs to another org"
			return v
		}
		prev = auditLineHash(line)
	}
	var h auditHead
	b, err := os.ReadFile(headPath)
	if err != nil || json.Unmarshal(b, &h) != nil {
		v.Problem = "head file missing or unreadable"
		return v
	}
	if h.Seq != v.Lines || h.Last != prev {
		v.BadSeq, v.Problem = v.Lines, fmt.Sprintf("head records %d lines; the log ends at %d or its last line changed (truncated or edited)", h.Seq, v.Lines)
		return v
	}
	v.OK = true
	return v
}

// ---------- recording ----------

// auditRecorder wraps the response of one API request so the router can
// record its outcome. It keeps at most the first 4 KiB of a mutating
// request's response, only to read a created resource's "id" or an error
// "code"; the body itself is never stored.
type auditRecorder struct {
	http.ResponseWriter
	s       *Server
	r       *http.Request
	start   time.Time
	reqID   string
	status  int
	keep    bool
	buf     []byte
	route   *route
	params  params
	auth    *authCtx
	skipped bool
}

const auditPeekBytes = 4096

func (s *Server) beginAudit(w http.ResponseWriter, r *http.Request) *auditRecorder {
	id := newID("req_")
	w.Header().Set("X-Request-Id", id)
	return &auditRecorder{ResponseWriter: w, s: s, r: r, start: time.Now(), reqID: id, keep: isMutating(r.Method)}
}

func (a *auditRecorder) WriteHeader(code int) {
	if a.status == 0 {
		a.status = code
	}
	a.ResponseWriter.WriteHeader(code)
}

func (a *auditRecorder) Write(b []byte) (int, error) {
	if a.status == 0 {
		a.status = http.StatusOK
	}
	if a.keep && len(a.buf) < auditPeekBytes {
		n := auditPeekBytes - len(a.buf)
		if n > len(b) {
			n = len(b)
		}
		a.buf = append(a.buf, b[:n]...)
	}
	return a.ResponseWriter.Write(b)
}

// matched notes the route and parameters once the router has matched them.
func (a *auditRecorder) matched(rte *route, p params) { a.route, a.params = rte, p }

// finish records the request if it mutates or ran under a support grant.
func (a *auditRecorder) finish() {
	if a.route == nil || a.skipped {
		return
	}
	ctx := a.auth
	underGrant := ctx != nil && ctx.Grant != nil
	if !isMutating(a.r.Method) && !underGrant {
		return
	}
	status := a.status
	if status == 0 {
		status = http.StatusOK
	}
	e := AuditEntry{Time: a.s.now(), RequestID: a.reqID, Method: a.r.Method, Route: "/" + strings.Join(a.route.segs, "/"),
		Status: status, DurationMS: time.Since(a.start).Milliseconds()}
	var peek struct {
		ID   any    `json:"id"`
		Code string `json:"code"`
		User *struct {
			ID    string `json:"id"`
			Email string `json:"email"`
		} `json:"user"`
		Org *struct {
			ID string `json:"id"`
		} `json:"org"`
	}
	if len(a.buf) > 0 && len(a.buf) < auditPeekBytes {
		_ = json.Unmarshal(a.buf, &peek)
	}
	if status >= 400 {
		e.ErrorCode = truncate(peek.Code, 64)
	}
	if id := a.params["id"]; id != "" {
		e.SubjectID = id
	} else if len(a.params) > 0 {
		keys := make([]string, 0, len(a.params))
		for k := range a.params {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		e.SubjectID = a.params[keys[0]]
	} else if s, ok := peek.ID.(string); ok && status < 300 {
		e.SubjectID = s
	}
	e.SubjectID = truncate(e.SubjectID, 128)
	switch {
	case ctx != nil:
		e.OrgID, e.ActorID, e.ActorEmail, e.ActorRole = ctx.Org.ID, ctx.User.ID, ctx.User.Email, ctx.Role.ID
		e.ActorOrgID = ctx.User.OrgID
		if underGrant {
			e.GrantID, e.OnBehalfOf = ctx.Grant.ID, ctx.Org.ID
		}
	case status < 300 && peek.User != nil && peek.Org != nil:
		// sign-in and registration: the response names the new session's user
		e.OrgID, e.ActorID, e.ActorEmail, e.ActorOrgID = peek.Org.ID, peek.User.ID, peek.User.Email, peek.Org.ID
	default:
		return // no org to attribute (unauthenticated failure)
	}
	a.s.writeAudit(e)
	if underGrant && ctx.User.OrgID != ctx.Org.ID {
		e.OrgID = ctx.User.OrgID // the support org's own log shows its people's actions too
		a.s.writeAudit(e)
	}
}

func (s *Server) auditLog() *auditLog {
	s.admin.auditOnce.Do(func() {
		l := newAuditLog(s.cfg.DataDir)
		l.pg = s.tenantDocPool()
		s.admin.audit = l
	})
	return s.admin.audit
}

func (s *Server) writeAudit(e AuditEntry) {
	if e.OrgID == "" {
		return
	}
	if _, err := s.auditLog().append(e); err != nil {
		log.Printf("platform: audit append for %s: %v", e.OrgID, err)
	}
}

// auditSystem records an action taken by the server itself (retention sweep,
// a deletion executed after its hold) or an explicit material action.
func (s *Server) auditSystem(orgID, action, subject, detail string) {
	s.writeAudit(AuditEntry{Time: s.now(), RequestID: newID("req_"), OrgID: orgID, ActorID: "system", Method: "SYSTEM",
		Route: "(system)", Action: action, SubjectID: subject, Detail: truncate(detail, 300), Status: http.StatusOK})
}

// ---------- viewer ----------

type auditFilter struct {
	orgs             []string
	from, to         string // months
	actor, method    string
	route, q         string
	status           string // 2xx | 4xx | 5xx | error | exact code
	grantOnly        bool
	limit            int
	fromTime, toTime time.Time
}

// auditScope resolves which orgs the caller may read: their own org, or
// every org for a platform org member with audit.read.
func (s *Server) auditScope(a *authCtx, want string) ([]string, *apiError) {
	if a.Org.Kind != "platform" || a.Grant != nil || !a.can("audit.platform") {
		if want != "" && want != a.Org.ID {
			return nil, errNotFoundAPI
		}
		return []string{a.Org.ID}, nil
	}
	if want != "" {
		if !validOrgID(want) {
			return nil, errf(http.StatusBadRequest, "invalid_org", "invalid org_id")
		}
		return []string{want}, nil
	}
	return s.auditLog().orgs(), nil
}

func (s *Server) parseAuditFilter(a *authCtx, r *http.Request) (auditFilter, *apiError) {
	q := r.URL.Query()
	f := auditFilter{actor: strings.ToLower(strings.TrimSpace(q.Get("actor"))), method: strings.ToUpper(strings.TrimSpace(q.Get("method"))),
		route: strings.TrimSpace(q.Get("route")), q: strings.ToLower(strings.TrimSpace(q.Get("q"))), status: strings.TrimSpace(q.Get("status")),
		grantOnly: q.Get("grant") == "1" || q.Get("grant") == "true"}
	orgs, e := s.auditScope(a, strings.TrimSpace(q.Get("org_id")))
	if e != nil {
		return f, e
	}
	f.orgs = orgs
	now := s.now()
	f.to, f.from = now.Format("2006-01"), now.AddDate(0, -2, 0).Format("2006-01")
	if v := q.Get("from"); v != "" {
		t, err := time.Parse("2006-01-02", v)
		if err != nil {
			return f, errf(http.StatusBadRequest, "invalid_date", "from must be YYYY-MM-DD")
		}
		f.fromTime, f.from = t, t.Format("2006-01")
	}
	if v := q.Get("to"); v != "" {
		t, err := time.Parse("2006-01-02", v)
		if err != nil {
			return f, errf(http.StatusBadRequest, "invalid_date", "to must be YYYY-MM-DD")
		}
		f.toTime, f.to = t.Add(24*time.Hour), t.Format("2006-01")
	}
	if f.from > f.to {
		return f, errf(http.StatusBadRequest, "invalid_range", "from is after to")
	}
	f.limit = 200
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > 5000 {
			return f, errf(http.StatusBadRequest, "invalid_limit", "limit must be 1 to 5000")
		}
		f.limit = n
	}
	return f, nil
}

func (f auditFilter) match(e AuditEntry) bool {
	if !f.fromTime.IsZero() && e.Time.Before(f.fromTime) {
		return false
	}
	if !f.toTime.IsZero() && !e.Time.Before(f.toTime) {
		return false
	}
	if f.actor != "" && !strings.Contains(strings.ToLower(e.ActorEmail+" "+e.ActorID), f.actor) {
		return false
	}
	if f.method != "" && e.Method != f.method {
		return false
	}
	if f.route != "" && !strings.Contains(e.Route, f.route) {
		return false
	}
	if f.grantOnly && e.GrantID == "" {
		return false
	}
	switch f.status {
	case "":
	case "2xx", "3xx", "4xx", "5xx":
		if strconv.Itoa(e.Status)[0] != f.status[0] {
			return false
		}
	case "error":
		if e.Status < 400 {
			return false
		}
	default:
		if strconv.Itoa(e.Status) != f.status {
			return false
		}
	}
	if f.q != "" {
		hay := strings.ToLower(strings.Join([]string{e.Route, e.SubjectID, e.ErrorCode, e.Action, e.Detail, e.RequestID, e.ActorEmail, e.GrantID}, " "))
		if !strings.Contains(hay, f.q) {
			return false
		}
	}
	return true
}

// query returns matching entries newest first (up to f.limit) and whether
// more matched.
func (s *Server) queryAudit(f auditFilter) ([]AuditEntry, bool, []string) {
	var out []AuditEntry
	var problems []string
	l := s.auditLog()
	for _, org := range f.orgs {
		for _, m := range l.months(org) {
			if m < f.from || m > f.to {
				continue
			}
			es, err := l.read(org, m)
			if err != nil {
				problems = append(problems, org+" "+m+": unreadable")
				continue
			}
			for _, e := range es {
				if f.match(e) {
					out = append(out, e)
				}
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Time.Equal(out[j].Time) {
			return out[i].Time.After(out[j].Time)
		}
		return out[i].Seq > out[j].Seq
	})
	more := len(out) > f.limit
	if more {
		out = out[:f.limit]
	}
	return out, more, problems
}

func (s *Server) orgNames() map[string]string {
	names := map[string]string{}
	if orgs, err := s.repo.ListOrgs(); err == nil {
		for _, o := range orgs {
			names[o.ID] = o.Name
		}
	}
	return names
}

func (s *Server) handleAuditList(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	f, e := s.parseAuditFilter(a, r)
	if e != nil {
		return e
	}
	items, more, problems := s.queryAudit(f)
	if items == nil {
		items = []AuditEntry{}
	}
	names := s.orgNames()
	orgs := []map[string]string{}
	cross := a.Org.Kind == "platform" && a.Grant == nil && a.can("audit.platform")
	if cross {
		for _, id := range s.auditLog().orgs() {
			orgs = append(orgs, map[string]string{"id": id, "name": names[id]})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "more": more, "org_names": names, "orgs": orgs,
		"cross_org": cross, "from": f.from, "to": f.to, "problems": problems,
		"format": "JSONL per org per month; each line carries the sha256 of the previous line (prev) and a sequence number; bodies are never stored"})
	return nil
}

// auditCSVCell neutralises spreadsheet formulas: a cell starting with = + - @,
// tab or carriage return is prefixed with an apostrophe.
func auditCSVCell(v string) string {
	if v != "" && strings.ContainsRune("=+-@\t\r", rune(v[0])) {
		return "'" + v
	}
	return v
}

func (s *Server) handleAuditExport(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	f, e := s.parseAuditFilter(a, r)
	if e != nil {
		return e
	}
	if r.URL.Query().Get("limit") == "" {
		f.limit = 5000
	}
	items, _, _ := s.queryAudit(f)
	names := s.orgNames()
	var buf bytes.Buffer
	cw := csv.NewWriter(&buf)
	_ = cw.Write([]string{"time", "org_id", "org_name", "actor_email", "actor_id", "actor_role", "actor_org_id", "on_behalf_of", "grant_id",
		"method", "route", "subject_id", "status", "error_code", "duration_ms", "action", "detail", "request_id", "seq", "prev_sha256"})
	for _, x := range items {
		row := []string{x.Time.UTC().Format(time.RFC3339), x.OrgID, names[x.OrgID], x.ActorEmail, x.ActorID, x.ActorRole, x.ActorOrgID, x.OnBehalfOf, x.GrantID,
			x.Method, x.Route, x.SubjectID, strconv.Itoa(x.Status), x.ErrorCode, strconv.FormatInt(x.DurationMS, 10), x.Action, x.Detail, x.RequestID,
			strconv.FormatInt(x.Seq, 10), x.Prev}
		for i := range row {
			row[i] = auditCSVCell(row[i])
		}
		_ = cw.Write(row)
	}
	cw.Flush()
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="records-audit-%s.csv"`, s.now().Format("20060102-1504")))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(buf.Bytes())
	return nil
}

func (s *Server) handleAuditVerify(w http.ResponseWriter, r *http.Request, _ params, a *authCtx) *apiError {
	orgs, e := s.auditScope(a, strings.TrimSpace(r.URL.Query().Get("org_id")))
	if e != nil {
		return e
	}
	month := r.URL.Query().Get("month")
	if month != "" && !auditMonthRe.MatchString(month) {
		return errf(http.StatusBadRequest, "invalid_month", "month must be YYYY-MM")
	}
	out := []AuditVerification{}
	ok := true
	for _, org := range orgs {
		for _, m := range s.auditLog().months(org) {
			if month != "" && m != month {
				continue
			}
			v := s.auditLog().verify(org, m)
			ok = ok && v.OK
			out = append(out, v)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": ok, "files": out, "checked_at": s.now()})
	return nil
}
