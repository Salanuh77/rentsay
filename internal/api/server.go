// Package api serves public directory records and moderated tenant contributions.
package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"github.com/Salanuh77/landlord-atlas/internal/catalog"
	"github.com/Salanuh77/landlord-atlas/internal/readreplica"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	ReadReplicas      *readreplica.Set
	AreaLookup        func(netip.Addr) (CityArea, bool)
	Google            *GoogleProvider
	EmailVerification bool
	ModeratorToken    string
	CookieSecure      bool
	PublicOrigin      string
	TrustedProxies    []netip.Prefix
	Extend            func(*http.ServeMux, *Server)
}
type Server struct {
	DB  *pgxpool.Pool
	q   *catalog.Queries
	cfg Config
}
type obj = map[string]any
type endpoint func(http.ResponseWriter, *http.Request) error
type failure struct {
	status  int
	message string
}

func (e failure) Error() string    { return e.message }
func (e failure) StatusCode() int  { return e.status }
func bad(message string) error     { return failure{400, message} }
func invalid(message string) error { return failure{422, message} }

func routeMux(pool *pgxpool.Pool, cfg Config) *http.ServeMux {
	s := &Server{DB: pool, q: catalog.New(pool), cfg: cfg}
	mux := http.NewServeMux()
	for route, fn := range map[string]endpoint{
		"GET /api/location/area":          s.locationArea,
		"POST /api/sponsorship-inquiries": s.sponsorInquiry, "GET /api/sponsorships": s.activeSponsors, "GET /api/sponsorships/{id}/visit": s.visitSponsor,
		"GET /api/admin/sponsorship-inquiries/{id}": s.admin(s.sponsorLeadDetails), "GET /api/admin/sponsorship-inquiries": s.admin(s.sponsorLeads), "GET /api/admin/sponsorships": s.admin(s.listSponsorCampaigns), "POST /api/admin/sponsorships": s.admin(s.recordSponsor), "DELETE /api/admin/sponsorships/{id}": s.admin(s.stopSponsor),
		"GET /api/health": s.health, "GET /api/stats": s.stats, "GET /api/coverage": s.coverage, "GET /api/categories": s.categories,
		"GET /api/metrolist":           s.metrolist,
		"GET /api/rentals":             s.rentals,
		"GET /api/usda-projects":       s.usdaProjects,
		"GET /api/property-categories": s.propertyCategories, "GET /api/properties/{id}": s.propertyProfile, "GET /api/properties": s.properties,
		"POST /api/submissions": s.submitDirectory, "GET /api/submissions/{id}": s.submissionProof, "GET /api/admin/submissions": s.admin(s.pendingSubmissions), "PATCH /api/admin/submissions/{id}": s.admin(s.decideSubmission),
		"GET /api/landlords": s.search, "GET /api/landlords/{id}": s.profile,
		"GET /api/landlords/{id}/photos": s.album("photos", albumPhotoQuery), "GET /api/landlords/{id}/mapped-properties": s.album("mapped-properties", albumLocationQuery),
		"POST /api/auth/register": s.register, "POST /api/auth/login": s.login, "GET /api/auth/me": s.me, "POST /api/auth/logout": s.logout,
		"GET /api/auth/options": s.authOptions, "GET /api/auth/google/start": s.googleStart, "GET /api/auth/google/callback": s.googleCallback,
		"POST /api/auth/email/request": s.requestVerification, "POST /api/auth/email/verify": s.verifyEmail,
		"POST /api/landlords/{id}/reviews": s.review, "POST /api/requests": s.request, "POST /api/reviews/{id}/response": s.response,
		"GET /api/admin/queue": s.admin(s.queue), "PATCH /api/admin/reviews/{id}": s.admin(s.decide("reviews")),
		"PATCH /api/admin/responses/{id}": s.admin(s.decide("responses")), "PATCH /api/admin/requests/{id}": s.admin(s.decide("requests")),
	} {
		mux.HandleFunc(route, handle(fn))
	}
	if cfg.Extend != nil {
		cfg.Extend(mux, s)
	}
	mux.HandleFunc("/", handle(func(http.ResponseWriter, *http.Request) error { return failure{404, "Route not found."} }))
	return mux
}
func New(pool *pgxpool.Pool, cfg Config) http.Handler {
	mux := routeMux(pool, cfg)
	var readers []*http.ServeMux
	for _, p := range cfg.ReadReplicas.Pools() {
		readers = append(readers, routeMux(p, cfg))
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "no-store")
		if r.Method != "GET" && r.Method != "HEAD" {
			if !sameOrigin(r, cfg.PublicOrigin) {
				writeError(w, badOrigin)
				return
			}
			mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
			expected := "application/json"
			_, route := mux.Handler(r)
			if route == "POST /api/reviews/{id}/evidence" {
				expected = "application/pdf"
			}
			if err != nil || mt != expected {
				writeError(w, failure{415, "Use " + expected + "."})
				return
			}
		}
		ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
		defer cancel()
		serveWithReaders(w, r.WithContext(ctx), mux, readers, cfg.ReadReplicas)
	})
}

