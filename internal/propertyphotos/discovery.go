package propertyphotos

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Salanuh77/landlord-atlas/registry"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type cityCatalog struct {
	city, state string
	stateName   string
	categories  []string
}

//go:embed cities.json
var verifiedCities []byte

func registeredCities() ([]cityCatalog, error) {
	var catalog struct {
		Cities []struct {
			City, State string
			StateName   string `json:"state_name"`
			Categories  []struct{ Title string }
		}
	}
	if err := json.Unmarshal(verifiedCities, &catalog); err != nil {
		return nil, err
	}
	out := make([]cityCatalog, 0, len(catalog.Cities))
	for _, v := range catalog.Cities {
		c := cityCatalog{city: v.City, state: v.State, stateName: v.StateName}
		for _, category := range v.Categories {
			c.categories = append(c.categories, category.Title)
		}
		out = append(out, c)
	}
	return out, nil
}

func (c cityCatalog) publisher() string {
	if c.city == "" {
		return "commons-discovery-" + strings.ToLower(c.state) + "-statewide"
	}
	return "commons-discovery-" + strings.ToLower(c.state) + "-" + strings.ToLower(strings.ReplaceAll(c.city, " ", "-"))
}
func DiscoveryPublishers(db *pgxpool.Pool) []Publisher {
	var out []Publisher
	cities, err := registeredCities()
	if err != nil {
		return []Publisher{{ID: "commons-discovery-registry", Fetch: func(context.Context, *http.Client) ([]Candidate, error) { return nil, err }}}
	}
	for _, c := range cities {
		out = append(out, Publisher{ID: c.publisher(), Fetch: func(ctx context.Context, client *http.Client) ([]Candidate, error) {
			return scanCommonsCity(ctx, db, client, commonsAPI, c, 48, 250*time.Millisecond)
		}})
	}
	return out
}

var errScanContinues = errors.New("photo discovery checkpoint saved")

type discoveryCursor struct {
	CatalogVersion string
	Category       int
	Token          string
	More           string
}
type scanRecord struct {
	ID          int        `json:"id"`
	Title       string     `json:"title"`
	Disposition string     `json:"disposition"`
	Reason      string     `json:"reason"`
	Candidate   *Candidate `json:"candidate"`
}

