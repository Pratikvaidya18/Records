// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Generic HRMS / payroll adapters:
//
//	drop_folder  CSV files dropped into a folder: the server-side end of an
//	             SFTP drop. The folder lives under DATA_DIR/connector-drop/
//	             <org tag>/ (a sync agent or the SFTP server writes there);
//	             Records itself opens no SFTP session (no SFTP client is
//	             pinned in this build), so the local folder is both the
//	             transport and its test double.
//	rest_json    a REST API returning JSON, with configurable endpoints,
//	             pagination, incremental parameter and field mapping.
//	email_intake scheduled e-mail attachment intake: a design stub only;
//	             Records reads no mailbox.
//
// Outbound calls go only to the configured address, over https (plain http
// and loopback or private addresses are refused unless
// RECORDS_CONNECTORS_ALLOW_LOCAL=1, used by tests and local fakes), with a
// deadline, bounded retries on 429 / 5xx / network errors, a response-size
// cap and a page cap.

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	connMaxBody    = 10 << 20
	connMaxPages   = 1000
	connMaxRecords = 200000
	connMaxRetries = 3
)

// connBackoff is the first retry delay (doubled per attempt).
var connBackoff = 300 * time.Millisecond

var connResources = []string{"employees", "attendance", "payroll"}

func connHTTPClient() *http.Client {
	return &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// connGuardURL refuses addresses outside the outbound policy.
func connGuardURL(raw string, allowLAN bool) (*url.URL, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil {
		return nil, errors.New("not an absolute address")
	}
	if allowLAN {
		if u.Scheme != "https" && u.Scheme != "http" {
			return nil, errors.New("http(s) only")
		}
		return u, nil
	}
	if u.Scheme != "https" {
		return nil, errors.New("https only")
	}
	host := u.Hostname()
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".localhost") {
		return nil, errors.New("local addresses are not allowed")
	}
	if ip := net.ParseIP(host); ip != nil && (ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() || ip.IsLinkLocalMulticast()) {
		return nil, errors.New("private addresses are not allowed")
	}
	return u, nil
}

// identityMap maps every Records input field of the resource to itself, so
// a source already using Records column names needs no mapping.
func connIdentityMap(resource string) map[string]string {
	out := map[string]string{}
	for _, t := range mappingTargets() {
		switch {
		case keyTargets[t.ID] && !(resource == "employees" && t.ID == "period"):
			out[t.ID] = t.ID
		case resource == "employees" && t.Sheet == "Employees":
			out[t.ID] = t.ID
		case resource == "payroll" && t.Sheet == "Monthly":
			out[t.ID] = t.ID
		case resource == "attendance" && (t.Sheet == "Attendance" || contains([]string{"days_worked", "days_payable", "weekly_offs", "holidays", "ot_hours", "leave_el", "leave_cl", "leave_sl", "shift"}, t.ID)):
			out[t.ID] = t.ID
		}
	}
	return out
}

func connIdentityMaps(res ...string) map[string]map[string]string {
	out := map[string]map[string]string{}
	for _, r := range res {
		out[r] = connIdentityMap(r)
	}
	return out
}

// ---------- drop folder ----------

type dropFolderConnector struct{}

func (dropFolderConnector) ID() string   { return "drop_folder" }
func (dropFolderConnector) Kind() string { return "hrms" }
func (dropFolderConnector) Info() ConnectorInfo {
	return ConnectorInfo{ID: "drop_folder", Kind: "hrms", Name: "SFTP / CSV drop folder", Category: "generic", Status: "available", StatusLabel: "Available",
		Summary: "CSV exports from any payroll system, dropped into a folder that Records reads on schedule.",
		Notes: []string{"Files: employees*.csv, payroll*.csv, attendance*.csv (patterns configurable), UTF-8 with a header row.",
			"Optional control file <file>.count with the expected record count; it is reconciled against the rows read.",
			"Records opens no SFTP session itself: an SFTP server or sync agent writes to the drop folder on the Records host.",
			"Files are processed in order of modification time and name; the cursor remembers the last file read, so a file is read once."}}
}
func (dropFolderConnector) Resources() []string { return connResources }
func (dropFolderConnector) DefaultFieldMap() map[string]map[string]string {
	return connIdentityMaps(connResources...)
}
func (dropFolderConnector) Schema() []ConnField {
	return []ConnField{
		{Key: "folder", Label: "Drop folder", Kind: "path", Required: true, Help: "Folder name inside this organisation's drop area on the Records server."},
		{Key: "employees_pattern", Label: "Employee files", Kind: "text", Default: "employees*.csv"},
		{Key: "payroll_pattern", Label: "Payroll files", Kind: "text", Default: "payroll*.csv"},
		{Key: "attendance_pattern", Label: "Attendance files", Kind: "text", Default: "attendance*.csv"},
	}
}

