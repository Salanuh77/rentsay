package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Salanuh77/landlord-atlas/internal/runtime"
	"github.com/Salanuh77/landlord-atlas/internal/usdard"
)

func main() {
	force := flag.Bool("force", false, "reconcile the full upstream release even when unchanged")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	db, e := runtime.Open(ctx)
	if e != nil {
		log.Fatal(e)
	}
	defer db.Close()
	r, e := usdard.Import(ctx, db, usdard.Official(), *force)
	if e != nil {
		log.Fatal(e)
	}
	log.Printf("USDA active rental projects: %+v", r)
}