func scanCommonsCity(ctx context.Context, db *pgxpool.Pool, client *http.Client, endpoint string, c cityCatalog, maxPages int, pause time.Duration) ([]Candidate, error) {
	publisher := c.publisher()
	if _, err := db.Exec(ctx, `INSERT INTO photo_discovery_scans(publisher) VALUES($1) ON CONFLICT DO NOTHING`, publisher); err != nil {
		return nil, err
	}
	var cursorText string
	var generation int64
	if err := db.QueryRow(ctx, `SELECT generation,continuation FROM photo_discovery_scans WHERE publisher=$1`, publisher).Scan(&generation, &cursorText); err != nil {
		return nil, err
	}
	version := fmt.Sprintf("%x", sha256.Sum256([]byte(strings.Join(c.categories, "\n"))))
	var cursor discoveryCursor
	if cursorText != "" {
		if err := json.Unmarshal([]byte(cursorText), &cursor); err != nil {
			return nil, err
		}
	}
	if cursorText != "" && cursor.CatalogVersion != version && !(cursor.CatalogVersion == "" && len(c.categories) == 1) {
		err := db.QueryRow(ctx, `UPDATE photo_discovery_scans SET generation=generation+1,continuation='' WHERE publisher=$1 AND generation=$2 AND continuation=$3 RETURNING generation`, publisher, generation, cursorText).Scan(&generation)
		if err != nil {
			return nil, err
		}
		cursor = discoveryCursor{}
		cursorText = ""
	}
	if cursor.Category < 0 || cursor.Category >= len(c.categories) {
		return nil, fmt.Errorf("invalid saved Commons category checkpoint")
	}
	index, err := cityRentalIndex(ctx, db, c)
	if err != nil {
		return nil, err
	}
	reviewed, err := knownFiles()
	if err != nil {
		return nil, err
	}
	for n := 0; n < maxPages; n++ {
		q := url.Values{"action": {"query"}, "format": {"json"}, "formatversion": {"2"}, "generator": {"categorymembers"}, "gcmtitle": {"Category:" + c.categories[cursor.Category]}, "gcmtype": {"file"}, "gcmlimit": {"20"}, "prop": {"imageinfo"}, "iiprop": {"url|sha1|mime|extmetadata"}, "iiurlwidth": {"960"}, "iiextmetadatafilter": {"Artist|Attribution|ImageDescription|LicenseShortName|LicenseUrl|Restrictions"}, "maxlag": {"5"}}
		if cursor.Token != "" {
			q.Set("gcmcontinue", cursor.Token)
			q.Set("continue", cursor.More)
		}
		data, err := requestCommons(ctx, client, endpoint, q)
		if err != nil {
			return nil, err
		}
		if (data.Query.Pages == nil && !data.BatchComplete) || len(data.Query.Pages) > 20 {
			return nil, fmt.Errorf("incomplete Commons category response for %s", c.categories[cursor.Category])
		}
		var records []scanRecord
		for _, p := range data.Query.Pages {
			if p.PageID <= 0 || (!p.Missing && !p.Invalid && len(p.ImageInfo) != 1) {
				return nil, fmt.Errorf("Commons omitted image information for %q", p.Title)
			}
			records = append(records, classifyImage(c, p, index, reviewed))
		}
		next := discoveryCursor{CatalogVersion: version, Category: cursor.Category, Token: data.Continue["gcmcontinue"], More: data.Continue["continue"]}
		if len(data.Continue) > 0 && (next.Token == "" || next.More == "" || next.Token == cursor.Token || data.Continue["iicontinue"] != "") {
			return nil, fmt.Errorf("unexpected Commons continuation")
		}
		if next.Token == "" {
			next.Category++
			next.More = ""
		}
		complete := next.Category == len(c.categories)
		nextText := ""
		if !complete {
			raw, e := json.Marshal(next)
			if e != nil {
				return nil, e
			}
			nextText = string(raw)
		}
		items, err := storeDiscoveryPage(ctx, db, publisher, generation, cursorText, nextText, records, complete)
		if err != nil {
			return nil, err
		}
		if complete {
			return items, nil
		}
		cursorText, cursor = nextText, next
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(pause):
		}
	}
	return nil, errScanContinues
}

func storeDiscoveryPage(ctx context.Context, db *pgxpool.Pool, publisher string, generation int64, prior, next string, records []scanRecord, complete bool) ([]Candidate, error) {
	tx, err := db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback(ctx)
	// Advancing a page and recording its decisions commit together. A stale lease
	// cannot overwrite another worker's cursor after it has resumed the scan.
	tag, err := tx.Exec(ctx, `UPDATE photo_discovery_scans SET continuation=$4,generation=generation+CASE WHEN $5 THEN 1 ELSE 0 END,last_completed=CASE WHEN $5 THEN now() ELSE last_completed END WHERE publisher=$1 AND generation=$2 AND continuation=$3`, publisher, generation, prior, next, complete)
	if err != nil {
		return nil, err
	}
	if tag.RowsAffected() != 1 {
		return nil, fmt.Errorf("photo discovery checkpoint changed")
	}
	if len(records) > 0 {
		blob, err := json.Marshal(records)
		if err != nil {
			return nil, err
		}
		_, err = tx.Exec(ctx, `INSERT INTO photo_discovery_records(publisher,file_id,file_title,generation,disposition,reason,candidate)
 SELECT $1,id,title,$2,disposition,reason,candidate FROM jsonb_to_recordset($3) AS r(id bigint,title text,disposition text,reason text,candidate jsonb)
 ON CONFLICT(publisher,file_id) DO UPDATE SET file_title=excluded.file_title,generation=excluded.generation,disposition=excluded.disposition,reason=excluded.reason,candidate=excluded.candidate`, publisher, generation, blob)
		if err != nil {
			return nil, err
		}
	}
	var items []Candidate
	if complete {
		if _, err = tx.Exec(ctx, `DELETE FROM photo_discovery_records WHERE publisher=$1 AND generation<>$2`, publisher, generation); err != nil {
			return nil, err
		}
		rows, e := tx.Query(ctx, `SELECT candidate FROM photo_discovery_records WHERE publisher=$1 AND disposition='eligible' ORDER BY file_id`, publisher)
		if e != nil {
			return nil, e
		}
		items, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (Candidate, error) { var c Candidate; e := row.Scan(&c); return c, e })
		if err != nil {
			return nil, err
		}
	}
	return items, tx.Commit(ctx)
}

