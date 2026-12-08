package main

import (
	"context"
	"flag"
	"github.com/Salanuh77/landlord-atlas/db"
	"github.com/Salanuh77/landlord-atlas/deploy"
	"github.com/Salanuh77/landlord-atlas/internal/runtime"
	"github.com/Salanuh77/landlord-atlas/registry"
	"log"
)

func main() {
	grants := flag.Bool("apply-grants", false, "apply runtime privileges to the existing atlas_api and atlas_worker roles")
	flag.Parse()
	ctx := context.Background()
	p, e := runtime.Open(ctx)
	if e != nil {
		log.Fatal(e)
	}
	defer p.Close()
	if e = db.Migrate(ctx, p); e != nil {
		log.Fatal(e)
	}
	if e = registry.Sync(ctx, p); e != nil {
		log.Fatal(e)
	}
	if *grants {
		// pgx sends multi-statement SQL with no arguments as one transaction.
		if _, e = p.Exec(ctx, deploy.Grants); e != nil {
			log.Fatal(e)
		}
	}
	log.Print("Database migrations and source schedules are current")
}
