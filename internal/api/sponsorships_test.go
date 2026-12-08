package api

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestManualSponsorshipLifecycle(t *testing.T) {
	p := sandboxDB(t)
	h := New(p, Config{ModeratorToken: "staff-test"})
	req := func(method, path, body string, staff bool, code int) *httptest.ResponseRecorder {
		t.Helper()
		r := httptest.NewRequest(method, "/api/"+path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if staff {
			r.Header.Set("Authorization", "Bearer staff-test")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != code {
			t.Fatalf("%s %s got %d: %s", method, path, w.Code, w.Body.String())
		}
		return w
	}
	lead := `{"business_name":"Fixture Shop","email":"office@example.org","city":"Baltimore","state":"MD","note":"Private inquiry"}`
	req("POST", "sponsorship-inquiries", lead, false, 201)
	req("GET", "admin/sponsorship-inquiries", "", false, 403)
	if w := req("GET", "sponsorships?state=MD&city=Baltimore", "", false, 200); strings.Contains(w.Body.String(), "Fixture") {
		t.Fatal("unpaid listing public")
	}
	now := time.Now().UTC()
	campaign := fmt.Sprintf(`{"business_name":"Fixture Shop","inquiry_id":1,"invoice_ref":"PAID-1","paid_cents":12345,"state":"MD","city":"Baltimore","website":"https://example.org/fixture","starts_on":"%s","ends_on":"%s"}`, now.AddDate(0, 0, -1).Format(time.DateOnly), now.AddDate(0, 0, 7).Format(time.DateOnly))
	req("POST", "admin/sponsorships", campaign, false, 403)
	req("POST", "admin/sponsorships", campaign, true, 201)
	req("POST", "admin/sponsorships", campaign, true, 409)
	for _, path := range []string{"sponsorships?state=OR", "sponsorships?state=MD", "sponsorships?state=MD&city=Annapolis"} {
		if w := req("GET", path, "", false, 200); strings.Contains(w.Body.String(), "Fixture") {
			t.Fatal("wrong city received campaign")
		}
	}
	w := req("GET", "sponsorships?state=MD&city=baltimore", "", false, 200)
	if !strings.Contains(w.Body.String(), "Fixture Shop") || strings.Contains(w.Body.String(), "PAID-1") || strings.Contains(w.Body.String(), "example.org\"") {
		t.Fatal("invalid projection", w.Body.String())
	}
	if w := req("GET", "sponsorships/1/visit", "", false, 302); w.Header().Get("Location") != "https://example.org/fixture" {
		t.Fatal("unexpected referral")
	}
	if w := req("GET", "admin/sponsorships", "", true, 200); !strings.Contains(w.Body.String(), `"outbound_visits":1`) {
		t.Fatal(w.Body.String())
	}
	req("DELETE", "admin/sponsorships/1", "", true, 200)
	req("GET", "sponsorships/1/visit", "", false, 404)
	if w := req("GET", "sponsorships?state=MD&city=Baltimore", "", false, 200); strings.Contains(w.Body.String(), "Fixture") {
		t.Fatal("stopped campaign public")
	}
	for _, ref := range []string{"BALT-2", "BALT-3"} {
		req("POST", "admin/sponsorships", strings.Replace(campaign, "PAID-1", ref, 1), true, 201)
	}
	w = req("GET", "sponsorships?state=MD&city=Baltimore", "", false, 200)
	if strings.Count(w.Body.String(), `"click_url"`) != 1 {
		t.Fatal("expected one sponsored slot for overlapping paid campaigns", w.Body.String())
	}
}
