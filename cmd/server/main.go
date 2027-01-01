package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"syscall"
	"time"

	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/engineprofile"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/httpapi"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/instance"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/instanceruntime"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/runtimeinfo"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/serverlock"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/store"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/supervisor"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/versioning"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	logger.Info("runtime platform", "goos", runtime.GOOS, "goarch", runtime.GOARCH, "android_abi", androidABI(), "go_version", runtime.Version())
	addr := env("SUS_ADDR", "127.0.0.1:8787")
	if !isLoopbackAddress(addr) {
		logger.Error("refusing non-loopback bind; remote access requires authentication and TLS", "address", addr)
		os.Exit(1)
	}
	dataDir := env("SUS_DATA_DIR", "data")
	manifestPath := env("SUS_MANIFEST", "internal/versioning/manifest.json")

	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		logger.Error("create data directory", "path", dataDir, "error", err)
		os.Exit(1)
	}
	if err := checkWritableDirectory(dataDir); err != nil {
		logger.Error("data directory is not writable; choose a Termux-private writable path", "path", dataDir, "error", err)
		os.Exit(1)
	}
	dataLock, err := serverlock.Acquire(filepath.Join(dataDir, ".sus-server.lock"))
	if err != nil {
		logger.Error("cannot use SUS data directory", "error", err, "hint", "stop the other SUS process or choose a separate SUS_DATA_DIR")
		os.Exit(1)
	}
	defer func() {
		if err := dataLock.Close(); err != nil {
			logger.Warn("release SUS data-directory lock", "error", err)
		}
	}()
	storageInfo := runtimeinfo.Detect()
	if runtimeinfo.HasLowStorage(storageInfo, runtimeinfo.DefaultMinimumAvailableBytes) {
		logger.Warn("low available storage; backups and engine data may fail", "available_bytes", storageInfo.Storage.AvailableBytes, "warning_threshold_bytes", runtimeinfo.DefaultMinimumAvailableBytes)
	}
	profiles, err := store.NewJSON(filepath.Join(dataDir, "profiles.json"))
	if err != nil {
		logger.Error("initialize profile store", "error", err)
		os.Exit(1)
	}

	instances, err := instance.NewRepository(profiles)
	if err != nil {
		logger.Error("initialize instance repository", "error", err)
		os.Exit(1)
	}
	engineProfiles, err := engineprofile.NewRepository(profiles)
	if err != nil {
		logger.Error("initialize engine profile repository", "error", err)
		os.Exit(1)
	}
	var instanceRuntime *instanceruntime.Manager
	if engineRoot := os.Getenv("SUS_ENGINE_ROOT"); engineRoot != "" {
		instanceRuntime, err = instanceruntime.New(instances, engineProfiles, engineRoot)
		if err != nil {
			logger.Error("initialize per-instance runtime", "error", err)
			os.Exit(1)
		}
		logger.Info("per-instance runtime configured", "engine_root", engineRoot)
	}
	manifest, err := versioning.Load(manifestPath)
	if err != nil {
		logger.Error("load version manifest", "error", err)
		os.Exit(1)
	}

	var engine *supervisor.Manager
	controlToken := os.Getenv("SUS_CONTROL_TOKEN")
	if enginePath := os.Getenv("SUS_ENGINE_PATH"); enginePath != "" {
		if len(controlToken) < 32 {
			logger.Error("SUS_CONTROL_TOKEN must contain at least 32 characters when an engine is configured")
			os.Exit(1)
		}
		var args []string
		if rawArgs := os.Getenv("SUS_ENGINE_ARGS_JSON"); rawArgs != "" {
			if err := json.Unmarshal([]byte(rawArgs), &args); err != nil {
				logger.Error("SUS_ENGINE_ARGS_JSON must be a JSON string array", "error", err)
				os.Exit(1)
			}
		}
		engine, err = supervisor.New(supervisor.Config{
			Executable: enginePath,
			Args:       args,
			Dir:        os.Getenv("SUS_ENGINE_DIR"),
		})
		if err != nil {
			logger.Error("configure managed engine", "error", err)
			os.Exit(1)
		}
		logger.Info("managed engine configured", "executable", enginePath, "args_count", len(args))
	}

	recovered, err := instances.MarkForRecovery()
	if err != nil {
		logger.Error("mark instances for startup recovery", "error", err)
		os.Exit(1)
	}
	if recovered > 0 {
		logger.Warn("instances require explicit runtime reconciliation after restart", "count", recovered)
	}

	server := &http.Server{
		Addr:              addr,
		Handler:           httpapi.NewWithRuntime(profiles, manifest, engine, controlToken, instances, engineProfiles, instanceRuntime),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
		MaxHeaderBytes:    1 << 20,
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
			closeInstanceRuntime(logger, instanceRuntime)
			if engine != nil {
				if closeErr := engine.Close(); closeErr != nil {
					logger.Error("managed engine shutdown failed", "error", closeErr)
				}
			}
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
			closeInstanceRuntime(logger, instanceRuntime)
			if engine != nil {
				if engineErr := engine.Close(); engineErr != nil {
					logger.Error("managed engine shutdown failed", "error", engineErr)
				}
			}
			os.Exit(1)
		}
		closeInstanceRuntime(logger, instanceRuntime)
		if engine != nil {
			if err := engine.Close(); err != nil {
				logger.Error("managed engine shutdown failed", "error", err)
			} else {
				logger.Info("managed engine stopped")
			}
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

func closeInstanceRuntime(logger *slog.Logger, runtime *instanceruntime.Manager) {
	if runtime == nil {
		return
	}
	if err := runtime.Close(); err != nil {
		logger.Error("instance runtime shutdown failed", "error", err)
	} else {
		logger.Info("instance runtime stopped")
	}
}

func androidABI() string {
	if runtime.GOOS != "android" {
		return "not-android"
	}
	switch runtime.GOARCH {
	case "arm64":
		return "arm64-v8a"
	case "arm":
		return "armeabi-v7a"
	case "386":
		return "x86"
	case "amd64":
		return "x86_64"
	default:
		return "unknown"
	}
}

func checkWritableDirectory(dir string) error {
	file, err := os.CreateTemp(dir, ".sus-write-check-*")
	if err != nil {
		return err
	}
	name := file.Name()
	if err := file.Close(); err != nil {
		_ = os.Remove(name)
		return err
	}
	if err := os.Remove(name); err != nil {
		return err
	}
	return nil
}
