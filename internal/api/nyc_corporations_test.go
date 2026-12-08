package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Salanuh77/landlord-atlas/internal/nychpd"
)

func TestNYCCorporateOwnerPublication(t *testing.T) {
	p := sandboxDB(t)
	ctx := context.Background()
	var incomplete atomic.Bool
	var requests atomic.Int32
	roles := []string{"CorporateOwner", "CorporateOwner", "CorporateOwner", "CorporateOwner", "IndividualOwner", "Agent", "HeadOfficer", "Officer", "Shareholder", "Lessee", "JointOwner", "SiteManager", "CorporateOwner"}
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		q := r.URL.Query()
		if r.URL.Path == "/api/catalog/v1" {
			fmt.Fprintf(w, `{"results":[{"resource":{"id":%q,"data_updated_at":"2026-01-01T00:00:00Z"}}]}`, q.Get("ids"))
			return
		}
		if q.Get("$select") == "count(*) as n" {
			fmt.Fprintf(w, `[{"n":"%d"}]`, len(roles))
			return
		}
		if incomplete.Load() {
			fmt.Fprint(w, "[]")
			return
		}
		contacts := strings.Contains(r.URL.Path, "feu5-w2e2")
		if contacts && (q.Get("$where") != "type='CorporateOwner'" || q.Get("$select") != "registrationcontactid,registrationid,type,corporationname") {
			t.Errorf("unexpected corporate contact fields or ownership filter %s", r.URL.RawQuery)
		}
		rows := make([]map[string]string, 0, len(roles))
		for i, role := range roles {
			id := fmt.Sprint(i + 1)
			if contacts {
				name := "Twin Buildings, L.L.C."
				switch i {
				case 2:
					name = "#"
				case 3:
					name = ""
				}
				rows = append(rows, map[string]string{"registrationid": id, "registrationcontactid": id, "type": role, "corporationname": name})
			} else {
				end := "2099-12-31"
				if i == len(roles)-1 {
					end = "2001-01-01"
				}
				rows = append(rows, map[string]string{"registrationid": id, "buildingid": id, "boro": "QUEENS", "housenumber": id, "streetname": "Rental Road", "zip": "11372", "lastregistrationdate": "2000-01-01", "registrationenddate": end})
			}
		}
		json.NewEncoder(w).Encode(rows)
	}))
	defer mock.Close()
	client := nychpd.Client{Base: mock.URL, HTTP: mock.Client()}
	for range 2 {
		n, err := nychpd.RefreshCorporations(ctx, p, client, true)
		if err != nil || n != 2 {
			t.Fatalf("published corporate records = %d, %v", n, err)
		}
	}
	before := requests.Load()
	if n, err := nychpd.RefreshCorporations(ctx, p, client, false); n != 0 || err != nil || requests.Load() != before {
		t.Fatalf("unexpected scheduled refetch %d %v", n, err)
	}
	incomplete.Store(true)
	if _, err := nychpd.RefreshCorporations(ctx, p, client, true); err == nil {
		t.Fatal("accepted incomplete feed")
	}
	var profiles, buildings, edges int
	err := p.QueryRow(ctx, `SELECT count(DISTINCT l.id),count(DISTINCT p.id),count(*) FROM relationships r JOIN landlords l ON r.landlord_id=l.id JOIN properties p ON r.property_id=p.id WHERE r.source_id='NY/nyc-hpd-corporate-owners' AND r.role='owner' AND r.withdrawn_at IS NULL AND l.name='Twin Buildings, L.L.C.' AND l.kind='LLC' AND p.city='Queens'`).Scan(&profiles, &buildings, &edges)
	if err != nil || profiles != 2 || buildings != 2 || edges != 2 {
		t.Fatalf("separate registrations = %d,%d,%d %v", profiles, buildings, edges, err)
	}
	var total int
	if err = p.QueryRow(ctx, "SELECT count(*) FROM landlords").Scan(&total); err != nil || total != 2 {
		t.Fatalf("incorrectly admitted additional contacts: %d %v", total, err)
	}
}

func TestNYCParcelBudgetResumes(t *testing.T) {
	p := sandboxDB(t)
	ctx := context.Background()
	sqlFixture(t, p, `WITH added AS (
 INSERT INTO properties(identity_key,address,city,state,zip)
 SELECT 'parcel-fixture-'||i,i||' Fixture Road','Queens','NY','11372' FROM generate_series(1,6001) i RETURNING id)
 INSERT INTO nyc_hpd_parcels(property_id,bbl) SELECT id,4000000000+row_number() OVER(ORDER BY id) FROM added`)
	var downloads atomic.Int32
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/catalog/v1" {
			fmt.Fprint(w, `{"results":[{"resource":{"id":"64uk-42ks","data_updated_at":"2026-01-01T00:00:00Z"}}]}`)
			return
		}
		downloads.Add(1)
		fmt.Fprint(w, "bbl,latitude,longitude,numbldgs,bldgclass,garagearea\n")
	}))
	defer mock.Close()
	client := nychpd.Client{Base: mock.URL, HTTP: mock.Client()}
	for _, want := range []struct{ downloads, pending int }{{20, 1}, {21, 0}, {21, 0}} {
		if _, err := nychpd.Coordinates(ctx, p, client); err != nil {
			t.Fatal(err)
		}
		var pending int
		if err := p.QueryRow(ctx, "SELECT count(*) FROM nyc_hpd_parcels WHERE status='pending'").Scan(&pending); err != nil {
			t.Fatal(err)
		}
		if int(downloads.Load()) != want.downloads || pending != want.pending {
			t.Fatalf("got downloads %d, pending %d, want %+v", downloads.Load(), pending, want)
		}
	}
}