func (rc *connRun) dropDir() (string, error) {
	f := rc.setting("folder")
	if !connSafeRelPath(f) {
		return "", errors.New("drop folder is not set")
	}
	root := filepath.Join(rc.dataDir, "connector-drop", connOrgTag(rc.orgID))
	dir := filepath.Join(root, filepath.Clean(f))
	if !strings.HasPrefix(dir, root+string(os.PathSeparator)) {
		return "", errors.New("drop folder outside the drop area")
	}
	return dir, nil
}

func (c dropFolderConnector) Test(_ context.Context, rc *connRun) ConnTestResult {
	dir, err := rc.dropDir()
	if err != nil {
		return ConnTestResult{Status: "failed", Message: err.Error()}
	}
	st, err := os.Stat(dir)
	if err != nil || !st.IsDir() {
		return ConnTestResult{Status: "failed", Message: "the drop folder does not exist yet on the server (" + filepath.Join("connector-drop", connOrgTag(rc.orgID), rc.setting("folder")) + ")"}
	}
	var checks []string
	for _, res := range connResources {
		files, _ := c.files(dir, rc.setting(res+"_pattern"))
		checks = append(checks, fmt.Sprintf("%s: %d file(s) waiting or read", res, len(files)))
	}
	return ConnTestResult{OK: true, Status: "ok", Message: "Drop folder found.", Checks: checks}
}

type dropFile struct {
	name string
	mod  time.Time
}

func (dropFile) key(f dropFile) string { return f.mod.UTC().Format(time.RFC3339Nano) + "|" + f.name }

