package runtime

import (
	"context"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"os"
)

func Open(ctx context.Context) (*pgxpool.Pool, error) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return nil, fmt.Errorf("DATABASE_URL is required")
	}
	cfg, e := pgxpool.ParseConfig(url)
	if e != nil {
		return nil, e
	}
	cfg.MaxConns = 12
	p, e := pgxpool.NewWithConfig(ctx, cfg)
	if e == nil {
		e = p.Ping(ctx)
		if e != nil {
			p.Close()
		}
	}
	return p, e
}
