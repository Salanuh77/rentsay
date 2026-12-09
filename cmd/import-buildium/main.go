package main

import (
	"context"
	"encoding/json"
	"flag"
	"io"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/Salanuh77/landlord-atlas/internal/partnerlistings"
	"github.com/Salanuh77/landlord-atlas/internal/runtime"
)

func main() {
	revoke := flag.Bool("revoke", false, "retire an agreement using only License.State and License.ID")
	flag.Parse()
	var a partnerlistings.BuildiumAgreement
	const max = 2 << 20
	input := &io.LimitedReader{R: os.Stdin, N: max + 1}
	decoder := json.NewDecoder(input)
	decoder.DisallowUnknownFields()
	if decoder.Decode(&a) != nil || decoder.Decode(new(any)) != io.EOF || input.N == 0 {
		log.Fatal("Expected one Buildium agreement JSON document up to 2 MiB on stdin")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Minute)
	defer cancel()
	db, err := runtime.Open(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()
	if *revoke {
		if err := partnerlistings.RevokeBuildium(ctx, db, a.License.State, a.License.ID); err != nil {
			log.Fatal(err)
		}
		log.Print("Retired Buildium agreement")
		return
	}
	count, err := partnerlistings.SyncBuildium(ctx, db, &http.Client{Timeout: 25 * time.Second}, a)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Published %d manager-authorized rental listings", count)
}