func (dropFolderConnector) files(dir, pattern string) ([]dropFile, error) {
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []dropFile
	for _, e := range ents {
		if !e.Type().IsRegular() {
			continue // symlinks and folders are never followed
		}
		if ok, _ := filepath.Match(pattern, e.Name()); !ok {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		out = append(out, dropFile{name: e.Name(), mod: info.ModTime()})
	}
	sort.Slice(out, func(i, j int) bool { return dropFile{}.key(out[i]) < dropFile{}.key(out[j]) })
	return out, nil
}

func (c dropFolderConnector) Pull(ctx context.Context, rc *connRun, resource, cursor string) (ConnPull, error) {
	dir, err := rc.dropDir()
	if err != nil {
		return ConnPull{}, err
	}
	pattern := rc.setting(resource + "_pattern")
	if pattern == "" {
		pattern = resource + "*.csv"
	}
	files, err := c.files(dir, pattern)
	if errors.Is(err, os.ErrNotExist) {
		return ConnPull{}, errors.New("the drop folder does not exist yet on the server")
	} else if err != nil {
		return ConnPull{}, errors.New("the drop folder could not be read")
	}
	pull := ConnPull{Reported: 0, Cursor: cursor}
	reportedKnown := false
	for _, f := range files {
		if ctx.Err() != nil {
			return ConnPull{}, ctx.Err()
		}
		k := dropFile{}.key(f)
		if cursor != "" && k <= cursor {
			continue
		}
		b, err := readCapped(filepath.Join(dir, f.name))
		if err != nil {
			return ConnPull{}, fmt.Errorf("%s: %w", f.name, err)
		}
		recs, err := connCSVRecords(b)
		if err != nil {
			return ConnPull{}, fmt.Errorf("%s: %w", f.name, err)
		}
		if cb, err := readCapped(filepath.Join(dir, f.name+".count")); err == nil {
			n, err := strconv.Atoi(strings.TrimSpace(string(cb)))
			if err != nil {
				return ConnPull{}, fmt.Errorf("%s.count: not a number", f.name)
			}
			pull.Reported += n
			reportedKnown = true
		}
		pull.Records = append(pull.Records, recs...)
		pull.Pages++
		pull.Cursor = k
		pull.Notes = append(pull.Notes, fmt.Sprintf("%s: read %s (%d records)", resource, f.name, len(recs)))
		if len(pull.Records) > connMaxRecords {
			return ConnPull{}, errors.New("too many records in one sync")
		}
	}
	if !reportedKnown {
		pull.Reported = -1
	}
	return pull, nil
}

func readCapped(path string) ([]byte, error) {
	f, err := os.Open(path) // #nosec G304 -- path is inside the organisation's drop area (dropDir)
	if err != nil {
		var pe *os.PathError
		if errors.As(err, &pe) {
			return nil, pe.Err // never echo the server path
		}
		return nil, err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxUploadBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > maxUploadBytes {
		return nil, fmt.Errorf("file exceeds %d bytes", maxUploadBytes)
	}
	return b, nil
}

// connCSVRecords reads a CSV with a header row into records.
func connCSVRecords(b []byte) ([]ConnRecord, error) {
	b = bytes.TrimPrefix(b, []byte("\xef\xbb\xbf"))
	r := csv.NewReader(bytes.NewReader(b))
	r.FieldsPerRecord = -1
	rows, err := r.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("not a valid CSV: %w", err)
	}
	if len(rows) == 0 {
		return nil, nil
	}
	hdr := rows[0]
	var out []ConnRecord
	for _, row := range rows[1:] {
		rec := ConnRecord{}
		empty := true
		for i, h := range hdr {
			h = strings.TrimSpace(h)
			if h == "" || i >= len(row) {
				continue
			}
			v := strings.TrimSpace(row[i])
			if v != "" {
				empty = false
			}
			rec[h] = v
		}
		if !empty {
			out = append(out, rec)
		}
	}
	return out, nil
}

// ---------- REST JSON engine ----------

// restResource describes how one resource is read from a JSON API.
type restResource struct {
	Path           string            `json:"path"`
	Method         string            `json:"method,omitempty"`     // GET (default) | POST
	ItemsPath      string            `json:"items_path,omitempty"` // dotted path to the record array ("" = the body is the array)
	TotalPath      string            `json:"total_path,omitempty"` // dotted path to the source's total
	Paging         string            `json:"paging,omitempty"`     // none | page | offset | cursor | next_link
	PageParam      string            `json:"page_param,omitempty"`
	SizeParam      string            `json:"size_param,omitempty"`
	PageSize       int               `json:"page_size,omitempty"`
	FirstPage      int               `json:"first_page,omitempty"`
	CursorParam    string            `json:"cursor_param,omitempty"`
	NextCursorPath string            `json:"next_cursor_path,omitempty"`
	NextLinkPath   string            `json:"next_link_path,omitempty"`
	SinceParam     string            `json:"since_param,omitempty"`   // incremental: changed-since parameter
	UpdatedField   string            `json:"updated_field,omitempty"` // record field holding its change time
	Query          map[string]string `json:"query,omitempty"`
	DocsStatus     string            `json:"docs_status,omitempty"` // public_docs_unverified | needs_vendor_api_spec
}

// restAuth is how a REST source authenticates.
type restAuth struct {
	Kind      string // none | bearer | header | basic | oauth2_cc
	Header    string // for header
	TokenURL  string // oauth2_cc (may be overridden by the token_url setting)
	GrantType string
	Scope     string
	Extra     map[string]string // extra headers (non-secret)
}

func connJSONPath(v any, path string) (any, bool) {
	if path == "" {
		return v, true
	}
	cur := v
	for _, p := range strings.Split(path, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}
		cur, ok = m[p]
		if !ok {
			return nil, false
		}
	}
	return cur, true
}

