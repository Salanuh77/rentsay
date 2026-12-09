package api

import "testing"

func TestLandlordRentalReportsUseWholeCurrentPortfolio(t *testing.T) {
	p := sandboxDB(t)
	h := New(p, Config{})
	sqlFixture(t, p, `INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority)
 VALUES('fixture','MA','fixture','Rental register','https://example.org/register','https://example.org/legal',55,true,now(),current_date,1);
 INSERT INTO landlords(identity_key,name,kind) VALUES ('current','Current Manager','management organization'),('past','Former Owner','LLC');
 INSERT INTO properties(identity_key,address,city,state,zip)
 SELECT 'site:'||n,n||' Harrison Ave','Boston','MA','02118' FROM generate_series(1,55) n;
 INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence)
 SELECT 1,id,'fixture','current-'||id,'manager','documented',1 FROM properties ORDER BY id;
 INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence,effective_from,effective_to,withdrawn_at)
 VALUES (1,55,'fixture','duplicate','owner','verified',1,NULL,NULL,NULL),
 (2,55,'fixture','former','owner','documented',1,NULL,current_date-1,NULL),
 (2,55,'fixture','withdrawn','manager','documented',1,NULL,NULL,now()),
 (2,1,'fixture','future','manager','verified',1,current_date+1,NULL,NULL),
 (2,1,'fixture','unverified','manager','submitted',1,NULL,NULL,NULL),
 (2,55,'fixture','nonresponsible','recorded owner','documented',1,NULL,NULL,NULL);
 INSERT INTO source_records(source_id,external_id,property_id,hash,seen_run)
 SELECT 'fixture',lpad(id::text,9,'0'),id,'fixture',1 FROM properties WHERE id<54;
 INSERT INTO usda_project_facts(project_id,source_id,property_id,state,report_date,project_name,total_units,vacant_units,unit_mix)
 SELECT external_id,source_id,property_id,'MA',current_date-12,'Pine Grove',10,1,'[{"bedrooms":1,"units":10}]'::jsonb FROM source_records;
 INSERT INTO metrolist_opportunities(id,property_id,street,city,kind,url,listed_on,units)
 VALUES ('first',55,'55 HARRISON AVE','BOSTON','first','https://www.boston.gov/metrolist/search/housing/fixture',current_date-1,'[{"monthly_usd_cents":173700}]');`)
	reports := func(path string) []any { return fetchFixture(t, h, path)["rental_reports"].([]any) }
	rows := reports("/api/landlords/1")
	if len(rows) != 50 || rows[0].(obj)["id"] != float64(55) {
		t.Fatalf("expected prioritized Metrolist beyond portfolio page, got %d reports", len(rows))
	}
	first := rows[0].(obj)
	offers := first["metrolist_opportunities"].([]any)
	if len(offers) != 1 || offers[0].(obj)["units"].([]any)[0].(obj)["monthly_usd_cents"] != float64(173700) || len(first["usda_projects"].([]any)) != 0 {
		t.Fatalf("wrong rental opportunity: %v", first)
	}
	for i, row := range rows[1:] {
		item := row.(obj)
		if item["id"] != float64(i+1) || len(item["usda_projects"].([]any)) != 1 || len(item["metrolist_opportunities"].([]any)) != 0 {
			t.Fatalf("report order or duplication at %d: %v", i, item)
		}
	}
	if got := reports("/api/landlords/2"); len(got) != 0 {
		t.Fatalf("ineligible profile inherited reports: %v", got)
	}
	sqlFixture(t, p, `UPDATE metrolist_opportunities SET checked_at=now()-interval '31 hours';
 DELETE FROM usda_project_facts WHERE property_id>1;`)
	rows = reports("/api/landlords/1?property_cursor=50")
	if len(rows) != 1 || rows[0].(obj)["id"] != float64(1) {
		t.Fatalf("empty or stale reports leaked through: %v", rows)
	}
}
