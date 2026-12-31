//go:build android || linux

package runtimeinfo

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDetectStorageReportsFilesystemCapacity(t *testing.T) {
	info, err := detectStorage(t.TempDir())
	if err != nil {
		t.Fatalf("detectStorage: %v", err)
	}
	if info == nil || info.TotalBytes == 0 {
		t.Fatalf("expected non-zero filesystem capacity, got %#v", info)
	}
	if info.AvailableBytes > info.FreeBytes || info.FreeBytes > info.TotalBytes {
		t.Fatalf("inconsistent filesystem capacity: %#v", info)
	}
}

func TestDetectUsesConfiguredDataDirectoryWithoutExposingPath(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("SUS_DATA_DIR", dir)
	info := Detect()
	if info.Storage == nil {
		t.Skip("filesystem capacity is unavailable on this platform")
	}
	if info.Storage.TotalBytes == 0 {
		t.Fatal("expected storage capacity")
	}
	encoded, err := json.Marshal(info)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), dir) {
		t.Fatal("runtime information must not expose the data directory path")
	}
}
