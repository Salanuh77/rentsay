package main

import (
	"context"
	"flag"
	"github.com/Salanuh77/landlord-atlas/internal/partnerlistings"
	"github.com/Salanuh77/landlord-atlas/internal/provider"
	"github.com/Salanuh77/landlord-atlas/internal/runtime"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"time"
)

func main() {
	pages := flag.Int("pages", 10, "maximum 100-event pages to publish in one run")
	revoke := flag.Bool("revoke", false, "permanently retire this partner agreement and remove its published records")
	flag.Parse()
	env := func(k string) string { return os.Getenv("PARTNER_LISTINGS_" + k) }
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 20*time.Minute)
	defer cancel()
	l := provider.License{ID: env("ID"), State: env("STATE"), Title: env("TITLE"), URL: env("SOURCE_URL"), Terms: env("TERMS_URL")}
	p, err := runtime.Open(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer p.Close()
	if *revoke {
		if err := partnerlistings.Revoke(ctx, p, l.State, l.ID); err != nil {
			log.Fatal(err)
		}
		log.Print("Partner agreement retired")
		return
	}
	until, err := time.Parse(time.RFC3339, env("DISPLAY_UNTIL"))
	if err != nil {
		log.Fatal("A UTC agreement expiration is required")
	}
	c := partnerlistings.Config{License: l, Authorized: env("AUTHORIZED") == "true", Endpoint: env("ENDPOINT"), Token: env("TOKEN"), ListingHost: env("PUBLIC_HOST"), DisplayUntil: until}
	for _, field := range strings.Split(env("FIELDS"), ",") {
		switch strings.TrimSpace(field) {
		case "":
		case "unit_label":
			c.Fields |= partnerlistings.UnitLabel
		case "layout":
			c.Fields |= partnerlistings.Layout
		case "monthly_rent":
			c.Fields |= partnerlistings.Rent
		default:
			log.Fatal("Unrecognized partner field permission")
		}
	}
	result, err := partnerlistings.Pull(ctx, p, &http.Client{Timeout: 15 * time.Second}, c, *pages)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Committed %d partner changes across %d pages; more pages available: %t", result.Events, result.Pages, result.More)
}
