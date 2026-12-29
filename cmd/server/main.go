package main

import (
	"log"
	"net/http"
	"os"
	"path/filepath"

	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/httpapi"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/store"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/versioning"
)

func main() {
	addr := env("SUS_ADDR", "127.0.0.1:8787")
	dataDir := env("SUS_DATA_DIR", "data")
	manifestPath := env("SUS_MANIFEST", "internal/versioning/manifest.json")

	if err := os.MkdirAll(dataDir, 0o700); err != nil {
		log.Fatalf("create data directory: %v", err)
	}
	profiles, err := store.NewJSON(filepath.Join(dataDir, "profiles.json"))
	if err != nil {
		log.Fatalf("initialize profile store: %v", err)
	}
	manifest, err := versioning.Load(manifestPath)
	if err != nil {
		log.Fatalf("load version manifest: %v", err)
	}

	handler := httpapi.New(profiles, manifest)
	log.Printf("SUS development server listening on http://%s", addr)
	log.Printf("data directory: %s", dataDir)
	log.Printf("loaded %d version records from %s", len(manifest.Versions), manifestPath)
	if err := http.ListenAndServe(addr, handler); err != nil {
		log.Fatal(err)
	}
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
