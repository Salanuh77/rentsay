package nychpd

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const sourceID = "NY/nyc-hpd-individual-owners"
const sourcePage = "https://www.nyc.gov/site/hpd/about/open-data.page"
const termsPage = "https://data.cityofnewyork.us/stories/s/Terms-of-Use/k9k7-3cje"

// Refresh keeps the previous published version if either city feed changes or fails.
func Refresh(ctx context.Context, p *pgxpool.Pool, c Client, force bool) (int, error) {
	conn, err := p.Acquire(ctx)
	if err != nil {
		return 0, err
	}
	defer conn.Release()
	var held bool
	if err = conn.QueryRow(ctx, "SELECT pg_try_advisory_lock(hashtextextended($1,901))", sourceID).Scan(&held); err != nil || !held {
		return 0, err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		if _, e := conn.Exec(cleanup, "SELECT pg_advisory_unlock(hashtextextended($1,901))", sourceID); e != nil {
			conn.Conn().Close(cleanup)
		}
	}()
	if !force {
		var fresh bool
		if err = conn.QueryRow(ctx, "SELECT EXISTS(SELECT FROM sources WHERE id=$1 AND last_success>now()-interval '1 day')", sourceID).Scan(&fresh); err != nil || fresh {
			return 0, err
		}
	}
	s, err := c.Fetch(ctx, time.Now())
	if err != nil {
		return 0, err
	}
	tx, err := conn.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	if err = save(ctx, tx, s); err != nil {
		return 0, err
	}
	var imported int
	if err = tx.QueryRow(ctx, "SELECT imported FROM sources WHERE id=$1", sourceID).Scan(&imported); err != nil {
		return 0, err
	}
	return imported, tx.Commit(ctx)
}

