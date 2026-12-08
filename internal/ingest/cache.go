package ingest

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Salanuh77/landlord-atlas/registry"
	"github.com/jackc/pgx/v5"
	"net/http"
)

// Validators belong to an exact feature query. Each cached page stores only normalized public fields.
type cachedPage struct {
	Mapping, ETag, Modified string
	Page                    Page
}

func (w Worker) loadPage(ctx context.Context, s registry.Source, j Job) (cachedPage, error) {
	mapping, _ := json.Marshal(s.Definition)
	c := cachedPage{Mapping: fmt.Sprintf("v2:%x", sha256.Sum256(append(mapping, []byte(s.Where)...)))}
	var stored []byte
	err := w.DB.QueryRow(ctx, "SELECT etag,last_modified,page FROM ingestion_pages WHERE source_id=$1 AND cursor_id=$2 AND mapping=$3", j.Source, j.Cursor, c.Mapping).Scan(&c.ETag, &c.Modified, &stored)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return c, err
	}
	headers := http.Header{}
	if c.ETag != "" {
		headers.Set("If-None-Match", c.ETag)
	}
	if c.Modified != "" {
		headers.Set("If-Modified-Since", c.Modified)
	}
	var result http.Header
	page, err := w.Client.fetch(ctx, s, j.Cursor, headers, &result)
	if errors.Is(err, errUnchanged) && len(stored) > 0 {
		err = json.Unmarshal(stored, &c.Page)
		return c, err
	}
	if err != nil {
		return c, err
	}
	c.ETag = result.Get("ETag")
	c.Modified = result.Get("Last-Modified")
	c.Page = page
	return c, nil
}
