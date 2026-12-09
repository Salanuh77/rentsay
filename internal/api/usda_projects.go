package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
)

const usdaProjectsSQL = `coalesce((SELECT jsonb_agg(jsonb_build_object(
 'project_id',f.project_id,'project_name',f.project_name,'report_date',f.report_date,
 'total_units',f.total_units,'vacant_units',f.vacant_units,'unit_mix',f.unit_mix,'source_url',s.url
 ) ORDER BY f.project_id) FROM usda_project_facts f JOIN sources s ON s.id=f.source_id
 WHERE f.property_id=p.id AND f.state=p.state),'[]'::jsonb)`

func (s *Server) usdaProjects(w http.ResponseWriter, r *http.Request) error {
	params := r.URL.Query()
	state := strings.ToUpper(strings.TrimSpace(params.Get("state")))
	if state != "" && (len(state) != 2 || !strings.Contains(stateCodes, " "+state+" ")) {
		return bad("Invalid state code.")
	}
	limit := 24
	if raw := params.Get("limit"); raw != "" {
		n, e := strconv.Atoi(raw)
		if e != nil || n < 1 || n > 100 {
			return bad("limit must be between 1 and 100.")
		}
		limit = n
	}
	var after int64
	if raw := params.Get("cursor"); raw != "" {
		n, e := strconv.ParseInt(raw, 10, 64)
		if e != nil || n < 0 {
			return bad("Invalid USDA project cursor.")
		}
		after = n
	}
	args := []any{after, limit + 1}
	filter := ""
	if state != "" {
		filter = " AND state=$3"
		args = append(args, state)
	}
	// Select distinct address IDs on the positive-count index before resolving the portfolio details.
	rows, e := s.DB.Query(r.Context(), `WITH page AS MATERIALIZED (
 SELECT DISTINCT property_id FROM usda_project_facts WHERE vacant_units>0 AND property_id>$1`+filter+`
 ORDER BY property_id LIMIT $2)
 SELECT p.id,jsonb_build_object('id',p.id,'address',p.address,'city',p.city,'state',p.state,'zip',p.zip,'usda_projects',`+usdaProjectsSQL+`)
 FROM page JOIN properties p ON p.id=page.property_id ORDER BY p.id`, args...)
	if e != nil {
		return e
	}
	defer rows.Close()
	items := make([]json.RawMessage, 0, limit)
	var last int64
	var next *int64
	for rows.Next() {
		if len(items) == limit {
			next = &last
			break
		}
		var item json.RawMessage
		if e = rows.Scan(&last, &item); e != nil {
			return e
		}
		items = append(items, item)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	return send(w, http.StatusOK, obj{"items": items, "next_cursor": next})
}
