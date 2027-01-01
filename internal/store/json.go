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

// ErrCommitUncertain means the destination rename succeeded but syncing its parent directory failed.
// The new value is visible to this process, but crash durability cannot be confirmed.
var ErrCommitUncertain = errors.New("store commit completed but directory durability is uncertain")

var syncDirectoryFn = syncDirectory

func syncDirectory(path string) error {
	dir, err := os.Open(path)
	if err != nil {
		return err
	}
	defer dir.Close()
	return dir.Sync()
}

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
			return nil, fmt.Errorf("decode profile store %q: %w (the original file was left untouched)", path, err)
		}
		if s.data == nil {
			return nil, fmt.Errorf("decode profile store %q: expected a JSON object, got null (the original file was left untouched)", path)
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

	// Preserve the current known-good store before replacing it. The backup
	// is deliberately one generation: recovery must be explicit, not silent.
	previous, err := os.ReadFile(s.path)
	if err == nil && len(previous) > 0 {
		var previousRecords map[string]json.RawMessage
		if err := json.Unmarshal(previous, &previousRecords); err != nil || previousRecords == nil {
			return errors.New("refusing to overwrite an invalid profile store")
		}
		if _, err := writeAtomicFile(s.path+".bak", previous, ".profiles-backup-*.tmp"); err != nil {
			return fmt.Errorf("write profile backup (main store was not changed): %v", err)
		}
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}

	committed, err := writeAtomicFile(s.path, raw, ".profiles-*.tmp")
	if committed {
		// The rename has committed the new file, so keep memory consistent
		// even if syncing the parent directory reports an error.
		s.data = next
	}
	return err
}

// RestoreResult describes the durable safety snapshot made before a restore.
type RestoreResult struct {
	SnapshotCreated bool
}

// RestoreLastKnownGood explicitly restores profiles.json.bak. It first preserves
// the current file byte-for-byte as profiles.json.pre-restore, even if the
// current file is corrupt, then atomically installs the validated backup.
func (s *JSON) RestoreLastKnownGood() (RestoreResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	var result RestoreResult
	backup, err := os.ReadFile(s.path + ".bak")
	if err != nil {
		return result, fmt.Errorf("read last-known-good profile backup: %w", err)
	}
	var restored map[string]json.RawMessage
	if err := json.Unmarshal(backup, &restored); err != nil || restored == nil {
		return result, errors.New("refusing to restore an invalid profile backup")
	}
	for id, value := range restored {
		if id == "" || !json.Valid(value) {
			return result, errors.New("refusing to restore a profile backup with an invalid record")
		}
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return result, err
	}

	current, err := os.ReadFile(s.path)
	if err == nil {
		if _, err := writeAtomicFile(s.path+".pre-restore", current, ".profiles-pre-restore-*.tmp"); err != nil {
			return result, fmt.Errorf("preserve current profile store before restore (main store was not changed): %v", err)
		}
		result.SnapshotCreated = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return result, fmt.Errorf("read current profile store before restore: %w", err)
	}

	committed, err := writeAtomicFile(s.path, backup, ".profiles-restore-*.tmp")
	if committed {
		s.data = restored
	}
	if err != nil {
		return result, fmt.Errorf("install last-known-good profile backup: %w", err)
	}
	return result, nil
}

// writeAtomicFile writes through a same-directory temporary file, syncs
// its contents, atomically renames it, and syncs the parent directory.
func writeAtomicFile(path string, raw []byte, pattern string) (bool, error) {
	dirPath := filepath.Dir(path)
	tmp, err := os.CreateTemp(dirPath, pattern)
	if err != nil {
		return false, err
	}
	tmpPath := tmp.Name()
	defer os.Remove(tmpPath)
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return false, err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return false, err
	}
	if err := tmp.Close(); err != nil {
		return false, err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return false, err
	}
	if err := syncDirectoryFn(dirPath); err != nil {
		return true, fmt.Errorf("%w: sync profile directory: %v", ErrCommitUncertain, err)
	}
	return true, nil
}
