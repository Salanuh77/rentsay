package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Salanuh77/landlord-atlas/internal/nychpd"
)

func TestNYCRegisteredIndividualOwners(t *testing.T) {
	p := sandboxDB(t)
	ctx := context.Background()
	firstName := "Avery"
	changeVersion := false
	geoCalls := 0
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		contact := strings.Contains(r.URL.Path, "feu5-w2e2")
		if r.URL.Path == "/api/catalog/v1" {
			id := r.URL.Query().Get("ids")
			if changeVersion && id == "feu5-w2e2" {
				fmt.Fprint(w, `{"results":[]}`)
				return
			}
			fmt.Fprintf(w, `{"results":[{"resource":{"id":%q,"data_updated_at":"2026-01-01T00:00:00.000Z"}}]}`, id)
			return
		}
		if strings.HasSuffix(r.URL.Path, "64uk-42ks.csv") {
			geoCalls++
			if r.URL.Query().Get("$select") != "bbl,latitude,longitude,numbldgs,bldgclass,garagearea" {
				t.Error("requested extra tax lot fields")
			}
			fmt.Fprint(w, "bbl,latitude,longitude,numbldgs,bldgclass,garagearea\n3000010001.0000,40.70,-73.98,1,D4,250\n3000010002,0,0,2,C1,0\n")
			return
		}
		fields := r.URL.Query().Get("$select")
		if fields == "count(*) as n" {
			fmt.Fprint(w, `[{"n":"3"}]`)
			return
		}
		if contact && (strings.Contains(fields, "business") || fields != "registrationcontactid,registrationid,type,firstname,middleinitial,lastname" || !strings.Contains(r.URL.Query().Get("$where"), "type='IndividualOwner'")) {
			t.Errorf("unexpected contact projection %s", r.URL.RawQuery)
		}
		if contact {
			items := []map[string]string{
				{"registrationcontactid": "100", "registrationid": "1", "type": "IndividualOwner", "firstname": firstName, "lastname": "Example"},
				{"registrationcontactid": "200", "registrationid": "2", "type": "IndividualOwner", "firstname": "Avery", "lastname": "Example"},
				{"registrationcontactid": "300", "registrationid": "3", "type": "Agent", "firstname": "Other", "lastname": "Contact"},
			}
			json.NewEncoder(w).Encode(items)
			return
		}
		var rows []map[string]string
		for n := 1; n <= 3; n++ {
			rows = append(rows, map[string]string{"registrationid": fmt.Sprint(n), "buildingid": fmt.Sprint(n), "boro": "BROOKLYN", "boroid": "3", "block": "1", "lot": fmt.Sprint(n), "housenumber": fmt.Sprint(n), "streetname": "Rental Street", "zip": "11201", "lastregistrationdate": "2020-01-01T00:00:00.000", "registrationenddate": "2099-12-31T00:00:00.000"})
		}
		json.NewEncoder(w).Encode(rows)
	}))
	defer mock.Close()
	c := nychpd.Client{Base: mock.URL, HTTP: mock.Client()}
	for range 2 {
		n, err := nychpd.Refresh(ctx, p, c, true)
		if err != nil || n != 2 {
			t.Fatalf("complete source refresh = %d,%v", n, err)
		}
	}
	h := New(p, Config{})
	for _, want := range []int{1, 0} {
		n, err := nychpd.Coordinates(ctx, p, c)
		if err != nil || n != want {
			t.Fatalf("parcel refresh = %d %v, expected %d", n, err, want)
		}
	}
	if geoCalls != 1 {
		t.Fatalf("unchanged parcels fetched %d times", geoCalls)
	}
	var matchedID, unmatchedID int64
	if err := p.QueryRow(ctx, "SELECT min(property_id) FILTER(WHERE status='matched'),min(property_id) FILTER(WHERE status='unmatched') FROM nyc_hpd_parcels").Scan(&matchedID, &unmatchedID); err != nil {
		t.Fatal(err)
	}
	mapped := fetchFixture(t, h, fmt.Sprintf("/api/properties/%d", matchedID))
	facts := mapped["amenity_facts"].([]any)
	if len(facts) == 0 || facts[0].(map[string]any)["date_kind"] != "publisher_updated" {
		t.Fatal("PLUTO amenity evidence must use its publisher update date")
	}
	if len(facts) != 2 || facts[0].(map[string]any)["category"] != "elevators" || !strings.HasSuffix(facts[0].(map[string]any)["source_url"].(string), "3000010001") || facts[0].(map[string]any)["observed_at"] == nil || !strings.Contains(facts[1].(map[string]any)["detail"].(string), "250 sq ft") {
		t.Fatalf("unexpected sourced amenities: %v", facts)
	}
	if mapped["lat"] != 40.70 || mapped["lon"] != -73.98 || mapped["coordinate_precision"] != "tax_lot" || !strings.HasSuffix(mapped["coordinate_source_url"].(string), "3000010001") {
		t.Fatal("invalid PLUTO provenance", mapped)
	}
	if missing := fetchFixture(t, h, fmt.Sprintf("/api/properties/%d", unmatchedID)); missing["lat"] != nil || missing["coordinate_source_url"] != nil {
		t.Fatal("invalid coordinate accepted", missing)
	}
	first := fetchFixture(t, h, "/api/landlords?state=NY")["items"].([]any)
	if len(first) != 2 || first[0].(map[string]any)["kind"] != "individual" || first[0].(map[string]any)["name"] != first[1].(map[string]any)["name"] {
		t.Fatalf("independent owners = %v", first)
	}
	var originalID int64
	if err := p.QueryRow(ctx, "SELECT landlord_id FROM relationships WHERE external_id='1/100/1' AND withdrawn_at IS NULL").Scan(&originalID); err != nil {
		t.Fatal(err)
	}
	firstName = "Jordan"
	if _, err := nychpd.Refresh(ctx, p, c, true); err != nil {
		t.Fatal(err)
	}
	var oldClosed bool
	if err := p.QueryRow(ctx, "SELECT EXISTS(SELECT FROM relationships WHERE landlord_id=$1 AND withdrawn_at IS NOT NULL)", originalID).Scan(&oldClosed); err != nil || !oldClosed {
		t.Fatalf("reused contact ID rewrote owner history: %v", err)
	}
	detail := fetchFixture(t, h, fmt.Sprintf("/api/landlords/%d", originalID))
	if detail["name"] != "Avery Example" {
		t.Fatal("reassigned contact transferred historical profile to new owner")
	}
	changeVersion = true
	if _, err := nychpd.Refresh(ctx, p, c, true); err == nil {
		t.Fatal("incomplete source replaced snapshot")
	}
	var active, registrations int
	if err := p.QueryRow(ctx, "SELECT (SELECT count(*) FROM relationships WHERE withdrawn_at IS NULL),(SELECT count(*) FROM rental_registrations)").Scan(&active, &registrations); err != nil || active != 2 || registrations != 2 {
		t.Fatalf("active relationships %d registrations %d: %v", active, registrations, err)
	}
	changeVersion = false
	firstName = "#"
	if n, err := nychpd.Refresh(ctx, p, c, true); err != nil || n != 1 {
		t.Fatalf("suppressed contact refresh = %d %v", n, err)
	}
	var privateContacts int
	if err := p.QueryRow(ctx, "SELECT count(*) FROM landlords WHERE name='# Example'").Scan(&privateContacts); err != nil || privateContacts != 0 {
		t.Fatal("created an identity from a masked contact", err)
	}
	building := fetchFixture(t, h, fmt.Sprintf("/api/properties/%d", matchedID))
	if building["address"] != "1 Rental Street" {
		t.Fatal("withheld owner hid a registered building")
	}
	for _, item := range building["relationships"].([]any) {
		if item.(map[string]any)["withdrawn_at"] == nil {
			t.Fatal("active edge remained after a masked registration")
		}
	}
}

