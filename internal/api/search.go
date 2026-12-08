package api

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"
)

type searchArgs struct {
	Query, State     string
	Limit            int
	Lat, Lon, Radius *float64
	After            *position
}
type position struct {
	Rank int
	ID   int64
}

func encodePosition(rank int, id int64) string {
	return base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("%d:%d", rank, id)))
}
func decodePosition(s string) (*position, error) {
	if len(s) > 60 {
		return nil, bad("Invalid search cursor.")
	}
	b, e := base64.RawURLEncoding.DecodeString(s)
	rankRaw, idRaw, ok := strings.Cut(string(b), ":")
	rank, e1 := strconv.Atoi(rankRaw)
	id, e2 := idValue(idRaw)
	if e != nil || !ok || e1 != nil || e2 != nil || rank < 0 || rank > 4 {
		return nil, bad("Invalid search cursor.")
	}
	return &position{rank, id}, nil
}

const stateCodes = " AL AK AZ AR CA CO CT DE FL GA HI ID IL IN IA KS KY LA ME MD MA MI MN MS MO MT NE NV NH NJ NM NY NC ND OH OK OR PA RI SC SD TN TX UT VT VA WA WV WI WY DC "

func parseSearch(values url.Values) (searchArgs, error) {
	a := searchArgs{Query: strings.TrimSpace(values.Get("q")), State: strings.ToUpper(strings.TrimSpace(values.Get("state"))), Limit: 16}
	if utf8.RuneCountInString(a.Query) > 180 {
		return a, bad("Search term is too long.")
	}
	if a.State != "" && (len(a.State) != 2 || !strings.Contains(stateCodes, " "+a.State+" ")) {
		return a, bad("Invalid state code.")
	}
	if raw := values.Get("limit"); raw != "" {
		n, e := strconv.Atoi(raw)
		if e != nil || n < 1 || n > 100 {
			return a, bad("limit must be between 1 and 100.")
		}
		a.Limit = n
	}
	if raw := values.Get("cursor"); raw != "" {
		var e error
		a.After, e = decodePosition(raw)
		if e != nil {
			return a, e
		}
	}
	if values.Has("lat") || values.Has("lon") || values.Has("radius_km") {
		lat, e1 := strconv.ParseFloat(values.Get("lat"), 64)
		lon, e2 := strconv.ParseFloat(values.Get("lon"), 64)
		radius, e3 := strconv.ParseFloat(values.Get("radius_km"), 64)
		if e1 != nil || e2 != nil || e3 != nil || math.IsNaN(lat) || math.IsNaN(lon) || math.IsNaN(radius) || math.Abs(lat) > 90 || math.Abs(lon) > 180 || radius <= 0 || radius > 1000 {
			return a, bad("Provide valid lat, lon and radius_km (up to 1000).")
		}
		a.Lat = &lat
		a.Lon = &lon
		a.Radius = &radius
	}
	return a, nil
}
func like(s string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(strings.ToLower(s)) + "%"
}

type bindings []any