func save(ctx context.Context, tx pgx.Tx, s Snapshot) error {
	_, err := tx.Exec(ctx, `INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority)
 VALUES($1,'NY','nyc-hpd','NYC HPD individual-owner rental registrations',$2,$3,$4,true,$5,current_date,5)
 ON CONFLICT(id) DO UPDATE SET upstream_count=excluded.upstream_count,publisher_modified=excluded.publisher_modified,checked=current_date`, sourceID, sourcePage, termsPage, s.Total, s.Modified)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `CREATE TEMP TABLE hpd_input(identity_key text NOT NULL,external_id text PRIMARY KEY,building text NOT NULL,name text NOT NULL,address text NOT NULL,city text NOT NULL,zip text NOT NULL,starts text NOT NULL,ends text NOT NULL,bbl bigint) ON COMMIT DROP`)
	if err != nil {
		return err
	}
	_, err = tx.CopyFrom(ctx, pgx.Identifier{"hpd_input"}, []string{"identity_key", "external_id", "building", "name", "address", "city", "zip", "starts", "ends", "bbl"}, pgx.CopyFromSlice(len(s.Entries), func(i int) ([]any, error) {
		r := s.Entries[i]
		return []any{r.Key, r.External, r.Building, r.Name, r.Address, r.City, r.ZIP, r.Start, r.End, r.BBL}, nil
	}))
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO properties(identity_key,address,city,state,zip)
 SELECT DISTINCT ON(building) building,address,city,'NY',zip FROM hpd_input ORDER BY building,starts DESC,external_id
 ON CONFLICT(identity_key) DO UPDATE SET address=excluded.address,city=excluded.city,state=excluded.state,zip=excluded.zip,updated_at=now()
 WHERE (properties.address,properties.city,properties.zip) IS DISTINCT FROM (excluded.address,excluded.city,excluded.zip);
 INSERT INTO landlords(identity_key,name,kind) SELECT DISTINCT identity_key,name,'individual' FROM hpd_input WHERE hpd_discloses_name(name) ORDER BY identity_key
 ON CONFLICT(identity_key) DO UPDATE SET name=excluded.name WHERE landlords.name<>excluded.name;
 CREATE TEMP TABLE hpd_edges ON COMMIT DROP AS SELECT i.external_id,l.id AS landlord_id,p.id AS property_id,i.starts::date AS starts,i.ends::date AS ends FROM hpd_input i JOIN directory_landlords l USING(identity_key) JOIN properties p ON p.identity_key=i.building;
 CREATE UNIQUE INDEX ON hpd_edges(external_id);
 ANALYZE hpd_edges;
 WITH changed AS (
 INSERT INTO nyc_hpd_parcels(property_id,bbl)
 SELECT p.id,CASE WHEN count(DISTINCT i.bbl)=1 THEN min(i.bbl) END FROM hpd_input i JOIN properties p ON p.identity_key=i.building GROUP BY p.id
 ON CONFLICT(property_id) DO UPDATE SET bbl=excluded.bbl,pluto_updated=0,status='pending',checked_at=NULL WHERE nyc_hpd_parcels.bbl IS DISTINCT FROM excluded.bbl
 RETURNING property_id)
 UPDATE properties p SET point=NULL FROM changed c WHERE p.id=c.property_id AND p.point IS NOT NULL;`)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE relationships r SET withdrawn_at=now() WHERE r.source_id=$1 AND r.withdrawn_at IS NULL AND NOT EXISTS(
 SELECT FROM hpd_edges e WHERE e.external_id=r.external_id AND e.landlord_id=r.landlord_id AND e.property_id=r.property_id AND e.starts<=r.effective_to+1)`, sourceID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence,effective_from,effective_to)
 SELECT landlord_id,property_id,$1,external_id,'owner','documented',1,starts,ends FROM hpd_edges
 ON CONFLICT(source_id,external_id,role) WHERE withdrawn_at IS NULL DO UPDATE SET effective_from=least(relationships.effective_from,excluded.effective_from),effective_to=excluded.effective_to
 WHERE (relationships.effective_from,relationships.effective_to) IS DISTINCT FROM (least(relationships.effective_from,excluded.effective_from),excluded.effective_to)`, sourceID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO rental_registrations(source_id,registration,property_id,expires)
 SELECT $1,split_part(i.external_id,'/',1)||'/'||split_part(i.external_id,'/',3),p.id,max(i.ends::date)
 FROM hpd_input i JOIN properties p ON p.identity_key=i.building GROUP BY split_part(i.external_id,'/',1),split_part(i.external_id,'/',3),p.id
 ON CONFLICT(source_id,registration) DO UPDATE SET property_id=excluded.property_id,expires=excluded.expires
 WHERE (rental_registrations.property_id,rental_registrations.expires) IS DISTINCT FROM (excluded.property_id,excluded.expires)`, sourceID)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "UPDATE sources SET imported=(SELECT count(*) FROM hpd_edges),last_success=now() WHERE id=$1", sourceID)
	return err
}

func OfficialClient() Client {
	return Client{Base: PublicHost, HTTP: &http.Client{Timeout: 100 * time.Second}}
}
func Run(ctx context.Context, p *pgxpool.Pool) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for {
		runCtx, cancel := context.WithTimeout(ctx, 30*time.Minute)
		count, err := Refresh(runCtx, p, OfficialClient(), false)
		if err == nil {
			_, err = Coordinates(runCtx, p, OfficialClient())
		}
		cancel()
		if err != nil && ctx.Err() == nil {
			log.Printf("NYC HPD rental owners: %v", err)
		} else if count > 0 {
			log.Printf("Refreshed %d NYC HPD rental owner registrations", count)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func Import(ctx context.Context, p *pgxpool.Pool) error {
	n, err := Refresh(ctx, p, OfficialClient(), true)
	if err != nil {
		return fmt.Errorf("NYC HPD: %w", err)
	}
	log.Printf("Imported %d active individual-owner records (zero if another refresh holds the lease)", n)
	m, err := Coordinates(ctx, p, OfficialClient())
	if err == nil {
		log.Printf("Matched %d refreshed PLUTO parcels", m)
	}
	return err
}
