package boston

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

const SourceID = "MA/boston-assessed-apartments"
const Catalog = "https://data.boston.gov/api/3/action"
const PackageURL = "https://data.boston.gov/dataset/property-assessment"
const Terms = "https://opendatacommons.org/licenses/pddl/1-0/"
const parcelRoot = "https://gis.bostonplans.org/hosting/rest/services"
const fields = "_id,PID,ST_NUM,ST_ALPHA,ST_NUM2,ST_NAME,UNIT_NUM,CITY,ZIP_CODE,LUC,LU,OWN_OCC,OWNER"
const filters = `{"OWN_OCC":"N","LU":["A","R4"],"LUC":["111","112","113","114","120","125","126","127"]}`

var ids = regexp.MustCompile(`^[0-9]{10}$`)
var zips = regexp.MustCompile(`^02[0-9]{3}$`)
var house = regexp.MustCompile(`^[1-9][0-9]{0,4}$`)
var resourcePath = regexp.MustCompile(`(?i)/fy(20[0-9]{2})[-_]property[-_]assessment[-_]data[^/]*\.csv$`)
var uuid = regexp.MustCompile(`^[a-f0-9-]{36}$`)
var codes = []string{"111", "112", "113", "114", "120", "125", "126", "127"}

type Client struct {
	HTTP      *http.Client
	CKAN, GIS string
}

func Official() Client { return Client{&http.Client{Timeout: 45 * time.Second}, Catalog, parcelRoot} }

type Release struct {
	ID       string
	Year     int
	Modified time.Time
}
type parcel struct {
	ID        string `json:"PID"`
	Number    string `json:"ST_NUM"`
	Alpha     string `json:"ST_ALPHA"`
	End       string `json:"ST_NUM2"`
	Street    string `json:"ST_NAME"`
	Unit      string `json:"UNIT_NUM"`
	City      string `json:"CITY"`
	ZIP       string `json:"ZIP_CODE"`
	Code      string `json:"LUC"`
	Use       string `json:"LU"`
	Occupancy string `json:"OWN_OCC"`
	Owner     string `json:"OWNER"`
	Row       int    `json:"_id"`
}
type Record struct{ PID, Address, City, ZIP, Owner, OwnerKey, Shape string }
type Snapshot struct {
	Release Release
	Total   int
	Records []Record
}

