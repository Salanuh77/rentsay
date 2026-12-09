package nyrentals

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestPublicRentalsAreBuildingSpecific(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Cookie") != "" || r.Header.Get("Authorization") != "" {
			t.Error("public requests must remain anonymous")
		}
		switch r.URL.RequestURI() {
		case "/SearchLotteries":
			if r.Method != "POST" {
				t.Error(r.Method)
			}
			fmt.Fprint(w, `{"sales":[{"lotteryId":11}],"rentals":[{"lotteryId":5,"propertyTypeId":2,"lotteryEndDate":"2026-12-09T00:00:00","minIncome":80265,"rents":"1450,2200"},{"lotteryId":6,"propertyTypeId":2,"lotteryEndDate":"2026-12-08T00:00:00"}]}`)
		case "/GetLotteryAdvertisement?lotteryId=5":
			calls++
			fmt.Fprint(w, `{"lotteryId":5,"propertyTypeId":2,"endDate":"2026-12-09T00:00:00","lotteryBuildings":[
    {"buildingId":61,"address":"1 Park St","city":"Bronx","state":"NY","zip":"10451"},
    {"buildingId":62,"address":"2 Park St","city":"Bronx","state":"NY","zip":"10451"}],
   "units":[{"address":"1 Park St","city":"Bronx","actualRent":1450.80,"unitLayoutTypeName":"Studio","unitRegulatoryMechanismAmi":60,"unitIncome":[{"minIncome":80265}]},
   {"address":"1 PARK ST","city":"Bronx","actualRent":1450.8,"unitLayoutTypeName":"Studio","unitRegulatoryMechanismAmi":60},
   {"address":"2 Park St","city":"Bronx","actualRent":2200,"unitLayoutTypeName":"2 Bedroom"},
   {"address":"2 Park St","city":"Bronx","actualRent":2200,"unitLayoutTypeName":"3 Bedroom","estimatedSalePrice":200000},
   {"address":"3 Park St","city":"Bronx","actualRent":2500,"unitLayoutTypeName":"2 Bedroom"}]}`)
		default:
			t.Errorf("unexpected lottery %s", r.URL)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	// The publisher deadline is inclusive in New York even after midnight UTC.
	rows, err := load(context.Background(), srv.Client(), srv.URL+"/", 0, time.Date(2026, 12, 10, 3, 0, 0, 0, time.UTC))
	if err != nil || len(rows) != 2 || calls != 1 {
		t.Fatalf("%+v %v calls=%d", rows, err, calls)
	}
	if rows[0].ID != "nyc:5:61" || len(rows[0].Units) != 1 || rows[0].Units[0] != (unit{0, 145080, 60}) || rows[0].Restricted == nil || !*rows[0].Restricted {
		t.Fatal(rows[0])
	}
	if rows[1].ID != "nyc:5:62" || len(rows[1].Units) != 1 || rows[1].Units[0] != (unit{2, 220000, 0}) || rows[1].Restricted != nil {
		t.Fatal(rows[1])
	}
}

func TestMalformedOrAmbiguousAdvertisements(t *testing.T) {
	l := lottery{77, 2, "2027-01-01T00:00:00"}
	b := building{4, "1 Park St", "Bronx", "NY", "10451"}
	ad := advertisement{77, 2, l.LotteryEndDate, []building{b, b}, []advertisedUnit{{b.Address, b.City, "1 Bedroom", 1925, 0, 90}}}
	if rows, err := extract(l, ad, "2026-12-09"); err != nil || len(rows) > 0 {
		t.Fatal(rows, err)
	}
	b.State = "US"
	ad.LotteryBuildings = []building{b}
	if rows, err := extract(l, ad, "2026-12-09"); err != nil || len(rows) > 0 {
		t.Fatal(rows, err)
	}
	for _, bad := range []advertisement{{LotteryID: 100, PropertyTypeID: 2, EndDate: l.LotteryEndDate}, {LotteryID: 77, PropertyTypeID: 1, EndDate: l.LotteryEndDate}, {LotteryID: 77, PropertyTypeID: 2, EndDate: "2026-01-01T00:00:00"}} {
		if _, err := extract(l, bad, "2026-12-09"); err == nil {
			t.Fatal(bad)
		}
	}
}
