package api

import (
	"net/http/httptest"
	"testing"
)

func TestPropertyAddressPrefixAndLegacySearch(t *testing.T) {
	p := sandboxDB(t)
	h := New(p, Config{})
	sqlFixture(t, p, `INSERT INTO properties(identity_key,address,city,state,zip) VALUES
	 ('suffix','112 Main St','Orono','ME','04473'),('prefix','12 MAIN Street','Orono','ME','04473'),
	 ('other','12 Main St','Portland','OR','97201'),('more','12 Main Street Rear','Orono','ME','04473'),
	 ('wild','12 %Market Road','Orono','ME','04473')`)
	read := func(path string) ([]any, map[string]any) {
		d := fetchFixture(t, h, "/api/properties?"+path)
		return d["items"].([]any), d
	}
	first, d := read("match=street&q=12+Main&state=ME&limit=1")
	if len(first) != 1 || first[0].(map[string]any)["id"] != float64(2) || d["match"] != "street" || d["next_cursor"] != "p.2" {
		t.Fatal(d)
	}
	second, d := read("match=street&q=12+Main&state=ME&limit=1&cursor=p.2")
	if len(second) != 1 || second[0].(map[string]any)["id"] != float64(4) || d["next_cursor"] != nil {
		t.Fatal(d)
	}
	legacy, d := read("q=12+Main&state=ME&limit=1")
	if len(legacy) != 1 || legacy[0].(map[string]any)["id"] != float64(1) || d["next_cursor"] != "1" {
		t.Fatal(d)
	}
	continued, d := read("match=street&q=12+Main&state=ME&cursor=1")
	if len(continued) != 2 || d["match"] != nil {
		t.Fatal(d)
	}
	fallback, d := read("match=street&q=2+Main&state=ME")
	if len(fallback) != 3 || d["match"] != nil {
		t.Fatal(d)
	}
	photo, d := read("match=street&q=12+Main&state=ME&has_photo=1")
	if len(photo) != 0 {
		t.Fatal(d)
	}
	literal, d := read("match=street&q=12+%25M&state=ME")
	if len(literal) != 1 || literal[0].(map[string]any)["id"] != float64(5) {
		t.Fatal(d)
	}
	for _, path := range []string{"match=starts", "match=street&q=12+Main&cursor=p.bad", "q=city&cursor=p.1"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", "/api/properties?state=ME&"+path, nil))
		if w.Code != 400 {
			t.Fatalf("invalid filter returned %d: %s", w.Code, path)
		}
	}
}
