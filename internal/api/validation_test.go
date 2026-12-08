package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestSearchValidation(t *testing.T) {
	cases := []struct {
		query string
		ok    bool
	}{
		{"", true}, {"state=md", true}, {"state=zz", false}, {"state=A", false}, {"lat=1", false}, {"lat=0&lon=0&radius_km=1", true}, {"lat=NaN&lon=0&radius_km=1", false}, {"lat=91&lon=0&radius_km=1", false}, {"lat=0&lon=181&radius_km=1", false}, {"lat=0&lon=0&radius_km=1001", false}, {"lat=0&lon=0&radius_km=0", false}, {"limit=1", true}, {"limit=101", false}, {"limit=0", false}, {"cursor=nope", false}, {"q=" + strings.Repeat("a", 181), false},
	}
	for _, tc := range cases {
		t.Run(tc.query, func(t *testing.T) {
			q, _ := url.ParseQuery(tc.query)
			_, e := parseSearch(q)
			if (e == nil) != tc.ok {
				t.Fatalf("error=%v expected valid=%v", e, tc.ok)
			}
		})
	}
}
func TestCursor(t *testing.T) {
	for rank := 0; rank <= 4; rank++ {
		v, e := decodePosition((position{Rank: rank, ID: 91003234}).encode())
		if e != nil || v.Rank != rank || v.ID != 91003234 {
			t.Fatalf("%v %v", v, e)
		}
	}
	for _, s := range []string{"", "!", (position{Rank: -1, ID: 1}).encode(), (position{Rank: 0, ID: 0}).encode(), (position{Rank: 5, ID: 1}).encode()} {
		if _, e := decodePosition(s); e == nil {
			t.Fatalf("accepted %q", s)
		}
	}
}
func TestLikeEscapesSearchLiterals(t *testing.T) {
	if want, got := `%1\%\_\\a%`, like(`1%_\A`); want != got {
		t.Fatalf("%q != %q", got, want)
	}
}
func TestJSONBody(t *testing.T) {
	for _, tc := range []struct {
		s  string
		ok bool
	}{{"null", false}, {"[]", false}, {"{}", true}, {"{} {}", false}, {`{"foo":"bar"}`, false}, {strings.Repeat(" ", 17000), false}} {
		r := httptest.NewRequest("POST", "/", strings.NewReader(tc.s))
		if e := read(r, &struct{}{}); (e == nil) != tc.ok {
			t.Fatalf("unexpected result for %d bytes: %v", len(tc.s), e)
		}
	}
}
func TestSessionTokens(t *testing.T) {
	one, d1, e := newToken()
	if e != nil {
		t.Fatal(e)
	}
	two, d2, e := newToken()
	if e != nil || one == two || bytes.Equal(d1, d2) {
		t.Fatal("session randomization failed")
	}
	s := Server{cfg: Config{CookieSecure: true}}
	cookie := s.cookie(one, 3600)
	if !cookie.HttpOnly || !cookie.Secure || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatal(cookie)
	}
	r := httptest.NewRequest("GET", "/", nil)
	r.AddCookie(cookie)
	d, e := digestFor(r)
	if e != nil || !bytes.Equal(d, d1) {
		t.Fatal("session digest mismatch")
	}
}
func TestProxyRateKeys(t *testing.T) {
	s := Server{cfg: Config{TrustedProxies: []netip.Prefix{netip.MustParsePrefix("10.1.1.0/24")}}}
	for _, tc := range []struct{ peer, chain, want string }{
		{"10.1.1.2:7000", "198.51.100.3, 10.1.1.8", "198.51.100.3"},
		{"10.1.1.2:7000", "invalid", "10.1.1.2"},
		{"10.1.1.2:7000", "192.0.2.2, 198.51.100.4", "198.51.100.4"},
		{"198.51.100.5:7000", "192.0.2.3", "198.51.100.5"},
	} {
		r := httptest.NewRequest("POST", "/", nil)
		r.RemoteAddr = tc.peer
		r.Header.Set("X-Forwarded-For", tc.chain)
		if got := s.peer(r); got != tc.want {
			t.Errorf("client %q, expected %q", got, tc.want)
		}
	}
}
func TestOrigin(t *testing.T) {
	cases := []struct {
		origin, public, fetch string
		ok                    bool
	}{{"", "", "", true}, {"https://example.com", "", "", true}, {"https://evil.com", "", "", false}, {"null", "", "", false}, {"https://example.com/path", "", "", false}, {"https://example.com", "", "cross-site", false}, {"http://tenant.local:3000", "http://tenant.local:3000", "", true}, {"https://example.com", "http://tenant.local:3000", "", false}}
	for _, tc := range cases {
		r := httptest.NewRequest("POST", "https://example.com/api/requests", nil)
		r.Header.Set("Origin", tc.origin)
		r.Header.Set("Sec-Fetch-Site", tc.fetch)
		if sameOrigin(r, tc.public) != tc.ok {
			t.Errorf("unexpected origin decision: %+v", tc)
		}
	}
}
func TestMutationMediaAndAuthentication(t *testing.T) {
	h := New(nil, Config{Extend: func(m *http.ServeMux, _ *Server) {
		m.HandleFunc("POST /api/reviews/{id}/evidence", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(201) })
	}})
	for _, tc := range []struct {
		method, path, media string
		want                int
	}{{"POST", "/api/reviews/1/evidence", "application/pdf", 201}, {"POST", "/api/reviews/1/evidence", "application/json", 415}, {"POST", "/api/requests", "application/pdf", 415}, {"POST", "/api/requests", "application/json", 401}, {"GET", "/api/admin/queue", "", 403}} {
		r := httptest.NewRequest(tc.method, tc.path, nil)
		r.Header.Set("Content-Type", tc.media)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tc.want {
			t.Errorf("%s: %d", tc.path, w.Code)
		}
	}
}
func TestCredentialValidation(t *testing.T) {
	for _, tc := range []struct {
		handle, pw string
		ok         bool
	}{{"Tenant_2", "long password", true}, {"A", "long password", false}, {"email@me.com", "long password", false}, {"tenant", "tiny", false}, {"tenant", strings.Repeat("é", 37), false}} {
		b, _ := json.Marshal(credentials{Handle: tc.handle, Password: tc.pw})
		got, e := parseCredentials(httptest.NewRequest("POST", "/", bytes.NewReader(b)))
		if (e == nil) != tc.ok || got.Handle != strings.ToLower(tc.handle) {
			t.Errorf("%q: %v", tc.handle, e)
		}
	}
}
func TestReviewValidation(t *testing.T) {
	now := time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC)
	yes := true
	valid := reviewInput{StartMonth: "2024-01", EndMonth: "2025-02", Body: strings.Repeat("界", 30), Rating: 4, Again: &yes}
	copies := []func(*reviewInput){func(v *reviewInput) { v.StartMonth = "2025-03" }, func(v *reviewInput) { v.EndMonth = "2025-03" }, func(v *reviewInput) { v.StartMonth = "2024-1" }, func(v *reviewInput) { v.Rating = 0 }, func(v *reviewInput) { v.Again = nil }, func(v *reviewInput) { v.Body = strings.Repeat("界", 29) }, func(v *reviewInput) { v.Scores = map[string]int{"maintenance": 6} }, func(v *reviewInput) { v.Body = strings.Repeat("a", 3001) }}
	if _, _, e := valid.validate(now); e != nil {
		t.Fatal(e)
	}
	for i, edit := range copies {
		v := valid
		edit(&v)
		if _, _, e := v.validate(now); e == nil {
			t.Errorf("accepted invalid case %d", i)
		}
	}
}
func BenchmarkSearchBinding(b *testing.B) {
	q, _ := url.ParseQuery("q=Main+Street&state=MD&lat=39.3&lon=-76.6&radius_km=10")
	a, _ := parseSearch(q)
	b.ReportAllocs()
	for b.Loop() {
		_, _ = searchSQL(a)
	}
}
func FuzzSearchCursor(f *testing.F) {
	f.Add((position{Rank: 2, ID: 199}).encode())
	f.Add("garbage")
	f.Fuzz(func(t *testing.T, s string) {
		p, e := decodePosition(s)
		if e == nil && p.ID <= 0 {
			t.Fatal(fmt.Sprintf("invalid id: %v", p))
		}
	})
}
