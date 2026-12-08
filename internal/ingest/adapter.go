package ingest

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/Salanuh77/landlord-atlas/registry"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Record struct {
	External, Property, Identity, Name, Address, City, State, Zip, Role, Kind string
	Lat, Lon                                                                  *float64
	Registration, Expires                                                     string
}
type Page struct {
	Rows   []Record
	Cursor int64
	Done   bool
}
type Client struct {
	HTTP *http.Client
	slot chan struct{}
	tick *time.Ticker
}

func NewClient() *Client {
	return &Client{HTTP: &http.Client{Timeout: 45 * time.Second, Transport: &http.Transport{MaxIdleConns: 8, MaxConnsPerHost: 3, IdleConnTimeout: 90 * time.Second, Proxy: http.ProxyFromEnvironment}}, slot: make(chan struct{}, 3), tick: time.NewTicker(250 * time.Millisecond)}
}
func (c *Client) Close() { c.tick.Stop(); c.HTTP.CloseIdleConnections() }
func (c *Client) get(ctx context.Context, u string, headers http.Header) (*http.Response, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-c.tick.C:
	}
	req, e := http.NewRequestWithContext(ctx, "GET", u, nil)
	if e != nil {
		return nil, e
	}
	req.Header = headers.Clone()
	if req.Header == nil {
		req.Header = make(http.Header)
	}
	req.Header.Set("User-Agent", "LandlordAtlas/1.0 (HUD public data directory)")
	return c.HTTP.Do(req)
}
func clean(v any) string {
	if v == nil {
		return ""
	}
	return strings.Join(strings.Fields(fmt.Sprint(v)), " ")
}
func coordinate(v any, limit float64) *float64 {
	f, e := strconv.ParseFloat(clean(v), 64)
	if e != nil || !(f >= -limit && f <= limit) {
		return nil
	}
	return &f
}
func normalize(s registry.Source, a map[string]any) (Record, bool) {
	f := s.Definition
	mapping := f.Fields
	if len(mapping) == 0 {
		mapping = map[string]string{"address": "STD_ADDR", "city": "STD_CITY", "state": "STD_ST", "zip": "STD_ZIP5", "latitude": "LAT", "longitude": "LON"}
	}
	r := Record{External: clean(a[f.External]), Address: clean(a[mapping["address"]]), City: clean(a[mapping["city"]]), State: clean(a[mapping["state"]]), Zip: clean(a[mapping["zip"]]), Role: f.Role, Kind: f.Kind, Name: clean(a[f.Entity]), Lat: coordinate(a[mapping["latitude"]], 90), Lon: coordinate(a[mapping["longitude"]], 180)}
	if f.Scope != "" {
		r.State = f.Scope
		r.City = f.City
	}
	if f.ID == "public-buildings" {
		development, number := clean(a["DEVELOPMENT_CODE"]), clean(a["BUILDING_NUMBER"])
		if development == "" || number == "" {
			return r, false
		}
		r.External = development + ":" + number + ":" + strings.ToUpper(r.Address)
	}
	if field := mapping["registration_expires"]; field != "" {
		r.Registration = r.External
		raw := clean(a[field])
		if len(raw) >= 10 {
			if date, e := time.Parse(time.DateOnly, raw[:10]); e == nil {
				r.Expires = date.Format(time.DateOnly)
			}
		}
	}
	if f.Role == "owner" {
		name := " " + strings.ToUpper(strings.ReplaceAll(r.Name, ".", "")) + " "
		if strings.Contains(name, " LLC ") {
			r.Kind = "LLC"
		} else if strings.Contains(name, " INC ") || strings.Contains(name, " CORP ") {
			r.Kind = "corporation"
		}
	}

	if r.External == "" || r.Address == "" || r.State != s.State {
		return r, false
	}
	r.Property = f.Namespace + ":" + r.External
	if r.Lat == nil || r.Lon == nil || (*r.Lat == 0 && *r.Lon == 0) {
		r.Lat = nil
		r.Lon = nil
	}
	if id := clean(a[f.Identifier]); f.Identifier != "" && id != "" {
		r.Identity = "hud-authority:" + id
	} else if f.Entity != "" && r.Name != "" {
		r.Identity = r.Property + ":" + strings.ToLower(r.Name)
	}
	if r.Name == "" || strings.EqualFold(r.Name, "unknown") || strings.EqualFold(r.Name, "N/A") {
		r.Identity = ""
		r.Name = ""
	}
	return r, true
}
func (r Record) Hash() string { b, _ := json.Marshal(r); return fmt.Sprintf("%x", sha256.Sum256(b)) }
func (c *Client) Fetch(ctx context.Context, s registry.Source, after int64) (Page, error) {
	var result http.Header
	return c.fetch(ctx, s, after, nil, &result)
}

