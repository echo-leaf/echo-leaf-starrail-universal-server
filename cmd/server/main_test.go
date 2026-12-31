package main

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestIsLoopbackAddress(t *testing.T) {
	for _, addr := range []string{"127.0.0.1:8787", "localhost:8787", "[::1]:8787"} {
		if !isLoopbackAddress(addr) {
			t.Errorf("expected %q to be loopback", addr)
		}
	}
	for _, addr := range []string{"0.0.0.0:8787", ":8787", "192.0.2.1:8787", "bad-address"} {
		if isLoopbackAddress(addr) {
			t.Errorf("expected %q not to be loopback", addr)
		}
	}
}


func TestCheckWritableDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := checkWritableDirectory(dir); err != nil {
		t.Fatalf("writable directory rejected: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("temporary preflight file was not removed: %v", entries)
	}
}

func TestCheckWritableDirectoryRejectsMissingDirectory(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "does-not-exist")
	if err := checkWritableDirectory(missing); err == nil {
		t.Fatal("expected missing directory to fail writable preflight")
	}
}

func TestAndroidABIReportsBuildTarget(t *testing.T) {
	want := "not-android"
	if runtime.GOOS == "android" {
		switch runtime.GOARCH {
		case "arm64":
			want = "arm64-v8a"
		case "arm":
			want = "armeabi-v7a"
		case "386":
			want = "x86"
		case "amd64":
			want = "x86_64"
		default:
			want = "unknown"
		}
	}
	if got := androidABI(); got != want {
		t.Fatalf("androidABI()=%q, want %q", got, want)
	}
}
