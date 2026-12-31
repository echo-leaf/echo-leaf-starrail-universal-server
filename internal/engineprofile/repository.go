// Package engineprofile provides durable storage for validated engine metadata.
package engineprofile

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"sync"

	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/store"
)

const keyPrefix = "engine-profile:"

var (
	ErrNotFound      = errors.New("engine profile not found")
	ErrAlreadyExists = errors.New("engine profile already exists")
	ErrInvalidRecord = errors.New("invalid engine profile record")
	ErrInvalidStore  = errors.New("engine profile store is required")
)

// Repository persists validated, declarative engine profiles. It never downloads
// artifacts, installs dependencies, or executes profile-provided commands.
// Share one Repository across callers in a process; the underlying store does
// not provide cross-process compare-and-swap semantics.
type Repository struct {
	mu    sync.Mutex
	store store.Profiles
}

// NewRepository creates a repository backed by the shared durable profile store.
func NewRepository(profiles store.Profiles) (*Repository, error) {
	if isNilStore(profiles) {
		return nil, ErrInvalidStore
	}
	return &Repository{store: profiles}, nil
}

// Create validates and stores a profile. IDs are immutable and duplicates fail.
func (r *Repository) Create(profile Profile) (Profile, error) {
	if r == nil || isNilStore(r.store) {
		return Profile{}, ErrInvalidStore
	}
	if err := profile.Validate(); err != nil {
		return Profile{}, fmt.Errorf("%w: %v", ErrInvalidRecord, err)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	key := keyPrefix + profile.ID
	if _, exists, err := r.store.Get(key); err != nil {
		return Profile{}, fmt.Errorf("check engine profile: %w", err)
	} else if exists {
		return Profile{}, fmt.Errorf("%w: %s", ErrAlreadyExists, profile.ID)
	}
	encoded, err := json.Marshal(profile)
	if err != nil {
		return Profile{}, fmt.Errorf("encode engine profile: %w", err)
	}
	if err := r.store.Put(key, encoded); err != nil {
		if errors.Is(err, store.ErrCommitUncertain) {
			return cloneProfile(profile), fmt.Errorf("persist engine profile: %w", err)
		}
		return Profile{}, fmt.Errorf("persist engine profile: %w", err)
	}
	return cloneProfile(profile), nil
}

// Get returns a validated profile. Corrupt or mismatched records are not exposed.
func (r *Repository) Get(id string) (Profile, error) {
	if r == nil || isNilStore(r.store) {
		return Profile{}, ErrInvalidStore
	}
	if !idPattern.MatchString(id) {
		return Profile{}, fmt.Errorf("%w: invalid ID %q", ErrInvalidRecord, id)
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	raw, exists, err := r.store.Get(keyPrefix + id)
	if err != nil {
		return Profile{}, fmt.Errorf("read engine profile: %w", err)
	}
	if !exists {
		return Profile{}, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	var profile Profile
	if err := decodeStrict(raw, &profile); err != nil {
		return Profile{}, fmt.Errorf("%w: decode: %v", ErrInvalidRecord, err)
	}
	if profile.ID != id {
		return Profile{}, fmt.Errorf("%w: stored ID does not match key", ErrInvalidRecord)
	}
	if err := profile.Validate(); err != nil {
		return Profile{}, fmt.Errorf("%w: validate: %v", ErrInvalidRecord, err)
	}
	return cloneProfile(profile), nil
}

// List returns all stored profiles in stable ID order, validating every record.
func (r *Repository) List() ([]Profile, error) {
	if r == nil || isNilStore(r.store) {
		return nil, ErrInvalidStore
	}
	r.mu.Lock()
	defer r.mu.Unlock()

	keys, err := r.store.List(keyPrefix)
	if err != nil {
		return nil, fmt.Errorf("list engine profiles: %w", err)
	}
	result := make([]Profile, 0, len(keys))
	for _, key := range keys {
		id := key[len(keyPrefix):]
		raw, exists, err := r.store.Get(key)
		if err != nil {
			return nil, fmt.Errorf("read engine profile %q: %w", id, err)
		}
		if !exists {
			return nil, fmt.Errorf("%w: listed key %q disappeared", ErrInvalidRecord, key)
		}
		var profile Profile
		if err := decodeStrict(raw, &profile); err != nil {
			return nil, fmt.Errorf("%w: %q: %v", ErrInvalidRecord, id, err)
		}
		if profile.ID != id {
			return nil, fmt.Errorf("%w: stored ID does not match key %q", ErrInvalidRecord, key)
		}
		if err := profile.Validate(); err != nil {
			return nil, fmt.Errorf("%w: %q: %v", ErrInvalidRecord, id, err)
		}
		result = append(result, cloneProfile(profile))
	}
	return result, nil
}

func decodeStrict(raw []byte, destination any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("multiple JSON values")
		}
		return err
	}
	return nil
}

func cloneProfile(profile Profile) Profile {
	profile.Runtime.GOOS = append([]string(nil), profile.Runtime.GOOS...)
	profile.Runtime.GOARCH = append([]string(nil), profile.Runtime.GOARCH...)
	profile.Dependencies = append([]Dependency(nil), profile.Dependencies...)
	profile.RequiredPaths = append([]string(nil), profile.RequiredPaths...)
	profile.DataDirs = append([]string(nil), profile.DataDirs...)
	profile.Launch.Args = append([]string(nil), profile.Launch.Args...)
	return profile
}

func isNilStore(value store.Profiles) bool {
	if value == nil {
		return true
	}
	ref := reflect.ValueOf(value)
	switch ref.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return ref.IsNil()
	default:
		return false
	}
}
