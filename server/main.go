// Freejek's server: the ride-hailing API in ./fj and the web app, over Supabase's Postgres.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ptrkhh/freejek/server/fj"
	"github.com/ptrkhh/freejek/server/migrations"
	"github.com/ptrkhh/freejek/server/store"
)

func main() {
	publicDir := flag.String("publicDir", "", "the built web app to serve at /")
	addr := flag.String("http", "0.0.0.0:8090", "address to listen on")
	flag.Parse()
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	if err := run(log, *addr, *publicDir); err != nil {
		log.Error("stopped", "error", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger, addr, publicDir string) error {
	cfg := fj.ConfigFromEnv()
	cfg.PublicDir = publicDir
	db, err := store.Open(cfg.DatabaseURL, cfg.Schema, log)
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.Migrate(migrations.Files); err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	h, err := fj.Start(ctx, db, cfg)
	if err != nil {
		return err
	}
	srv := &http.Server{Addr: addr, Handler: h, ReadHeaderTimeout: 10 * time.Second, ReadTimeout: 2 * time.Minute,
		WriteTimeout: 2 * time.Minute, IdleTimeout: 2 * time.Minute}
	done := make(chan struct{})
	go func() { // let requests running finish before the database closes
		defer close(done)
		<-ctx.Done()
		shut, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shut)
	}()
	log.Info("serving", "addr", addr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	<-done
	return nil
}
