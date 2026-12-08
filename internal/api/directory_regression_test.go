package api

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func sqlFixture(t *testing.T, p *pgxpool.Pool, sql string) {
	t.Helper()
	if _, err := p.Exec(context.Background(), sql); err != nil {
		t.Fatal(err)
	}
}
func fetchFixture(t *testing.T, h http.Handler, path string) map[string]any {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
	if w.Code != 200 {
		t.Fatalf("%s: HTTP %d %s", path, w.Code, w.Body.String())
	}
	var result map[string]any
	if e := json.Unmarshal(w.Body.Bytes(), &result); e != nil {
		t.Fatal(e)
	}
	return result
}
func TestDirectoryAttribution(t *testing.T) {
	p := sandboxDB(t)
	h := New(p, Config{})
	sqlFixture(t, p, `
 INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority) VALUES
 ('fixture','MD','fixture','Rental register','https://example.org/register','https://example.org/legal',3,true,now(),current_date,1);
 INSERT INTO landlords(identity_key,name,kind) VALUES ('mgr','Two City Management','management organization'),('record','Parcel LLC','LLC');
 INSERT INTO properties(identity_key,address,city,state,zip,point) VALUES
 ('a','101 Elm Street','Frederick','MD','21701',ST_SetSRID(ST_MakePoint(-77.41,39.41),4326)),
 ('b','5 Bay Street','Annapolis','MD','21401',ST_SetSRID(ST_MakePoint(-76.49,38.98),4326)),
 ('c','90 Future Drive','Dover','DE','19901',NULL);
 INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence,effective_from)
 VALUES(1,1,'fixture','a','manager','documented',1,'2020-01-01'),(1,2,'fixture','b','manager','documented',1,'2020-01-01'),
 (1,3,'fixture','future','manager','documented',1,current_date+30),(2,1,'fixture','record','recorded owner','documented',1,'2020-01-01');
 INSERT INTO housing_violations(property_id,source_id,external_id,description,issued) VALUES
 (1,'fixture','listed','A documented fixture',current_date-1),(2,'fixture','withdrawn','Outside the documented interval',current_date-2);
 UPDATE relationships SET withdrawn_at=now()-interval '4 days',effective_to=current_date+30 WHERE external_id='b';
 INSERT INTO rental_listings(property_id,source_id,url,expires) VALUES(1,'fixture','https://example.org/listing',current_date+14);
 `)
	t.Run("matched city", func(t *testing.T) {
		for _, q := range []string{"5 Bay Street", "21401", "Annapolis"} {
			data := fetchFixture(t, h, "/api/landlords?q="+url.QueryEscape(q))
			items := data["items"].([]any)
			if len(items) != 1 {
				t.Errorf("%q: %d results", q, len(items))
				if len(items) == 0 {
					continue
				}
			}
			if got := items[0].(map[string]any)["city"]; got != "Annapolis" {
				t.Errorf("%q displayed %v; expected Annapolis", q, got)
			}
		}
	})
	t.Run("responsibility interval and source role", func(t *testing.T) {
		mgr := fetchFixture(t, h, "/api/landlords/1")
		rows := mgr["violations"].([]any)
		if len(rows) != 1 {
			t.Errorf("manager exposed %d violations; expected 1", len(rows))
		}
		owner := fetchFixture(t, h, "/api/landlords/2")
		for _, key := range []string{"violations", "listings"} {
			if got := len(owner[key].([]any)); got != 0 {
				t.Errorf("unverified rental responsibility attributed %d %s to recorded owner", got, key)
			}
		}
	})
	t.Run("qualified address", func(t *testing.T) {
		for query, want := range map[string]int{"5 Bay Street, Annapolis, MD 21401": 1, "5 Bay Street, Portland, OR 97201": 0, "5 Bay Street, Annapolis, MD 21701": 0} {
			got := len(fetchFixture(t, h, "/api/landlords?q="+url.QueryEscape(query))["items"].([]any))
			if got != want {
				t.Errorf("%s returned %d profiles, expected %d", query, got, want)
			}
		}
	})
	t.Run("future portfolio", func(t *testing.T) {
		data := fetchFixture(t, h, "/api/landlords?q=Two+City+Management")
		rec := data["items"].([]any)[0].(map[string]any)
		if rec["property_count"] != float64(1) {
			t.Fatalf("current portfolio count=%v, want 1", rec["property_count"])
		}
	})
	t.Run("provenance", func(t *testing.T) {
		data := fetchFixture(t, h, "/api/landlords/1")
		for _, key := range []string{"properties", "violations", "listings"} {
			for _, raw := range data[key].([]any) {
				row := raw.(map[string]any)
				if row["source_url"] != "https://example.org/register" || row["source_terms_url"] != "https://example.org/legal" {
					t.Fatalf("%s source=%v terms=%v", key, row["source_url"], row["source_terms_url"])
				}
			}
		}
	})
	t.Run("landlord-only review for tax roll identity", func(t *testing.T) {
		token, digest, e := newToken()
		if e != nil {
			t.Fatal(e)
		}
		ctx := context.Background()
		var account int64
		if e = p.QueryRow(ctx, "INSERT INTO accounts(handle,password_hash) VALUES('case_tenant','fixture') RETURNING id").Scan(&account); e != nil {
			t.Fatal(e)
		}
		if _, e = p.Exec(ctx, "INSERT INTO sessions(digest,account_id,expires) VALUES($1,$2,now()+interval '1 day')", digest, account); e != nil {
			t.Fatal(e)
		}
		submit := func() int {
			req := httptest.NewRequest("POST", "/api/landlords/2/reviews", strings.NewReader(`{"rating":4,"would_rent_again":true,"start_month":"2021-01","end_month":"2021-06","body":"Ordinary fixture submission for this role check."}`))
			req.AddCookie(&http.Cookie{Name: cookieName, Value: token})
			req.Header.Set("Content-Type", "application/json")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			return w.Code
		}
		if status := submit(); status != 422 {
			t.Errorf("recorded-owner-only profile received HTTP %d, expected 422", status)
		}
		sqlFixture(t, p, `UPDATE landlords SET kind='recorded owner' WHERE id=2;
		 INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence,effective_from) VALUES(2,1,'fixture','case-approved','landlord','verified',1,'2020-01-01')`)
		if status := submit(); status != 201 {
			t.Errorf("verified rental role received HTTP %d, expected 201", status)
		}
	})
	t.Run("radius and missing coordinates", func(t *testing.T) {
		data := fetchFixture(t, h, "/api/landlords?state=DE&lat=39.16&lon=-75.52&radius_km=20")
		if len(data["items"].([]any)) != 0 {
			t.Fatal("included property without coordinates")
		}
		data = fetchFixture(t, h, "/api/landlords?state=MD&lat=38.98&lon=-76.49&radius_km=1")
		if len(data["items"].([]any)) != 1 {
			t.Fatal("lost historical geocoded property")
		}
	})
}
func TestSessionIsolationAndKeysetChanges(t *testing.T) {
	p := sandboxDB(t)
	h := New(p, Config{})
	ctx := context.Background()
	sqlFixture(t, p, "INSERT INTO landlords(identity_key,name,kind) SELECT 'fixture:'||i,'Keyset Works '||i,'corporation' FROM generate_series(1,5) i; INSERT INTO accounts(handle,password_hash) VALUES('session_tenant','fixture')")
	t.Run("pagination after earlier deletion", func(t *testing.T) {
		first := fetchFixture(t, h, "/api/landlords?limit=2&q=Keyset")
		cursor := first["next_cursor"].(string)
		sqlFixture(t, p, "DELETE FROM landlords WHERE id=1;INSERT INTO landlords(identity_key,name,kind) VALUES('fixture:new','Keyset Works Later','corporation')")
		next := fetchFixture(t, h, "/api/landlords?limit=2&q=Keyset&cursor="+url.QueryEscape(cursor))
		items := next["items"].([]any)
		if len(items) != 2 || items[0].(map[string]any)["id"] != float64(3) || items[1].(map[string]any)["id"] != float64(4) {
			t.Fatalf("unexpected second page: %v", items)
		}
	})
	t.Run("independent sessions", func(t *testing.T) {
		type session struct {
			token  string
			digest []byte
		}
		active := make([]session, 2)
		for i := range active {
			token, d, e := newToken()
			if e != nil {
				t.Fatal(e)
			}
			active[i] = session{token, d}
			if _, e = p.Exec(ctx, "INSERT INTO sessions(digest,account_id,expires)VALUES($1,1,now()+interval '1 day')", d); e != nil {
				t.Fatal(e)
			}
		}
		call := func(path string, i int) int {
			method := "GET"
			if path == "logout" {
				method = "POST"
			}
			r := httptest.NewRequest(method, "/api/auth/"+path, nil)
			r.Header.Set("Content-Type", "application/json")
			r.AddCookie(&http.Cookie{Name: cookieName, Value: active[i].token})
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			return w.Code
		}
		if call("logout", 0) != 200 || call("me", 0) != 401 || call("me", 1) != 200 {
			t.Fatal("session revocation affected wrong device")
		}
		if _, e := p.Exec(ctx, "UPDATE sessions SET expires=$1 WHERE digest=$2", time.Now().Add(-time.Minute), active[1].digest); e != nil {
			t.Fatal(e)
		}
		if status := call("me", 1); status != 401 {
			t.Fatal(fmt.Sprintf("expired session returned %d", status))
		}
	})
	t.Run("changed search context", func(t *testing.T) {
		first := fetchFixture(t, h, "/api/landlords?limit=1&q=Keyset")
		cursor := first["next_cursor"].(string)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/landlords?q=Other&cursor="+url.QueryEscape(cursor), nil))
		if w.Code != 400 {
			t.Errorf("cursor from a different search was accepted: %d", w.Code)
		}
	})
	t.Run("consistent mean across detail and search", func(t *testing.T) {
		sqlFixture(t, p, `INSERT INTO reviews(landlord_id,account_id,start_month,end_month,rating,would_rent_again,body,status) SELECT 2,1,make_date(2020,i,1),make_date(2020,i,1),CASE WHEN i=3 THEN 5 ELSE 4 END,true,'This fixture describes an eligible tenant experience.','published' FROM generate_series(1,3)i`)
		profile := fetchFixture(t, h, "/api/landlords/2")
		search := fetchFixture(t, h, "/api/landlords?q=Keyset+Works+2")["items"].([]any)[0].(map[string]any)
		if profile["rating"] != search["rating"] {
			t.Errorf("detail rating=%v, search rating=%v", profile["rating"], search["rating"])
		}
	})
}
