// Command leafnet serves the genealogy web application.
package main

import (
	"context"
	"errors"
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/alexanderi96/leafnet/config"
	"github.com/alexanderi96/leafnet/db"
	"github.com/alexanderi96/leafnet/sessions"
	"github.com/alexanderi96/leafnet/views"
)

func main() {
	if err := run(); err != nil {
		slog.Error("leafnet stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	var configPath string
	flag.StringVar(&configPath, "config", "", "path to the TOML configuration file (default ~/.config/leafnet/config.toml, if it exists)")
	flag.StringVar(&configPath, "c", "", "shorthand for -config")
	flag.Parse()

	if configPath == "" {
		configPath = defaultConfigPath()
	}
	if err := config.Load(configPath); err != nil {
		return err
	}

	// The key comes from the environment only, so it does not show up in ps.
	secure := config.Config["cookie_secure"] != "false"
	if err := sessions.Init(os.Getenv("LEAFNET_SESSION_KEY"), secure); err != nil {
		return err
	}

	if err := db.Init(); err != nil {
		return err
	}
	defer db.Close()

	if err := views.LoadTemplates(); err != nil {
		return err
	}

	srv := &http.Server{
		Addr:              ":" + config.Config["leafnet_port"],
		Handler:           views.Routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errc := make(chan error, 1)
	go func() {
		slog.Info("leafnet listening", "addr", srv.Addr)
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}

	slog.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// defaultConfigPath returns ~/.config/leafnet/config.toml if it exists, or ""
// so that the configuration comes from the environment alone.
func defaultConfigPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	p := filepath.Join(home, ".config", "leafnet", "config.toml")
	if _, err := os.Stat(p); err != nil {
		return ""
	}
	return p
}
