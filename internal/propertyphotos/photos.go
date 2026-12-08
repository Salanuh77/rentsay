// Package propertyphotos synchronizes publisher-verified property images.
package propertyphotos

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Fetch returns the complete set of reviewed photo records available from this publisher.
// An unavailable or incomplete snapshot must return an error, preserving prior records.
type Publisher struct {
	ID    string
	Fetch func(context.Context, *http.Client) ([]Candidate, error)
}

type Candidate struct {
	Key                string `json:"external_key"`
	PropertyKey        string `json:"property_key"`
	Address            string `json:"address"`
	City               string `json:"city"`
	State              string `json:"state"`
	ZIP                string `json:"zip"`
	URL                string `json:"url"`
	SourceURL          string `json:"source_url"`
	AddressEvidenceURL string `json:"address_evidence_url"`
	License            string `json:"license"`
	LicenseURL         string `json:"license_url"`
	Attribution        string `json:"attribution"`
	Caption            string `json:"caption"`
}

func (c Candidate) valid() bool {
	for _, value := range []string{c.Key, c.Address, c.City, c.State, c.License, c.Attribution, c.Caption} {
		if strings.TrimSpace(value) == "" || len(value) > 4000 {
			return false
		}
	}
	if len(c.State) != 2 || c.State != strings.ToUpper(c.State) {
		return false
	}
	for _, raw := range []string{c.URL, c.SourceURL, c.AddressEvidenceURL, c.LicenseURL} {
		u, err := url.ParseRequestURI(raw)
		if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(raw) > 4000 {
			return false
		}
	}
	return true
}

type Worker struct {
	DB      *pgxpool.Pool
	Client  *http.Client
	Sources []Publisher
}

type Result struct {
	Ran                 bool
	Checkpointed        bool
	Candidates, Matched int
}

func (w Worker) Refresh(ctx context.Context, p Publisher, force bool) (Result, error) {
	var out Result
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return out, err
	}
	token := hex.EncodeToString(random[:])
	var claimed string
	err := w.DB.QueryRow(ctx, `INSERT INTO property_photo_sync(publisher,lease_token,lease_until)VALUES($1,$2,now()+interval '15 minutes')
 ON CONFLICT(publisher) DO UPDATE SET lease_token=excluded.lease_token,lease_until=excluded.lease_until
 WHERE (property_photo_sync.lease_until IS NULL OR property_photo_sync.lease_until<now())
 AND ($3 OR property_photo_sync.next_due<=now()) RETURNING publisher`, p.ID, token, force).Scan(&claimed)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.Ran = true
	fetchCtx, cancel := context.WithTimeout(ctx, 12*time.Minute)
	defer cancel()
	items, err := p.Fetch(fetchCtx, w.Client)
	out.Candidates = len(items)
	if errors.Is(err, errScanContinues) {
		out.Checkpointed = true
		_, err = w.DB.Exec(fetchCtx, `UPDATE property_photo_sync SET lease_token=NULL,lease_until=NULL,last_error=NULL,next_due=now()+interval '10 minutes' WHERE publisher=$1 AND lease_token=$2`, p.ID, token)
		return out, err
	}
	if err == nil {
		out.Matched, err = w.apply(fetchCtx, p.ID, token, items)
	}
	if err != nil {
		// A later retry may already own the lease if this refresh stalled.
		cleanup, cancelCleanup := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancelCleanup()
		_, releaseErr := w.DB.Exec(cleanup, `UPDATE property_photo_sync SET lease_token=NULL,lease_until=NULL,last_error=left($3,1000),next_due=now()+interval '30 minutes' WHERE publisher=$1 AND lease_token=$2`, p.ID, token, err.Error())
		return out, errors.Join(err, releaseErr)
	}
	return out, nil
}

