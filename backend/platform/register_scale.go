package platform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

const (
	registerBatchSize = 1000
	registerRunMax    = 2_000_000
)

// scaleRun is one large register job. The rows live in records.register_output
// when Postgres is connected. They are not items inside the JSON bundle.
type scaleRun struct {
	ID        string    `json:"id"`
	OrgID     string    `json:"org_id"`
	Total     int       `json:"total"`
	Batches   int       `json:"batches"`
	Persisted bool      `json:"persisted"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
}

var scaleRunMu sync.Mutex
var scaleRuns = map[string]scaleRun{}

func rememberScaleRun(r scaleRun) {
	scaleRunMu.Lock()
	scaleRuns[r.ID] = r
	scaleRunMu.Unlock()
}

func lookupScaleRun(id string) (scaleRun, bool) {
	scaleRunMu.Lock()
	defer scaleRunMu.Unlock()
	r, ok := scaleRuns[id]
	return r, ok
}

// writeScale calls write once per batch. The slice passed to write is reused
// and must not be retained. n is the number of slots, not a slice of them.
func writeScale(n, batch int, write func(start, end int) error) (batches int, err error) {
	if n < 1 || n > registerRunMax {
		return 0, fmt.Errorf("a register run is 1 to %d items", registerRunMax)
	}
	if batch < 1 {
		batch = registerBatchSize
	}
	for start := 0; start < n; start += batch {
		end := start + batch
		if end > n {
			end = n
		}
		if err := write(start, end); err != nil {
			return batches, err
		}
		batches++
	}
	return batches, nil
}

func (s *Server) queueRegisterRun(orgID string, items []BundleItem) (scaleRun, error) {
	if len(items) > registerRunMax {
		return scaleRun{}, fmt.Errorf("a register run is at most %d items", registerRunMax)
	}
	run := scaleRun{ID: newID("run_"), OrgID: orgID, Total: len(items), Status: "queued", CreatedAt: s.now()}
	var persistErr error
	batches, err := writeScale(len(items), registerBatchSize, func(start, end int) error {
		if persistErr != nil {
			return persistErr
		}
		persistErr = s.persistRegisterBatch(orgID, run.ID, items[start:end])
		return persistErr
	})
	run.Batches = batches
	if err == nil {
		run.Persisted = s.postgresConnected()
	}
	if err != nil && !s.postgresConnected() {
		return scaleRun{}, err
	}
	// A database error is returned. A process with no database still records
	// the plan so the caller can see the batch count.
	if err != nil {
		return scaleRun{}, err
	}
	rememberScaleRun(run)
	return run, nil
}

func (s *Server) postgresConnected() bool {
	fs, ok := s.repo.(*FileStore)
	if !ok || fs.docs == nil {
		return false
	}
	_, ok = fs.docs.(*pgDocs)
	return ok
}

func (s *Server) persistRegisterBatch(orgID, runID string, items []BundleItem) error {
	fs, ok := s.repo.(*FileStore)
	if !ok || fs.docs == nil {
		return nil
	}
	pg, ok := fs.docs.(*pgDocs)
	if !ok {
		return nil
	}
	return pg.insertRegisterBatch(context.Background(), orgID, runID, items)
}

func (d *pgDocs) insertRegisterBatch(ctx context.Context, orgID, runID string, items []BundleItem) error {
	tx, err := d.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if _, err := tx.Exec(ctx, "SELECT set_config('records.tenant', $1, true)", orgID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, "SELECT set_config('records.catalogue_write', 'true', true)"); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO records.tenant (id, name, kind) VALUES ($1, $1, 'company') ON CONFLICT (id) DO NOTHING`, orgID); err != nil {
		return err
	}
	batch := &pgx.Batch{}
	batch.Queue(`INSERT INTO records.register_run (tenant_id, id, period_from, period_to, pack_id) VALUES ($1, $2, $3, $3, 'scale') ON CONFLICT DO NOTHING`, orgID, runID, items[0].Period)
	for _, it := range items {
		sum := sha256.Sum256([]byte(orgID + "|" + it.LocationID + "|" + it.Period + "|" + it.FormatID))
		identity := hex.EncodeToString(sum[:])
		batch.Queue(`INSERT INTO records.format (id, act_code, state, form_code, kind, title) VALUES ($1, $2, 'IN', $3, 'register', $4) ON CONFLICT (id) DO NOTHING`,
			it.FormatID, orDash(it.ActCode), orDash(it.FormCode), orDash(it.Title))
		batch.Queue(`INSERT INTO records.format_version (format_id, version, regime, language, body, source_sha256) VALUES ($1, 1, 'pre_code', 'en', '{}'::jsonb, $2) ON CONFLICT DO NOTHING`,
			it.FormatID, identity)
		batch.Queue(`INSERT INTO records.location (tenant_id, id, name, state, city) VALUES ($1, $2, $3, 'NA', 'NA') ON CONFLICT DO NOTHING`,
			orgID, it.LocationID, orDash(it.LocationName))
		batch.Queue(`INSERT INTO records.register_output (tenant_id, id, run_id, location_id, period, format_id, format_version, status, file_sha256, object_key)
			VALUES ($1, $2, $3, $4, $5, $6, 1, 'draft', $7, $8) ON CONFLICT DO NOTHING`,
			orgID, "out_"+identity[:16], runID, it.LocationID, it.Period, it.FormatID, identity, "pending/"+identity)
	}
	br := tx.SendBatch(ctx, batch)
	if err := br.Close(); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Server) handleGetScaleRun(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	run, ok := lookupScaleRun(p["id"])
	if !ok || run.OrgID != a.Org.ID {
		return errNotFoundAPI
	}
	writeJSON(w, http.StatusOK, map[string]any{"run": run, "pdf": "not rendered in this request", "workers": bundleWorkerCount()})
	return nil
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
