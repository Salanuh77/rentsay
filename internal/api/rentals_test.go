package api

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestRentalFilters(t *testing.T) {
	for _, q := range []string{"state=ZZ", "state=Massachusetts", "limit=0", "limit=101", "offset=-1", "offset=2147483648", "kind=expired", "city=%00", "city=%FF", "city=" + strings.Repeat("a", 101)} {
		w := httptest.NewRecorder()
		err := (&Server{}).rentals(w, httptest.NewRequest("GET", "/api/rentals?"+q, nil))
		if err == nil {
			t.Errorf("accepted %s", q)
		}
	}
}

func TestRentalDirectory(t *testing.T) {
	p := sandboxDB(t)
	h := New(p, Config{})
	sqlFixture(t, p, `
 INSERT INTO metrolist_opportunities(id,city,street,kind,url,listed_on,checked_at,units)
 SELECT id,'BOSTON',id||' MAIN ST',kind,'https://www.boston.gov/metrolist/search/housing/'||id,
 current_date-2,checked,'[{"bedrooms":1,"monthly_usd_cents":124500}]'::jsonb
 FROM (VALUES ('3','waitlist',now()),('2','first',now()),('1','first',now()),
 ('4','first',now()-interval '31 hours')) AS rows(id,kind,checked);
 `)
	get := func(q string) obj { return fetchFixture(t, h, "/api/rentals?"+q) }
	first := get("state=ma&limit=1&city=ost")
	if first["total"] != float64(3) || first["next_offset"] != float64(1) {
		t.Fatal(first)
	}
	entry := first["items"].([]any)[0].(obj)
	if entry["id"] != "ma:1" || entry["property_id"] != nil || len(entry["landlords"].([]any)) != 0 || entry["source_title"] != "Boston Metrolist" || entry["position"] != nil {
		t.Fatal(entry)
	}
	last := get("offset=1&limit=2")
	items := last["items"].([]any)
	if last["next_offset"] != nil || len(items) != 2 || items[0].(obj)["id"] != "ma:2" || items[1].(obj)["kind"] != "waitlist" {
		t.Fatal(last)
	}
	for q, want := range map[string]int{"city=%25": 0, "state=NY": 0, "kind=waitlist": 1, "kind=first": 2, "kind=lottery": 0, "offset=3": 0} {
		page := get(q)
		if len(page["items"].([]any)) != want || page["next_offset"] != nil {
			t.Fatalf("%s: %v", q, page)
		}
		if q == "offset=3" && page["total"] != float64(3) {
			t.Fatal(page)
		}
	}
}

func TestRentalsCrossMarketOrdering(t *testing.T) {
	p := sandboxDB(t)
	h := New(p, Config{})
	sqlFixture(t, p, `
 INSERT INTO metrolist_opportunities(id,city,street,kind,url,listed_on,units)
 SELECT id,'CAMBRIDGE',id||' MAIN ST',kind,'https://www.boston.gov/metrolist/search/housing/'||id,
 current_date-2,'[{"bedrooms":0}]'::jsonb
 FROM (VALUES ('31','waitlist'),('32','first')) AS rows(id,kind);
 INSERT INTO ny_rental_opportunities(id,address,city,zip,deadline,units)
 SELECT 'nyc:'||i||':1','11 Park St','Brooklyn','11201',current_date+days,'[{"bedrooms":1,"monthly_usd_cents":121000}]'::jsonb
 FROM (VALUES (1,10),(2,3),(3,-2)) AS rows(i,days);`)
	result := fetchFixture(t, h, "/api/rentals")
	rows := result["items"].([]any)
	if len(rows) != 4 || result["total"] != float64(4) {
		t.Fatal(result)
	}
	for i, id := range []string{"ma:32", "ny:nyc:2:1", "ny:nyc:1:1", "ma:31"} {
		if rows[i].(obj)["id"] != id {
			t.Fatal(rows)
		}
	}
	page := fetchFixture(t, h, "/api/rentals?city=Brooklyn&state=NY&kind=lottery&limit=1&offset=1")
	entry := page["items"].([]any)[0].(obj)
	if page["total"] != float64(2) || page["next_offset"] != nil || entry["source_title"] != "NYC Housing Connect" || entry["listed_on"] != nil || entry["income_restricted"] != nil || entry["url"] != "https://housingconnect.nyc.gov/PublicWeb/details/1" {
		t.Fatal(page)
	}
}