func TestHistoricalWithheldContacts(t *testing.T) {
	p := sandboxDB(t)
	h := New(p, Config{})
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		show bool
	}{
		{"# # #", false}, {"# Example", false}, {"No Name REDACTED", false}, {"NOT PROVIDED", false}, {"138 42", false},
		{"Adriana Na", true}, {"Anne-Marie O’Connor", true}, {"José R. López", true}, {"李 明", true}, {"A. J.", true},
	} {
		var got bool
		if err := p.QueryRow(ctx, "SELECT hpd_discloses_name($1)", tc.name).Scan(&got); err != nil || got != tc.show {
			t.Fatalf("%q: %v %v", tc.name, got, err)
		}
	}
	sqlFixture(t, p, `INSERT INTO landlords(identity_key,name,kind) VALUES('nyc-hpd:contact:fixture','# # #','individual'),('another-source:#','# Association','corporation');
 INSERT INTO properties(identity_key,address,city,state,zip) VALUES('fixture:rental','10 Court','New York','NY','10002');
 INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority) VALUES ('s','NY','f','register','https://example.org/register','https://example.org/terms',1,true,now(),current_date,1);
 INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence) VALUES(1,1,'s','fixture','owner','documented',1);
 INSERT INTO accounts(handle,password_hash) VALUES('former_tenant','fixture');
 INSERT INTO reviews(landlord_id,account_id,property_id,start_month,end_month,rating,would_rent_again,body,status) VALUES(1,1,1,'2024-01-01','2024-02-01',3,true,'This report remains bound to its original moderation record.','published');`)
	if page := fetchFixture(t, h, "/api/landlords"); len(page["items"].([]any)) != 1 || page["items"].([]any)[0].(map[string]any)["name"] != "# Association" {
		t.Fatal("unexpected public directory", page)
	}
	if stats := fetchFixture(t, h, "/api/stats"); stats["landlords"] != float64(1) || stats["properties"] != float64(1) {
		t.Fatal("unexpected public count", stats)
	}
	if b := fetchFixture(t, h, "/api/properties/1"); b["address"] != "10 Court" || len(b["relationships"].([]any)) != 0 {
		t.Fatal("wrong building disclosure", b)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/api/landlords/1", nil))
	if w.Code != 404 {
		t.Fatalf("withheld profile returned %d", w.Code)
	}
	var linked int
	if err := p.QueryRow(ctx, "SELECT count(*) FROM reviews WHERE landlord_id=1 AND property_id=1 AND status='published'").Scan(&linked); err != nil || linked != 1 {
		t.Fatal("historical review lost its identity", err)
	}
}
