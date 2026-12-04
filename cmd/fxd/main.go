// Command fxd downloads TCMB exchange rates and serves the dashboard and API.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/yusuftopal-eng/tcmb-fx-dashboard/internal/server"
	"github.com/yusuftopal-eng/tcmb-fx-dashboard/internal/store"
	"github.com/yusuftopal-eng/tcmb-fx-dashboard/internal/tcmb"
	fxweb "github.com/yusuftopal-eng/tcmb-fx-dashboard/web"
)

var version = "dev"

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	addr := flag.String("addr", env("FXD_ADDR", ":8080"), "listen address")
	dataDir := flag.String("data", env("FXD_DATA", "data"), "directory for downloaded bulletins")
	source := flag.String("source", env("FXD_SOURCE", "tcmb"), `"tcmb", "dir:<path>" (XML files) or "csv:<file>" (offline demo)`)
	days := flag.Int("days", 400, "days of history to keep in sync")
	interval := flag.Duration("interval", 15*time.Minute, "how often to check for new bulletins")
	flag.Parse()

	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log, *addr, *dataDir, *source, *days, *interval); err != nil {
		log.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger, addr, dataDir, source string, days int, interval time.Duration) error {
	st, err := store.Open(dataDir)
	if err != nil {
		return err
	}
	var src tcmb.Source = tcmb.NewHTTPSource()
	if dir, ok := strings.CutPrefix(source, "dir:"); ok {
		src = tcmb.DirSource{Dir: dir}
	}
	if file, ok := strings.CutPrefix(source, "csv:"); ok {
		if src, err = tcmb.LoadCSV(file); err != nil {
			return err
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	syncer := &tcmb.Syncer{Source: src, Repo: st, Concurrency: 4, Log: log}
	if now := os.Getenv("FXD_NOW"); now != "" { // pin "today" for the offline demo
		t, err := time.Parse(time.DateOnly, now)
		if err != nil {
			return err
		}
		syncer.Now = func() time.Time { return t.Add(18 * time.Hour) }
	}
	go syncer.Run(ctx, days, interval)

	srv := &http.Server{
		Addr:              addr,
		Handler:           (&server.Server{Store: st, Static: fxweb.Files, Log: log, Version: version}).Handler(),
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      15 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	errc := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", addr, "source", source, "stored", st.Len())
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("shutting down")
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
