package acceptance_test

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/Salanuh77/landlord-atlas/db"
	"github.com/Salanuh77/landlord-atlas/internal/api"
	"github.com/Salanuh77/landlord-atlas/internal/ops"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

func testDatabase(t testing.TB) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("Configure TEST_DATABASE_URL to execute the PostGIS suite")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	tx, err := pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(9745023); CREATE EXTENSION IF NOT EXISTS postgis WITH SCHEMA public; CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public")
	if err != nil {
		t.Fatal(err)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	return pool
}
func (w *world) open(ctx context.Context, admin *pgxpool.Pool) error {
	var entropy [12]byte
	if _, err := rand.Read(entropy[:]); err != nil {
		return err
	}
	schema := pgx.Identifier{"atlas_bdd_" + hex.EncodeToString(entropy[:])}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		return err
	}
	*w = world{ctx: ctx, schema: schema}
	cfg := admin.Config()
	cfg.ConnConfig.RuntimeParams["search_path"] = schema + ",public"
	cfg.MaxConns = 6
	var err error
	w.pool, err = pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return err
	}
	if err = db.Migrate(ctx, w.pool); err != nil {
		return err
	}
	w.server = httptest.NewServer(api.New(w.pool, api.Config{ModeratorToken: moderatorToken, CookieSecure: false, Extend: ops.Register}))
	jar, err := cookiejar.New(nil)
	if err != nil {
		return err
	}
	w.client = &http.Client{Jar: jar, Timeout: 8 * time.Second}
	return nil
}
func (w *world) close(admin *pgxpool.Pool) error {
	if w.client != nil {
		w.client.CloseIdleConnections()
	}
	if w.server != nil {
		w.server.Close()
	}
	if w.pool != nil {
		w.pool.Close()
	}
	if w.schema == "" {
		return nil
	}
	if w.schema == "public" {
		return errors.New("expected an isolated test schema")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	_, err := admin.Exec(ctx, "DROP SCHEMA "+w.schema+" CASCADE")
	return err
}
