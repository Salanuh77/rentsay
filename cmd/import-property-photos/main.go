package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/Salanuh77/landlord-atlas/internal/propertyphotos"
	"github.com/Salanuh77/landlord-atlas/internal/runtime"
)

func main() {
	source := flag.String("source", "", "run only the named photo publisher")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	db, err := runtime.Open(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	publishers := append(propertyphotos.Publishers(), propertyphotos.DiscoveryPublishers(db)...)
	w := propertyphotos.Worker{DB: db, Client: propertyphotos.HTTPClient(db), Sources: publishers}
	failed := false
	found := false
	for _, p := range w.Sources {
		if *source != "" && *source != p.ID {
			continue
		}
		found = true
		result, err := w.Refresh(ctx, p, true)
		if err != nil {
			log.Printf("%s: %v", p.ID, err)
			failed = true
			continue
		}
		if !result.Ran {
			log.Printf("%s: refresh already in progress", p.ID)
			continue
		}
		if result.Checkpointed {
			log.Printf("%s: scan checkpoint saved; next page is queued", p.ID)
			continue
		}
		log.Printf("%s: %d matched from %d photo records", p.ID, result.Matched, result.Candidates)
	}
	if !found {
		log.Fatalf("Unknown photo publisher %q", *source)
	}
	if failed {
		os.Exit(1)
	}
}
