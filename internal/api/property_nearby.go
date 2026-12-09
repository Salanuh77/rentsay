package api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"
)

// Resolve a direct album link only for a current, published source claim at this exact photo address.
const propertyAlbumLandlord = `CASE WHEN EXISTS(SELECT FROM property_photos ph WHERE ` + matchingPhotoSQL + `) THEN
 (SELECT x.landlord_id FROM relationships x JOIN directory_landlords l ON l.id=x.landlord_id
 WHERE x.property_id=p.id AND x.verification IN ('verified','documented') AND ` + currentRelationship + `
 ORDER BY CASE x.role WHEN 'owner' THEN 1 WHEN 'landlord' THEN 2 WHEN 'housing authority' THEN 3 WHEN 'manager' THEN 4 WHEN 'recorded owner' THEN 5 ELSE 6 END,x.id LIMIT 1) END`
const propertyCardSQL = `jsonb_build_object('id',p.id,'address',p.address,'city',p.city,'state',p.state,'zip',p.zip,'photos',` + photoListSQL + `,'album_landlord_id',` + propertyAlbumLandlord + `,
 'metrolist_opportunities',` + metrolistOpportunitiesSQL + `,'ny_opportunities',` + nyOpportunitiesSQL + `,'lat',ST_Y(p.point::geometry),'lon',ST_X(p.point::geometry))`

type nearPosition struct {
	Meters float64
	ID     int64
}

func (p nearPosition) cursor(scope string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("near1:%s:%s:%d", scope, strconv.FormatFloat(p.Meters, 'g', -1, 64), p.ID)))
}
func nearCursor(raw, scope string) (nearPosition, error) {
	if raw == "" {
		return nearPosition{Meters: -1}, nil
	}
	invalid := bad("Invalid nearby property cursor.")
	if len(raw) > 170 {
		return nearPosition{}, invalid
	}
	b, e := base64.RawURLEncoding.DecodeString(raw)
	fields := strings.Split(string(b), ":")
	if e != nil || len(fields) != 4 || fields[0] != "near1" || fields[1] != scope {
		return nearPosition{}, invalid
	}
	meters, e := strconv.ParseFloat(fields[2], 64)
	id, ie := idValue(fields[3])
	if e != nil || ie != nil || math.IsNaN(meters) || math.IsInf(meters, 0) || meters < 0 {
		return nearPosition{}, invalid
	}
	return nearPosition{meters, id}, nil
}
func (s *Server) nearbyProperties(w http.ResponseWriter, r *http.Request, a searchArgs, photoFilter string) error {
	scope := a.scope() + photoFilter
	pos, e := nearCursor(r.URL.Query().Get("cursor"), scope)
	if e != nil {
		return e
	}
	var args bindings
	point := "ST_SetSRID(ST_MakePoint(" + args.add(*a.Lon) + "::float8," + args.add(*a.Lat) + "::float8),4326)::geography"
	filters := []string{"p.point IS NOT NULL", "ST_DWithin(p.point," + point + "," + args.add(*a.Radius*1000) + ",false)"}
	if a.State != "" {
		filters = append(filters, "p.state="+args.add(a.State))
	}
	if a.Query != "" {
		pattern := args.add(like(a.Query))
		filters = append(filters, "(lower(p.address) LIKE "+pattern+" OR lower(p.city) LIKE "+pattern+" OR p.zip="+args.add(a.Query)+")")
	}
	if photoFilter == "1" {
		filters = append(filters, "EXISTS(SELECT FROM property_photos ph WHERE "+matchingPhotoSQL+")")
	}
	key := ""
	if pos.ID != 0 {
		key = "WHERE (meters,id)>(" + args.add(pos.Meters) + "::float8," + args.add(pos.ID) + "::bigint)"
	}
	// Both filtering and ordering use the same geography sphere. The exact float distance and ID form a stable seek key.
	sql := "WITH nearby AS (SELECT p.id,p.point <-> " + point + " AS meters FROM properties p WHERE " + strings.Join(filters, " AND ") + "), page AS MATERIALIZED (SELECT id,meters FROM nearby " + key + " ORDER BY meters,id LIMIT " + args.add(a.Limit+1) + ") SELECT " + propertyCardSQL + " || jsonb_build_object('distance_km',meters/1000),p.id,page.meters FROM page JOIN properties p USING(id) ORDER BY meters,p.id"
	rows, e := s.DB.Query(r.Context(), sql, args...)
	if e != nil {
		return e
	}
	defer rows.Close()
	items := make([]json.RawMessage, 0, a.Limit)
	var next *string
	for rows.Next() {
		var raw json.RawMessage
		var current nearPosition
		if e = rows.Scan(&raw, &current.ID, &current.Meters); e != nil {
			return e
		}
		if len(items) == a.Limit {
			v := pos.cursor(scope)
			next = &v
			break
		}
		items = append(items, raw)
		pos = current
	}
	if e = rows.Err(); e != nil {
		return e
	}
	return send(w, 200, obj{"items": items, "next_cursor": next})
}