// connFlatten turns one JSON object into a flat record (nested keys joined
// with "."; scalar arrays joined with ";"; arrays of objects are skipped).
func connFlatten(prefix string, v any, out ConnRecord) {
	switch x := v.(type) {
	case map[string]any:
		for k, vv := range x {
			key := k
			if prefix != "" {
				key = prefix + "." + k
			}
			connFlatten(key, vv, out)
		}
	case []any:
		var parts []string
		for _, e := range x {
			switch s := e.(type) {
			case string:
				parts = append(parts, s)
			case float64, bool, json.Number:
				parts = append(parts, fmt.Sprint(s))
			default:
				return
			}
		}
		out[prefix] = strings.Join(parts, ";")
	case nil:
		out[prefix] = ""
	case string:
		out[prefix] = x
	case json.Number:
		out[prefix] = x.String()
	case bool:
		out[prefix] = strconv.FormatBool(x)
	default:
		out[prefix] = fmt.Sprint(x)
	}
}

// restClient performs authenticated, guarded, retried calls.
type restClient struct {
	rc    *connRun
	base  *url.URL
	auth  restAuth
	token string
	tries int
}

func newRestClient(rc *connRun, baseURL string, auth restAuth) (*restClient, error) {
	u, err := connGuardURL(baseURL, rc.allowLAN)
	if err != nil {
		return nil, fmt.Errorf("base address: %w", err)
	}
	return &restClient{rc: rc, base: u, auth: auth}, nil
}

func (c *restClient) authorize(ctx context.Context, req *http.Request) error {
	for k, v := range c.auth.Extra {
		req.Header.Set(k, v)
	}
	switch c.auth.Kind {
	case "", "none":
	case "bearer":
		req.Header.Set("Authorization", "Bearer "+c.rc.secrets["token"])
	case "header":
		h := c.auth.Header
		if v := c.rc.setting("auth_header"); v != "" {
			h = v
		}
		if h == "" {
			h = "X-API-Key"
		}
		req.Header.Set(h, c.rc.secrets["token"])
	case "basic":
		req.SetBasicAuth(c.rc.setting("username"), c.rc.secrets["password"])
	case "oauth2_cc":
		if c.token == "" {
			t, err := c.fetchToken(ctx)
			if err != nil {
				return err
			}
			c.token = t
		}
		req.Header.Set("Authorization", "Bearer "+c.token)
	default:
		return fmt.Errorf("unknown auth kind %q", c.auth.Kind)
	}
	return nil
}

func (c *restClient) fetchToken(ctx context.Context) (string, error) {
	tu := c.auth.TokenURL
	if v := c.rc.setting("token_url"); v != "" {
		tu = v
	}
	if tu == "" {
		return "", errors.New("token address is not set")
	}
	tu = strings.ReplaceAll(tu, "{tenant}", url.PathEscape(c.rc.setting("tenant")))
	u, err := connGuardURL(tu, c.rc.allowLAN)
	if err != nil {
		return "", fmt.Errorf("token address: %w", err)
	}
	form := url.Values{"grant_type": {connOr(c.rc.setting("grant_type"), c.auth.GrantType, "client_credentials")},
		"client_id": {c.rc.setting("client_id")}, "client_secret": {c.rc.secrets["client_secret"]}}
	if sc := connOr(c.rc.setting("scope"), c.auth.Scope); sc != "" {
		form.Set("scope", sc)
	}
	if k := c.rc.secrets["api_key"]; k != "" {
		form.Set("api_key", k)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), strings.NewReader(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := c.rc.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("token request failed: %w", connScrub(err))
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("token request answered %d", res.StatusCode)
	}
	var t struct {
		AccessToken string `json:"access_token"`
	}
	if json.Unmarshal(b, &t) != nil || t.AccessToken == "" {
		return "", errors.New("token response has no access_token")
	}
	return t.AccessToken, nil
}

func connOr(vs ...string) string {
	for _, v := range vs {
		if v != "" {
			return v
		}
	}
	return ""
}

// connScrub keeps the error kind but never echoes the address (it may
// carry query parameters).
func connScrub(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		return ue.Err
	}
	return err
}

