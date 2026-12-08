CREATE INDEX reviews_published_at_property ON reviews(property_id, id DESC)
 WHERE status = 'published' AND property_id IS NOT NULL;
