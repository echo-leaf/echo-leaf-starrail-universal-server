package main

import (
	"encoding/json"
	"errors"
	"flag"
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

func TestParseListenAddress(t *testing.T) {
	tests := []struct {
		name    string
		args    []string
		env     string
		want    string
		wantErr bool
	}{
		{name: "default", want: "127.0.0.1:8788"},
		{name: "environment fallback", env: "127.0.0.1:8790", want: "127.0.0.1:8790"},
		{name: "flag overrides environment", args: []string{"--addr", "127.0.0.1:8789"}, env: "127.0.0.1:8790", want: "127.0.0.1:8789"},
		{name: "reject public bind", args: []string{"--addr", "0.0.0.0:8788"}, wantErr: true},
		{name: "reject unknown flag", args: []string{"--unknown"}, wantErr: true},
		{name: "reject positional argument", args: []string{"extra"}, wantErr: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := parseListenAddress(test.args, test.env)
			if (err != nil) != test.wantErr {
				t.Fatalf("parseListenAddress() error=%v, wantErr=%v", err, test.wantErr)
			}
			if err == nil && got != test.want {
				t.Fatalf("parseListenAddress()=%q, want %q", got, test.want)
			}
		})
	}
}

func TestParseListenAddressHelp(t *testing.T) {
	_, err := parseListenAddress([]string{"--help"}, "")
	if !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("parseListenAddress(--help) error=%v, want flag.ErrHelp", err)
	}
}
