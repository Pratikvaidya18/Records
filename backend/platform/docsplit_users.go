package platform

// Phase 2 step 2 (e) users: records.app_user (with records.membership) is the
// source of truth for every user it can hold. The document body keeps only
// the users the tables cannot hold (no org in the document, no email or
// password hash, or an email that differs from another user's only by
// case), so nothing is lost. Each projected row carries the whole user in
// app_user.detail (doc_id, name, role, raw location ids, MFA state, ...)
// stamped with the document revision that wrote it (doc_rev).
//
// Loading merges: the users still in the body win; every other user comes
// from records.doc_users() (rows stamped with doc_rev whose membership is in
// their home tenant and whose home tenant is still in the document). When
// two rows name the same document user (an email that moved onto an older
// row), the higher doc_rev wins. Users are written under the document row
// lock in the same transaction as the body, so a load in one snapshot sees
// a consistent pair; a stale writer cannot overwrite a newer row (the
// upsert only replaces a row with an equal or higher doc_rev).

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/jackc/pgx/v5"
)

// userRowFormat names the app_user.detail layout with doc_rev; it is part of
// each user's projection fingerprint (projection_sig.go).
const userRowFormat = "app_user.detail+doc_rev/v1"

type docRevKey struct{}

func withDocRev(ctx context.Context, rev int64) context.Context {
	return context.WithValue(ctx, docRevKey{}, rev)
}

func docRevOf(ctx context.Context) int64 {
	v, _ := ctx.Value(docRevKey{}).(int64)
	return v
}

// usersInTables returns the keys of the users the tables hold.
func usersInTables(st *fileState) map[string]bool {
	out := map[string]bool{}
	if st == nil {
		return out
	}
	emails := map[string]int{}
	for _, u := range st.Users {
		emails[strings.ToLower(u.Email)]++
	}
	for k, u := range st.Users {
		o, ok := st.Orgs[u.OrgID]
		if k != u.ID || u.ID == "" || u.Email == "" || u.PasswordHash == "" || !ok || o.ID != u.OrgID || emails[strings.ToLower(u.Email)] > 1 {
			continue
		}
		out[k] = true
	}
	return out
}

// docBody turns the full JSON of st into the body stored in
// records.platform_document: the users the tables hold are left out. The
// users map is the second field of fileState, so it is spliced out of the
// encoded bytes instead of encoding the whole document twice.
func docBody(full []byte, st *fileState) []byte {
	if st == nil {
		return full
	}
	in := usersInTables(st)
	if len(in) == 0 {
		return full
	}
	kept := make(map[string]User, len(st.Users)-len(in))
	for k, u := range st.Users {
		if !in[k] {
			kept[k] = u
		}
	}
	allJ, err1 := json.Marshal(st.Users)
	keptJ, err2 := json.Marshal(kept)
	pre := []byte("\"users\":")
	if i := bytes.Index(full, pre); err1 == nil && err2 == nil && i > 0 && i < 64 && bytes.HasPrefix(full[i+len(pre):], allJ) {
		j := i + len(pre)
		out := make([]byte, 0, len(full)-len(allJ)+len(keptJ))
		out = append(out, full[:j]...)
		out = append(out, keptJ...)
		return append(out, full[j+len(allJ):]...)
	}
	cp := *st
	cp.Users = kept
	b, err := json.Marshal(&cp)
	if err != nil {
		return full // keep every user in the body rather than lose one
	}
	return b
}

// mergeUsers adds the users held by the tables to st (loaded from the body
// in the same transaction snapshot).
func mergeUsers(ctx context.Context, tx pgx.Tx, st *fileState) error {
	rows, err := tx.Query(ctx, "SELECT id, email, password_hash, home_tenant_id, detail FROM records.doc_users()")
	if err != nil {
		return err
	}
	defer rows.Close()
	type cand struct {
		u   User
		rev int64
		own bool // row id equals the document id
	}
	best := map[string]cand{}
	for rows.Next() {
		var id, email, hash, home string
		var detail []byte
		if err := rows.Scan(&id, &email, &hash, &home, &detail); err != nil {
			return err
		}
		var d userDetail
		if err := json.Unmarshal(detail, &d); err != nil {
			return err
		}
		docID := d.DocID
		if docID == "" {
			docID = id
		}
		u := User{ID: docID, OrgID: home, Name: d.Name, Email: email, PasswordHash: hash, CreatedAt: d.CreatedAt, Role: d.Role,
			LocationIDs: d.LocationIDs, LastLoginAt: d.LastLoginAt, Consents: d.Consents, PasswordChangedAt: d.PasswordChangedAt,
			PwGen: d.PwGen, ResetHash: d.ResetHash, MFASecret: d.MFASecret, MFAPending: d.MFAPending, MFAEnabled: d.MFAEnabled, ResetExpires: d.ResetExpires}
		c := cand{u: u, rev: d.DocRev, own: id == docID}
		if old, ok := best[docID]; ok && (old.rev > c.rev || old.rev == c.rev && old.own) {
			continue
		}
		best[docID] = c
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if st.Users == nil {
		st.Users = map[string]User{}
	}
	for id, c := range best {
		if _, inBody := st.Users[id]; inBody {
			continue // the body still holds this user: it is the current copy
		}
		if o, ok := st.Orgs[c.u.OrgID]; !ok || o.ID != c.u.OrgID {
			continue // the org left the document
		}
		st.Users[id] = c.u
	}
	return nil
}

// loadState reads the body and the users in one snapshot.
func (d *pgDocs) loadState(ctx context.Context) (st fileState, body []byte, rev int64, ok bool, err error) {
	tx, err := d.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return st, nil, 0, false, err
	}
	defer tx.Rollback(ctx)
	err = tx.QueryRow(ctx, "SELECT body, revision FROM records.platform_document WHERE id = 'state'").Scan(&body, &rev)
	if errors.Is(err, pgx.ErrNoRows) {
		return st, nil, 0, false, nil
	}
	if err != nil {
		return st, nil, 0, false, err
	}
	if err := json.Unmarshal(body, &st); err != nil {
		return st, nil, 0, false, err
	}
	if err := mergeUsers(ctx, tx, &st); err != nil {
		return st, nil, 0, false, err
	}
	return st, body, rev, true, tx.Commit(ctx)
}
