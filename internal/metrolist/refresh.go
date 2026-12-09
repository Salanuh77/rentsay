package metrolist

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Result struct {
	Skipped                      bool
	Eligible, Published, Matched int
}

// A single MA property must match the entire published street and city.
// Compare against Boston-local calendar dates even on a UTC database host.
const insertMatches = `WITH inputs AS (
  SELECT id,street display_address,city display_city,metrolist_street(street) street,upper(btrim(city)) city,
         kind,url,listed_on,deadline,units,income_restricted
  FROM jsonb_to_recordset($1::jsonb) AS raw(id text,street text,city text,kind text,url text,listed_on date,deadline date,units jsonb,income_restricted boolean)
  WHERE listed_on <= (now() AT TIME ZONE 'America/New_York')::date
    AND (deadline IS NULL OR deadline >= (now() AT TIME ZONE 'America/New_York')::date)
), inserted AS (
INSERT INTO metrolist_opportunities (id,property_id,street,city,kind,url,listed_on,deadline,units,display_address,display_city,income_restricted)
SELECT i.id,matched.property_id,i.street,i.city,i.kind,i.url,i.listed_on,i.deadline,i.units,i.display_address,i.display_city,i.income_restricted
FROM inputs i LEFT JOIN LATERAL (
    SELECT min(p.id) property_id FROM properties p WHERE p.state='MA'
        AND upper(btrim(p.city))=i.city AND metrolist_street(p.address)=i.street
    HAVING count(*)=1
) matched ON true
RETURNING property_id
)
SELECT count(*),count(property_id) FROM inserted`

// Refresh coordinates manual imports and multiple worker replicas with one row lock.
func Refresh(ctx context.Context, pool *pgxpool.Pool, force bool) (Result, error) {
	return refresh(ctx, pool, force, fetch)
}

func refresh(ctx context.Context, pool *pgxpool.Pool, force bool, load func(context.Context) ([]opportunity, error)) (Result, error) {
	var result Result
	tx, err := pool.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer tx.Rollback(ctx)
	var due bool
	err = tx.QueryRow(ctx, `SELECT next_due<=now() FROM metrolist_refresh WHERE singleton FOR UPDATE SKIP LOCKED`).Scan(&due)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !due && !force) {
		return Result{Skipped: true}, nil
	}
	if err != nil {
		return result, err
	}
	rows, err := load(ctx)
	if err != nil {
		// Preserve the previous complete snapshot and bound retries across replicas.
		if _, e := tx.Exec(ctx, `UPDATE metrolist_refresh SET next_due=now()+interval '1 hour'`); e != nil {
			return result, errors.Join(err, e)
		}
		return result, errors.Join(err, tx.Commit(ctx))
	}
	result.Eligible = len(rows)
	data, err := json.Marshal(rows)
	if err != nil {
		return result, err
	}
	if _, err = tx.Exec(ctx, `DELETE FROM metrolist_opportunities`); err != nil {
		return result, err
	}
	if err = tx.QueryRow(ctx, insertMatches, data).Scan(&result.Published, &result.Matched); err != nil {
		return result, err
	}
	if _, err = tx.Exec(ctx, `UPDATE metrolist_refresh SET next_due=now()+interval '6 hours'`); err != nil {
		return result, err
	}
	return result, tx.Commit(ctx)
}

func Run(ctx context.Context, pool *pgxpool.Pool) {
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	for {
		run, cancel := context.WithTimeout(ctx, time.Minute)
		result, err := Refresh(run, pool, false)
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Printf("Metrolist refresh: %v", err)
		}
		if err == nil && !result.Skipped {
			log.Printf("Metrolist refresh: %+v", result)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
