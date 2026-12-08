package ops

import (
	"github.com/jackc/pgx/v5"
	"net/http"
)

func (s service) monitor(w http.ResponseWriter, r *http.Request) error {
	rows, e := s.api.DB.Query(r.Context(), `SELECT j.source_id,j.status,j.attempts,j.cursor_id,j.generation,j.due,j.lease_until,j.error,s.imported,s.last_success FROM ingestion_jobs j JOIN sources s ON s.id=j.source_id ORDER BY (j.status='dead') DESC,j.attempts DESC,s.id`)
	if e != nil {
		return e
	}
	items, e := pgx.CollectRows(rows, pgx.RowToMap)
	if e != nil {
		return e
	}
	return reply(w, 200, map[string]any{"jobs": items})
}