func (w Worker) apply(ctx context.Context, publisher, token string, items []Candidate) (int, error) {
	seen := make(map[string]bool, len(items))
	for _, item := range items {
		if !item.valid() || seen[item.Key] {
			return 0, fmt.Errorf("incomplete metadata or duplicate photo key %q", item.Key)
		}
		seen[item.Key] = true
	}
	if items == nil {
		items = []Candidate{}
	}
	payload, err := json.Marshal(items)
	if err != nil {
		return 0, err
	}
	tx, err := w.DB.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	var owned string
	if err = tx.QueryRow(ctx, "SELECT publisher FROM property_photo_sync WHERE publisher=$1 AND lease_token=$2 FOR UPDATE", publisher, token).Scan(&owned); err != nil {
		return 0, err
	}
	// Resolve exact street, locality and state. Identical addresses across directory
	// identities are withheld unless a publisher's reviewed identity key selects one.
	tag, err := tx.Exec(ctx, `WITH input AS (
 SELECT * FROM jsonb_to_recordset($2::jsonb) AS i(external_key text,property_key text,address text,city text,state text,zip text,url text,source_url text,address_evidence_url text,license text,license_url text,attribution text,caption text)
 ), matched AS (
 SELECT i.external_key,min(p.id) AS property_id FROM input i JOIN properties p
 ON lower(p.address)=lower(i.address) AND lower(p.city)=lower(i.city) AND p.state=i.state
 AND (i.zip='' OR left(p.zip,5)=left(i.zip,5)) AND (i.property_key='' OR p.identity_key=i.property_key)
 GROUP BY i.external_key HAVING count(*)=1
 )
 INSERT INTO property_photos(property_id,publisher,external_key,address,city,state,zip,url,source_url,address_evidence_url,license,license_url,attribution,caption,checked_at)
 SELECT m.property_id,$1,i.external_key,i.address,i.city,i.state,i.zip,i.url,i.source_url,i.address_evidence_url,i.license,i.license_url,i.attribution,i.caption,now() FROM input i JOIN matched m USING(external_key)
 ON CONFLICT(publisher,external_key) DO UPDATE SET property_id=excluded.property_id,address=excluded.address,city=excluded.city,state=excluded.state,zip=excluded.zip,url=excluded.url,source_url=excluded.source_url,address_evidence_url=excluded.address_evidence_url,license=excluded.license,license_url=excluded.license_url,attribution=excluded.attribution,caption=excluded.caption,checked_at=excluded.checked_at,withdrawn_at=NULL`, publisher, payload)
	if err != nil {
		return 0, err
	}
	matched := int(tag.RowsAffected())
	if _, err = tx.Exec(ctx, `UPDATE property_photos SET withdrawn_at=now() WHERE publisher=$1 AND withdrawn_at IS NULL AND checked_at<now()`, publisher); err != nil {
		return 0, err
	}
	// Unmatched address records can arrive later from the housing ingest worker.
	_, err = tx.Exec(ctx, `UPDATE property_photo_sync SET lease_token=NULL,lease_until=NULL,last_error=NULL,last_success=now(),next_due=now()+CASE WHEN $2 THEN interval '1 hour' ELSE interval '1 day' END WHERE publisher=$1`, publisher, matched < len(items))
	if err != nil {
		return 0, err
	}
	return matched, tx.Commit(ctx)
}

// New discovery cities receive reproducible first-run times over a 24-hour window.
// Each tick reads only a bounded set of due jobs. Refresh acquires the per-source lease.
func (w Worker) scheduled(ctx context.Context, ids []string) ([]string, error) {
	_, err := w.DB.Exec(ctx, `INSERT INTO property_photo_sync(publisher,next_due)
 SELECT name,now()+CASE WHEN name LIKE 'commons-discovery-%' THEN (((hashtextextended(name,7331)%86400)+86400)%86400)*interval '1 second' ELSE interval '0' END
 FROM unnest($1::text[]) AS publishers(name) ON CONFLICT DO NOTHING`, ids)
	if err != nil {
		return nil, err
	}
	rows, err := w.DB.Query(ctx, `SELECT publisher FROM property_photo_sync WHERE publisher=ANY($1::text[]) AND next_due<=now() AND (lease_until IS NULL OR lease_until<now()) ORDER BY next_due,publisher LIMIT 4`, ids)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
func (w Worker) Run(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()
	byID := map[string]Publisher{}
	var ids []string
	for _, p := range w.Sources {
		byID[p.ID] = p
		ids = append(ids, p.ID)
	}
	for {
		due, err := w.scheduled(ctx, ids)
		if err != nil && ctx.Err() == nil {
			log.Printf("Property photo scheduling: %v", err)
		}
		for _, id := range due {
			out, err := w.Refresh(ctx, byID[id], false)
			if err != nil && ctx.Err() == nil {
				log.Printf("Property photos %s: %v", id, err)
			} else if out.Checkpointed {
				log.Printf("Property photos %s: scan checkpoint saved", id)
			} else if err == nil && out.Ran {
				log.Printf("Property photos %s: %d of %d candidates matched", id, out.Matched, out.Candidates)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