// get performs one call with retries and returns the decoded JSON body.
func (c *restClient) call(ctx context.Context, method, target string, body []byte) (any, error) {
	u, err := connGuardURL(target, c.rc.allowLAN)
	if err != nil {
		return nil, err
	}
	if u.Host != c.base.Host {
		return nil, errors.New("a next-page link points to another host")
	}
	var lastErr error
	for attempt := 0; attempt < connMaxRetries; attempt++ {
		if attempt > 0 {
			c.tries++
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(connBackoff << (attempt - 1)):
			}
		}
		var rd io.Reader
		if body != nil {
			rd = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, u.String(), rd)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if err := c.authorize(ctx, req); err != nil {
			return nil, err
		}
		res, err := c.rc.client.Do(req)
		if err != nil {
			lastErr = connScrub(err)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			continue
		}
		b, rerr := io.ReadAll(io.LimitReader(res.Body, connMaxBody+1))
		res.Body.Close()
		switch {
		case rerr != nil:
			lastErr = rerr
			continue
		case len(b) > connMaxBody:
			return nil, errors.New("response too large")
		case res.StatusCode == http.StatusTooManyRequests || res.StatusCode >= 500:
			lastErr = fmt.Errorf("the source answered %d", res.StatusCode)
			continue
		case res.StatusCode == http.StatusUnauthorized || res.StatusCode == http.StatusForbidden:
			return nil, fmt.Errorf("the source refused the credentials (%d)", res.StatusCode)
		case res.StatusCode != http.StatusOK:
			return nil, fmt.Errorf("the source answered %d", res.StatusCode)
		}
		dec := json.NewDecoder(bytes.NewReader(b))
		dec.UseNumber()
		var v any
		if err := dec.Decode(&v); err != nil {
			return nil, errors.New("the source did not return JSON")
		}
		return v, nil
	}
	return nil, fmt.Errorf("%w after %d attempts", lastErr, connMaxRetries)
}

// pull reads every page of a resource changed since cursor. The next cursor
// is the latest UpdatedField seen (or the previous cursor when none).
func (c *restClient) pull(ctx context.Context, res restResource, cursor string) (ConnPull, error) {
	if res.Path == "" {
		return ConnPull{}, errors.New("no endpoint is configured for this resource")
	}
	pull := ConnPull{Reported: -1, Cursor: cursor}
	method := connOr(strings.ToUpper(res.Method), http.MethodGet)
	size := res.PageSize
	if size <= 0 {
		size = 100
	}
	page := res.FirstPage
	if res.Paging == "page" && page == 0 {
		page = 1
	}
	offset := 0
	next := ""
	maxUpd := cursor
	for pull.Pages < connMaxPages {
		target := next
		if target == "" {
			u := *c.base
			u.Path = strings.TrimRight(c.base.Path, "/") + "/" + strings.TrimLeft(strings.ReplaceAll(res.Path, "{tenant}", url.PathEscape(c.rc.setting("tenant"))), "/")
			q := u.Query()
			for k, v := range res.Query {
				q.Set(k, v)
			}
			if res.SinceParam != "" && cursor != "" {
				q.Set(res.SinceParam, cursor)
			}
			switch res.Paging {
			case "page":
				q.Set(connOr(res.PageParam, "page"), strconv.Itoa(page))
				q.Set(connOr(res.SizeParam, "page_size"), strconv.Itoa(size))
			case "offset":
				q.Set(connOr(res.PageParam, "offset"), strconv.Itoa(offset))
				q.Set(connOr(res.SizeParam, "limit"), strconv.Itoa(size))
			case "cursor", "next_link":
				q.Set(connOr(res.SizeParam, "limit"), strconv.Itoa(size))
			}
			u.RawQuery = q.Encode()
			target = u.String()
		}
		var body []byte
		if method == http.MethodPost {
			body = []byte("{}")
		}
		v, err := c.call(ctx, method, target, body)
		if err != nil {
			return ConnPull{}, err
		}
		pull.Pages++
		itemsV, ok := connJSONPath(v, res.ItemsPath)
		items, isArr := itemsV.([]any)
		if !ok || !isArr {
			return ConnPull{}, fmt.Errorf("the response has no record list at %q", connOr(res.ItemsPath, "(body)"))
		}
		if res.TotalPath != "" {
			if t, ok := connJSONPath(v, res.TotalPath); ok {
				if n, err := strconv.Atoi(fmt.Sprint(t)); err == nil {
					pull.Reported = n
				}
			}
		}
		for _, it := range items {
			rec := ConnRecord{}
			connFlatten("", it, rec)
			if res.UpdatedField != "" && rec[res.UpdatedField] > maxUpd {
				maxUpd = rec[res.UpdatedField]
			}
			pull.Records = append(pull.Records, rec)
		}
		if len(pull.Records) > connMaxRecords {
			return ConnPull{}, errors.New("too many records in one sync")
		}
		next = ""
		switch res.Paging {
		case "page":
			if len(items) < size {
				pull.Cursor, pull.Retries = maxUpd, c.tries
				return pull, nil
			}
			page++
		case "offset":
			if len(items) < size {
				pull.Cursor, pull.Retries = maxUpd, c.tries
				return pull, nil
			}
			offset += len(items)
		case "cursor":
			nc, _ := connJSONPath(v, res.NextCursorPath)
			s, _ := nc.(string)
			if s == "" {
				pull.Cursor, pull.Retries = maxUpd, c.tries
				return pull, nil
			}
			u, _ := url.Parse(target)
			q := u.Query()
			q.Set(connOr(res.CursorParam, "cursor"), s)
			u.RawQuery = q.Encode()
			next = u.String()
		case "next_link":
			nl, _ := connJSONPath(v, res.NextLinkPath)
			s, _ := nl.(string)
			if s == "" {
				pull.Cursor, pull.Retries = maxUpd, c.tries
				return pull, nil
			}
			ref, err := url.Parse(s)
			if err != nil {
				return ConnPull{}, errors.New("invalid next-page link")
			}
			next = c.base.ResolveReference(ref).String()
		default:
			pull.Cursor, pull.Retries = maxUpd, c.tries
			return pull, nil
		}
	}
	return ConnPull{}, errors.New("page limit reached")
}

