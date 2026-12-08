package api

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"github.com/jackc/pgx/v5"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

type searchArgs struct {
	Query, State, City, ZIP string
	Group                   string
	HasPhoto                bool
	Limit                   int
	Lat, Lon, Radius        *float64
	After                   *position
}
type position struct {
	Rank  int
	Group int
	ID    int64
	Scope string
}

func (p position) encode() string {
	value := fmt.Sprintf("v2:%d:%d:%d:%s", p.Rank, p.Group, p.ID, p.Scope)
	return base64.RawURLEncoding.EncodeToString([]byte(value))
}
func decodePosition(s string) (*position, error) {
	if len(s) > 100 {
		return nil, bad("Invalid search cursor.")
	}
	b, e := base64.RawURLEncoding.DecodeString(s)
	raw := string(b)
	group := -1
	if after, ok := strings.CutPrefix(raw, "v2:"); ok {
		parts := strings.Split(after, ":")
		if len(parts) != 4 {
			return nil, bad("Invalid search cursor.")
		}
		var err error
		group, err = strconv.Atoi(parts[1])
		if err != nil || group < 0 || group > 3 {
			return nil, bad("Invalid search cursor.")
		}
		raw = parts[0] + ":" + parts[2] + ":" + parts[3]
	}
	rankRaw, tail, ok := strings.Cut(raw, ":")
	idRaw, scope, _ := strings.Cut(tail, ":")
	rank, e1 := strconv.Atoi(rankRaw)
	id, e2 := idValue(idRaw)
	if e != nil || !ok || e1 != nil || e2 != nil || rank < 0 || rank > 4 {
		return nil, bad("Invalid search cursor.")
	}
	return &position{Rank: rank, Group: group, ID: id, Scope: scope}, nil
}

func (a searchArgs) scope() string {
	args := []any{strings.ToLower(a.Query), a.State, a.City, a.ZIP, a.Lat, a.Lon, a.Radius}
	if a.Group != "" {
		args = append(args, a.Group)
	}
	if a.HasPhoto {
		args = append(args, "has_photo=1")
	}
	fields, _ := json.Marshal(args)
	sum := sha256.Sum256(fields)
	return fmt.Sprintf("%x", sum[:12])
}

var qualifiedAddress = regexp.MustCompile(`(?i)^([0-9][^,]*),\s*([^,]+),\s*([a-z]{2})(?:\s+([0-9]{5})(?:-[0-9]{4})?)?$`)

const stateCodes = " AL AK AZ AR CA CO CT DE FL GA HI ID IL IN IA KS KY LA ME MD MA MI MN MS MO MT NE NV NH NJ NM NY NC ND OH OK OR PA RI SC SD TN TX UT VT VA WA WV WI WY DC "

var discoveryGroups = map[string]int{"people": 0, "companies": 1, "authorities": 2, "other": 3}

