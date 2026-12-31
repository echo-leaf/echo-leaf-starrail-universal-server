package instance

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/store"
)

func newTestRepository(t *testing.T) (*Repository, *store.JSON) {
	t.Helper()
	profiles, err := store.NewJSON(filepath.Join(t.TempDir(), "profiles.json"))
	if err != nil {
		t.Fatal(err)
	}
	repository, err := NewRepository(profiles)
	if err != nil {
		t.Fatal(err)
	}
	return repository, profiles
}

func TestCreateGetListAndReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "profiles.json")
	profiles, err := store.NewJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	repository, err := NewRepository(profiles)
	if err != nil {
		t.Fatal(err)
	}

	created, err := repository.Create("world-1", "  Test World  ", "demo-v1")
	if err != nil {
		t.Fatal(err)
	}
	if created.Name != "Test World" || created.ProfileID != "demo-v1" {
		t.Fatalf("unexpected normalized record: %#v", created)
	}
	if created.Desired != DesiredStopped || created.Observed != StateCreated || created.Revision != 1 {
		t.Fatalf("unexpected initial state: %#v", created)
	}
	got, err := repository.Get("world-1")
	if err != nil || got != created {
		t.Fatalf("Get() = %#v, %v; want %#v", got, err, created)
	}
	if _, err := repository.Create("world-2", "Second", "demo-v1"); err != nil {
		t.Fatal(err)
	}
	listed, err := repository.List()
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 || listed[0].ID != "world-1" || listed[1].ID != "world-2" {
		t.Fatalf("List() returned unexpected records: %#v", listed)
	}

	reloadedStore, err := store.NewJSON(path)
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := NewRepository(reloadedStore)
	if err != nil {
		t.Fatal(err)
	}
	persisted, err := reloaded.Get("world-1")
	if err != nil || persisted != created {
		t.Fatalf("reloaded record = %#v, %v; want %#v", persisted, err, created)
	}
}

func TestCreateRejectsInvalidAndDuplicateArguments(t *testing.T) {
	repository, _ := newTestRepository(t)
	for _, id := range []string{"", "../escape", "Upper", "has space", "a/b", strings.Repeat("x", 64)} {
		if _, err := repository.Create(id, "Name", "profile"); !errors.Is(err, ErrInvalidID) {
			t.Errorf("Create(%q) error = %v, want ErrInvalidID", id, err)
		}
	}
	for _, args := range [][3]string{{"ok", "", "profile"}, {"ok", "Name", " "}} {
		if _, err := repository.Create(args[0], args[1], args[2]); !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("Create(%q, %q, %q) error = %v, want ErrInvalidArgument", args[0], args[1], args[2], err)
		}
	}
	if _, err := repository.Create("same", "Name", "profile"); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.Create("same", "Name", "profile"); !errors.Is(err, ErrAlreadyExists) {
		t.Fatalf("duplicate Create() error = %v, want ErrAlreadyExists", err)
	}
}

func TestDesiredAndObservedTransitions(t *testing.T) {
	repository, _ := newTestRepository(t)
	record, err := repository.Create("world", "World", "demo")
	if err != nil {
		t.Fatal(err)
	}
	record, err = repository.SetDesired(record.ID, DesiredRunning)
	if err != nil || record.Desired != DesiredRunning || record.Revision != 2 {
		t.Fatalf("SetDesired() = %#v, %v", record, err)
	}
	for _, state := range []ObservedState{StateStarting, StateRunning, StateUnhealthy, StateStopping, StateStopped} {
		record, err = repository.SetObserved(record.ID, state, "")
		if err != nil {
			t.Fatalf("SetObserved(%s): %v", state, err)
		}
	}
	if record.Revision != 7 || record.Observed != StateStopped {
		t.Fatalf("unexpected final record: %#v", record)
	}
	if _, err := repository.SetObserved(record.ID, StateRunning, ""); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("invalid transition error = %v, want ErrInvalidState", err)
	}
	if _, err := repository.SetDesired(record.ID, DesiredState("restart")); !errors.Is(err, ErrInvalidState) {
		t.Fatalf("invalid desired state error = %v, want ErrInvalidState", err)
	}
}

func TestNoopUpdatesDoNotAdvanceRevision(t *testing.T) {
	repository, _ := newTestRepository(t)
	record, err := repository.Create("world", "World", "demo")
	if err != nil {
		t.Fatal(err)
	}
	got, err := repository.SetDesired(record.ID, DesiredStopped)
	if err != nil {
		t.Fatal(err)
	}
	if got.Revision != record.Revision {
		t.Fatalf("no-op desired update advanced revision: %d -> %d", record.Revision, got.Revision)
	}
	got, err = repository.SetObserved(record.ID, StateCreated, "")
	if err != nil {
		t.Fatal(err)
	}
	if got.Revision != record.Revision {
		t.Fatalf("no-op observed update advanced revision: %d -> %d", record.Revision, got.Revision)
	}
}

