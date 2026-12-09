package main

import (
	"context"
	"flag"
	"github.com/Salanuh77/landlord-atlas/internal/boston"
	"github.com/Salanuh77/landlord-atlas/internal/ingest"
	"github.com/Salanuh77/landlord-atlas/internal/mailnotify"
	"github.com/Salanuh77/landlord-atlas/internal/metrolist"
	"github.com/Salanuh77/landlord-atlas/internal/nychpd"
	"github.com/Salanuh77/landlord-atlas/internal/nyrentals"
	"github.com/Salanuh77/landlord-atlas/internal/privateobjects"
	"github.com/Salanuh77/landlord-atlas/internal/propertyphotos"
	"github.com/Salanuh77/landlord-atlas/internal/runtime"
	"github.com/Salanuh77/landlord-atlas/internal/shaamenities"
	"github.com/Salanuh77/landlord-atlas/internal/usdard"
	"github.com/Salanuh77/landlord-atlas/registry"
	"log"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	externalNYC := flag.Bool("external-nyc-scheduler", false, "delegate the NYC HPD and PLUTO schedule to an external job")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	p, e := runtime.Open(ctx)
	if e != nil {
		log.Fatal(e)
	}
	defer p.Close()
	list, e := registry.Load()
	if e != nil {
		log.Fatal(e)
	}
	src := map[string]registry.Source{}
	for _, s := range list {
		src[s.ID()] = s
	}
	c := ingest.NewClient()
	defer c.Close()
	w := ingest.Worker{DB: p, Client: c, Sources: src}
	done := make(chan struct{})
	go func() {
		defer close(done)
		if bucket := privateobjects.Configured(); bucket != nil {
			bucket.Run(ctx, p)
		}
	}()
	mailConfig, mailErr := mailnotify.Environment()
	if mailErr != nil {
		log.Printf("Staff email disabled: %v", mailErr)
		mailConfig = mailnotify.Config{}
	}
	mailStopped := make(chan struct{})
	go func() { defer close(mailStopped); mailnotify.Worker{DB: p, Config: mailConfig}.Run(ctx) }()
	verificationStopped := make(chan struct{})
	verificationConfig, err := mailnotify.VerificationEnvironment()
	if err != nil {
		log.Fatal(err)
	}
	verificationOrigin := ""
	if verificationConfig.Enabled {
		verificationOrigin, err = mailnotify.AccountOrigin(os.Getenv("PUBLIC_ORIGIN"))
		if err != nil {
			log.Fatal(err)
		}
	}
	go func() {
		defer close(verificationStopped)
		if verificationConfig.Enabled {
			mailnotify.VerificationWorker{DB: p, Origin: verificationOrigin, Sender: mailnotify.Sender{Config: verificationConfig}}.Run(ctx)
		}
	}()
	photosStopped := make(chan struct{})
	go func() {
		defer close(photosStopped)
		publishers := append(propertyphotos.Publishers(), propertyphotos.DiscoveryPublishers(p)...)
		photos := propertyphotos.Worker{DB: p, Client: propertyphotos.HTTPClient(p), Sources: publishers}
		photos.Run(ctx)
	}()
	nycStopped := make(chan struct{})
	go func() {
		defer close(nycStopped)
		if !*externalNYC {
			nychpd.Run(ctx, p)
		}
	}()
	bostonStopped := make(chan struct{})
	go func() { defer close(bostonStopped); boston.Run(ctx, p) }()
	metrolistStopped := make(chan struct{})
	go func() { defer close(metrolistStopped); metrolist.Run(ctx, p) }()
	nyRentalsStopped := make(chan struct{})
	go func() { defer close(nyRentalsStopped); nyrentals.Run(ctx, p) }()
	usdaStopped := make(chan struct{})
	go func() { defer close(usdaStopped); usdard.Run(ctx, p) }()
	amenitiesStopped := make(chan struct{})
	go func() { defer close(amenitiesStopped); shaamenities.Run(ctx, p) }()
	w.Run(ctx, 3)
	<-amenitiesStopped
	<-usdaStopped
	<-bostonStopped
	<-metrolistStopped
	<-nyRentalsStopped
	<-nycStopped
	<-photosStopped
	<-mailStopped
	<-verificationStopped
	<-done
}