func parseSearch(values url.Values) (searchArgs, error) {
	a := searchArgs{Query: strings.TrimSpace(values.Get("q")), State: strings.ToUpper(strings.TrimSpace(values.Get("state"))), Limit: 16}
	if values.Has("has_photo") {
		v := values.Get("has_photo")
		if len(values["has_photo"]) != 1 || v != "0" && v != "1" {
			return a, bad("has_photo must be 1 or 0.")
		}
		a.HasPhoto = v == "1"
	}
	a.Group = values.Get("group")
	if _, ok := discoveryGroups[a.Group]; a.Group != "" && !ok {
		return a, bad("Choose people, companies, authorities or other.")
	}
	if utf8.RuneCountInString(a.Query) > 180 {
		return a, bad("Search term is too long.")
	}
	if a.State != "" && (len(a.State) != 2 || !strings.Contains(stateCodes, " "+a.State+" ")) {
		return a, bad("Invalid state code.")
	}
	if match := qualifiedAddress.FindStringSubmatch(a.Query); match != nil {
		state := strings.ToUpper(match[3])
		if !strings.Contains(stateCodes, " "+state+" ") || (a.State != "" && state != a.State) {
			return a, bad("The address and selected state must agree.")
		}
		a.Query, a.City, a.State, a.ZIP = strings.TrimSpace(match[1]), strings.ToLower(strings.TrimSpace(match[2])), state, match[4]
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
	var e error
	a.Lat, a.Lon, a.Radius, e = parseRadius(values)
	if e != nil {
		return a, e
	}
	if a.After != nil && (a.HasPhoto || a.After.Scope != "") && a.After.Scope != a.scope() {
		return a, bad("This cursor belongs to another search.")
	}
	return a, nil
}
func parseRadius(values url.Values) (*float64, *float64, *float64, error) {
	if values.Has("lat") || values.Has("lon") || values.Has("radius_km") {
		lat, e1 := strconv.ParseFloat(values.Get("lat"), 64)
		lon, e2 := strconv.ParseFloat(values.Get("lon"), 64)
		radius, e3 := strconv.ParseFloat(values.Get("radius_km"), 64)
		if e1 != nil || e2 != nil || e3 != nil || math.IsNaN(lat) || math.IsNaN(lon) || math.IsNaN(radius) || math.Abs(lat) > 90 || math.Abs(lon) > 180 || radius <= 0 || radius > 1000 {
			return nil, nil, nil, bad("Provide valid lat, lon and radius_km (up to 1000).")
		}
		return &lat, &lon, &radius, nil
	}
	return nil, nil, nil, nil
}
func like(s string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(strings.ToLower(s)) + "%"
}

type bindings []any

// A typed house number is a precise constraint even when a street name is misspelled.
var leadingHouseNumber = regexp.MustCompile(`(?i)^([0-9]+[a-z]?(?:-[0-9]+[a-z]?)?)\s+`)

const currentRelationship = `x.withdrawn_at IS NULL AND (x.effective_from IS NULL OR x.effective_from<=current_date) AND (x.effective_to IS NULL OR x.effective_to>=current_date)`
const locationStatus = `CASE WHEN x.withdrawn_at IS NOT NULL OR x.effective_to<current_date THEN 'historical'
 WHEN x.effective_from>current_date THEN 'upcoming' WHEN x.verification='submitted' THEN 'submitted' ELSE 'current' END`

const directoryCards = `SELECT jsonb_build_object('id',l.id,'name',l.name,'kind',l.kind,'rating',round(l.rating_sum::numeric/nullif(l.review_count,0),2),
 'review_count',l.review_count,'property_count',(SELECT count(DISTINCT x.property_id) FROM relationships x WHERE x.landlord_id=l.id AND ` + publicRelationship + ` AND ` + currentRelationship + `),
 'city',pick.city,'state',pick.state,'location_status',pick.status,'representative_property',representative.item,
 'album_url',CASE WHEN pv.photo_id IS NOT NULL THEN '/landlords/'||l.id||'/photos' END,
 'photo_property',CASE WHEN pv.photo_id IS NOT NULL THEN jsonb_build_object('id',p.id,'address',p.address,'city',p.city,'state',p.state,'zip',p.zip,
 'role',pv.role,'relationship_status',pv.relationship_status,'photos',jsonb_build_array(jsonb_build_object(
 'id',ph.id,'url',ph.url,'source_url',ph.source_url,'address_evidence_url',ph.address_evidence_url,'license',ph.license,'license_url',ph.license_url,'caption',ph.caption,'attribution',ph.attribution))) END),
 pick.rank,pick.discovery_group,l.id FROM pick JOIN directory_landlords l ON l.id=pick.id
 LEFT JOIN representative ON representative.landlord_id=l.id LEFT JOIN photo_previews pv ON pv.landlord_id=l.id LEFT JOIN properties p ON p.id=pv.property_id LEFT JOIN property_photos ph ON ph.id=pv.photo_id
 ORDER BY pick.rank DESC,pick.discovery_group,l.id`

// Without the photo filter, restrict this lookup to the selected page. With the
// filter, its distinct landlord IDs are eligible *before* applying pagination.
func previewQuery(scope, pageJoin, pattern string) string {
	preference := ""
	if pattern != "" {
		preference = "(lower(p.address) LIKE " + pattern + " OR lower(p.city) LIKE " + pattern + ") DESC,"
	}
	return `SELECT DISTINCT ON(x.landlord_id) x.landlord_id,p.id AS property_id,ph.id AS photo_id,x.role,
 CASE WHEN ` + currentRelationship + ` THEN 'current' ELSE 'historical' END AS relationship_status
 FROM property_photos ph JOIN properties p ON ` + matchingPhotoSQL + ` JOIN relationships x ON x.property_id=p.id ` + pageJoin + `
 WHERE ` + publicRelationship + ` AND (x.effective_from IS NULL OR x.effective_from<=current_date) AND ` + scope + `
 ORDER BY x.landlord_id,(` + currentRelationship + `) DESC,` + preference + `p.id,` + albumRolePriority + `,
 x.effective_from DESC NULLS LAST,x.observed_at DESC,x.id DESC,ph.id`
}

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
	if a.City != "" {
		filters = append(filters, "lower(p.city)="+b.add(a.City))
	}
	if a.ZIP != "" {
		zip := b.add(a.ZIP)
		filters = append(filters, "(p.zip="+zip+" OR p.zip LIKE "+zip+"||'-%')")
	}
	if a.Lat != nil {
		filters = append(filters, "ST_DWithin(p.point,ST_SetSRID(ST_MakePoint("+b.add(*a.Lon)+","+b.add(*a.Lat)+"),4326)::geography,"+b.add(*a.Radius*1000)+")")
	}
	scope := strings.Join(filters, " AND ")
	prefix := "WITH "
	projection := ", photo_previews AS (" + previewQuery(scope, "JOIN pick selected ON selected.id=x.landlord_id", pattern) + ")"
	pageFilters := []string{}
	if a.HasPhoto {
		prefix += "photo_previews AS MATERIALIZED (" + previewQuery(scope, "", pattern) + "), "
		projection = ""
		pageFilters = append(pageFilters, "id IN (SELECT landlord_id FROM photo_previews)")
	}
	projection += ", representative AS (" + representativePropertyQuery(scope, pattern) + ") " + directoryCards
	if a.Group != "" {
		pageFilters = append(pageFilters, "discovery_group="+b.add(discoveryGroups[a.Group]))
	}
	if a.After != nil {
		rank, id := b.add(a.After.Rank), b.add(a.After.ID)
		group := "coalesce((SELECT discovery_group FROM directory_landlords WHERE id=" + id + "),0)"
		if a.After.Group >= 0 {
			group = b.add(a.After.Group)
		}
		pageFilters = append(pageFilters, "(rank<"+rank+" OR (rank="+rank+" AND (discovery_group,id)>("+group+","+id+")))")
	}
	cursor := ""
	if len(pageFilters) > 0 {
		cursor = " WHERE " + strings.Join(pageFilters, " AND ")
	}
	// For a radius-only lookup, select mapped properties once. A correlated EXISTS can
	// repeatedly scan the relationship table when PostGIS underestimates a dense area.
	if a.Lat != nil && q == "" {
		nearby := `SELECT DISTINCT ON(x.landlord_id) x.landlord_id AS id,0 AS rank,p.city,p.state,` + locationStatus + ` AS status
		FROM properties p JOIN relationships x ON x.property_id=p.id WHERE ` + scope +
			" ORDER BY x.landlord_id,(" + currentRelationship + ") DESC,x.id"
		return prefix + "nearby AS (" + nearby + "), ranked AS (SELECT nearby.*,l.discovery_group FROM nearby JOIN directory_landlords l ON l.id=nearby.id), pick AS (SELECT * FROM ranked" + cursor + " ORDER BY discovery_group,id LIMIT " + b.add(a.Limit+1) + ")" + projection, b
	}
	limited := a.State != "" || a.Lat != nil
	parts := []string{}
	locationOrder := ""
	scopeLandlord := ""
	if limited {
		scopeLandlord = " AND EXISTS(SELECT FROM relationships x JOIN properties p ON p.id=x.property_id WHERE x.landlord_id=l.id AND " + scope + ")"
	}
	if q == "" {
		parts = append(parts, "SELECT l.id,0 AS rank,l.discovery_group FROM directory_landlords l WHERE TRUE"+scopeLandlord)
	} else {
		if a.City == "" {
			parts = append(parts, "SELECT l.id,CASE WHEN lower(l.name)="+q+" THEN 4 WHEN lower(l.name) LIKE "+pattern+" THEN 3 ELSE 1 END AS rank FROM directory_landlords l WHERE (lower(l.name) LIKE "+pattern+" OR lower(l.name) % "+q+" OR to_tsvector('simple',l.name) @@ plainto_tsquery('simple',"+q+"))"+scopeLandlord)
			parts = append(parts, "SELECT l.id,1 AS rank FROM landlord_aliases a JOIN directory_landlords l ON l.id=a.landlord_id WHERE lower(a.alias) LIKE "+pattern+scopeLandlord)
		}
		street := "(lower(p.address) LIKE " + pattern + " OR lower(p.address) % " + q + ")"
		if number := leadingHouseNumber.FindStringSubmatch(a.Query); number != nil {
			street = "(" + street + " AND split_part(lower(p.address),' ',1)=" + b.add(strings.ToLower(number[1])) + ")"
		}
		location := street + " OR lower(p.city) LIKE " + pattern + " OR lower(p.city) % " + q + " OR p.zip=" + q
		if len(a.Query) == 2 && strings.Contains(stateCodes, " "+strings.ToUpper(a.Query)+" ") {
			location += " OR p.state=" + b.add(strings.ToUpper(a.Query))
		}
		exactLocation := "lower(p.address)=" + q + " OR lower(p.city)=" + q + " OR p.zip=" + q
		parts = append(parts, "SELECT r.landlord_id AS id,CASE WHEN "+exactLocation+" THEN 4 ELSE 2 END AS rank FROM properties p JOIN relationships r ON r.property_id=p.id WHERE "+scope+" AND ("+location+")")
		locationOrder = "(" + exactLocation + ") DESC, (" + location + ") DESC, "
	}
	ranked := "SELECT id,rank,discovery_group FROM candidates"
	if q != "" {
		ranked = "SELECT m.id,m.rank,l.discovery_group FROM (SELECT id,max(rank) AS rank FROM candidates GROUP BY id) m JOIN directory_landlords l ON l.id=m.id"
	}
	sql := prefix + "candidates AS (" + strings.Join(parts, " UNION ALL ") + "), ranked AS (" + ranked + "), page AS (SELECT * FROM ranked" + cursor + " ORDER BY rank DESC,discovery_group,id LIMIT " + b.add(a.Limit+1) + "), " +
		`pick AS (SELECT page.id,page.rank,page.discovery_group,loc.* FROM page LEFT JOIN LATERAL
 (SELECT p.city,p.state,` + locationStatus + ` AS status FROM relationships x JOIN properties p ON p.id=x.property_id WHERE x.landlord_id=page.id AND ` + scope +
		" ORDER BY " + locationOrder + "(" + currentRelationship + ") DESC,x.id LIMIT 1) loc ON true)" + projection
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
	var rank, group int
	var last int64
	var next *string
	for rows.Next() {
		var raw json.RawMessage
		var rk, g int
		var id int64
		if e = rows.Scan(&raw, &rk, &g, &id); e != nil {
			return e
		}
		if len(items) == a.Limit {
			token := (position{Rank: rank, Group: group, ID: last, Scope: a.scope()}).encode()
			next = &token
			break
		}
		items = append(items, raw)
		rank, group, last = rk, g, id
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
