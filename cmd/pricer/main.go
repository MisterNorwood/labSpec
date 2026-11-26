package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
	_ "time/tzdata"

	"pricer/internal/app"
	"pricer/internal/fetch"
	"pricer/internal/fx"
	"pricer/internal/logring"
	"pricer/internal/source"
	"pricer/internal/sources/ceneo"
	"pricer/internal/sources/olx"
	"pricer/internal/store"
	"pricer/internal/web"
)

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// healthcheck: distroless image has no curl.
func healthcheck() int {
	_, port, _ := strings.Cut(env("PRICER_ADDR", ":8080"), ":")
	resp, err := http.Get("http://127.0.0.1:" + port + "/healthz")
	if err != nil || resp.StatusCode != http.StatusOK {
		return 1
	}
	return 0
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "-healthcheck" {
		os.Exit(healthcheck())
	}
	ring := logring.New(300)
	log := slog.New(ring.Handler(slog.NewTextHandler(os.Stderr, nil)))
	if err := run(log, ring); err != nil && !errors.Is(err, context.Canceled) {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger, ring *logring.Ring) error {
	addr := env("PRICER_ADDR", ":8080")
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	st, err := store.Open(env("PRICER_DB", "pricer.db"))
	if err != nil {
		return err
	}
	defer st.Close()

	client := fetch.New()
	a := app.New(st, client, &fx.Rates{}, sources(client, st), log)
	a.ShipEstimate = shipEstimates
	a.Info = info
	for _, s := range a.Sources {
		if _, ok := info[s.Name()]; !ok {
			return fmt.Errorf("source %s: no info entry", s.Name())
		}
	}
	a.Events = ring
	client.HostHeader = a.HostHeader
	a.Quoter = olx.New(client, olx.PL)
	// Listing pages cycle 0..9; deeper pages hold low-shop-count products.
	a.Seed = func(ctx context.Context, round int) ([]source.Shop, error) {
		return ceneo.Directory(ctx, client, ceneo.TechCategories, round%10)
	}
	srv, err := web.New(a, env("PRICER_BASE_URL", "http://localhost"+addr))
	if err != nil {
		return err
	}
	hs := &http.Server{Addr: addr, Handler: srv.Handler(), ReadHeaderTimeout: 10 * time.Second}

	errc := make(chan error, 2)
	go func() { errc <- a.Run(ctx) }()
	go func() {
		log.Info("listening", "addr", addr, "sources", a.SourceNames())
		errc <- hs.ListenAndServe()
	}()
	select {
	case <-ctx.Done():
	case err = <-errc:
	}
	stop()
	sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return errors.Join(err, hs.Shutdown(sctx))
}