func TestRentalAdvertisements(t *testing.T) {
	pool := sandboxDB(t)
	h := New(pool, Config{})
	sqlFixture(t, pool, `
    INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority,last_success)
    SELECT id,state,feed,title,'https://publisher.example.org/'||id,'https://publisher.example.org/terms/'||id,
       1,enabled,now(),current_date,1,date_trunc('second',now()-interval '2 hours')
    FROM (VALUES
      ('ma','MA','partner-graphql','Massachusetts partner',false),
      ('ny','NY','buildium','Example management office',false),
      ('md','MD','partner-graphql','Outside scope',false),
      ('none','NY','buildium','No agreement',false),
      ('registry','MA','registration','Public source',true)
    ) AS scope(id,state,feed,title,enabled);
    INSERT INTO partner_listing_agreements(source_id,endpoint_hash,listing_host,display_until,fields,active)
    SELECT id,'x','publisher.example.org',now()+interval '1 day',7,true FROM sources WHERE id IN ('ma','ny','md');
    INSERT INTO properties(identity_key,address,city,state,zip) VALUES
      ('a','15 Aspen Road','Salem','MA','01970'),
      ('b','8 Elm St','Buffalo','NY','14201'),
      ('c','10 Pine St','Baltimore','MD','21201');
    INSERT INTO landlords(identity_key,name,kind) VALUES
      ('landlord','Elm Housing LLC','LLC'),('historic','Former Company','LLC');
    INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence,effective_to)
    VALUES (1,1,'registry','ma-owner','recorded owner','documented',1,NULL),
           (1,2,'registry','ny-manager','manager','verified',1,NULL),
           (1,2,'registry','ny-duplicate','manager','verified',1,NULL),
           (2,2,'registry','ny-record','recorded owner','documented',1,NULL),
           (2,2,'registry','ny-old','manager','documented',1,current_date-1),
           (2,2,'registry','ny-submitted','owner','submitted',1,NULL);
    INSERT INTO rental_units(property_id,unit_ref,source_id,external_id,label,bedrooms,bathrooms,updated_at)
    SELECT id,'internal-'||id,lower(state),'private-unit-'||id,'2A',0,1.5,now() FROM properties;
    INSERT INTO rental_listings(property_id,source_id,external_id,url,expires,unit_id,monthly_usd_cents)
    SELECT property_id,source_id,'private-ref-'||id,'https://publisher.example.org/rental/'||property_id,
       current_date+1,id,185000 FROM rental_units ORDER BY property_id;
    INSERT INTO rental_listings(property_id,source_id,external_id,url,expires)
    VALUES (2,'none','unlicensed','https://publisher.example.org/no-license',current_date+1),
           (1,'ny','wrong-state','https://publisher.example.org/wrong-state',current_date+1);
    INSERT INTO metrolist_opportunities(id,city,street,kind,url,listed_on,units)
    VALUES ('1','SALEM','7 MAIN ST','first','https://www.boston.gov/metrolist/search/housing/test',
       current_date-1,'[{"bedrooms":2}]'::jsonb);
    `)
	get := func(query string) []any { return fetchFixture(t, h, "/api/rentals?"+query)["items"].([]any) }
	directory := get("")
	if len(directory) != 3 || directory[0].(obj)["kind"] != "advertised" || directory[1].(obj)["kind"] != "advertised" || directory[2].(obj)["kind"] != "first" {
		t.Fatal(directory)
	}
	if len(get("kind=advertised&state=MD")) != 0 || len(get("kind=advertised&city=alem")) != 1 {
		t.Fatal("state or city filtering failed")
	}
	ma := get("kind=advertised&state=MA")[0].(obj)
	if ma["landlords"].([]any)[0].(obj)["role"] != "recorded owner" {
		t.Fatal(ma)
	}
	ny := get("kind=advertised&state=NY")[0].(obj)
	if ny["id"] != "partner:2" || ny["property_id"] != float64(2) || ny["source_title"] != "Example management office" ||
		ny["url"] != "https://publisher.example.org/rental/2" || ny["source_url"] != "https://publisher.example.org/ny" ||
		ny["source_terms_url"] != "https://publisher.example.org/terms/ny" || ny["listed_on"] != nil || ny["deadline"] != nil ||
		ny["income_restricted"] != nil || ny["expires"] == nil || strings.Contains(fmt.Sprint(ny), "private-") {
		t.Fatal(ny)
	}
	var observed time.Time
	if err := pool.QueryRow(t.Context(), "SELECT last_success FROM sources WHERE id='ny'").Scan(&observed); err != nil {
		t.Fatal(err)
	}
	checked, err := time.Parse(time.RFC3339, ny["checked_at"].(string))
	if err != nil || !checked.Equal(observed) {
		t.Fatal(ny)
	}
	roles := ny["landlords"].([]any)
	if len(roles) != 1 || roles[0].(obj)["role"] != "manager" || roles[0].(obj)["name"] != "Elm Housing LLC" {
		t.Fatal(roles)
	}
	unit := ny["units"].([]any)[0].(obj)
	if unit["monthly_usd_cents"] != float64(185000) || unit["bedrooms"] != float64(0) || unit["bathrooms"] != 1.5 || unit["unit_label"] != "2A" {
		t.Fatal(unit)
	}
	sqlFixture(t, pool, `UPDATE partner_listing_agreements SET fields=0 WHERE source_id='ny';
        UPDATE sources SET enabled=false WHERE id='registry'`)
	masked := get("kind=advertised&state=NY")[0].(obj)
	if len(masked["landlords"].([]any)) != 0 {
		t.Fatal(masked)
	}
	for key, value := range masked["units"].([]any)[0].(obj) {
		if value != nil {
			t.Fatalf("unlicensed field %s was %v", key, value)
		}
	}
	sqlFixture(t, pool, `UPDATE sources SET last_success=now()-interval '13 hours' WHERE feed='buildium'`)
	if rows := get("kind=advertised"); len(rows) != 1 || rows[0].(obj)["state"] != "MA" {
		t.Fatal(rows)
	}
	sqlFixture(t, pool, `UPDATE sources SET last_success=now() WHERE feed='buildium'`)
	for _, mutation := range []string{
		"UPDATE rental_listings SET withdrawn_at=now()",
		"UPDATE rental_listings SET expires=current_date-1",
		"UPDATE partner_listing_agreements SET active=false",
		"UPDATE partner_listing_agreements SET display_until=now()-interval '1 second'",
	} {
		sqlFixture(t, pool, `UPDATE rental_listings SET withdrawn_at=NULL, expires=current_date+1;
          UPDATE partner_listing_agreements SET active=true,display_until=now()+interval '1 day';`+mutation)
		if rows := get("kind=advertised"); len(rows) != 0 {
			t.Fatalf("%s left stale advertisements: %v", mutation, rows)
		}
	}
}
