package api

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestFullPortfolioAlbum(t *testing.T) {
	p := sandboxDB(t)
	h := New(p, Config{})
	sqlFixture(t, p, `
 INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority) VALUES ('a','MA','test','Test roll','https://example.org/roll','https://example.org/terms',60,true,now(),current_date,1);
 INSERT INTO landlords(identity_key,name,kind) VALUES ('a','Harbor fixtures','LLC'),('b','Other fixtures','LLC'),('nyc-hpd:contact:test-hidden','###','individual');
 INSERT INTO properties(identity_key,address,city,state,zip,point)
 SELECT 'p'||s,s||' Test Rd','Example','MA','01999',CASE WHEN s<>53 THEN ST_SetSRID(ST_MakePoint(-71,42),4326)::geography END FROM generate_series(1,60) s;
 INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,effective_from,effective_to,confidence)
 SELECT CASE WHEN id=60 THEN 2 ELSE 1 END,id,'a','claim'||id,'manager',CASE WHEN id=58 THEN 'submitted' ELSE 'documented' END,
 CASE WHEN id=59 THEN current_date+1 ELSE current_date-100 END,CASE WHEN id=52 THEN current_date-1 END,1 FROM properties;
 INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,effective_from,effective_to,confidence)
 VALUES(1,51,'a','old owner','owner','documented',current_date-200,current_date-101,1),(1,51,'a','current owner','owner','documented',current_date-100,NULL,1);
 INSERT INTO property_photo_sync(publisher) VALUES('fixture');
 INSERT INTO property_photos(property_id,publisher,external_key,address,city,state,zip,url,source_url,address_evidence_url,license,license_url,attribution,caption,checked_at,withdrawn_at)
 SELECT p.id,'fixture',p.id||'/'||i,CASE WHEN p.id=54 THEN 'Unknown address' ELSE p.address END,p.city,p.state,p.zip,'https://example.org/pic/'||p.id||'/'||i,'https://example.org/source','https://example.org/evidence','CC BY','https://example.org/terms','Fixture photographer','Fixture exterior',now(),CASE WHEN p.id=55 THEN now() END
 FROM properties p CROSS JOIN generate_series(1,8) i WHERE p.id IN(51,52,54,55,58,59,60) AND (p.id=51 OR i=1);
 INSERT INTO property_photos(property_id,publisher,external_key,address,city,state,zip,url,source_url,address_evidence_url,license,license_url,attribution,caption,checked_at)
 SELECT property_id,publisher,'duplicate-file',address,city,state,zip,url,source_url,address_evidence_url,license,license_url,attribution,caption,checked_at FROM property_photos WHERE property_id=51 ORDER BY id LIMIT 1;
 UPDATE properties SET point=ST_SetSRID(ST_MakePoint(0,0),4326)::geography WHERE id=56;`)
	album := func(kind, params string) map[string]any {
		return fetchFixture(t, h, "/api/landlords/1/"+kind+"?"+params)
	}
	ids := map[float64]bool{}
	cursor := ""
	count := 0
	first := ""
	for {
		out := album("photos", "limit=3"+cursor)
		if out["landlord_name"] != "Harbor fixtures" || out["landlord_id"] != float64(1) {
			t.Fatal("album subject missing")
		}
		for _, v := range out["items"].([]any) {
			x := v.(map[string]any)
			id := x["id"].(float64)
			pid := int(x["property_id"].(float64))
			if ids[id] || pid != 51 && pid != 52 || x["attribution"] != "Fixture photographer" || x["address_evidence_url"] != "https://example.org/evidence" || x["license"] != "CC BY" {
				t.Fatalf("bad photo row %+v", x)
			}
			if pid == 51 && (x["relationship_status"] != "current" || x["role"] != "owner") || pid == 52 && x["relationship_status"] != "historical" {
				t.Fatalf("incorrect status %+v", x)
			}
			ids[id] = true
			count++
		}
		if out["next_cursor"] == nil {
			break
		}
		next := out["next_cursor"].(string)
		if first == "" {
			first = next
		}
		cursor = "&cursor=" + url.QueryEscape(next)
	}
	if count != 9 {
		t.Fatalf("expected nine uncapped portfolio photos, got %d", count)
	}
	if len(album("photos", "scope=historical")["items"].([]any)) != 1 {
		t.Fatal("historical scope duplicated a current property")
	}
	locations := album("mapped-properties", "limit=100")
	items := locations["items"].([]any)
	if len(items) != 55 {
		t.Fatalf("expected 55 unique mapped public properties, got %d", len(items))
	}
	for _, v := range items {
		x := v.(map[string]any)
		if x["lat"] != float64(42) || x["lon"] != float64(-71) || x["id"] != x["property_id"] {
			t.Fatalf("invalid mapped property %+v", x)
		}
	}
	for _, route := range []string{"1/photos?limit=0", "1/photos?scope=upcoming", "1/photos?scope=all&scope=current", "1/photos?cursor=invalid", "1/photos?role=owner", "1/mapped-properties?cursor=" + first, "2/photos?cursor=" + first, "1/photos?scope=current&cursor=" + first, "3/photos", "999/photos"} {
		r := httptest.NewRecorder()
		h.ServeHTTP(r, httptest.NewRequest("GET", "/api/landlords/"+route, nil))
		if r.Code != 400 && r.Code != 404 {
			t.Errorf("%s HTTP %d", route, r.Code)
		}
	}
	for _, kind := range []string{"photos", "mapped-properties"} {
		path := fmt.Sprintf("/api/landlords/%d/%s", 999, kind)
		res := httptest.NewRecorder()
		h.ServeHTTP(res, httptest.NewRequest("GET", path, nil))
		if res.Code != 404 {
			t.Fatalf("missing album: %d", res.Code)
		}
	}
}