var badOrigin = failure{403, "Cross-origin writes are disabled."}

func sameOrigin(r *http.Request, configured string) bool {
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	u, e := url.Parse(origin)
	if e != nil || u.Host == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || !(u.Scheme == "http" || u.Scheme == "https") {
		return false
	}
	if configured != "" {
		return strings.EqualFold(origin, strings.TrimSuffix(configured, "/"))
	}
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	return u.Scheme == scheme && strings.EqualFold(u.Host, r.Host)
}
func handle(fn endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := fn(w, r); err != nil {
			writeError(w, err)
		}
	}
}
func writeError(w http.ResponseWriter, err error) {
	var f failure
	var dbErr *pgconn.PgError
	switch {
	case errors.As(err, &f):
	case errors.Is(err, pgx.ErrNoRows):
		f = failure{404, "Record not found."}
	case errors.As(err, &dbErr) && dbErr.Code == "23505":
		f = failure{409, "This record already exists."}
	case errors.As(err, &dbErr) && dbErr.Code == "23503":
		f = failure{422, "Referenced record does not exist."}
	case errors.Is(err, context.DeadlineExceeded):
		f = failure{503, "Request timed out."}
	default:
		slog.Error("API request failed", "error", err)
		f = failure{500, "Unable to complete this request."}
	}
	send(w, f.status, obj{"error": f.message})
}
func send(w http.ResponseWriter, status int, value any) error {
	b, e := json.Marshal(value)
	if e != nil {
		return e
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write(append(b, '\n'))
	return nil
}
func read(r *http.Request, dst any) error {
	const size = 16 << 10
	b, e := io.ReadAll(io.LimitReader(r.Body, size+1))
	if e != nil {
		return bad("Could not read request.")
	}
	if len(b) > size {
		return failure{413, "Request too large."}
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if len(bytes.TrimSpace(b)) == 0 || bytes.TrimSpace(b)[0] != '{' || dec.Decode(dst) != nil || dec.Decode(&struct{}{}) != io.EOF {
		return bad("Invalid JSON object or unknown field.")
	}
	return nil
}
func idValue(raw string) (int64, error) {
	id, e := strconv.ParseInt(raw, 10, 64)
	if e != nil || id <= 0 {
		return 0, bad("Expected a positive integer identifier.")
	}
	return id, nil
}
func idParam(r *http.Request) (int64, error) { return idValue(r.PathValue("id")) }
func (s *Server) Moderator(r *http.Request) bool {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || s.cfg.ModeratorToken == "" {
		return false
	}
	expected := sha256.Sum256([]byte(s.cfg.ModeratorToken))
	given := sha256.Sum256([]byte(token))
	return subtle.ConstantTimeCompare(expected[:], given[:]) == 1
}
func (s *Server) admin(next endpoint) endpoint {
	return func(w http.ResponseWriter, r *http.Request) error {
		if !s.Moderator(r) {
			return failure{403, "Moderator access required."}
		}
		return next(w, r)
	}
}
func (s *Server) health(w http.ResponseWriter, r *http.Request) error {
	if e := s.DB.Ping(r.Context()); e != nil {
		return failure{503, "Database unavailable."}
	}
	return send(w, 200, obj{"status": "ok"})
}
func (s *Server) stats(w http.ResponseWriter, r *http.Request) error {
	var l, p, st, rv int64
	e := s.DB.QueryRow(r.Context(), `SELECT (SELECT count(*) FROM directory_landlords),(SELECT count(*) FROM properties),(SELECT count(DISTINCT state) FROM sources WHERE feed NOT IN ('community','reviewed')),(SELECT count(*) FROM reviews WHERE status='published')`).Scan(&l, &p, &st, &rv)
	if e != nil {
		return e
	}
	w.Header().Set("Cache-Control", "public, max-age=15, s-maxage=60")
	return send(w, 200, obj{"landlords": l, "properties": p, "states": st, "reviews": rv})
}
func (s *Server) coverage(w http.ResponseWriter, r *http.Request) error {
	items, e := s.q.ListCoverage(r.Context())
	if e != nil {
		return e
	}
	if items == nil {
		items = []catalog.ListCoverageRow{}
	}
	return send(w, 200, obj{"items": items})
}
func (s *Server) categories(w http.ResponseWriter, r *http.Request) error {
	items, e := s.q.Categories(r.Context())
	if e != nil {
		return e
	}
	return send(w, 200, obj{"items": items})
}
