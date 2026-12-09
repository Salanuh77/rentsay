package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"
)

func (s *Server) propertyCategories(w http.ResponseWriter, r *http.Request) error {
	rows, e := s.DB.Query(r.Context(), "SELECT slug FROM property_categories ORDER BY slug")
	if e != nil {
		return e
	}
	defer rows.Close()
	list := []string{}
	for rows.Next() {
		var slug string
		if e = rows.Scan(&slug); e != nil {
			return e
		}
		list = append(list, slug)
	}
	if e = rows.Err(); e != nil {
		return e
	}
	return send(w, 200, obj{"items": list})
}

const propertyProfileSQL = `SELECT jsonb_build_object('id',p.id,'address',p.address,'city',p.city,'state',p.state,'zip',p.zip,'photos',` + photoListSQL + `,
 'assessment',(SELECT jsonb_build_object('fiscal_year',a.fiscal_year,'parcel',a.loc_id,'year_built',a.year_built,'building_sqft',a.building_sqft,'units',a.units)
 FROM ma_rental_assessments m JOIN ma_apartment_assessments a USING(town_id,loc_id,assessor_id) WHERE m.property_id=p.id),
 'lat',ST_Y(p.point::geometry),'lon',ST_X(p.point::geometry),'coordinate_precision',CASE WHEN parcel.status='matched' THEN 'tax_lot' END,
 'coordinate_source_url',CASE WHEN parcel.status='matched' THEN 'https://data.cityofnewyork.us/resource/64uk-42ks.json?$select=bbl,latitude,longitude&bbl='||parcel.bbl END,
 'relationships',coalesce((SELECT jsonb_agg(item ORDER BY rid) FROM (
 SELECT x.id rid,jsonb_build_object('landlord_id',l.id,'name',l.name,'role',x.role,'reviewable',` + tenantReviewRole + `,'verification',x.verification,'confidence',x.confidence,'source_title',s.title,'source_url',s.url,'effective_from',x.effective_from,'effective_to',x.effective_to,'observed_at',x.observed_at,'withdrawn_at',x.withdrawn_at) item
 FROM relationships x JOIN directory_landlords l ON l.id=x.landlord_id JOIN sources s ON s.id=x.source_id WHERE x.property_id=p.id AND ($3::bigint=0 OR x.landlord_id=$3) AND x.id>$2 ORDER BY x.id LIMIT 50) matches),'[]'),
 'next_relationship_cursor',(SELECT CASE WHEN count(*)>50 THEN (array_agg(id ORDER BY id))[50]::text END FROM (SELECT x.id FROM relationships x JOIN directory_landlords l ON l.id=x.landlord_id WHERE x.property_id=p.id AND ($3::bigint=0 OR x.landlord_id=$3) AND x.id>$2 ORDER BY x.id LIMIT 51) more),
 'tenant_reviews',coalesce((SELECT jsonb_agg(to_jsonb(v) ORDER BY id DESC) FROM (
 SELECT r.id,r.landlord_id,l.name landlord_name,a.handle,r.rating,r.body,r.created_at,r.would_rent_again,
 (SELECT body FROM landlord_responses WHERE review_id=r.id AND status='published') response
 FROM reviews r JOIN directory_landlords l ON l.id=r.landlord_id JOIN accounts a ON a.id=r.account_id
 WHERE r.property_id=p.id AND r.status='published' AND ($3::bigint=0 OR r.landlord_id=$3)
 ORDER BY r.id DESC LIMIT 5) v),'[]'),
 'scores',coalesce((SELECT jsonb_agg(to_jsonb(v) ORDER BY category) FROM (SELECT ps.category,round(avg(ps.score),2) AS average,count(*) AS count FROM property_review_scores ps JOIN reviews r ON r.id=ps.review_id WHERE ps.property_id=p.id AND r.status='published' GROUP BY ps.category) v),'[]'),
 'usda_projects',` + usdaProjectsSQL + `,
 'amenity_facts',coalesce((SELECT jsonb_agg(jsonb_build_object('category',f.category,'detail',f.detail,'source_title',f.source_title,'source_url',f.source_url,'observed_at',f.observed_at,
 'date_kind',CASE f.source_key WHEN 'seattle-sha' THEN 'checked' WHEN 'nyc-pluto' THEN 'publisher_updated' END) ORDER BY f.category,f.source_key)
 FROM property_amenity_facts f WHERE f.property_id=p.id AND (f.source_key<>'nyc-pluto' OR f.source_record=parcel.bbl::text AND parcel.pluto_updated=parcel.amenities_updated AND parcel.pluto_updated>0)),'[]'),
 'listings',coalesce((SELECT jsonb_agg(item ORDER BY id DESC) FROM (SELECT v.id,` + listingJSON + ` item FROM public_rental_listings v JOIN sources s ON s.id=v.source_id WHERE v.property_id=p.id AND v.expires>=current_date ORDER BY v.id DESC LIMIT 50) active_list),'[]'),
 'metrolist_opportunities',` + metrolistOpportunitiesSQL + `,'ny_opportunities',` + nyOpportunitiesSQL + `,
 'community_submitted',EXISTS(SELECT FROM directory_submissions sub WHERE sub.property_id=p.id AND sub.status='approved'))
 FROM properties p LEFT JOIN nyc_hpd_parcels parcel ON parcel.property_id=p.id WHERE p.id=$1`

