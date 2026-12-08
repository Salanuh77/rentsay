// Package provider imports explicitly authorized JSON Lines feeds from a local stream.
package provider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"net/url"
	"strings"
	"time"
)

type Entry struct {
	Type, ID, Property, URL, Date, Description string
}
type License struct{ ID, State, Title, URL, Terms string }

func webURL(v string) bool {
	u, e := url.ParseRequestURI(v)
	return e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil
}
func validate(r Entry) error {
	if r.ID == "" || r.Property == "" || len(r.ID) > 250 {
		return fmt.Errorf("missing or invalid upstream key")
	}
	switch r.Type {
	case "listing":
		if !webURL(r.URL) {
			return fmt.Errorf("listing URL must use HTTPS")
		}
	case "violation":
		if len(strings.TrimSpace(r.Description)) < 3 || len(r.Description) > 2000 {
			return fmt.Errorf("invalid public description")
		}
	case "registration":
	default:
		return fmt.Errorf("unknown record type %q", r.Type)
	}
	_, e := time.Parse(time.DateOnly, r.Date)
	return e
}
func Import(ctx context.Context, p *pgxpool.Pool, l License, reader io.Reader) (int, error) {
	if l.ID == "" || strings.ContainsAny(l.ID, "/ ") || l.Title == "" || !webURL(l.URL) || !webURL(l.Terms) {
		return 0, fmt.Errorf("supply the authorized provider, source URL and rights URL")
	}
	tx, e := p.Begin(ctx)
	if e != nil {
		return 0, e
	}
	defer tx.Rollback(ctx)
	var state bool
	if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM sources WHERE state=$1 AND enabled)", l.State).Scan(&state); e != nil {
		return 0, e
	}
	if !state {
		return 0, fmt.Errorf("unregistered state")
	}
	source := "provider/" + l.State + "/" + l.ID
	if _, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", source); e != nil {
		return 0, e
	}
	_, e = tx.Exec(ctx, `INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority) VALUES($1,$2,'authorized-provider',$3,$4,$5,0,false,now(),current_date,99) ON CONFLICT(id) DO UPDATE SET title=excluded.title,url=excluded.url,license_url=excluded.license_url`, source, l.State, l.Title, l.URL, l.Terms)
	if e != nil {
		return 0, e
	}
	_, e = tx.Exec(ctx, `CREATE TEMP TABLE feed_input(kind text,external text,property_key text,url text,day date,description text,PRIMARY KEY(kind,external)) ON COMMIT DROP`)
	if e != nil {
		return 0, e
	}
	scan := bufio.NewScanner(reader)
	scan.Buffer(make([]byte, 32*1024), 256*1024)
	var batch [][]any
	flush := func() error {
		_, e := tx.CopyFrom(ctx, pgx.Identifier{"feed_input"}, []string{"kind", "external", "property_key", "url", "day", "description"}, pgx.CopyFromRows(batch))
		batch = nil
		return e
	}
	count := 0
	for scan.Scan() {
		if e = ctx.Err(); e != nil {
			return 0, e
		}
		if len(bytes.TrimSpace(scan.Bytes())) == 0 {
			continue
		}
		count++
		var row Entry
		d := json.NewDecoder(bytes.NewReader(scan.Bytes()))
		d.DisallowUnknownFields()
		if e = d.Decode(&row); e != nil {
			return 0, fmt.Errorf("line %d: %w", count, e)
		}
		if d.Decode(&struct{}{}) != io.EOF {
			return 0, fmt.Errorf("line %d has extra data", count)
		}
		if e = validate(row); e != nil {
			return 0, fmt.Errorf("line %d: %w", count, e)
		}
		date, _ := time.Parse(time.DateOnly, row.Date)
		batch = append(batch, []any{row.Type, row.ID, row.Property, row.URL, date, row.Description})
		if len(batch) == 500 {
			if e = flush(); e != nil {
				return 0, e
			}
		}
	}
	if e = scan.Err(); e != nil {
		return 0, e
	}
	if len(batch) > 0 {
		if e = flush(); e != nil {
			return 0, e
		}
	}
	var missing int
	if e = tx.QueryRow(ctx, `SELECT count(*) FROM feed_input f LEFT JOIN properties p ON p.identity_key=f.property_key AND p.state=$1 WHERE p.id IS NULL`, l.State).Scan(&missing); e != nil {
		return 0, e
	}
	if missing > 0 {
		return 0, fmt.Errorf("%d rows have an unknown property or mismatched state", missing)
	}
	for _, stmt := range []string{
		`INSERT INTO rental_listings(source_id,external_id,property_id,url,expires) SELECT $1,f.external,p.id,f.url,f.day FROM feed_input f JOIN properties p ON p.identity_key=f.property_key WHERE f.kind='listing' ON CONFLICT(source_id,external_id) DO UPDATE SET property_id=excluded.property_id,url=excluded.url,expires=excluded.expires`,
		`INSERT INTO housing_violations(source_id,external_id,property_id,description,issued) SELECT $1,f.external,p.id,f.description,f.day FROM feed_input f JOIN properties p ON p.identity_key=f.property_key WHERE f.kind='violation' ON CONFLICT(source_id,external_id) DO UPDATE SET property_id=excluded.property_id,description=excluded.description,issued=excluded.issued`,
		`INSERT INTO rental_registrations(source_id,registration,property_id,expires) SELECT $1,f.external,p.id,f.day FROM feed_input f JOIN properties p ON p.identity_key=f.property_key WHERE f.kind='registration' ON CONFLICT(source_id,registration) DO UPDATE SET property_id=excluded.property_id,expires=excluded.expires`,
	} {
		if _, e = tx.Exec(ctx, stmt, source); e != nil {
			return 0, e
		}
	}
	if _, e = tx.Exec(ctx, "UPDATE sources SET last_success=now(),checked=current_date,publisher_modified=now(),upstream_count=$2,imported=$2 WHERE id=$1", source, count); e != nil {
		return 0, e
	}
	return count, tx.Commit(ctx)
}
