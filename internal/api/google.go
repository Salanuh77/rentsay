package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/Salanuh77/landlord-atlas/internal/mailnotify"
	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/jackc/pgx/v5"
	"golang.org/x/oauth2"
)

const googleCookie = "atlas_google_browser"
const callbackPath = "/api/auth/google/callback"

type GoogleProvider struct {
	oauth    oauth2.Config
	verifier *oidc.IDTokenVerifier
	client   *http.Client
}

func ConfigureGoogle(ctx context.Context, id, secret, origin string) (*GoogleProvider, error) {
	if id == "" && secret == "" {
		return nil, nil
	}
	if id == "" || secret == "" {
		return nil, fmt.Errorf("Google sign-in requires both GOOGLE_CLIENT_ID and GOOGLE_CLIENT_SECRET")
	}
	origin, e := mailnotify.AccountOrigin(origin)
	if e != nil {
		return nil, e
	}
	client := &http.Client{Timeout: 8 * time.Second}
	keys := oidc.NewRemoteKeySet(oidc.ClientContext(ctx, client), "https://www.googleapis.com/oauth2/v3/certs")
	return &GoogleProvider{client: client, oauth: oauth2.Config{ClientID: id, ClientSecret: secret, Endpoint: oauth2.Endpoint{AuthURL: "https://accounts.google.com/o/oauth2/v2/auth", TokenURL: "https://oauth2.googleapis.com/token", AuthStyle: oauth2.AuthStyleInParams}, RedirectURL: origin + callbackPath, Scopes: []string{"openid", "email"}}, verifier: oidc.NewVerifier("https://accounts.google.com", keys, &oidc.Config{ClientID: id, SupportedSigningAlgs: []string{oidc.RS256}})}, nil
}

func (s *Server) googleBrowser(value string, age int) *http.Cookie {
	return &http.Cookie{Name: googleCookie, Value: value, Path: "/api/auth/google", MaxAge: age, HttpOnly: true, Secure: s.cfg.CookieSecure, SameSite: http.SameSiteLaxMode}
}
func tokenHash(raw string) ([]byte, bool) {
	b, e := base64.RawURLEncoding.DecodeString(raw)
	if e != nil || len(b) != 32 {
		return nil, false
	}
	sum := sha256.Sum256(b)
	return sum[:], true
}
func (s *Server) googleStart(w http.ResponseWriter, r *http.Request) error {
	g := s.cfg.Google
	if g == nil {
		return failure{503, "Google sign-in is unavailable."}
	}
	ctx := r.Context()
	if err := s.allow(ctx, "google-start", s.peer(r), 60, 15*time.Minute); err != nil {
		return err
	}
	var linkSession []byte
	if r.URL.Query().Get("link") == "1" {
		digest, e := digestFor(r)
		var recent bool
		if e == nil {
			if e = s.DB.QueryRow(ctx, "SELECT EXISTS(SELECT FROM sessions WHERE digest=$1 AND expires>now() AND authenticated_at>=now()-interval '15 minutes')", digest).Scan(&recent); e != nil {
				return e
			}
		}
		if !recent {
			http.Redirect(w, r, "/account?auth_error=reauth", http.StatusSeeOther)
			return nil
		}
		linkSession = digest
	}
	state, stateDigest, err := newToken()
	if err != nil {
		return err
	}
	browser, browserDigest, err := newToken()
	if err != nil {
		return err
	}
	nonce, _, err := newToken()
	if err != nil {
		return err
	}
	verifier := oauth2.GenerateVerifier()
	if _, err = s.DB.Exec(ctx, "DELETE FROM auth_google_attempts WHERE expires_at<=now()"); err != nil {
		return err
	}
	if _, err = s.DB.Exec(ctx, "INSERT INTO auth_google_attempts(state_digest,browser_digest,nonce,verifier,link_session)VALUES($1,$2,$3,$4,$5)", stateDigest, browserDigest, nonce, verifier, linkSession); err != nil {
		return err
	}
	http.SetCookie(w, s.googleBrowser(browser, 600))
	http.Redirect(w, r, g.oauth.AuthCodeURL(state, oidc.Nonce(nonce), oauth2.S256ChallengeOption(verifier), oauth2.SetAuthURLParam("prompt", "select_account")), http.StatusSeeOther)
	return nil
}

type googleIdentity struct {
	subject, email string
	authoritative  bool
}

func (g *GoogleProvider) identity(ctx context.Context, code, verifier, nonce string) (googleIdentity, error) {
	var result googleIdentity
	ctx = context.WithValue(ctx, oauth2.HTTPClient, g.client)
	token, err := g.oauth.Exchange(ctx, code, oauth2.VerifierOption(verifier))
	if err != nil {
		return result, errors.New("Google exchange failed")
	}
	raw, ok := token.Extra("id_token").(string)
	if !ok {
		return result, errors.New("missing identity token")
	}
	id, err := g.verifier.Verify(ctx, raw)
	if err != nil || id.Nonce != nonce || id.Subject == "" || len(id.Subject) > 255 || id.IssuedAt.After(time.Now().Add(5*time.Minute)) {
		return result, errors.New("invalid Google identity")
	}
	var claims struct {
		Email     string          `json:"email"`
		Verified  json.RawMessage `json:"email_verified"`
		Domain    string          `json:"hd"`
		Presenter string          `json:"azp"`
	}
	if err = id.Claims(&claims); err != nil {
		return result, errors.New("invalid Google claims")
	}
	email, err := privateEmail(claims.Email)
	if err != nil || (claims.Presenter != "" && claims.Presenter != g.oauth.ClientID) || (len(id.Audience) > 1 && claims.Presenter != g.oauth.ClientID) {
		return result, errors.New("invalid Google claims")
	}
	verified := string(claims.Verified) == "true" || string(claims.Verified) == `"true"`
	if !verified {
		return result, errors.New("unverified Google email")
	}
	return googleIdentity{subject: id.Subject, email: email, authoritative: strings.HasSuffix(email, "@gmail.com") || claims.Domain != ""}, nil
}