// ---------- generic REST JSON adapter ----------

type restJSONConnector struct{}

func (restJSONConnector) ID() string   { return "rest_json" }
func (restJSONConnector) Kind() string { return "hrms" }
func (restJSONConnector) Info() ConnectorInfo {
	return ConnectorInfo{ID: "rest_json", Kind: "hrms", Name: "REST JSON API", Category: "generic", Status: "available", StatusLabel: "Available",
		Summary: "Any HRMS or payroll API that returns JSON: endpoints, pagination, changed-since parameter and field mapping are configured.",
		Notes: []string{"Endpoints are described per resource in the resources setting (path, items_path, paging, since_param, updated_field).",
			"Incremental: the latest updated_field seen becomes the cursor sent as since_param on the next sync."}}
}
func (restJSONConnector) Resources() []string { return connResources }
func (restJSONConnector) DefaultFieldMap() map[string]map[string]string {
	return connIdentityMaps(connResources...)
}
func (restJSONConnector) Schema() []ConnField {
	return []ConnField{
		{Key: "base_url", Label: "API base address", Kind: "url", Required: true},
		{Key: "auth_kind", Label: "Authentication", Kind: "select", Options: []string{"bearer", "header", "basic", "oauth2_cc", "none"}, Default: "bearer"},
		{Key: "auth_header", Label: "API key header", Kind: "text", Help: "For header authentication, e.g. X-API-Key."},
		{Key: "username", Label: "User name", Kind: "text", Help: "For basic authentication."},
		{Key: "client_id", Label: "Client id", Kind: "text", Help: "For OAuth2 client credentials."},
		{Key: "token_url", Label: "Token address", Kind: "url", Help: "For OAuth2 client credentials."},
		{Key: "scope", Label: "OAuth2 scope", Kind: "text"},
		{Key: "resources", Label: "Endpoints (JSON)", Kind: "json", Required: true,
			Help: `{"employees":{"path":"/employees","items_path":"data","paging":"page","since_param":"updated_since","updated_field":"updated_at"},"payroll":{…}}`},
		{Key: "token", Label: "Bearer token or API key", Kind: "secret_ref"},
		{Key: "password", Label: "Password", Kind: "secret_ref"},
		{Key: "client_secret", Label: "Client secret", Kind: "secret_ref"},
	}
}

