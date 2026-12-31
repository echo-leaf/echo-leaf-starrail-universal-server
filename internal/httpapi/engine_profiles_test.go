package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/engineprofile"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/instance"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/store"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/versioning"
)

func newEngineProfileTestHandler(t *testing.T) http.Handler {
	t.Helper()
	profiles, err := store.NewJSON(t.TempDir() + "/profiles.json")
	if err != nil {
		t.Fatal(err)
	}
	instances, err := instance.NewRepository(profiles)
	if err != nil {
		t.Fatal(err)
	}
	engineProfiles, err := engineprofile.NewRepository(profiles)
	if err != nil {
		t.Fatal(err)
	}
	return NewWithRepositories(profiles, versioning.Manifest{SchemaVersion: 1}, nil, instanceTestToken, instances, engineProfiles)
}

func TestEngineProfileRoutesRequireBearerToken(t *testing.T) {
	handler := newEngineProfileTestHandler(t)
	for _, request := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/api/engine-profiles", nil),
		httptest.NewRequest(http.MethodPost, "/api/engine-profiles", strings.NewReader("{}")),
		httptest.NewRequest(http.MethodGet, "/api/engine-profiles/demo-engine", nil),
	} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusUnauthorized {
			t.Errorf("%s %s status=%d; want 401", request.Method, request.URL.Path, recorder.Code)
		}
	}
}

func TestEngineProfileRoutesCreateGetListAndValidateInstanceReference(t *testing.T) {
	handler := newEngineProfileTestHandler(t)
	profileBody := `{"schema_version":1,"id":"demo-engine","version":"1.0.0","license":"MIT","runtime":{"goos":["android"],"goarch":["arm64"]},"artifact":{"url":"https://example.org/engine.tar.gz","revision":"v1.0.0","sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"launch":{"executable":"bin/engine"},"readiness":{"kind":"process","timeout_seconds":10},"stop":{"timeout_seconds":10}}`

	missingInstance := httptest.NewRecorder()
	handler.ServeHTTP(missingInstance, instanceRequest(http.MethodPost, "/api/instances", `{"id":"world","name":"World","profile_id":"missing"}`, true))
	if missingInstance.Code != http.StatusBadRequest {
		t.Fatalf("unknown profile instance status=%d body=%s; want 400", missingInstance.Code, missingInstance.Body.String())
	}

	create := httptest.NewRecorder()
	handler.ServeHTTP(create, instanceRequest(http.MethodPost, "/api/engine-profiles", profileBody, true))
	if create.Code != http.StatusCreated {
		t.Fatalf("create profile status=%d body=%s", create.Code, create.Body.String())
	}

	get := httptest.NewRecorder()
	handler.ServeHTTP(get, instanceRequest(http.MethodGet, "/api/engine-profiles/demo-engine", "", true))
	if get.Code != http.StatusOK || !strings.Contains(get.Body.String(), "demo-engine") {
		t.Fatalf("get profile status=%d body=%s", get.Code, get.Body.String())
	}

	list := httptest.NewRecorder()
	handler.ServeHTTP(list, instanceRequest(http.MethodGet, "/api/engine-profiles", "", true))
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), "demo-engine") {
		t.Fatalf("list profiles status=%d body=%s", list.Code, list.Body.String())
	}

	createInstance := httptest.NewRecorder()
	handler.ServeHTTP(createInstance, instanceRequest(http.MethodPost, "/api/instances", `{"id":"world","name":"World","profile_id":"demo-engine"}`, true))
	if createInstance.Code != http.StatusCreated {
		t.Fatalf("create instance status=%d body=%s", createInstance.Code, createInstance.Body.String())
	}
}

func TestEngineProfileRouteRejectsInvalidAndDuplicateProfiles(t *testing.T) {
	handler := newEngineProfileTestHandler(t)
	profileBody := `{"schema_version":1,"id":"demo-engine","version":"1.0.0","license":"MIT","runtime":{"goos":["android"],"goarch":["arm64"]},"artifact":{"url":"http://example.org/engine.tar.gz","revision":"v1.0.0","sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"launch":{"executable":"bin/engine"},"readiness":{"kind":"process","timeout_seconds":10},"stop":{"timeout_seconds":10}}`
	invalid := httptest.NewRecorder()
	handler.ServeHTTP(invalid, instanceRequest(http.MethodPost, "/api/engine-profiles", profileBody, true))
	if invalid.Code != http.StatusBadRequest {
		t.Fatalf("invalid profile status=%d body=%s; want 400", invalid.Code, invalid.Body.String())
	}
	profileBody = strings.Replace(profileBody, "http://", "https://", 1)
	for i := 0; i < 2; i++ {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, instanceRequest(http.MethodPost, "/api/engine-profiles", profileBody, true))
		want := http.StatusCreated
		if i == 1 {
			want = http.StatusConflict
		}
		if recorder.Code != want {
			t.Fatalf("create attempt %d status=%d body=%s; want %d", i+1, recorder.Code, recorder.Body.String(), want)
		}
	}
}


type uncertainEngineProfileStore struct {
	store.Profiles
}

func (s uncertainEngineProfileStore) Put(id string, value json.RawMessage) error {
	if err := s.Profiles.Put(id, value); err != nil {
		return err
	}
	return store.ErrCommitUncertain
}

func TestEngineProfileCreateReportsUncertainCommitAndCanBeQueried(t *testing.T) {
	profiles, err := store.NewJSON(t.TempDir() + "/profiles.json")
	if err != nil {
		t.Fatal(err)
	}
	instances, err := instance.NewRepository(profiles)
	if err != nil {
		t.Fatal(err)
	}
	engineProfiles, err := engineprofile.NewRepository(uncertainEngineProfileStore{Profiles: profiles})
	if err != nil {
		t.Fatal(err)
	}
	handler := NewWithRepositories(profiles, versioning.Manifest{SchemaVersion: 1}, nil, instanceTestToken, instances, engineProfiles)
	profileBody := `{"schema_version":1,"id":"uncertain-engine","version":"1.0.0","license":"MIT","runtime":{"goos":["android"],"goarch":["arm64"]},"artifact":{"url":"https://example.org/engine.tar.gz","revision":"v1.0.0","sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},"launch":{"executable":"bin/engine"},"readiness":{"kind":"process","timeout_seconds":10},"stop":{"timeout_seconds":10}}`

	create := httptest.NewRecorder()
	handler.ServeHTTP(create, instanceRequest(http.MethodPost, "/api/engine-profiles", profileBody, true))
	if create.Code != http.StatusServiceUnavailable {
		t.Fatalf("create status=%d body=%s; want 503", create.Code, create.Body.String())
	}
	if !errors.Is(func() error { return store.ErrCommitUncertain }(), store.ErrCommitUncertain) {
		t.Fatal("sentinel sanity check failed")
	}

	get := httptest.NewRecorder()
	handler.ServeHTTP(get, instanceRequest(http.MethodGet, "/api/engine-profiles/uncertain-engine", "", true))
	if get.Code != http.StatusOK || !strings.Contains(get.Body.String(), "uncertain-engine") {
		t.Fatalf("query after uncertain commit status=%d body=%s; want stored profile", get.Code, get.Body.String())
	}
}
