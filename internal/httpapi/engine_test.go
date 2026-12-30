package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/store"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/versioning"
)

func TestEngineRoutesRequireBearerToken(t *testing.T) {
	profiles, err := store.NewJSON(t.TempDir() + "/profiles.json")
	if err != nil {
		t.Fatal(err)
	}
	handler := NewWithEngine(profiles, versioning.Manifest{SchemaVersion: 1}, nil, "01234567890123456789012345678901")

	for _, authorization := range []string{"", "Bearer wrong", "Basic 01234567890123456789012345678901"} {
		req := httptest.NewRequest(http.MethodGet, "/api/engine/status", nil)
		if authorization != "" {
			req.Header.Set("Authorization", authorization)
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("authorization %q: status=%d body=%s", authorization, rec.Code, rec.Body.String())
		}
	}
}

func TestEngineRoutesFailClosedWhenNoEngineConfigured(t *testing.T) {
	profiles, err := store.NewJSON(t.TempDir() + "/profiles.json")
	if err != nil {
		t.Fatal(err)
	}
	token := "01234567890123456789012345678901"
	handler := NewWithEngine(profiles, versioning.Manifest{SchemaVersion: 1}, nil, token)
	req := httptest.NewRequest(http.MethodGet, "/api/engine/status", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}

func TestEngineRoutesDisabledWithoutToken(t *testing.T) {
	profiles, err := store.NewJSON(t.TempDir() + "/profiles.json")
	if err != nil {
		t.Fatal(err)
	}
	handler := NewWithEngine(profiles, versioning.Manifest{SchemaVersion: 1}, nil, "")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/engine/status", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
}
