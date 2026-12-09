package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Each row represents an application, even when the directory has no matching
// building. Source-qualified IDs keep identical publisher IDs distinct.
const rentalSearchSQL = `
WITH opportunities AS (
 SELECT 'ma:'||id AS id, property_id, kind, url, listed_on, deadline, checked_at,
        units, address, city, state, landlords, income_restricted, 'Boston Metrolist'::text source_title
 FROM current_metrolist_opportunities
 UNION ALL
 SELECT 'ny:'||id, property_id, kind, url, listed_on, deadline, checked_at,
        units, address, city, state, landlords, income_restricted, source_title
 FROM current_ny_rental_opportunities
), filtered AS MATERIALIZED (
 SELECT * FROM opportunities
 WHERE ($1::text='' OR state=$1)
   AND ($2::text='' OR strpos(lower(city),lower($2))>0)
   AND ($3::text='' OR kind=$3)
), page AS (
 SELECT *,row_number() OVER (ORDER BY CASE kind WHEN 'first' THEN 0 WHEN 'lottery' THEN 1 ELSE 2 END,
    deadline NULLS LAST, listed_on DESC NULLS LAST, id) AS position
 FROM filtered ORDER BY position LIMIT $4 OFFSET $5
)
SELECT (SELECT count(*) FROM filtered),
       coalesce(jsonb_agg(to_jsonb(page)-'position' ORDER BY position),'[]'::jsonb)
FROM page`

func (s *Server) rentals(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	state := strings.ToUpper(strings.TrimSpace(q.Get("state")))
	if state != "" && (len(state) != 2 || !strings.Contains(stateCodes, " "+state+" ")) {
		return bad("Invalid state code.")
	}
	city := strings.TrimSpace(q.Get("city"))
	if !utf8.ValidString(city) || utf8.RuneCountInString(city) > 100 || strings.ContainsRune(city, 0) {
		return bad("Use a city name of up to 100 characters.")
	}
	kind := q.Get("kind")
	switch kind {
	case "", "first", "lottery", "waitlist":
	default:
		return bad("Choose first, lottery or waitlist.")
	}
	limit, offset := 24, 0
	var err error
	if raw := q.Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 100 {
			return bad("Use a limit from 1 to 100.")
		}
	}
	if raw := q.Get("offset"); raw != "" {
		offset, err = strconv.Atoi(raw)
		if err != nil || offset < 0 || offset > 2147483647 {
			return bad("Invalid rental offset.")
		}
	}
	var total int
	var items json.RawMessage
	if err := s.DB.QueryRow(r.Context(), rentalSearchSQL, state, city, kind, limit, offset).Scan(&total, &items); err != nil {
		return err
	}
	var next *int
	if total-offset > limit {
		n := offset + limit
		next = &n
	}
	return send(w, http.StatusOK, obj{"items": items, "total": total, "next_offset": next})
}
