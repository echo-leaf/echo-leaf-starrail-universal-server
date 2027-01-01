package engineprofile

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/store"
)

func openTestRepository(t *testing.T) (*Repository, store.Profiles) {
	t.Helper()
	persisted, err := store.NewJSON(filepath.Join(t.TempDir(), "profiles.json"))
	if err != nil {
		t.Fatal(err)
	}
	repository, err := NewRepository(persisted)
	if err != nil {
		t.Fatal(err)
	}
	return repository, persisted
}

func TestRepositoryCreateGetListAndReload(t *testing.T) {
	repository, persisted := openTestRepository(t)
	created, err := repository.Create(validProfile())
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	created.Launch.Args[0] = "mutated"
	created.Runtime.GOOS[0] = "windows"

	got, err := repository.Get("demo-engine")
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Launch.Args[0] != "--config" || got.Runtime.GOOS[0] != "android" {
		t.Fatal("repository leaked mutable slices")
	}

	listed, err := repository.List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(listed) != 1 || listed[0].ID != "demo-engine" {
		t.Fatalf("unexpected list: %#v", listed)
	}

	reloaded, err := NewRepository(persisted)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reloaded.Get("demo-engine"); err != nil {
		t.Fatalf("Get after repository recreation: %v", err)
	}
}

func TestRepositoryRejectsDuplicateAndInvalidProfiles(t *testing.T) {
	repository, _ := openTestRepository(t)
	if _, err := repository.Create(validProfile()); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.Create(validProfile()); !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("expected duplicate error, got %v", err)
	}
	invalid := validProfile()
	invalid.ID = "bad/id"
	if _, err := repository.Create(invalid); err == nil {
		t.Fatal("expected invalid profile to be rejected")
	}
}

func TestRepositoryReportsMissingAndCorruptRecords(t *testing.T) {
	repository, persisted := openTestRepository(t)
	if _, err := repository.Get("missing-profile"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected not found, got %v", err)
	}

	raw, err := json.Marshal(validProfile())
	if err != nil {
		t.Fatal(err)
	}
	var mismatched Profile
	if err := json.Unmarshal(raw, &mismatched); err != nil {
		t.Fatal(err)
	}
	mismatched.ID = "other-profile"
	raw, err = json.Marshal(mismatched)
	if err != nil {
		t.Fatal(err)
	}
	if err := persisted.Put(keyPrefix+"demo-engine", raw); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.Get("demo-engine"); !errors.Is(err, ErrInvalidRecord) {
		t.Fatalf("expected mismatched key to be rejected, got %v", err)
	}
	if _, err := repository.List(); !errors.Is(err, ErrInvalidRecord) {
		t.Fatalf("expected corrupt list record to be rejected, got %v", err)
	}
}

func TestRepositoryRejectsUnknownJSONFields(t *testing.T) {
	repository, persisted := openTestRepository(t)
	profile := validProfile()
	raw, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	raw = append(raw[:len(raw)-1], []byte(`, "unexpected": true}`)...)
	if err := persisted.Put(keyPrefix+profile.ID, raw); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.Get(profile.ID); !errors.Is(err, ErrInvalidRecord) {
		t.Fatalf("expected unknown field to be rejected, got %v", err)
	}
}
