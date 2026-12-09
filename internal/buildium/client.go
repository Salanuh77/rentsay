// Package buildium reads the authorized subset of a manager's rental listings.
package buildium

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const (
	listingEndpoint = "https://api.buildium.com/v1/rentals/units/listings"
	pageSize        = 100
	maxListings     = 100000
	maxPageBytes    = 16 << 20
)

type Listing struct {
	PropertyID, UnitID int
	State, UnitLabel   string
	Bedrooms           *int
	Bathrooms          *float64
	RentCents          *int64
}

// Deliberately omit street addresses, contacts, applications, notes, and files.
type address struct{ State, Country string }
type message struct {
	Rent     json.RawMessage
	Property struct {
		ID      int
		Address address
	}
	Unit struct {
		ID                                      int
		Address                                 address
		UnitNumber, UnitBedrooms, UnitBathrooms string
	}
}

var beds = map[string]int{"Studio": 0, "OneBed": 1, "TwoBed": 2, "ThreeBed": 3, "FourBed": 4, "FiveBed": 5, "SixBed": 6, "SevenBed": 7, "EightBed": 8}
var baths = map[string]float64{"OneBath": 1, "OnePointFiveBath": 1.5, "TwoBath": 2, "TwoPointFiveBath": 2.5, "ThreeBath": 3, "ThreePointFiveBath": 3.5, "FourBath": 4, "FourPointFiveBath": 4.5, "FiveBath": 5}

const states = " AL AK AZ AR CA CO CT DE FL GA HI ID IL IN IA KS KY LA ME MD MA MI MN MS MO MT NE NV NH NJ NM NY NC ND OH OK OR PA RI SC SD TN TX UT VT VA WA WV WI WY DC "

// Parse the asking rent as decimal dollars. Never round a fractional cent or
// replace it with the deposit or the unit's separate market rent.
func cents(raw json.RawMessage) (int64, error) {
	bad := errors.New("invalid Buildium listing rent")
	if len(raw) == 0 || len(raw) > 32 || raw[0] < '0' || raw[0] > '9' {
		return 0, bad
	}
	whole, fraction, _ := strings.Cut(string(raw), ".")
	fraction = strings.TrimRight(fraction, "0")
	if len(fraction) > 2 {
		return 0, bad
	}
	v, err := strconv.ParseInt(whole+(fraction + "00")[:2], 10, 64)
	if err != nil {
		return 0, bad
	}
	return v, nil
}

func (m message) listing(property int) (Listing, error) {
	out := Listing{PropertyID: m.Property.ID, UnitID: m.Unit.ID, UnitLabel: strings.TrimSpace(m.Unit.UnitNumber)}
	if out.PropertyID != property || out.UnitID <= 0 || out.UnitID > math.MaxInt32 {
		return Listing{}, errors.New("invalid or out-of-scope Buildium listing")
	}
	for _, a := range []address{m.Property.Address, m.Unit.Address} {
		if a.Country != "" && a.Country != "UnitedStates" {
			return Listing{}, errors.New("unsupported Buildium country")
		}
		state := strings.ToUpper(strings.TrimSpace(a.State))
		if state == "" {
			continue
		}
		if len(state) != 2 || !strings.Contains(states, " "+state+" ") || out.State != "" && out.State != state {
			return Listing{}, errors.New("invalid or conflicting Buildium state")
		}
		out.State = state
	}
	if out.State == "" || len(out.UnitLabel) > 80 || strings.IndexFunc(m.Unit.UnitNumber, unicode.IsControl) >= 0 {
		return Listing{}, errors.New("invalid Buildium location or label")
	}
	if n, ok := beds[m.Unit.UnitBedrooms]; ok {
		out.Bedrooms = &n
	} else if v := m.Unit.UnitBedrooms; v != "" && v != "NotSet" && v != "NineBedPlus" {
		return Listing{}, errors.New("unknown Buildium bedroom layout")
	}
	if n, ok := baths[m.Unit.UnitBathrooms]; ok {
		out.Bathrooms = &n
	} else if v := m.Unit.UnitBathrooms; v != "" && v != "NotSet" && v != "FivePlusBath" {
		return Listing{}, errors.New("unknown Buildium bathroom layout")
	}
	rent, err := cents(m.Rent)
	if err != nil {
		return Listing{}, err
	}
	out.RentCents = &rent
	return out, nil
}

