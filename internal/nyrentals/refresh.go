package nyrentals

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
	Skipped                       bool
	Lotteries, Published, Matched int
}

const insertSQL = `WITH inserted AS (
 INSERT INTO ny_rental_opportunities(id,property_id,address,city,zip,deadline,units,income_restricted)
 SELECT n.id,matched.id,n.address,n.city,n.zip,n.deadline,n.units,n.income_restricted
 FROM jsonb_to_recordset($1::jsonb) n(id text,address text,city text,zip text,deadline date,units jsonb,income_restricted boolean)
 LEFT JOIN LATERAL (
  SELECT min(p.id) id FROM properties p WHERE p.state='NY' AND p.zip=n.zip
   AND ny_rental_street(p.address)=ny_rental_street(n.address)
  HAVING count(*)=1
 ) matched ON true
 WHERE n.deadline>=(now() AT TIME ZONE 'America/New_York')::date
 RETURNING id,property_id
)
SELECT count(DISTINCT split_part(id,':',2)),count(*),count(property_id) FROM inserted`

func Refresh(ctx context.Context, p *pgxpool.Pool, force bool) (Result, error) {
	return refresh(ctx, p, force, fetch)
}

// Network reads hold no pool connection. A crashed worker loses the lease
// after seven minutes and cannot overwrite a newer worker's publication.
func refresh(ctx context.Context, p *pgxpool.Pool, force bool, loader func(context.Context) ([]opportunity, error)) (Result, error) {
	var lease time.Time
	var result Result
	err := p.QueryRow(ctx, `UPDATE ny_rental_refresh SET lease_until=now()+interval '7 minutes'
 WHERE singleton AND (lease_until IS NULL OR lease_until<=now()) AND ($1 OR next_due<=now()) RETURNING lease_until`, force).Scan(&lease)
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{Skipped: true}, nil
	}
	if err != nil {
		return result, err
	}
	rows, err := loader(ctx)
	if err != nil {
		_, releaseErr := p.Exec(ctx, `UPDATE ny_rental_refresh SET lease_until=NULL,next_due=now()+interval '1 hour' WHERE lease_until=$1`, lease)
		return result, errors.Join(err, releaseErr)
	}
	raw, err := json.Marshal(rows)
	if err != nil {
		return result, err
	}
	tx, err := p.Begin(ctx)
	if err != nil {
		return result, err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE ny_rental_refresh SET lease_until=NULL,next_due=now()+interval '6 hours' WHERE lease_until=$1 AND lease_until>now()`, lease)
	if err != nil {
		return result, err
	}
	if tag.RowsAffected() != 1 {
		return result, errors.New("Housing Connect refresh lease expired")
	}
	if _, err = tx.Exec(ctx, `DELETE FROM ny_rental_opportunities`); err != nil {
		return result, err
	}
	if err = tx.QueryRow(ctx, insertSQL, raw).Scan(&result.Lotteries, &result.Published, &result.Matched); err != nil {
		return result, err
	}
	return result, tx.Commit(ctx)
}

func Run(ctx context.Context, p *pgxpool.Pool) {
	ticker := time.NewTicker(15 * time.Minute)
	defer ticker.Stop()
	for {
		run, cancel := context.WithTimeout(ctx, 6*time.Minute)
		result, err := Refresh(run, p, false)
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Printf("NYC Housing Connect refresh: %v", err)
		}
		if err == nil && !result.Skipped {
			log.Printf("NYC Housing Connect refresh: %+v", result)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
