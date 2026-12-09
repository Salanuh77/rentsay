package partnerlistings

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/Salanuh77/landlord-atlas/internal/provider"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Result struct {
	Pages, Events int
	More          bool
}

func configure(ctx context.Context, p *pgxpool.Pool, c Config) (string, string, error) {
	tx, err := p.Begin(ctx)
	if err != nil {
		return "", "", err
	}
	defer tx.Rollback(ctx)
	source, err := provider.PrepareGraphQLSource(ctx, tx, c.License)
	if err != nil {
		return "", "", err
	}
	cursor, err := registerAgreement(ctx, tx, c, source, c.Endpoint)
	if err != nil {
		return "", "", err
	}
	return source, cursor, tx.Commit(ctx)
}

func registerAgreement(ctx context.Context, tx pgx.Tx, c Config, source, identity string) (string, error) {
	fingerprint := sha256.Sum256([]byte(identity))
	var cursor string
	err := tx.QueryRow(ctx, `INSERT INTO partner_listing_agreements(source_id,endpoint_hash,listing_host,display_until,fields,active)
 VALUES($1,$2,$3,$4,$5,true) ON CONFLICT(source_id) DO UPDATE SET display_until=excluded.display_until,fields=excluded.fields
 WHERE partner_listing_agreements.active AND partner_listing_agreements.endpoint_hash=excluded.endpoint_hash AND partner_listing_agreements.listing_host=excluded.listing_host RETURNING checkpoint`, source, fingerprint[:], c.ListingHost, c.DisplayUntil, c.Fields).Scan(&cursor)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", errors.New("partner source revoked or upstream identity changed; a new agreement ID is required")
	}
	if err != nil {
		return "", err
	}
	if c.Fields&Rent == 0 {
		if _, err = tx.Exec(ctx, `UPDATE rental_listings SET monthly_usd_cents=NULL WHERE source_id=$1 AND monthly_usd_cents IS NOT NULL`, source); err != nil {
			return "", err
		}
	}
	if c.Fields&UnitLabel == 0 || c.Fields&Layout == 0 {
		_, err = tx.Exec(ctx, `UPDATE rental_units SET label=CASE WHEN $2 THEN label END,bedrooms=CASE WHEN $3 THEN bedrooms END,bathrooms=CASE WHEN $3 THEN bathrooms END WHERE source_id=$1 AND ((NOT $2 AND label IS NOT NULL) OR (NOT $3 AND (bedrooms IS NOT NULL OR bathrooms IS NOT NULL)))`, source, c.Fields&UnitLabel != 0, c.Fields&Layout != 0)
		if err != nil {
			return "", err
		}
	}
	return cursor, nil
}

func Pull(ctx context.Context, p *pgxpool.Pool, client *http.Client, c Config, pageBudget int) (Result, error) {
	var result Result
	if err := c.validate(); err != nil {
		return result, err
	}
	if pageBudget < 1 || pageBudget > 100 {
		return result, errors.New("partner page budget must be between 1 and 100")
	}
	source, cursor, err := configure(ctx, p, c)
	if err != nil {
		return result, err
	}
	seen := map[string]bool{cursor: true}
	for result.Pages < pageBudget {
		batch, err := c.read(ctx, client, cursor)
		if err != nil {
			return result, err
		}
		if len(batch.Nodes) == 0 && (batch.PageInfo.EndCursor == "" || batch.PageInfo.EndCursor == cursor) {
			result.More = false
			return result, nil
		}
		next := batch.PageInfo.EndCursor
		if seen[next] {
			return result, errors.New("partner cursor cycle")
		}
		if err = commitPage(ctx, p, c, source, cursor, next, batch.Nodes); err != nil {
			return result, err
		}
		result.Pages++
		result.Events += len(batch.Nodes)
		result.More = *batch.PageInfo.HasNextPage
		if !result.More {
			return result, nil
		}
		cursor = next
		seen[cursor] = true
	}
	return result, nil
}

