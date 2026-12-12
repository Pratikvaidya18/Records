//go:build clientpack

package platform

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestClientPackStorePDF(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, "postgres://pgtest@127.0.0.1:5432/postgres?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	put := func(id, kind, title string, pdf []byte) {
		sum := sha256.Sum256(pdf)
		sha := hex.EncodeToString(sum[:])
		var err error
		if kind == "advisory" {
			_, err = pool.Exec(ctx, `INSERT INTO records.advisory_letter (tenant_id, id, period, pages, file_sha256, pdf)
				VALUES ('org-abhitech',$1,'2025-09',0,$2,$3)
				ON CONFLICT (id) DO UPDATE SET file_sha256=EXCLUDED.file_sha256, pdf=EXCLUDED.pdf`, id, sha, pdf)
		} else {
			_, err = pool.Exec(ctx, `INSERT INTO records.register_output (tenant_id, id, location_name, period, title, file_sha256, pdf)
				VALUES ('org-abhitech',$1,$2,'2025-09',$3,$4,$5)
				ON CONFLICT (id) DO UPDATE SET file_sha256=EXCLUDED.file_sha256, pdf=EXCLUDED.pdf`, id, title, title, sha, pdf)
		}
		if err != nil {
			t.Fatal(err)
		}
		var back []byte
		var got string
		if kind == "advisory" {
			err = pool.QueryRow(ctx, `SELECT file_sha256, pdf FROM records.advisory_letter WHERE id=$1`, id).Scan(&got, &back)
		} else {
			err = pool.QueryRow(ctx, `SELECT file_sha256, pdf FROM records.register_output WHERE id=$1`, id).Scan(&got, &back)
		}
		if err != nil {
			t.Fatal(err)
		}
		if got != sha || sha256.Sum256(back) != sum {
			t.Fatalf("retrieval mismatch for %s", id)
		}
		out := filepath.Join("/workspace/artifacts", id+".pdf")
		if err := os.WriteFile(out, back, 0o644); err != nil {
			t.Fatal(err)
		}
		t.Logf("retrieved %s %d bytes %s", id, len(back), sha[:12])
	}
	adv, err := os.ReadFile("/tmp/pack/out/advisory.pdf")
	if err != nil {
		t.Fatal(err)
	}
	put("Abhitech-advisory-September-2025", "advisory", "Advisory September 2025", adv)
	matches, err := filepath.Glob("/tmp/pack/out/wage-*.pdf")
	if err != nil || len(matches) == 0 {
		t.Fatal("no wage pdfs")
	}
	for _, p := range matches {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		base := filepath.Base(p)
		base = base[:len(base)-4]
		put("Abhitech-"+base+"-September-2025", "register", base, b)
	}
}
