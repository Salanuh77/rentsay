package api

import (
	"fmt"
	"net/http/httptest"
	"net/url"
	"testing"
)

func TestNearbyPropertyCardsAndAlbumLinks(t *testing.T) {
	p := sandboxDB(t)
	h := New(p, Config{})
	sqlFixture(t, p, `INSERT INTO properties(identity_key,address,city,state,zip,point) VALUES
 ('a','1 Maple Street','Portland','ME','04101',ST_SetSRID(ST_MakePoint(-70,43),4326)),
 ('b','2 Maple Street','Portland','ME','04101',ST_SetSRID(ST_MakePoint(-70,43),4326)),
 ('c','3 Maple Street','Portland','ME','04101',ST_SetSRID(ST_MakePoint(-70.01,43),4326)),
 ('d','4 Maple Street','Portland','ME','04101',NULL),('far','5 Maple Street','Portland','OR','97201',ST_SetSRID(ST_MakePoint(-122.67,45.52),4326));
 INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority)
 VALUES('s','ME','test','Roll','https://example.org/roll','https://example.org/terms',3,true,now(),current_date,1);
 INSERT INTO landlords(identity_key,name,kind) VALUES('past','Old Record','LLC'),('active','Active Record','LLC'),('future','Future Record','LLC');
 INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence,withdrawn_at,effective_from) VALUES
 (1,2,'s','ended','owner','documented',1,now(),NULL),(2,2,'s','active','manager','documented',1,NULL,NULL),(3,2,'s','future','owner','verified',1,NULL,current_date+1);
 INSERT INTO property_photo_sync(publisher) VALUES('p');
 INSERT INTO property_photos(property_id,publisher,external_key,address,city,state,zip,url,source_url,address_evidence_url,license,license_url,attribution,caption,checked_at)
 SELECT id,'p','2',address,city,state,zip,'https://example.org/pic','https://example.org/s','https://example.org/e','CC0','https://example.org/l','Artist','Fixture',now() FROM properties WHERE id=2;`)
	base := "/api/properties?lat=43&lon=-70&radius_km=2"
	first := fetchFixture(t, h, base+"&limit=1")
	rows := first["items"].([]any)
	firstCard := rows[0].(map[string]any)
	if len(rows) != 1 || firstCard["id"] != float64(1) || firstCard["distance_km"] != float64(0) || firstCard["album_landlord_id"] != nil {
		t.Fatalf("first card %+v", rows)
	}
	cursor := url.QueryEscape(first["next_cursor"].(string))
	second := fetchFixture(t, h, base+"&limit=2&cursor="+cursor)
	rows = second["items"].([]any)
	if len(rows) != 2 || rows[0].(map[string]any)["id"] != float64(2) || rows[0].(map[string]any)["album_landlord_id"] != float64(2) || rows[1].(map[string]any)["distance_km"].(float64) <= 0 || second["next_cursor"] != nil {
		t.Fatalf("remaining cards %+v", rows)
	}
	for _, term := range []string{"&state=OR", "&q=absent"} {
		if n := len(fetchFixture(t, h, base+term)["items"].([]any)); n != 0 {
			t.Fatalf("%s leaked %d rows", term, n)
		}
	}
	for _, path := range []string{base + "&q=Maple&has_photo=1", "/api/properties?has_photo=1"} {
		r := fetchFixture(t, h, path)["items"].([]any)
		if len(r) != 1 || r[0].(map[string]any)["album_landlord_id"] != float64(2) {
			t.Fatalf("photo-bearing cards %+v", r)
		}
	}
	for _, path := range []string{base + "&state=ME&cursor=" + cursor, base + "&has_photo=1&cursor=" + cursor, base + "&cursor=x", "/api/properties?lat=43", "/api/properties?lat=NaN&lon=0&radius_km=10", "/api/properties?lat=0&lon=0&radius_km=1001"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != 400 {
			t.Errorf("%s status %d", path, w.Code)
		}
	}
	album := fetchFixture(t, h, fmt.Sprintf("/api/landlords/%d/photos", 2))
	if len(album["items"].([]any)) != 1 {
		t.Fatal("property card's album link has no current photograph")
	}
}
