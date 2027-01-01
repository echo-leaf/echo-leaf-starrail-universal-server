package httpapi

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/instance"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/instanceruntime"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/store"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/versioning"
)

const instanceTestToken = "01234567890123456789012345678901"

func newInstanceTestHandler(t *testing.T) http.Handler {
	t.Helper()
	profiles, err := store.NewJSON(t.TempDir() + "/profiles.json")
	if err != nil {
		t.Fatal(err)
	}
	repository, err := instance.NewRepository(profiles)
	if err != nil {
		t.Fatal(err)
	}
	return NewWithInstances(profiles, versioning.Manifest{SchemaVersion: 1}, nil, instanceTestToken, repository)
}

func instanceRequest(method, path, body string, authorized bool) *http.Request {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if authorized {
		request.Header.Set("Authorization", "Bearer "+instanceTestToken)
	}
	return request
}

func TestInstanceRoutesRequireBearerToken(t *testing.T) {
	handler := newInstanceTestHandler(t)
	requests := []*http.Request{
		httptest.NewRequest(http.MethodGet, "/api/instances", nil),
		httptest.NewRequest(http.MethodPost, "/api/instances", strings.NewReader(`{"id":"one","name":"One","profile_id":"demo"}`)),
		httptest.NewRequest(http.MethodGet, "/api/instances/one", nil),
		httptest.NewRequest(http.MethodPut, "/api/instances/one/desired", strings.NewReader(`{"desired_state":"running"}`)),
	}
	for _, request := range requests {
		if request.Method != http.MethodGet {
			request.Header.Set("Content-Type", "application/json")
		}
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, request)
		if recorder.Code != http.StatusUnauthorized {
			t.Errorf("%s %s status=%d body=%s; want 401", request.Method, request.URL.Path, recorder.Code, recorder.Body.String())
		}
	}
}

func TestInstanceRoutesCreateListGetAndSetDesired(t *testing.T) {
	handler := newInstanceTestHandler(t)

	create := httptest.NewRecorder()
	handler.ServeHTTP(create, instanceRequest(http.MethodPost, "/api/instances", `{"id":"world-1","name":"World One","profile_id":"demo-v1"}`, true))
	if create.Code != http.StatusCreated || !strings.Contains(create.Body.String(), `"observed_state":"created"`) {
		t.Fatalf("create status=%d body=%s", create.Code, create.Body.String())
	}

	list := httptest.NewRecorder()
	handler.ServeHTTP(list, instanceRequest(http.MethodGet, "/api/instances", "", true))
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), "world-1") {
		t.Fatalf("list status=%d body=%s", list.Code, list.Body.String())
	}

	get := httptest.NewRecorder()
	handler.ServeHTTP(get, instanceRequest(http.MethodGet, "/api/instances/world-1", "", true))
	if get.Code != http.StatusOK || !strings.Contains(get.Body.String(), "World One") {
		t.Fatalf("get status=%d body=%s", get.Code, get.Body.String())
	}

	desired := httptest.NewRecorder()
	handler.ServeHTTP(desired, instanceRequest(http.MethodPut, "/api/instances/world-1/desired", `{"desired_state":"running"}`, true))
	if desired.Code != http.StatusOK || !strings.Contains(desired.Body.String(), `"desired_state":"running"`) {
		t.Fatalf("set desired status=%d body=%s", desired.Code, desired.Body.String())
	}
	if strings.Contains(desired.Body.String(), `"observed_state":"running"`) {
		t.Fatalf("setting desired state must not claim the process is running: %s", desired.Body.String())
	}

	invalidDesired := httptest.NewRecorder()
	handler.ServeHTTP(invalidDesired, instanceRequest(http.MethodPut, "/api/instances/world-1/desired", `{"desired_state":"restart"}`, true))
	if invalidDesired.Code != http.StatusBadRequest {
		t.Fatalf("invalid desired status=%d body=%s; want 400", invalidDesired.Code, invalidDesired.Body.String())
	}
}

func TestInstanceRoutesValidateBodiesAndIDs(t *testing.T) {
	handler := newInstanceTestHandler(t)
	for _, body := range []string{
		`{"id":"bad/id","name":"Bad","profile_id":"demo"}`,
		`{"id":"missing-name","profile_id":"demo"}`,
		`{"id":"unknown","name":"Unknown","profile_id":"demo","executable":"/bin/sh"}`,
	} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, instanceRequest(http.MethodPost, "/api/instances", body, true))
		if recorder.Code != http.StatusBadRequest {
			t.Errorf("create body %s status=%d body=%s; want 400", body, recorder.Code, recorder.Body.String())
		}
	}

}

func TestInstanceRoutesFailClosedWhenRepositoryMissing(t *testing.T) {
	profiles, err := store.NewJSON(t.TempDir() + "/profiles.json")
	if err != nil {
		t.Fatal(err)
	}
	handler := NewWithEngine(profiles, versioning.Manifest{SchemaVersion: 1}, nil, instanceTestToken)
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, instanceRequest(http.MethodGet, "/api/instances", "", true))
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s; want 503", recorder.Code, recorder.Body.String())
	}
}

func TestInstanceRoutesReturnNotFoundAndConflict(t *testing.T) {
	handler := newInstanceTestHandler(t)
	missing := httptest.NewRecorder()
	handler.ServeHTTP(missing, instanceRequest(http.MethodGet, "/api/instances/missing", "", true))
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing status=%d body=%s", missing.Code, missing.Body.String())
	}
	body := `{"id":"duplicate","name":"Duplicate","profile_id":"demo"}`
	for i := 0; i < 2; i++ {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, instanceRequest(http.MethodPost, "/api/instances", body, true))
		want := http.StatusCreated
		if i == 1 {
			want = http.StatusConflict
		}
		if recorder.Code != want {
			t.Fatalf("create attempt %d status=%d body=%s; want %d", i+1, recorder.Code, recorder.Body.String(), want)
		}
	}
}

func TestInstanceRuntimeErrorReportsUnsupportedRuntimeAsConflict(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeInstanceRuntimeError(recorder, instanceruntime.ErrUnsupportedRuntime)
	if recorder.Code != http.StatusConflict {
		t.Fatalf("status=%d body=%s; want 409", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "does not support this device runtime") {
		t.Fatalf("response must explain runtime incompatibility: %s", recorder.Body.String())
	}
}

func TestInstanceRuntimeErrorIncludesAuthenticatedDiagnosticDetail(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeInstanceRuntimeError(recorder, errors.New("start managed engine: permission denied"))
	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("status=%d body=%s; want 500", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), `"detail":"start managed engine: permission denied"`) {
		t.Fatalf("response must include actionable runtime detail: %s", recorder.Body.String())
	}
}

func TestInstanceRuntimeErrorReportsUncertainCommit(t *testing.T) {
	recorder := httptest.NewRecorder()
	writeInstanceRuntimeError(recorder, store.ErrCommitUncertain)
	if recorder.Code != http.StatusServiceUnavailable {
		t.Fatalf("status=%d body=%s; want 503", recorder.Code, recorder.Body.String())
	}
	if !strings.Contains(recorder.Body.String(), "query this instance by ID before retrying") {
		t.Fatalf("response must instruct callers to query before retrying: %s", recorder.Body.String())
	}
}
