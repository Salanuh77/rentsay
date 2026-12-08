package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Salanuh77/landlord-atlas/internal/partnerlistings"
	"github.com/Salanuh77/landlord-atlas/internal/provider"
)

func TestPartnerGraphQLResumesAndEnforcesRightsOnPublishedUnits(t *testing.T) {
	db := sandboxDB(t)
	ctx := context.Background()
	if _, err := db.Exec(ctx, `INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority) VALUES('fixture-registry','MD','fixtures','Fixtures','https://example.org','https://example.org/terms',0,true,now(),current_date,1);
 INSERT INTO properties(identity_key,address,city,state,zip) VALUES('partner:test:md','10 Test Ave','Baltimore','MD','21201'),('partner:test:or','11 Other Ave','Portland','OR','97201');`); err != nil {
		t.Fatal(err)
	}
	change := func(id, unit, day string) map[string]any {
		return map[string]any{"id": id, "propertyKey": "partner:test:md", "unitId": unit, "status": "ACTIVE", "listingUrl": "https://rent.example.org/units/" + unit, "expiresOn": "2099-12-01", "updatedAt": "2026-01-" + day + "T00:00:00Z", "unitLabel": "Apt 4", "bedrooms": 2, "bathrooms": 1.5, "monthlyRentCents": 123450, "currency": "USD"}
	}
	scenario := "initial"
	lastQuery := ""
	calls := 0
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "POST" || r.Header.Get("Authorization") != "Bearer test-fixture" {
			t.Error("bad partner request")
		}
		var request struct {
			Query     string
			Variables struct {
				After *string
				State string
				First int
			}
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		calls++
		lastQuery = request.Query
		if request.Variables.State != "MD" || request.Variables.First != 100 {
			t.Error("bad state or page size")
		}
		after := ""
		if request.Variables.After != nil {
			after = *request.Variables.After
		}
		nodes := []map[string]any{}
		more := false
		next := ""
		switch after {
		case "":
			nodes = append(nodes, change("L1", "u1", "01"))
			next = "first"
			more = true
		case "first":
			if scenario == "error" {
				json.NewEncoder(w).Encode(map[string]any{"errors": []map[string]string{{"message": "fixture partial data"}}})
				return
			}
			e := change("L1", "u1", "02")
			e["monthlyRentCents"] = 140000
			another := change("L2", "u1", "01")
			if scenario == "unknown" {
				another["propertyKey"] = "partner:test:or"
			}
			nodes = append(nodes, another, e)
			next = "second"
		case "second":
			if scenario == "withdraw" {
				nodes = append(nodes, map[string]any{"id": "L1", "status": "WITHDRAWN", "updatedAt": "2026-01-04T00:00:00Z"}, change("L1", "u1", "01"))
				next = "third"
			}
		case "third":
			if scenario == "reactivate" {
				nodes = append(nodes, change("L1", "u1", "05"))
				next = "fourth"
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"data": map[string]any{"rentalListingChanges": map[string]any{"nodes": nodes, "pageInfo": map[string]any{"endCursor": next, "hasNextPage": more}}}})
	}))
	defer server.Close()
	c := partnerlistings.Config{Authorized: true, Endpoint: server.URL, Token: "test-fixture", ListingHost: "rent.example.org", Fields: 7, DisplayUntil: time.Now().Add(time.Hour), License: provider.License{ID: "fixture", State: "MD", Title: "Fixture Partner", URL: "https://rent.example.org/about", Terms: "https://rent.example.org/terms"}}
	run := func() (partnerlistings.Result, error) { return partnerlistings.Pull(ctx, db, server.Client(), c, 1) }
	count := func(sql string, want int) {
		var n int
		if err := db.QueryRow(ctx, sql).Scan(&n); err != nil || n != want {
			t.Fatalf("%s got %d expected %d: %v", sql, n, want, err)
		}
	}
	if r, e := run(); e != nil || r.Events != 1 || !r.More {
		t.Fatalf("first batch %v: %v", r, e)
	}
	var original int64
	if e := db.QueryRow(ctx, "SELECT id FROM rental_listings WHERE external_id='L1'").Scan(&original); e != nil {
		t.Fatal(e)
	}
	for _, failure := range []string{"error", "unknown"} {
		scenario = failure
		if _, e := run(); e == nil {
			t.Fatal("partial page committed")
		}
		count("SELECT count(*) FROM partner_listing_agreements WHERE checkpoint='first'", 1)
		count("SELECT count(*) FROM rental_listings", 1)
	}
	scenario = "retry"
	if r, e := run(); e != nil || r.Events != 2 {
		t.Fatalf("resume %v %v", r, e)
	}
	count("SELECT count(*) FROM rental_units", 1)
	count("SELECT count(*) FROM public_rental_listings", 2)
	data := fetchFixture(t, New(db, Config{}), "/api/properties/1")
	rows := data["listings"].([]any)
	if len(rows) != 2 {
		t.Fatal(rows)
	}
	var found bool
	for _, raw := range rows {
		r := raw.(map[string]any)
		if r["id"] == float64(original) {
			found = r["bedrooms"] == float64(2) && r["bathrooms"] == 1.5 && r["monthly_usd_cents"] == float64(140000) && r["unit_label"] == "Apt 4" && r["source_record_id"] == nil
		}
	}
	if !found {
		t.Fatal("missing normalized public unit metadata")
	}
	c.Fields = 0
	scenario = "withdraw"
	if _, e := run(); e != nil {
		t.Fatal(e)
	}
	if strings.Contains(lastQuery, "unitLabel") || strings.Contains(lastQuery, "monthlyRentCents") || strings.Contains(lastQuery, "bedrooms") {
		t.Fatal("requested fields outside grant")
	}
	count("SELECT count(*) FROM public_rental_listings", 1)
	count("SELECT count(*) FROM rental_listings WHERE monthly_usd_cents IS NOT NULL", 0)
	scenario = "reactivate"
	if _, e := run(); e != nil {
		t.Fatal(e)
	}
	var restored int64
	if e := db.QueryRow(ctx, "SELECT id FROM public_rental_listings WHERE external_id='L1'").Scan(&restored); e != nil || original != restored {
		t.Fatal("listing ID changed after reactivation")
	}
	if _, e := db.Exec(ctx, "UPDATE partner_listing_agreements SET display_until=now()-interval '1 second'"); e != nil {
		t.Fatal(e)
	}
	count("SELECT count(*) FROM public_rental_listings", 0)
	if e := partnerlistings.Revoke(ctx, db, "MD", "fixture"); e != nil {
		t.Fatal(e)
	}
	count("SELECT count(*) FROM rental_listings", 0)
	count("SELECT count(*) FROM rental_units", 0)
	before := calls
	if _, e := run(); e == nil || calls != before {
		t.Fatal("revoked source reactivated")
	}
}
