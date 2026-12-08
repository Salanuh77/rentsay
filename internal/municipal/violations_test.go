package municipal

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestWindowBounds(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		ok   bool
	}{{"2026-02-01", "2026-03-01", true}, {"2026-01-01", "2026-02-01", true}, {"2026-01-01", "2026-02-02", false}, {"2026-03-04", "2026-03-04", false}, {"2026-02-29", "2026-03-01", false}} {
		_, e := NewWindow(tc.a, tc.b)
		if (e == nil) != tc.ok {
			t.Errorf("window %s to %s: %v", tc.a, tc.b, e)
		}
	}
}
func TestMunicipalPublisherBoundaries(t *testing.T) {
	w, _ := NewWindow("2026-12-01", "2026-12-06")
	for _, tc := range []struct {
		name   string
		change func(r *row)
		keep   bool
	}{
		{"rental inspection", func(r *row) {}, true}, {"nuisance", func(r *row) { r.Group = "Nuisance" }, false}, {"commercial", func(r *row) { r.CaseType = "FIS" }, false},
		{"outside window", func(r *row) { d := w.End.UnixMilli(); r.Processed = &d }, false}, {"empty address", func(r *row) { r.Address = "" }, false},
		{"private narrative in code", func(r *row) { r.Code = "Personal details or narrative" }, false},
		{"no source status", func(r *row) { r.Status = " " }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := w.Start.UnixMilli()
			r := row{Case: 101, Address: " 10 Example St #2 ", Code: "HIS136", CaseType: "HIS", Group: "HISRENTAL", Processed: &d}
			tc.change(&r)
			obs, ok := normalize(r, w)
			if ok != tc.keep {
				t.Fatalf("keep=%v", ok)
			}
			if ok && (obs.Address != "10 EXAMPLE ST #2" || obs.Processed != "2026-12-01" || obs.Resolved != nil) {
				t.Fatalf("incorrect normalized fields: %v", obs)
			}
		})
	}
}
func TestFetchPrivacyAndStableSnapshot(t *testing.T) {
	w, _ := NewWindow("2026-12-01", "2026-12-06")
	start := w.Start.UnixMilli()
	for _, changing := range []bool{true, false} {
		reads := 0
		server := httptest.NewServer(http.HandlerFunc(func(out http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/" {
				reads++
				stamp := 1
				if changing {
					stamp = reads
				}
				fmt.Fprintf(out, `{"serviceItemID":"96f3ea4697a64e0abaa2f33853048e0b","editingInfo":{"dataLastEditDate":%d}}`, stamp)
				return
			}
			q := r.URL.Query()
			if q.Get("returnCountOnly") == "true" {
				fmt.Fprint(out, `{"count":3}`)
				return
			}
			if q.Get("outFields") != Fields || strings.Contains(Fields, "Description") || q.Get("returnGeometry") != "false" || !strings.Contains(q.Get("where"), "Case_Group='HISRENTAL'") {
				t.Errorf("unexpected publisher field selection")
			}
			fmt.Fprint(out, `{"features":[`)
			for i, status := range []string{" ", " ", "Abate"} {
				if i > 0 {
					fmt.Fprint(out, ",")
				}
				fmt.Fprintf(out, `{"attributes":{"OBJECTID":%d,"Display":"10 Sample Avenue","Violation_Case_ID":123,"Violation_Code":"HIS701","Case_Type":"HIS","Case_Group":"HISRENTAL","Status_Violation":"%s","Processed_Date":%d}}`, i+1, status, start)
			}
			fmt.Fprint(out, `]}`)
		}))
		s, e := Fetch(t.Context(), &http.Client{Timeout: time.Second}, server.URL, w)
		server.Close()
		if changing {
			if e == nil {
				t.Fatal("accepted changed upstream snapshot")
			}
			continue
		}
		if e != nil {
			t.Fatal(e)
		}
		if s.Total != 3 || s.Result.Conflicts != 1 || s.Result.Duplicates != 1 || len(s.Observations) != 0 {
			t.Fatalf("unexpected source collapse: %+v", s.Result)
		}
	}
}
