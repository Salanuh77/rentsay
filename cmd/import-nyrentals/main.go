package main

import (
	"context"
	"log"
	"time"

	"github.com/Salanuh77/landlord-atlas/internal/nyrentals"
	"github.com/Salanuh77/landlord-atlas/internal/runtime"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Minute)
	defer cancel()
	pool, err := runtime.Open(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer pool.Close()
	result, err := nyrentals.Refresh(ctx, pool, true)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("NYC Housing Connect: %+v", result)
}
