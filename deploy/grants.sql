GRANT SELECT ON sources,landlords,properties,relationships,landlord_aliases,reviews,review_scores,review_categories,rental_listings,housing_violations,verified_representatives,verification_records,landlord_responses,moderation_reports,moderation_audit,accounts,sessions,rate_buckets,entity_candidates TO atlas_api;
GRANT SELECT, INSERT ON landlord_ids TO atlas_api,atlas_worker;
REVOKE UPDATE ON landlord_ids FROM atlas_api,atlas_worker;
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
GRANT SELECT ON property_amenity_facts TO atlas_api;
GRANT SELECT,INSERT,UPDATE,DELETE ON property_amenity_facts TO atlas_worker;
GRANT SELECT,INSERT,UPDATE ON property_amenity_refreshes TO atlas_worker;
GRANT SELECT ON public_rental_listings TO atlas_api;
REVOKE SELECT ON rental_listings FROM atlas_api;
GRANT SELECT,INSERT,UPDATE ON partner_listing_agreements TO atlas_worker;
GRANT SELECT,INSERT,UPDATE,DELETE ON rental_listings,rental_units,partner_listing_versions TO atlas_worker;
GRANT SELECT,INSERT ON property_review_scores TO atlas_api;
GRANT SELECT,INSERT,UPDATE ON directory_submissions TO atlas_api;
GRANT SELECT ON property_photos TO atlas_api;
GRANT SELECT ON nyc_hpd_parcels TO atlas_api;
GRANT SELECT ON directory_landlords TO atlas_api,atlas_worker;
GRANT SELECT,INSERT,UPDATE ON nyc_hpd_parcels TO atlas_worker;
GRANT SELECT,INSERT,UPDATE ON property_photos,property_photo_sync TO atlas_worker;
GRANT SELECT,INSERT,UPDATE,DELETE ON photo_discovery_scans,photo_discovery_records TO atlas_worker;
GRANT SELECT,UPDATE ON photo_publisher_pacing TO atlas_worker;

GRANT SELECT, INSERT ON sponsorship_inquiries,sponsorships TO atlas_api;
GRANT UPDATE(stopped_at,outbound_visits) ON sponsorships TO atlas_api;
REVOKE ALL ON SEQUENCE sponsorship_inquiries_id_seq,sponsorships_id_seq FROM atlas_worker;

GRANT SELECT,INSERT,UPDATE,DELETE ON housing_violations TO atlas_worker;
GRANT SELECT,INSERT,UPDATE,DELETE ON auth_email_challenges,auth_google_attempts TO atlas_api;
GRANT SELECT,UPDATE,DELETE ON auth_email_challenges TO atlas_worker;
GRANT SELECT ON census_boundary_sources,census_geographies,census_boundary_parts,property_census_geographies TO atlas_api;
GRANT SELECT,INSERT,UPDATE,DELETE ON census_boundary_sources,census_geographies,census_boundary_parts TO atlas_worker;
GRANT SELECT ON ma_apartment_assessments,ma_rental_assessments TO atlas_api;
GRANT SELECT,INSERT,DELETE ON ma_apartment_assessments,ma_rental_assessments TO atlas_worker;
GRANT SELECT,INSERT,UPDATE ON tenant_photos TO atlas_api;
GRANT SELECT ON usda_project_facts TO atlas_api;
GRANT SELECT,INSERT,UPDATE,DELETE ON usda_project_facts TO atlas_worker;
GRANT SELECT ON current_metrolist_opportunities TO atlas_api;
GRANT SELECT,INSERT,DELETE ON metrolist_opportunities TO atlas_worker;
GRANT SELECT,UPDATE ON metrolist_refresh TO atlas_worker;
GRANT SELECT ON current_ny_rental_opportunities TO atlas_api;
GRANT SELECT,INSERT,UPDATE,DELETE ON ny_rental_opportunities,ny_rental_refresh TO atlas_worker;
