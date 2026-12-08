package api

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http/httptest"
	"net/url"
	"os"
	"testing"
)

func TestLandlordPhotoPreviewsRespectPortfolioScope(t *testing.T) {
	p := sandboxDB(t)
	h := New(p, Config{})
	sqlFixture(t, p, `
 INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority)
 VALUES('s','MA','test','Test register','https://example.org/s','https://example.org/t',9,true,now(),current_date,1);
 INSERT INTO landlords(identity_key,name,kind) VALUES ('first','Example One','individual'),('absent','Example Two','individual'),('historical','Example Three','LLC'),('unapproved','Example Four','LLC'),('future','Example Five','LLC'),('stale','Example Six','LLC'),('withdrawn','Example Seven','LLC'),('plain','Other Cities','LLC');
 INSERT INTO properties(identity_key,address,city,state,zip,point)
 SELECT 'p'||i,i||' Site Rd',CASE WHEN i=3 THEN 'Brooklyn' ELSE 'Boston' END,CASE WHEN i=3 THEN 'NY' ELSE 'MA' END,CASE WHEN i=3 THEN '11201' ELSE '02115' END,
 ST_SetSRID(ST_MakePoint(CASE WHEN i=3 THEN -74 ELSE -71 END,CASE WHEN i=3 THEN 40 ELSE 42 END),4326) FROM generate_series(1,9)i;
 INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,effective_from,effective_to,confidence)
 VALUES(1,1,'s','A','manager','documented',NULL,NULL,1),(1,1,'s','A2','owner','verified',NULL,NULL,1),(1,3,'s','B','owner','documented',NULL,current_date-1,1),
 (2,2,'s','C','manager','documented',NULL,NULL,1),(3,3,'s','D','manager','documented',NULL,current_date-1,1),(4,4,'s','E','owner','submitted',NULL,NULL,1),
 (5,5,'s','F','owner','documented',current_date+1,NULL,1),(6,6,'s','G','owner','verified',NULL,NULL,1),(7,7,'s','H','owner','verified',NULL,NULL,1),
 (8,8,'s','I','manager','documented',NULL,NULL,1),(8,3,'s','J','manager','documented',NULL,NULL,1);
 INSERT INTO property_photo_sync(publisher) VALUES('fixture');
 INSERT INTO property_photos(property_id,publisher,external_key,address,city,state,zip,url,source_url,address_evidence_url,license,license_url,attribution,caption,checked_at,withdrawn_at)
 SELECT id,'fixture','file-'||id,CASE WHEN id=6 THEN 'Old Address' ELSE address END,city,state,zip,'https://example.org/images/'||id,'https://example.org/source/'||id,
 'https://example.org/proof/'||id,'CC BY','https://example.org/license','Named photographer','Building exterior',now(),CASE WHEN id=7 THEN now() END FROM properties WHERE id NOT IN(2,8);`)
	base := "/api/landlords?"
	items := func(q string) []any { return fetchFixture(t, h, base+q)["items"].([]any) }
	rows := items("q=Example&limit=20")
	if len(rows) != 7 {
		t.Fatalf("directory changed: %d", len(rows))
	}
	for _, v := range rows {
		x := v.(map[string]any)
		id := int(x["id"].(float64))
		if id != 1 && id != 3 {
			if x["photo_property"] != nil || x["album_url"] != nil {
				t.Fatalf("landlord %d borrowed another image", id)
			}
			continue
		}
		pp := x["photo_property"].(map[string]any)
		photos := pp["photos"].([]any)
		if len(photos) != 1 || x["album_url"] == nil {
			t.Fatal("missing single, linked photo")
		}
		ph := photos[0].(map[string]any)
		if ph["attribution"] != "Named photographer" || ph["caption"] != "Building exterior" || ph["license"] != "CC BY" || ph["address_evidence_url"] == nil || ph["source_url"] == nil {
			t.Fatal("missing image attribution")
		}
		if id == 1 && (pp["id"] != float64(1) || pp["role"] != "owner" || pp["relationship_status"] != "current") || id == 3 && (pp["id"] != float64(3) || pp["relationship_status"] != "historical") {
			t.Fatalf("wrong portfolio preview %+v", pp)
		}
	}
	first := fetchFixture(t, h, base+"q=Example&has_photo=1&limit=1")
	cursor := url.QueryEscape(first["next_cursor"].(string))
	page2 := fetchFixture(t, h, base+"q=Example&has_photo=1&limit=1&cursor="+cursor)
	if first["items"].([]any)[0].(map[string]any)["id"] != float64(1) || page2["items"].([]any)[0].(map[string]any)["id"] != float64(3) || page2["next_cursor"] != nil {
		t.Fatal("photo filter lost ranking or distinct pagination")
	}
	if len(items("has_photo=1&lat=42&lon=-71&radius_km=3")) != 1 || len(items("q=Other+Cities&state=MA&has_photo=1")) != 0 {
		t.Fatal("photo outside selected geography leaked")
	}
	for _, path := range []string{"q=Example&cursor=" + cursor, "has_photo=yes", "has_photo=0&has_photo=1"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", base+path, nil))
		if w.Code != 400 {
			t.Errorf("%s status %d", path, w.Code)
		}
	}
}

// Use a populated catalog to exercise spatial filtering, page selection and image attribution together.
func BenchmarkLandlordSearchPreviews(b *testing.B) {
	dsn := os.Getenv("BENCHMARK_DATABASE_URL")
	if dsn == "" {
		b.Skip("set BENCHMARK_DATABASE_URL to benchmark an existing directory")
	}
	p, err := pgxpool.New(b.Context(), dsn)
	if err != nil {
		b.Fatal(err)
	}
	defer p.Close()
	h := New(p, Config{})
	for _, tc := range []struct{ name, query string }{{"directory", "limit=16"}, {"pictured", "has_photo=1&limit=16"}, {"regional pictures", "has_photo=1&state=MN&limit=16"}} {
		b.Run(tc.name, func(b *testing.B) {
			for b.Loop() {
				w := httptest.NewRecorder()
				h.ServeHTTP(w, httptest.NewRequest("GET", "/api/landlords?"+tc.query, nil))
				if w.Code != 200 {
					b.Fatalf("HTTP %d", w.Code)
				}
			}
		})
	}
}
