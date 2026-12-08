// Package municipal imports Minneapolis rental inspection observations at documented property addresses.
package municipal

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const Layer = "https://services.arcgis.com/afSMGVsC7QlRK1kZ/arcgis/rest/services/CaseViolations/FeatureServer/0"
const Item = "https://www.arcgis.com/home/item.html?id=96f3ea4697a64e0abaa2f33853048e0b"
const Fields = "OBJECTID,Display,Violation_Case_ID,Violation_Code,Case_Type,Case_Group,Status_Violation,Status_Violation_Case,Processed_Date,Resolved_Date"
const maxRows = 20000

var codeFormat = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)
var statusFormat = regexp.MustCompile(`^[A-Za-z][A-Za-z -]{0,24}$`)

type Window struct{ Start, End time.Time }

func NewWindow(start, end string) (Window, error) {
	a, e := time.Parse(time.DateOnly, start)
	if e != nil {
		return Window{}, e
	}
	b, e := time.Parse(time.DateOnly, end)
	if e != nil {
		return Window{}, e
	}
	if !b.After(a) || b.Sub(a) > 31*24*time.Hour {
		return Window{}, fmt.Errorf("use a 1 to 31 day half-open UTC window")
	}
	return Window{a, b}, nil
}

type Observation struct {
	ID, Address, Code, Status, CaseStatus, Processed string
	Case                                             int64
	Resolved                                         *string
}
type Result struct{ Fetched, Excluded, Conflicts, Duplicates, Unmatched, Ambiguous, Imported int }
type Snapshot struct {
	Total        int
	Observations []Observation
	Result       Result
	Modified     time.Time
	Window       Window
}
type row struct {
	Object     int64  `json:"OBJECTID"`
	Address    string `json:"Display"`
	Case       int64  `json:"Violation_Case_ID"`
	Code       string `json:"Violation_Code"`
	CaseType   string `json:"Case_Type"`
	Group      string `json:"Case_Group"`
	Status     string `json:"Status_Violation"`
	CaseStatus string `json:"Status_Violation_Case"`
	Processed  *int64 `json:"Processed_Date"`
	Resolved   *int64 `json:"Resolved_Date"`
}

func normalizedAddress(v string) string { return strings.ToUpper(strings.Join(strings.Fields(v), " ")) }
func normalize(r row, w Window) (Observation, bool) {
	address := normalizedAddress(r.Address)
	code := strings.TrimSpace(r.Code)
	status := strings.TrimSpace(r.Status)
	caseStatus := strings.TrimSpace(r.CaseStatus)
	if r.CaseType != "HIS" || r.Group != "HISRENTAL" || r.Case < 1 || address == "" || r.Processed == nil || !codeFormat.MatchString(code) || status != "" && !statusFormat.MatchString(status) || caseStatus != "" && !statusFormat.MatchString(caseStatus) {
		return Observation{}, false
	}
	d := time.UnixMilli(*r.Processed).UTC()
	if d.Before(w.Start) || !d.Before(w.End) {
		return Observation{}, false
	}
	obs := Observation{Address: address, Case: r.Case, Code: code, Status: status, CaseStatus: caseStatus, Processed: d.Format(time.DateOnly)}
	if r.Resolved != nil {
		date := time.UnixMilli(*r.Resolved).UTC().Format(time.DateOnly)
		obs.Resolved = &date
	}
	key := fmt.Sprintf("%d|%s|%d|%s", r.Case, code, *r.Processed, address)
	obs.ID = fmt.Sprintf("%x", sha256.Sum256([]byte(key)))
	return obs, true
}
func sameStatus(a, b Observation) bool {
	return a.Status == b.Status && a.CaseStatus == b.CaseStatus && (a.Resolved == nil && b.Resolved == nil || a.Resolved != nil && b.Resolved != nil && *a.Resolved == *b.Resolved)
}

type arcError struct {
	Code    int
	Message string
}

