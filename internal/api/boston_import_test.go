package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Salanuh77/landlord-atlas/internal/boston"
)

func TestBostonAssessmentCrossSourceReuseAndOwnerHistory(t *testing.T) {
	ctx := context.Background()
	p := sandboxDB(t)
	sqlFixture(t, p, `INSERT INTO properties(identity_key,address,city,state,zip) VALUES
 ('known','12 Oak Street','Allston','MA','02134'),('duplicate1','40 Pine St','Boston','MA','02134'),('duplicate2','40 Pine St','Allston','MA','02134')`)
	owner := "First Title LLC"
	complete := true
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/package_show":
			fmt.Fprint(w, `{"success":true,"result":{"license_id":"odc-pddl","resources":[{"id":"00000000-0000-0000-0000-000000000001","url":"https://data.boston.gov/download/fy2026-property-assessment-data.csv","format":"CSV","datastore_active":true,"last_modified":"2026-05-22T00:00:00"}]}}`)
		case "/datastore_search":
			var records []map[string]any
			for i, a := range []string{"Oak ST", "Pine ST", "Bay ST"} {
				records = append(records, map[string]any{"_id": i + 1, "PID": fmt.Sprintf("%010d", i+1), "ST_NUM": []string{"12", "40", "5"}[i], "ST_NAME": a, "CITY": "ALLSTON", "ZIP_CODE": "02134", "OWN_OCC": "N", "LUC": "111", "LU": "R4", "OWNER": owner})
			}
			if !complete {
				records = nil
			}
			json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]any{"total": 3, "records": records}})
		default:
			if r.URL.Query().Get("returnCountOnly") == "true" {
				fmt.Fprint(w, `{"count":1}`)
				return
			}
			fmt.Fprint(w, `{"type":"FeatureCollection","features":[{"properties":{"OBJECTID":1,"PID":"0000000001"},"geometry":{"type":"Polygon","coordinates":[[[-71.11,42.35],[-71.10,42.35],[-71.10,42.36],[-71.11,42.35]]]}}]}`)
		}
	}))
	defer upstream.Close()
	client := boston.Client{HTTP: upstream.Client(), CKAN: upstream.URL, GIS: upstream.URL}
	run := func() {
		t.Helper()
		r, e := boston.Import(ctx, p, client, true)
		if e != nil || r.Addresses != 2 || r.Reused != 1 || r.Located != 1 {
			t.Fatalf("import %+v %v", r, e)
		}
	}
	run()
	run()
	var active, history, registrations, listings, props int
	check := func(expectedOld int) {
		t.Helper()
		e := p.QueryRow(ctx, `SELECT count(*) FILTER(WHERE withdrawn_at IS NULL AND role='recorded owner'),count(*) FILTER(WHERE withdrawn_at IS NOT NULL), (SELECT count(*) FROM rental_registrations),(SELECT count(*) FROM rental_listings),(SELECT count(*) FROM properties) FROM relationships WHERE source_id=$1`, boston.SourceID).Scan(&active, &history, &registrations, &listings, &props)
		if e != nil || active != 2 || history != expectedOld || registrations != 0 || listings != 0 || props != 4 {
			t.Fatalf("active=%d historical=%d registrations=%d listings=%d properties=%d %v", active, history, registrations, listings, props, e)
		}
	}
	check(0)
	owner = "New Title LLC"
	run()
	check(2)
	complete = false
	if _, e := boston.Import(ctx, p, client, true); e == nil {
		t.Fatal("accepted incomplete publisher refresh")
	}
	check(2)
	h := New(p, Config{})
	property := fetchFixture(t, h, "/api/properties/1")
	for _, v := range property["relationships"].([]any) {
		r := v.(map[string]any)
		if r["role"] != "recorded owner" || r["reviewable"] != false {
			t.Fatalf("incorrect assessor role: %+v", r)
		}
	}
}
