package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHealthEndpointReportsReady(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var got info
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Service != "sus-demo-engine" || got.Status != "ready" || got.GOOS == "" || got.GOARCH == "" {
		t.Fatalf("unexpected health payload: %+v", got)
	}
}

func TestLoopbackBindGuard(t *testing.T) {
	for _, test := range []struct {
		addr string
		want bool
	}{
		{"127.0.0.1:8788", true},
		{"[::1]:8788", true},
		{"localhost:8788", true},
		{"0.0.0.0:8788", false},
		{"192.168.1.2:8788", false},
		{"bad-address", false},
	} {
		if got := loopback(test.addr); got != test.want {
			t.Errorf("loopback(%q)=%v, want %v", test.addr, got, test.want)
		}
	}
}
