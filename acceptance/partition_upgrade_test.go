package acceptance_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestPopulatedLandlordPartitionUpgrade(t *testing.T) {
	admin := testDatabase(t)
	ctx := t.Context()
	tx, err := admin.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	schema := fmt.Sprintf("atlas_upgrade_%d", time.Now().UnixNano())
	exec := func(sql string) {
		t.Helper()
		if _, err := tx.Exec(ctx, sql); err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE SCHEMA " + schema + "; SET LOCAL search_path TO " + schema + ",public")
	files, err := filepath.Glob("../db/migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if filepath.Base(file) >= "021" {
			break
		}
		sql, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		exec(string(sql))
	}
	exec(portfolioSQL)
	exec(`SELECT setval(pg_get_serial_sequence('landlords','id'),500,true)`)
	migration, err := os.ReadFile("../db/migrations/021_landlord_partitions.sql")
	if err != nil {
		t.Fatal(err)
	}
	exec(string(migration))
	check := func(q string, want int) {
		t.Helper()
		var n int
		if err := tx.QueryRow(ctx, q).Scan(&n); err != nil || n != want {
			t.Fatalf("%s: result %d, expected %d, error %v", q, n, want, err)
		}
	}
	check(`SELECT count(*) FROM relationships r JOIN landlord_ids i ON i.id=r.landlord_id JOIN landlords l USING(identity_key) WHERE l.id=i.id`, 2)
	check(`SELECT count(*) FROM pg_partition_tree('landlords') WHERE isleaf`, 8)
	check(`INSERT INTO landlords(identity_key,name,kind) VALUES('new-owner','New Owner','corporation') RETURNING id`, 501)
	check(`INSERT INTO landlords(identity_key,name,kind) VALUES('new-owner','Changed Owner','corporation') ON CONFLICT(identity_key) DO UPDATE SET name=EXCLUDED.name RETURNING id`, 501)
	check(`SELECT count(*) FROM landlord_ids WHERE id=501`, 1)
	var plan string
	if err := tx.QueryRow(ctx, `EXPLAIN (FORMAT JSON) SELECT id FROM landlords WHERE identity_key='new-owner'`).Scan(&plan); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(plan, "landlords_p") || strings.Contains(plan, "Append") {
		t.Fatalf("expected pruning to a single landlord partition: %s", plan)
	}
	exec(`DELETE FROM landlords WHERE id=501`)
	check(`SELECT count(*) FROM landlord_ids WHERE id=501`, 0)
}
