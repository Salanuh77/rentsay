package municipal

import (
	"context"
	"fmt"
	"github.com/Salanuh77/landlord-atlas/internal/provider"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const licenseSource = "MN/minneapolis-licenses"

var license = provider.License{ID: "minneapolis-housing-violations", State: "MN", Title: "Minneapolis housing rental inspection violations", URL: Layer, Terms: Item}

// Save reconciles this source's processed-date window only. Unknown or ambiguous rental locations stay unpublished.
func Save(ctx context.Context, p *pgxpool.Pool, s Snapshot) (Result, error) {
	tx, e := p.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead})
	if e != nil {
		return Result{}, e
	}
	defer tx.Rollback(ctx)
	source, e := provider.PrepareSource(ctx, tx, license)
	if e != nil {
		return Result{}, e
	}
	var ready bool
	e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM sources WHERE id=$1 AND last_success IS NOT NULL AND imported>0)", licenseSource).Scan(&ready)
	if e != nil {
		return Result{}, e
	}
	if !ready {
		return Result{}, fmt.Errorf("complete an active Minneapolis rental license import first")
	}
	var obsolete bool
	if e = tx.QueryRow(ctx, "SELECT last_success IS NOT NULL AND publisher_modified>$2 FROM sources WHERE id=$1", source, s.Modified).Scan(&obsolete); e != nil {
		return Result{}, e
	}
	if obsolete {
		return Result{}, fmt.Errorf("already imported a newer publisher version")
	}
	_, e = tx.Exec(ctx, `CREATE TEMP TABLE violation_input(external text PRIMARY KEY,address text NOT NULL,case_id bigint,code text,status text,case_status text,processed text,resolved text) ON COMMIT DROP`)
	if e != nil {
		return Result{}, e
	}
	_, e = tx.CopyFrom(ctx, pgx.Identifier{"violation_input"}, []string{"external", "address", "case_id", "code", "status", "case_status", "processed", "resolved"}, pgx.CopyFromSlice(len(s.Observations), func(i int) ([]any, error) {
		v := s.Observations[i]
		return []any{v.ID, v.Address, v.Case, v.Code, v.Status, v.CaseStatus, v.Processed, v.Resolved}, nil
	}))
	if e != nil {
		return Result{}, e
	}
	_, e = tx.Exec(ctx, `CREATE TEMP TABLE violation_matches ON COMMIT DROP AS
 WITH candidates AS (SELECT upper(regexp_replace(trim(p.address),'[[:space:]]+',' ','g')) AS address,p.id
 FROM properties p JOIN source_records r ON r.property_id=p.id WHERE r.source_id=$1 AND p.state='MN' AND lower(trim(p.city))='minneapolis')
 SELECT a.address,count(DISTINCT c.id) AS matches,min(c.id) AS property_id
 FROM (SELECT DISTINCT address FROM violation_input) a LEFT JOIN candidates c ON c.address=a.address GROUP BY a.address`, licenseSource)
	if e != nil {
		return Result{}, e
	}
	result := s.Result
	if e = tx.QueryRow(ctx, `SELECT count(*) FILTER(WHERE m.matches=0),count(*) FILTER(WHERE m.matches>1),count(*) FILTER(WHERE m.matches=1)
 FROM violation_input v JOIN violation_matches m USING(address)`).Scan(&result.Unmatched, &result.Ambiguous, &result.Imported); e != nil {
		return Result{}, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO housing_violations(source_id,external_id,property_id,description,processed_on,resolved_on,source_status,case_status,source_case_id,violation_code,source_updated_at)
 SELECT $1,v.external,m.property_id,'Housing rental inspection code '||v.code,v.processed::date,v.resolved::date,nullif(v.status,''),nullif(v.case_status,''),v.case_id,v.code,$2
 FROM violation_input v JOIN violation_matches m USING(address) WHERE m.matches=1
 ON CONFLICT(source_id,external_id) DO UPDATE SET property_id=excluded.property_id,description=excluded.description,processed_on=excluded.processed_on,resolved_on=excluded.resolved_on,source_status=excluded.source_status,case_status=excluded.case_status,source_updated_at=excluded.source_updated_at`, source, s.Modified)
	if e != nil {
		return Result{}, e
	}
	_, e = tx.Exec(ctx, `DELETE FROM housing_violations old WHERE source_id=$1 AND processed_on>=$2::date AND processed_on<$3::date
 AND NOT EXISTS(SELECT FROM violation_input i JOIN violation_matches m USING(address) WHERE i.external=old.external_id AND m.matches=1)`, source, s.Window.Start, s.Window.End)
	if e != nil {
		return Result{}, e
	}
	_, e = tx.Exec(ctx, `UPDATE sources SET checked=current_date,last_success=now(),publisher_modified=$2,upstream_count=$3,imported=(SELECT count(*) FROM housing_violations WHERE source_id=$1) WHERE id=$1`, source, s.Modified, s.Total)
	if e != nil {
		return Result{}, e
	}
	return result, tx.Commit(ctx)
}
