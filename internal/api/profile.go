package api

import (
	"context"
	"encoding/json"
	"github.com/jackc/pgx/v5"
	"math"
	"net/http"
	"strconv"
)

const propertiesSQL = `SELECT jsonb_build_object('id',p.id,'relationship_id',x.id,'address',p.address,'city',p.city,'state',p.state,'zip',p.zip,'photos',` + photoListSQL + `,
 'lat',ST_Y(p.point::geometry),'lon',ST_X(p.point::geometry),'coordinate_precision',CASE WHEN parcel.status='matched' THEN 'tax_lot' END,
 'coordinate_source_url',CASE WHEN parcel.status='matched' THEN 'https://data.cityofnewyork.us/resource/64uk-42ks.json?$select=bbl,latitude,longitude&bbl='||parcel.bbl END,
 'role',x.role,'reviewable',` + tenantReviewRole + `,'verification',x.verification,'confidence',x.confidence,'source_url',s.url,
 'source_title',s.title,'source_terms_url',s.license_url,'source_record_id',CASE WHEN s.enabled THEN x.external_id END,'observed_at',x.observed_at,'withdrawn_at',x.withdrawn_at,'effective_from',x.effective_from,'effective_to',x.effective_to),x.id
 FROM relationships x JOIN properties p ON p.id=x.property_id JOIN sources s ON s.id=x.source_id LEFT JOIN nyc_hpd_parcels parcel ON parcel.property_id=p.id WHERE x.landlord_id=$1 AND x.id>$2 ORDER BY x.id LIMIT $3`
const reviewsSQL = `SELECT jsonb_build_object('id',r.id,'handle',a.handle,'rating',r.rating,'body',r.body,'would_rent_again',r.would_rent_again,
 'created_at',r.created_at,'property_id',r.property_id,'scores',coalesce((SELECT jsonb_object_agg(category,score) FROM review_scores WHERE review_id=r.id),'{}'::jsonb),
 'property',CASE WHEN p.id IS NOT NULL THEN jsonb_build_object('id',p.id,'address',p.address,'city',p.city,'state',p.state,'zip',p.zip) END,
 'property_scores',coalesce((SELECT jsonb_object_agg(category,score) FROM property_review_scores WHERE review_id=r.id),'{}'::jsonb),
 'verified',EXISTS(SELECT FROM verification_records WHERE review_id=r.id AND verified),'response',(SELECT body FROM landlord_responses WHERE review_id=r.id AND status='published')),r.id
 FROM reviews r JOIN accounts a ON a.id=r.account_id LEFT JOIN properties p ON p.id=r.property_id WHERE r.landlord_id=$1 AND r.status='published' AND ($2::bigint=0 OR r.id<$2) ORDER BY r.id DESC LIMIT $3`
const responsibleRole = `x.verification IN ('verified','documented') AND x.role IN ('landlord','manager','owner','housing authority')`
const PublicRelationshipSQL = `(x.verification IN ('verified','documented') OR (x.verification='submitted' AND EXISTS(
 SELECT FROM directory_submissions ds WHERE ds.relationship_id=x.id AND ds.status='approved')))`
const publicRelationship = PublicRelationshipSQL
const tenantReviewRole = publicRelationship + ` AND x.role IN ('landlord','manager','owner','housing authority')`

const eligibilitySQL = `SELECT EXISTS(SELECT FROM relationships x WHERE x.landlord_id=l.id AND ` + tenantReviewRole + `) OR
 (l.kind NOT IN ('recorded owner','leasing agent') AND NOT EXISTS(SELECT FROM relationships x WHERE x.landlord_id=l.id))
 FROM directory_landlords l WHERE l.id=$1`

const violationsSQL = `SELECT jsonb_build_object('id',v.id,'property_id',v.property_id,'address',p.address,'issued',v.issued,'description',v.description,'source_title',s.title,'source_url',s.url,'source_terms_url',s.license_url,'source_record_id',v.external_id)
 FROM housing_violations v JOIN properties p ON p.id=v.property_id JOIN sources s ON s.id=v.source_id
 WHERE EXISTS(SELECT FROM relationships x WHERE x.landlord_id=$1 AND x.property_id=v.property_id AND ` + responsibleRole + `
 AND v.issued>=x.effective_from AND v.issued<=LEAST(current_date,x.effective_to,x.withdrawn_at::date))
 ORDER BY v.issued DESC,v.id DESC LIMIT 50`
const listingJSON = `jsonb_build_object('id',v.id,'property_id',v.property_id,'address',p.address,'url',v.url,'expires',CASE WHEN s.feed<>'buildium' THEN v.expires END,'source_title',s.title,'source_url',s.url,'source_terms_url',s.license_url,'source_record_id',CASE WHEN s.feed NOT IN ('partner-graphql','buildium') THEN v.external_id END,
 'unit_label',v.unit_label,'bedrooms',v.bedrooms,'bathrooms',v.bathrooms,'monthly_usd_cents',v.monthly_usd_cents)`
