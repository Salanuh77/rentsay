-- Hide stale snapshots, including from property and landlord pages.
CREATE OR REPLACE VIEW public_rental_listings AS
SELECT l.id,l.property_id,l.source_id,l.external_id,l.url,l.expires,
 CASE WHEN (a.fields&1)>0 THEN u.label END AS unit_label,
 CASE WHEN (a.fields&2)>0 THEN u.bedrooms END AS bedrooms,
 CASE WHEN (a.fields&2)>0 THEN u.bathrooms END AS bathrooms,
 CASE WHEN (a.fields&4)>0 THEN l.monthly_usd_cents END AS monthly_usd_cents
FROM rental_listings l JOIN sources s ON s.id=l.source_id
LEFT JOIN partner_listing_agreements a ON a.source_id=l.source_id
LEFT JOIN rental_units u ON u.id=l.unit_id
WHERE l.withdrawn_at IS NULL AND (s.feed NOT IN ('partner-graphql','buildium') OR (a.active AND a.display_until>now() AND l.expires>=current_date
  AND (s.feed<>'buildium' OR s.last_success>now()-interval '12 hours')));
