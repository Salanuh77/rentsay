package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLocationAreaUsesTrustedPeerAndReturnsNoIdentifiers(t *testing.T) {
	public := netip.MustParseAddr("8.8.8.8")
	proxy := netip.MustParsePrefix("172.28.5.10/32")
	var lookedUp []netip.Addr
	h := New(nil, Config{TrustedProxies: []netip.Prefix{proxy}, AreaLookup: func(ip netip.Addr) (CityArea, bool) {
		lookedUp = append(lookedUp, ip)
		return CityArea{37.42, -122.08, "Mountain View", "CA"}, ip == public
	}})
	for _, tc := range []struct {
		peer, forwarded string
		status          int
		wantQuery       string
	}{
		{"172.28.5.10:1111", "1.2.3.4, 8.8.8.8", 200, "8.8.8.8"},
		{"8.8.8.8:53", "1.2.3.4", 200, "8.8.8.8"},
		{"1.2.3.4:123", "8.8.8.8", 404, "1.2.3.4"},
		{"172.28.5.10:1111", "spoofed", 404, ""},
		{"127.0.0.1:123", "8.8.8.8", 404, ""},
		{"[::1]:123", "", 404, ""},
	} {
		lookedUp = nil
		r := httptest.NewRequest(http.MethodGet, "/api/location/area?ip=8.8.8.8", nil)
		r.RemoteAddr = tc.peer
		r.Header.Set("X-Forwarded-For", tc.forwarded)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != tc.status || !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
			t.Fatalf("status/cache %d %q", rec.Code, rec.Header().Get("Cache-Control"))
		}
		if tc.wantQuery == "" {
			if len(lookedUp) != 0 {
				t.Fatal("queried private or untrusted peer", lookedUp)
			}
		} else if len(lookedUp) != 1 || lookedUp[0].String() != tc.wantQuery {
			t.Fatal("unexpected lookup", lookedUp)
		}
		if rec.Header().Get("Set-Cookie") != "" || strings.Contains(rec.Body.String(), public.String()) {
			t.Fatal("response exposed an identifier")
		}
		if tc.status == 200 {
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || len(body) != 4 || body["state"] != "CA" || body["city"] != "Mountain View" || body["lat"] != 37.42 || body["lon"] != -122.08 {
				t.Fatalf("unexpected contract %v %v", body, err)
			}
		}
	}
}

func TestLocationAreaAvailabilityAndPrecision(t *testing.T) {
	var row cityRecord
	if err := json.Unmarshal([]byte(`{"City":{"Names":{"English":"Example"}},"Country":{"ISO":"US"},"Subdivisions":[{"ISO":"CA"}],"Location":{"Lat":37.42290,"Lon":-122.0858}}`), &row); err != nil {
		t.Fatal(err)
	}
	if result, ok := row.area(); !ok || result.Lat != 37.42 || result.Lon != -122.09 {
		t.Fatalf("coarse area %v %v", result, ok)
	}
	row.Country.ISO = "CA"
	if _, ok := row.area(); ok {
		t.Fatal("non-US location returned")
	}
	row.Country.ISO = "US"
	row.Subdivisions[0].ISO = "ZZ"
	if _, ok := row.area(); ok {
		t.Fatal("unrecognized state returned")
	}
	reader := CityAreaFile{Path: filepath.Join(t.TempDir(), "missing.mmdb")}
	defer reader.Close()
	if _, ok := reader.Lookup(netip.MustParseAddr("8.8.8.8")); ok {
		t.Fatal("reported unavailable source as found")
	}
}

func TestPublisherCityLite(t *testing.T) {
	path := os.Getenv("TEST_CITY_AREA_MMDB")
	if path == "" {
		t.Skip("set TEST_CITY_AREA_MMDB to a downloaded DB-IP City Lite release")
	}
	reader := CityAreaFile{Path: path}
	defer reader.Close()
	if a, ok := reader.Lookup(netip.MustParseAddr("8.8.8.8")); !ok || a.City == "" || a.State == "" {
		t.Fatalf("missing US reference area: %+v", a)
	}
	if _, ok := reader.Lookup(netip.MustParseAddr("81.2.69.142")); ok {
		t.Fatal("non-US reference returned an area")
	}
}
