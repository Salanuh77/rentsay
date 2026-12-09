package partnerlistings

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/Salanuh77/landlord-atlas/internal/buildium"
	"github.com/Salanuh77/landlord-atlas/internal/provider"
	"github.com/jackc/pgx/v5/pgxpool"
)

// A manager supplies an explicit property crosswalk and a public destination.
// No private Buildium application link or account identifier is published.
type BuildiumProperty struct {
	PropertyID  int
	PropertyKey string
	ListingURL  string
}

type BuildiumAgreement struct {
	Authorized                             bool
	License                                provider.License
	DisplayUntil                           time.Time
	ClientID, ClientSecret, ListingHost    string
	AllowRent, AllowLayout, AllowUnitLabel bool
	Properties                             []BuildiumProperty
}

func (a BuildiumAgreement) config() (Config, error) {
	c := Config{License: a.License, Authorized: a.Authorized, ListingHost: a.ListingHost,
		DisplayUntil: a.DisplayUntil, Token: a.ClientSecret,
		Endpoint: "https://api.buildium.com/v1/rentals/units/listings"}
	if a.AllowRent {
		c.Fields |= Rent
	}
	if a.AllowLayout {
		c.Fields |= Layout
	}
	if a.AllowUnitLabel {
		c.Fields |= UnitLabel
	}
	if (a.License.State != "MA" && a.License.State != "NY") || a.ClientID == "" || len(a.Properties) == 0 || len(a.Properties) > 1000 || a.License.Title == "" {
		return c, errors.New("provide the Buildium manager, MA or NY scope and approved properties")
	}
	if err := c.validate(); err != nil {
		return c, err
	}
	return c, nil
}

func SyncBuildium(ctx context.Context, p *pgxpool.Pool, client *http.Client, a BuildiumAgreement) (int, error) {
	c, err := a.config()
	if err != nil {
		return 0, err
	}
	mappings := make(map[int]BuildiumProperty)
	ids := make([]int, 0, len(a.Properties))
	for _, m := range a.Properties {
		u, ok := https(m.ListingURL)
		if m.PropertyID < 1 || !ok || u.Host != a.ListingHost || !validID(m.PropertyKey) || mappings[m.PropertyID].PropertyID != 0 {
			return 0, errors.New("invalid or duplicate Buildium property mapping")
		}
		mappings[m.PropertyID] = m
		ids = append(ids, m.PropertyID)
	}
	var observed time.Time
	var retired bool
	err = p.QueryRow(ctx, `SELECT clock_timestamp(),EXISTS(SELECT FROM partner_listing_agreements WHERE source_id=$1 AND NOT active)`, "buildium/"+a.License.State+"/"+a.License.ID).Scan(&observed, &retired)
	if err != nil {
		return 0, err
	}
	if retired {
		return 0, errors.New("retired Buildium agreement")
	}
	rows, err := buildium.Fetch(ctx, client, a.ClientID, a.ClientSecret, ids)
	if err != nil {
		return 0, err
	}
	events := make([]event, 0, len(rows))
	usd := "USD"
	for _, r := range rows {
		m, ok := mappings[r.PropertyID]
		if !ok || r.State != a.License.State {
			return 0, errors.New("Buildium returned an out-of-scope listing")
		}
		id := strconv.Itoa(r.UnitID)
		e := event{ID: id, UnitID: id, ListingURL: m.ListingURL, PropertyKey: m.PropertyKey, Status: "ACTIVE",
			UpdatedAt: observed, ExpiresOn: observed.UTC().Add(12 * time.Hour).Format(time.DateOnly), Bedrooms: r.Bedrooms,
			Bathrooms: r.Bathrooms, MonthlyRentCents: r.RentCents, Currency: &usd}
		if r.UnitLabel != "" {
			e.UnitLabel = &r.UnitLabel
		}
		events = append(events, e)
	}
	// Acquire the source lock only after all pages arrive. An older concurrent
	// scan cannot replace a newer publication or reopen a revoked agreement.
	tx, err := p.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(ctx)
	source, err := provider.PrepareBuildiumSource(ctx, tx, c.License)
	if err != nil {
		return 0, err
	}
	var newer bool
	if err = tx.QueryRow(ctx, "SELECT coalesce(last_success >= $2,false) FROM sources WHERE id=$1", source, observed).Scan(&newer); err != nil {
		return 0, err
	}
	if newer {
		return 0, errors.New("Buildium snapshot superseded")
	}
	cursor, err := registerAgreement(ctx, tx, c, source, c.Endpoint+"\x00"+a.ClientID)
	if err != nil {
		return 0, err
	}
	// Reappearance clears withdrawn_at on the same unit within this transaction.
	if _, err = tx.Exec(ctx, "UPDATE rental_listings SET withdrawn_at=$2 WHERE source_id=$1 AND withdrawn_at IS NULL", source, observed); err != nil {
		return 0, err
	}
	if err = applyEvents(ctx, tx, c, source, cursor, observed.UTC().Format(time.RFC3339Nano), events); err != nil {
		return 0, err
	}
	if err = tx.Commit(ctx); err != nil {
		return 0, err
	}
	return len(events), nil
}

func RevokeBuildium(ctx context.Context, p *pgxpool.Pool, state, id string) error {
	if (state != "MA" && state != "NY") || !keyPattern.MatchString(id) {
		return errors.New("invalid Buildium agreement")
	}
	return revokeSource(ctx, p, "buildium/"+state+"/"+id)
}
