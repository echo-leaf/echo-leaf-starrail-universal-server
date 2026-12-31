//go:build android || linux

package runtimeinfo

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestHasLowStorage(t *testing.T) {
	threshold := uint64(512 << 20)
	if !HasLowStorage(Info{Storage: &StorageInfo{AvailableBytes: threshold - 1}}, threshold) {
		t.Fatal("expected low-storage warning below threshold")
	}
	if HasLowStorage(Info{Storage: &StorageInfo{AvailableBytes: threshold}}, threshold) {
		t.Fatal("did not expect warning at threshold")
	}
	if HasLowStorage(Info{}, threshold) {
		t.Fatal("missing storage data must be treated as unknown")
	}
}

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
