package api

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/Salanuh77/landlord-atlas/internal/metrolist"
)

type metrolistTransport struct {
	body  string
	calls int
}

func (m *metrolistTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if req.URL.String() != metrolist.Source || req.Method != "GET" {
		return nil, fmt.Errorf("unexpected request: %s", req.URL.Path)
	}
	m.calls++
	return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(m.body)), Header: make(http.Header)}, nil
}

func TestMetrolistOpportunities(t *testing.T) {
	p := sandboxDB(t)
	ctx := context.Background()
	h := New(p, Config{})
	sqlFixture(t, p, `INSERT INTO properties(identity_key,address,city,state,zip) VALUES
    ('a','22 TEST ST.','Boston','MA','02118'),
    ('b','22 Test St','Boston','NY','14025'),
    ('d','23 Test St','Boston','MA','02118'),
    ('e','23 Test Street','Boston','MA','02119'),
    ('f','24 Test St','Elsewhere','MA','02118'),
    ('g','25 Test St','Boston','MA','02118')`)
	// Serial fixture isolates the source HTTP exchange. No public network is used.
	old := http.DefaultTransport
	mock := &metrolistTransport{}
	http.DefaultTransport = mock
	t.Cleanup(func() { http.DefaultTransport = old })
	row := func(id int, kind, address, listed, deadline string) string {
		return fmt.Sprintf(`{"offer":"rent","incomeRestricted":true,"assignment":%q,"id":"%d-r-%s","slug":"listing-%d",
        "listingDate":"%sT00:01:00","applicationDueDate":%q,"streetAddress":%q,"city":"Boston",
        "units":[{"bedrooms":1,"priceRate":"monthly","price":1500,"amiQualification":80}]}`, kind, id, kind[:1], id, listed, deadline, address)
	}
	first := row(1, "first", "22 Test Street", "2020-01-01", "")
	mock.body = "[" + strings.Join([]string{first, first,
		row(2, "waitlist", "22 Test St", "2020-01-01", "2099-01-01"),
		row(3, "lottery", "23 Test St", "2020-01-01", ""),
		row(4, "first", "24 Test St", "2020-01-01", ""),
		row(5, "first", "25 Test St", "2020-01-01", "2021-01-01"),
		row(6, "first", "25 Test St", "2099-01-01", ""),
		row(7, "lottery", "25 Test St", "2020-01-01", "2099-01-01"),
		row(8, "waitlist", "22 Test St Unit 3", "2020-01-01", ""),
	}, ",") + "]"
	r, err := metrolist.Refresh(ctx, p, false)
	if err != nil || r.Matched != 3 || r.Eligible != 8 {
		t.Fatalf("%+v %v", r, err)
	}
	r, err = metrolist.Refresh(ctx, p, false)
	if err != nil || !r.Skipped || mock.calls != 1 {
		t.Fatalf("repeat import: %+v %v, calls=%d", r, err, mock.calls)
	}
	index := func() []any { return fetchFixture(t, h, "/api/metrolist")["items"].([]any) }
	current := index()
	if len(current) != 2 || current[0].(obj)["id"] != float64(1) || current[1].(obj)["id"] != float64(6) {
		t.Fatal(current)
	}
	detail := fetchFixture(t, h, "/api/properties/1")
	card := fetchFixture(t, h, "/api/properties?q=22+Test&state=MA")["items"].([]any)[0].(obj)
	for _, v := range []obj{current[0].(obj), detail, card} {
		opportunities := v["metrolist_opportunities"].([]any)
		if len(opportunities) != 2 || opportunities[0].(obj)["kind"] != "first" || opportunities[1].(obj)["kind"] != "waitlist" {
			t.Fatal(v)
		}
	}
	mock.body = "["
	if _, err = metrolist.Refresh(ctx, p, true); err == nil || len(index()) != 2 {
		t.Fatal("invalid snapshot replaced publication")
	}
	sqlFixture(t, p, `INSERT INTO properties(identity_key,address,city,state,zip) VALUES ('duplicate','22 Test Street','Boston','MA','02118')`)
	if len(index()) != 1 {
		t.Fatal("new duplicate address did not suppress publication")
	}
	sqlFixture(t, p, `UPDATE metrolist_opportunities SET checked_at=now()-interval '31 hours'`)
	if len(index()) != 0 {
		t.Fatal("stale data remained visible")
	}
	mock.body = `[{"offer":"sale"}]`
	if r, err = metrolist.Refresh(ctx, p, true); err != nil || r.Matched != 0 {
		t.Fatalf("%+v %v", r, err)
	}
	var n int
	if err = p.QueryRow(ctx, "SELECT count(*) FROM metrolist_opportunities").Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
}
