// Package metrolist publishes City of Boston income-restricted rental application opportunities.
package metrolist

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"regexp"
	"strings"
	"time"
)

const Source = "https://www.boston.gov/metrolist/api/v1/developments"

var safeSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,179}$`)
var rentalID = regexp.MustCompile(`^[0-9]{1,16}-r-[flw]$`)
var numberedStreet = regexp.MustCompile(`^[0-9][0-9A-Za-z-]* [[:alnum:]][[:alnum:] .,'#&()/-]*$`)

type development struct {
	ID, Offer, Assignment, StreetAddress, City, ListingDate, ApplicationDueDate string
	Slug                                                                        json.RawMessage
	IncomeRestricted                                                            *bool
	Units                                                                       []struct {
		Bedrooms, Price, AMIQualification *int
		PriceRate                         string
	}
}

type unit struct {
	Bedrooms     *int `json:"bedrooms"`
	MonthlyCents *int `json:"monthly_usd_cents"`
	AMI          *int `json:"ami_percent"`
}

type opportunity struct {
	IncomeRestricted bool    `json:"income_restricted"`
	ID               string  `json:"id"`
	Address          string  `json:"street"`
	City             string  `json:"city"`
	Kind             string  `json:"kind"`
	URL              string  `json:"url"`
	Listed           string  `json:"listed_on"`
	Deadline         *string `json:"deadline"`
	Units            []unit  `json:"units"`
}

func (d development) rental() (opportunity, bool) {
	var o opportunity
	if d.Offer != "rent" || d.IncomeRestricted == nil || !rentalID.MatchString(d.ID) {
		return o, false
	}
	switch d.Assignment {
	case "first", "waitlist", "lottery":
	default:
		return o, false
	}
	if !strings.HasSuffix(d.ID, "-"+d.Assignment[:1]) {
		return o, false
	}
	// Some all-numeric slugs are encoded as numbers by the publisher.
	slug := strings.Trim(string(d.Slug), `"`)
	street := strings.TrimSpace(strings.TrimRight(d.StreetAddress, " .,"))
	if !safeSlug.MatchString(slug) || slug == "null" || !numberedStreet.MatchString(street) ||
		len(street) > 180 || strings.TrimSpace(d.City) == "" || len(d.City) > 100 {
		return o, false
	}
	listed, err := time.Parse("2006-01-02T15:04:05", d.ListingDate)
	if err != nil {
		return o, false
	}
	o = opportunity{ID: d.ID, Address: street, City: d.City, Kind: d.Assignment, IncomeRestricted: *d.IncomeRestricted, Listed: listed.Format(time.DateOnly),
		URL: "https://www.boston.gov/metrolist/search/housing/" + slug + "/?type=rent&assignment=" + d.Assignment}
	if d.ApplicationDueDate != "" {
		if _, err = time.Parse(time.DateOnly, d.ApplicationDueDate); err != nil || d.ApplicationDueDate < o.Listed {
			return o, false
		}
		o.Deadline = &d.ApplicationDueDate
	}
	for _, u := range d.Units {
		if u.PriceRate != "monthly" || (u.Bedrooms != nil && (*u.Bedrooms < 0 || *u.Bedrooms > 20)) ||
			(u.AMIQualification != nil && (*u.AMIQualification <= 0 || *u.AMIQualification > 300)) {
			continue
		}
		v := unit{Bedrooms: u.Bedrooms, AMI: u.AMIQualification}
		if u.Price != nil && *u.Price > 0 && *u.Price <= 100000 {
			cents := *u.Price * 100
			v.MonthlyCents = &cents
		}
		o.Units = append(o.Units, v)
	}
	return o, len(o.Units) > 0 && len(o.Units) <= 250
}

func decode(body io.Reader) ([]opportunity, error) {
	const limit = 8 << 20
	data, err := io.ReadAll(io.LimitReader(body, limit+1))
	if err != nil {
		return nil, err
	}
	if len(data) > limit {
		return nil, errors.New("Metrolist snapshot too large")
	}
	var rows []development
	if err := json.Unmarshal(data, &rows); err != nil {
		return nil, err
	}
	if len(rows) == 0 || len(rows) > 5000 {
		return nil, errors.New("unexpected Metrolist snapshot size")
	}
	seen := map[string]opportunity{}
	out := make([]opportunity, 0, len(rows))
	for _, row := range rows {
		if row.Offer != "sale" && row.Offer != "rent" {
			return nil, errors.New("unexpected Metrolist offer type")
		}
		o, ok := row.rental()
		if !ok {
			continue
		}
		if prior, exists := seen[o.ID]; exists {
			if !reflect.DeepEqual(prior, o) {
				return nil, errors.New("conflicting Metrolist source identifiers")
			}
			continue
		}
		seen[o.ID] = o
		out = append(out, o)
	}
	return out, nil
}

func fetch(ctx context.Context) ([]opportunity, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, Source, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "RentSay/1.0 (+https://rentsay.com/rentals)")
	client := http.Client{Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("Metrolist returned HTTP %d", res.StatusCode)
	}
	return decode(res.Body)
}
