// Package instance stores durable desired and observed state for hosted instances.
//
// A Repository must be shared by all callers in one process. The Profiles
// interface provides atomic individual writes, not cross-process transactions
// or compare-and-swap; do not open multiple repositories over the same store.
package instance

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/store"
)

const (
	recordSchemaVersion = 1
	keyPrefix           = "instance:"
)

var (
	ErrNotFound        = errors.New("instance not found")
	ErrAlreadyExists   = errors.New("instance already exists")
	ErrInvalidID       = errors.New("invalid instance ID")
	ErrInvalidRecord   = errors.New("invalid instance record")
	ErrInvalidState    = errors.New("invalid instance state")
	ErrInvalidArgument = errors.New("invalid instance argument")
)

var idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)

type DesiredState string

const (
	DesiredRunning DesiredState = "running"
	DesiredStopped DesiredState = "stopped"
)

type ObservedState string

const (
	StateCreated          ObservedState = "created"
	StateStarting         ObservedState = "starting"
	StateRunning          ObservedState = "running"
	StateUnhealthy        ObservedState = "unhealthy"
	StateStopping         ObservedState = "stopping"
	StateStopped          ObservedState = "stopped"
	StateCrashed          ObservedState = "crashed"
	StateOrphaned         ObservedState = "orphaned"
	StateRecoveryRequired ObservedState = "recovery_required"
)

type Record struct {
	SchemaVersion int           `json:"schema_version"`
	ID            string        `json:"id"`
	Name          string        `json:"name"`
	ProfileID     string        `json:"profile_id"`
	Desired       DesiredState  `json:"desired_state"`
	Observed      ObservedState `json:"observed_state"`
	Revision      uint64        `json:"revision"`
	CreatedAt     time.Time     `json:"created_at"`
	UpdatedAt     time.Time     `json:"updated_at"`
	LastError     string        `json:"last_error,omitempty"`
}

type Repository struct {
	mu    sync.Mutex
	store store.Profiles
	now   func() time.Time
}

func NewRepository(profiles store.Profiles) (*Repository, error) {
	if isNilProfiles(profiles) {
		return nil, fmt.Errorf("%w: profile store is required", ErrInvalidArgument)
	}
	return &Repository{store: profiles, now: func() time.Time { return time.Now().UTC() }}, nil
}

