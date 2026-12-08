package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Salanuh77/landlord-atlas/internal/nychpd"
	"github.com/Salanuh77/landlord-atlas/internal/runtime"
)

func main() {
	coordinatesOnly := flag.Bool("coordinates-only", false, "refresh pending or changed PLUTO parcel locations")
	ifDue := flag.Bool("if-due", false, "honor the daily HPD freshness interval before processing parcel coordinates")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	db, err := runtime.Open(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if *coordinatesOnly {
		n, err := nychpd.Coordinates(ctx, db, nychpd.OfficialClient())
		if err != nil {
			log.Fatal(err)
		}
		log.Printf("Matched %d refreshed PLUTO parcels", n)
		return
	}
	if err = nychpd.Import(ctx, db, !*ifDue); err != nil {
		log.Fatal(err)
	}
}
