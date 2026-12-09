package nyrentals

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata"
)

const endpoint = "https://a806-housingconnectapi.nyc.gov/HPDPublicAPI/api/Lottery/"

// The anonymous, unfiltered public search. Never supply applicant data or cookies.
const searchBody = `{"UnitTypes":[],"NearbyPlaces":[],"NearbySubways":[],"Amenities":[],"Applied":null,"HPDUserId":null,"Boroughs":[],"Neighborhoods":[],"HouseholdSize":null,"Income":"","HouseholdType":1,"OwnerTypes":[],"PreferanceTypes":[],"LotteryTypes":[],"Min":null,"Max":null,"RentalSubsidy":null}`

type lottery struct {
	LotteryID, PropertyTypeID int
	LotteryEndDate            string
}
type building struct {
	BuildingID                int
	Address, City, State, Zip string
}
type advertisedUnit struct {
	Address, City, UnitLayoutTypeName string
	ActualRent, EstimatedSalePrice    float64
	UnitRegulatoryMechanismAmi        int
}
type advertisement struct {
	LotteryID, PropertyTypeID int
	EndDate                   string
	LotteryBuildings          []building
	Units                     []advertisedUnit
}
type unit struct {
	Bedrooms int `json:"bedrooms"`
	Rent     int `json:"monthly_usd_cents"`
	AMI      int `json:"ami_percent,omitempty"`
}
type opportunity struct {
	ID         string `json:"id"`
	Address    string `json:"address"`
	City       string `json:"city"`
	Zip        string `json:"zip"`
	Deadline   string `json:"deadline"`
	Units      []unit `json:"units"`
	Restricted *bool  `json:"income_restricted"`
}

var zipPattern = regexp.MustCompile("^[0-9]{5}$")
var bedroomPattern = regexp.MustCompile("^([1-9]) Bedroom[s]?$")

func key(address, city string) string {
	return strings.ToUpper(strings.Join(strings.Fields(address), " ") + "|" + strings.Join(strings.Fields(city), " "))
}

func day(raw string) string {
	t, err := time.Parse("2006-01-02T15:04:05", raw)
	if err != nil {
		return ""
	}
	return t.Format(time.DateOnly)
}

func extract(l lottery, ad advertisement, today string) ([]opportunity, error) {
	if ad.LotteryID != l.LotteryID || ad.PropertyTypeID != 2 || l.PropertyTypeID != 2 || l.LotteryID <= 0 || day(ad.EndDate) == "" || day(ad.EndDate) != day(l.LotteryEndDate) {
		return nil, errors.New("inconsistent Housing Connect rental detail")
	}
	if day(ad.EndDate) < today {
		return nil, nil
	}
	counts := map[string]int{}
	for _, b := range ad.LotteryBuildings {
		counts[key(b.Address, b.City)]++
	}
	var result []opportunity
	for _, b := range ad.LotteryBuildings {
		address, city := strings.TrimSpace(b.Address), strings.TrimSpace(b.City)
		if b.BuildingID < 1 || b.State != "NY" || !zipPattern.MatchString(b.Zip) || len(address) < 3 || len(address) > 200 || city == "" || len(city) > 100 || counts[key(address, city)] != 1 {
			continue
		}
		o := opportunity{ID: fmt.Sprintf("nyc:%d:%d", ad.LotteryID, b.BuildingID), Address: address, City: city, Zip: b.Zip, Deadline: day(ad.EndDate)}
		seen := map[unit]bool{}
		restricted := true
		for _, u := range ad.Units {
			if key(u.Address, u.City) != key(address, city) || u.ActualRent <= 0 || u.ActualRent > 100000 || u.EstimatedSalePrice != 0 {
				continue
			}
			cents := math.Round(u.ActualRent * 100)
			if math.Abs(cents-u.ActualRent*100) > 0.0001 {
				continue
			}
			beds := 0
			if u.UnitLayoutTypeName != "Studio" {
				m := bedroomPattern.FindStringSubmatch(u.UnitLayoutTypeName)
				if m == nil {
					continue
				}
				beds, _ = strconv.Atoi(m[1])
			}
			ami := u.UnitRegulatoryMechanismAmi
			if ami <= 0 || ami > 500 {
				ami = 0
				restricted = false
			}
			v := unit{beds, int(cents), ami}
			if !seen[v] {
				seen[v] = true
				o.Units = append(o.Units, v)
			}
		}
		if len(o.Units) == 0 {
			continue
		}
		if restricted {
			o.Restricted = &restricted
		}
		sort.Slice(o.Units, func(i, j int) bool {
			a, b := o.Units[i], o.Units[j]
			if a.Bedrooms != b.Bedrooms {
				return a.Bedrooms < b.Bedrooms
			}
			if a.Rent != b.Rent {
				return a.Rent < b.Rent
			}
			return a.AMI < b.AMI
		})
		result = append(result, o)
	}
	return result, nil
}

func read(ctx context.Context, client *http.Client, url, body string, dest any) error {
	method := http.MethodGet
	if body != "" {
		method = http.MethodPost
	}
	r, err := http.NewRequestWithContext(ctx, method, url, strings.NewReader(body))
	if err != nil {
		return err
	}
	if body != "" {
		r.Header.Set("Content-Type", "application/json")
	}
	r.Header.Set("Accept", "application/json")
	r.Header.Set("User-Agent", "RentSay/1.0 (+https://rentsay.com)")
	resp, err := client.Do(r)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("Housing Connect HTTP %d", resp.StatusCode)
	}
	const max = 16 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil {
		return err
	}
	if len(data) > max {
		return errors.New("Housing Connect payload exceeded limit")
	}
	return json.Unmarshal(data, dest)
}

func fetch(ctx context.Context) ([]opportunity, error) {
	client := &http.Client{Timeout: 25 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	return load(ctx, client, endpoint, 500*time.Millisecond, time.Now())
}

func load(ctx context.Context, client *http.Client, base string, gap time.Duration, now time.Time) ([]opportunity, error) {
	loc, err := time.LoadLocation("America/New_York")
	if err != nil {
		return nil, err
	}
	today := now.In(loc).Format(time.DateOnly)
	var list struct{ Rentals []lottery }
	if err := read(ctx, client, base+"SearchLotteries", searchBody, &list); err != nil {
		return nil, err
	}
	if list.Rentals == nil || len(list.Rentals) > 150 {
		return nil, errors.New("unexpected rental index")
	}
	out := []opportunity{}
	seen := map[int]bool{}
	for _, l := range list.Rentals {
		if l.LotteryID < 1 || l.PropertyTypeID != 2 || day(l.LotteryEndDate) == "" {
			return nil, errors.New("invalid rental in lottery index")
		}
		if seen[l.LotteryID] || day(l.LotteryEndDate) < today {
			continue
		}
		seen[l.LotteryID] = true
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(gap):
		}
		var ad advertisement
		if err := read(ctx, client, base+"GetLotteryAdvertisement?lotteryId="+strconv.Itoa(l.LotteryID), "", &ad); err != nil {
			return nil, fmt.Errorf("lottery %d: %w", l.LotteryID, err)
		}
		rows, err := extract(l, ad, today)
		if err != nil {
			return nil, fmt.Errorf("lottery %d: %w", l.LotteryID, err)
		}
		out = append(out, rows...)
	}
	if len(seen) > 0 && len(out) == 0 {
		return nil, errors.New("no usable building rents in active rental feed")
	}
	return out, nil
}
