package usdard

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed resolve.sql
var resolve string

type Result struct {
	Upstream, Supported, Published, Reused, Located, Managers, States int
	Changed                                                           bool
}

func Import(ctx context.Context, p *pgxpool.Pool, c Client, force bool) (Result, error) {
	tx, e := p.Begin(ctx)
	if e != nil {
		return Result{}, e
	}
	defer tx.Rollback(ctx)
	var locked, today, hasFacts bool
	if e = tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(hashtextextended($1,0)),EXISTS(SELECT FROM sources WHERE feed=$1 AND checked>=current_date),EXISTS(SELECT FROM usda_project_facts)`, Feed).Scan(&locked, &today, &hasFacts); e != nil || !locked || today && hasFacts && !force {
		return Result{}, e
	}
	rel, e := c.Release(ctx)
	if e != nil {
		return Result{}, e
	}
	// A dated release is immutable unless staff explicitly rechecks with -force.
	var prev *time.Time
	var size int
	if e = tx.QueryRow(ctx, "SELECT max(publisher_modified),coalesce(sum(upstream_count),0) FROM sources WHERE feed=$1", Feed).Scan(&prev, &size); e != nil {
		return Result{}, e
	}
	if prev != nil && rel.Date.Before(*prev) {
		return Result{}, fmt.Errorf("USDA index advertises an older release")
	}
	if prev != nil && rel.Date.Equal(*prev) && hasFacts && !force {
		_, e = tx.Exec(ctx, "UPDATE sources SET checked=current_date,last_success=now() WHERE feed=$1", Feed)
		if e != nil {
			return Result{}, e
		}
		return Result{}, tx.Commit(ctx)
	}
	s, e := c.Fetch(ctx, rel)
	if e != nil {
		return Result{}, e
	}
	if size > 0 && s.Total*4 < size*3 {
		return Result{}, fmt.Errorf("USDA national active-project snapshot unexpectedly fell from %d to %d", size, s.Total)
	}
	r, e := save(ctx, tx, s)
	if e != nil {
		return r, e
	}
	return r, tx.Commit(ctx)
}

func save(ctx context.Context, tx pgx.Tx, s Snapshot) (Result, error) {
	r := Result{Upstream: s.Total, Changed: true}
	for _, state := range strings.Fields(states) {
		count := s.Counts[state]
		r.Supported += count
		_, e := tx.Exec(ctx, `INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority)
 VALUES($1,$2,$3,'USDA Rural Development active rental housing projects',$4,$5,$6,true,$7,current_date,8)
 ON CONFLICT(id) DO UPDATE SET url=excluded.url,publisher_modified=excluded.publisher_modified,upstream_count=excluded.upstream_count,checked=current_date`, state+"/"+Feed, state, Feed, s.Release.URL, Index, count, s.Release.Date)
		if e != nil {
			return r, e
		}
	}
	_, e := tx.Exec(ctx, `CREATE TEMP TABLE usda_in(project text PRIMARY KEY,state text,address text,city text,zip text,manager text,manager_key text,kind text,lat double precision,lon double precision,project_name text,total_units integer,vacant_units integer,unit_mix jsonb,report_date date) ON COMMIT DROP`)
	if e != nil {
		return r, e
	}
	_, e = tx.CopyFrom(ctx, pgx.Identifier{"usda_in"}, []string{"project", "state", "address", "city", "zip", "manager", "manager_key", "kind", "lat", "lon", "project_name", "total_units", "vacant_units", "unit_mix", "report_date"}, pgx.CopyFromSlice(len(s.Records), func(i int) ([]any, error) {
		v := s.Records[i]
		return []any{v.ID, v.State, v.Address, v.City, v.ZIP, v.Manager, v.Identity, v.Kind, v.Lat, v.Lon, v.ProjectName, v.TotalUnits, v.VacantUnits, v.Mix, s.Release.Date}, nil
	}))
	if e != nil {
		return r, e
	}
	if _, e = tx.Exec(ctx, resolve); e != nil {
		return r, e
	}
	e = tx.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE p.identity_key NOT LIKE 'usda-rd:project:%'),count(p.point),count(*) FILTER(WHERE x.manager_key<>''),count(DISTINCT x.state) FROM usda_resolved x JOIN properties p ON p.id=x.property_id`).Scan(&r.Published, &r.Reused, &r.Located, &r.Managers, &r.States)
	return r, e
}
func Run(ctx context.Context, p *pgxpool.Pool) {
	t := time.NewTicker(6 * time.Hour)
	defer t.Stop()
	for {
		run, cancel := context.WithTimeout(ctx, 10*time.Minute)
		r, e := Import(run, p, Official(), false)
		cancel()
		if e != nil && ctx.Err() == nil {
			log.Printf("USDA active rental projects: %v", e)
		} else if r.Changed {
			log.Printf("USDA active rental projects: %+v", r)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