func (c Client) get(ctx context.Context, base string, q url.Values, dst any) error {
	req, e := http.NewRequestWithContext(ctx, http.MethodGet, base+"?"+q.Encode(), nil)
	if e != nil {
		return e
	}
	req.Header.Set("User-Agent", "RentSay public source importer (+https://rentsay.com)")
	res, e := c.HTTP.Do(req)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("publisher HTTP %d", res.StatusCode)
	}
	b, e := io.ReadAll(io.LimitReader(res.Body, (12<<20)+1))
	if e != nil {
		return e
	}
	if len(b) > 12<<20 {
		return fmt.Errorf("publisher page exceeds size limit")
	}
	return json.Unmarshal(b, dst)
}
func (c Client) Release(ctx context.Context) (Release, error) {
	var d struct {
		Success bool
		Result  struct {
			License   string `json:"license_id"`
			Resources []struct {
				ID, Format, URL string
				Active          bool   `json:"datastore_active"`
				Modified        string `json:"last_modified"`
			}
		}
	}
	if e := c.get(ctx, c.CKAN+"/package_show", url.Values{"id": {"property-assessment"}}, &d); e != nil {
		return Release{}, e
	}
	if !d.Success || d.Result.License != "odc-pddl" {
		return Release{}, fmt.Errorf("missing Boston PDDL assessment catalog")
	}
	var best Release
	for _, r := range d.Result.Resources {
		u, e := url.Parse(r.URL)
		if e != nil || u.Host != "data.boston.gov" {
			continue
		}
		m := resourcePath.FindStringSubmatch(u.Path)
		if m == nil || r.Format != "CSV" {
			continue
		}
		year, _ := strconv.Atoi(m[1])
		if year <= best.Year {
			continue
		}
		mod, e := time.Parse("2006-01-02T15:04:05", r.Modified)
		if e != nil || !r.Active || !uuid.MatchString(r.ID) {
			return Release{}, fmt.Errorf("invalid assessment resource FY%d", year)
		}
		best = Release{r.ID, year, mod}
	}
	if best.Year == 0 {
		return best, fmt.Errorf("no assessment data release")
	}
	return best, nil
}
func (p parcel) record() (Record, bool) {
	if !ids.MatchString(p.ID) || !zips.MatchString(p.ZIP) || !slices.Contains(codes, p.Code) || p.Occupancy != "N" || (p.Use != "A" && p.Use != "R4") || !house.MatchString(p.Number) || p.Street == "" || p.City == "" || p.Unit != "" {
		return Record{}, false
	}
	number := p.Number
	if p.Alpha != "" {
		// The roll also puts alternate numbering and fractional addresses in ST_ALPHA.
		if len(p.Alpha) != 1 || p.Alpha[0] < 'A' || p.Alpha[0] > 'Z' || p.End != "" {
			return Record{}, false
		}
		number += p.Alpha
	}
	if p.End != "" && p.End != p.Number {
		if !house.MatchString(p.End) {
			return Record{}, false
		}
		a, _ := strconv.Atoi(p.Number)
		z, _ := strconv.Atoi(p.End)
		if z < a {
			return Record{}, false
		}
		number += "-" + p.End
	}
	owner := strings.Join(strings.Fields(p.Owner), " ")
	key := ""
	if strings.IndexFunc(owner, unicode.IsLetter) >= 0 && !slices.Contains([]string{"UNKNOWN", "N/A", "OWNER OF RECORD", "REDACTED", "NOT AVAILABLE", "UNAVAILABLE", "CURRENT OWNER", "NONE"}, strings.ToUpper(owner)) {
		h := sha256.Sum256([]byte(strings.ToUpper(owner)))
		key = fmt.Sprintf("boston:parcel-owner:%s:%x", p.ID, h[:])
	} else {
		owner = ""
	}
	return Record{PID: p.ID, Address: number + " " + strings.Join(strings.Fields(p.Street), " "), City: strings.TrimSpace(p.City), ZIP: p.ZIP, Owner: owner, OwnerKey: key}, true
}
func (c Client) Fetch(ctx context.Context, r Release) (Snapshot, error) {
	s := Snapshot{Release: r}
	seen := map[string]bool{}
	last := 0
	for offset := 0; ; {
		var d struct {
			Success bool
			Result  struct {
				Total   int
				Records []parcel
			}
		}
		q := url.Values{"resource_id": {r.ID}, "fields": {fields}, "sort": {"_id asc"}, "filters": {filters}, "offset": {strconv.Itoa(offset)}, "limit": {"1000"}}
		if e := c.get(ctx, c.CKAN+"/datastore_search", q, &d); e != nil {
			return s, e
		}
		if !d.Success || d.Result.Total < 1 || d.Result.Total > 100000 || offset > 0 && s.Total != d.Result.Total || len(d.Result.Records) == 0 {
			return s, fmt.Errorf("incomplete Boston assessment page at %d", offset)
		}
		s.Total = d.Result.Total
		for _, p := range d.Result.Records {
			if p.Row <= last || seen[p.ID] {
				return s, fmt.Errorf("duplicate or unordered Boston assessment row")
			}
			last = p.Row
			seen[p.ID] = true
			if x, ok := p.record(); ok {
				s.Records = append(s.Records, x)
			}
		}
		offset += len(d.Result.Records)
		if offset == s.Total {
			break
		}
		if offset > s.Total {
			return s, fmt.Errorf("extra Boston assessment rows")
		}
	}
	if len(s.Records) == 0 {
		return s, fmt.Errorf("no eligible assessment addresses")
	}
	return s, nil
}
