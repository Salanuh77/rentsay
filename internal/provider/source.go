package provider

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5"
	"strings"
)

// PrepareSource checks the geographic scope and serializes commits from the same licensed source.
func PrepareSource(ctx context.Context, tx pgx.Tx, l License) (string, error) {
	return prepareSource(ctx, tx, l, "provider", "authorized-provider")
}

// PrepareGraphQLSource gives partner change streams an independent identity namespace.
func PrepareGraphQLSource(ctx context.Context, tx pgx.Tx, l License) (string, error) {
	return prepareSource(ctx, tx, l, "partner-graphql", "partner-graphql")
}

// PrepareBuildiumSource isolates manager snapshots from incremental feeds.
func PrepareBuildiumSource(ctx context.Context, tx pgx.Tx, l License) (string, error) {
	return prepareSource(ctx, tx, l, "buildium", "buildium")
}

func prepareSource(ctx context.Context, tx pgx.Tx, l License, namespace, feed string) (string, error) {
	if l.ID == "" || strings.ContainsAny(l.ID, "/ ") || l.Title == "" || !webURL(l.URL) || !webURL(l.Terms) {
		return "", fmt.Errorf("supply the authorized provider, source URL and rights URL")
	}
	var known bool
	if err := tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM sources WHERE state=$1 AND enabled)", l.State).Scan(&known); err != nil {
		return "", err
	}
	if !known {
		return "", fmt.Errorf("unregistered state")
	}
	source := namespace + "/" + l.State + "/" + l.ID
	if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,0))", source); err != nil {
		return "", err
	}
	_, err := tx.Exec(ctx, `INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority)
 VALUES($1,$2,$6,$3,$4,$5,0,false,now(),current_date,99)
 ON CONFLICT(id) DO UPDATE SET title=excluded.title,url=excluded.url,license_url=excluded.license_url`, source, l.State, l.Title, l.URL, l.Terms, feed)
	return source, err
}
