package boston

import (
	"context"
	_ "embed"
	"fmt"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

//go:embed resolve.sql
var resolve string

type Result struct {
	Upstream, Addresses, Reused, Located int
	Changed                              bool
}

func Import(ctx context.Context, p *pgxpool.Pool, c Client, force bool) (Result, error) {
	tx, e := p.Begin(ctx)
	if e != nil {
		return Result{}, e
	}
	defer tx.Rollback(ctx)
	var fresh, held bool
	if e = tx.QueryRow(ctx, "SELECT pg_try_advisory_xact_lock(hashtextextended($1,0)), EXISTS(SELECT FROM sources WHERE id=$1 AND checked>=current_date)", SourceID).Scan(&held, &fresh); e != nil || !held || fresh && !force {
		return Result{}, e
	}
	rel, e := c.Release(ctx)
	if e != nil {
		return Result{}, e
	}
	sourceURL := PackageURL + "/resource/" + rel.ID
	var same bool
	if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM sources WHERE id=$1 AND url=$2 AND publisher_modified=$3)", SourceID, sourceURL, rel.Modified).Scan(&same); e != nil {
		return Result{}, e
	}
	if same && !force {
		if _, e = tx.Exec(ctx, "UPDATE sources SET checked=current_date,last_success=now() WHERE id=$1", SourceID); e != nil {
			return Result{}, e
		}
		return Result{}, tx.Commit(ctx)
	}
	s, e := c.Fetch(ctx, rel)
	if e != nil {
		return Result{}, e
	}
	if e = c.Shapes(ctx, &s); e != nil {
		return Result{}, fmt.Errorf("matching FY%d Boston parcel geometry: %w", rel.Year, e)
	}
	// Detect a republished roll while paging, before changing live links.
	after, e := c.Release(ctx)
	if e != nil {
		return Result{}, e
	}
	if after != rel {
		return Result{}, fmt.Errorf("Boston assessment release changed during download")
	}
	result, e := save(ctx, tx, s)
	if e != nil {
		return Result{}, e
	}
	return result, tx.Commit(ctx)
}

func save(ctx context.Context, tx pgx.Tx, s Snapshot) (Result, error) {
	r := Result{Upstream: s.Total, Changed: true}
	_, e := tx.Exec(ctx, `INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority)
 VALUES($1,'MA','boston-assessment',$2,$3,$4,$5,true,$6,current_date,8)
 ON CONFLICT(id) DO UPDATE SET title=excluded.title,url=excluded.url,publisher_modified=excluded.publisher_modified,upstream_count=excluded.upstream_count,checked=current_date`, SourceID, fmt.Sprintf("City of Boston FY%d apartment parcel assessments", s.Release.Year), PackageURL+"/resource/"+s.Release.ID, Terms, s.Total, s.Release.Modified)
	if e != nil {
		return r, e
	}
	_, e = tx.Exec(ctx, `CREATE TEMP TABLE boston_in(pid text PRIMARY KEY,address text,postal_city text,zip text,owner_name text,owner_key text,shape text) ON COMMIT DROP`)
	if e != nil {
		return r, e
	}
	_, e = tx.CopyFrom(ctx, pgx.Identifier{"boston_in"}, []string{"pid", "address", "postal_city", "zip", "owner_name", "owner_key", "shape"}, pgx.CopyFromSlice(len(s.Records), func(i int) ([]any, error) {
		v := s.Records[i]
		return []any{v.PID, v.Address, v.City, v.ZIP, v.Owner, v.OwnerKey, v.Shape}, nil
	}))
	if e != nil {
		return r, e
	}
	if _, e = tx.Exec(ctx, resolve); e != nil {
		return r, e
	}
	if e = tx.QueryRow(ctx, `SELECT count(*),count(*) FILTER(WHERE p.identity_key NOT LIKE 'boston:parcel:%'),count(p.point) FROM boston_resolved x JOIN properties p ON p.id=x.property_id`).Scan(&r.Addresses, &r.Reused, &r.Located); e != nil {
		return r, e
	}
	_, e = tx.Exec(ctx, "UPDATE sources SET imported=$2,last_success=now() WHERE id=$1", SourceID, r.Addresses)
	return r, e
}

func Run(ctx context.Context, p *pgxpool.Pool) {
	t := time.NewTicker(6 * time.Hour)
	defer t.Stop()
	for {
		run, stop := context.WithTimeout(ctx, 10*time.Minute)
		r, e := Import(run, p, Official(), false)
		stop()
		if e != nil && ctx.Err() == nil {
			log.Printf("Boston apartment assessments: %v", e)
		} else if r.Changed {
			log.Printf("Boston apartment assessments: %d source records, %d identified parcels, %d reused, %d located", r.Upstream, r.Addresses, r.Reused, r.Located)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
