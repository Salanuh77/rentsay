package ingest

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Salanuh77/landlord-atlas/registry"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"log/slog"
	"math/rand/v2"
	"sync"
	"time"
)

//go:embed apply.sql
var apply string

type Job struct {
	Source, Token, ETag, Modified string
	Cursor, Generation            int64
	Attempts                      int
}
type Worker struct {
	DB      *pgxpool.Pool
	Client  *Client
	Sources map[string]registry.Source
}

func (w Worker) claim(ctx context.Context) (j Job, e error) {
	e = w.DB.QueryRow(ctx, `WITH candidate AS (SELECT j.source_id FROM ingestion_jobs j JOIN sources s ON s.id=j.source_id WHERE s.enabled AND j.status<>'dead' AND j.due<=now() AND (j.lease_until IS NULL OR j.lease_until<now()) ORDER BY s.priority,j.due,j.source_id FOR UPDATE OF j SKIP LOCKED LIMIT 1)
 UPDATE ingestion_jobs j SET token=gen_random_uuid(),status='running',lease_until=now()+interval '3 minutes' FROM candidate c WHERE j.source_id=c.source_id RETURNING j.source_id,j.token::text,j.cursor_id,j.generation,j.attempts,coalesce(j.etag,''),coalesce(j.last_modified,'')`).Scan(&j.Source, &j.Token, &j.Cursor, &j.Generation, &j.Attempts, &j.ETag, &j.Modified)
	return
}
func (w Worker) process(ctx context.Context, j Job) error {
	s, ok := w.Sources[j.Source]
	if !ok {
		return fmt.Errorf("source missing from registry")
	}
	cached, e := w.loadPage(ctx, s, j)
	if e != nil {
		return e
	}
	page := cached.Page
	tx, e := w.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var owned bool
	if e = tx.QueryRow(ctx, "SELECT true FROM ingestion_jobs WHERE source_id=$1 AND token=$2::uuid FOR UPDATE", j.Source, j.Token).Scan(&owned); e != nil {
		return e
	}
	_, e = tx.Exec(ctx, `CREATE TEMP TABLE stage(source text,external text,property text,identity_key text,name text,address text,city text,state text,zip text,role text,kind text,lat float8,lon float8,hash text,generation bigint,registration text,expires text) ON COMMIT DROP`)
	if e != nil {
		return e
	}
	_, e = tx.CopyFrom(ctx, pgx.Identifier{"stage"}, []string{"source", "external", "property", "identity_key", "name", "address", "city", "state", "zip", "role", "kind", "lat", "lon", "hash", "generation", "registration", "expires"}, pgx.CopyFromSlice(len(page.Rows), func(i int) ([]any, error) {
		r := page.Rows[i]
		return []any{j.Source, r.External, r.Property, r.Identity, r.Name, r.Address, r.City, r.State, r.Zip, r.Role, r.Kind, r.Lat, r.Lon, r.Hash(), j.Generation, r.Registration, r.Expires}, nil
	}))
	if e != nil {
		return e
	}
	var conflicting bool
	if e = tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM stage s JOIN source_records r ON r.source_id=s.source AND r.external_id=s.external WHERE r.seen_run=s.generation AND r.hash<>s.hash)`).Scan(&conflicting); e != nil {
		return e
	}
	if conflicting {
		return fmt.Errorf("conflicting upstream identity on separate pages of the same scan")
	}
	// Rows with identical public fields only need their presence recorded.
	if _, e = tx.Exec(ctx, `WITH identical AS (UPDATE source_records r SET seen_run=s.generation FROM stage s WHERE r.source_id=s.source AND r.external_id=s.external AND r.hash=s.hash RETURNING r.source_id,r.external_id) DELETE FROM stage s USING identical i WHERE s.source=i.source_id AND s.external=i.external_id`); e != nil {
		return e
	}
	if _, e = tx.Exec(ctx, apply); e != nil {
		return e
	}
	if cached.ETag != "" || cached.Modified != "" {
		blob, err := json.Marshal(page)
		if err != nil {
			return err
		}
		_, e = tx.Exec(ctx, `INSERT INTO ingestion_pages(source_id,cursor_id,mapping,etag,last_modified,page,seen_run) VALUES($1,$2,$3,$4,$5,$6,$7) ON CONFLICT(source_id,cursor_id) DO UPDATE SET mapping=excluded.mapping,etag=excluded.etag,last_modified=excluded.last_modified,page=excluded.page,seen_run=excluded.seen_run`, j.Source, j.Cursor, cached.Mapping, cached.ETag, cached.Modified, blob, j.Generation)
		if e != nil {
			return e
		}
	}
	if page.Done {
		if _, e = tx.Exec(ctx, "DELETE FROM ingestion_pages WHERE source_id=$1 AND seen_run<>$2", j.Source, j.Generation); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, `UPDATE relationships r SET withdrawn_at=now() WHERE r.source_id=$1 AND r.withdrawn_at IS NULL AND NOT EXISTS(SELECT FROM source_records x WHERE x.source_id=r.source_id AND x.external_id=r.external_id AND x.seen_run=$2)`, j.Source, j.Generation); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, "DELETE FROM source_records WHERE source_id=$1 AND seen_run<>$2", j.Source, j.Generation); e != nil {
			return e
		}
		if _, e = tx.Exec(ctx, "UPDATE sources SET last_success=now(),imported=(SELECT count(*) FROM source_records WHERE source_id=$1) WHERE id=$1", j.Source); e != nil {
			return e
		}
	}
	_, e = tx.Exec(ctx, `UPDATE ingestion_jobs SET cursor_id=$2,generation=generation+CASE WHEN $3 THEN 1 ELSE 0 END,status='ready',due=now()+CASE WHEN $3 THEN interval '7 days' ELSE interval '0' END,lease_until=NULL,token=NULL,attempts=0,error=NULL,etag=$4,last_modified=$5 WHERE source_id=$1`, j.Source, func() int64 {
		if page.Done {
			return 0
		}
		return page.Cursor
	}(), page.Done, j.ETag, j.Modified)
	if e != nil {
		return e
	}
	return tx.Commit(ctx)
}
func (w Worker) Run(ctx context.Context, n int) {
	jobs := make(chan Job)
	var workers sync.WaitGroup
	for range n {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for j := range jobs {
				e := w.process(ctx, j)
				if e != nil && ctx.Err() == nil {
					seconds := (1<<min(j.Attempts, 8))*15 + rand.IntN(12)
					_, failure := w.DB.Exec(ctx, `UPDATE ingestion_jobs SET attempts=attempts+1,status=CASE WHEN attempts>=5 THEN 'dead' ELSE 'ready' END,lease_until=NULL,token=NULL,error=$3,due=now()+make_interval(secs=>$4) WHERE source_id=$1 AND token=$2::uuid`, j.Source, j.Token, e.Error(), seconds)
					slog.Error("ingestion failed", "source", j.Source, "error", e, "record_failure", failure)
				}
			}
		}()
	}
	defer func() { close(jobs); workers.Wait() }()
	for ctx.Err() == nil {
		j, e := w.claim(ctx)
		if e != nil {
			if !errors.Is(e, pgx.ErrNoRows) && ctx.Err() == nil {
				slog.Error("claim job", "error", e)
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
			}
			continue
		}
		select {
		case jobs <- j:
		case <-ctx.Done():
			return
		}
	}
}
