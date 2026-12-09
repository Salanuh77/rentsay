package api

import (
	"bytes"
	"io"
	"net/http"
	"strings"

	"github.com/Salanuh77/landlord-atlas/internal/readreplica"
)

// GET alone is insufficient: sponsor redirects increment counters and Google
// callbacks consume one-time state. New routes stay on the primary until classified.
var publicReadRoutes = map[string]bool{
	"GET /api/usda-projects": true,
	"GET /api/metrolist":     true,
	"GET /api/rentals":       true,
	"GET /api/stats":         true, "GET /api/coverage": true, "GET /api/coverage/{state}": true,
	"GET /api/categories": true, "GET /api/property-categories": true, "GET /api/properties": true, "GET /api/properties/{id}": true,
	"GET /api/landlords": true, "GET /api/landlords/{id}": true, "GET /api/landlords/{id}/linked": true,
	"GET /api/landlords/{id}/photos": true, "GET /api/landlords/{id}/mapped-properties": true, "POST /api/graphql": true,
}

type stagedRead struct {
	header http.Header
	code   int
	body   bytes.Buffer
}

func (r *stagedRead) Header() http.Header { return r.header }
func (r *stagedRead) WriteHeader(code int) {
	if r.code == 0 {
		r.code = code
	}
}
func (r *stagedRead) Write(b []byte) (int, error) {
	if r.code == 0 {
		r.code = 200
	}
	return r.body.Write(b)
}
func (r *stagedRead) send(w http.ResponseWriter) {
	for k, v := range r.header {
		w.Header()[k] = v
	}
	if r.code != 0 {
		w.WriteHeader(r.code)
	}
	_, _ = r.body.WriteTo(w)
}

type pinnedRead struct{ http.ResponseWriter }

func (w pinnedRead) WriteHeader(code int) {
	w.Header().Set("Cache-Control", "private, no-store")
	w.ResponseWriter.WriteHeader(code)
}
func (w pinnedRead) Write(b []byte) (int, error) {
	w.Header().Set("Cache-Control", "private, no-store")
	return w.ResponseWriter.Write(b)
}
func serveWithReaders(w http.ResponseWriter, r *http.Request, primary *http.ServeMux, readers []*http.ServeMux, set *readreplica.Set) {
	_, route := primary.Handler(r)
	if !publicReadRoutes[route] {
		primary.ServeHTTP(w, r)
		return
	}
	w.Header().Add("Vary", "Cookie, Authorization, X-Read-Consistency")
	_, sessionErr := r.Cookie(cookieName)
	if sessionErr == nil || r.Header.Get("Authorization") != "" || strings.EqualFold(strings.TrimSpace(r.Header.Get("X-Read-Consistency")), "primary") {
		primary.ServeHTTP(pinnedRead{w}, r)
		return
	}
	idx := set.Pick()
	if idx < 0 {
		primary.ServeHTTP(w, r)
		return
	}
	var replay []byte
	if r.Method == http.MethodPost {
		// GraphQL accepts only reads here. Retain the request for one safe retry.
		const maxReplay = 256 << 10
		b, e := io.ReadAll(io.LimitReader(r.Body, maxReplay+1))
		if e != nil {
			writeError(w, bad("Unreadable request body."))
			return
		}
		if len(b) > maxReplay {
			r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(b), r.Body))
			primary.ServeHTTP(w, r)
			return
		}
		replay = b
		r.Body = io.NopCloser(bytes.NewReader(b))
	}
	staged := &stagedRead{header: w.Header().Clone()}
	readers[idx].ServeHTTP(staged, r)
	if staged.code >= 500 || staged.code == 404 {
		if r.Context().Err() != nil {
			staged.send(w)
			return
		}
		if staged.code >= 500 {
			set.Reject(idx)
		}
		if r.Method == http.MethodPost {
			r.Body = io.NopCloser(bytes.NewReader(replay))
		}
		primary.ServeHTTP(w, r)
		return
	}
	if staged.code < 400 {
		set.Served(idx)
	}
	staged.send(w)
}
