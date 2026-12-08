package api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

const albumRolePriority = `CASE x.role WHEN 'owner' THEN 1 WHEN 'landlord' THEN 2 WHEN 'housing authority' THEN 3 WHEN 'manager' THEN 4 WHEN 'recorded owner' THEN 5 ELSE 6 END`

// Pick a single documented or approved association for each property, across the
// entire portfolio. Former claims remain available without overstating a current role.
const albumPortfolio = `WITH portfolio AS (
 SELECT DISTINCT ON(x.property_id) x.property_id,x.id AS relationship_id,x.role,x.source_id,x.verification,x.effective_from,x.effective_to,x.withdrawn_at,
 CASE WHEN ` + currentRelationship + ` THEN 'current' ELSE 'historical' END AS relationship_status
 FROM relationships x WHERE x.landlord_id=$1 AND x.property_id>=$2 AND ` + publicRelationship + ` AND (x.effective_from IS NULL OR x.effective_from<=current_date)
 ORDER BY x.property_id,(` + currentRelationship + `) DESC,
 ` + albumRolePriority + `,
 x.effective_from DESC NULLS LAST,x.observed_at DESC,x.id DESC)
 `
const albumAddressFields = `'property_id',p.id,'address',p.address,'city',p.city,'state',p.state,'zip',p.zip,'relationship_id',a.relationship_id,
 'relationship_status',a.relationship_status,'role',a.role,'verification',a.verification,'relationship_source_url',s.url,'relationship_source_title',s.title,
 'effective_from',a.effective_from,'effective_to',a.effective_to,'withdrawn_at',a.withdrawn_at`
const albumPhotoQuery = albumPortfolio + `SELECT jsonb_build_object(` + albumAddressFields + `,
 'id',ph.id,'url',ph.url,'source_url',ph.source_url,'address_evidence_url',ph.address_evidence_url,'license',ph.license,
 'license_url',ph.license_url,'attribution',ph.attribution,'caption',ph.caption),p.id,ph.id
 FROM portfolio a JOIN sources s ON s.id=a.source_id JOIN properties p ON p.id=a.property_id JOIN property_photos ph ON ` + matchingPhotoSQL + `
 WHERE NOT EXISTS(SELECT FROM property_photos prior WHERE prior.property_id=ph.property_id AND prior.url=ph.url AND prior.id<ph.id AND prior.withdrawn_at IS NULL
 AND lower(prior.address)=lower(p.address) AND lower(prior.city)=lower(p.city) AND prior.state=p.state AND (prior.zip='' OR left(prior.zip,5)=left(p.zip,5)))
 AND (p.id,ph.id)>($2::bigint,$3::bigint) AND ($4='all' OR a.relationship_status=$4) ORDER BY p.id,ph.id LIMIT $5`
const validMappedPoint = `p.point IS NOT NULL
 AND ST_Y(p.point::geometry) BETWEEN 18 AND 72 AND (ST_X(p.point::geometry) BETWEEN -180 AND -65 OR (p.state='AK' AND ST_X(p.point::geometry) BETWEEN 170 AND 180))`
const mappedCoordinateMetadata = `'coordinate_precision',CASE WHEN parcel.status='matched' OR p.identity_key LIKE 'boston:parcel:%' THEN 'tax_lot' ELSE 'recorded_point' END,
 'coordinate_source_url',CASE WHEN parcel.status='matched' THEN 'https://data.cityofnewyork.us/resource/64uk-42ks.json?$select=bbl,latitude,longitude&bbl='||parcel.bbl
 WHEN p.identity_key LIKE 'boston:parcel:%' THEN 'https://data.boston.gov/dataset/property-assessment'
 WHEN p.identity_key LIKE 'usda-rd:project:%' THEN 'https://www.sc.egov.usda.gov/data/MFH_section_515.html' END`
const albumLocationQuery = albumPortfolio + `SELECT jsonb_build_object(` + albumAddressFields + `,
 'id',p.id,'lat',ST_Y(p.point::geometry),'lon',ST_X(p.point::geometry),
 ` + mappedCoordinateMetadata + `),p.id,0::bigint
 FROM portfolio a JOIN sources s ON s.id=a.source_id JOIN properties p ON p.id=a.property_id LEFT JOIN nyc_hpd_parcels parcel ON parcel.property_id=p.id
 WHERE (p.id,0::bigint)>($2::bigint,$3::bigint) AND ($4='all' OR a.relationship_status=$4) AND (` + validMappedPoint + `)
 ORDER BY p.id LIMIT $5`

type albumPage struct {
	scope, kind              string
	landlord, property, item int64
	limit                    int
}

func (a albumPage) cursor() string {
	return base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("1:%s:%d:%s:%d:%d", a.kind, a.landlord, a.scope, a.property, a.item)))
}
func parseAlbumPage(params url.Values, kind string, landlord int64) (albumPage, error) {
	a := albumPage{scope: "all", kind: kind, landlord: landlord, limit: 24}
	for k, values := range params {
		if (k != "scope" && k != "limit" && k != "cursor") || len(values) != 1 {
			return a, bad("Invalid album parameter.")
		}
	}
	if params.Has("scope") {
		a.scope = params.Get("scope")
		if a.scope != "all" && a.scope != "current" && a.scope != "historical" {
			return a, bad("Choose all, current or historical relationships.")
		}
	}
	if params.Has("limit") {
		n, e := strconv.Atoi(params.Get("limit"))
		if e != nil || n < 1 || n > 100 {
			return a, bad("limit must be between 1 and 100.")
		}
		a.limit = n
	}
	if params.Has("cursor") {
		raw := params.Get("cursor")
		invalid := bad("Invalid album cursor.")
		if len(raw) > 140 {
			return a, invalid
		}
		b, e := base64.RawURLEncoding.DecodeString(raw)
		if e != nil {
			return a, invalid
		}
		fields := strings.Split(string(b), ":")
		if len(fields) != 6 || fields[0] != "1" || fields[1] != kind || fields[2] != strconv.FormatInt(landlord, 10) || fields[3] != a.scope {
			return a, invalid
		}
		a.property, e = idValue(fields[4])
		if e != nil {
			return a, invalid
		}
		a.item, e = strconv.ParseInt(fields[5], 10, 64)
		if e != nil || kind == "photos" && a.item <= 0 || kind == "mapped-properties" && a.item != 0 {
			return a, invalid
		}
	}
	return a, nil
}
func (s *Server) album(kind, query string) endpoint {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, e := idParam(r)
		if e != nil {
			return e
		}
		a, e := parseAlbumPage(r.URL.Query(), kind, id)
		if e != nil {
			return e
		}
		landlord, e := s.q.FindLandlord(r.Context(), id)
		if e != nil {
			return e
		}
		rows, e := s.DB.Query(r.Context(), query, id, a.property, a.item, a.scope, a.limit+1)
		if e != nil {
			return e
		}
		defer rows.Close()
		list := make([]json.RawMessage, 0, a.limit)
		var next *string
		for rows.Next() {
			var raw json.RawMessage
			var pid, item int64
			if e = rows.Scan(&raw, &pid, &item); e != nil {
				return e
			}
			if len(list) == a.limit {
				v := a.cursor()
				next = &v
				break
			}
			list = append(list, raw)
			a.property = pid
			a.item = item
		}
		if e = rows.Err(); e != nil {
			return e
		}
		w.Header().Set("Cache-Control", "public, max-age=0, s-maxage=30, must-revalidate")
		return send(w, 200, obj{"landlord_id": id, "landlord_name": landlord.Name, "items": list, "next_cursor": next})
	}
}
