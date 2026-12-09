package api

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Salanuh77/landlord-atlas/internal/partnerlistings"
	"github.com/Salanuh77/landlord-atlas/internal/provider"
)

type managerTransport struct {
	body  string
	calls int
}

func (m *managerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	m.calls++
	h := http.Header{}
	count := "1"
	if m.body == "[]" {
		count = "0"
	}
	h.Set("X-Total-Count", count)
	return &http.Response{StatusCode: 200, Header: h, Body: io.NopCloser(strings.NewReader(m.body))}, nil
}
func TestBuildiumSnapshotLifecycle(t *testing.T) {
	p := sandboxDB(t)
	ctx := context.Background()
	sqlFixture(t, p, `INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority)
 VALUES ('local','NY','fixture','Register','https://example.org','https://example.org/terms',0,true,now(),current_date,1);
 INSERT INTO properties(identity_key,address,city,state,zip) VALUES ('ny-1','42 Elm St','Brooklyn','NY','11201');`)
	a := partnerlistings.BuildiumAgreement{
		License:  provider.License{ID: "manager-1", State: "NY", Title: "Elm Apartments", URL: "https://example.org", Terms: "https://example.org/terms"},
		ClientID: "fake-id", ClientSecret: "fake-secret", ListingHost: "example.org", DisplayUntil: time.Now().Add(time.Hour),
		Properties: []partnerlistings.BuildiumProperty{{PropertyID: 18, PropertyKey: "ny-1", ListingURL: "https://example.org/availability"}},
		AllowRent:  true, AllowLayout: true,
	}
	const unit = `[{"Property":{"Id":18,"Address":{"State":"NY","Country":"UnitedStates"}},"Unit":{"Id":912334,"UnitNumber":"PRIVATE","UnitBedrooms":"Studio","MarketRent":3200},"Rent":1840.25,"Contact":{"Name":"SECRET"}}]`
	transport := &managerTransport{body: unit}
	sync := func(want int) {
		t.Helper()
		n, err := partnerlistings.SyncBuildium(ctx, p, &http.Client{Transport: transport}, a)
		if (want < 0 && err == nil) || (want >= 0 && (err != nil || n != want)) {
			t.Fatalf("expected %d, got %d err=%v", want, n, err)
		}
	}
	h := New(p, Config{})
	published := func() []any { return fetchFixture(t, h, "/api/properties/1")["listings"].([]any) }
	sync(-1)
	if transport.calls != 0 {
		t.Fatal("unauthorized request")
	}
	a.Authorized = true
	sync(1)
	rows := published()
	if len(rows) != 1 {
		t.Fatal(rows)
	}
	entry := rows[0].(obj)
	if entry["expires"] != nil || entry["source_record_id"] != nil || entry["unit_label"] != nil || entry["bedrooms"] != float64(0) || entry["monthly_usd_cents"] != float64(184025) {
		t.Fatal(entry)
	}
	transport.body = "null"
	sync(-1)
	if len(published()) != 1 {
		t.Fatal("incomplete response withdrew listing")
	}
	transport.body = unit
	a.Properties[0].PropertyKey = "unknown"
	sync(-1)
	if len(published()) != 1 {
		t.Fatal("failed mapping left partial changes")
	}
	a.Properties[0].PropertyKey = "ny-1"
	a.AllowRent = false
	sync(1)
	if published()[0].(obj)["monthly_usd_cents"] != nil {
		t.Fatal("rent remained visible")
	}
	transport.body = "[]"
	sync(0)
	if len(published()) != 0 {
		t.Fatal("removed listing still visible")
	}
	transport.body = unit
	sync(1)
	if err := partnerlistings.RevokeBuildium(ctx, p, "NY", "manager-1"); err != nil {
		t.Fatal(err)
	}
	calls := transport.calls
	sync(-1)
	if transport.calls != calls || len(published()) != 0 {
		t.Fatal("revoked source still active")
	}
}
