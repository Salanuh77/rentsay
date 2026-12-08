package api

import (
	"context"
	"fmt"
	"github.com/Salanuh77/landlord-atlas/internal/shaamenities"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSeattleAmenitiesRequireExactUnambiguousPropertyAndCompleteRefresh(t *testing.T) {
	db := sandboxDB(t)
	ctx := context.Background()
	if _, err := db.Exec(ctx, `INSERT INTO properties(identity_key,address,city,state,zip) VALUES
 ('sha:test:one','14396 30th Ave NE','Seattle','WA','98125'),('sha:test:two','10 Other St','Seattle','WA','98125'),('sha:test:three','10 Other St','Seattle','WA','98125')`); err != nil {
		t.Fatal(err)
	}
	broken := false
	l := "Shared on-site laundry"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if broken && strings.HasSuffix(r.URL.Path, "stewart-manor") {
			http.Error(w, "unavailable", 503)
			return
		}
		street := "10 Other St"
		if strings.HasSuffix(r.URL.Path, "jackson-park-house") {
			street = "14396 30th Ave NE"
		}
		fmt.Fprintf(w, `<div class="field--name-field-address"><span class="address-line1">%s</span><span class="locality">Seattle</span><span class="administrative-area">WA</span><span class="postal-code">98125</span></div>
 <div class="field--name-field-laundry"><div class="field__item">%s</div></div>
 <div class="field--name-field-accessibility"><div class="field__item">Elevator</div></div><div class="field__item">unrelated narrative</div>`, street, l)
	}))
	defer server.Close()
	refresh := func(force bool) (int, error) {
		return shaamenities.Refresh(ctx, db, server.Client(), server.URL+"/", force)
	}
	if n, e := refresh(true); e != nil || n != 2 {
		t.Fatalf("initial snapshot %d %v", n, e)
	}
	data := fetchFixture(t, New(db, Config{}), "/api/properties/1")
	for _, raw := range data["amenity_facts"].([]any) {
		if raw.(map[string]any)["date_kind"] != "checked" {
			t.Fatalf("Seattle's retrieval date must be labeled as a source check: %v", raw)
		}
	}
	if n, e := refresh(false); e != nil || n != 0 {
		t.Fatalf("fresh snapshot %d %v", n, e)
	}
	broken = true
	l = "Washer/dryer in unit"
	if _, e := refresh(true); e == nil {
		t.Fatal("accepted incomplete refresh")
	}
	var description string
	check := func(want string) {
		if e := db.QueryRow(ctx, `SELECT detail FROM property_amenity_facts WHERE category='laundry' AND source_url=$1`, shaamenities.Base+"jackson-park-house").Scan(&description); e != nil || description != want {
			t.Fatalf("stored evidence %s %v", description, e)
		}
	}
	check("Shared on-site laundry")
	broken = false
	if n, e := refresh(true); e != nil || n != 2 {
		t.Fatalf("corrected snapshot %d %v", n, e)
	}
	check(l)
}