func get(ctx context.Context, h *http.Client, endpoint string, q url.Values, target any) error {
	req, e := http.NewRequestWithContext(ctx, "GET", endpoint+"?"+q.Encode(), nil)
	if e != nil {
		return e
	}
	req.Header.Set("User-Agent", "LandlordAtlas/1.0 municipal import")
	res, e := h.Do(req)
	if e != nil {
		return e
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("publisher HTTP %d", res.StatusCode)
	}
	return json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(target)
}
func modified(ctx context.Context, h *http.Client, layer string) (time.Time, error) {
	var meta struct {
		EditingInfo   struct{ DataLastEditDate int64 }
		Error         *arcError
		ServiceItemID string
	}
	if e := get(ctx, h, layer, url.Values{"f": {"json"}}, &meta); e != nil {
		return time.Time{}, e
	}
	if meta.Error != nil || meta.EditingInfo.DataLastEditDate < 1 || meta.ServiceItemID != "96f3ea4697a64e0abaa2f33853048e0b" {
		return time.Time{}, fmt.Errorf("unexpected Minneapolis layer metadata")
	}
	return time.UnixMilli(meta.EditingInfo.DataLastEditDate).UTC(), nil
}

// Fetch reads complete bounded pages and refuses a changing publisher snapshot.
func Fetch(ctx context.Context, h *http.Client, layer string, w Window) (Snapshot, error) {
	version, e := modified(ctx, h, layer)
	if e != nil {
		return Snapshot{}, e
	}
	out := Snapshot{Modified: version, Window: w}
	rows := map[string]Observation{}
	conflict := map[string]bool{}
	cursor := int64(0)
	for {
		where := fmt.Sprintf("Case_Type='HIS' AND Case_Group='HISRENTAL' AND Processed_Date >= DATE '%s' AND Processed_Date < DATE '%s' AND OBJECTID > %d", w.Start.Format(time.DateOnly), w.End.Format(time.DateOnly), cursor)
		q := url.Values{"f": {"json"}, "where": {where}, "outFields": {Fields}, "returnGeometry": {"false"}, "orderByFields": {"OBJECTID ASC"}, "resultRecordCount": {"400"}}
		var page struct {
			Features              *[]struct{ Attributes row }
			ExceededTransferLimit bool
			Error                 *arcError
		}
		if e = get(ctx, h, layer+"/query", q, &page); e != nil {
			return Snapshot{}, e
		}
		if page.Error != nil {
			return Snapshot{}, fmt.Errorf("publisher query error %d", page.Error.Code)
		}
		if page.Features == nil || len(*page.Features) > 400 || len(*page.Features) == 0 && page.ExceededTransferLimit {
			return Snapshot{}, fmt.Errorf("invalid publisher page")
		}
		out.Result.Fetched += len(*page.Features)
		if out.Result.Fetched > maxRows {
			return Snapshot{}, fmt.Errorf("more than %d source rows; shorten the date range", maxRows)
		}
		for _, f := range *page.Features {
			r := f.Attributes
			if r.Object <= cursor {
				return Snapshot{}, fmt.Errorf("publisher cursor did not advance")
			}
			cursor = r.Object
			v, ok := normalize(r, w)
			if !ok {
				out.Result.Excluded++
				continue
			}
			if conflict[v.ID] {
				continue
			}
			prior, ok := rows[v.ID]
			if ok {
				if sameStatus(prior, v) {
					out.Result.Duplicates++
				} else {
					delete(rows, v.ID)
					conflict[v.ID] = true
					out.Result.Conflicts++
				}
				continue
			}
			rows[v.ID] = v
		}
		if !page.ExceededTransferLimit && len(*page.Features) < 400 {
			break
		}
		select {
		case <-ctx.Done():
			return Snapshot{}, ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
	}
	var latest struct {
		Count *int
		Error *arcError
	}
	if e = get(ctx, h, layer+"/query", url.Values{"f": {"json"}, "where": {"Case_Type='HIS' AND Case_Group='HISRENTAL'"}, "returnCountOnly": {"true"}}, &latest); e != nil {
		return Snapshot{}, e
	}
	if latest.Error != nil || latest.Count == nil || *latest.Count < out.Result.Fetched {
		return Snapshot{}, fmt.Errorf("invalid publisher coverage count")
	}
	out.Total = *latest.Count
	end, e := modified(ctx, h, layer)
	if e != nil {
		return Snapshot{}, e
	}
	if !end.Equal(version) {
		return Snapshot{}, fmt.Errorf("publisher changed during import; retry the window")
	}
	for _, v := range rows {
		out.Observations = append(out.Observations, v)
	}
	return out, nil
}