var knownFiles = sync.OnceValues(func() (map[string]bool, error) {
	paths, err := fs.Glob(manifests, "seeds/*.json")
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, p := range paths {
		b, e := manifests.ReadFile(p)
		if e != nil {
			return nil, e
		}
		var seeds []commonsSeed
		if e = json.Unmarshal(b, &seeds); e != nil {
			return nil, e
		}
		for _, s := range seeds {
			out[s.File] = true
		}
	}
	return out, nil
})
var registeredLayers = sync.OnceValues(func() (map[string]string, error) {
	sources, e := registry.Load()
	if e != nil {
		return nil, e
	}
	layers := map[string]string{}
	for _, s := range sources {
		layers[s.Feed] = s.Definition.URL
	}
	return layers, nil
})

func cityRentalIndex(ctx context.Context, db *pgxpool.Pool, c cityCatalog) (addressIndex, error) {
	// Only active rows from government sources already ingested by RentSay can
	// provide the independent match. Community records are never used as evidence.
	layers, e := registeredLayers()
	if e != nil {
		return nil, e
	}
	rows, e := db.Query(ctx, `SELECT p.identity_key,p.address,p.city,p.state,coalesce(p.zip,''),s.feed,r.external_id,s.url
 FROM properties p JOIN source_records r ON r.property_id=p.id JOIN sources s ON s.id=r.source_id
 WHERE p.state=$1 AND ($2='' OR lower(p.city)=lower($2)) AND s.feed IN ('minneapolis-licenses','assisted-multifamily','insured-multifamily','public-buildings','tax-credit','boston-assessment')
 UNION ALL
 SELECT DISTINCT p.identity_key,p.address,p.city,p.state,coalesce(p.zip,''),'nyc-registration',split_part(p.identity_key,':',3),''
 FROM rental_registrations rr JOIN properties p ON p.id=rr.property_id
 WHERE $1='NY' AND p.state='NY' AND rr.expires>=current_date AND p.identity_key LIKE 'nyc-hpd:building:%'
 AND ($2='' OR lower(p.city)=lower($2) OR lower($2)='new york')
 ORDER BY 6,7`, c.state, c.city)
	if e != nil {
		return nil, e
	}
	defer rows.Close()
	index := addressIndex{}
	for rows.Next() {
		var r rentalEvidence
		var feed, external, dataset string
		if e = rows.Scan(&r.propertyKey, &r.address, &r.city, &r.state, &r.zip, &feed, &external, &dataset); e != nil {
			return nil, e
		}
		switch feed {
		case "boston-assessment":
			r.evidence = bostonPhotoProof(dataset, external)
		case "nyc-registration":
			params := url.Values{"buildingid": {external}, "$select": {"buildingid,boro,housenumber,streetname,zip,registrationenddate"}}
			r.evidence = "https://data.cityofnewyork.us/resource/tesw-yqqr.json?" + params.Encode()
		default:
			if layer := layers[feed]; layer != "" {
				r.evidence = addressProof(layer, feed, r.address, r.city, r.state, external)
			}
		}
		if r.evidence != "" {
			index.add(r)
		}
	}
	return index, rows.Err()
}

