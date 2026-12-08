package acceptance_test

import (
	"github.com/Salanuh77/landlord-atlas/internal/municipal"
	"testing"
	"time"
)

func TestMunicipalRentalViolations(t *testing.T) {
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
	_, e := w.pool.Exec(w.ctx, `
 INSERT INTO sources(id,state,feed,title,url,license_url,upstream_count,enabled,publisher_modified,checked,priority,imported,last_success)
 VALUES ('MN/minneapolis-licenses','MN','minneapolis-licenses','Test Rental Register','https://example.org/register','https://example.org/register',3,true,now(),current_date,0,3,now());
 INSERT INTO landlords(identity_key,name,kind) VALUES('test-owner','Fixture LLC','LLC');
 INSERT INTO properties(identity_key,address,city,state,zip)
 VALUES('lic:1','10 Example Ave #2','Minneapolis','MN','55401'),('lic:2','20 Example Ave','Minneapolis','MN','55401'),('lic:3','20 Example Ave','Minneapolis','MN','55401'),
 ('unlicensed','30 Example Ave','Minneapolis','MN','55401');
 INSERT INTO source_records SELECT 'MN/minneapolis-licenses',identity_key,id,'hash',1 FROM properties WHERE identity_key LIKE 'lic:%';
 INSERT INTO relationships(landlord_id,property_id,source_id,external_id,role,verification,confidence,effective_from)
 SELECT l.id,p.id,'MN/minneapolis-licenses','T-1','owner','documented',1,'2025-01-01' FROM landlords l,properties p WHERE p.identity_key='lic:1';
 `)
	if e != nil {
		t.Fatal(e)
	}
	window, _ := municipal.NewWindow("2026-12-01", "2026-12-06")
	date := "2026-12-05"
	a := municipal.Observation{ID: "row-a", Address: "10 EXAMPLE AVE #2", Case: 101, Code: "HIS701", Status: "Abate", CaseStatus: "Closed", Processed: "2026-12-02", Resolved: &date}
	b := a
	b.ID = "row-b"
	b.Address = "20 EXAMPLE AVE"
	c := a
	c.ID = "row-c"
	c.Address = "30 EXAMPLE AVE"
	d := a
	d.ID = "row-d"
	d.Address = "10 EXAMPLE AVE"
	snapshot := municipal.Snapshot{Window: window, Modified: time.Now().UTC(), Total: 4, Observations: []municipal.Observation{a, b, c, d}}
	for range 2 {
		result, e := municipal.Save(w.ctx, w.pool, snapshot)
		if e != nil {
			t.Fatal(e)
		}
		if result.Imported != 1 || result.Ambiguous != 1 || result.Unmatched != 2 {
			t.Fatalf("unexpected match counts: %+v", result)
		}
	}
	if e = w.count("SELECT count(*) FROM housing_violations WHERE issued IS NULL AND processed_on='2026-12-02' AND resolved_on='2026-12-05' AND source_status='Abate' AND case_status='Closed'", 1); e != nil {
		t.Fatal(e)
	}
	var id int64
	if e = w.pool.QueryRow(w.ctx, "SELECT id FROM landlords WHERE identity_key='test-owner'").Scan(&id); e != nil {
		t.Fatal(e)
	}
	if e = w.profile(id); e != nil {
		t.Fatal(e)
	}
	violations, e := w.list("violations")
	if e != nil {
		t.Fatal(e)
	}
	if len(violations) != 0 {
		t.Fatal("a processing date alone must not attribute a violation to a landlord")
	}
	snapshot.Observations = nil
	snapshot.Total = 0
	if _, e = municipal.Save(w.ctx, w.pool, snapshot); e != nil {
		t.Fatal(e)
	}
	if e = w.count("SELECT count(*) FROM housing_violations", 0); e != nil {
		t.Fatal(e)
	}
}