func getPage(ctx context.Context, c *http.Client, id, secret string, property, offset int) ([]message, int, error) {
	query := url.Values{"entitytype": {"Property"}, "entityid": {strconv.Itoa(property)}, "limit": {strconv.Itoa(pageSize)}, "offset": {strconv.Itoa(offset)}, "orderby": {"Unit.Id asc"}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, listingEndpoint+"?"+query.Encode(), nil)
	if err != nil {
		return nil, 0, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("x-buildium-client-id", id)
	req.Header.Set("x-buildium-client-secret", secret)
	resp, err := c.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, 0, ctx.Err()
		}
		return nil, 0, errors.New("Buildium listing request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, 0, fmt.Errorf("Buildium listings HTTP %d", resp.StatusCode)
	}
	counts := resp.Header.Values("X-Total-Count")
	if len(counts) != 1 {
		return nil, 0, errors.New("missing or ambiguous Buildium total")
	}
	total, err := strconv.Atoi(counts[0])
	if err != nil || total < 0 || total > maxListings || strconv.Itoa(total) != counts[0] {
		return nil, 0, errors.New("invalid Buildium total")
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxPageBytes+1))
	var rows []message
	if err != nil || len(data) > maxPageBytes || !utf8.Valid(data) || json.Unmarshal(data, &rows) != nil || rows == nil || len(rows) != min(pageSize, total-offset) {
		return nil, 0, errors.New("invalid or incomplete Buildium page")
	}
	return rows, total, nil
}

// Fetch returns a complete snapshot or nil and an error. Only a successful,
// explicit zero-count array permits withdrawing every listing at a property.
func Fetch(ctx context.Context, client *http.Client, clientID, clientSecret string, propertyIDs []int) ([]Listing, error) {
	for _, v := range []string{clientID, clientSecret} {
		if v == "" || strings.TrimSpace(v) != v || strings.IndexFunc(v, unicode.IsControl) >= 0 {
			return nil, errors.New("invalid Buildium credentials")
		}
	}
	if len(propertyIDs) == 0 || len(propertyIDs) > maxListings {
		return nil, errors.New("invalid Buildium property scope")
	}
	scope := map[int]bool{}
	for _, id := range propertyIDs {
		if id < 1 || id > math.MaxInt32 || scope[id] {
			return nil, errors.New("invalid or duplicate Buildium property ID")
		}
		scope[id] = true
	}
	if client == nil {
		client = http.DefaultClient
	}
	// Do not mutate the caller's shared client or forward access headers on redirects.
	c := &http.Client{Transport: client.Transport, Timeout: client.Timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	if c.Timeout <= 0 || c.Timeout > 30*time.Second {
		c.Timeout = 30 * time.Second
	}
	out := []Listing{}
	seen := map[int]bool{}
	var next time.Time
	for _, property := range propertyIDs {
		total, last := -1, 0
		for offset := 0; total < 0 || offset < total; offset += pageSize {
			if delay := time.Until(next); delay > 0 {
				select {
				case <-ctx.Done():
					return nil, ctx.Err()
				case <-time.After(delay):
				}
			}
			next = time.Now().Add(110 * time.Millisecond)
			rows, n, err := getPage(ctx, c, clientID, clientSecret, property, offset)
			if err != nil {
				return nil, err
			}
			if total >= 0 && n != total || len(out)+n-offset > maxListings {
				return nil, errors.New("changed or oversized Buildium snapshot")
			}
			total = n
			for _, row := range rows {
				item, err := row.listing(property)
				if err != nil {
					return nil, err
				}
				if seen[item.UnitID] || item.UnitID <= last {
					return nil, errors.New("duplicate or unordered Buildium unit")
				}
				seen[item.UnitID] = true
				last = item.UnitID
				out = append(out, item)
			}
		}
	}
	return out, nil
}
