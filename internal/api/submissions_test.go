package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

func TestProposalShapes(t *testing.T) {
	id := int64(7)
	for _, tc := range []struct {
		name string
		v    proposal
		ok   bool
	}{
		{"new landlord", proposal{Name: "  Bay  Rental LLC ", Kind: "LLC"}, true},
		{"new rental", proposal{Address: "12 Grove Rd", City: "Portland", State: "or", ZIP: "97201-0001"}, true},
		{"existing pair", proposal{LandlordID: &id, PropertyID: &id, Role: "manager"}, true},
		{"empty", proposal{}, false}, {"new landlord without kind", proposal{Name: "A Name"}, false},
		{"new and existing landlord", proposal{LandlordID: &id, Name: "A", Kind: "individual"}, false},
		{"missing role", proposal{LandlordID: &id, PropertyID: &id}, false},
		{"unidentified landlord role", proposal{PropertyID: &id, Role: "owner"}, false},
		{"invalid zip", proposal{Address: "A street", City: "Baltimore", State: "MD", ZIP: "XX"}, false},
		{"contextual addition", proposal{LandlordID: &id, Address: "15 Main St", City: "Baltimore", State: "MD", ZIP: "21201", Role: "landlord"}, true},
		{"invalid URL", proposal{PropertyID: &id, SourceURL: "ftp://example.org/proof"}, false},
		{"overlong detail", proposal{PropertyID: &id, Details: strings.Repeat("x", 2001)}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if e := tc.v.normalize(); (e == nil) != tc.ok {
				t.Errorf("valid=%t err=%v", tc.ok, e)
			}
		})
	}
}

