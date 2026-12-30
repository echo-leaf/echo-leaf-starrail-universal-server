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

const testControlToken = "test-control-token-for-profile-api"

func testHandler(t *testing.T) http.Handler {
	t.Helper()
	profiles, err := store.NewJSON(t.TempDir() + "/profiles.json")
	if err != nil {
		t.Fatal(err)
	}
	return testHandlerWithProfiles(t, profiles)
}

func testHandlerWithProfiles(t *testing.T, profiles store.Profiles) http.Handler {
	t.Helper()
	manifest := versioning.Manifest{
		SchemaVersion: 1,
		Versions:      []versioning.Entry{{ID: "5.0", Status: "unsupported", Capabilities: []string{}}},
	}
	base := NewWithEngine(profiles, manifest, nil, testControlToken)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set("Authorization", "Bearer "+testControlToken)
		base.ServeHTTP(w, r)
	})
}

func TestRuntimeDiagnostics(t *testing.T) {
	r := httptest.NewRecorder()
	testHandler(t).ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/api/runtime", nil))
	if r.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", r.Code, r.Body.String())
	}
	var info struct {
		GOOS        string   `json:"goos"`
		GOARCH      string   `json:"goarch"`
		Class       string   `json:"class"`
		Termux      bool     `json:"termux"`
		PRootHint   bool     `json:"proot_hint"`
		Limitations []string `json:"limitations"`
	}
	if err := json.Unmarshal(r.Body.Bytes(), &info); err != nil {
		t.Fatal(err)
	}
	if info.GOOS == "" || info.GOARCH == "" || info.Class == "" {
		t.Fatalf("runtime diagnostics missing target fields: %#v", info)
	}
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

func TestGenericProfileDoesNotCollideWithPlayerNamespace(t *testing.T) {
	h := testHandler(t)
	playerBody := `{"schema_version":2,"id":"demo","display_name":"Player","level":1,"characters":[],"equipment":[],"inventory":[]}`
	playerPut := httptest.NewRecorder()
	h.ServeHTTP(playerPut, playerPutRequest("/api/player-profiles/demo", playerBody))
	if playerPut.Code != http.StatusOK {
		t.Fatalf("player put status=%d body=%s", playerPut.Code, playerPut.Body.String())
	}
	genericLookup := httptest.NewRecorder()
	h.ServeHTTP(genericLookup, httptest.NewRequest(http.MethodGet, "/api/profiles/player:demo", nil))
	if genericLookup.Code != http.StatusNotFound {
		t.Fatalf("generic API leaked player namespace: status=%d body=%s", genericLookup.Code, genericLookup.Body.String())
	}

	genericBody := `{"id":"player:demo","name":"Generic"}`
	genericPost := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/api/profiles", strings.NewReader(genericBody))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(genericPost, req)
	if genericPost.Code != http.StatusCreated {
		t.Fatalf("generic post status=%d body=%s", genericPost.Code, genericPost.Body.String())
	}
	genericGet := httptest.NewRecorder()
	h.ServeHTTP(genericGet, httptest.NewRequest(http.MethodGet, "/api/profiles/player:demo", nil))
	if genericGet.Code != http.StatusOK || !strings.Contains(genericGet.Body.String(), "Generic") {
		t.Fatalf("generic profile read failed: status=%d body=%s", genericGet.Code, genericGet.Body.String())
	}

	playerGet := httptest.NewRecorder()
	h.ServeHTTP(playerGet, httptest.NewRequest(http.MethodGet, "/api/player-profiles/demo", nil))
	if playerGet.Code != http.StatusOK || !strings.Contains(playerGet.Body.String(), "Player") {
		t.Fatalf("player record was affected: status=%d body=%s", playerGet.Code, playerGet.Body.String())
	}
}

