package usdard

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/xuri/excelize/v2"
)

const Index = "https://www.sc.egov.usda.gov/data/MFH_section_515.html"
const Catalog = "https://catalog.data.gov/dataset/usda-rural-development-multifamily-section-515-rural-rental-housing-and-section-514-farm-l"
const states = " AL AK AZ AR CA CO CT DE FL GA HI ID IL IN IA KS KY LA ME MD MA MI MN MS MO MT NE NV NH NJ NM NY NC ND OH OK OR PA RI SC SD TN TX UT VT VA WA WV WI WY "
const Feed = "usda-rd-active-rentals"
const sheet = "mfhd_active_projects"

var workbookLink = regexp.MustCompile(`(?i)href\s*=\s*["'](files/MFH_Section_515/ActiveProjects/USDA_RD_MFH_Active_Projects-(\d{4}-\d{2}-\d{2})\.xlsx)["']`)
var projectID = regexp.MustCompile(`^[0-9]{9}$`)
var postal = regexp.MustCompile(`^([0-9]{5})(?:-?[0-9]{4})?$`)
var street = regexp.MustCompile(`^[0-9]+[A-Za-z0-9/-]* [^0-9].+`)
var postalBox = regexp.MustCompile(`(?i)\b(?:p\.?\s*o\.?\s*box|post office|rural route|c/o)\b`)
var bedroomColumns = []string{"Total_1_Bedroom_Units", "Total_2_Bedroom_Units", "Total_3_Bedroom_Units", "Total_4_Bedroom_Units", "Total_5_Bedroom_Units", "Total_6_Bedroom_Units"}
var required = append([]string{"Report Date", "Project_Mfis_Id_Key", "Latitude", "Longitude", "Main_Address_Line1", "Main_Address_Line2", "Main_Address_Line3", "City", "State_Abbreviation", "Zip_Code", "Project_Size", "Management_Name", "Project_Name", "Vacant_Units"}, bedroomColumns...)

type Client struct {
	HTTP     *http.Client
	IndexURL string
}

func Official() Client { return Client{&http.Client{Timeout: 90 * time.Second}, Index} }

type Release struct {
	URL  string
	Date time.Time
}
type Record struct {
	ID, State, Address, City, ZIP, Manager, Identity, Kind string
	Lat, Lon                                               *float64
	ProjectName                                            string
	TotalUnits                                             int
	VacantUnits                                            *int
	Mix                                                    []BedroomGroup
}
type BedroomGroup struct {
	Bedrooms int `json:"bedrooms"`
	Units    int `json:"units"`
}
type Snapshot struct {
	Release Release
	Total   int
	Counts  map[string]int
	Records []Record
}

func (c Client) bytes(ctx context.Context, link string, max int64) ([]byte, error) {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, link, nil)
	if e != nil {
		return nil, e
	}
	req.Header.Set("User-Agent", "RentSay public source importer (+https://rentsay.com)")
	res, e := c.HTTP.Do(req)
	if e != nil {
		return nil, e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, fmt.Errorf("USDA returned HTTP %d", res.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, max+1))
	if e == nil && int64(len(b)) > max {
		return nil, fmt.Errorf("USDA download exceeds size limit")
	}
	return b, e
}

