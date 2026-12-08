package main

import (
	"context"
	"github.com/Salanuh77/landlord-atlas/db"
	"github.com/Salanuh77/landlord-atlas/internal/runtime"
	"github.com/Salanuh77/landlord-atlas/registry"
	"log"
)

func main() {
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
	log.Print("Database migrations and source schedules are current")
}
