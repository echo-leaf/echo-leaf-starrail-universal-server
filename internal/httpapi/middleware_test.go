package httpapi

import (
    "bytes"
    "log/slog"
    "net/http"
    "net/http/httptest"
    "strings"
    "testing"
)

func TestRequestLoggingSkipsRoutineSuccessAndKeepsServerErrors(t *testing.T) {
    var logs bytes.Buffer
    previous := slog.Default()
    slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
    t.Cleanup(func() { slog.SetDefault(previous) })

    handler := withRequestLogging(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        if r.URL.Path == "/failure" {
            http.Error(w, "failure", http.StatusInternalServerError)
            return
        }
        w.WriteHeader(http.StatusOK)
    }))

    success := httptest.NewRecorder()
    handler.ServeHTTP(success, httptest.NewRequest(http.MethodGet, "/health", nil))
    if success.Code != http.StatusOK {
        t.Fatalf("success status = %d, want %d", success.Code, http.StatusOK)
    }
    if logs.Len() != 0 {
        t.Fatalf("routine successful request unexpectedly logged: %s", logs.String())
    }

    failure := httptest.NewRecorder()
    handler.ServeHTTP(failure, httptest.NewRequest(http.MethodGet, "/failure", nil))
    if failure.Code != http.StatusInternalServerError {
        t.Fatalf("failure status = %d, want %d", failure.Code, http.StatusInternalServerError)
    }
    if !strings.Contains(logs.String(), "http request needs attention") || !strings.Contains(logs.String(), "/failure") {
        t.Fatalf("server error was not logged with request context: %s", logs.String())
    }
}
