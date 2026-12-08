package api

// Source relationships link a tenant to a site address. Do not use a mailing box,
// contact field, or unpublished claim as a building location.
const publicSiteAddress = `length(btrim(p.address)) BETWEEN 2 AND 200 AND p.address ~ '[[:alpha:]]'
 AND length(btrim(p.city)) BETWEEN 1 AND 100 AND p.state ~ '^[A-Z]{2}$'
 AND p.address !~* '([[:cntrl:]@]|https?://|^[[:space:]]*(P[.]?[[:space:]]*O[.]?[[:space:]]*BOX|POST OFFICE BOX)([[:space:]]|[0-9]|$))'
 AND upper(btrim(p.address)) NOT IN ('UNKNOWN','N/A','NONE','NOT AVAILABLE','UNAVAILABLE','ADDRESS NOT AVAILABLE','SCATTERED SITES','VARIOUS')`

func representativePropertyQuery(scope, pattern string) string {
	matchedText := ""
	if pattern != "" {
		matchedText = "(lower(p.address) LIKE " + pattern + " OR lower(p.city) LIKE " + pattern + ") DESC,"
	}
	return `SELECT DISTINCT ON(x.landlord_id) x.landlord_id,jsonb_build_object('id',p.id,'address',p.address,'city',p.city,'state',p.state,'zip',p.zip,'role',x.role,
 'relationship_status','current','verification',x.verification,'source_url',s.url,'source_title',s.title,'nyc_bbl',CASE WHEN p.state='NY' THEN parcel.bbl::text END)
 || CASE WHEN ` + validMappedPoint + ` THEN jsonb_build_object('lat',ST_Y(p.point::geometry),'lon',ST_X(p.point::geometry),` + mappedCoordinateMetadata + `)
 ELSE jsonb_build_object('lat',NULL,'lon',NULL,'coordinate_precision',NULL,'coordinate_source_url',NULL) END AS item
 FROM pick selected JOIN relationships x ON x.landlord_id=selected.id JOIN properties p ON p.id=x.property_id JOIN sources s ON s.id=x.source_id
 LEFT JOIN nyc_hpd_parcels parcel ON parcel.property_id=p.id LEFT JOIN photo_previews pv ON pv.landlord_id=selected.id
 WHERE x.verification IN ('documented','verified') AND x.role IN ('landlord','owner','manager','housing authority','recorded owner') AND ` + currentRelationship + ` AND ` + publicSiteAddress + ` AND ` + scope + `
 ORDER BY x.landlord_id,(pv.property_id=p.id) DESC NULLS LAST,` + matchedText + `(` + validMappedPoint + `) DESC NULLS LAST,(parcel.bbl IS NOT NULL) DESC,` + albumRolePriority + `,p.id,x.id`
}