func (b *bindings) add(v any) string { *b = append(*b, v); return fmt.Sprintf("$%d", len(*b)) }
func searchSQL(a searchArgs) (string, []any) {
	var b bindings
	var q, pattern string
	if a.Query != "" {
		q = b.add(strings.ToLower(a.Query))
		pattern = b.add(like(a.Query))
	}
	filters := []string{"TRUE"}
	if a.State != "" {
		filters = append(filters, "p.state="+b.add(a.State))
	}
	if a.Lat != nil {
		filters = append(filters, "ST_DWithin(p.point,ST_SetSRID(ST_MakePoint("+b.add(*a.Lon)+","+b.add(*a.Lat)+"),4326)::geography,"+b.add(*a.Radius*1000)+")")
	}
	scope := strings.Join(filters, " AND ")
	limited := a.State != "" || a.Lat != nil
	parts := []string{}
	scopeLandlord := ""
	if limited {
		scopeLandlord = " AND EXISTS(SELECT FROM relationships x JOIN properties p ON p.id=x.property_id WHERE x.landlord_id=l.id AND " + scope + ")"
	}
	if q == "" {
		parts = append(parts, "SELECT l.id,0 AS rank FROM landlords l WHERE TRUE"+scopeLandlord)
	} else {
		parts = append(parts, "SELECT l.id,CASE WHEN lower(l.name)="+q+" THEN 4 WHEN lower(l.name) LIKE "+pattern+" THEN 3 ELSE 1 END AS rank FROM landlords l WHERE (lower(l.name) LIKE "+pattern+" OR lower(l.name) % "+q+" OR to_tsvector('simple',l.name) @@ plainto_tsquery('simple',"+q+"))"+scopeLandlord)
		parts = append(parts, "SELECT l.id,1 AS rank FROM landlord_aliases a JOIN landlords l ON l.id=a.landlord_id WHERE lower(a.alias) LIKE "+pattern+scopeLandlord)
		location := "lower(p.address) LIKE " + pattern + " OR lower(p.address) % " + q + " OR lower(p.city) LIKE " + pattern + " OR lower(p.city) % " + q + " OR p.zip=" + q
		if len(a.Query) == 2 && strings.Contains(stateCodes, " "+strings.ToUpper(a.Query)+" ") {
			location += " OR p.state=" + b.add(strings.ToUpper(a.Query))
		}
		parts = append(parts, "SELECT r.landlord_id AS id,2 AS rank FROM properties p JOIN relationships r ON r.property_id=p.id WHERE "+scope+" AND ("+location+")")
	}
	cursor := ""
	if a.After != nil {
		rank, id := b.add(a.After.Rank), b.add(a.After.ID)
		cursor = " WHERE (rank<" + rank + " OR (rank=" + rank + " AND id>" + id + "))"
	}
	ranked := "SELECT id,rank FROM candidates"
	if q != "" {
		ranked = "SELECT id,max(rank) AS rank FROM candidates GROUP BY id"
	}
	sql := "WITH candidates AS (" + strings.Join(parts, " UNION ALL ") + "), ranked AS (" + ranked + "), page AS (SELECT * FROM ranked" + cursor + " ORDER BY rank DESC,id LIMIT " + b.add(a.Limit+1) + ") " +
		`SELECT jsonb_build_object('id',l.id,'name',l.name,'kind',l.kind,'rating',round(l.rating_sum::numeric/nullif(l.review_count,0),2),
 'review_count',l.review_count,'property_count',(SELECT count(DISTINCT x.property_id) FROM relationships x WHERE x.landlord_id=l.id AND x.withdrawn_at IS NULL AND (x.effective_to IS NULL OR x.effective_to>=current_date)),
 'city',loc.city,'state',loc.state),page.rank,l.id FROM page JOIN landlords l ON l.id=page.id LEFT JOIN LATERAL
 (SELECT p.city,p.state FROM relationships x JOIN properties p ON p.id=x.property_id WHERE x.landlord_id=l.id AND ` + scope +
		" ORDER BY (x.withdrawn_at IS NULL) DESC,x.id LIMIT 1) loc ON true ORDER BY page.rank DESC,l.id"
	return sql, b
}
func (s *Server) search(w http.ResponseWriter, r *http.Request) error {
	a, e := parseSearch(r.URL.Query())
	if e != nil {
		return e
	}
	sql, params := searchSQL(a)
	rows, e := s.DB.Query(r.Context(), sql, params...)
	if e != nil {
		return e
	}
	defer rows.Close()
	items := []json.RawMessage{}
	var rank int
	var last int64
	var next *string
	for rows.Next() {
		var raw json.RawMessage
		var rk int
		var id int64
		if e = rows.Scan(&raw, &rk, &id); e != nil {
			return e
		}
		if len(items) == a.Limit {
			token := encodePosition(rank, last)
			next = &token
			break
		}
		items = append(items, raw)
		rank, last = rk, id
	}
	if e = rows.Err(); e != nil {
		return e
	}
	return send(w, 200, obj{"items": items, "next_cursor": next})
}
func jsonRows(rows pgx.Rows) ([]json.RawMessage, error) {
	defer rows.Close()
	items := []json.RawMessage{}
	for rows.Next() {
		var b json.RawMessage
		if e := rows.Scan(&b); e != nil {
			return nil, e
		}
		items = append(items, b)
	}
	return items, rows.Err()
}