func TestMarkForRecoveryPreservesDesiredState(t *testing.T) {
	repository, _ := newTestRepository(t)
	for _, id := range []string{"running", "starting", "stopping", "unhealthy", "stopped"} {
		if _, err := repository.Create(id, id, "demo"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := repository.SetDesired("running", DesiredRunning); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.SetObserved("running", StateStarting, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.SetObserved("running", StateRunning, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.SetObserved("starting", StateStarting, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.SetObserved("stopping", StateStarting, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.SetObserved("stopping", StateRunning, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.SetObserved("stopping", StateStopping, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.SetObserved("unhealthy", StateStarting, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.SetObserved("unhealthy", StateRunning, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.SetObserved("unhealthy", StateUnhealthy, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.SetObserved("stopped", StateStarting, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.SetObserved("stopped", StateRunning, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.SetObserved("stopped", StateStopping, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.SetObserved("stopped", StateStopped, ""); err != nil {
		t.Fatal(err)
	}

	changed, err := repository.MarkForRecovery()
	if err != nil || changed != 4 {
		t.Fatalf("MarkForRecovery() = %d, %v; want 4, nil", changed, err)
	}
	for _, id := range []string{"running", "starting", "stopping", "unhealthy"} {
		record, err := repository.Get(id)
		if err != nil {
			t.Fatal(err)
		}
		if record.Observed != StateRecoveryRequired || record.Desired != DesiredRunning && id == "running" {
			t.Fatalf("%s was not safely marked: %#v", id, record)
		}
		if record.LastError == "" {
			t.Fatalf("%s has no recovery explanation", id)
		}
	}
	stopped, err := repository.Get("stopped")
	if err != nil {
		t.Fatal(err)
	}
	if stopped.Observed != StateStopped {
		t.Fatalf("stopped instance changed during recovery marking: %#v", stopped)
	}
	changed, err = repository.MarkForRecovery()
	if err != nil || changed != 0 {
		t.Fatalf("second MarkForRecovery() = %d, %v; want 0, nil", changed, err)
	}
}

func TestMissingInstanceAndNilReceiver(t *testing.T) {
	repository, _ := newTestRepository(t)
	if _, err := repository.Get("missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("Get(missing) error = %v, want ErrNotFound", err)
	}
	var nilRepository *Repository
	if _, err := nilRepository.Get("valid"); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("nil receiver error = %v, want ErrInvalidArgument", err)
	}
	if _, err := NewRepository(nil); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("NewRepository(nil) error = %v, want ErrInvalidArgument", err)
	}
	var nilStore *memoryProfiles
	if _, err := NewRepository(nilStore); !errors.Is(err, ErrInvalidArgument) {
		t.Fatalf("NewRepository(typed nil) error = %v, want ErrInvalidArgument", err)
	}
}

type memoryProfiles struct {
	mu   sync.Mutex
	data map[string]json.RawMessage
}

func newMemoryProfiles() *memoryProfiles {
	return &memoryProfiles{data: make(map[string]json.RawMessage)}
}

func (m *memoryProfiles) Get(id string) (json.RawMessage, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	raw, ok := m.data[id]
	return append(json.RawMessage(nil), raw...), ok, nil
}

func (m *memoryProfiles) Put(id string, raw json.RawMessage) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.data[id] = append(json.RawMessage(nil), raw...)
	return nil
}

func (m *memoryProfiles) List(prefix string) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	keys := make([]string, 0)
	for key := range m.data {
		if strings.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys, nil
}

func TestRejectsTrailingJSONUnknownFieldsAndMismatchedIDs(t *testing.T) {
	profiles := newMemoryProfiles()
	repository, err := NewRepository(profiles)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	valid := Record{
		SchemaVersion: recordSchemaVersion,
		ID:            "target",
		Name:          "Target",
		ProfileID:     "demo",
		Desired:       DesiredStopped,
		Observed:      StateCreated,
		Revision:      1,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	raw, err := json.Marshal(valid)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		raw  string
	}{
		{name: "trailing object", raw: string(raw) + ` {}`},
		{name: "trailing garbage", raw: string(raw) + ` garbage`},
		{name: "unknown field", raw: strings.TrimSuffix(string(raw), "}") + `, "unexpected": true}`},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := profiles.Put(keyPrefix+"target", json.RawMessage(test.raw)); err != nil {
				t.Fatal(err)
			}
			if _, err := repository.Get("target"); !errors.Is(err, ErrInvalidRecord) {
				t.Fatalf("Get() error = %v, want ErrInvalidRecord", err)
			}
		})
	}
	valid.ID = "different"
	mismatched, err := json.Marshal(valid)
	if err != nil {
		t.Fatal(err)
	}
	if err := profiles.Put(keyPrefix+"target", mismatched); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.Get("target"); !errors.Is(err, ErrInvalidRecord) {
		t.Fatalf("mismatched ID error = %v, want ErrInvalidRecord", err)
	}
}

func TestConcurrentCreateSerializesDuplicateIDs(t *testing.T) {
	repository, _ := newTestRepository(t)
	const workers = 16
	var wg sync.WaitGroup
	var successes int
	var mu sync.Mutex
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := repository.Create("same", "Same", "demo")
			if err == nil {
				mu.Lock()
				successes++
				mu.Unlock()
			} else if !errors.Is(err, ErrAlreadyExists) {
				t.Errorf("Create() error = %v", err)
			}
		}()
	}
	wg.Wait()
	if successes != 1 {
		t.Fatalf("successful creates = %d, want 1", successes)
	}
	if _, err := repository.Get("same"); err != nil {
		t.Fatal(err)
	}
}

func TestRevisionAndTimestampAdvanceOnMutation(t *testing.T) {
	repository, _ := newTestRepository(t)
	repository.now = func() time.Time { return time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC) }
	created, err := repository.Create("clock", "Clock", "demo")
	if err != nil {
		t.Fatal(err)
	}
	repository.now = func() time.Time { return created.CreatedAt.Add(time.Minute) }
	updated, err := repository.SetDesired("clock", DesiredRunning)
	if err != nil {
		t.Fatal(err)
	}
	if updated.Revision != created.Revision+1 || !updated.UpdatedAt.After(created.UpdatedAt) {
		t.Fatalf("mutation did not advance revision/time: before=%#v after=%#v", created, updated)
	}
}

func TestListRejectsUnexpectedStorageKeys(t *testing.T) {
	profiles := newMemoryProfiles()
	repository, err := NewRepository(profiles)
	if err != nil {
		t.Fatal(err)
	}
	if err := profiles.Put(keyPrefix+"../escape", json.RawMessage(`{}`)); err != nil {
		t.Fatal(err)
	}
	if _, err := repository.List(); !errors.Is(err, ErrInvalidRecord) {
		t.Fatalf("List() error = %v, want ErrInvalidRecord", err)
	}
}

type failingPutProfiles struct {
	*memoryProfiles
	failKey string
}

func (m *failingPutProfiles) Put(id string, raw json.RawMessage) error {
	if id == m.failKey {
		return errors.New("simulated durable write failure")
	}
	return m.memoryProfiles.Put(id, raw)
}

func TestMarkForRecoveryCanResumeAfterPartialWriteFailure(t *testing.T) {
	base := newMemoryProfiles()
	profiles := &failingPutProfiles{memoryProfiles: base}
	repository, err := NewRepository(profiles)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"a", "b", "c"} {
		if _, err := repository.Create(id, id, "demo"); err != nil {
			t.Fatal(err)
		}
		if _, err := repository.SetObserved(id, StateStarting, ""); err != nil {
			t.Fatal(err)
		}
		if _, err := repository.SetObserved(id, StateRunning, ""); err != nil {
			t.Fatal(err)
		}
	}

	profiles.failKey = keyPrefix + "b"
	changed, err := repository.MarkForRecovery()
	if err == nil || changed != 1 {
		t.Fatalf("first MarkForRecovery() = %d, %v; want one committed record and an error", changed, err)
	}
	for _, id := range []string{"a", "b", "c"} {
		record, err := repository.Get(id)
		if err != nil {
			t.Fatal(err)
		}
		want := StateRunning
		if id == "a" {
			want = StateRecoveryRequired
		}
		if record.Observed != want {
			t.Fatalf("%s observed state = %q, want %q", id, record.Observed, want)
		}
	}

	profiles.failKey = ""
	changed, err = repository.MarkForRecovery()
	if err != nil || changed != 2 {
		t.Fatalf("retry MarkForRecovery() = %d, %v; want two remaining records, nil", changed, err)
	}
	for _, id := range []string{"a", "b", "c"} {
		record, err := repository.Get(id)
		if err != nil {
			t.Fatal(err)
		}
		if record.Observed != StateRecoveryRequired {
			t.Fatalf("%s was not recovered after retry: %#v", id, record)
		}
	}
}

type uncertainPutProfiles struct {
	*memoryProfiles
	uncertain bool
}

func (m *uncertainPutProfiles) Put(id string, raw json.RawMessage) error {
	if err := m.memoryProfiles.Put(id, raw); err != nil {
		return err
	}
	if m.uncertain {
		return fmt.Errorf("simulated post-rename failure: %w", store.ErrCommitUncertain)
	}
	return nil
}

func TestRepositoryPreservesRecordOnUncertainCommit(t *testing.T) {
	profiles := &uncertainPutProfiles{memoryProfiles: newMemoryProfiles()}
	repository, err := NewRepository(profiles)
	if err != nil {
		t.Fatal(err)
	}

	created, err := repository.Create("world", "World", "demo")
	if err != nil || created.Revision != 1 {
		t.Fatalf("Create() = %#v, %v", created, err)
	}
	profiles.uncertain = true
	updated, err := repository.SetDesired("world", DesiredRunning)
	if !errors.Is(err, store.ErrCommitUncertain) {
		t.Fatalf("SetDesired() error = %v, want ErrCommitUncertain", err)
	}
	if updated.ID != "world" || updated.Desired != DesiredRunning || updated.Revision != 2 {
		t.Fatalf("uncertain update did not return committed record: %#v", updated)
	}
	persisted, getErr := repository.Get("world")
	if getErr != nil || persisted != updated {
		t.Fatalf("persisted record = %#v, %v; want %#v", persisted, getErr, updated)
	}
}
