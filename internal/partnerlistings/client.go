// Package partnerlistings reads only explicitly licensed publisher change streams.
package partnerlistings

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/Salanuh77/landlord-atlas/internal/provider"
)

const (
	UnitLabel = 1
	Layout    = 2
	Rent      = 4
)

type Config struct {
	License                      provider.License
	Endpoint, Token, ListingHost string
	DisplayUntil                 time.Time
	Fields                       int
	Authorized                   bool
}

var keyPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

func https(raw string) (*url.URL, bool) {
	u, e := url.ParseRequestURI(raw)
	return u, e == nil && u.Scheme == "https" && u.Hostname() != "" && u.User == nil && u.Fragment == "" && u.RawQuery == ""
}
func (c Config) validate() error {
	_, endpoint := https(c.Endpoint)
	_, source := https(c.License.URL)
	_, terms := https(c.License.Terms)
	host, validHost := https("https://" + c.ListingHost)
	if !c.Authorized || !endpoint || !source || !terms || !validHost || host.Host != c.ListingHost || host.Path != "" || !keyPattern.MatchString(c.License.ID) || len(c.License.State) != 2 || c.Token == "" || c.Fields < 0 || c.Fields > 7 || !c.DisplayUntil.After(time.Now()) {
		return errors.New("a current explicit partner agreement, HTTPS endpoint, public listing host, bearer credential and source rights are required")
	}
	return nil
}

type event struct {
	ID, PropertyKey, UnitID, ListingURL, Status, ExpiresOn string
	UpdatedAt                                              time.Time
	UnitLabel                                              *string
	Bedrooms                                               *int
	Bathrooms                                              *float64
	MonthlyRentCents                                       *int64
	Currency                                               *string
}
type page struct {
	Nodes    []event
	PageInfo *struct {
		EndCursor   string
		HasNextPage *bool
	}
}

func (c Config) read(ctx context.Context, client *http.Client, cursor string) (*page, error) {
	fields := "id updatedAt status propertyKey unitId listingUrl expiresOn"
	if c.Fields&UnitLabel != 0 {
		fields += " unitLabel"
	}
	if c.Fields&Layout != 0 {
		fields += " bedrooms bathrooms"
	}
	if c.Fields&Rent != 0 {
		fields += " monthlyRentCents currency"
	}
	var after any
	if cursor != "" {
		after = cursor
	}
	payload, err := json.Marshal(map[string]any{"operationName": "RentSayListingChanges", "query": "query RentSayListingChanges($after: String, $state: String!, $first: Int!) { rentalListingChanges(after: $after, state: $state, first: $first) { nodes { " + fields + " } pageInfo { endCursor hasNextPage } } }", "variables": map[string]any{"after": after, "state": c.License.State, "first": 100}})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.Endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/graphql-response+json, application/json")
	// No redirect may carry the partner credential to a different resource.
	bounded := *client
	bounded.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := bounded.Do(req)
	if err != nil {
		return nil, errors.New("partner GraphQL transport failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("partner GraphQL returned HTTP %d", resp.StatusCode)
	}
	const limit = 2 << 20
	body, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil || len(body) > limit {
		return nil, errors.New("invalid or oversized partner response")
	}
	var envelope struct {
		Data   struct{ RentalListingChanges *page }
		Errors []json.RawMessage
	}
	if err = json.Unmarshal(body, &envelope); err != nil || len(envelope.Errors) > 0 || envelope.Data.RentalListingChanges == nil {
		return nil, errors.New("partner returned an incomplete GraphQL response")
	}
	p := envelope.Data.RentalListingChanges
	if p.Nodes == nil || len(p.Nodes) > 100 || p.PageInfo == nil || p.PageInfo.HasNextPage == nil || len(p.PageInfo.EndCursor) > 4096 ||
		(len(p.Nodes) > 0 && (p.PageInfo.EndCursor == "" || p.PageInfo.EndCursor == cursor)) || (*p.PageInfo.HasNextPage && len(p.Nodes) == 0) {
		return nil, errors.New("invalid partner page or non-advancing checkpoint")
	}
	return p, nil
}
func (c Config) validateEvent(e *event) error {
	if !validID(e.ID) || e.UpdatedAt.IsZero() {
		return errors.New("partner event is missing a stable ID or revision timestamp")
	}
	if e.Status == "WITHDRAWN" {
		return nil
	}
	if c.Fields&UnitLabel == 0 {
		e.UnitLabel = nil
	}
	if c.Fields&Layout == 0 {
		e.Bedrooms = nil
		e.Bathrooms = nil
	}
	if c.Fields&Rent == 0 {
		e.MonthlyRentCents = nil
		e.Currency = nil
	}
	u, valid := https(e.ListingURL)
	if e.Status != "ACTIVE" || !valid || !strings.EqualFold(u.Host, c.ListingHost) || !validID(e.PropertyKey) || !validID(e.UnitID) {
		return errors.New("active partner listing has invalid identifiers or a non-approved public listing URL")
	}
	if _, err := time.Parse(time.DateOnly, e.ExpiresOn); err != nil {
		return errors.New("active partner listing must have an ISO expiration date")
	}
	if (e.UnitLabel != nil && (!validID(*e.UnitLabel) || len(*e.UnitLabel) > 80)) ||
		(e.Bedrooms != nil && (*e.Bedrooms < 0 || *e.Bedrooms > 50)) || (e.Bathrooms != nil && (*e.Bathrooms < 0 || *e.Bathrooms > 50 || *e.Bathrooms*10 != float64(int(*e.Bathrooms*10)))) ||
		(e.MonthlyRentCents != nil && (e.Currency == nil || *e.Currency != "USD" || *e.MonthlyRentCents < 0)) {
		return errors.New("invalid or unsupported partner unit metadata or monthly rent")
	}
	return nil
}
func validID(raw string) bool {
	return strings.TrimSpace(raw) == raw && raw != "" && len(raw) <= 250 && !strings.ContainsAny(raw, "\r\n\t\x00")
}
