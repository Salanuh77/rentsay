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
	// A licensed manual import has no polling job. A tenant assertion can carry
	// a public source link without becoming a directory feed.
	_, err := w.pool.Exec(w.ctx, `INSERT INTO sources
	(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority,last_success,imported)
	VALUES ('fixture/manual','MD','authorized-provider','Manual permit data','https://example.org/data','https://example.org/terms',10,false,now(),current_date,2,now(),5),
	('fixture/note','MD','community','Community assertion','/api/submissions/1','/api/submissions/1',0,false,now(),current_date,2,now(),0)`)
	if err != nil {
		t.Fatal(err)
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
	if len(rows) != 2 || rows[1]["title"] != "Test Maryland Register" || rows[1]["upstream_rows"] != float64(20) || rows[1]["indexed_rows"] != float64(1) || rows[1]["last_import"] == nil {
		t.Fatalf("unexpected active directory feeds: %v", rows)
	}
	if rows[0]["title"] != "Manual permit data" || rows[0]["publisher_url"] != "https://example.org/data" || rows[0]["indexed_rows"] != float64(5) {
		t.Fatalf("missing licensed manual import: %v", rows[0])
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
