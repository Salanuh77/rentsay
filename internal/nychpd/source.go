// Package nychpd imports NYC rental registrations and their explicitly typed owners.
package nychpd

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"

	"golang.org/x/sync/errgroup"
)

const PublicHost = "https://data.cityofnewyork.us"
const contacts = "feu5-w2e2"
const registrations = "tesw-yqqr"
const contactFields = "registrationcontactid,registrationid,type,firstname,middleinitial,lastname"
const corporateFields = "registrationcontactid,registrationid,type,corporationname"
const registrationFields = "registrationid,buildingid,boro,boroid,block,lot,housenumber,streetname,zip,lastregistrationdate,registrationenddate"

type Client struct {
	Base string
	HTTP *http.Client
}

type record struct {
	Contact      string `json:"registrationcontactid"`
	Registration string `json:"registrationid"`
	Building     string `json:"buildingid"`
	Type         string `json:"type"`
	Corporation  string `json:"corporationname"`
	First        string `json:"firstname"`
	Middle       string `json:"middleinitial"`
	Last         string `json:"lastname"`
	Borough      string `json:"boro"`
	BoroughID    string `json:"boroid"`
	Block        string `json:"block"`
	Lot          string `json:"lot"`
	Number       string `json:"housenumber"`
	Street       string `json:"streetname"`
	ZIP          string `json:"zip"`
	Start        string `json:"lastregistrationdate"`
	End          string `json:"registrationenddate"`
}

type Entry struct {
	Key, External, Building, Name, Kind, Address, City, ZIP, Start, End string
	BBL                                                                 *int64
}
type Snapshot struct {
	Modified time.Time
	Total    int
	Entries  []Entry
}

func (c Client) get(ctx context.Context, path string, q url.Values, dest any) error {
	return c.read(ctx, path, q, func(r io.Reader) error { return json.NewDecoder(r).Decode(dest) })
}

func (c Client) read(ctx context.Context, path string, q url.Values, decode func(io.Reader) error) error {
	endpoint := c.Base + path
	if len(q) > 0 {
		endpoint += "?" + q.Encode()
	}
	var last error
	for attempt := 0; attempt < 5; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(1<<attempt) * time.Second):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", "RentSay property registry (+https://github.com/Salanuh77/landlord-atlas)")
		resp, err := c.HTTP.Do(req)
		if err != nil {
			last = err
			continue
		}
		if resp.StatusCode != 200 {
			resp.Body.Close()
			last = fmt.Errorf("NYC Open Data %s returned HTTP %d", path, resp.StatusCode)
			if resp.StatusCode != 429 && resp.StatusCode < 500 {
				return last
			}
			continue
		}
		err = decode(io.LimitReader(resp.Body, 64<<20))
		resp.Body.Close()
		if err == nil {
			return nil
		}
		last = err
	}
	return last
}

func (c Client) version(ctx context.Context, asset string) (int64, error) {
	var meta struct {
		Results []struct {
			Resource struct {
				ID     string    `json:"id"`
				Update time.Time `json:"data_updated_at"`
			} `json:"resource"`
		} `json:"results"`
	}
	// The catalog version endpoint contains dataset metadata without sampled contact rows.
	if err := c.get(ctx, "/api/catalog/v1", url.Values{"ids": {asset}, "search_context": {"data.cityofnewyork.us"}}, &meta); err != nil {
		return 0, err
	}
	if len(meta.Results) != 1 || meta.Results[0].Resource.ID != asset || meta.Results[0].Resource.Update.IsZero() {
		return 0, fmt.Errorf("invalid NYC dataset metadata %s", asset)
	}
	return meta.Results[0].Resource.Update.Unix(), nil
}

func (c Client) records(ctx context.Context, asset, fields, where, key string) ([]record, int64, error) {
	version, err := c.version(ctx, asset)
	if err != nil {
		return nil, 0, err
	}
	var count []struct {
		N string `json:"n"`
	}
	path := "/resource/" + asset + ".json"
	if err = c.get(ctx, path, url.Values{"$select": {"count(*) as n"}, "$where": {where}}, &count); err != nil {
		return nil, 0, err
	}
	if len(count) != 1 {
		return nil, 0, fmt.Errorf("missing count from %s", asset)
	}
	expected, err := strconv.Atoi(count[0].N)
	if err != nil || expected <= 0 {
		return nil, 0, fmt.Errorf("unexpected source total from %s", asset)
	}
	result := make([]record, 0, expected)
	for len(result) < expected {
		const size = 25000
		// HPD reuses some published registration/contact IDs. The platform row ID
		// provides a deterministic final sort within a version-checked snapshot.
		q := url.Values{"$select": {fields}, "$where": {where}, "$order": {key + ",:id"}, "$limit": {strconv.Itoa(size)}, "$offset": {strconv.Itoa(len(result))}}
		var page []record
		if err = c.get(ctx, path, q, &page); err != nil {
			return nil, 0, err
		}
		if len(page) == 0 {
			return nil, 0, fmt.Errorf("incomplete snapshot of %s", asset)
		}
		result = append(result, page...)
	}
	end, err := c.version(ctx, asset)
	if err != nil {
		return nil, 0, err
	}
	if end != version || len(result) != expected {
		return nil, 0, fmt.Errorf("publisher changed %s during import", asset)
	}
	return result, version, nil
}

