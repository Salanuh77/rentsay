package api

import "testing"

func TestNYCReportsRequireCurrentEnabledEvidence(t *testing.T) {
	p := sandboxDB(t)
	h := New(p, Config{})
	sqlFixture(t, p, `INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority)
 VALUES ('ny-fixture','NY','fixture','Registration','https://example.org/registry','https://example.org/legal',5,true,now(),current_date,1);
 INSERT INTO landlords(identity_key,name,kind) VALUES ('current','Current Manager','management organization'),('past','Former Owner','LLC');
 INSERT INTO properties(identity_key,address,city,state,zip)
 VALUES ('site:1','852 EAST 176 STREET','Bronx','NY','10460'),('site:2','852 WEST 176 STREET','Bronx','NY','10460');
 INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence,effective_to)
 VALUES (1,1,'ny-fixture','current','manager','documented',1,NULL),
 (1,1,'ny-fixture','duplicate','manager','documented',1,NULL),
 (2,1,'ny-fixture','past','owner','documented',1,current_date-1),
 (2,1,'ny-fixture','unknown','owner','submitted',1,NULL);
 INSERT INTO ny_rental_opportunities(id,property_id,address,city,zip,deadline,checked_at,units)
 SELECT 'nyc:'||n||':1',1,'852 E 176th St','Bronx','10460',(now() AT TIME ZONE 'America/New_York')::date+days,seen,'[{"bedrooms":1,"monthly_usd_cents":200000}]'
 FROM (VALUES(1,0,now()),(2,-1,now()),(3,1,now()-interval '13 hours')) rows(n,days,seen);`)
	get := func(path string) obj { return fetchFixture(t, h, "/api/"+path) }
	directory := func() obj {
		rows := get("rentals?state=NY")["items"].([]any)
		if len(rows) != 1 {
			t.Fatalf("stale offer in directory: %v", rows)
		}
		return rows[0].(obj)
	}
	reports := func(id string) []any { return get("landlords/" + id)["rental_reports"].([]any) }
	entry := directory()
	if entry["property_id"] != float64(1) || len(entry["landlords"].([]any)) != 1 || len(get("properties/1")["ny_opportunities"].([]any)) != 1 || len(get("properties/2")["ny_opportunities"].([]any)) != 0 {
		t.Fatal(entry)
	}
	if len(reports("1")) != 1 || len(reports("1")[0].(obj)["ny_opportunities"].([]any)) != 1 || len(reports("2")) != 0 {
		t.Fatal("profile eligibility or duplication")
	}
	sqlFixture(t, p, `UPDATE sources SET enabled=false WHERE id='ny-fixture'`)
	if len(directory()["landlords"].([]any)) != 0 || len(reports("1")) != 0 {
		t.Fatal("disabled evidence still active")
	}
	sqlFixture(t, p, `UPDATE sources SET enabled=true WHERE id='ny-fixture';
 INSERT INTO properties(identity_key,address,city,state,zip) VALUES ('dup','852 E 176th St','Bronx','NY','10460')`)
	entry = directory()
	if entry["property_id"] != nil || len(entry["landlords"].([]any)) != 0 || len(reports("1")) != 0 || len(get("properties/1")["ny_opportunities"].([]any)) != 0 {
		t.Fatal("ambiguous street stayed linked", entry)
	}
}
