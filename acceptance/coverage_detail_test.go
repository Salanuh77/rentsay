package acceptance_test

import "testing"

func TestCoverageDetail(t *testing.T) {
	admin := testDatabase(t)
	w := world{}
	t.Cleanup(func() {
		if e := w.close(admin); e != nil {
			t.Error(e)
		}
	})
	if e := w.open(t.Context(), admin); e != nil {
		t.Fatal(e)
	}
	if e := w.fixture(); e != nil {
		t.Fatal(e)
	}
	request := func(state string) {
		t.Helper()
		if e := w.call("GET", "/coverage/"+state, nil, false); e != nil {
			t.Fatal(e)
		}
	}
	request("md")
	rows, e := w.list("directory_sources")
	if e != nil {
		t.Fatal(e)
	}
	if len(rows) != 1 || rows[0]["title"] != "Test Maryland Register" || rows[0]["upstream_rows"] != float64(20) || rows[0]["indexed_rows"] != float64(1) || rows[0]["last_import"] == nil {
		t.Fatalf("unexpected active directory feeds: %v", rows)
	}
	candidates, e := w.list("research_sources")
	if e != nil {
		t.Fatal(e)
	}
	if len(candidates) == 0 {
		t.Fatal("missing Maryland publisher candidates")
	}
	allowed := map[string]bool{"locality": true, "title": true, "purpose": true, "checked": true, "publisher_url": true, "clearance": true, "terms_url": true}
	for _, candidate := range candidates {
		for field := range candidate {
			if !allowed[field] {
				t.Fatalf("unexpected public field %q", field)
			}
		}
	}
	request("HI")
	rows, e = w.list("directory_sources")
	if e != nil || len(rows) != 0 {
		t.Fatalf("unexpected directory feeds with no imports: %v %v", rows, e)
	}
	candidates, e = w.list("research_sources")
	if e != nil || len(candidates) == 0 {
		t.Fatalf("Hawaii research: %v", e)
	}
	request("ZZ")
	if e := w.expect(404); e != nil {
		t.Fatal(e)
	}
}
