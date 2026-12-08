package privateobjects

import (
	"context"
	"errors"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/minio/minio-go/v7"
	"log/slog"
	"time"
)

// Sweep claims and removes a single due key. An interrupted removal is safe to retry.
func (b *Bucket) Sweep(ctx context.Context, p *pgxpool.Pool) (bool, error) {
	tx, e := p.Begin(ctx)
	if e != nil {
		return false, e
	}
	defer tx.Rollback(ctx)
	var key string
	e = tx.QueryRow(ctx, "SELECT object_key FROM evidence_cleanup WHERE due<=now() ORDER BY due LIMIT 1 FOR UPDATE SKIP LOCKED").Scan(&key)
	if errors.Is(e, pgx.ErrNoRows) {
		return false, nil
	}
	if e != nil {
		return false, e
	}
	attempt, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	err := b.Client.RemoveObject(attempt, b.Name, key, minio.RemoveObjectOptions{})
	if err != nil {
		_, e = tx.Exec(ctx, "UPDATE evidence_cleanup SET attempts=attempts+1,due=now()+interval '5 minutes' WHERE object_key=$1", key)
	} else {
		_, e = tx.Exec(ctx, "DELETE FROM evidence_cleanup WHERE object_key=$1", key)
	}
	if e != nil {
		return false, e
	}
	if e = tx.Commit(ctx); e != nil {
		return false, e
	}
	return true, err
}
func (b *Bucket) Run(ctx context.Context, p *pgxpool.Pool) {
	for ctx.Err() == nil {
		processed, e := b.Sweep(ctx, p)
		if e != nil && ctx.Err() == nil {
			slog.Error("verification cleanup failed", "error", e)
		}
		if processed && e == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
	}
}
