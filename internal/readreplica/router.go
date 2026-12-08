// Package readreplica admits hot standbys for public queries after checking the
// writer's system ID, database, timeline and WAL flush position.
package readreplica

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

const interval = 2 * time.Second
const freshness = 6 * time.Second

type node struct {
	pool       *pgxpool.Pool
	checked    atomic.Int64
	quarantine atomic.Int64
	served     sync.Once
}
type Set struct {
	writer *pgxpool.Pool
	nodes  []*node
	limit  int64
	turn   atomic.Uint64
	cancel context.CancelFunc
	done   chan struct{}
}

func Environment(ctx context.Context, writer *pgxpool.Pool) (*Set, error) {
	raw := strings.TrimSpace(os.Getenv("DATABASE_REPLICA_URLS"))
	hosts := strings.TrimSpace(os.Getenv("DATABASE_REPLICA_HOSTS"))
	var urls []string
	if hosts != "" {
		if raw != "" {
			return nil, fmt.Errorf("set DATABASE_REPLICA_HOSTS or DATABASE_REPLICA_URLS exclusively")
		}
		primary, e := url.Parse(os.Getenv("DATABASE_URL"))
		if e != nil || primary.Hostname() == "" {
			return nil, fmt.Errorf("reader hosts require a PostgreSQL DATABASE_URL")
		}
		for _, v := range strings.Split(hosts, ",") {
			v = strings.TrimSpace(v)
			if v == "" || strings.ContainsAny(v, "/:@?# \\") {
				return nil, fmt.Errorf("invalid replica hostname")
			}
			u := *primary
			u.Host = v
			if port := primary.Port(); port != "" {
				u.Host = net.JoinHostPort(v, port)
			}
			urls = append(urls, u.String())
		}
	} else if raw != "" {
		if e := json.Unmarshal([]byte(raw), &urls); e != nil {
			return nil, fmt.Errorf("DATABASE_REPLICA_URLS must be a JSON array of database URLs")
		}
	}
	limit := int64(1 << 20)
	if v := os.Getenv("DATABASE_REPLICA_MAX_LAG_BYTES"); v != "" {
		n, e := strconv.ParseInt(v, 10, 64)
		if e != nil || n < 0 {
			return nil, fmt.Errorf("invalid DATABASE_REPLICA_MAX_LAG_BYTES")
		}
		limit = n
	}
	return Open(ctx, writer, urls, limit)
}
func Open(ctx context.Context, writer *pgxpool.Pool, urls []string, maxLag int64) (*Set, error) {
	if len(urls) == 0 {
		return nil, nil
	}
	if len(urls) > 8 || maxLag < 0 {
		return nil, fmt.Errorf("configure at most eight readers with a nonnegative lag allowance")
	}
	s := &Set{writer: writer, limit: maxLag, done: make(chan struct{})}
	seen := map[string]bool{}
	for i, u := range urls {
		if u == "" || seen[u] {
			s.closePools()
			return nil, fmt.Errorf("empty or repeated replica at index %d", i)
		}
		seen[u] = true
		cfg, e := pgxpool.ParseConfig(u)
		if e != nil {
			s.closePools()
			return nil, fmt.Errorf("invalid connection settings for reader %d", i+1)
		}
		cfg.MaxConns = 3
		cfg.MinConns = 0
		cfg.ConnConfig.ConnectTimeout = time.Second
		cfg.ConnConfig.RuntimeParams["default_transaction_read_only"] = "on"
		cfg.ConnConfig.RuntimeParams["application_name"] = fmt.Sprintf("rentsay-api-reader-%d", i+1)
		p, e := pgxpool.NewWithConfig(ctx, cfg)
		if e != nil {
			s.closePools()
			return nil, fmt.Errorf("cannot initialize reader %d", i+1)
		}
		s.nodes = append(s.nodes, &node{pool: p})
	}
	var monitor context.Context
	monitor, s.cancel = context.WithCancel(ctx)
	go func() {
		defer close(s.done)
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			s.probe(monitor)
			select {
			case <-monitor.Done():
				return
			case <-t.C:
			}
		}
	}()
	return s, nil
}
func (s *Set) closePools() {
	for _, n := range s.nodes {
		n.pool.Close()
	}
}
func (s *Set) Close() {
	if s == nil {
		return
	}
	s.cancel()
	<-s.done
	s.closePools()
}
func (s *Set) Pools() []*pgxpool.Pool {
	if s == nil {
		return nil
	}
	out := make([]*pgxpool.Pool, len(s.nodes))
	for i, n := range s.nodes {
		out[i] = n.pool
	}
	return out
}
func (s *Set) Pick() int {
	if s == nil {
		return -1
	}
	now := time.Now().UnixNano()
	start := int((s.turn.Add(1) - 1) % uint64(len(s.nodes)))
	for i := range s.nodes {
		k := (start + i) % len(s.nodes)
		n := s.nodes[k]
		if n.checked.Load() > now-int64(freshness) && n.quarantine.Load() < now {
			return k
		}
	}
	return -1
}
func (s *Set) Reject(i int) { s.nodes[i].quarantine.Store(time.Now().Add(freshness).UnixNano()) }
func (s *Set) Served(i int) {
	s.nodes[i].served.Do(func() { slog.Info("Postgres read replica served public traffic", "reader", i+1) })
}
func (s *Set) probe(parent context.Context) {
	ctx, cancel := context.WithTimeout(parent, 1500*time.Millisecond)
	defer cancel()
	var system, db, lsn string
	var timeline int
	var writer bool
	e := s.writer.QueryRow(ctx, `SELECT c.system_identifier::text,current_database(),k.timeline_id,pg_current_wal_flush_lsn()::text,NOT pg_is_in_recovery() FROM pg_control_system() c,pg_control_checkpoint() k`).Scan(&system, &db, &timeline, &lsn, &writer)
	if e != nil || !writer {
		for _, n := range s.nodes {
			n.checked.Store(0)
		}
		return
	}
	var wg sync.WaitGroup
	for i, n := range s.nodes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			var ok bool
			e := n.pool.QueryRow(ctx, `SELECT pg_is_in_recovery() AND NOT pg_is_wal_replay_paused() AND current_setting('transaction_read_only')='on'
  AND c.system_identifier::text=$1 AND current_database()=$2 AND k.timeline_id=$3
  AND coalesce(pg_wal_lsn_diff($4::pg_lsn,pg_last_wal_replay_lsn()) <= $5,false) FROM pg_control_system() c,pg_control_checkpoint() k`, system, db, timeline, lsn, s.limit).Scan(&ok)
			if e == nil && ok {
				if n.checked.Swap(time.Now().UnixNano()) == 0 {
					slog.Info("Postgres read replica eligible", "reader", i+1)
				}
			} else if n.checked.Swap(0) != 0 {
				slog.Warn("Postgres read replica ineligible", "reader", i+1)
			}
		}()
	}
	wg.Wait()
}
