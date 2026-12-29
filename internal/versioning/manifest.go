package versioning

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
)

type Entry struct {
	ID           string   `json:"id"`
	Status       string   `json:"status"`
	ClientBuild  string   `json:"client_build,omitempty"`
	Adapter      string   `json:"adapter,omitempty"`
	Capabilities []string `json:"capabilities"`
	Notes        string   `json:"notes,omitempty"`
}

type Manifest struct {
	SchemaVersion int     `json:"schema_version"`
	Versions      []Entry `json:"versions"`
}

func Load(path string) (Manifest, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Manifest{}, err
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return Manifest{}, fmt.Errorf("decode manifest: %w", err)
	}
	if err := m.Validate(); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

func (m Manifest) Validate() error {
	if m.SchemaVersion != 1 {
		return fmt.Errorf("unsupported manifest schema_version %d", m.SchemaVersion)
	}
	seen := make(map[string]bool, len(m.Versions))
	for _, v := range m.Versions {
		if v.ID == "" {
			return errors.New("version id is required")
		}
		if seen[v.ID] {
			return fmt.Errorf("duplicate version id %q", v.ID)
		}
		seen[v.ID] = true
		switch v.Status {
		case "unsupported", "experimental", "tested", "deprecated":
		default:
			return fmt.Errorf("version %q has invalid status %q", v.ID, v.Status)
		}
		if v.Status == "tested" && (v.ClientBuild == "" || v.Adapter == "") {
			return fmt.Errorf("tested version %q requires client_build and adapter", v.ID)
		}
	}
	return nil
}

func (m Manifest) Sorted() []Entry {
	out := append([]Entry(nil), m.Versions...)
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func (m Manifest) Find(id string) (Entry, bool) {
	for _, v := range m.Versions {
		if v.ID == id {
			return v, true
		}
	}
	return Entry{}, false
}
