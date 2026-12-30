package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
)

type Profiles interface {
	Get(id string) (json.RawMessage, bool, error)
	Put(id string, value json.RawMessage) error
	List(prefix string) ([]string, error)
}

type JSON struct {
	mu   sync.RWMutex
	path string
	data map[string]json.RawMessage
}

func NewJSON(path string) (*JSON, error) {
	s := &JSON{path: path, data: make(map[string]json.RawMessage)}
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}
	if err == nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, &s.data); err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *JSON) Get(id string) (json.RawMessage, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	value, ok := s.data[id]
	return append(json.RawMessage(nil), value...), ok, nil
}

func (s *JSON) List(prefix string) ([]string, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	ids := make([]string, 0)
	for id := range s.data {
		if strings.HasPrefix(id, prefix) {
			ids = append(ids, id)
		}
	}
	sort.Strings(ids)
	return ids, nil
}

func (s *JSON) Put(id string, value json.RawMessage) error {
	if !json.Valid(value) {
		return errors.New("profile must be valid JSON")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	next := make(map[string]json.RawMessage, len(s.data)+1)
	for key, item := range s.data {
		next[key] = append(json.RawMessage(nil), item...)
	}
	next[id] = append(json.RawMessage(nil), value...)

	raw, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(s.path), ".profiles-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, s.path); err != nil {
		return err
	}
	// The rename has committed the new file, so keep memory consistent even
	// if the subsequent directory sync reports an error.
	s.data = next
	// Syncing the parent directory makes the renamed directory entry durable
	// across a sudden power loss or reboot.
	dir, err := os.Open(filepath.Dir(s.path))
	if err != nil {
		return fmt.Errorf("open profile directory for sync: %w", err)
	}
	defer dir.Close()
	if err := dir.Sync(); err != nil {
		return fmt.Errorf("sync profile directory: %w", err)
	}
	return nil
}
