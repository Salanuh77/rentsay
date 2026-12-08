package partnerlistings

import (
	"context"
	"fmt"
	"github.com/Salanuh77/landlord-atlas/internal/provider"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPartnerFeedNeedsExplicitAuthorizationAndPublicRights(t *testing.T) {
	c := Config{Authorized: true, Token: "fixture", Endpoint: "https://partner.example/graphql", ListingHost: "partner.example", DisplayUntil: time.Now().Add(time.Hour), License: provider.License{ID: "example", State: "MD", URL: "https://partner.example/about", Terms: "https://partner.example/terms"}}
	if e := c.validate(); e != nil {
		t.Fatal(e)
	}
	for _, invalid := range []func(*Config){func(c *Config) { c.Authorized = false }, func(c *Config) { c.Token = "" }, func(c *Config) { c.Endpoint = "http://partner.example/graphql" }, func(c *Config) { c.Endpoint = "https://user:pass@partner.example/graphql" }, func(c *Config) { c.DisplayUntil = time.Now().Add(-time.Hour) }, func(c *Config) { c.ListingHost = "partner.example/listings" }, func(c *Config) { c.License.Terms = "" }} {
		bad := c
		invalid(&bad)
		if bad.validate() == nil {
			t.Fatalf("accepted invalid partner configuration")
		}
	}
}

func TestPartnerRedirectAndPartialGraphQLNeverAdvance(t *testing.T) {
	reached := false
	target := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }))
	defer target.Close()
	reply := "redirect"
	s := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if reply == "redirect" {
			http.Redirect(w, r, target.URL, 307)
			return
		}
		fmt.Fprint(w, reply)
	}))
	defer s.Close()
	c := Config{Endpoint: s.URL, Token: "fixture"}
	for _, response := range []string{"redirect", `{"data":{"rentalListingChanges":{"nodes":[],"pageInfo":{"endCursor":"a","hasNextPage":false}}},"errors":[{"message":"partial"}]}`, `{"data":{"rentalListingChanges":{"nodes":[{}],"pageInfo":{"endCursor":"stuck","hasNextPage":true}}}}`, `{"data":{"rentalListingChanges":{"nodes":null}}}`} {
		reply = response
		if _, err := c.read(context.Background(), s.Client(), "stuck"); err == nil {
			t.Fatal("unexpected successful page")
		}
	}
	if reached {
		t.Fatal("partner credential redirect followed")
	}
}

func TestPartnerMasksUnexpectedValuesAndRejectsUnapprovedURLs(t *testing.T) {
	amount := int64(100)
	currency := "EUR"
	label := "A"
	e := event{ID: "L", PropertyKey: "property", UnitID: "U", ListingURL: "https://homes.example/property", Status: "ACTIVE", ExpiresOn: "2030-01-01", UpdatedAt: time.Now(), UnitLabel: &label, MonthlyRentCents: &amount, Currency: &currency}
	c := Config{ListingHost: "homes.example", Fields: Rent}
	if c.validateEvent(&e) == nil {
		t.Fatal("non-USD rent accepted")
	}
	c.Fields = 0
	if err := c.validateEvent(&e); err != nil || e.UnitLabel != nil || e.MonthlyRentCents != nil {
		t.Fatal("field permission ignored")
	}
	for _, u := range []string{"https://elsewhere.example/item", "https://homes.example/item?token=hidden", "http://homes.example/unit"} {
		e.ListingURL = u
		if c.validateEvent(&e) == nil {
			t.Fatalf("accepted %s", strings.Split(u, "?")[0])
		}
	}
}
