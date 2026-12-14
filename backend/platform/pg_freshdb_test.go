package platform

import (
	"context"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
)

// pgFreshDB creates a database of the test's own on the server of
// RECORDS_TEST_DATABASE_URL, so the test's document and rows are not shared
// with the other Postgres tests. Dropped at cleanup (registered first, so it
// runs after the servers using it have closed).
func pgFreshDB(t *testing.T) string {
	t.Helper()
	base := pgTestDSN(t)
	u, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	name := "rt_" + strconv.FormatInt(time.Now().UnixNano(), 36)
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	if _, err := conn.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Skipf("cannot create a test database: %v", err)
	}
	t.Cleanup(func() {
		c, err := pgx.Connect(ctx, base)
		if err != nil {
			return
		}
		defer c.Close(ctx)
		_, _ = c.Exec(ctx, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
	})
	u.Path = "/" + name
	return u.String()
}
