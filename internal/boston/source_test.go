package boston

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAssessmentAddressAndRoleScope(t *testing.T) {
	base := parcel{ID: "0000000001", Number: "12", Street: "Main STREET", City: "ALLSTON", ZIP: "02134", Owner: "Title LLC", Code: "111", Use: "R4", Occupancy: "N"}
	for _, tc := range []struct {
		name string
		edit func(*parcel)
		ok   bool
	}{
		{"documented apartment", func(*parcel) {}, true}, {"owner occupied", func(p *parcel) { p.Occupancy = "Y" }, false},
		{"parking", func(p *parcel) { p.Code = "119" }, false}, {"condominium", func(p *parcel) { p.Use = "CD" }, false},
		{"unit record", func(p *parcel) { p.Unit = "2" }, false}, {"alternate numbers", func(p *parcel) { p.Alpha = "A19" }, false},
		{"reversed range", func(p *parcel) { p.End = "9" }, false}, {"missing site number", func(p *parcel) { p.Number = "" }, false},
		{"single suffix", func(p *parcel) { p.Alpha = "A" }, true}, {"range", func(p *parcel) { p.End = "16" }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := base
			tc.edit(&p)
			_, ok := p.record()
			if ok != tc.ok {
				t.Fatalf("eligibility=%v", ok)
			}
		})
	}
	a, _ := base.record()
	base.ID = "0000000002"
	b, _ := base.record()
	if a.OwnerKey == b.OwnerKey {
		t.Fatal("same name merged across parcels")
	}
	base.Owner = "UNKNOWN"
	c, _ := base.record()
	if c.OwnerKey != "" || c.Owner != "" {
		t.Fatal("publisher placeholder became a profile")
	}
}

func TestAssessmentFetchProjectionAndCompleteness(t *testing.T) {
	for _, valid := range []bool{true, false} {
		h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Query().Get("fields") != fields || strings.Contains(fields, "MAIL") || r.URL.Query().Get("filters") != filters {
				t.Error("unexpected public projection")
			}
			id := 1
			last := r.URL.Query().Get("offset") == "1"
			if last && valid {
				id = 2
			}
			json.NewEncoder(w).Encode(map[string]any{"success": true, "result": map[string]any{"total": 2, "records": []parcel{{Row: id, ID: fmt.Sprintf("%010d", id), Number: "1", Street: "MAIN ST", City: "BOSTON", ZIP: "02115", Code: "111", Use: "R4", Occupancy: "N"}}}})
		}))
		c := Client{HTTP: h.Client(), CKAN: h.URL}
		s, e := c.Fetch(context.Background(), Release{ID: "fixture"})
		h.Close()
		if valid && (e != nil || len(s.Records) != 2) || !valid && e == nil {
			t.Fatalf("valid=%v records=%d error=%v", valid, len(s.Records), e)
		}
	}
}
func TestAssessmentCatalogRequiresPublicDomainAndCurrentRelease(t *testing.T) {
	for _, license := range []string{"odc-pddl", "unknown"} {
		h := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintf(w, `{"success":true,"result":{"license_id":%q,"resources":[{"id":"00000000-0000-0000-0000-000000000001","url":"https://data.boston.gov/download/fy2026-property-assessment-data_rev.csv","format":"CSV","datastore_active":true,"last_modified":"2026-05-22T15:39:06.823803"},{"id":"00000000-0000-0000-0000-000000000002","url":"https://data.boston.gov/download/fy2025-property-assessment-data.csv","format":"CSV","datastore_active":true,"last_modified":"2025-05-01T00:00:00"}]}}`, license)
		}))
		rel, e := (Client{HTTP: h.Client(), CKAN: h.URL}).Release(context.Background())
		h.Close()
		if license == "odc-pddl" && (e != nil || rel.Year != 2026 || rel.Modified.IsZero() || rel.Modified.Location() != time.UTC) || license != "odc-pddl" && e == nil {
			t.Fatalf("catalog result %+v %v", rel, e)
		}
	}
}