var building = regexp.MustCompile(`(?i)\b(apartments?|apts|flats|building|duplex|townhouses?|housing|manor|condominiums?|tenement|house|lofts?|towers?|residenc[e]s?|hotel|brownstone)\b`)
var unsuitable = regexp.MustCompile(`(?i)\b(view from|looking (toward|across)|across from|next to|in front of|near|nearby|between|under construction|demolished|interior|kitchen|bedroom|entrance to|sign|protest|portrait|mural|march|floor plan|rendering|fire scene|laundry|intersection|under renovation|renovation work|and|skyline|historic photograph|before moving|(?:unit|apt)\.?\s+[0-9]+)\b`)

func classifyImage(c cityCatalog, p commonsPage, index addressIndex, reviewed map[string]bool) scanRecord {
	r := scanRecord{ID: p.PageID, Title: p.Title, Disposition: "excluded", Reason: "missing or unsupported image"}
	if p.Missing || p.Invalid || len(p.ImageInfo) != 1 {
		return r
	}
	if reviewed[p.Title] {
		r.Reason = "already in reviewed collection"
		return r
	}
	info := p.ImageInfo[0]
	if info.Mime != "image/jpeg" {
		return r
	}
	desc := metadataText(info.ExtMetadata["ImageDescription"].Value)
	primary := desc
	// Ignore camera location and background commentary after the subject caption.
	for _, marker := range []string{"Original description:", "This is an image of a place", "Viewed from the ", "Photographed "} {
		if before, _, ok := strings.Cut(primary, marker); ok {
			primary = before
		}
	}
	if len(primary) > 900 {
		r.Reason = "long or multi-subject description"
		r.Disposition = "review"
		return r
	}
	r.Disposition = "review"
	r.Reason = "no explicit building subject and city"
	if !strings.Contains(strings.ToLower(primary), strings.ToLower(c.city)) || !building.MatchString(primary+" "+p.Title) {
		return r
	}
	if unsuitable.MatchString(primary+" "+p.Title) || numberRange.MatchString(primary) {
		r.Reason = "multi-address or uncertain subject"
		return r
	}
	// Match the descriptive text only. File names, proximity and map coordinates
	// cannot prove that the image depicts a particular rental building.
	hits := index.matches(primary)
	if c.city == "" {
		locality := " " + strings.Join(words.FindAllString(strings.ToLower(primary), -1), " ") + " "
		filtered := hits[:0]
		for _, match := range hits {
			city := " " + strings.Join(words.FindAllString(strings.ToLower(match.city), -1), " ") + " "
			if strings.Contains(locality, city+strings.ToLower(c.state)+" ") || strings.Contains(locality, city+strings.ToLower(c.stateName)+" ") {
				filtered = append(filtered, match)
			}
		}
		hits = filtered
	}
	if len(hits) != 1 {
		r.Reason = "no unique government rental address"
		return r
	}
	x := hits[0]
	seed := commonsSeed{SHA1: info.SHA1, Name: "Building at " + x.address, Identity: x.city, Address: x.address, City: x.city, State: x.state, ZIP: x.zip, PropertyKey: x.propertyKey, Evidence: x.evidence}
	v, ok := commonsCandidate(seed, p)
	if !ok || !v.valid() {
		r.Reason = "missing or restricted reuse metadata"
		r.Disposition = "excluded"
		return r
	}
	r.Disposition = "eligible"
	r.Reason = "single subject and exact government rental address"
	r.Candidate = &v
	return r
}

// Cite the assessed premises with a field-limited municipal query.
func bostonPhotoProof(dataset, parcel string) string {
	const prefix = "https://data.boston.gov/dataset/property-assessment/resource/"
	id, ok := strings.CutPrefix(dataset, prefix)
	if !ok || strings.ContainsAny(id, "/?#") || id == "" || parcel == "" {
		return ""
	}
	filters, _ := json.Marshal(map[string]string{"PID": parcel})
	params := url.Values{"resource_id": {id}, "fields": {"PID,ST_NUM,ST_ALPHA,ST_NUM2,ST_NAME,CITY,ZIP_CODE"}, "filters": {string(filters)}, "limit": {"1"}}
	return "https://data.boston.gov/api/3/action/datastore_search?" + params.Encode()
}