func (r *Repository) Create(id, name, profileID string) (Record, error) {
	if r == nil {
		return Record{}, fmt.Errorf("%w: nil repository", ErrInvalidArgument)
	}
	if !idPattern.MatchString(id) {
		return Record{}, fmt.Errorf("%w: %q", ErrInvalidID, id)
	}
	name = strings.TrimSpace(name)
	profileID = strings.TrimSpace(profileID)
	if name == "" || profileID == "" {
		return Record{}, fmt.Errorf("%w: name and profile ID are required", ErrInvalidArgument)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	key := keyPrefix + id
	if _, ok, err := r.store.Get(key); err != nil {
		return Record{}, fmt.Errorf("check instance key: %w", err)
	} else if ok {
		return Record{}, fmt.Errorf("%w: %s", ErrAlreadyExists, id)
	}

	now := r.now().UTC()
	record := Record{
		SchemaVersion: recordSchemaVersion,
		ID:            id,
		Name:          name,
		ProfileID:     profileID,
		Desired:       DesiredStopped,
		Observed:      StateCreated,
		Revision:      1,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if err := r.put(record); err != nil {
		if errors.Is(err, store.ErrCommitUncertain) {
			return cloneRecord(record), err
		}
		return Record{}, err
	}
	return cloneRecord(record), nil
}

func (r *Repository) Get(id string) (Record, error) {
	if r == nil {
		return Record{}, fmt.Errorf("%w: nil repository", ErrInvalidArgument)
	}
	if !idPattern.MatchString(id) {
		return Record{}, fmt.Errorf("%w: %q", ErrInvalidID, id)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.getLocked(id)
}

func (r *Repository) List() ([]Record, error) {
	if r == nil {
		return nil, fmt.Errorf("%w: nil repository", ErrInvalidArgument)
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	keys, err := r.store.List(keyPrefix)
	if err != nil {
		return nil, fmt.Errorf("list instance keys: %w", err)
	}
	sort.Strings(keys)
	records := make([]Record, 0, len(keys))
	for _, key := range keys {
		id := strings.TrimPrefix(key, keyPrefix)
		if !idPattern.MatchString(id) || key != keyPrefix+id {
			return nil, fmt.Errorf("%w: invalid storage key %q", ErrInvalidRecord, key)
		}
		record, err := r.getLocked(id)
		if err != nil {
			return nil, err
		}
		records = append(records, record)
	}
	return records, nil
}

func (r *Repository) SetDesired(id string, desired DesiredState) (Record, error) {
	if desired != DesiredRunning && desired != DesiredStopped {
		return Record{}, fmt.Errorf("%w: unsupported desired state %q", ErrInvalidState, desired)
	}
	return r.update(id, func(record *Record) error {
		record.Desired = desired
		return nil
	})
}

func (r *Repository) SetObserved(id string, observed ObservedState, lastError string) (Record, error) {
	if !validObservedState(observed) {
		return Record{}, fmt.Errorf("%w: unsupported observed state %q", ErrInvalidState, observed)
	}
	return r.update(id, func(record *Record) error {
		if record.Observed != observed && !allowedTransition(record.Observed, observed) {
			return fmt.Errorf("%w: %s -> %s", ErrInvalidState, record.Observed, observed)
		}
		record.Observed = observed
		record.LastError = strings.TrimSpace(lastError)
		return nil
	})
}

// MarkForRecovery invalidates process observations that cannot survive a SUS
// restart. It preserves desired state and marks each possibly-live instance
// for explicit reconciliation. The operation is per-record, not transactional.
func (r *Repository) MarkForRecovery() (int, error) {
	if r == nil {
		return 0, fmt.Errorf("%w: nil repository", ErrInvalidArgument)
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	keys, err := r.store.List(keyPrefix)
	if err != nil {
		return 0, fmt.Errorf("list instances for recovery: %w", err)
	}
	sort.Strings(keys)
	changed := 0
	for _, key := range keys {
		id := strings.TrimPrefix(key, keyPrefix)
		if !idPattern.MatchString(id) || key != keyPrefix+id {
			return changed, fmt.Errorf("%w: invalid storage key %q", ErrInvalidRecord, key)
		}
		record, err := r.getLocked(id)
		if err != nil {
			return changed, err
		}
		switch record.Observed {
		case StateStarting, StateRunning, StateUnhealthy, StateStopping:
			record.Observed = StateRecoveryRequired
			record.LastError = "previous process state must be reconciled after SUS restart"
			if err := r.commitUpdate(&record); err != nil {
				if errors.Is(err, store.ErrCommitUncertain) {
					changed++
				}
				return changed, err
			}
			changed++
		}
	}
	return changed, nil
}

func (r *Repository) update(id string, mutate func(*Record) error) (Record, error) {
	if r == nil {
		return Record{}, fmt.Errorf("%w: nil repository", ErrInvalidArgument)
	}
	if !idPattern.MatchString(id) {
		return Record{}, fmt.Errorf("%w: %q", ErrInvalidID, id)
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	record, err := r.getLocked(id)
	if err != nil {
		return Record{}, err
	}
	before := record
	if err := mutate(&record); err != nil {
		return Record{}, err
	}
	if record.Desired == before.Desired && record.Observed == before.Observed && record.LastError == before.LastError {
		return cloneRecord(record), nil
	}
	if err := r.commitUpdate(&record); err != nil {
		if errors.Is(err, store.ErrCommitUncertain) {
			return cloneRecord(record), err
		}
		return Record{}, err
	}
	return cloneRecord(record), nil
}

func (r *Repository) commitUpdate(record *Record) error {
	record.Revision++
	record.UpdatedAt = r.now().UTC()
	if record.UpdatedAt.Before(record.CreatedAt) {
		record.UpdatedAt = record.CreatedAt
	}
	if err := r.put(*record); err != nil {
		if !errors.Is(err, store.ErrCommitUncertain) {
			record.Revision--
		}
		return err
	}
	return nil
}

func (r *Repository) getLocked(id string) (Record, error) {
	raw, ok, err := r.store.Get(keyPrefix + id)
	if err != nil {
		return Record{}, fmt.Errorf("read instance %q: %w", id, err)
	}
	if !ok {
		return Record{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	var record Record
	if err := decoder.Decode(&record); err != nil {
		return Record{}, fmt.Errorf("%w %q: %v", ErrInvalidRecord, id, err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		if err == nil {
			return Record{}, fmt.Errorf("%w %q: trailing JSON value", ErrInvalidRecord, id)
		}
		return Record{}, fmt.Errorf("%w %q: trailing data: %v", ErrInvalidRecord, id, err)
	}
	if err := validateRecord(record); err != nil {
		return Record{}, fmt.Errorf("%w %q: %v", ErrInvalidRecord, id, err)
	}
	if record.ID != id {
		return Record{}, fmt.Errorf("%w %q: record ID does not match storage key", ErrInvalidRecord, id)
	}
	return cloneRecord(record), nil
}

func (r *Repository) put(record Record) error {
	raw, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("encode instance %q: %w", record.ID, err)
	}
	if err := r.store.Put(keyPrefix+record.ID, raw); err != nil {
		return fmt.Errorf("persist instance %q: %w", record.ID, err)
	}
	return nil
}

func validateRecord(record Record) error {
	if record.SchemaVersion != recordSchemaVersion {
		return fmt.Errorf("unsupported schema version %d", record.SchemaVersion)
	}
	if !idPattern.MatchString(record.ID) {
		return fmt.Errorf("invalid ID %q", record.ID)
	}
	if strings.TrimSpace(record.Name) == "" || strings.TrimSpace(record.ProfileID) == "" {
		return errors.New("name and profile ID are required")
	}
	if record.Desired != DesiredRunning && record.Desired != DesiredStopped {
		return fmt.Errorf("invalid desired state %q", record.Desired)
	}
	if !validObservedState(record.Observed) {
		return fmt.Errorf("invalid observed state %q", record.Observed)
	}
	if record.Revision == 0 {
		return errors.New("revision must be greater than zero")
	}
	if record.CreatedAt.IsZero() || record.UpdatedAt.IsZero() || record.UpdatedAt.Before(record.CreatedAt) {
		return errors.New("invalid creation or update timestamp")
	}
	return nil
}

func validObservedState(state ObservedState) bool {
	switch state {
	case StateCreated, StateStarting, StateRunning, StateUnhealthy, StateStopping,
		StateStopped, StateCrashed, StateOrphaned, StateRecoveryRequired:
		return true
	default:
		return false
	}
}

func allowedTransition(from, to ObservedState) bool {
	switch from {
	case StateCreated:
		return to == StateStarting || to == StateStopped || to == StateCrashed
	case StateStarting:
		return to == StateRunning || to == StateUnhealthy || to == StateStopping || to == StateStopped || to == StateCrashed
	case StateRunning:
		return to == StateUnhealthy || to == StateStopping || to == StateStopped || to == StateCrashed
	case StateUnhealthy:
		return to == StateStarting || to == StateRunning || to == StateStopping || to == StateStopped || to == StateCrashed || to == StateRecoveryRequired
	case StateStopping:
		return to == StateStopped || to == StateCrashed
	case StateStopped:
		return to == StateStarting
	case StateCrashed:
		return to == StateStarting || to == StateStopped
	case StateOrphaned:
		return to == StateRecoveryRequired || to == StateStopped || to == StateStarting
	case StateRecoveryRequired:
		return to == StateStopped || to == StateStarting || to == StateOrphaned
	default:
		return false
	}
}

func isNilProfiles(profiles store.Profiles) bool {
	if profiles == nil {
		return true
	}
	value := reflect.ValueOf(profiles)
	switch value.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return value.IsNil()
	default:
		return false
	}
}

func cloneRecord(record Record) Record {
	return record
}
