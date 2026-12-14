package platform

// Phase 2 step 2 (e) admin audit in Postgres: records.admin_audit_event holds each
// chain line byte for byte, records.admin_audit_head the count and last hash per
// org and month. An append locks the head row (SELECT .. FOR UPDATE), so two
// replicas extend one chain and verify recomputes it exactly as for files.
// A legacy DataDir/audit/<org>/<month>.jsonl file is imported once, line by
// line, with its head file, so a chain that was intact stays verifiable and
// one that was already broken stays detectably broken.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
)

func (l *auditLog) pgTx(orgID string, fn func(pgx.Tx) error) error {
	return tenantDocTx(context.Background(), l.pg, orgID, fn)
}

// pgImport copies the legacy file of (org, month) once, when no head row
// exists yet. Caller's transaction has the tenant set.
func (l *auditLog) pgImport(ctx context.Context, tx pgx.Tx, orgID, month string) error {
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM records.admin_audit_head WHERE tenant_id = $1 AND month = $2`, orgID, month).Scan(&n); err != nil || n > 0 {
		return err
	}
	logPath, headPath, err := l.paths(orgID, month)
	if err != nil {
		return err
	}
	b, err := os.ReadFile(logPath)
	if err != nil {
		return nil // no legacy file
	}
	h := auditHead{Last: auditGenesis(orgID, month)}
	lines := bytes.Split(b, []byte("\n"))
	if len(lines) > 0 && len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	for i, line := range lines {
		if _, err := tx.Exec(ctx, `INSERT INTO records.admin_audit_event (tenant_id, month, seq, line) VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`, orgID, month, int64(i+1), string(line)); err != nil {
			return err
		}
		h.Seq, h.Last = int64(i+1), auditLineHash(line)
	}
	if hb, err := os.ReadFile(headPath); err == nil {
		var fh auditHead
		if json.Unmarshal(hb, &fh) == nil {
			h = fh // the file's own head: a truncation before the import is still detected
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO records.admin_audit_head (tenant_id, month, seq, last) VALUES ($1, $2, $3, $4) ON CONFLICT DO NOTHING`, orgID, month, h.Seq, h.Last)
	return err
}

func (l *auditLog) pgAppend(e AuditEntry) (AuditEntry, error) {
	month := e.Time.UTC().Format("2006-01")
	if _, _, err := l.paths(e.OrgID, month); err != nil {
		return e, err
	}
	ctx := context.Background()
	err := l.pgTx(e.OrgID, func(tx pgx.Tx) error {
		if err := l.pgImport(ctx, tx, e.OrgID, month); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO records.admin_audit_head (tenant_id, month, seq, last) VALUES ($1, $2, 0, $3) ON CONFLICT DO NOTHING`, e.OrgID, month, auditGenesis(e.OrgID, month)); err != nil {
			return err
		}
		var h auditHead
		if err := tx.QueryRow(ctx, `SELECT seq, last FROM records.admin_audit_head WHERE tenant_id = $1 AND month = $2 FOR UPDATE`, e.OrgID, month).Scan(&h.Seq, &h.Last); err != nil {
			return err
		}
		e.Seq, e.Prev = h.Seq+1, h.Last
		line, err := json.Marshal(e)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `INSERT INTO records.admin_audit_event (tenant_id, month, seq, line) VALUES ($1, $2, $3, $4)`, e.OrgID, month, e.Seq, string(line)); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE records.admin_audit_head SET seq = $3, last = $4 WHERE tenant_id = $1 AND month = $2`, e.OrgID, month, e.Seq, auditLineHash(line))
		return err
	})
	if err != nil {
		return e, fmt.Errorf("audit: append to %s %s: %w", e.OrgID, month, err)
	}
	return e, nil
}

// legacyMonths lists the months with a legacy file for orgID.
func (l *auditLog) legacyMonths(orgID string) []string {
	ents, _ := os.ReadDir(filepath.Join(l.dir, orgID))
	var out []string
	for _, e := range ents {
		if m := strings.TrimSuffix(e.Name(), ".jsonl"); m != e.Name() && auditMonthRe.MatchString(m) {
			out = append(out, m)
		}
	}
	return out
}

