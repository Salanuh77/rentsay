package api

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Salanuh77/landlord-atlas/internal/mailnotify"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"golang.org/x/oauth2"
)

func accountRequest(h http.Handler, method, path, body string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Header.Set("Content-Type", "application/json")
	for _, cookie := range cookies {
		if cookie != nil {
			r.AddCookie(cookie)
		}
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func requireStatus(t *testing.T, w *httptest.ResponseRecorder, expect int) {
	t.Helper()
	if w.Code != expect {
		t.Fatalf("HTTP %d, expected %d (%s)", w.Code, expect, w.Body.String())
	}
}

type testMail struct {
	recipient, link string
	fail            bool
}

func (m *testMail) SendVerification(_ context.Context, _, recipient, link string) error {
	if m.fail {
		return errors.New("test delivery unavailable")
	}
	m.recipient, m.link = recipient, link
	return nil
}
func TestAccountEmailLifecycle(t *testing.T) {
	db := sandboxDB(t)
	ctx := context.Background()
	h := New(db, Config{EmailVerification: true})
	basic := New(db, Config{})
	old := accountRequest(basic, "POST", "/api/auth/register", `{"handle":"old_user","password":"a long fixture pass"}`, nil)
	requireStatus(t, old, 201)
	oldCookie := old.Result().Cookies()[0]
	requireStatus(t, accountRequest(h, "GET", "/api/auth/me", "", oldCookie), 200)
	requireStatus(t, accountRequest(h, "POST", "/api/auth/register", `{"handle":"new_user","password":"a long fixture pass"}`, nil), 400)
	newUser := accountRequest(h, "POST", "/api/auth/register", `{"handle":"new_user","password":"a long fixture pass","email":"Tenant@Example.invalid"}`, nil)
	requireStatus(t, newUser, 201)
	newCookie := newUser.Result().Cookies()[0]
	requireStatus(t, accountRequest(h, "POST", "/api/submissions", `{"name":"Example Properties","kind":"LLC"}`, newCookie), 403)
	requireStatus(t, accountRequest(h, "POST", "/api/submissions", `{"name":"Legacy Properties","kind":"LLC"}`, oldCookie), 201)
	receiver := &testMail{fail: true}
	worker := mailnotify.VerificationWorker{DB: db, Origin: "https://test.invalid", Sender: receiver}
	if sent, err := worker.DeliverOne(ctx); !sent || err == nil {
		t.Fatal("delivery failure not recorded")
	}
	var blocked bool
	if err := db.QueryRow(ctx, "SELECT digest IS NULL AND sent_at IS NULL AND due>now() AND attempts=1 FROM auth_email_challenges").Scan(&blocked); err != nil || !blocked {
		t.Fatal("failed attempt was recorded as sent", err)
	}
	sqlFixture(t, db, "UPDATE auth_email_challenges SET due=now()")
	receiver.fail = false
	deliver := func() string {
		t.Helper()
		if sent, err := worker.DeliverOne(ctx); err != nil || !sent {
			t.Fatalf("test delivery: %t %v", sent, err)
		}
		if receiver.recipient != "tenant@example.invalid" || !strings.HasPrefix(receiver.link, "https://test.invalid/account/verify#token=") {
			t.Fatal("incorrect recipient or confirmation URL")
		}
		return strings.TrimPrefix(receiver.link, "https://test.invalid/account/verify#token=")
	}
	verify := func(token string, c *http.Cookie) *httptest.ResponseRecorder {
		return accountRequest(h, "POST", "/api/auth/email/verify", fmt.Sprintf(`{"token":%q}`, token), c)
	}
	stale := deliver()
	requireStatus(t, verify(stale, nil), 401)
	requireStatus(t, verify(stale, oldCookie), 400)
	requireStatus(t, accountRequest(h, "POST", "/api/auth/email/request", `{"email":"tenant@example.invalid"}`, newCookie), 202)
	requireStatus(t, verify(stale, newCookie), 400)
	token := deliver()
	sqlFixture(t, db, "UPDATE auth_email_challenges SET expires_at=now()-interval '1 second'")
	requireStatus(t, verify(token, newCookie), 400)
	requireStatus(t, accountRequest(h, "POST", "/api/auth/email/request", `{"email":"tenant@example.invalid"}`, newCookie), 202)
	token = deliver()
	confirmation := verify(token, newCookie)
	requireStatus(t, confirmation, 200)
	requireStatus(t, accountRequest(h, "GET", "/api/auth/me", "", newCookie), 401)
	newCookie = confirmation.Result().Cookies()[0]
	requireStatus(t, verify(token, newCookie), 400)
	me := accountRequest(h, "GET", "/api/auth/me", "", newCookie)
	var info accountInfo
	if err := json.Unmarshal(me.Body.Bytes(), &info); err != nil || !info.EmailVerified || info.VerificationRequired || info.Email == nil || *info.Email != "tenant@example.invalid" {
		t.Fatal("incorrect verified account", err)
	}
	requireStatus(t, accountRequest(h, "POST", "/api/submissions", `{"name":"Example Properties","kind":"LLC"}`, newCookie), 201)
	requireStatus(t, accountRequest(h, "POST", "/api/auth/email/request", `{"email":"other@example.invalid"}`, newCookie), 409)
	login := accountRequest(h, "POST", "/api/auth/login", `{"handle":"new_user","password":"a long fixture pass"}`, nil)
	requireStatus(t, login, 200)
	if login.Body.String() != me.Body.String() {
		t.Fatal("password login omitted verification state")
	}
}

func TestGoogleProviderSession(t *testing.T) {
	db := sandboxDB(t)
	ctx := context.Background()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var nonce, challenge string
	claims := map[string]any{"iss": "https://accounts.google.com", "sub": "official-stable-id", "email": "sample@gmail.com", "email_verified": true, "aud": "test-client", "iat": time.Now().Unix(), "exp": time.Now().Add(time.Hour).Unix()}
	exchanges := 0
	var fixture sync.Mutex
	mock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fixture.Lock()
		defer fixture.Unlock()
		exchanges++
		if err := r.ParseForm(); err != nil || r.PostForm.Get("code") != "fixture-code" || oauth2.S256ChallengeFromVerifier(r.PostForm.Get("code_verifier")) != challenge {
			t.Error("invalid PKCE exchange")
		}
		claims["nonce"] = nonce
		id, err := jwt.Signed(signer).Claims(claims).Serialize()
		if err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(obj{"access_token": "fixture", "token_type": "Bearer", "id_token": id})
	}))
	defer mock.Close()
	g, err := ConfigureGoogle(ctx, "test-client", "fixture-secret", "https://rentsay.example")
	if err != nil {
		t.Fatal(err)
	}
	g.client = mock.Client()
	g.oauth.Endpoint.TokenURL = mock.URL
	g.verifier = oidc.NewVerifier("https://accounts.google.com", &oidc.StaticKeySet{PublicKeys: []crypto.PublicKey{&key.PublicKey}}, &oidc.Config{ClientID: "test-client", SupportedSigningAlgs: []string{oidc.RS256}})
	h := New(db, Config{Google: g, CookieSecure: true, EmailVerification: true})
	beginMode := func(path string, cookie *http.Cookie) (string, *http.Cookie) {
		t.Helper()
		w := accountRequest(h, "GET", path, "", cookie)
		requireStatus(t, w, 303)
		location, err := url.Parse(w.Header().Get("Location"))
		if err != nil || location.Host != "accounts.google.com" {
			t.Fatal("unexpected Google location")
		}
		q := location.Query()
		fixture.Lock()
		defer fixture.Unlock()
		nonce = q.Get("nonce")
		challenge = q.Get("code_challenge")
		if q.Get("redirect_uri") != "https://rentsay.example/api/auth/google/callback" || q.Get("code_challenge_method") != "S256" || nonce == "" || q.Get("state") == "" {
			t.Fatal("incomplete authorization request")
		}
		c := w.Result().Cookies()[0]
		if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode {
			t.Fatal("insecure browser binding")
		}
		return "/api/auth/google/callback?code=fixture-code&state=" + url.QueryEscape(q.Get("state")), c
	}
	begin := func() (string, *http.Cookie) { return beginMode("/api/auth/google/start", nil) }
	process := func(path string, c *http.Cookie, success bool, session ...*http.Cookie) *http.Cookie {
		t.Helper()
		w := accountRequest(h, "GET", path, "", append(session, c)...)
		requireStatus(t, w, 303)
		want := "/account?auth_error=google"
		if success {
			want = "/account"
		}
		if w.Header().Get("Location") != want {
			t.Fatalf("Google redirect %s, expected %s", w.Header().Get("Location"), want)
		}
		for _, issued := range w.Result().Cookies() {
			if issued.Name == cookieName {
				return issued
			}
		}
		return nil
	}
	path, c := begin()
	process(path, nil, false)
	session := process(path, c, true)
	if session == nil {
		t.Fatal("no application session")
	}
	process(path, c, false)
	fixture.Lock()
	calls := exchanges
	fixture.Unlock()
	if calls != 1 {
		t.Fatal("replayed or unbound callback reached provider")
	}
	me := accountRequest(h, "GET", "/api/auth/me", "", session)
	requireStatus(t, me, 200)
	if !strings.Contains(me.Body.String(), `"email_verified":true`) || strings.Contains(me.Body.String(), "official-stable-id") {
		t.Fatal("wrong public account state")
	}
	path, c = begin()
	process(path, c, true)
	var accounts int
	if err := db.QueryRow(ctx, "SELECT count(*) FROM accounts WHERE google_subject IS NOT NULL").Scan(&accounts); err != nil || accounts != 1 {
		t.Fatal("duplicate Google account", err)
	}
	for _, mutate := range []func(){func() { claims["aud"] = "another-client" }, func() { claims["aud"] = "test-client"; claims["email_verified"] = false }, func() { claims["email_verified"] = true; claims["exp"] = time.Now().Add(-time.Hour).Unix() }} {
		fixture.Lock()
		mutate()
		fixture.Unlock()
		path, c = begin()
		process(path, c, false)
	}
	fixture.Lock()
	claims["exp"] = time.Now().Add(time.Hour).Unix()
	fixture.Unlock()
	path, c = begin()
	fixture.Lock()
	nonce = "mismatched"
	fixture.Unlock()
	process(path, c, false)
	// An unrelated subject presenting the same verified email cannot take over the account.
	fixture.Lock()
	claims["sub"] = "unrelated-stable-id"
	fixture.Unlock()
	path, c = begin()
	process(path, c, false)
	requireStatus(t, accountRequest(New(db, Config{}), "GET", "/api/auth/google/start", "", nil), 503)
	legacy := accountRequest(New(db, Config{}), "POST", "/api/auth/register", `{"handle":"returning_tenant","password":"long fixture password"}`, nil)
	requireStatus(t, legacy, 201)
	legacyCookie := legacy.Result().Cookies()[0]
	linkPath := "/api/auth/google/start?link=1"
	path, c = beginMode(linkPath, legacyCookie)
	process(path, c, false, session)
	fixture.Lock()
	claims["email"] = "another@gmail.com"
	fixture.Unlock()
	path, c = beginMode(linkPath, legacyCookie)
	replacement := process(path, c, true, legacyCookie)
	requireStatus(t, accountRequest(h, "GET", "/api/auth/me", "", legacyCookie), 401)
	linked := accountRequest(h, "GET", "/api/auth/me", "", replacement)
	if !strings.Contains(linked.Body.String(), `"handle":"returning_tenant"`) || !strings.Contains(linked.Body.String(), `"google_linked":true`) {
		t.Fatal("link did not preserve existing identity")
	}
	path, c = begin()
	again := process(path, c, true)
	if got := accountRequest(h, "GET", "/api/auth/me", "", again); got.Body.String() != linked.Body.String() {
		t.Fatal("linked login changed the account")
	}
	sqlFixture(t, db, "UPDATE sessions SET authenticated_at=now()-interval '30 minutes'")
	stale := accountRequest(h, "GET", linkPath, "", again)
	if stale.Header().Get("Location") != "/account?auth_error=reauth" {
		t.Fatal("stale session can initiate provider linking")
	}
}
