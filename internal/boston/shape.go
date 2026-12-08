package boston

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
)

// Shapes returns city parcel geometry only when the same vintage and exact parcel ID are available.
func (c Client) Shapes(ctx context.Context, s *Snapshot) error {
	base := fmt.Sprintf("%s/FY%02d_Parcels_Detailed/MapServer/0/query", c.GIS, s.Release.Year%100)
	where := "LUC IN ('111','112','113','114','120','125','126','127') AND OWN_OCC='N'"
	var count struct {
		Count *int `json:"count"`
	}
	if e := c.get(ctx, base, url.Values{"f": {"json"}, "where": {where}, "returnCountOnly": {"true"}}, &count); e != nil {
		return e
	}
	if count.Count == nil || *count.Count < 1 || *count.Count > 100000 {
		return fmt.Errorf("unavailable Boston parcel geometry count")
	}
	shapes := map[string]string{}
	last := 0
	total := 0
	for total < *count.Count {
		var page struct {
			Type     string
			Features []struct {
				Properties struct {
					OID int    `json:"OBJECTID"`
					PID string `json:"PID"`
				}
				Geometry json.RawMessage
			}
		}
		vals := url.Values{"f": {"geojson"}, "where": {where + " AND OBJECTID>" + strconv.Itoa(last)}, "outFields": {"OBJECTID,PID"}, "returnGeometry": {"true"}, "outSR": {"4326"}, "geometryPrecision": {"6"}, "resultRecordCount": {"300"}, "orderByFields": {"OBJECTID ASC"}}
		if e := c.get(ctx, base, vals, &page); e != nil {
			return e
		}
		if page.Type != "FeatureCollection" || len(page.Features) == 0 {
			return fmt.Errorf("incomplete Boston parcel geometry page")
		}
		for _, f := range page.Features {
			p := f.Properties
			if p.OID <= last {
				return fmt.Errorf("unordered parcel geometry page")
			}
			last = p.OID
			if _, known := shapes[p.PID]; known {
				shapes[p.PID] = ""
				continue
			}
			var g struct{ Type string }
			if json.Unmarshal(f.Geometry, &g) == nil && (g.Type == "Polygon" || g.Type == "MultiPolygon") {
				shapes[p.PID] = string(f.Geometry)
			}
		}
		total += len(page.Features)
	}
	if total != *count.Count {
		return fmt.Errorf("parcel geometry count changed")
	}
	for i := range s.Records {
		s.Records[i].Shape = shapes[s.Records[i].PID]
	}
	return nil
}