func clean(raw string) string { return strings.Join(strings.Fields(raw), " ") }
func parcelID(b record) *int64 {
	boro, e1 := strconv.ParseInt(b.BoroughID, 10, 64)
	block, e2 := strconv.ParseInt(b.Block, 10, 64)
	lot, e3 := strconv.ParseInt(b.Lot, 10, 64)
	if e1 != nil || e2 != nil || e3 != nil || boro < 1 || boro > 5 || block < 1 || block > 99999 || lot < 1 || lot > 9999 {
		return nil
	}
	n := boro*1000000000 + block*10000 + lot
	return &n
}
func combine(c, b record, day string, scope ownerScope) (Entry, bool) {
	city := map[string]string{"MANHATTAN": "New York", "BRONX": "Bronx", "BROOKLYN": "Brooklyn", "QUEENS": "Queens", "STATEN ISLAND": "Staten Island"}[strings.ToUpper(clean(b.Borough))]
	if c.Type != scope.role || c.Registration == "" || c.Registration != b.Registration || clean(b.Number) == "" || clean(b.Street) == "" || city == "" || len(b.Start) < 10 || len(b.End) < 10 {
		return Entry{}, false
	}
	for _, id := range []string{c.Contact, c.Registration, b.Building} {
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil || n <= 0 {
			return Entry{}, false
		}
	}
	start, end := b.Start[:10], b.End[:10]
	if _, err := time.Parse(time.DateOnly, start); err != nil {
		return Entry{}, false
	}
	if _, err := time.Parse(time.DateOnly, end); err != nil || start > day || end < day {
		return Entry{}, false
	}
	var name, kind, prefix string
	if scope.role == "CorporateOwner" {
		name, kind, prefix = clean(c.Corporation), "recorded owner", "nyc-hpd:company:"
		if name == "" {
			return Entry{}, false
		}
		legalName := strings.ReplaceAll(strings.ToUpper(name), ".", "")
		switch {
		case strings.HasSuffix(legalName, " LLC"), strings.HasSuffix(legalName, " LIMITED LIABILITY COMPANY"):
			kind = "LLC"
		case strings.HasSuffix(legalName, " INC"), strings.HasSuffix(legalName, " INCORPORATED"), strings.HasSuffix(legalName, " CORP"), strings.HasSuffix(legalName, " CORPORATION"):
			kind = "corporation"
		}
	} else {
		if clean(c.First) == "" || clean(c.Last) == "" {
			return Entry{}, false
		}
		name, kind, prefix = clean(c.First+" "+c.Middle+" "+c.Last), "individual", "nyc-hpd:contact:"
	}
	fingerprint := sha256.Sum256([]byte(strings.ToUpper(name)))
	external := c.Registration + "/" + c.Contact
	return Entry{Key: fmt.Sprintf("%s%s:%x", prefix, external, fingerprint[:12]), External: external + "/" + b.Building, Building: "nyc-hpd:building:" + b.Building, Name: name, Kind: kind, Address: clean(b.Number + " " + b.Street), City: city, ZIP: clean(b.ZIP), Start: start, End: end, BBL: parcelID(b)}, true
}

func (c Client) fetch(ctx context.Context, now time.Time, scope ownerScope) (Snapshot, error) {
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		return Snapshot{}, err
	}
	day := now.In(zone).Format(time.DateOnly)
	var owners, buildings []record
	var cv, bv int64
	g, groupCtx := errgroup.WithContext(ctx)
	g.Go(func() error {
		var err error
		owners, cv, err = c.records(groupCtx, contacts, scope.fields, "type='"+scope.role+"'", "registrationcontactid")
		return err
	})
	g.Go(func() error {
		var err error
		buildings, bv, err = c.records(groupCtx, registrations, registrationFields, "registrationenddate>='"+day+"T00:00:00'", "registrationid")
		return err
	})
	if err := g.Wait(); err != nil {
		return Snapshot{}, err
	}
	addresses := make(map[string][]record, len(buildings))
	for _, b := range buildings {
		addresses[b.Registration] = append(addresses[b.Registration], b)
	}
	out := Snapshot{Modified: time.Unix(max(cv, bv), 0).UTC(), Total: len(owners)}
	unique := make(map[string]Entry)
	conflicts := make(map[string]bool)
	conflictingParcels := make(map[string]bool)
	for _, owner := range owners {
		for _, building := range addresses[owner.Registration] {
			v, ok := combine(owner, building, day, scope)
			if !ok {
				continue
			}
			if previous, ok := unique[v.External]; ok {
				if previous.Key != v.Key || previous.Address != v.Address || previous.City != v.City || previous.ZIP != v.ZIP {
					conflicts[v.External] = true
				}
				if previous.BBL != nil && v.BBL != nil && *previous.BBL != *v.BBL {
					conflictingParcels[v.External] = true
				}
				if previous.Start > v.Start || (previous.Start == v.Start && previous.End >= v.End) {
					continue
				}
			}
			unique[v.External] = v
		}
	}
	for key, v := range unique {
		if !conflicts[key] {
			if conflictingParcels[key] {
				v.BBL = nil
			}
			out.Entries = append(out.Entries, v)
		}
	}
	for asset, version := range map[string]int64{contacts: cv, registrations: bv} {
		final, err := c.version(ctx, asset)
		if err != nil {
			return Snapshot{}, err
		}
		if final != version {
			return Snapshot{}, fmt.Errorf("publisher changed %s before the joined snapshot completed", asset)
		}
	}
	if len(out.Entries) == 0 {
		return Snapshot{}, fmt.Errorf("no current %s contacts matched registered buildings", scope.role)
	}
	return out, nil
}
