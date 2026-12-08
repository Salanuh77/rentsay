package main

import (
	"context"
	"flag"
	"github.com/Salanuh77/landlord-atlas/internal/provider"
	"github.com/Salanuh77/landlord-atlas/internal/runtime"
	"log"
	"os"
)

func main() {
	var l provider.License
	flag.StringVar(&l.ID, "provider", "", "stable provider key")
	flag.StringVar(&l.State, "state", "", "state abbreviation")
	flag.StringVar(&l.Title, "title", "", "public source title")
	flag.StringVar(&l.URL, "source", "", "public source URL")
	flag.StringVar(&l.Terms, "terms", "", "rights or contract reference URL")
	flag.Parse()
	ctx := context.Background()
	p, e := runtime.Open(ctx)
	if e != nil {
		log.Fatal(e)
	}
	defer p.Close()
	n, e := provider.Import(ctx, p, l, os.Stdin)
	if e != nil {
		log.Fatal(e)
	}
	log.Printf("Committed %d source rows", n)
}