func TestLegacyUnprefixedGenericProfileCanStillBeRead(t *testing.T) {
	profiles, err := store.NewJSON(t.TempDir() + "/profiles.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := profiles.Put("legacy", json.RawMessage(`{"id":"legacy","name":"Old"}`)); err != nil {
		t.Fatal(err)
	}
	h := testHandlerWithProfiles(t, profiles)
	r := httptest.NewRecorder()
	h.ServeHTTP(r, httptest.NewRequest(http.MethodGet, "/api/profiles/legacy", nil))
	if r.Code != http.StatusOK || !strings.Contains(r.Body.String(), "Old") {
		t.Fatalf("legacy read failed: status=%d body=%s", r.Code, r.Body.String())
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

func TestProfileEndpointsRequireAuthorization(t *testing.T) {
	profiles, err := store.NewJSON(t.TempDir() + "/profiles.json")
	if err != nil {
		t.Fatal(err)
	}
	h := NewWithEngine(profiles, versioning.Manifest{SchemaVersion: 1}, nil, testControlToken)
	cases := []struct {
		method string
		path   string
	}{
		{http.MethodPost, "/api/profiles"},
		{http.MethodGet, "/api/profiles/demo"},
		{http.MethodPut, "/api/player-profiles/demo"},
		{http.MethodGet, "/api/player-profiles/demo"},
		{http.MethodGet, "/api/player-profiles/demo/backups"},
		{http.MethodPost, "/api/player-profiles/demo/restore"},
		{http.MethodPost, "/api/admin/store/restore"},
	}
	for _, tc := range cases {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			r := httptest.NewRecorder()
			h.ServeHTTP(r, httptest.NewRequest(tc.method, tc.path, nil))
			if r.Code != http.StatusUnauthorized {
				t.Fatalf("status=%d body=%s", r.Code, r.Body.String())
			}
		})
	}
}

func TestProfileStoreRestoreRequiresAuthorizationAndConfirmation(t *testing.T) {
	path := t.TempDir() + "/profiles.json"
	profiles, err := store.NewJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := profiles.Put("p1", json.RawMessage(`{"version":1}`)); err != nil {
		t.Fatal(err)
	}
	if err := profiles.Put("p1", json.RawMessage(`{"version":2}`)); err != nil {
		t.Fatal(err)
	}
	manifest := versioning.Manifest{SchemaVersion: 1, Versions: []versioning.Entry{}}
	h := NewWithEngine(profiles, manifest, nil, "test-control-token")

	unauthorized := httptest.NewRecorder()
	unauthorizedReq := httptest.NewRequest(http.MethodPost, "/api/admin/store/restore", strings.NewReader(`{"confirm":"RESTORE_LAST_KNOWN_GOOD"}`))
	unauthorizedReq.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(unauthorized, unauthorizedReq)
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthorized restore status=%d body=%s", unauthorized.Code, unauthorized.Body.String())
	}

	unconfirmed := httptest.NewRecorder()
	unconfirmedReq := httptest.NewRequest(http.MethodPost, "/api/admin/store/restore", strings.NewReader(`{"confirm":"yes"}`))
	unconfirmedReq.Header.Set("Content-Type", "application/json")
	unconfirmedReq.Header.Set("Authorization", "Bearer test-control-token")
	h.ServeHTTP(unconfirmed, unconfirmedReq)
	if unconfirmed.Code != http.StatusBadRequest {
		t.Fatalf("unconfirmed restore status=%d body=%s", unconfirmed.Code, unconfirmed.Body.String())
	}

	restore := httptest.NewRecorder()
	restoreReq := httptest.NewRequest(http.MethodPost, "/api/admin/store/restore", strings.NewReader(`{"confirm":"RESTORE_LAST_KNOWN_GOOD"}`))
	restoreReq.Header.Set("Content-Type", "application/json")
	restoreReq.Header.Set("Authorization", "Bearer test-control-token")
	h.ServeHTTP(restore, restoreReq)
	if restore.Code != http.StatusOK {
		t.Fatalf("restore status=%d body=%s", restore.Code, restore.Body.String())
	}
	if !strings.Contains(restore.Body.String(), `"pre_restore_snapshot_created":true`) {
		t.Fatalf("restore response missing safety snapshot: %s", restore.Body.String())
	}
	got, ok, err := profiles.Get("p1")
	var restored struct {
		Version int `json:"version"`
	}
	if err != nil || !ok || json.Unmarshal(got, &restored) != nil || restored.Version != 1 {
		t.Fatalf("restored profile=%s ok=%v err=%v", got, ok, err)
	}
}
