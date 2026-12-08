// Package ops handles private tenancy evidence and staff-reviewed identity decisions.
package ops

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/Salanuh77/landlord-atlas/internal/api"
	"github.com/Salanuh77/landlord-atlas/internal/privateobjects"
	"github.com/jackc/pgx/v5"
	"io"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
)

type service struct {
	api    *api.Server
	bucket *privateobjects.Bucket
}
type fault struct {
	code int
	msg  string
}

func (f fault) Error() string { return f.msg }

type route func(http.ResponseWriter, *http.Request) error

func wrap(fn route) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if e := fn(w, r); e != nil {
			var f fault
			if errors.Is(e, pgx.ErrNoRows) {
				f = fault{404, "Record not found."}
			} else if !errors.As(e, &f) {
				slog.Error("operation failed", "error", e)
				f = fault{500, "Unable to complete the operation."}
			}
			reply(w, f.code, map[string]string{"error": f.msg})
		}
	}
}
func reply(w http.ResponseWriter, status int, value any) error {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	return json.NewEncoder(w).Encode(value)
}
func payload(r *http.Request, dst any) error {
	raw, e := io.ReadAll(io.LimitReader(r.Body, 16385))
	if e != nil || len(raw) > 16384 {
		return fault{400, "Invalid request size."}
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.DisallowUnknownFields()
	if d.Decode(dst) != nil || d.Decode(&struct{}{}) != io.EOF {
		return fault{400, "Invalid JSON."}
	}
	return nil
}
func id(r *http.Request) (int64, error) {
	n, e := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if e != nil || n < 1 {
		return 0, fault{400, "Invalid record identifier."}
	}
	return n, nil
}
func reason(v string) bool { return len(strings.TrimSpace(v)) >= 8 && len(v) <= 2000 }
func Register(m *http.ServeMux, a *api.Server) {
	s := service{api: a, bucket: privateobjects.Configured()}
	s.registerTenantPhotos(m)
	m.HandleFunc("GET /api/coverage/{state}", wrap(s.stateCoverage))
	m.HandleFunc("GET /api/geographies/layers", wrap(s.censusLayers))
	m.HandleFunc("GET /api/geographies/shape", wrap(s.censusShape))
	m.HandleFunc("GET /api/geographies", wrap(s.censusSearch))
	m.HandleFunc("GET /api/geographies/{dataset}/{geoid}", wrap(s.censusShape))
	m.HandleFunc("GET /api/properties/{id}/geographies", wrap(s.censusMemberships))
	m.HandleFunc("GET /api/landlords/{id}/linked", wrap(s.linked))
	m.HandleFunc("POST /api/reviews/{id}/evidence", wrap(s.upload))
	for pattern, fn := range map[string]route{"GET /api/admin/ingestion": s.monitor, "GET /api/admin/evidence/{id}": s.document, "PATCH /api/admin/evidence/{id}": s.verify, "GET /api/admin/landlords/{id}/candidates": s.candidates, "POST /api/admin/identities": s.decideIdentity, "POST /api/admin/relationships": s.relationship, "POST /api/admin/representatives": s.representative} {
		m.HandleFunc(pattern, wrap(func(w http.ResponseWriter, r *http.Request) error {
			if !a.Moderator(r) {
				return fault{403, "Staff access required."}
			}
			return fn(w, r)
		}))
	}
}
