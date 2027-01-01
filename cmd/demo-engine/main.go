package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime"
	"syscall"
	"time"
)

type info struct {
	Service string `json:"service"`
	Status  string `json:"status"`
	GOOS    string `json:"goos"`
	GOARCH  string `json:"goarch"`
	Go      string `json:"go_version"`
}

func handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, info{
			Service: "sus-demo-engine", Status: "ready",
			GOOS: runtime.GOOS, GOARCH: runtime.GOARCH, Go: runtime.Version(),
		})
	})
	mux.HandleFunc("GET /", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{
			"service": "SUS generic demo engine",
			"purpose": "process-hosting smoke test; not a game server",
			"health":  "/health",
		})
	})
	return mux
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(value)
}

func parseListenAddress(args []string, envAddress string) (string, error) {
	defaultAddress := envAddress
	if defaultAddress == "" {
		defaultAddress = "127.0.0.1:8788"
	}
	flags := flag.NewFlagSet("sus-demo-engine", flag.ContinueOnError)
	address := flags.String("addr", defaultAddress, "loopback address to listen on")
	if err := flags.Parse(args); err != nil {
		return "", err
	}
	if flags.NArg() != 0 {
		return "", fmt.Errorf("unexpected positional arguments")
	}
	if !loopback(*address) {
		return "", fmt.Errorf("refusing non-loopback bind address %q", *address)
	}
	return *address, nil
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	addr, err := parseListenAddress(os.Args[1:], os.Getenv("SUS_DEMO_ADDR"))
	if errors.Is(err, flag.ErrHelp) {
		return
	}
	if err != nil {
		logger.Error("invalid demo engine arguments", "error", err)
		os.Exit(2)
	}
	server := &http.Server{
		Addr: addr, Handler: handler(),
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       30 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, 1)
	go func() {
		logger.Info("demo engine starting", "address", addr)
		errCh <- server.ListenAndServe()
	}()
	select {
	case err := <-errCh:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("demo engine stopped unexpectedly", "error", err)
			os.Exit(1)
		}
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := server.Shutdown(shutdownCtx); err != nil {
			logger.Error("demo engine shutdown failed", "error", err)
			_ = server.Close()
			os.Exit(1)
		}
		logger.Info("demo engine stopped")
	}
}

func loopback(addr string) bool {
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