func commitPage(ctx context.Context, p *pgxpool.Pool, c Config, source, cursor, next string, events []event) error {
	tx, err := p.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	if err = applyEvents(ctx, tx, c, source, cursor, next, events); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func applyEvents(ctx context.Context, tx pgx.Tx, c Config, source, cursor, next string, events []event) error {
	var allowed bool
	err := tx.QueryRow(ctx, `SELECT active AND display_until>now() AND checkpoint=$2 AND fields=$3 FROM partner_listing_agreements WHERE source_id=$1 FOR UPDATE`, source, cursor, c.Fields).Scan(&allowed)
	if err != nil {
		return err
	}
	if !allowed {
		return errors.New("partner rights or checkpoint changed; restart the pull")
	}
	for _, e := range events {
		if err = c.validateEvent(&e); err != nil {
			return err
		}
		revision, err := tx.Exec(ctx, `INSERT INTO partner_listing_versions VALUES($1,$2,$3) ON CONFLICT(source_id,external_id) DO UPDATE SET updated_at=excluded.updated_at WHERE partner_listing_versions.updated_at<excluded.updated_at`, source, e.ID, e.UpdatedAt)
		if err != nil {
			return err
		}
		if revision.RowsAffected() == 0 {
			continue
		}
		if e.Status == "WITHDRAWN" {
			if _, err = tx.Exec(ctx, `UPDATE rental_listings SET withdrawn_at=$3 WHERE source_id=$1 AND external_id=$2`, source, e.ID, e.UpdatedAt); err != nil {
				return err
			}
			continue
		}
		var propertyID int64
		err = tx.QueryRow(ctx, `SELECT id FROM properties WHERE identity_key=$1 AND state=$2`, e.PropertyKey, c.License.State).Scan(&propertyID)
		if errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("unknown or out-of-state property key on listing %q", e.ID)
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `INSERT INTO rental_units(source_id,property_id,external_id,label,bedrooms,bathrooms,updated_at,unit_ref)
  VALUES($1,$2,$3,$4,$5,$6,$7,$1||':'||$3) ON CONFLICT(source_id,property_id,external_id) DO UPDATE SET label=excluded.label,bedrooms=excluded.bedrooms,bathrooms=excluded.bathrooms,updated_at=excluded.updated_at WHERE rental_units.updated_at<=excluded.updated_at`, source, propertyID, e.UnitID, e.UnitLabel, e.Bedrooms, e.Bathrooms, e.UpdatedAt)
		if err != nil {
			return err
		}
		expires, _ := time.Parse(time.DateOnly, e.ExpiresOn)
		tag, err := tx.Exec(ctx, `INSERT INTO rental_listings(source_id,external_id,property_id,url,expires,unit_id,monthly_usd_cents)
  SELECT $1,$2,$3,$4,$5,u.id,$6 FROM rental_units u WHERE u.source_id=$1 AND u.property_id=$3 AND u.external_id=$7
  ON CONFLICT(source_id,external_id) DO UPDATE SET url=excluded.url,expires=excluded.expires,monthly_usd_cents=excluded.monthly_usd_cents,withdrawn_at=NULL
  WHERE rental_listings.unit_id=excluded.unit_id AND rental_listings.property_id=excluded.property_id`, source, e.ID, propertyID, e.ListingURL, expires, e.MonthlyRentCents, e.UnitID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errors.New("an existing listing ID cannot move to another rental unit")
		}
	}
	_, err = tx.Exec(ctx, `UPDATE partner_listing_agreements SET checkpoint=$2 WHERE source_id=$1`, source, next)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `UPDATE sources SET last_success=now(),checked=current_date,imported=(SELECT count(*) FROM rental_listings WHERE source_id=$1 AND withdrawn_at IS NULL AND expires>=current_date) WHERE id=$1`, source)
	if err != nil {
		return err
	}
	return nil
}

// Revoke disables publication and removes the stored listings, units and upstream cursors.
func Revoke(ctx context.Context, p *pgxpool.Pool, state, id string) error {
	if !keyPattern.MatchString(id) || len(state) != 2 {
		return errors.New("invalid partner scope")
	}
	return revokeSource(ctx, p, "partner-graphql/"+state+"/"+id)
}

func revokeSource(ctx context.Context, p *pgxpool.Pool, source string) error {
	tx, err := p.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	tag, err := tx.Exec(ctx, `UPDATE partner_listing_agreements SET active=false,checkpoint='' WHERE source_id=$1`, source)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("unknown partner agreement")
	}
	for _, sql := range []string{`DELETE FROM rental_listings WHERE source_id=$1`, `DELETE FROM rental_units WHERE source_id=$1`, `DELETE FROM partner_listing_versions WHERE source_id=$1`, `UPDATE sources SET imported=0 WHERE id=$1`} {
		if _, err = tx.Exec(ctx, sql, source); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}
