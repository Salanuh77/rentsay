package shaamenities

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"log"
	"net/http"
	"strings"
	"time"
)

// Refresh publishes all four independently address-matched properties in one transaction.
func Refresh(ctx context.Context, pool *pgxpool.Pool, client *http.Client, base string, force bool) (int, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	var due bool
	if err = tx.QueryRow(ctx, `SELECT pg_try_advisory_xact_lock(7400923) AND ($1 OR NOT EXISTS(SELECT FROM property_amenity_refreshes WHERE source_key='seattle-sha' AND checked_at>now()-interval '7 days'))`, force).Scan(&due); err != nil || !due {
		return 0, err
	}
	snapshots := make([]listing, 0, len(buildings))
	for _, slug := range buildings {
		v, e := fetch(ctx, client, base, slug)
		if e != nil {
			return 0, e
		}
		snapshots = append(snapshots, v)
	}
	if _, err = tx.Exec(ctx, `DELETE FROM property_amenity_facts WHERE source_key='seattle-sha'`); err != nil {
		return 0, err
	}
	count := 0
	for _, s := range snapshots {
		var id *int64
		if err = tx.QueryRow(ctx, `SELECT CASE WHEN count(*)=1 THEN min(id) END FROM properties WHERE state='WA' AND lower(city)='seattle' AND zip=$1 AND lower(trim(address))=lower($2)`, s.zip, s.address).Scan(&id); err != nil {
			return 0, err
		}
		if id == nil {
			continue
		}
		for category, descriptions := range s.facts {
			_, err = tx.Exec(ctx, `INSERT INTO property_amenity_facts(property_id,category,source_key,source_record,detail,source_title,source_url,observed_at) VALUES($1,$2,'seattle-sha',$3,$4,'Seattle Housing Authority',$5,now())`, *id, category, s.slug, strings.Join(descriptions, " · "), Base+s.slug)
			if err != nil {
				return 0, fmt.Errorf("publish Seattle property %s: %w", s.slug, err)
			}
			count++
		}
	}
	if _, err = tx.Exec(ctx, `INSERT INTO property_amenity_refreshes VALUES('seattle-sha',now()) ON CONFLICT(source_key) DO UPDATE SET checked_at=excluded.checked_at`); err != nil {
		return 0, err
	}
	return count, tx.Commit(ctx)
}

func Run(ctx context.Context, p *pgxpool.Pool) {
	timer := time.NewTicker(24 * time.Hour)
	defer timer.Stop()
	for {
		run, cancel := context.WithTimeout(ctx, time.Minute)
		_, err := Refresh(run, p, OfficialClient, Base, false)
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Printf("Seattle housing amenities: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
	}
}