const listingsSQL = `SELECT ` + listingJSON + `
 FROM public_rental_listings v JOIN properties p ON p.id=v.property_id JOIN sources s ON s.id=v.source_id
 WHERE expires>=current_date AND EXISTS(SELECT FROM relationships x WHERE x.landlord_id=$1 AND x.property_id=v.property_id AND ` + responsibleRole + ` AND ` + currentRelationship + `)
 ORDER BY v.id DESC LIMIT 50`

// Resolve reports across the whole current portfolio. Apply the address limit
// before expanding publishers' data, even on later relationship pages.
const rentalReportsSQL = `WITH portfolio AS MATERIALIZED (
 SELECT DISTINCT x.property_id FROM relationships x JOIN sources s ON s.id=x.source_id AND s.enabled
 WHERE x.landlord_id=$1 AND ` + responsibleRole + ` AND ` + currentRelationship + `
), reports AS (
 SELECT a.property_id,0 priority FROM portfolio a JOIN current_metrolist_opportunities m USING(property_id)
 UNION ALL
 SELECT a.property_id,0 priority FROM portfolio a JOIN current_ny_rental_opportunities n USING(property_id)
 UNION ALL
 SELECT a.property_id,1 priority FROM portfolio a JOIN usda_project_facts f USING(property_id)
 JOIN properties site ON site.id=a.property_id AND site.state=f.state
), selected AS MATERIALIZED (
 SELECT property_id,min(priority) priority FROM reports GROUP BY property_id
 ORDER BY priority,property_id LIMIT 50
)
SELECT jsonb_build_object('id',p.id,'address',p.address,'city',p.city,'state',p.state,
 'usda_projects',` + usdaProjectsSQL + `,'metrolist_opportunities',` + metrolistOpportunitiesSQL + `,'ny_opportunities',` + nyOpportunitiesSQL + `)
FROM selected r JOIN properties p ON p.id=r.property_id ORDER BY r.priority,p.id`

func (s *Server) profile(w http.ResponseWriter, r *http.Request) error {
	id, e := idParam(r)
	if e != nil {
		return e
	}
	ctx := r.Context()
	property, review := int64(0), int64(0)
	for param, target := range map[string]*int64{"property_cursor": &property, "review_cursor": &review} {
		if raw := r.URL.Query().Get(param); raw != "" {
			*target, e = idValue(raw)
			if e != nil {
				return e
			}
		}
	}
	tx, e := s.DB.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	l, e := s.q.WithTx(tx).FindLandlord(ctx, id)
	if e != nil {
		return e
	}
	var reviewable, communitySubmitted bool
	if e = tx.QueryRow(ctx, eligibilitySQL, id).Scan(&reviewable); e != nil {
		return e
	}
	if e = tx.QueryRow(ctx, "SELECT EXISTS(SELECT FROM directory_submissions WHERE landlord_id=$1 AND status='approved')", id).Scan(&communitySubmitted); e != nil {
		return e
	}
	var rating *float64
	if l.ReviewCount > 0 {
		v := math.Round(100*float64(l.RatingSum)/float64(l.ReviewCount)) / 100
		rating = &v
	}
	props, pnext, e := pageRows(ctx, tx, propertiesSQL, id, property, 50)
	if e != nil {
		return e
	}
	reviews, rnext, e := pageRows(ctx, tx, reviewsSQL, id, review, 20)
	if e != nil {
		return e
	}
	out := obj{"id": id, "name": l.Name, "kind": l.Kind, "rating": rating, "reviewable": reviewable, "community_submitted": communitySubmitted, "review_count": l.ReviewCount, "properties": props, "reviews": reviews, "next_property_cursor": pnext, "next_review_cursor": rnext}
	for key, sql := range map[string]string{"violations": violationsSQL, "listings": listingsSQL, "rental_reports": rentalReportsSQL} {
		rows, e := tx.Query(ctx, sql, id)
		if e != nil {
			return e
		}
		out[key], e = jsonRows(rows)
		if e != nil {
			return e
		}
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	w.Header().Set("Cache-Control", "public, max-age=0, s-maxage=30, must-revalidate")
	return send(w, 200, out)
}
func pageRows(ctx context.Context, tx pgx.Tx, sql string, id, cursor int64, n int) ([]json.RawMessage, *string, error) {
	rows, e := tx.Query(ctx, sql, id, cursor, n+1)
	if e != nil {
		return nil, nil, e
	}
	defer rows.Close()
	list := []json.RawMessage{}
	var last int64
	var next *string
	for rows.Next() {
		var raw json.RawMessage
		var rowID int64
		if e = rows.Scan(&raw, &rowID); e != nil {
			return nil, nil, e
		}
		if len(list) == n {
			v := strconv.FormatInt(last, 10)
			next = &v
			break
		}
		list = append(list, raw)
		last = rowID
	}
	return list, next, rows.Err()
}
