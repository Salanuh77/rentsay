package main

import (
	"context"
	"log"
	"time"

	"github.com/Salanuh77/landlord-atlas/internal/metrolist"
	"github.com/Salanuh77/landlord-atlas/internal/runtime"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	pool, err := runtime.Open(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	result, err := metrolist.Refresh(ctx, pool, true)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Boston Metrolist: %+v", result)
}