func (c Client) Release(ctx context.Context) (Release, error) {
	b, e := c.bytes(ctx, c.IndexURL, 2<<20)
	if e != nil {
		return Release{}, e
	}
	base, e := url.Parse(c.IndexURL)
	if e != nil {
		return Release{}, e
	}
	var newest Release
	for _, m := range workbookLink.FindAllStringSubmatch(string(b), -1) {
		d, e := time.Parse(time.DateOnly, m[2])
		if e != nil {
			return Release{}, e
		}
		if d.After(newest.Date) {
			u := *base
			u.Path = path.Join(path.Dir(base.Path), m[1])
			u.RawQuery = ""
			newest = Release{u.String(), d}
		}
	}
	if newest.Date.IsZero() {
		return newest, fmt.Errorf("no dated USDA active rental projects workbook")
	}
	return newest, nil
}
func (c Client) Fetch(ctx context.Context, r Release) (Snapshot, error) {
	b, e := c.bytes(ctx, r.URL, 20<<20)
	if e != nil {
		return Snapshot{}, e
	}
	return parse(b, r)
}
func parse(b []byte, r Release) (Snapshot, error) {
	s := Snapshot{Release: r, Counts: map[string]int{}}
	f, e := excelize.OpenReader(bytes.NewReader(b), excelize.Options{UnzipSizeLimit: 128 << 20, UnzipXMLSizeLimit: 32 << 20})
	if e != nil {
		return s, e
	}
	defer f.Close()
	rows, e := f.Rows(sheet)
	if e != nil {
		return s, e
	}
	defer rows.Close()
	if !rows.Next() {
		return s, fmt.Errorf("missing USDA header")
	}
	header, e := rows.Columns()
	if e != nil {
		return s, e
	}
	cols := map[string]int{}
	for i, h := range header {
		if _, ok := cols[h]; ok {
			return s, fmt.Errorf("duplicate workbook header")
		}
		cols[h] = i
	}
	for _, k := range required {
		if _, ok := cols[k]; !ok {
			return s, fmt.Errorf("missing workbook column %s", k)
		}
	}
	excelDate := int(r.Date.Sub(time.Date(1899, 12, 30, 0, 0, 0, 0, time.UTC)).Hours() / 24)
	seen := map[string]Record{}
	conflicts := map[string]bool{}
	for rows.Next() {
		vals, e := rows.Columns(excelize.Options{RawCellValue: true})
		if e != nil {
			return s, e
		}
		if len(vals) == 0 {
			continue
		}
		get := func(k string) string {
			idx := cols[k]
			if idx >= len(vals) {
				return ""
			}
			return strings.Join(strings.Fields(vals[idx]), " ")
		}
		date, err := strconv.ParseFloat(get("Report Date"), 64)
		if err != nil || date != float64(excelDate) {
			return s, fmt.Errorf("incorrect USDA project report date at row %d", s.Total+2)
		}
		s.Total++
		if s.Total > 100000 {
			return s, fmt.Errorf("USDA project count exceeds limit")
		}
		state := get("State_Abbreviation")
		if len(state) != 2 || !strings.Contains(states, " "+state+" ") {
			continue
		}
		s.Counts[state]++
		id := get("Project_Mfis_Id_Key")
		if !projectID.MatchString(id) {
			return s, fmt.Errorf("invalid USDA project ID at row %d", s.Total+1)
		}
		rec, ok := entry(get, state, id)
		if !ok {
			conflicts[id] = true
			continue
		}
		if prior, exists := seen[id]; exists {
			if !equal(prior, rec) {
				conflicts[id] = true
			}
			continue
		}
		seen[id] = rec
	}
	if e := rows.Error(); e != nil {
		return s, e
	}
	for id, rec := range seen {
		if !conflicts[id] {
			s.Records = append(s.Records, rec)
		}
	}
	if len(s.Records) == 0 {
		return s, fmt.Errorf("USDA worksheet has no eligible active rental projects")
	}
	return s, nil
}
func equal(a, b Record) bool {
	eq := func(x, y *float64) bool { return x == nil && y == nil || x != nil && y != nil && *x == *y }
	sameVacancies := a.VacantUnits == nil && b.VacantUnits == nil || a.VacantUnits != nil && b.VacantUnits != nil && *a.VacantUnits == *b.VacantUnits
	return a.ID == b.ID && a.State == b.State && a.Address == b.Address && a.City == b.City && a.ZIP == b.ZIP && a.Manager == b.Manager && eq(a.Lat, b.Lat) && eq(a.Lon, b.Lon) &&
		a.ProjectName == b.ProjectName && a.TotalUnits == b.TotalUnits && sameVacancies && slices.Equal(a.Mix, b.Mix)
}

// A project's bedroom mix describes all units. The workbook provides no
// bedroom breakdown for vacancies, and some totals exceed the known mix.
func projectMix(get func(string) string, size int) []BedroomGroup {
	mix := []BedroomGroup{}
	remaining := size
	for i, key := range bedroomColumns {
		raw := get(key)
		if raw == "" {
			continue
		}
		units, e := strconv.Atoi(raw)
		if e != nil || units < 0 || units > remaining {
			return []BedroomGroup{}
		}
		if units > 0 {
			mix = append(mix, BedroomGroup{i + 1, units})
			remaining -= units
		}
	}
	return mix
}
func entry(get func(string) string, state, id string) (Record, bool) {
	a := get("Main_Address_Line1")
	z := postal.FindStringSubmatch(get("Zip_Code"))
	size, e := strconv.Atoi(get("Project_Size"))
	city := get("City")
	if size < 1 || e != nil || len(z) == 0 || z[1] == "00000" || city == "" || get("Main_Address_Line2") != "" || get("Main_Address_Line3") != "" || !street.MatchString(a) || postalBox.MatchString(a) {
		return Record{}, false
	}
	v := Record{ID: id, Address: a, State: state, ZIP: z[1], City: city, ProjectName: get("Project_Name"), TotalUnits: size, Mix: projectMix(get, size)}
	if vacant, err := strconv.Atoi(get("Vacant_Units")); err == nil && vacant >= 0 && vacant <= size {
		v.VacantUnits = &vacant
	}
	lat, e := strconv.ParseFloat(get("Latitude"), 64)
	lon, e2 := strconv.ParseFloat(get("Longitude"), 64)
	if e == nil && e2 == nil && lat >= 18 && lat <= 72 && (lon >= -180 && lon <= -65 || state == "AK" && lon >= 170 && lon <= 180) {
		v.Lat = &lat
		v.Lon = &lon
	}
	name := get("Management_Name")
	upper := strings.ToUpper(name)
	if strings.IndexFunc(name, unicode.IsLetter) < 0 || upper == "UNKNOWN" || upper == "N/A" || upper == "OWNER MANAGED" || upper == "SELF MANAGED" || upper == "NONE" || upper == "TBD" {
		return v, true
	}
	v.Manager = name
	v.Identity = fmt.Sprintf("usda-rd:project-manager:%s:%x", id, sha256.Sum256([]byte(upper)))
	v.Kind = "management agent"
	words := " " + strings.ReplaceAll(upper, ".", "") + " "
	switch {
	case strings.Contains(words, " LLC "):
		v.Kind = "LLC"
	case strings.Contains(words, " INC ") || strings.Contains(words, " CORP ") || strings.Contains(words, " CORPORATION "):
		v.Kind = "corporation"
	case strings.Contains(words, " MANAGEMENT COMPANY ") || strings.Contains(words, " MANAGEMENT GROUP "):
		v.Kind = "management organization"
	}
	return v, true
}