func TestModeratedDirectoryAndPropertyRatings(t *testing.T) {
	pool := sandboxDB(t)
	ctx := context.Background()
	h := New(pool, Config{ModeratorToken: "test-token"})
	request := func(method, path, body, session string, admin bool) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if session != "" {
			r.AddCookie(&http.Cookie{Name: cookieName, Value: session})
		}
		if admin {
			r.Header.Set("Authorization", "Bearer test-token")
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	decoded := func(w *httptest.ResponseRecorder, want int) map[string]any {
		t.Helper()
		if w.Code != want {
			t.Fatalf("HTTP %d, expected %d: %s", w.Code, want, w.Body.String())
		}
		var v map[string]any
		if e := json.Unmarshal(w.Body.Bytes(), &v); e != nil {
			t.Fatal(e)
		}
		return v
	}
	session := func(handle string) string {
		t.Helper()
		token, digest, e := newToken()
		if e != nil {
			t.Fatal(e)
		}
		_, e = pool.Exec(ctx, "WITH a AS(INSERT INTO accounts(handle,password_hash) VALUES($1,'fixture') RETURNING id) INSERT INTO sessions(digest,account_id,expires)SELECT $2,id,now()+interval '1 day' FROM a", handle, digest)
		if e != nil {
			t.Fatal(e)
		}
		return token
	}
	first := session("contributor_a")
	second := session("contributor_b")
	post := func(body, token string) *httptest.ResponseRecorder {
		return request("POST", "/api/submissions", body, token, false)
	}
	moderate := func(id float64, body string) *httptest.ResponseRecorder {
		return request("PATCH", fmt.Sprintf("/api/admin/submissions/%.0f", id), body, "", true)
	}
	raw := `{"name":"Case Homes LLC","kind":"LLC","address":"31 Test Grove","city":"Annapolis","state":"MD","zip":"21401","role":"landlord","details":"Internal moderation notes","source_url":"https://example.org/public-register"}`
	decoded(post(raw, ""), 401)
	var wg sync.WaitGroup
	responses := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); responses <- post(raw, first) }()
	}
	wg.Wait()
	close(responses)
	var proposalID float64
	statuses := map[int]int{}
	for w := range responses {
		statuses[w.Code]++
		v := decoded(w, w.Code)
		if v["status"] != "pending" {
			t.Fatal(v)
		}
		proposalID = v["id"].(float64)
	}
	if statuses[201] != 1 || statuses[200] != 1 {
		t.Fatalf("concurrent replay: %v", statuses)
	}
	path := fmt.Sprintf("/api/submissions/%.0f", proposalID)
	decoded(request("GET", path, "", "", false), 404)
	decoded(request("GET", "/api/admin/submissions", "", "", false), 403)
	if got := len(decoded(request("GET", "/api/admin/submissions", "", "", true), 200)["items"].([]any)); got != 1 {
		t.Fatalf("queued items: %d", got)
	}
	approval := `{"status":"approved","reason":"Checked public rental claim."}`
	result := decoded(moderate(proposalID, approval), 200)
	land := result["landlord_id"].(float64)
	property := result["property_id"].(float64)
	decoded(moderate(proposalID, approval), 200)
	decoded(moderate(proposalID, fmt.Sprintf(`{"status":"approved","reason":"Point at another record.","landlord_id":%.0f}`, land+100)), 409)
	decoded(moderate(proposalID, `{"status":"rejected","reason":"Changed my mind"}`), 409)
	proof := decoded(request("GET", path, "", "", false), 200)
	if _, has := proof["details"]; has || proof["provenance"] != "Community submission" {
		t.Fatalf("public proof: %v", proof)
	}
	secondProposal := decoded(post(raw, second), 201)["id"].(float64)
	decoded(moderate(secondProposal, approval), 409)
	decoded(moderate(secondProposal, fmt.Sprintf(`{"status":"approved","reason":"Matched existing public entity.","landlord_id":%.0f}`, land)), 200)
	var n int
	if e := pool.QueryRow(ctx, "SELECT count(*) FROM relationships").Scan(&n); e != nil || n != 1 {
		t.Fatalf("duplicate edges: %d %v", n, e)
	}
	if got := len(decoded(request("GET", "/api/properties?q=Test+Grove&state=MD", "", "", false), 200)["items"].([]any)); got != 1 {
		t.Fatalf("property lookup returned %d", got)
	}
	propertyPath := fmt.Sprintf("/api/properties/%.0f", property)
	profilePath := fmt.Sprintf("/api/landlords/%.0f", land)
	prop := decoded(request("GET", propertyPath, "", "", false), 200)
	rels := prop["relationships"].([]any)
	if len(rels) != 1 || rels[0].(map[string]any)["verification"] != "submitted" || rels[0].(map[string]any)["reviewable"] != true || prop["community_submitted"] != true {
		t.Fatalf("property evidence: %v", prop)
	}
	review := fmt.Sprintf(`{"rating":5,"body":"The shared corridors were cleaned every week.","would_rent_again":true,"start_month":"2021-03","end_month":"2021-05","property_id":%.0f,"scores":{"condition":5},"property_scores":{"noise":2,"condition":3}}`, property)
	badCategory := strings.Replace(review, "\"noise\"", "\"unknown\"", 1)
	decoded(request("POST", profilePath+"/reviews", badCategory, first, false), 400)
	record := decoded(request("POST", profilePath+"/reviews", review, first, false), 201)
	before := decoded(request("GET", propertyPath, "", "", false), 200)
	if len(before["scores"].([]any)) != 0 {
		t.Fatal("pending scores published")
	}
	mod := fmt.Sprintf("/api/admin/reviews/%.0f", record["id"].(float64))
	decoded(request("PATCH", mod, `{"status":"published","reason":"Moderated for release"}`, "", true), 200)
	after := decoded(request("GET", propertyPath, "", "", false), 200)
	scores := after["scores"].([]any)
	if len(scores) != 2 || scores[0].(map[string]any)["average"] != float64(3) || scores[1].(map[string]any)["count"] != float64(1) {
		t.Fatalf("property category scores %v", scores)
	}
	filtered := decoded(request("GET", fmt.Sprintf("%s?landlord_id=%.0f", propertyPath, land+100), "", "", false), 200)
	if len(filtered["relationships"].([]any)) != 0 || len(filtered["scores"].([]any)) != 2 {
		t.Fatalf("relationship filtering changed public property ratings: %v", filtered)
	}
	landlord := decoded(request("GET", profilePath, "", "", false), 200)
	r := landlord["reviews"].([]any)[0].(map[string]any)
	if r["scores"].(map[string]any)["condition"] != float64(5) || r["property_scores"].(map[string]any)["condition"] != float64(3) {
		t.Fatal("dimensions mixed")
	}
	decoded(request("PATCH", mod, `{"status":"rejected","reason":"Moderation reversal"}`, "", true), 200)
	if got := len(decoded(request("GET", propertyPath, "", "", false), 200)["scores"].([]any)); got != 0 {
		t.Fatal("retracted property scores remained visible")
	}
	standalone := decoded(post(`{"name":"Case Homes LLC","kind":"LLC"}`, first), 201)["id"].(float64)
	distinct := decoded(moderate(standalone, `{"status":"approved","reason":"Verified separate legal identity.","confirm_distinct":true}`), 200)
	if distinct["landlord_id"] == land || distinct["property_id"] != nil {
		t.Fatalf("same-name standalone landlord: %v", distinct)
	}
	propertyOnly := decoded(post(`{"address":"36 Test Grove","city":"Annapolis","state":"MD","zip":"21401"}`, first), 201)["id"].(float64)
	propertyResult := decoded(moderate(propertyOnly, approval), 200)
	newProperty := decoded(request("GET", fmt.Sprintf("/api/properties/%.0f", propertyResult["property_id"]), "", "", false), 200)
	if len(newProperty["relationships"].([]any)) != 0 || newProperty["community_submitted"] != true {
		t.Fatalf("standalone property: %v", newProperty)
	}
	rejected := decoded(post(`{"name":"Unpublished draft","kind":"individual"}`, first), 201)["id"].(float64)
	rejection := `{"status":"rejected","reason":"Insufficient information"}`
	decoded(moderate(rejected, rejection), 200)
	decoded(moderate(rejected, rejection), 200)
	decoded(request("GET", fmt.Sprintf("/api/submissions/%.0f", rejected), "", "", false), 404)
	stats := decoded(request("GET", "/api/stats", "", "", false), 200)
	if stats["states"] != float64(0) {
		t.Fatal("community contribution counted as coverage by a registered data source")
	}
}
