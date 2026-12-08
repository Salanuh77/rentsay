package api

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"reflect"
	"testing"
)

func TestDiscoverCategoryOrderAcrossPages(t *testing.T) {
	p := sandboxDB(t)
	h := New(p, Config{})
	sqlFixture(t, p, `INSERT INTO landlords(identity_key,name,kind) VALUES
 ('public','Harbor Authority','housing authority'),('mgr','Harbor Management','management organization'),('corp','Harbor Corp','corporation'),('person','Harbor Resident','individual'),
 ('llc','Harbor LLC','LLC'),('person-2','Harbor Authority Services','individual'),('untyped','Harbor Parcel','recorded owner'),('outside','Harbor Outside','individual');
 INSERT INTO properties(identity_key,address,city,state,zip,point) VALUES ('one','91 Harbor Street','Baltimore','MD','21202',ST_SetSRID(ST_MakePoint(-76.61,39.29),4326)),
 ('two','91 Harbor Street Extension','Baltimore','MD','21202',ST_SetSRID(ST_MakePoint(-76.61,39.29),4326)),('far','92 Harbor Street','Portland','OR','97201',ST_SetSRID(ST_MakePoint(-122.67,45.52),4326));
 INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority) VALUES ('s','MD','f','test','test','test',3,true,now(),current_date,1);
 INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence) SELECT id,CASE WHEN id=8 THEN 3 WHEN id=1 THEN 1 ELSE 2 END,'s','record'||id,'manager','documented',1 FROM landlords;`)
	check := func(filter string, expect []int) {
		t.Helper()
		var result []int
		path := "/api/landlords?limit=2" + filter
		for pages := 0; pages <= len(expect); pages++ {
			out := fetchFixture(t, h, path)
			for _, v := range out["items"].([]any) {
				result = append(result, int(v.(map[string]any)["id"].(float64)))
			}
			cursor, ok := out["next_cursor"].(string)
			if !ok {
				break
			}
			path = fmt.Sprintf("/api/landlords?limit=2%s&cursor=%s", filter, url.QueryEscape(cursor))
		}
		if !reflect.DeepEqual(result, expect) {
			t.Fatalf("%s: page IDs %v, expected %v", filter, result, expect)
		}
	}
	check("", []int{4, 6, 8, 2, 3, 5, 1, 7})
	check("&group=companies", []int{2, 3, 5})
	check("&group=people&state=MD", []int{4, 6})
	check("&group=authorities&lat=39.29&lon=-76.61&radius_km=5", []int{1})
	check("&group=other&q=Harbor", []int{7})
	firstCompanyPage := fetchFixture(t, h, "/api/landlords?group=companies&limit=1")
	for _, path := range []string{"/api/landlords?group=groups", "/api/landlords?group=people&cursor=" + url.QueryEscape(firstCompanyPage["next_cursor"].(string))} {
		response := httptest.NewRecorder()
		h.ServeHTTP(response, httptest.NewRequest("GET", path, nil))
		if response.Code != 400 {
			t.Fatalf("group validation %s returned %d", path, response.Code)
		}
	}
	check("&q=Harbor&state=MD", []int{4, 6, 2, 3, 5, 1, 7})
	check("&lat=39.29&lon=-76.61&radius_km=5", []int{4, 6, 2, 3, 5, 1, 7})
	for _, q := range []string{"Harbor Authority", "91 Harbor Street"} {
		page := fetchFixture(t, h, "/api/landlords?limit=1&state=MD&q="+url.QueryEscape(q))
		if item := page["items"].([]any)[0].(map[string]any); item["id"] != float64(1) {
			t.Fatalf("exact %q matched %v first", q, item)
		}
	}
}
