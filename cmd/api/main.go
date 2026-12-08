package main

import (
	"context"
	"errors"
	"github.com/Salanuh77/landlord-atlas/internal/api"
	"github.com/Salanuh77/landlord-atlas/internal/graph"
	"github.com/Salanuh77/landlord-atlas/internal/mailnotify"
	"github.com/Salanuh77/landlord-atlas/internal/ops"
	"github.com/Salanuh77/landlord-atlas/internal/readreplica"
	"github.com/Salanuh77/landlord-atlas/internal/runtime"
	"log/slog"
	"net/http"
	"net/netip"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	p, e := runtime.Open(ctx)
	if e != nil {
		return e
	}
	defer p.Close()
	readers, e := readreplica.Environment(ctx, p)
	if e != nil {
		return e
	}
	defer readers.Close()
	addr := os.Getenv("API_ADDR")
	if addr == "" {
		addr = "127.0.0.1:8787"
	}
	cfg := api.Config{ReadReplicas: readers, CookieSecure: os.Getenv("COOKIE_SECURE") != "false", ModeratorToken: os.Getenv("MODERATOR_TOKEN"), PublicOrigin: os.Getenv("PUBLIC_ORIGIN"), Extend: func(m *http.ServeMux, s *api.Server) { ops.Register(m, s); graph.Register(m, s.DB) }}
	if path := os.Getenv("CITY_AREA_MMDB"); path != "" {
		areas := &api.CityAreaFile{Path: path}
		defer areas.Close()
		cfg.AreaLookup = areas.Lookup
	}
	cfg.Google, e = api.ConfigureGoogle(ctx, os.Getenv("GOOGLE_CLIENT_ID"), os.Getenv("GOOGLE_CLIENT_SECRET"), cfg.PublicOrigin)
	if e != nil {
		return e
	}
	if raw := os.Getenv("AUTH_EMAIL_VERIFICATION"); raw != "" {
		cfg.EmailVerification, e = strconv.ParseBool(raw)
		if e != nil {
			return errors.New("AUTH_EMAIL_VERIFICATION must be true or false")
		}
	}
	if cfg.EmailVerification {
		if _, e = mailnotify.AccountOrigin(cfg.PublicOrigin); e != nil {
			return e
		}
	}
	for _, raw := range strings.Split(os.Getenv("TRUSTED_PROXY_CIDRS"), ",") {
		if raw = strings.TrimSpace(raw); raw == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(raw)
		if err != nil {
			return err
		}
		cfg.TrustedProxies = append(cfg.TrustedProxies, prefix)
	}
	srv := &http.Server{Addr: addr, Handler: api.New(p, cfg), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 20 * time.Second, WriteTimeout: 25 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 32 << 10}
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	slog.Info("API listening", "address", addr)
	select {
	case e := <-done:
		return e
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}
func main() {
	if e := run(); e != nil && !errors.Is(e, http.ErrServerClosed) {
		slog.Error("API stopped", "error", e)
		os.Exit(1)
	}
}
