package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"github.com/Salanuh77/landlord-atlas/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// Different test processes may share a PostgreSQL server. Keep this fixture in its own schema.
func sandboxDB(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to exercise PostgreSQL concurrency")
	}
	ctx := context.Background()
	admin, e := pgxpool.New(ctx, dsn)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(admin.Close)
	// Use the acceptance suite's transaction lock while both test processes
	// initialize a fresh database. IF NOT EXISTS alone races in pg_extension.
	if _, e = admin.Exec(ctx, "SELECT pg_advisory_xact_lock(9745023); CREATE EXTENSION IF NOT EXISTS postgis WITH SCHEMA public; CREATE EXTENSION IF NOT EXISTS pg_trgm WITH SCHEMA public"); e != nil {
		t.Fatal(e)
	}
	var b [12]byte
	if _, e = rand.Read(b[:]); e != nil {
		t.Fatal(e)
	}
	schema := pgx.Identifier{"atlas_api_" + hex.EncodeToString(b[:])}.Sanitize()
	if _, e = admin.Exec(ctx, "CREATE SCHEMA "+schema); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if _, e := admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE"); e != nil {
			t.Error(e)
		}
	})
	cfg := admin.Config()
	cfg.ConnConfig.RuntimeParams["search_path"] = schema + ",public"
	pool, e := pgxpool.NewWithConfig(ctx, cfg)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(pool.Close)
	if e = db.Migrate(ctx, pool); e != nil {
		t.Fatal(e)
	}
	return pool
}
func TestSimultaneousSubmissionsAndModeration(t *testing.T) {
	p := sandboxDB(t)
	ctx := context.Background()
	h := New(p, Config{ModeratorToken: "staff-fixture"})
	var landlord int64
	if e := p.QueryRow(ctx, "INSERT INTO landlords(identity_key,name,kind) VALUES('fixture:one','API Fixture','corporation') RETURNING id").Scan(&landlord); e != nil {
		t.Fatal(e)
	}
	sendReq := func(method, path, body string, cookie *http.Cookie, admin bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			r.AddCookie(cookie)
		}
		if admin {
			r.Header.Set("Authorization", "Bearer staff-fixture")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	r := sendReq("POST", "/api/auth/register", `{"handle":"api_test","password":"very long fixture password"}`, nil, false)
	if r.Code != 201 {
		t.Fatalf("register %d: %s", r.Code, r.Body.String())
	}
	cookie := r.Result().Cookies()[0]
	path := fmt.Sprintf("/api/landlords/%d/reviews", landlord)
	body := `{"start_month":"2020-01","end_month":"2020-02","rating":5,"body":"This is a test of a simultaneous review submission.","would_rent_again":true,"scores":{"maintenance":5}}`
	var wg sync.WaitGroup
	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); results <- sendReq("POST", path, body, cookie, false) }()
	}
	wg.Wait()
	close(results)
	counts := map[int]int{}
	var id int64
	for res := range results {
		counts[res.Code]++
		if res.Code == 201 {
			var v struct{ ID int64 }
			if e := json.Unmarshal(res.Body.Bytes(), &v); e != nil {
				t.Fatal(e)
			}
			id = v.ID
		} else if res.Code != 409 {
			t.Error(res.Body.String())
		}
	}
	if counts[201] != 1 || counts[409] != 1 {
		t.Fatalf("duplicate handling: %v", counts)
	}
	mod := fmt.Sprintf("/api/admin/reviews/%d", id)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			res := sendReq("PATCH", mod, `{"status":"published","reason":"fixture moderation"}`, nil, true)
			if res.Code != 200 {
				t.Errorf("publish: %d %s", res.Code, res.Body.String())
			}
		}()
	}
	wg.Wait()
	var reviews, sum, audits int
	if e := p.QueryRow(ctx, "SELECT review_count,rating_sum,(SELECT count(*) FROM moderation_audit) FROM landlords WHERE id=$1", landlord).Scan(&reviews, &sum, &audits); e != nil {
		t.Fatal(e)
	}
	if reviews != 1 || sum != 5 || audits != 1 {
		t.Fatalf("totals after concurrent publication %d / %d / %d", reviews, sum, audits)
	}
	// An unknown category rolls the whole submission back.
	badCategory := strings.ReplaceAll(strings.ReplaceAll(body, "2020-", "2021-"), "maintenance", "no_category")
	if res := sendReq("POST", path, badCategory, cookie, false); res.Code != 400 {
		t.Fatalf("invalid category: %d %s", res.Code, res.Body.String())
	}
	var rows int
	if e := p.QueryRow(ctx, "SELECT count(*) FROM reviews").Scan(&rows); e != nil || rows != 1 {
		t.Fatalf("unexpected partial review: %d %v", rows, e)
	}
}
func TestRateWindowAndExpiry(t *testing.T) {
	p := sandboxDB(t)
	s := Server{DB: p}
	ctx := context.Background()
	for range 2 {
		if e := s.allow(ctx, "bucket", "subject", 2, time.Minute); e != nil {
			t.Fatal(e)
		}
	}
	if e := s.allow(ctx, "bucket", "subject", 2, time.Minute); e == nil {
		t.Fatal("third request exceeded quota")
	}
	if _, e := p.Exec(ctx, "UPDATE rate_buckets SET started=now()-interval '2 minutes'"); e != nil {
		t.Fatal(e)
	}
	if e := s.allow(ctx, "bucket", "subject", 2, time.Minute); e != nil {
		t.Fatal("quota did not reset", e)
	}
}
