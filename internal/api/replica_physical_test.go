package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Salanuh77/landlord-atlas/internal/readreplica"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

func physicalRouting(t *testing.T) (*pgxpool.Pool, *readreplica.Set, []*pgxpool.Pool) {
	t.Helper()
	dsn := os.Getenv("REPLICA_PROOF_WRITER")
	if dsn == "" {
		t.Skip("run deploy/replicas/proof.py to create isolated physical clusters")
	}
	p, e := pgxpool.New(t.Context(), dsn)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(p.Close)
	var urls, control []string
	if json.Unmarshal([]byte(os.Getenv("REPLICA_PROOF_READERS")), &urls) != nil || json.Unmarshal([]byte(os.Getenv("REPLICA_PROOF_ADMIN")), &control) != nil {
		t.Fatal("invalid physical test configuration")
	}
	set, e := readreplica.Open(t.Context(), p, urls, 0)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(set.Close)
	var admin []*pgxpool.Pool
	for _, v := range control {
		a, e := pgxpool.New(t.Context(), v)
		if e != nil {
			t.Fatal(e)
		}
		admin = append(admin, a)
		t.Cleanup(a.Close)
	}
	return p, set, admin
}
func waitPhysical(t *testing.T, fn func() bool) {
	t.Helper()
	deadline := time.Now().Add(16 * time.Second)
	for time.Now().Before(deadline) {
		if fn() {
			return
		}
		time.Sleep(150 * time.Millisecond)
	}
	t.Fatal("replica health condition timed out")
}
func TestPhysicalReplicaRouting(t *testing.T) {
	p, set, admin := physicalRouting(t)
	waitPhysical(t, func() bool { return set.Pick() >= 0 })
	type reply struct {
		Recovery    bool
		Port, Value int
		Payload     string
	}
	var retries int
	probe := func(s *Server) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			var v reply
			b, _ := io.ReadAll(r.Body)
			v.Payload = string(b)
			e := s.DB.QueryRow(r.Context(), "SELECT pg_is_in_recovery(),inet_server_port(),max(v) FROM verification_row").Scan(&v.Recovery, &v.Port, &v.Value)
			if e != nil {
				w.WriteHeader(503)
				return
			}
			if r.URL.Query().Has("retry") && v.Recovery {
				retries++
				w.WriteHeader(503)
				io.WriteString(w, "discard this partial output")
				return
			}
			json.NewEncoder(w).Encode(v)
		}
	}
	h := New(p, Config{ReadReplicas: set, Extend: func(m *http.ServeMux, s *Server) {
		m.HandleFunc("GET /api/coverage/{state}", probe(s))
		m.HandleFunc("POST /api/graphql", probe(s))
		m.HandleFunc("GET /api/primary-probe", probe(s))
	}})
	call := func(method, path, auth string) reply {
		req := httptest.NewRequest(method, path, strings.NewReader("reader-safe-body"))
		req.Header.Set("Content-Type", "application/json")
		switch auth {
		case "primary":
			req.Header.Set("X-Read-Consistency", "primary")
		case "cookie":
			req.AddCookie(&http.Cookie{Name: cookieName, Value: "fixture"})
		case "auth":
			req.Header.Set("Authorization", "Bearer fixture")
		}
		res := httptest.NewRecorder()
		h.ServeHTTP(res, req)
		var v reply
		if res.Code != 200 || json.Unmarshal(res.Body.Bytes(), &v) != nil {
			t.Fatalf("HTTP %d %s", res.Code, res.Body.String())
		}
		return v
	}
	ports := map[int]bool{}
	waitPhysical(t, func() bool {
		for i := 0; i < 4; i++ {
			r := call("GET", "/api/coverage/MA", "")
			if r.Recovery {
				ports[r.Port] = true
			}
		}
		return len(ports) == 2
	})
	if _, e := p.Exec(t.Context(), "INSERT INTO verification_row VALUES(2)"); e != nil {
		t.Fatal(e)
	}
	for _, c := range []string{"cookie", "auth", "primary"} {
		r := call("GET", "/api/coverage/MA", c)
		if r.Recovery || r.Value != 2 {
			t.Fatalf("read-after-write %s: %+v", c, r)
		}
	}
	if r := call("GET", "/api/primary-probe", ""); r.Recovery {
		t.Fatal("unclassified route reached replica")
	}
	for _, a := range admin {
		waitPhysical(t, func() bool {
			var v int
			return a.QueryRow(t.Context(), "SELECT max(v) FROM verification_row").Scan(&v) == nil && v == 2
		})
		var pgErr *pgconn.PgError
		if _, e := a.Exec(t.Context(), "INSERT INTO verification_row VALUES(99)"); !errors.As(e, &pgErr) || pgErr.Code != "25006" {
			t.Fatalf("expected physical read-only SQLSTATE 25006, got %v", e)
		}
		if _, e := a.Exec(t.Context(), "SELECT pg_wal_replay_pause()"); e != nil {
			t.Fatal(e)
		}
	}
	if _, e := p.Exec(t.Context(), "INSERT INTO verification_row VALUES(3)"); e != nil {
		t.Fatal(e)
	}
	waitPhysical(t, func() bool { return set.Pick() < 0 })
	r := call("POST", "/api/graphql", "")
	if r.Recovery || r.Value != 3 || r.Payload != "reader-safe-body" {
		t.Fatalf("paused fallback: %+v", r)
	}
	for _, a := range admin {
		if _, e := a.Exec(t.Context(), "SELECT pg_wal_replay_resume()"); e != nil {
			t.Fatal(e)
		}
	}
	waitPhysical(t, func() bool { return set.Pick() >= 0 })
	r = call("POST", "/api/graphql?retry=1", "")
	if r.Recovery || r.Value != 3 || r.Payload != "reader-safe-body" || retries != 1 {
		t.Fatalf("one retry failed %+v", r)
	}
	t.Logf("Read traffic reached two physical server ports %v; session/explicit-primary reads observed writes. Replay pause, actual read-only enforcement and one GraphQL retry passed.", ports)
}
func TestOneReplicaOffline(t *testing.T) {
	_, set, _ := physicalRouting(t)
	waitPhysical(t, func() bool { return set.Pick() == 1 })
	for i := 0; i < 5; i++ {
		if n := set.Pick(); n != 1 {
			t.Fatalf("stopped standby was selected: %d", n)
		}
	}
	var actual bool
	if e := set.Pools()[1].QueryRow(context.Background(), "SELECT pg_is_in_recovery()").Scan(&actual); e != nil || !actual {
		t.Fatal(fmt.Errorf("remaining standby in recovery=%t: %v", actual, e))
	}
}
