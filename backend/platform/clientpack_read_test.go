//go:build clientpack

package platform

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestClientPackRead(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, "postgres://pgtest@127.0.0.1:5432/postgres?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	rows, err := pool.Query(ctx, `SELECT check_code, severity, count(*) FROM records.validation_finding GROUP BY 1,2 ORDER BY 3 DESC LIMIT 12`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var c, s string
		var n int
		rows.Scan(&c, &s, &n)
		t.Logf("%5d %-10s %s", n, s, c)
	}
	rows2, err := pool.Query(ctx, `SELECT DISTINCT ON (check_code) check_code, message FROM records.validation_finding WHERE severity IN ('critical','error') ORDER BY check_code, message LIMIT 20`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows2.Close()
	for rows2.Next() {
		var c, m string
		rows2.Scan(&c, &m)
		t.Logf("MSG %s %s", c, m)
	}
	var em, mo, ap, cl int
	pool.QueryRow(ctx, `SELECT count(*) FROM records.employee`).Scan(&em)
	pool.QueryRow(ctx, `SELECT count(*) FROM records.month_fact`).Scan(&mo)
	pool.QueryRow(ctx, `SELECT count(*) FROM records.applicability`).Scan(&ap)
	pool.QueryRow(ctx, `SELECT count(*) FROM records.onboarding_client`).Scan(&cl)
	t.Logf("retrieved employees %d months %d applicable %d clients %d", em, mo, ap, cl)
}
