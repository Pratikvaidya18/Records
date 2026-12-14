package platform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"time"

	"github.com/jackc/pgx/v5"

	"interim-registers/workforce"
)

// writeScreenRows stores the rows the screens read back. Caller holds the
// transaction that also stores the process document, and has already inserted
// tenants, locations and datasets. A failure aborts that transaction.
func writeScreenRows(ctx context.Context, tx pgx.Tx, st *fileState) error {
	if st == nil {
		return nil
	}
	skip := rowsSkip(ctx) // tenants whose employee and month rows are unchanged (rows_sig.go)
	for _, o := range st.Orgs {
		if o.ID == "" || projSkipOf(ctx).Core[o.ID] {
			continue // this tenant's rows are current (projection_sig.go)
		}
		if err := setTenant(ctx, tx, o.ID); err != nil {
			return err
		}
		body, err := json.Marshal(o)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE records.tenant SET detail = $2::jsonb WHERE id = $1`, o.ID, body); err != nil {
			return fmt.Errorf("tenant %s: %w", o.ID, err)
		}
		heavy := !skip[o.ID]
		if heavy {
			if _, err := tx.Exec(ctx, `DELETE FROM records.month_fact WHERE tenant_id = $1`, o.ID); err != nil {
				return fmt.Errorf("months %s: %w", o.ID, err)
			}
			if _, err := tx.Exec(ctx, `DELETE FROM records.employee WHERE tenant_id = $1`, o.ID); err != nil {
				return fmt.Errorf("employees %s: %w", o.ID, err)
			}
		}
		locIDs := make([]string, 0)
		knownLoc := map[string]bool{}
		var orgLocs []workforce.Location
		for _, l := range st.Locations {
			if l.OrgID != o.ID || l.ID == "" {
				continue
			}
			orgLocs = append(orgLocs, l)
			locIDs = append(locIDs, l.ID)
			knownLoc[l.ID] = true
			lb, err := json.Marshal(l)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE records.location SET pin = $3, address = $4, detail = $5::jsonb WHERE tenant_id = $1 AND id = $2`,
				o.ID, l.ID, emptyNil(l.PIN), emptyNil(l.Address), lb); err != nil {
				return fmt.Errorf("location %s: %w", l.ID, err)
			}
			kept := make([]string, 0)
			for _, kind := range l.EstablishmentTypes {
				if !establishmentKind(kind) {
					continue
				}
				kept = append(kept, kind)
				if _, err := tx.Exec(ctx, `INSERT INTO records.location_establishment (tenant_id, location_id, establishment_type) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`,
					o.ID, l.ID, kind); err != nil {
					return fmt.Errorf("establishment %s: %w", l.ID, err)
				}
			}
			if _, err := tx.Exec(ctx, `DELETE FROM records.location_establishment WHERE tenant_id = $1 AND location_id = $2 AND NOT (establishment_type = ANY($3::text[]))`,
				o.ID, l.ID, kept); err != nil {
				return fmt.Errorf("establishment remove %s: %w", l.ID, err)
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM records.location_establishment WHERE tenant_id = $1 AND NOT (location_id = ANY($2::text[]))`, o.ID, locIDs); err != nil {
			return fmt.Errorf("establishment remove %s: %w", o.ID, err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM records.location WHERE tenant_id = $1 AND NOT (id = ANY($2::text[]))`, o.ID, locIDs); err != nil {
			return fmt.Errorf("location remove %s: %w", o.ID, err)
		}
		userIDs := make([]string, 0)
		if _, err := tx.Exec(ctx, `SELECT set_config('records.actor', '', true)`); err != nil {
			return err
		}
		for _, u := range st.Users {
			if u.OrgID != o.ID || u.ID == "" || u.Email == "" || u.PasswordHash == "" {
				continue
			}
			userIDs = append(userIDs, u.ID)
			if _, err := tx.Exec(ctx, `SELECT set_config('records.actor', $1, true)`, u.ID); err != nil {
				return err
			}
			ud := userDetailOf(u)
			ud.DocRev = docRevOf(ctx)
			ub, err := json.Marshal(ud)
			if err != nil {
				return err
			}
			// The sign-in email may already belong to an older id. Login reads
			// that row, so the password is written there instead of inserting
			// a second id and stopping the server.
			id := u.ID
			var existingID string
			if err := tx.QueryRow(ctx, `SELECT id FROM records.lookup_user($1)`, u.Email).Scan(&existingID); err == nil && existingID != "" {
				id = existingID
			} else if err != nil && !errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("user %s: %w", u.ID, err)
			}
			if _, err := tx.Exec(ctx, `SELECT set_config('records.actor', $1, true)`, id); err != nil {
				return err
			}
			userIDs = append(userIDs, id)
			if _, err := tx.Exec(ctx, `INSERT INTO records.app_user (id, email, name, password_hash, home_tenant_id, detail)
				VALUES ($1, $2, $3, $4, $5, $6::jsonb)
				ON CONFLICT (id) DO UPDATE SET email = EXCLUDED.email, name = EXCLUDED.name, password_hash = EXCLUDED.password_hash, home_tenant_id = EXCLUDED.home_tenant_id, detail = CASE WHEN records.app_user.detail ? 'last_login_at' THEN EXCLUDED.detail || jsonb_build_object('last_login_at', records.app_user.detail -> 'last_login_at') ELSE EXCLUDED.detail END
				WHERE COALESCE((records.app_user.detail ->> 'doc_rev')::bigint, 0) <= COALESCE((EXCLUDED.detail ->> 'doc_rev')::bigint, 0)`,
				id, u.Email, blank(u.Name, u.Email), u.PasswordHash, o.ID, ub); err != nil {
				return fmt.Errorf("user %s: %w", id, err)
			}
			places := make([]string, 0)
			for _, lid := range u.LocationIDs {
				if knownLoc[lid] {
					places = append(places, lid)
				}
			}
			if _, err := tx.Exec(ctx, `INSERT INTO records.membership (tenant_id, user_id, role, location_ids) VALUES ($1, $2, $3, $4)
				ON CONFLICT (tenant_id, user_id) DO UPDATE SET role = EXCLUDED.role, location_ids = EXCLUDED.location_ids`,
				o.ID, id, u.Role, places); err != nil {
				return fmt.Errorf("membership %s: %w", id, err)
			}
			for _, c := range u.Consents {
				law := c.Law
				if law != "dpdp" && law != "gdpr" || c.Purpose == "" || c.GrantedAt.IsZero() {
					continue
				}
				cid := c.ID
				if cid == "" {
					sum := sha256.Sum256([]byte(u.ID + "|" + c.Purpose + "|" + law + "|" + c.GrantedAt.UTC().Format(time.RFC3339Nano)))
					cid = hex.EncodeToString(sum[:16])
				}
				// id is the user row the email resolved to (above), which may
				// be older than u.ID: the consent belongs to that row.
				if _, err := tx.Exec(ctx, `INSERT INTO records.consent (tenant_id, id, user_id, purpose, law, granted_at, withdrawn_at) VALUES ($1, $2, $3, $4, $5, $6, $7) ON CONFLICT DO NOTHING`,
					o.ID, cid, id, c.Purpose, law, c.GrantedAt, c.WithdrawnAt); err != nil {
					return fmt.Errorf("consent %s: %w", u.ID, err)
				}
			}
		}
		if _, err := tx.Exec(ctx, `SELECT set_config('records.actor', '', true)`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM records.membership WHERE tenant_id = $1 AND NOT (user_id = ANY($2::text[]))`, o.ID, userIDs); err != nil {
			return fmt.Errorf("membership remove %s: %w", o.ID, err)
		}
		// Sessions are not projected: records.user_session is authoritative
		// (Phase 2 step 2 (e)1, docsplit_sessions.go).
		if sub, ok := st.Subscriptions[o.ID]; ok {
			plan := sub.TrialTier
			if plan == "" {
				plan = sub.Status
			}
			if plan == "" {
				plan = "trial"
			}
			db, err := json.Marshal(sub)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `INSERT INTO records.subscription (tenant_id, plan, bundle_limit, bundles_used, detail) VALUES ($1, $2, $3, $4, $5::jsonb)
				ON CONFLICT (tenant_id) DO UPDATE SET plan = EXCLUDED.plan, bundle_limit = EXCLUDED.bundle_limit, bundles_used = EXCLUDED.bundles_used, detail = EXCLUDED.detail`,
				o.ID, plan, sub.BundleLimit, sub.BundlesUsed, db); err != nil {
				return fmt.Errorf("subscription %s: %w", o.ID, err)
			}
		}
		for _, ds := range st.Datasets {
			if ds.OrgID != o.ID || ds.ID == "" {
				continue
			}
			parent := any(nil)
			if ds.ParentID != "" {
				for _, other := range st.Datasets {
					if other.OrgID == o.ID && other.ID == ds.ParentID {
						parent = ds.ParentID
						break
					}
				}
			}
			db, err := json.Marshal(datasetDetail{Name: ds.Name, Periods: ds.Periods, Provenance: ds.Provenance, CreatedAt: ds.CreatedAt, IntakeNotes: ds.IntakeNotes, SuppliedColumns: ds.SuppliedColumns})
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `UPDATE records.dataset SET detail = $3::jsonb, parent_id = $4 WHERE tenant_id = $1 AND id = $2`,
				o.ID, ds.ID, db, parent); err != nil {
				return fmt.Errorf("dataset %s: %w", ds.ID, err)
			}
			if !heavy {
				continue // rows already match this tenant's datasets
			}
			// Employees first, then months (foreign key), in one round trip.
			batch := &pgx.Batch{}
			// An employee row is one person of one dataset: its id carries the
			// dataset and the client, so employee "001" of one client never
			// overwrites "001" of another client (or of another dataset).
			idx := workforce.NewEmployeeIndex(ds.Employees, orgLocs)
			rowID := map[*workforce.Employee]string{}
			firstID := map[string]string{}
			used := map[string]bool{}
			for i := range ds.Employees {
				emp := ds.Employees[i]
				if emp.Code == "" {
					continue
				}
				client, _ := idx.ClientOf(emp.LocationID)
				id := employeeRowID(ds.ID, client, emp.Code)
				for n := 2; used[id]; n++ {
					id = fmt.Sprintf("%s#%d", employeeRowID(ds.ID, client, emp.Code), n)
				}
				used[id] = true
				rowID[&ds.Employees[i]] = id
				if _, ok := firstID[emp.Code]; !ok {
					firstID[emp.Code] = id
				}
				var loc any
				if emp.LocationID != "" && knownLoc[emp.LocationID] {
					loc = emp.LocationID
				}
				eb, err := employeeDetail(ds.ID, emp)
				if err != nil {
					return err
				}
				batch.Queue(`INSERT INTO records.employee (tenant_id, id, code, location_id, name, detail) VALUES ($1, $2, $3, $4, $5, $6::jsonb)
					ON CONFLICT (tenant_id, id) DO UPDATE SET code = EXCLUDED.code, location_id = EXCLUDED.location_id, name = EXCLUDED.name, detail = EXCLUDED.detail`,
					o.ID, id, emp.Code, loc, blank(emp.Name, emp.Code), eb)
			}
			for _, m := range ds.Months {
				if m.EmployeeCode == "" || !periodShape.MatchString(m.Period) || !knownLoc[m.LocationID] {
					continue
				}
				empID := firstID[m.EmployeeCode] // no employee of the row's client: as before, the code's first row
				if e := idx.Find(m.EmployeeCode, m.LocationID); e != nil && rowID[e] != "" {
					empID = rowID[e]
				}
				if empID == "" {
					empID = m.EmployeeCode
				}
				fb, err := json.Marshal(m)
				if err != nil {
					return err
				}
				batch.Queue(`INSERT INTO records.month_fact (tenant_id, location_id, employee_id, period, facts, dataset_id) VALUES ($1, $2, $3, $4, $5::jsonb, $6)
					ON CONFLICT (tenant_id, location_id, employee_id, period) DO UPDATE SET facts = EXCLUDED.facts, dataset_id = EXCLUDED.dataset_id`,
					o.ID, m.LocationID, empID, m.Period, fb, ds.ID)
			}
			if batch.Len() > 0 {
				br := tx.SendBatch(ctx, batch)
				for i := 0; i < batch.Len(); i++ {
					if _, err := br.Exec(); err != nil {
						br.Close()
						return fmt.Errorf("dataset %s rows: %w", ds.ID, err)
					}
				}
				if err := br.Close(); err != nil {
					return fmt.Errorf("dataset %s rows: %w", ds.ID, err)
				}
			}
		}
	}
	return nil
}

func setTenant(ctx context.Context, tx pgx.Tx, id string) error {
	_, err := tx.Exec(ctx, `SELECT set_config('records.tenant', $1, true)`, id)
	return err
}

func emptyNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func blank(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

// establishmentKind reports whether s may be stored as a location
// establishment type: every type the location API accepts
// (establishmentTypes, locations.go). It used to allow only the first five,
// so ismw, plantation, mine, motor_transport, beedi_cigar and other were
// accepted by the API and lost on the next read (CS-04, 14 Dec 2026). The
// table's CHECK constraint is dropped in storage/product.sql.
func establishmentKind(s string) bool {
	return contains(establishmentTypes, s)
}

// mergeStoredTypes is a location's establishment types on read: the
// location_establishment rows, plus any valid type the location's own detail
// records that the rows lack. Both are written in one transaction, so the
// only such type is one the old five-type filter dropped (CS-04); reading it
// back restores it without a re-save.
func mergeStoredTypes(rows, detail []string) []string {
	out := append([]string{}, rows...)
	for _, t := range detail {
		if establishmentKind(t) && !contains(out, t) {
			out = append(out, t)
		}
	}
	return out
}

type userDetail struct {
	// Phase 2 step 2 (e) users: the whole user, so app_user is its source of
	// truth (docsplit_users.go). DocRev is the document revision that wrote it.
	DocID       string   `json:"doc_id,omitempty"`
	DocRev      int64    `json:"doc_rev,omitempty"`
	Name        string   `json:"name,omitempty"`
	Role        string   `json:"role,omitempty"`
	LocationIDs []string `json:"location_ids,omitempty"`
	MFASecret   string   `json:"mfa_secret,omitempty"`
	MFAPending  string   `json:"mfa_pending,omitempty"`
	MFAEnabled  bool     `json:"mfa_enabled,omitempty"`

	Consents          []UserConsent `json:"consents,omitempty"`
	LastLoginAt       *time.Time    `json:"last_login_at,omitempty"`
	PasswordChangedAt time.Time     `json:"password_changed_at,omitempty"`
	PwGen             int           `json:"pw_gen,omitempty"`
	ResetHash         string        `json:"reset_hash,omitempty"`
	ResetExpires      time.Time     `json:"reset_expires,omitempty"`
	CreatedAt         time.Time     `json:"created_at,omitempty"`
}

func userDetailOf(u User) userDetail {
	return userDetail{DocID: u.ID, Name: u.Name, Role: u.Role, LocationIDs: u.LocationIDs, MFASecret: u.MFASecret, MFAPending: u.MFAPending, MFAEnabled: u.MFAEnabled,
		Consents: u.Consents, LastLoginAt: u.LastLoginAt, PasswordChangedAt: u.PasswordChangedAt, PwGen: u.PwGen, ResetHash: u.ResetHash, ResetExpires: u.ResetExpires, CreatedAt: u.CreatedAt}
}

type sessionDetail struct {
	CSRF      string    `json:"csrf,omitempty"`
	PwGen     int       `json:"pw_gen,omitempty"`
	CreatedAt time.Time `json:"created_at,omitempty"`
	Device    string    `json:"device,omitempty"`
	IPPrefix  string    `json:"ip_prefix,omitempty"`
}

type datasetDetail struct {
	Name       string    `json:"name,omitempty"`
	Periods    []string  `json:"periods,omitempty"`
	Provenance string    `json:"provenance,omitempty"`
	CreatedAt  time.Time `json:"created_at,omitempty"`
	// IntakeNotes: see workforce.Dataset.
	IntakeNotes []workforce.IntakeNote `json:"intake_notes,omitempty"`
	// SuppliedColumns: see workforce.Dataset.
	SuppliedColumns []string `json:"supplied_columns,omitempty"`
}

// employeeRowID is the records.employee id of one dataset's employee: the
// dataset, the client (entity id, blank when the location is in none) and
// the employee code. Rows written before this scheme have id = code.
func employeeRowID(datasetID, client, code string) string {
	return datasetID + "/" + client + "/" + code
}

func employeeDetail(datasetID string, emp workforce.Employee) ([]byte, error) {
	raw, err := json.Marshal(emp)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	m["dataset_id"] = datasetID
	return json.Marshal(m)
}

func (d *pgDocs) tenantRead(ctx context.Context, tenant string, fn func(pgx.Tx) error) error {
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err := setTenant(ctx, tx, tenant); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (d *pgDocs) org(ctx context.Context, id string) (workforce.Org, error) {
	var o workforce.Org
	err := d.tenantRead(ctx, id, func(tx pgx.Tx) error {
		var name, kind string
		var created time.Time
		var detail []byte
		err := tx.QueryRow(ctx, `SELECT name, kind, created_at, detail FROM records.tenant WHERE id = $1`, id).Scan(&name, &kind, &created, &detail)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if len(detail) > 0 {
			_ = json.Unmarshal(detail, &o)
		}
		o.ID, o.Name, o.Kind = id, name, kind
		if o.CreatedAt.IsZero() {
			o.CreatedAt = created
		}
		return nil
	})
	return o, err
}

func (d *pgDocs) locations(ctx context.Context, orgID string) ([]workforce.Location, error) {
	var out []workforce.Location
	err := d.tenantRead(ctx, orgID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, name, state, city, COALESCE(pin, ''), COALESCE(address, ''), COALESCE(entity_id, ''), detail FROM records.location WHERE tenant_id = $1`, orgID)
		if err != nil {
			return err
		}
		defer rows.Close()
		types := map[string][]string{}
		for rows.Next() {
			var l workforce.Location
			var detail []byte
			var pin, address, entity string
			if err := rows.Scan(&l.ID, &l.Name, &l.State, &l.City, &pin, &address, &entity, &detail); err != nil {
				return err
			}
			if len(detail) > 0 {
				_ = json.Unmarshal(detail, &l)
			}
			l.OrgID = orgID
			if pin != "" {
				l.PIN = pin
			}
			if address != "" {
				l.Address = address
			}
			if entity != "" {
				l.EntityID = entity
			}
			out = append(out, l)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		erows, err := tx.Query(ctx, `SELECT location_id, establishment_type FROM records.location_establishment WHERE tenant_id = $1 ORDER BY establishment_type`, orgID)
		if err != nil {
			return err
		}
		defer erows.Close()
		for erows.Next() {
			var id, kind string
			if err := erows.Scan(&id, &kind); err != nil {
				return err
			}
			types[id] = append(types[id], kind)
		}
		if err := erows.Err(); err != nil {
			return err
		}
		for i := range out {
			if kinds := types[out[i].ID]; len(kinds) > 0 {
				out[i].EstablishmentTypes = mergeStoredTypes(kinds, out[i].EstablishmentTypes)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []workforce.Location{}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Name != out[j].Name {
			return out[i].Name < out[j].Name
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (d *pgDocs) location(ctx context.Context, orgID, id string) (workforce.Location, error) {
	all, err := d.locations(ctx, orgID)
	if err != nil {
		return workforce.Location{}, err
	}
	for _, l := range all {
		if l.ID == id {
			return l, nil
		}
	}
	return workforce.Location{}, ErrNotFound
}

func scanUser(id, email, name, hash, home string, detail []byte, role string, places []string) (User, error) {
	var extra userDetail
	if len(detail) > 0 {
		if err := json.Unmarshal(detail, &extra); err != nil {
			return User{}, err
		}
	}
	u := User{ID: id, OrgID: home, Name: name, Email: email, PasswordHash: hash, Role: role, LocationIDs: places, Consents: extra.Consents, LastLoginAt: extra.LastLoginAt, PasswordChangedAt: extra.PasswordChangedAt, PwGen: extra.PwGen, ResetHash: extra.ResetHash, ResetExpires: extra.ResetExpires, CreatedAt: extra.CreatedAt,
		MFASecret: extra.MFASecret, MFAPending: extra.MFAPending, MFAEnabled: extra.MFAEnabled} // (e) users: rows keep the MFA state
	if u.LocationIDs == nil {
		u.LocationIDs = []string{}
	}
	return u, nil
}

func (d *pgDocs) userByEmail(ctx context.Context, email string) (User, error) {
	var id, mail, name, hash, home, role string
	var detail []byte
	var places []string
	err := d.pool.QueryRow(ctx, `SELECT id, email, name, password_hash, home_tenant_id, detail, role, location_ids FROM records.lookup_user($1)`, email).Scan(&id, &mail, &name, &hash, &home, &detail, &role, &places)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	return scanUser(id, mail, name, hash, home, detail, role, places)
}

func (d *pgDocs) userByID(ctx context.Context, id string) (User, error) {
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return User{}, err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, `SELECT set_config('records.actor', $1, true)`, id); err != nil {
		return User{}, err
	}
	var mail, name, hash, home, role string
	var detail []byte
	var places []string
	err = tx.QueryRow(ctx, `SELECT u.email, u.name, u.password_hash, COALESCE(u.home_tenant_id, ''), COALESCE(u.detail, '{}'::jsonb), COALESCE(m.role, ''), COALESCE(m.location_ids, ARRAY[]::text[])
		FROM records.app_user u
		LEFT JOIN records.membership m ON m.user_id = u.id AND m.tenant_id = u.home_tenant_id
		WHERE u.id = $1`, id).Scan(&mail, &name, &hash, &home, &detail, &role, &places)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return User{}, err
	}
	return scanUser(id, mail, name, hash, home, detail, role, places)
}

func (d *pgDocs) users(ctx context.Context, orgID string) ([]User, error) {
	var out []User
	err := d.tenantRead(ctx, orgID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT u.id, u.email, u.name, u.password_hash, COALESCE(u.home_tenant_id, ''), COALESCE(u.detail, '{}'::jsonb), COALESCE(m.role, ''), COALESCE(m.location_ids, ARRAY[]::text[])
			FROM records.membership m
			JOIN records.app_user u ON u.id = m.user_id
			WHERE m.tenant_id = $1`, orgID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, mail, name, hash, home, role string
			var detail []byte
			var places []string
			if err := rows.Scan(&id, &mail, &name, &hash, &home, &detail, &role, &places); err != nil {
				return err
			}
			u, err := scanUser(id, mail, name, hash, home, detail, role, places)
			if err != nil {
				return err
			}
			u.OrgID = orgID
			out = append(out, u)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []User{}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (d *pgDocs) sessionByHash(ctx context.Context, hash string) (Session, error) {
	var id, userID, tenant string
	var expires time.Time
	var revoked *time.Time
	var detail []byte
	err := d.pool.QueryRow(ctx, `SELECT id, user_id, tenant_id, expires_at, revoked_at, detail FROM records.lookup_session($1)`, hash).Scan(&id, &userID, &tenant, &expires, &revoked, &detail)
	if errors.Is(err, pgx.ErrNoRows) || revoked != nil {
		return Session{}, ErrNotFound
	}
	if err != nil {
		return Session{}, err
	}
	var extra sessionDetail
	if len(detail) > 0 {
		if err := json.Unmarshal(detail, &extra); err != nil {
			return Session{}, err
		}
	}
	return Session{Hash: id, UserID: userID, OrgID: tenant, CSRF: extra.CSRF, CreatedAt: extra.CreatedAt, ExpiresAt: expires, PwGen: extra.PwGen, Device: extra.Device, IPPrefix: extra.IPPrefix}, nil
}

func (d *pgDocs) subscription(ctx context.Context, orgID string) (Subscription, error) {
	var sub Subscription
	err := d.tenantRead(ctx, orgID, func(tx pgx.Tx) error {
		var plan string
		var limit *int
		var used int
		var detail []byte
		err := tx.QueryRow(ctx, `SELECT plan, bundle_limit, bundles_used, detail FROM records.subscription WHERE tenant_id = $1`, orgID).Scan(&plan, &limit, &used, &detail)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if len(detail) > 0 {
			_ = json.Unmarshal(detail, &sub)
		}
		sub.OrgID = orgID
		if sub.TrialTier == "" {
			sub.TrialTier = plan
		}
		if limit != nil {
			sub.BundleLimit = *limit
		}
		sub.BundlesUsed = used
		return nil
	})
	return sub, err
}

func (d *pgDocs) datasets(ctx context.Context, orgID string) ([]workforce.Dataset, error) {
	var out []workforce.Dataset
	err := d.tenantRead(ctx, orgID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id, origin, COALESCE(source_sha256, ''), COALESCE(parent_id, ''), detail FROM records.dataset WHERE tenant_id = $1`, orgID)
		if err != nil {
			return err
		}
		type head struct {
			id, origin, hash, parent string
			detail                   []byte
		}
		var heads []head
		for rows.Next() {
			var h head
			if err := rows.Scan(&h.id, &h.origin, &h.hash, &h.parent, &h.detail); err != nil {
				rows.Close()
				return err
			}
			heads = append(heads, h)
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}
		rows.Close()
		for _, h := range heads {
			ds, err := d.oneDataset(ctx, tx, orgID, h.id, h.origin, h.hash, h.parent, h.detail)
			if err != nil {
				return err
			}
			out = append(out, ds)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []workforce.Dataset{}
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.Before(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

func (d *pgDocs) dataset(ctx context.Context, orgID, id string) (workforce.Dataset, error) {
	var ds workforce.Dataset
	err := d.tenantRead(ctx, orgID, func(tx pgx.Tx) error {
		var origin, hash, parent string
		var detail []byte
		err := tx.QueryRow(ctx, `SELECT origin, COALESCE(source_sha256, ''), COALESCE(parent_id, ''), detail FROM records.dataset WHERE tenant_id = $1 AND id = $2`, orgID, id).Scan(&origin, &hash, &parent, &detail)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		ds, err = d.oneDataset(ctx, tx, orgID, id, origin, hash, parent, detail)
		return err
	})
	return ds, err
}

func (d *pgDocs) oneDataset(ctx context.Context, tx pgx.Tx, orgID, id, origin, hash, parent string, detail []byte) (workforce.Dataset, error) {
	var extra datasetDetail
	if len(detail) > 0 {
		if err := json.Unmarshal(detail, &extra); err != nil {
			return workforce.Dataset{}, err
		}
	}
	ds := workforce.Dataset{ID: id, OrgID: orgID, Name: extra.Name, Origin: origin, Periods: extra.Periods, SourceHash: hash, CreatedAt: extra.CreatedAt, ParentID: parent, Provenance: extra.Provenance, IntakeNotes: extra.IntakeNotes, SuppliedColumns: extra.SuppliedColumns}
	erows, err := tx.Query(ctx, `SELECT id, code, name, COALESCE(location_id, ''), detail FROM records.employee WHERE tenant_id = $1 AND detail->>'dataset_id' = $2`, orgID, id)
	if err != nil {
		return workforce.Dataset{}, err
	}
	codeOf := map[string]string{} // employee row id -> employee code
	for erows.Next() {
		var rid, code, name, loc string
		var raw []byte
		if err := erows.Scan(&rid, &code, &name, &loc, &raw); err != nil {
			erows.Close()
			return workforce.Dataset{}, err
		}
		var emp workforce.Employee
		var keys map[string]json.RawMessage
		if len(raw) > 0 {
			if err := json.Unmarshal(raw, &emp); err != nil {
				erows.Close()
				return workforce.Dataset{}, err
			}
			_ = json.Unmarshal(raw, &keys)
		}
		emp.Code = code
		codeOf[rid] = code
		// The name column cannot be null, so a worker saved without a name
		// carries the code there. The detail keeps the name as supplied: a
		// blank name stays blank (and is flagged) instead of printing the
		// code as the worker's name.
		if _, kept := keys["name"]; !kept && name != "" && name != code {
			emp.Name = name
		}
		if loc != "" {
			emp.LocationID = loc
		}
		ds.Employees = append(ds.Employees, emp)
	}
	if err := erows.Err(); err != nil {
		erows.Close()
		return workforce.Dataset{}, err
	}
	erows.Close()
	mrows, err := tx.Query(ctx, `SELECT location_id, employee_id, period, facts FROM records.month_fact WHERE tenant_id = $1 AND dataset_id = $2`, orgID, id)
	if err != nil {
		return workforce.Dataset{}, err
	}
	defer mrows.Close()
	for mrows.Next() {
		var loc, emp, period string
		var facts []byte
		if err := mrows.Scan(&loc, &emp, &period, &facts); err != nil {
			return workforce.Dataset{}, err
		}
		var month workforce.MonthRecord
		if len(facts) > 0 {
			if err := json.Unmarshal(facts, &month); err != nil {
				return workforce.Dataset{}, err
			}
		}
		code := emp // rows written before employee ids carried the dataset and client
		if c, ok := codeOf[emp]; ok {
			code = c
		}
		month.LocationID, month.EmployeeCode, month.Period = loc, code, period
		ds.Months = append(ds.Months, month)
	}
	if ds.Employees == nil {
		ds.Employees = []workforce.Employee{}
	}
	if ds.Months == nil {
		ds.Months = []workforce.MonthRecord{}
	}
	return ds, mrows.Err()
}