func restResourcesFrom(rc *connRun) (map[string]restResource, error) {
	var m map[string]restResource
	raw := rc.setting("resources")
	if raw == "" {
		return nil, errors.New("no endpoints are configured")
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&m); err != nil {
		return nil, fmt.Errorf("endpoints setting: %w", err)
	}
	return m, nil
}

func (c restJSONConnector) client(rc *connRun) (*restClient, error) {
	return newRestClient(rc, rc.setting("base_url"), restAuth{Kind: rc.setting("auth_kind")})
}

func (c restJSONConnector) Test(ctx context.Context, rc *connRun) ConnTestResult {
	return restTest(ctx, rc, func() (*restClient, map[string]restResource, error) {
		cl, err := c.client(rc)
		if err != nil {
			return nil, nil, err
		}
		res, err := restResourcesFrom(rc)
		return cl, res, err
	})
}

// restTest reads the first page of every configured resource.
func restTest(ctx context.Context, rc *connRun, open func() (*restClient, map[string]restResource, error)) ConnTestResult {
	cl, res, err := open()
	if err != nil {
		return ConnTestResult{Status: "failed", Message: err.Error()}
	}
	var checks []string
	ok := true
	for _, name := range sortedKeys(res) {
		r := res[name]
		if r.DocsStatus == "needs_vendor_api_spec" {
			checks = append(checks, name+": needs the vendor's API specification (endpoint not confirmed)")
			continue
		}
		r.Paging = "none" // first page only
		p, err := cl.pull(ctx, r, "")
		if err != nil {
			ok = false
			checks = append(checks, name+": "+err.Error())
			continue
		}
		checks = append(checks, fmt.Sprintf("%s: reachable, %d record(s) on the first page", name, len(p.Records)))
	}
	if !ok {
		return ConnTestResult{Status: "failed", Message: "Some endpoints could not be read.", Checks: checks}
	}
	return ConnTestResult{OK: true, Status: "ok", Message: "Connection works.", Checks: checks}
}

func (c restJSONConnector) Pull(ctx context.Context, rc *connRun, resource, cursor string) (ConnPull, error) {
	cl, err := c.client(rc)
	if err != nil {
		return ConnPull{}, err
	}
	res, err := restResourcesFrom(rc)
	if err != nil {
		return ConnPull{}, err
	}
	r, ok := res[resource]
	if !ok {
		return ConnPull{}, errors.New("no endpoint is configured for " + resource)
	}
	return cl.pull(ctx, r, cursor)
}

// ---------- e-mail attachment intake (design stub) ----------

type emailIntakeConnector struct{}

func (emailIntakeConnector) ID() string   { return "email_intake" }
func (emailIntakeConnector) Kind() string { return "hrms" }
func (emailIntakeConnector) Info() ConnectorInfo {
	return ConnectorInfo{ID: "email_intake", Kind: "hrms", Name: "Scheduled e-mail attachment intake", Category: "generic", Status: "design_stub", StatusLabel: "Design only",
		Summary: "Payroll reports e-mailed on a schedule, read from a dedicated mailbox. Not built: Records reads no mailbox.",
		Notes: []string{"Design: a per-organisation intake address; only allow-listed senders; attachments (CSV/XLSX) taken through the drop-folder path; the message body is never read.",
			"Needs the owner's approval of a mail provider and of mailbox access (the same decision as outgoing e-mail, GAPS PG-25).",
			"Until then, use the drop folder or upload the file."}}
}
func (emailIntakeConnector) Schema() []ConnField {
	return []ConnField{
		{Key: "intake_address", Label: "Intake address", Kind: "text", Help: "Assigned by Records when the feature is approved."},
		{Key: "allowed_senders", Label: "Allowed senders", Kind: "text"},
		{Key: "subject_pattern", Label: "Subject pattern", Kind: "text"},
	}
}
func (emailIntakeConnector) Test(context.Context, *connRun) ConnTestResult {
	return ConnTestResult{Status: "design_stub", Message: "E-mail intake is a design stub: no mailbox is read."}
}

func init() {
	registerConnector(dropFolderConnector{})
	registerConnector(restJSONConnector{})
	registerConnector(emailIntakeConnector{})
}
