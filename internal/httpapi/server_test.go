package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/store"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/versioning"
)

func testHandler(t *testing.T) http.Handler {
	t.Helper()
	profiles, err := store.NewJSON(t.TempDir() + "/profiles.json")
	if err != nil {
		t.Fatal(err)
	}
	manifest := versioning.Manifest{
		SchemaVersion: 1,
		Versions:      []versioning.Entry{{ID: "5.0", Status: "unsupported", Capabilities: []string{}}},
	}
	return New(profiles, manifest)
}

func TestHealth(t *testing.T) {
	r := httptest.NewRecorder()
	testHandler(t).ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/health", nil))
	if r.Code != http.StatusOK {
		t.Fatalf("status=%d", r.Code)
	}
}

func TestProfileRoundTrip(t *testing.T) {
	h := testHandler(t)
	createReq := httptest.NewRequest(http.MethodPost, "/api/profiles", strings.NewReader(`{"id":"demo","name":"Test"}`))
	createReq.Header.Set("Content-Type", "application/json")
	create := httptest.NewRecorder()
	h.ServeHTTP(create, createReq)
	if create.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", create.Code, create.Body.String())
	}
	get := httptest.NewRecorder()
	h.ServeHTTP(get, httptest.NewRequest(http.MethodGet, "/api/profiles/demo", nil))
	if get.Code != http.StatusOK {
		t.Fatalf("get status=%d body=%s", get.Code, get.Body.String())
	}
	var data map[string]any
	if err := json.Unmarshal(get.Body.Bytes(), &data); err != nil {
		t.Fatal(err)
	}
	if data["name"] != "Test" {
		t.Fatalf("unexpected profile: %#v", data)
	}
}

func TestVersionManifestEndpoints(t *testing.T) {
	h := testHandler(t)
	r := httptest.NewRecorder()
	h.ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/api/versions/5.0", nil))
	if r.Code != http.StatusOK {
		t.Fatalf("status=%d", r.Code)
	}
	if !strings.Contains(r.Body.String(), `"unsupported"`) {
		t.Fatalf("unexpected body: %s", r.Body.String())
	}
}
