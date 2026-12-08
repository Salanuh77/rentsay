package graph

import "github.com/Salanuh77/landlord-atlas/internal/api"

// Every batch query selects a stable cursor ID followed by its public projection.
// The parent keys and pagination bounds come from the request-scoped loader.
const propertyFields = `jsonb_build_object('id',p.id::text,'address',p.address,'city',p.city,'state',p.state,'zip',p.zip)`
const landlordFields = `jsonb_build_object('id',l.id::text,'name',l.name,'kind',l.kind,'reviewCount',l.review_count)`
const landlordSQL = `SELECT l.id,` + landlordFields + ` FROM directory_landlords l WHERE l.id=k.parent`
const propertySQL = `SELECT p.id,` + propertyFields + ` FROM properties p WHERE p.id=k.parent`
const regionSQL = `SELECT 1::bigint,jsonb_build_object('dataset',g.dataset,'geoid',g.geoid,'name',g.name)
 FROM census_geographies g WHERE g.dataset=k.dataset AND g.geoid=k.geoid`
const regionProperties = `SELECT p.id,` + propertyFields + ` FROM property_census_geographies m JOIN properties p ON p.id=m.property_id
 WHERE m.dataset=k.dataset AND m.geoid=k.geoid AND p.id>k.cursor ORDER BY p.id`
const relationshipSelect = `SELECT x.id,jsonb_build_object('id',x.id::text,'role',x.role,'verification',x.verification,'confidence',x.confidence,
 'observedAt',x.observed_at,'effectiveFrom',x.effective_from,'effectiveTo',x.effective_to,'withdrawnAt',x.withdrawn_at,
 'sourceURL',s.url,'landlord',` + landlordFields + `,'property',` + propertyFields + `) FROM relationships x
 JOIN directory_landlords l ON l.id=x.landlord_id JOIN properties p ON p.id=x.property_id JOIN sources s ON s.id=x.source_id
 WHERE ` + api.PublicRelationshipSQL + ` AND x.id>k.cursor AND `
const landlordRelationships = relationshipSelect + `x.landlord_id=k.parent ORDER BY x.id`
const propertyRelationships = relationshipSelect + `x.property_id=k.parent ORDER BY x.id`
const reviews = `SELECT r.id,jsonb_build_object('id',r.id::text,'handle',a.handle,'rating',r.rating,'body',r.body,
 'wouldRentAgain',r.would_rent_again,'property',CASE WHEN p.id IS NOT NULL THEN ` + propertyFields + ` END,
 'propertyScores',COALESCE((SELECT jsonb_agg(jsonb_build_object('category',score.category,'score',score.score) ORDER BY score.category)
 FROM property_review_scores score WHERE score.review_id=r.id),'[]'))
 FROM reviews r JOIN accounts a ON a.id=r.account_id LEFT JOIN properties p ON p.id=r.property_id
 WHERE r.landlord_id=k.parent AND r.status='published' AND r.id>k.cursor ORDER BY r.id`
const images = `SELECT ph.id,jsonb_build_object('id',ph.id::text,'url',ph.url,'sourceURL',ph.source_url,'license',ph.license,
 'licenseURL',ph.license_url,'attribution',ph.attribution,'addressEvidenceURL',ph.address_evidence_url)
 FROM properties p JOIN property_photos ph ON ` + api.MatchingPhotoSQL + ` WHERE p.id=k.parent AND ph.id>k.cursor ORDER BY ph.id`
const listings = `SELECT v.id,jsonb_build_object('id',v.id::text,'url',v.url,'expires',v.expires,'sourceURL',s.url,
 'unitLabel',v.unit_label,'bedrooms',v.bedrooms,'bathrooms',v.bathrooms,'monthlyRentUSD',v.monthly_usd_cents::numeric/100,
 'status',CASE WHEN v.expires>=current_date THEN 'active' ELSE 'expired' END)
 FROM public_rental_listings v JOIN sources s ON s.id=v.source_id WHERE v.property_id=k.parent AND v.id>k.cursor ORDER BY v.id`
