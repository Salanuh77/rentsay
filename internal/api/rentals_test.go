package api

import (
	"net/http/httptest"
	"strings"
	"testing"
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