var errUnchanged = errors.New("publisher representation unchanged")

func (c *Client) fetch(ctx context.Context, s registry.Source, after int64, headers http.Header, result *http.Header) (Page, error) {
	select {
	case c.slot <- struct{}{}:
		defer func() { <-c.slot }()
	case <-ctx.Done():
		return Page{}, ctx.Err()
	}
	f := s.Definition
	fields := []string{"OBJECTID", f.External}
	if len(f.Fields) == 0 {
		fields = append(fields, "STD_ADDR", "STD_CITY", "STD_ST", "STD_ZIP5", "LAT", "LON")
	} else {
		for _, field := range f.Fields {
			fields = append(fields, field)
		}
	}
	for _, v := range []string{f.Entity, f.Identifier} {
		if v != "" {
			fields = append(fields, v)
		}
	}
	if f.ID == "public-buildings" {
		fields = append(fields, "DEVELOPMENT_CODE", "BUILDING_NUMBER")
	}
	sort.Strings(fields)
	args := url.Values{"f": {"json"}, "where": {fmt.Sprintf("(%s) AND OBJECTID > %d", s.Where, after)}, "orderByFields": {"OBJECTID ASC"}, "outFields": {strings.Join(fields, ",")}, "returnGeometry": {"false"}, "resultRecordCount": {"500"}}
	resp, e := c.get(ctx, f.URL+"/query?"+args.Encode(), headers)
	if e != nil {
		return Page{}, e
	}
	defer resp.Body.Close()
	*result = resp.Header
	if resp.StatusCode == 304 {
		return Page{}, errUnchanged
	}
	if resp.StatusCode != 200 {
		return Page{}, fmt.Errorf("publisher HTTP %d", resp.StatusCode)
	}
	var payload struct {
		Features *[]struct{ Attributes map[string]any }
		Error    *struct {
			Code    int
			Message string
		}
		ExceededTransferLimit bool
	}
	dec := json.NewDecoder(io.LimitReader(resp.Body, 4<<20))
	dec.UseNumber()
	if e = dec.Decode(&payload); e != nil {
		return Page{}, e
	}
	if payload.Error != nil {
		return Page{}, fmt.Errorf("publisher %d: %s", payload.Error.Code, payload.Error.Message)
	}
	if payload.Features == nil {
		return Page{}, fmt.Errorf("missing features")
	}
	page := Page{Cursor: after, Done: !payload.ExceededTransferLimit && len(*payload.Features) < 500}
	seen := map[string]string{}
	for _, v := range *payload.Features {
		id, e := strconv.ParseInt(clean(v.Attributes["OBJECTID"]), 10, 64)
		if e != nil || id <= page.Cursor {
			return Page{}, fmt.Errorf("publisher cursor did not advance")
		}
		page.Cursor = id
		if r, ok := normalize(s, v.Attributes); ok {
			hash := r.Hash()
			if old, exists := seen[r.External]; exists {
				if old != hash {
					return Page{}, fmt.Errorf("conflicting publisher identifier %q", r.External)
				}
				continue
			}
			seen[r.External] = hash
			page.Rows = append(page.Rows, r)
		}
	}
	if !page.Done && page.Cursor == after {
		return Page{}, fmt.Errorf("empty continuation")
	}
	return page, nil
}
