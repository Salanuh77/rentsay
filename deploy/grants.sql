GRANT SELECT ON sources,landlords,properties,relationships,landlord_aliases,reviews,review_scores,review_categories,rental_listings,housing_violations,verified_representatives,verification_records,landlord_responses,moderation_reports,moderation_audit,accounts,sessions,rate_buckets,entity_candidates TO atlas_api;
GRANT INSERT,UPDATE,DELETE ON accounts,sessions,rate_buckets,review_scores,reviews,moderation_reports,landlord_responses,verified_representatives,verification_records,entity_candidates TO atlas_api;
GRANT INSERT,UPDATE ON sources,landlords,properties,relationships TO atlas_api;
GRANT INSERT ON moderation_audit TO atlas_api;
GRANT SELECT,INSERT,UPDATE,DELETE ON ingestion_jobs,ingestion_pages,source_records TO atlas_worker;
GRANT SELECT,INSERT,UPDATE ON sources,landlords,properties,relationships,rental_registrations TO atlas_worker;
GRANT SELECT ON spatial_ref_sys TO atlas_worker,atlas_api;
GRANT USAGE,SELECT ON ALL SEQUENCES IN SCHEMA public TO atlas_api,atlas_worker;

GRANT SELECT,INSERT,UPDATE,DELETE ON evidence_cleanup TO atlas_api,atlas_worker;
GRANT SELECT ON ingestion_jobs TO atlas_api;

GRANT SELECT ON staff_mail_route TO atlas_api,atlas_worker;
GRANT INSERT(kind,target_id,generation) ON staff_mail_outbox TO atlas_api;
GRANT UPDATE(delivery_key,generation) ON staff_mail_route TO atlas_worker;
GRANT SELECT,UPDATE,DELETE ON staff_mail_outbox TO atlas_worker;

GRANT SELECT ON property_categories TO atlas_api;
GRANT SELECT,INSERT ON property_review_scores TO atlas_api;
GRANT SELECT,INSERT,UPDATE ON directory_submissions TO atlas_api;
