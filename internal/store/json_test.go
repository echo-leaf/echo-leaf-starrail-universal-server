package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestJSONPutGetAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profiles.json")
	s, err := NewJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	want := json.RawMessage(`{"id":"p1","level":7}`)
	if err := s.Put("p1", want); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.Get("p1")
	if err != nil || !ok {
		t.Fatalf("Get: ok=%v err=%v", ok, err)
	}
	if string(got) != string(want) {
		t.Fatalf("got %s, want %s", got, want)
	}
	reloaded, err := NewJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok, err := reloaded.Get("p1"); err != nil || !ok {
		t.Fatalf("reload: ok=%v err=%v", ok, err)
	}
}

func TestJSONRejectsInvalidJSON(t *testing.T) {
	s, err := NewJSON(filepath.Join(t.TempDir(), "profiles.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put("bad", json.RawMessage(`{invalid`)); err == nil {
		t.Fatal("expected invalid JSON error")
	}
}

func TestJSONListByPrefix(t *testing.T) {
	s, err := NewJSON(filepath.Join(t.TempDir(), "profiles.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"player:a", "player-backup:a:v1", "player-backup:b:v1"} {
		if err := s.Put(id, json.RawMessage(`{"ok":true}`)); err != nil {
			t.Fatal(err)
		}
	}
	got, err := s.List("player-backup:a:")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "player-backup:a:v1" {
		t.Fatalf("unexpected keys: %#v", got)
	}
}

func TestJSONWriteLeavesNoTemporaryFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "profiles.json")
	s, err := NewJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put("p1", json.RawMessage(`{"ok":true}`)); err != nil {
		t.Fatal(err)
	}
	matches, err := filepath.Glob(filepath.Join(dir, ".profiles-*.tmp"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("temporary files left behind: %#v", matches)
	}
}

func TestJSONPutKeepsPreviousGoodStoreAsBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profiles.json")
	s, err := NewJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put("p1", json.RawMessage(`{"version":1}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.Put("p1", json.RawMessage(`{"version":2}`)); err != nil {
		t.Fatal(err)
	}
	backup, err := os.ReadFile(path + ".bak")
	if err != nil {
		t.Fatal(err)
	}
	var records map[string]json.RawMessage
	if err := json.Unmarshal(backup, &records); err != nil {
		t.Fatalf("backup is not valid JSON: %v", err)
	}
	var previous struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(records["p1"], &previous); err != nil {
		t.Fatalf("decode previous version from backup: %v", err)
	}
	if previous.Version != 1 {
		t.Fatalf("backup has version %d, want 1", previous.Version)
	}
}

func TestNewJSONFailsClosedOnCorruptStoreAndPreservesBackup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profiles.json")
	corrupt := []byte(`{"broken":`)
	backup := []byte(`{"p1":{"version":1}}`)
	if err := os.WriteFile(path, corrupt, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".bak", backup, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewJSON(path); err == nil {
		t.Fatal("expected corrupt store to be rejected")
	}
	gotMain, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	gotBackup, err := os.ReadFile(path + ".bak")
	if err != nil {
		t.Fatal(err)
	}
	if string(gotMain) != string(corrupt) || string(gotBackup) != string(backup) {
		t.Fatalf("store files changed during failed load: main=%q backup=%q", gotMain, gotBackup)
	}
}

func TestNewJSONRejectsNullStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profiles.json")
	if err := os.WriteFile(path, []byte("null"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := NewJSON(path); err == nil {
		t.Fatal("expected null store to be rejected")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "null" {
		t.Fatalf("store was modified: %q", got)
	}
}

func TestJSONPutRefusesToBackUpNullStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profiles.json")
	s, err := NewJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("null"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Put("p1", json.RawMessage(`{"ok":true}`)); err == nil {
		t.Fatal("expected null store to be rejected")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "null" {
		t.Fatalf("invalid store was overwritten: %q", got)
	}
	if _, err := os.Stat(path + ".bak"); !os.IsNotExist(err) {
		t.Fatalf("unexpected backup created from invalid store: err=%v", err)
	}
}

func TestJSONRestoreLastKnownGoodPreservesCurrentSnapshot(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profiles.json")
	s, err := NewJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put("p1", json.RawMessage(`{"version":1}`)); err != nil {
		t.Fatal(err)
	}
	if err := s.Put("p1", json.RawMessage(`{"version":2}`)); err != nil {
		t.Fatal(err)
	}

	result, err := s.RestoreLastKnownGood()
	if err != nil {
		t.Fatal(err)
	}
	if !result.SnapshotCreated {
		t.Fatal("expected current store snapshot before restore")
	}
	got, ok, err := s.Get("p1")
	var inMemory struct {
		Version int `json:"version"`
	}
	if err != nil || !ok || json.Unmarshal(got, &inMemory) != nil || inMemory.Version != 1 {
		t.Fatalf("restored in-memory profile = %s, ok=%v, err=%v", got, ok, err)
	}
	reloaded, err := NewJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok, err = reloaded.Get("p1")
	var onDisk struct {
		Version int `json:"version"`
	}
	if err != nil || !ok || json.Unmarshal(got, &onDisk) != nil || onDisk.Version != 1 {
		t.Fatalf("restored disk profile = %s, ok=%v, err=%v", got, ok, err)
	}
	snapshot, err := os.ReadFile(path + ".pre-restore")
	if err != nil {
		t.Fatal(err)
	}
	var records map[string]json.RawMessage
	if err := json.Unmarshal(snapshot, &records); err != nil {
		t.Fatalf("pre-restore snapshot is invalid: %v", err)
	}
	var previous struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(records["p1"], &previous); err != nil || previous.Version != 2 {
		t.Fatalf("pre-restore snapshot did not preserve current version: %#v err=%v", previous, err)
	}
}

func TestJSONRestoreRejectsInvalidBackupWithoutChangingCurrentStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profiles.json")
	s, err := NewJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put("p1", json.RawMessage(`{"version":1}`)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".bak", []byte("null"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RestoreLastKnownGood(); err == nil {
		t.Fatal("expected invalid backup to be rejected")
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var records map[string]json.RawMessage
	if err := json.Unmarshal(got, &records); err != nil {
		t.Fatal(err)
	}
	var current struct {
		Version int `json:"version"`
	}
	if err := json.Unmarshal(records["p1"], &current); err != nil || current.Version != 1 {
		t.Fatalf("current store changed after rejected restore: %#v err=%v", current, err)
	}
	if _, err := os.Stat(path + ".pre-restore"); !os.IsNotExist(err) {
		t.Fatalf("unexpected pre-restore snapshot for rejected backup: %v", err)
	}
}

func TestJSONPutDoesNotPublishMemoryWhenDiskWriteFails(t *testing.T) {
	parent := filepath.Join(t.TempDir(), "state")
	path := filepath.Join(parent, "profiles.json")
	s, err := NewJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put("p1", json.RawMessage(`{"version":1}`)); err != nil {
		t.Fatal(err)
	}

	// Replace the parent directory with a regular file so the next durable
	// write fails before the atomic rename can commit.
	if err := os.RemoveAll(parent); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(parent, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Put("p2", json.RawMessage(`{"version":2}`)); err == nil {
		t.Fatal("expected durable write to fail")
	}

	if _, ok, err := s.Get("p1"); err != nil || !ok {
		t.Fatalf("existing in-memory record lost after failed write: ok=%v err=%v", ok, err)
	}
	if _, ok, err := s.Get("p2"); err != nil || ok {
		t.Fatalf("failed write was published in memory: ok=%v err=%v", ok, err)
	}
}

func TestJSONPutReportsCommitUncertainAfterRename(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profiles.json")
	s, err := NewJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Put("p1", json.RawMessage(`{"version":1}`)); err != nil {
		t.Fatal(err)
	}

	originalSync := syncDirectoryFn
	defer func() { syncDirectoryFn = originalSync }()
	calls := 0
	syncDirectoryFn = func(dir string) error {
		calls++
		if calls == 2 {
			return errors.New("simulated directory sync failure")
		}
		return originalSync(dir)
	}
	err = s.Put("p1", json.RawMessage(`{"version":2}`))
	if !errors.Is(err, ErrCommitUncertain) {
		t.Fatalf("Put() error = %v, want ErrCommitUncertain", err)
	}
	if calls != 2 {
		t.Fatalf("directory sync calls = %d, want 2", calls)
	}

	got, ok, err := s.Get("p1")
	if err != nil || !ok || string(got) != `{"version":2}` {
		t.Fatalf("in-memory value = %s, ok=%v, err=%v", got, ok, err)
	}
	reloaded, err := NewJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok, err = reloaded.Get("p1")
	var onDisk struct {
		Version int `json:"version"`
	}
	if err != nil || !ok || json.Unmarshal(got, &onDisk) != nil || onDisk.Version != 2 {
		t.Fatalf("on-disk value = %s, ok=%v, err=%v", got, ok, err)
	}
}

func TestJSONPutInitializesExistingEmptyStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profiles.json")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := NewJSON(path)
	if err != nil {
		t.Fatalf("load empty store: %v", err)
	}
	if err := s.Put("p1", json.RawMessage(`{"initialized":true}`)); err != nil {
		t.Fatalf("initialize existing empty store: %v", err)
	}
	reloaded, err := NewJSON(path)
	if err != nil {
		t.Fatalf("reload initialized store: %v", err)
	}
	got, ok, err := reloaded.Get("p1")
	if err != nil || !ok {
		t.Fatalf("reloaded value = %s, ok=%v, err=%v", got, ok, err)
	}
	var decoded map[string]bool
	if err := json.Unmarshal(got, &decoded); err != nil {
		t.Fatalf("decode reloaded value %s: %v", got, err)
	}
	if !decoded["initialized"] {
		t.Fatalf("reloaded value = %s, want initialized=true", got)
	}
	if _, err := os.Stat(path + ".bak"); !os.IsNotExist(err) {
		t.Fatalf("empty pre-initialization file should not create a last-known-good backup: %v", err)
	}
}
