package api

import (
	"math"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"

	maxminddb "github.com/oschwald/maxminddb-golang/v2"
)

type CityArea struct {
	Lat   float64 `json:"lat"`
	Lon   float64 `json:"lon"`
	City  string  `json:"city"`
	State string  `json:"state"`
}

type cityRecord struct {
	City struct {
		Names struct {
			English string `maxminddb:"en"`
		} `maxminddb:"names"`
	} `maxminddb:"city"`
	Country struct {
		ISO string `maxminddb:"iso_code"`
	} `maxminddb:"country"`
	Subdivisions []struct {
		ISO   string `maxminddb:"iso_code"`
		Names struct {
			English string `maxminddb:"en"`
		} `maxminddb:"names"`
	} `maxminddb:"subdivisions"`
	Location struct {
		Lat float64 `maxminddb:"latitude"`
		Lon float64 `maxminddb:"longitude"`
	} `maxminddb:"location"`
}

// CityAreaFile shares a local memory-mapped release. Atomic file replacement is
// detected within a minute. Failed reloads retain the last readable release.
type CityAreaFile struct {
	Path string
	mu   sync.RWMutex
	next time.Time
	info os.FileInfo
	db   *maxminddb.Reader
}

func (f *CityAreaFile) Close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.db != nil {
		f.db.Close()
		f.db = nil
	}
}

func (f *CityAreaFile) Lookup(ip netip.Addr) (CityArea, bool) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	if time.Now().After(f.next) {
		f.mu.RUnlock()
		f.reload()
		f.mu.RLock()
	}
	if f.db == nil {
		return CityArea{}, false
	}
	var r cityRecord
	res := f.db.Lookup(ip)
	if !res.Found() || res.Decode(&r) != nil {
		return CityArea{}, false
	}
	return r.area()
}

func (f *CityAreaFile) reload() {
	f.mu.Lock()
	defer f.mu.Unlock()
	if time.Now().Before(f.next) {
		return
	}
	f.next = time.Now().Add(time.Minute)
	info, err := os.Stat(f.Path)
	if err != nil || (f.info != nil && os.SameFile(f.info, info)) {
		return
	}
	db, err := maxminddb.Open(f.Path)
	if err != nil {
		return
	}
	if f.db != nil {
		f.db.Close()
	}
	f.db, f.info = db, info
}

func (r cityRecord) area() (CityArea, bool) {
	city := strings.TrimSpace(r.City.Names.English)
	if r.Country.ISO != "US" || city == "" || len(r.Subdivisions) == 0 {
		return CityArea{}, false
	}
	state := r.Subdivisions[0].ISO
	if state == "" {
		state = cityStateAbbreviations[r.Subdivisions[0].Names.English]
	}
	lat, lon := r.Location.Lat, r.Location.Lon
	if len(state) != 2 || !strings.Contains(stateCodes, " "+state+" ") ||
		math.IsNaN(lat) || math.IsNaN(lon) || lat == 0 || lon == 0 || math.Abs(lat) > 90 || math.Abs(lon) > 180 {
		return CityArea{}, false
	}
	return CityArea{Lat: math.Round(lat*100) / 100, Lon: math.Round(lon*100) / 100, City: strings.Clone(city), State: strings.Clone(state)}, true
}

// City Lite releases can contain only the English subdivision name.
var cityStateAbbreviations = map[string]string{
	"Alabama": "AL", "Alaska": "AK", "Arizona": "AZ", "Arkansas": "AR", "California": "CA",
	"Colorado": "CO", "Connecticut": "CT", "Delaware": "DE", "District of Columbia": "DC", "Florida": "FL",
	"Georgia": "GA", "Hawaii": "HI", "Idaho": "ID", "Illinois": "IL", "Indiana": "IN", "Iowa": "IA",
	"Kansas": "KS", "Kentucky": "KY", "Louisiana": "LA", "Maine": "ME", "Maryland": "MD", "Massachusetts": "MA",
	"Michigan": "MI", "Minnesota": "MN", "Mississippi": "MS", "Missouri": "MO", "Montana": "MT", "Nebraska": "NE",
	"Nevada": "NV", "New Hampshire": "NH", "New Jersey": "NJ", "New Mexico": "NM", "New York": "NY",
	"North Carolina": "NC", "North Dakota": "ND", "Ohio": "OH", "Oklahoma": "OK", "Oregon": "OR",
	"Pennsylvania": "PA", "Rhode Island": "RI", "South Carolina": "SC", "South Dakota": "SD", "Tennessee": "TN",
	"Texas": "TX", "Utah": "UT", "Vermont": "VT", "Virginia": "VA", "Washington": "WA", "West Virginia": "WV",
	"Wisconsin": "WI", "Wyoming": "WY",
}

func (s *Server) locationArea(w http.ResponseWriter, r *http.Request) error {
	w.Header().Set("Cache-Control", "private, no-store")
	ip, err := netip.ParseAddr(s.peer(r))
	ip = ip.Unmap()
	if err == nil && ip.IsGlobalUnicast() && !ip.IsPrivate() && !s.trusts(ip) && s.cfg.AreaLookup != nil {
		if area, ok := s.cfg.AreaLookup(ip); ok {
			return send(w, http.StatusOK, area)
		}
	}
	return failure{http.StatusNotFound, "Approximate area unavailable."}
}
