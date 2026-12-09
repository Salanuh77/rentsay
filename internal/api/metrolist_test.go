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
    ('g','25 Test St','Boston','MA','02118');
    INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority)
    VALUES ('fixture','MA','fixture','Test register','https://example.org/register','https://example.org/terms',3,true,now(),current_date,1);
    INSERT INTO landlords(identity_key,name,kind) VALUES ('one','Test Rentals','LLC'), ('two','Former Role','LLC');
    INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence,effective_from,effective_to)
    VALUES (1,1,'fixture','a','manager','documented',1,'2020-01-01',NULL),
    (2,1,'fixture','b','manager','documented',1,'2020-01-01','2021-01-01'),
    (2,1,'fixture','c','owner','documented',1,current_date+1,NULL),
    (2,1,'fixture','d','manager','submitted',1,'2020-01-01',NULL)`)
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
	if err != nil || r.Matched != 3 || r.Eligible != 8 || r.Published != 6 {
		t.Fatalf("%+v %v", r, err)
	}
	r, err = metrolist.Refresh(ctx, p, false)
	if err != nil || !r.Skipped || mock.calls != 1 {
		t.Fatalf("repeat import: %+v %v, calls=%d", r, err, mock.calls)
	}
	index := func() []any { return fetchFixture(t, h, "/api/metrolist")["items"].([]any) }
	current := index()
	if len(current) != 5 || current[0].(obj)["id"] != float64(1) {
		t.Fatal(current)
	}
	roles := current[0].(obj)["landlords"].([]any)
	if len(roles) != 1 || roles[0].(obj)["name"] != "Test Rentals" || roles[0].(obj)["role"] != "manager" || roles[0].(obj)["id"] != float64(1) {
		t.Fatal(roles)
	}
	sqlFixture(t, p, `UPDATE sources SET enabled=false WHERE id='fixture'`)
	detached := index()[0].(obj)
	if detached["id"] != float64(1) || len(detached["landlords"].([]any)) != 0 {
		t.Fatal("disabled relationship source still visible", detached)
	}
	sqlFixture(t, p, `UPDATE sources SET enabled=true WHERE id='fixture'`)
	if len(index()[0].(obj)["landlords"].([]any)) != 1 {
		t.Fatal("restored role is missing")
	}
	unlinked := map[string]bool{}
	for _, entry := range current {
		v := entry.(obj)
		if v["id"] == nil {
			apps := v["metrolist_opportunities"].([]any)
			if len(v["landlords"].([]any)) != 0 || len(apps) != 1 || apps[0].(obj)["url"] == "" {
				t.Fatal(v)
			}
			unlinked[v["address"].(string)] = true
		}
	}
	if len(unlinked) != 3 || !unlinked["23 Test St"] || !unlinked["24 Test St"] || !unlinked["22 Test St Unit 3"] {
		t.Fatal(unlinked)
	}
	page := fetchFixture(t, h, "/api/metrolist?limit=3")
	tail := fetchFixture(t, h, "/api/metrolist?limit=3&cursor=3")
	if page["next_cursor"] != float64(3) || tail["next_cursor"] != nil || len(tail["items"].([]any)) != 2 {
		t.Fatal(page, tail)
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
	if _, err = metrolist.Refresh(ctx, p, true); err == nil || len(index()) != 5 {
		t.Fatal("invalid snapshot replaced publication")
	}
	sqlFixture(t, p, `INSERT INTO properties(identity_key,address,city,state,zip) VALUES ('duplicate','22 Test Street','Boston','MA','02118')`)
	if len(index()) != 6 || len(fetchFixture(t, h, "/api/properties/1")["metrolist_opportunities"].([]any)) != 0 {
		t.Fatal("new duplicate address must detach both applications and keep them in the source directory")
	}
	sqlFixture(t, p, `DELETE FROM properties WHERE id=6`)
	for _, entry := range index() {
		if entry.(obj)["id"] != nil || len(entry.(obj)["landlords"].([]any)) != 0 {
			t.Fatal(entry)
		}
	}
	sqlFixture(t, p, `UPDATE metrolist_opportunities SET checked_at=now()+interval '1 hour'`)
	if len(index()) != 0 {
		t.Fatal("future observation remained visible")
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
