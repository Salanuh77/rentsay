package api

// Both projections compare the current address to the publisher's last verified
// address. A correction to the directory cannot silently move an image.
const MatchingPhotoSQL = `ph.property_id=p.id AND ph.withdrawn_at IS NULL AND lower(ph.address)=lower(p.address)
 AND lower(ph.city)=lower(p.city) AND ph.state=p.state AND (ph.zip='' OR left(ph.zip,5)=left(p.zip,5))`

const matchingPhotoSQL = MatchingPhotoSQL

const photoListSQL = `coalesce((SELECT jsonb_agg(to_jsonb(image) ORDER BY image.id) FROM (
 SELECT ph.id,ph.url,ph.source_url,ph.address_evidence_url,ph.license,ph.license_url,ph.attribution,ph.caption FROM property_photos ph
 WHERE ` + matchingPhotoSQL + ` ORDER BY ph.id LIMIT 6) image),'[]'::jsonb)`
