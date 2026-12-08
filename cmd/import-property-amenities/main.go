package main

import (
	"context"
	"github.com/Salanuh77/landlord-atlas/internal/runtime"
	"github.com/Salanuh77/landlord-atlas/internal/shaamenities"
	"log"
	"time"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := runtime.Open(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	count, err := shaamenities.Refresh(ctx, pool, shaamenities.OfficialClient, shaamenities.Base, true)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Published %d Seattle Housing Authority amenity facts", count)
}
