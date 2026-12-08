package acceptance_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Salanuh77/landlord-atlas/internal/graph"
)

func TestPublicRentalGraph(t *testing.T) {
	ctx := context.Background()
	admin := testDatabase(t)
	var w world
	t.Cleanup(func() {
		if err := w.close(admin); err != nil {
			t.Error(err)
		}
	})
	if err := w.open(ctx, admin); err != nil {
		t.Fatal(err)
	}
	if err := w.fixture(); err != nil {
		t.Fatal(err)
	}
	_, err := w.pool.Exec(ctx, `INSERT INTO accounts(handle,password_hash) VALUES('tenant_graph','fixture');
	INSERT INTO reviews(landlord_id,account_id,property_id,start_month,end_month,rating,would_rent_again,body,status)
	 SELECT l.id,a.id,p.id,'2024-01-01','2024-02-01',4,true,'Laundry worked well during our lease.', 'published'
	 FROM landlords l JOIN properties p USING(identity_key) CROSS JOIN accounts a WHERE l.identity_key='fixture:md';
	INSERT INTO property_review_scores(review_id,property_id,category,score) SELECT id,property_id,'laundry',4 FROM reviews;
	INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence)
	 SELECT l.id,p.id,'test-md','graph-history','manager','documented',0.9 FROM landlords l CROSS JOIN properties p
	 WHERE l.identity_key='fixture:md' AND p.identity_key='fixture:or'`)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	graph.Register(mux, w.pool)
	query := func(q string) (int, string) {
		body, _ := json.Marshal(map[string]string{"query": q})
		req := httptest.NewRequest(http.MethodPost, "/api/graphql", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)
		return res.Code, res.Body.String()
	}
	code, result := query(fmt.Sprintf(`{landlord(id:"%d"){name rentals(first:1){items{property{address}} nextCursor} reviews(first:2){items{body property{address} propertyScores{category score}}}} property(id:"%d"){images{items{id}} listings{items{id}} relationships(first:1){items{landlord{name}}}} missing:property(id:"99999"){address} region(dataset:"unknown", geoid:"24"){name}}`, w.maryland, w.mdProperty))
	if code != 200 || strings.Contains(result, `"errors"`) {
		t.Fatalf("graph HTTP %d: %s", code, result)
	}
	for _, expected := range []string{`"address":"110 Juniper Lane"`, `"category":"laundry","score":4`, `"nextCursor":"1"`, `"missing":null`, `"region":null`} {
		if !strings.Contains(result, expected) {
			t.Errorf("missing %s in %s", expected, result)
		}
	}
	_, result = query(fmt.Sprintf(`{landlord(id:"%d"){ rentals(first:1,after:"1"){items{property{address}} nextCursor}}}`, w.maryland))
	if !strings.Contains(result, "220 Larch Street") || !strings.Contains(result, `"nextCursor":null`) {
		t.Fatal(result)
	}
	for _, q := range []string{`{landlord(id:"1"){rentals(first:50){items{property{relationships(first:50){items{id}}}}}}}`, `{landlord(id:"1"){reviews(after:"invalid"){items{id}}}}`, `{landlord(id:"1"){reviews{items{startMonth}}}}`, `mutation{addReview}`} {
		if _, result := query(q); !strings.Contains(result, `"errors"`) {
			t.Errorf("expected rejected query %s: %s", q, result)
		}
	}
	w.pool.Close()
	if status, _ := query(`{landlord(id:"1"){name}}`); status != http.StatusServiceUnavailable {
		t.Fatalf("unavailable reader returned HTTP %d", status)
	}
}