func (s *Server) propertyProfile(w http.ResponseWriter, r *http.Request) error {
	id, e := idParam(r)
	if e != nil {
		return e
	}
	var after int64
	if raw := r.URL.Query().Get("relationship_cursor"); raw != "" {
		after, e = idValue(raw)
		if e != nil {
			return e
		}
	}
	var data json.RawMessage
	var landlord int64
	if raw := r.URL.Query().Get("landlord_id"); raw != "" {
		landlord, e = idValue(raw)
		if e != nil {
			return e
		}
	}
	if e = s.DB.QueryRow(r.Context(), propertyProfileSQL, id, after, landlord).Scan(&data); e != nil {
		return e
	}
	return send(w, 200, data)
}
func (s *Server) properties(w http.ResponseWriter, r *http.Request) error {
	params := r.URL.Query()
	query := strings.TrimSpace(params.Get("q"))
	state := strings.ToUpper(strings.TrimSpace(params.Get("state")))
	n := 20
	photoFilter := params.Get("has_photo")
	if photoFilter != "" && photoFilter != "1" && photoFilter != "0" {
		return bad("has_photo must be 1 or 0.")
	}
	lat, lon, radius, e := parseRadius(params)
	if e != nil {
		return e
	}
	if utf8.RuneCountInString(query) > 180 || (state == "" && photoFilter != "1" && lat == nil && utf8.RuneCountInString(query) < 2) {
		return bad("Enter at least two search characters or choose a state.")
	}
	if state != "" && (len(state) != 2 || !strings.Contains(stateCodes, " "+state+" ")) {
		return bad("Invalid state code.")
	}
	if raw := params.Get("limit"); raw != "" {
		v, e := strconv.Atoi(raw)
		if e != nil || v < 1 || v > 100 {
			return bad("limit must be between 1 and 100.")
		}
		n = v
	}
	if lat != nil {
		return s.nearbyProperties(w, r, searchArgs{Query: query, State: state, Limit: n, Lat: lat, Lon: lon, Radius: radius}, photoFilter)
	}
	mode := params.Get("match")
	if mode != "" && mode != "street" && mode != "contains" {
		return bad("Invalid address search mode.")
	}
	prefix := mode == "street" && leadingHouseNumber.MatchString(query)
	raw := params.Get("cursor")
	var after int64
	if raw != "" {
		if prefix && strings.HasPrefix(raw, "p.") {
			raw = strings.TrimPrefix(raw, "p.")
		} else {
			// Numeric cursors always continue the original substring ordering.
			prefix = false
		}
		after, e = idValue(raw)
		if e != nil {
			return e
		}
	}
	page, e := s.propertySearchPage(r.Context(), query, state, photoFilter, after, n, prefix)
	if e != nil {
		return e
	}
	if prefix && len(page.Items) == 0 && raw == "" {
		page, e = s.propertySearchPage(r.Context(), query, state, photoFilter, 0, n, false)
		if e != nil {
			return e
		}
	}
	return send(w, 200, page)
}

type propertyResults struct {
	Items []json.RawMessage `json:"items"`
	Next  *string           `json:"next_cursor"`
	Match string            `json:"match,omitempty"`
}

func (s *Server) propertySearchPage(ctx context.Context, query, state, photoFilter string, after int64, n int, prefix bool) (propertyResults, error) {
	var args bindings
	filters := []string{"id>" + args.add(after)}
	if photoFilter == "1" {
		filters = append(filters, "EXISTS(SELECT FROM property_photos ph WHERE "+matchingPhotoSQL+")")
	}
	if state != "" {
		filters = append(filters, "state="+args.add(state))
	}
	from := "properties p"
	with := "WITH "
	if prefix {
		// Resolve prefix candidates before ID ordering to avoid a primary-key walk for rare addresses.
		with += "prefix AS MATERIALIZED (SELECT id FROM properties WHERE lower(address) ^@ " + args.add(strings.ToLower(query)) + "), "
		from += " JOIN prefix USING(id)"
	} else if query != "" {
		pattern := args.add(like(query))
		filters = append(filters, "(lower(address) LIKE "+pattern+" OR lower(city) LIKE "+pattern+" OR zip="+args.add(query)+")")
	}
	sql := with + "page AS MATERIALIZED (SELECT id FROM " + from + " WHERE " + strings.Join(filters, " AND ") + " ORDER BY id LIMIT " + args.add(n+1) + ") SELECT " + propertyCardSQL + ",p.id FROM page JOIN properties p USING(id) ORDER BY p.id"

	rows, e := s.DB.Query(ctx, sql, args...)
	if e != nil {
		return propertyResults{}, e
	}
	defer rows.Close()
	items := []json.RawMessage{}
	var last int64
	var next *string
	for rows.Next() {
		var data json.RawMessage
		var id int64
		if e = rows.Scan(&data, &id); e != nil {
			return propertyResults{}, e
		}
		if len(items) == n {
			v := strconv.FormatInt(last, 10)
			if prefix {
				v = "p." + v
			}
			next = &v
			break
		}
		items = append(items, data)
		last = id
	}
	if e = rows.Err(); e != nil {
		return propertyResults{}, e
	}
	page := propertyResults{Items: items, Next: next}
	if prefix {
		page.Match = "street"
	}
	return page, nil
}
