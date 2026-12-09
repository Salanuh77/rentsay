package api

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Partner feeds use the public view's agreement, withdrawal and field masks.
// The scheduler's sources.enabled flag applies to relationship evidence only.
const rentalSearchSQL = `
WITH opportunities AS (
 SELECT 'ma:'||id AS id, property_id, kind, url, listed_on, deadline, checked_at,
        units, address, city, state, landlords, income_restricted, 'Boston Metrolist'::text source_title,
        NULL::text source_url, NULL::text source_terms_url, NULL::date expires
 FROM current_metrolist_opportunities
 UNION ALL
 SELECT 'ny:'||id, property_id, kind, url, listed_on, deadline, checked_at,
        units, address, city, state, landlords, income_restricted, source_title, NULL, NULL, NULL
 FROM current_ny_rental_opportunities
 UNION ALL
 SELECT 'partner:'||v.id, p.id, 'advertised', v.url, NULL, NULL, s.last_success,
        jsonb_build_array(jsonb_build_object('bedrooms',v.bedrooms,'bathrooms',v.bathrooms,
           'unit_label',v.unit_label,'monthly_usd_cents',v.monthly_usd_cents,'ami_percent',NULL)),
        p.address, p.city, p.state,
        coalesce((SELECT jsonb_agg(to_jsonb(person) ORDER BY person.name,person.id,person.role)
          FROM (
            SELECT DISTINCT l.id,l.name,x.role
            FROM relationships x JOIN sources evidence ON evidence.id=x.source_id AND evidence.enabled
            JOIN directory_landlords l ON l.id=x.landlord_id
            WHERE x.property_id=p.id AND ` + currentRelationship + `
              AND (` + responsibleRole + ` OR
                (p.state='MA' AND x.role='recorded owner' AND x.verification IN ('documented','verified')))
          ) person),'[]'::jsonb),
        NULL, s.title, s.url, s.license_url, CASE WHEN s.feed<>'buildium' THEN v.expires END
 FROM public_rental_listings v JOIN properties p ON p.id=v.property_id
 JOIN sources s ON s.id=v.source_id AND s.state=p.state
 WHERE s.feed IN ('partner-graphql','buildium') AND p.state IN ('MA','NY') AND v.expires>=current_date
), filtered AS MATERIALIZED (
 SELECT * FROM opportunities
 WHERE ($1::text='' OR state=$1)
   AND ($2::text='' OR strpos(lower(city),lower($2))>0)
   AND ($3::text='' OR kind=$3)
), page AS (
 SELECT *,row_number() OVER (ORDER BY CASE kind WHEN 'advertised' THEN 0 WHEN 'first' THEN 1 WHEN 'lottery' THEN 2 ELSE 3 END,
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
	case "", "advertised", "first", "lottery", "waitlist":
	default:
		return bad("Choose advertised, first, lottery or waitlist.")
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
