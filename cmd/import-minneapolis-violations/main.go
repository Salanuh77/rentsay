package main

import (
	"context"
	"encoding/json"
	"flag"
	"github.com/Salanuh77/landlord-atlas/internal/municipal"
	"github.com/Salanuh77/landlord-atlas/internal/runtime"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func run() error {
	end := time.Now().UTC().Truncate(24 * time.Hour).Add(24 * time.Hour)
	startArg := flag.String("start", end.AddDate(0, 0, -30).Format(time.DateOnly), "inclusive UTC processed date (YYYY-MM-DD)")
	endArg := flag.String("end", end.Format(time.DateOnly), "exclusive UTC processed date (YYYY-MM-DD)")
	flag.Parse()
	w, e := municipal.NewWindow(*startArg, *endArg)
	if e != nil {
		return e
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	pool, e := runtime.Open(ctx)
	if e != nil {
		return e
	}
	defer pool.Close()
	s, e := municipal.Fetch(ctx, &http.Client{Timeout: 25 * time.Second}, municipal.Layer, w)
	if e != nil {
		return e
	}
	r, e := municipal.Save(ctx, pool, s)
	if e != nil {
		return e
	}
	return json.NewEncoder(os.Stdout).Encode(r)
}
func main() {
	if e := run(); e != nil {
		log.Fatal(e)
	}
}
