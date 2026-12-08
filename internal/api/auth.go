package api

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

const cookieName = "atlas_session"
const sessionDays = 30

var handlePattern = regexp.MustCompile("^[a-z0-9_]{3,30}$")
var dummyHash = []byte("$2a$10$7EqJtq98hPqEX7fNZaFWoO5hHI9XZi6bTjQuP4iVn7W4o3nF.EVzG")

type credentials struct {
	Handle   string
	Password string
	Email    string
}

func parseCredentials(r *http.Request) (credentials, error) {
	var c credentials
	if e := read(r, &c); e != nil {
		return c, e
	}
	c.Handle = strings.ToLower(strings.TrimSpace(c.Handle))
	if !handlePattern.MatchString(c.Handle) || len(c.Password) < 12 || len(c.Password) > 72 || !utf8.ValidString(c.Password) {
		return c, bad("Use a 3–30 character handle (letters, digits or underscores) and a 12–72 byte password.")
	}
	return c, nil
}
func (s *Server) allow(ctx context.Context, bucket, subject string, max int, window time.Duration) error {
	// Store only opaque rate keys. A trusted edge can apply finer client-IP controls.
	digest := sha256.Sum256([]byte(bucket + "\x00" + subject))
	key := hex.EncodeToString(digest[:])
	var hits int
	e := s.DB.QueryRow(ctx, `INSERT INTO rate_buckets(key,started,hits) VALUES($1,now(),1) ON CONFLICT(key) DO UPDATE SET
 hits=CASE WHEN rate_buckets.started<=now()-make_interval(secs=>$2) THEN 1 ELSE LEAST(rate_buckets.hits+1,$3+1) END,
 started=CASE WHEN rate_buckets.started<=now()-make_interval(secs=>$2) THEN now() ELSE rate_buckets.started END RETURNING hits`, key, window.Seconds(), max).Scan(&hits)
	if e != nil {
		return e
	}
	if hits > max {
		return failure{429, "Too many requests. Try again later."}
	}
	return nil
}
func (s *Server) peer(r *http.Request) string {
	host, _, e := net.SplitHostPort(r.RemoteAddr)
	if e != nil {
		host = r.RemoteAddr
	}
	ip, e := netip.ParseAddr(host)
	if e != nil {
		return host
	}
	chain := strings.Join(r.Header.Values("X-Forwarded-For"), ",")
	if chain == "" || len(chain) > 1024 {
		return ip.String()
	}
	entries := strings.Split(chain, ",")
	for i := len(entries) - 1; i >= 0; i-- {
		if !s.trusts(ip) {
			break
		}
		forwarded, e := netip.ParseAddr(strings.TrimSpace(entries[i]))
		if e != nil {
			return host
		}
		ip = forwarded.Unmap()
	}
	return ip.String()
}
func (s *Server) trusts(ip netip.Addr) bool {
	for _, prefix := range s.cfg.TrustedProxies {
		if prefix.Contains(ip.Unmap()) {
			return true
		}
	}
	return false
}
func (s *Server) cookie(token string, age int) *http.Cookie {
	return &http.Cookie{Name: cookieName, Value: token, Path: "/", MaxAge: age, HttpOnly: true, Secure: s.cfg.CookieSecure, SameSite: http.SameSiteLaxMode}
}
func newToken() (string, []byte, error) {
	var b [32]byte
	if _, e := rand.Read(b[:]); e != nil {
		return "", nil, e
	}
	digest := sha256.Sum256(b[:])
	return base64.RawURLEncoding.EncodeToString(b[:]), digest[:], nil
}
func digestFor(r *http.Request) ([]byte, error) {
	cookie, e := r.Cookie(cookieName)
	if e != nil {
		return nil, failure{401, "Sign in to continue."}
	}
	raw, e := base64.RawURLEncoding.DecodeString(cookie.Value)
	if e != nil || len(raw) != 32 {
		return nil, failure{401, "Invalid session."}
	}
	digest := sha256.Sum256(raw)
	return digest[:], nil
}
func (s *Server) sessionID(r *http.Request) (int64, error) {
	digest, e := digestFor(r)
	if e != nil {
		return 0, e
	}
	id, e := s.q.AccountForSession(r.Context(), digest)
	if errors.Is(e, pgx.ErrNoRows) {
		return 0, failure{401, "Session expired. Sign in again."}
	}
	return id, e
}

