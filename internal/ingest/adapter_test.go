package ingest

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"github.com/Salanuh77/landlord-atlas/registry"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

//go:embed testdata/hud-developments-fl.json
var developmentFixture []byte

func sourceFor(t testing.TB, state, feed string) registry.Source {
	t.Helper()
	sources, e := registry.Load()
	if e != nil {
		t.Fatal(e)
	}
	for _, s := range sources {
		if s.State == state && s.Feed == feed {
			return s
		}
	}
	t.Fatalf("source %s/%s missing", state, feed)
	return registry.Source{}
}
func testClient(server *httptest.Server) *Client {
	return &Client{HTTP: server.Client(), slot: make(chan struct{}, 2), tick: time.NewTicker(time.Millisecond)}
}

func TestFetchHUDDevelopmentFixture(t *testing.T) {
	s := sourceFor(t, "FL", "public-developments")
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/query" || !strings.Contains(q.Get("where"), "OBJECTID > 0") || !strings.Contains(q.Get("where"), "STD_ST='FL'") || q.Get("orderByFields") != "OBJECTID ASC" {
			t.Errorf("unexpected cursor query %s", r.URL)
		}
		fields := strings.Split(q.Get("outFields"), ",")
		if slices.Contains(fields, "*") || slices.Contains(fields, "MGMT_CONTACT_EMAIL_TEXT") || !slices.Contains(fields, "PARTICIPANT_CODE") {
			t.Errorf("unexpected public fields %v", fields)
		}
		w.Write(developmentFixture)
	}))
	defer service.Close()
	s.Definition.URL = service.URL
	c := testClient(service)
	defer c.Close()
	page, e := c.Fetch(t.Context(), s, 0)
	if e != nil {
		t.Fatal(e)
	}
	if len(page.Rows) != 2 || page.Cursor != 7 || page.Done {
		t.Fatalf("incomplete page handling: %+v", page)
	}
	row := page.Rows[0]
	if row.Identity != "hud-authority:FL082" || row.Property != "hud-development:FL082000001" || row.Address != "845 W Swoope Ave" || row.Role != "housing authority" || row.Lat == nil || *row.Lat != 28.602079 {
		t.Fatalf("incorrect mapping: %+v", row)
	}
}

func TestFetchRejectsInvalidPublisherPages(t *testing.T) {
	s := sourceFor(t, "FL", "public-developments")
	for _, tc := range []struct {
		name, body string
		status     int
	}{
		{"error in successful response", `{"error":{"code":400,"message":"bad field"}}`, 200}, {"throttled", `{}`, 429},
		{"invalid json", `{"features":`, 200}, {"missing features", `{}`, 200}, {"empty continuation", `{"features":[],"exceededTransferLimit":true}`, 200},
		{"old cursor", `{"features":[{"attributes":{"OBJECTID":7}}]}`, 200}, {"repeated cursor", `{"features":[{"attributes":{"OBJECTID":8}},{"attributes":{"OBJECTID":8}}]}`, 200},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status); w.Write([]byte(tc.body)) }))
			defer srv.Close()
			s.Definition.URL = srv.URL
			c := testClient(srv)
			defer c.Close()
			if _, e := c.Fetch(t.Context(), s, 7); e == nil {
				t.Fatal("invalid page accepted")
			}
		})
	}
}
func TestCancellationWhileWaitingForWorkerSlot(t *testing.T) {
	c := NewClient()
	defer c.Close()
	for range cap(c.slot) {
		c.slot <- struct{}{}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, e := c.Fetch(ctx, registry.Source{}, 0)
	if !errors.Is(e, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", e)
	}
}

func fixtureAttributes(t testing.TB) map[string]any {
	t.Helper()
	var payload struct {
		Features []struct{ Attributes map[string]any }
	}
	if e := json.Unmarshal(developmentFixture, &payload); e != nil {
		t.Fatal(e)
	}
	return payload.Features[0].Attributes
}
func TestNormalizeHousingAuthority(t *testing.T) {
	s := sourceFor(t, "FL", "public-developments")
	for _, tc := range []struct {
		field string
		value any
		keep  bool
	}{
		{"STD_ADDR", "", false}, {"STD_ST", "CA", false}, {"DEVELOPMENT_CODE", nil, false},
		{"FORMAL_PARTICIPANT_NAME", "unknown", true}, {"FORMAL_PARTICIPANT_NAME", "", true}, {"FORMAL_PARTICIPANT_NAME", "N/A", true},
		{"LAT", 91.0, true}, {"LON", -181.0, true}, {"LAT", "NaN", true}, {"LON", nil, true},
	} {
		t.Run(tc.field+"_"+clean(tc.value), func(t *testing.T) {
			row := fixtureAttributes(t)
			row[tc.field] = tc.value
			r, ok := normalize(s, row)
			if ok != tc.keep {
				t.Fatalf("kept=%v, expected %v", ok, tc.keep)
			}
			if tc.field == "FORMAL_PARTICIPANT_NAME" && r.Identity != "" {
				t.Fatalf("published placeholder identity %q", r.Identity)
			}
			if (tc.field == "LAT" || tc.field == "LON") && (r.Lat != nil || r.Lon != nil) {
				t.Fatal("invalid point accepted")
			}
		})
	}
}
func TestNameOnlyManagerAndPropertyOnlyRecord(t *testing.T) {
	s := sourceFor(t, "FL", "assisted-multifamily")
	a := fixtureAttributes(t)
	a["PROPERTY_ID"] = "fixture-A"
	a["MGMT_AGENT_ORG_NAME"] = "Same Name"
	first, ok := normalize(s, a)
	if !ok {
		t.Fatal("first record missing")
	}
	a["PROPERTY_ID"] = "fixture-B"
	second, ok := normalize(s, a)
	if !ok || first.Identity == "" || second.Identity == first.Identity {
		t.Fatal("name-only entities must stay distinct")
	}
	s = sourceFor(t, "FL", "tax-credit")
	a["HUD_ID"] = "fixture-C"
	a["COMPANY"] = "Sponsor Only"
	prop, ok := normalize(s, a)
	if !ok || prop.Identity != "" || prop.Name != "" {
		t.Fatalf("unsubstantiated landlord from tax credit: %+v", prop)
	}
}
func TestSourceRecordHash(t *testing.T) {
	s := sourceFor(t, "FL", "public-developments")
	a := fixtureAttributes(t)
	r, _ := normalize(s, a)
	a["STD_ADDR"] = "  845  W Swoope Ave "
	identical, _ := normalize(s, a)
	if r.Hash() != identical.Hash() {
		t.Fatal("cosmetic whitespace changed hash")
	}
	a["FORMAL_PARTICIPANT_NAME"] = "Different organization"
	changed, _ := normalize(s, a)
	if r.Hash() == changed.Hash() {
		t.Fatal("changed operator must change source hash")
	}
}
func BenchmarkNormalizeAndHash(b *testing.B) {
	s := sourceFor(b, "FL", "public-developments")
	a := fixtureAttributes(b)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		r, _ := normalize(s, a)
		_ = r.Hash()
	}
}