func (l *auditLog) pgMonths(orgID string) []string {
	if !validOrgID(orgID) {
		return nil
	}
	ctx := context.Background()
	var out []string
	_ = l.pgTx(orgID, func(tx pgx.Tx) error {
		for _, m := range l.legacyMonths(orgID) {
			if err := l.pgImport(ctx, tx, orgID, m); err != nil {
				return err
			}
		}
		rows, err := tx.Query(ctx, `SELECT month FROM records.admin_audit_head WHERE tenant_id = $1 ORDER BY month DESC`, orgID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var m string
			if err := rows.Scan(&m); err != nil {
				return err
			}
			out = append(out, m)
		}
		return rows.Err()
	})
	return out
}

func (l *auditLog) pgOrgs() []string {
	seen := map[string]bool{}
	if rows, err := l.pg.Query(context.Background(), `SELECT records.admin_audit_orgs()`); err == nil {
		for rows.Next() {
			var id string
			if rows.Scan(&id) == nil && validOrgID(id) {
				seen[id] = true
			}
		}
		rows.Close()
	}
	ents, _ := os.ReadDir(l.dir)
	for _, e := range ents {
		if e.IsDir() && validOrgID(e.Name()) {
			seen[e.Name()] = true
		}
	}
	out := make([]string, 0, len(seen))
	for id := range seen {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// pgLines returns the chain lines in order and the head (ok false when the
// chain does not exist).
func (l *auditLog) pgLines(orgID, month string) ([]string, auditHead, bool, error) {
	if _, _, err := l.paths(orgID, month); err != nil {
		return nil, auditHead{}, false, err
	}
	ctx := context.Background()
	var lines []string
	var h auditHead
	ok := false
	err := l.pgTx(orgID, func(tx pgx.Tx) error {
		if err := l.pgImport(ctx, tx, orgID, month); err != nil {
			return err
		}
		err := tx.QueryRow(ctx, `SELECT seq, last FROM records.admin_audit_head WHERE tenant_id = $1 AND month = $2`, orgID, month).Scan(&h.Seq, &h.Last)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		ok = true
		rows, err := tx.Query(ctx, `SELECT line FROM records.admin_audit_event WHERE tenant_id = $1 AND month = $2 ORDER BY seq`, orgID, month)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				return err
			}
			lines = append(lines, s)
		}
		return rows.Err()
	})
	return lines, h, ok, err
}

func (l *auditLog) pgRead(orgID, month string) ([]AuditEntry, error) {
	lines, _, _, err := l.pgLines(orgID, month)
	if err != nil {
		return nil, err
	}
	var out []AuditEntry
	for _, s := range lines {
		var e AuditEntry
		if json.Unmarshal([]byte(s), &e) == nil {
			out = append(out, e)
		}
	}
	return out, nil
}

func (l *auditLog) pgRawFile(orgID, month string) ([]byte, error) {
	lines, _, _, err := l.pgLines(orgID, month)
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	for _, s := range lines {
		b.WriteString(s)
		b.WriteByte('\n')
	}
	return b.Bytes(), nil
}

func (l *auditLog) pgVerify(orgID, month string) AuditVerification {
	v := AuditVerification{OrgID: orgID, Month: month}
	lines, h, ok, err := l.pgLines(orgID, month)
	if err != nil {
		v.Problem = err.Error()
		return v
	}
	if !ok {
		v.Problem = "log file missing"
		return v
	}
	prev := auditGenesis(orgID, month)
	for _, s := range lines {
		v.Lines++
		var e AuditEntry
		if json.Unmarshal([]byte(s), &e) != nil {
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
		prev = auditLineHash([]byte(s))
	}
	if h.Seq != v.Lines || h.Last != prev {
		v.BadSeq, v.Problem = v.Lines, fmt.Sprintf("head records %d lines; the log ends at %d or its last line changed (truncated or edited)", h.Seq, v.Lines)
		return v
	}
	v.OK = true
	return v
}
