package graph

import (
	"context"
	"net/http"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/extension"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"github.com/jackc/pgx/v5/pgxpool"
)

const maxComplexity = 1200

// gqlgen encodes operation errors as JSON. An unavailable database also needs
// a transport status so that the read router can retry the query on the writer.
type graphResponse struct {
	http.ResponseWriter
	loaders *loaders
	status  int
}

func (w *graphResponse) WriteHeader(code int) { w.status = code }
func (w *graphResponse) Write(body []byte) (int, error) {
	if w.status != 0 {
		if w.loaders.unavailable.Load() {
			w.status = http.StatusServiceUnavailable
		}
		w.ResponseWriter.WriteHeader(w.status)
		w.status = 0
	}
	return w.ResponseWriter.Write(body)
}

func pageCost(child int, _ *string, first int) int {
	if first < 1 || first > 50 || child > maxComplexity {
		return maxComplexity + 1
	}
	return 1 + first*(1+child)
}

// Register installs only query operations. Moderation and account mutations keep
// their existing authenticated routes on the writer.
func Register(mux *http.ServeMux, db *pgxpool.Pool) {
	cfg := Config{Resolvers: &Resolver{}}
	cfg.Complexity.Landlord.Rentals = pageCost
	cfg.Complexity.Landlord.Reviews = pageCost
	cfg.Complexity.Property.Relationships = pageCost
	cfg.Complexity.Property.Images = pageCost
	cfg.Complexity.Property.Listings = pageCost
	cfg.Complexity.Region.Properties = pageCost
	h := handler.New(NewExecutableSchema(cfg))
	h.AddTransport(transport.POST{})
	h.Use(extension.FixedComplexityLimit(maxComplexity))
	h.SetParserTokenLimit(3000)
	mux.HandleFunc("POST /api/graphql", func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		load := newLoaders(db)
		out := &graphResponse{ResponseWriter: w, loaders: load, status: http.StatusOK}
		h.ServeHTTP(out, r.WithContext(context.WithValue(r.Context(), contextKey{}, load)))
		if out.status != 0 {
			w.WriteHeader(out.status)
		}
	})
}
