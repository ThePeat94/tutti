// Command server runs Tutti: the API, the web app and the sync engine.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ThePeat94/spotify-sync/internal/config"
	"github.com/ThePeat94/spotify-sync/internal/httpapi"
	"github.com/ThePeat94/spotify-sync/internal/store"
)

const shutdownTimeout = 5 * time.Second

func main() {
	run := serve
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		run = healthcheck
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func serve(ctx context.Context) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return fmt.Errorf("invalid settings:\n%w", err)
	}
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))

	db, err := store.Open(ctx, cfg.DatabaseURL, cfg.AppSecret)
	if err != nil {
		return err
	}
	defer db.Close()

	server := &http.Server{
		Addr: cfg.ListenAddr,
		Handler: httpapi.NewHandler(httpapi.Dependencies{
			Log:       log,
			StaticDir: cfg.StaticDir,
			Ping:      db.Ping,
		}),
		ReadHeaderTimeout: 10 * time.Second,
	}
	return listen(ctx, server, log, cfg.PublicURL.String())
}

func listen(ctx context.Context, server *http.Server, log *slog.Logger, publicURL string) error {
	failed := make(chan error, 1)
	go func() { failed <- server.ListenAndServe() }()
	log.Info("Tutti is running", "url", publicURL, "listen", server.Addr)

	select {
	case err := <-failed:
		return err
	case <-ctx.Done():
	}
	log.Info("shutting down")
	timeout, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := server.Shutdown(timeout); err != nil && !errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return nil
}

// healthcheck exists because the container image has no shell and no curl.
func healthcheck(ctx context.Context) error {
	addr := os.Getenv("LISTEN_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	if addr[0] == ':' {
		addr = "127.0.0.1" + addr
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+addr+"/api/health", nil)
	if err != nil {
		return err
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("health check returned %s", response.Status)
	}
	return nil
}