func (s *Server) googleCallback(w http.ResponseWriter, r *http.Request) error {
	w.Header().Set("Referrer-Policy", "no-referrer")
	deny := func() error { http.Redirect(w, r, "/account?auth_error=google", http.StatusSeeOther); return nil }
	g := s.cfg.Google
	if g == nil {
		return deny()
	}
	query := r.URL.Query()
	c, e := r.Cookie(googleCookie)
	if e != nil {
		return deny()
	}
	state, ok := tokenHash(query.Get("state"))
	if !ok {
		return deny()
	}
	browser, ok := tokenHash(c.Value)
	if !ok {
		return deny()
	}
	ctx := r.Context()
	var nonce, verifier string
	var linkSession []byte
	// Atomically consume once and bind to the browser that initiated the flow.
	e = s.DB.QueryRow(ctx, "DELETE FROM auth_google_attempts WHERE state_digest=$1 AND browser_digest=$2 AND expires_at>now() RETURNING nonce,verifier,link_session", state, browser).Scan(&nonce, &verifier, &linkSession)
	if e != nil {
		return deny()
	}
	http.SetCookie(w, s.googleBrowser("", -1))
	if linkSession != nil {
		current, err := digestFor(r)
		if err != nil || !bytes.Equal(linkSession, current) {
			return deny()
		}
	}
	code := query.Get("code")
	if code == "" || len(code) > 4096 || query.Get("error") != "" {
		return deny()
	}
	identity, e := g.identity(ctx, code, verifier, nonce)
	if e != nil {
		return deny()
	}
	session, e := s.googleSession(ctx, identity, linkSession)
	if e != nil {
		return deny()
	}
	http.SetCookie(w, s.cookie(session, sessionDays*86400))
	http.Redirect(w, r, "/account", http.StatusSeeOther)
	return nil
}
func (s *Server) googleSession(ctx context.Context, identity googleIdentity, linkSession []byte) (string, error) {
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return "", e
	}
	defer tx.Rollback(ctx)
	if _, e = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended($1,803))", identity.subject); e != nil {
		return "", e
	}
	var id int64
	if linkSession != nil {
		// Consume the same recently authenticated session; rollback restores it if the subject is taken.
		if e = tx.QueryRow(ctx, "DELETE FROM sessions WHERE digest=$1 AND expires>now() AND authenticated_at>=now()-interval '15 minutes' RETURNING account_id", linkSession).Scan(&id); e != nil {
			return "", e
		}
		var verified bool
		e = tx.QueryRow(ctx, `UPDATE accounts SET google_subject=$2,email=coalesce(email,$3),
 email_verified_at=CASE WHEN $4 AND (email IS NULL OR email=$3) THEN coalesce(email_verified_at,now()) ELSE email_verified_at END,
 verification_required=CASE WHEN $4 AND (email IS NULL OR email=$3) THEN false ELSE verification_required END
 WHERE id=$1 AND (google_subject IS NULL OR google_subject=$2) RETURNING email_verified_at IS NOT NULL`, id, identity.subject, identity.email, identity.authoritative).Scan(&verified)
		if e != nil {
			return "", e
		}
		if verified {
			if _, e = tx.Exec(ctx, "DELETE FROM auth_email_challenges WHERE account_id=$1", id); e != nil {
				return "", e
			}
		}
	} else {
		e = tx.QueryRow(ctx, "SELECT id FROM accounts WHERE google_subject=$1", identity.subject).Scan(&id)
	}
	if errors.Is(e, pgx.ErrNoRows) {
		_, random, e := newToken()
		if e != nil {
			return "", e
		}
		handle := "tenant_" + hex.EncodeToString(random[:9])
		required := !identity.authoritative && s.cfg.EmailVerification
		e = tx.QueryRow(ctx, `INSERT INTO accounts(handle,google_subject,email,email_verified_at,verification_required)
 VALUES($1,$2,$3,CASE WHEN $4 THEN now() END,$5) RETURNING id`, handle, identity.subject, identity.email, identity.authoritative, required).Scan(&id)
		if e != nil {
			return "", e
		}
		if required {
			if e = queueEmail(ctx, tx, id, identity.email); e != nil {
				return "", e
			}
		}
	} else if e != nil {
		return "", e
	}
	session, e := issueSession(ctx, tx, id)
	if e != nil {
		return "", e
	}
	return session, tx.Commit(ctx)
}
