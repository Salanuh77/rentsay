package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Salanuh77/landlord-atlas/internal/boston"
	"github.com/Salanuh77/landlord-atlas/internal/runtime"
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
	r, e := boston.Import(ctx, db, boston.Official(), *force)
	if e != nil {
		log.Fatal(e)
	}
	log.Printf("Boston apartment assessments: changed=%t upstream=%d published=%d reused=%d located=%d", r.Changed, r.Upstream, r.Addresses, r.Reused, r.Located)
}
