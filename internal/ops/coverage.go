package ops

import (
	"net/http"
	"strings"
	"time"

	"github.com/Salanuh77/landlord-atlas/registry"
	"github.com/jackc/pgx/v5"
)

type importedSource struct {
	Title      string     `json:"title"`
	Upstream   int        `json:"upstream_rows"`
	Imported   int        `json:"indexed_rows"`
	LastImport *time.Time `json:"last_import"`
	URL        string     `json:"publisher_url"`
}

func (s service) stateCoverage(w http.ResponseWriter, r *http.Request) error {
	state := strings.ToUpper(r.PathValue("state"))
	candidates, known, e := registry.ResearchByState(state)
	if e != nil {
		return e
	}
	if !known {
		return fault{404, "State coverage not found."}
	}
	rows, e := s.api.DB.Query(r.Context(), `SELECT title,upstream_count,imported,last_success,
 CASE WHEN feed='authorized-provider' THEN url ELSE license_url END AS publisher_url
 FROM sources WHERE state=$1 AND feed NOT IN ('community','reviewed') AND (enabled OR last_success IS NOT NULL)
 ORDER BY imported DESC,title,id`, state)
	if e != nil {
		return e
	}
	imports, e := pgx.CollectRows(rows, func(r pgx.CollectableRow) (importedSource, error) {
		var v importedSource
		e := r.Scan(&v.Title, &v.Upstream, &v.Imported, &v.LastImport, &v.URL)
		return v, e
	})
	if e != nil {
		return e
	}
	return reply(w, 200, map[string]any{"state": state, "directory_sources": imports, "research_sources": candidates})
}
