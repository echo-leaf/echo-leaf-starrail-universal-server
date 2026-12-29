package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/httpapi"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/store"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/versioning"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	addr := env("SUS_ADDR", "127.0.0.1:8787")
	if !isLoopbackAddress(addr) {
		logger.Error("refusing non-loopback bind; remote access requires authentication and TLS", "address", addr)
		os.Exit(1)
	}
	dataDir := env("SUS_DATA_DIR", "data")
	manifestPath := env("SUS_MANIFEST", "internal/versioning/manifest.json")

	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		logger.Error("create data directory", "error", err)
		os.Exit(1)
	}
	profiles, err := store.NewJSON(filepath.Join(dataDir, "profiles.json"))
	if err != nil {
		logger.Error("initialize profile store", "error", err)
		os.Exit(1)
	}
	manifest, err := versioning.Load(manifestPath)
	if err != nil {
		logger.Error("load version manifest", "error", err)
		os.Exit(1)
	}

	server := &http.Server{
		Addr:              addr,
		Handler:           httpapi.New(profiles, manifest),
		ReadHeaderTimeout: 5 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errCh := make(chan error, 1)
	go func() {
		logger.Info("SUS development server starting",
			"address", addr,
			"data_dir", dataDir,
			"version_records", len(manifest.Versions),
			"manifest", manifestPath,
		)
		errCh <- server.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("HTTP server stopped unexpectedly", "error", err)
			os.Exit(1)
		}
	case <-ctx.Done():
		logger.Info("shutdown signal received")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("graceful shutdown failed", "error", err)
			if closeErr := server.Close(); closeErr != nil {
				logger.Error("force close failed", "error", closeErr)
			}
			os.Exit(1)
		}
		logger.Info("SUS server stopped cleanly")
	}
}

func isLoopbackAddress(addr string) bool {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return false
	}
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
