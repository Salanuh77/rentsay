package api

import (
	"encoding/json"
	"net/http"
	"strconv"
)

const metrolistJSON = `jsonb_build_object('id',o.id,'kind',o.kind,'url',o.url,'listed_on',o.listed_on,
    'deadline',o.deadline,'checked_at',o.checked_at,'units',o.units,'income_restricted',o.income_restricted)`

const metrolistOpportunitiesSQL = `COALESCE((SELECT jsonb_agg(` + metrolistJSON + ` ORDER BY o.kind, o.deadline, o.id)
    FROM current_metrolist_opportunities o WHERE o.property_id=p.id),'[]'::jsonb)`

func (s *Server) metrolist(w http.ResponseWriter, r *http.Request) error {
	limit, offset := 150, 0
	var err error
	if raw := r.URL.Query().Get("limit"); raw != "" {
		limit, err = strconv.Atoi(raw)
		if err != nil || limit < 1 || limit > 150 {
			return bad("Use a limit from 1 to 150.")
		}
	}
	if raw := r.URL.Query().Get("cursor"); raw != "" {
		offset, err = strconv.Atoi(raw)
		if err != nil || offset < 0 || offset > 5000 {
			return bad("Invalid Metrolist cursor.")
		}
	}
	// A missing property ID never combines unrelated publisher applications.
	const query = `SELECT jsonb_build_object('id',o.property_id,'address',min(o.address),'city',min(o.city),'state','MA',
        'landlords',(array_agg(o.landlords))[1],
        'metrolist_opportunities',jsonb_agg(` + metrolistJSON + ` ORDER BY o.kind,o.deadline,o.id))
        FROM current_metrolist_opportunities o
        GROUP BY o.property_id,CASE WHEN o.property_id IS NULL THEN o.id END
        ORDER BY min(o.kind),min(o.deadline),min(o.id)
        LIMIT $1 OFFSET $2`
	rows, err := s.DB.Query(r.Context(), query, limit+1, offset)
	if err != nil {
		return err
	}
	defer rows.Close()
	items := []json.RawMessage{}
	for rows.Next() {
		var item json.RawMessage
		if err := rows.Scan(&item); err != nil {
			return err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	var next *int
	if len(items) > limit {
		items = items[:limit]
		position := offset + limit
		next = &position
	}
	return send(w, 200, obj{"items": items, "next_cursor": next})
}
