package api

import (
	"encoding/json"
	"net/http"
)

const metrolistOpportunitiesSQL = `COALESCE((SELECT jsonb_agg(to_jsonb(o) - 'property_id' ORDER BY o.kind, o.deadline, o.id)
    FROM current_metrolist_opportunities o WHERE o.property_id=p.id),'[]'::jsonb)`

func (s *Server) metrolist(w http.ResponseWriter, r *http.Request) error {
	const query = `SELECT jsonb_build_object('id',p.id,'address',p.address,'city',p.city,'state',p.state,
        'metrolist_opportunities',` + metrolistOpportunitiesSQL + `)
        FROM (SELECT property_id, min(kind) priority, min(deadline) deadline
              FROM current_metrolist_opportunities GROUP BY property_id
              ORDER BY priority,deadline,property_id LIMIT 150) listings
        JOIN properties p ON p.id=listings.property_id
        ORDER BY listings.priority,listings.deadline,p.id`
	rows, err := s.DB.Query(r.Context(), query)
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
	return send(w, 200, obj{"items": items})
}
