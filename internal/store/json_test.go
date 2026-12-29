package store

import (
	"encoding/json"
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