// AccountID authorizes tenant contributions, including private evidence uploads.
func (s *Server) AccountID(r *http.Request) (int64, error) {
	id, e := s.sessionID(r)
	if e != nil {
		return 0, e
	}
	var restricted bool
	if e = s.DB.QueryRow(r.Context(), "SELECT verification_required FROM accounts WHERE id=$1", id).Scan(&restricted); e != nil {
		return 0, e
	}
	if restricted {
		return 0, failure{403, "Verify your email before contributing."}
	}
	return id, nil
}
func issueSession(ctx context.Context, tx pgx.Tx, id int64) (string, error) {
	token, digest, e := newToken()
	if e != nil {
		return "", e
	}
	_, e = tx.Exec(ctx, "INSERT INTO sessions(digest,account_id,expires) VALUES($1,$2,now()+interval '30 days')", digest, id)
	return token, e
}
func (s *Server) register(w http.ResponseWriter, r *http.Request) error {
	c, e := parseCredentials(r)
	if e != nil {
		return e
	}
	ctx := r.Context()
	var email *string
	if s.cfg.EmailVerification {
		value, err := privateEmail(c.Email)
		if err != nil {
			return err
		}
		email = &value
	} else if c.Email != "" {
		return bad("Email verification is unavailable. Register with your handle and password.")
	}
	if e = s.allow(ctx, "register", s.peer(r), 12, time.Hour); e != nil {
		return e
	}
	if email != nil {
		if e = s.limitMail(ctx, *email); e != nil {
			return e
		}
	}
	hash, e := bcrypt.GenerateFromPassword([]byte(c.Password), bcrypt.DefaultCost)
	if e != nil {
		return e
	}
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	var id int64
	if e = tx.QueryRow(ctx, "INSERT INTO accounts(handle,password_hash,email,verification_required) VALUES($1,$2,$3,$4) RETURNING id", c.Handle, string(hash), email, s.cfg.EmailVerification).Scan(&id); e != nil {
		return e
	}
	if email != nil {
		if e = queueEmail(ctx, tx, id, *email); e != nil {
			return e
		}
	}
	token, e := issueSession(ctx, tx, id)
	if e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	http.SetCookie(w, s.cookie(token, sessionDays*86400))
	return send(w, 201, accountInfo{Handle: c.Handle, Email: email, VerificationRequired: s.cfg.EmailVerification})
}
func (s *Server) login(w http.ResponseWriter, r *http.Request) error {
	c, e := parseCredentials(r)
	if e != nil {
		return e
	}
	ctx := r.Context()
	if e = s.allow(ctx, "login-ip", s.peer(r), 120, 15*time.Minute); e != nil {
		return e
	}
	if e = s.allow(ctx, "login-handle", c.Handle, 15, 15*time.Minute); e != nil {
		return e
	}
	var id int64
	var hash []byte
	e = s.DB.QueryRow(ctx, "SELECT id,password_hash FROM accounts WHERE handle=$1 AND password_hash IS NOT NULL", c.Handle).Scan(&id, &hash)
	if errors.Is(e, pgx.ErrNoRows) {
		hash = dummyHash
	} else if e != nil {
		return e
	}
	if bcrypt.CompareHashAndPassword(hash, []byte(c.Password)) != nil || id == 0 {
		return failure{401, "Incorrect handle or password."}
	}
	tx, e := s.DB.Begin(ctx)
	if e != nil {
		return e
	}
	defer tx.Rollback(ctx)
	token, e := issueSession(ctx, tx, id)
	if e != nil {
		return e
	}
	if e = tx.Commit(ctx); e != nil {
		return e
	}
	http.SetCookie(w, s.cookie(token, sessionDays*86400))
	return s.sendAccount(w, r, id)
}
func (s *Server) me(w http.ResponseWriter, r *http.Request) error {
	id, e := s.sessionID(r)
	if e != nil {
		return e
	}
	return s.sendAccount(w, r, id)
}
func (s *Server) logout(w http.ResponseWriter, r *http.Request) error {
	if digest, e := digestFor(r); e == nil {
		if _, e = s.DB.Exec(r.Context(), "DELETE FROM sessions WHERE digest=$1", digest); e != nil {
			return e
		}
	}
	http.SetCookie(w, s.cookie("", -1))
	return send(w, 200, obj{"status": "signed_out"})
}
