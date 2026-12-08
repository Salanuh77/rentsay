package ops

import (
	"encoding/json"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

const censusSummary = `jsonb_build_object('dataset',g.dataset,'geoid',g.geoid,'geoidfq',g.geoidfq,
 'name',g.name,'state_fips',g.state_fips,'state_code',g.state_code,'layer',s.layer,'vintage',s.vintage,
 'product',s.product,'source_url',s.source_url)`

func (s service) censusRows(r *http.Request, sql string, args ...any) ([]json.RawMessage, error) {
	rows, err := s.api.DB.Query(r.Context(), sql, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[json.RawMessage])
}

func (s service) censusLayers(w http.ResponseWriter, r *http.Request) error {
	items, err := s.censusRows(r, `SELECT to_jsonb(s) FROM census_boundary_sources s ORDER BY vintage DESC,layer,scope,product`)
	if err != nil {
		return err
	}
	return reply(w, 200, map[string]any{"items": items})
}

var censusToken = regexp.MustCompile(`^[A-Za-z0-9-]+$`)
var censusID = regexp.MustCompile(`^[A-Za-z0-9./-]{1,50}$`)
var censusFIPS = regexp.MustCompile(`^[0-9]{2}$`)

func (s service) censusSearch(w http.ResponseWriter, r *http.Request) error {
	p := r.URL.Query()
	q, layer, state := strings.TrimSpace(p.Get("q")), p.Get("layer"), p.Get("state_fips")
	if len(q) > 100 || len(layer) > 30 || layer != "" && !censusToken.MatchString(layer) || state != "" && !censusFIPS.MatchString(state) {
		return fault{400, "Invalid geography filter."}
	}
	limit := 40
	if p.Has("limit") {
		n, err := strconv.Atoi(p.Get("limit"))
		if err != nil || n < 1 || n > 100 {
			return fault{400, "Choose a limit from 1 to 100."}
		}
		limit = n
	}
	a, b, ok := strings.Cut(p.Get("after"), ":")
	if p.Has("after") && (!ok || len(a) > 80 || !censusToken.MatchString(a) || !censusID.MatchString(b)) {
		return fault{400, "Invalid geography cursor."}
	}
	// Escape LIKE metacharacters so a user can search for a literal name.
	pattern := "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(strings.ToLower(q)) + "%"
	items, err := s.censusRows(r, "SELECT "+censusSummary+` FROM census_geographies g JOIN census_boundary_sources s USING(dataset)
	 WHERE ($1='' OR g.geoid=$1 OR g.geoidfq=$1 OR lower(g.name) LIKE $2)
	 AND ($3='' OR s.layer=$3) AND ($4='' OR g.state_fips=$4)
	 AND (g.dataset,g.geoid)>($5,$6) ORDER BY g.dataset,g.geoid LIMIT $7`,
		q, pattern, layer, state, a, b, limit+1)
	if err != nil {
		return err
	}
	var after *string
	if len(items) > limit {
		items = items[:limit]
		var last struct{ Dataset, GEOID string }
		if err = json.Unmarshal(items[limit-1], &last); err != nil {
			return err
		}
		v := last.Dataset + ":" + last.GEOID
		after = &v
	}
	return reply(w, 200, map[string]any{"items": items, "next_cursor": after})
}

func (s service) censusShape(w http.ResponseWriter, r *http.Request) error {
	dataset, geoid := r.PathValue("dataset"), r.PathValue("geoid")
	if dataset == "" {
		dataset, geoid = r.URL.Query().Get("dataset"), r.URL.Query().Get("geoid")
	}
	if len(dataset) > 80 || !censusToken.MatchString(dataset) || !censusID.MatchString(geoid) {
		return fault{400, "Invalid geography identifier."}
	}
	var feature json.RawMessage
	err := s.api.DB.QueryRow(r.Context(), `SELECT jsonb_build_object('type','Feature','id',g.geoid,'properties',`+censusSummary+`,
	 'geometry',ST_AsGeoJSON(g.geom,9)::jsonb) FROM census_geographies g JOIN census_boundary_sources s USING(dataset)
	 WHERE g.dataset=$1 AND g.geoid=$2`, dataset, geoid).Scan(&feature)
	if err != nil {
		return err
	}
	w.Header().Set("Content-Type", "application/geo+json")
	w.Header().Set("Cache-Control", "public, max-age=86400")
	_, err = w.Write(feature)
	return err
}

func (s service) censusMemberships(w http.ResponseWriter, r *http.Request) error {
	property, err := id(r)
	if err != nil {
		return err
	}
	var address string
	var hasPoint bool
	err = s.api.DB.QueryRow(r.Context(), "SELECT address,point IS NOT NULL FROM properties WHERE id=$1", property).Scan(&address, &hasPoint)
	if err != nil {
		return err
	}
	items, err := s.censusRows(r, "SELECT "+censusSummary+` FROM property_census_geographies m
	 JOIN census_geographies g USING(dataset,geoid) JOIN census_boundary_sources s USING(dataset)
	 WHERE m.property_id=$1 ORDER BY s.vintage DESC,s.layer,s.product,g.geoid`, property)
	if err != nil {
		return err
	}
	return reply(w, 200, map[string]any{"property_id": property, "address": address, "has_point": hasPoint, "items": items})
}
