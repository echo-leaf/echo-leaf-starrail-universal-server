// Package adapter defines the extension contract for independently implemented
// and explicitly authorized protocol or data adapters.
package adapter

import (
	"errors"
	"fmt"
	"sort"
)

type Adapter interface {
	Version() string
	Name() string
	Capabilities() []string
}

type Registry struct {
	items map[string]Adapter
}

func NewRegistry() *Registry {
	return &Registry{items: make(map[string]Adapter)}
}

func (r *Registry) Register(a Adapter) error {
	if a == nil {
		return errors.New("adapter is nil")
	}
	if a.Version() == "" {
		return errors.New("adapter version is required")
	}
	if a.Name() == "" {
		return errors.New("adapter name is required")
	}
	if _, exists := r.items[a.Version()]; exists {
		return fmt.Errorf("adapter for version %q already registered", a.Version())
	}
	r.items[a.Version()] = a
	return nil
}

func (r *Registry) Get(version string) (Adapter, bool) {
	a, ok := r.items[version]
	return a, ok
}

func (r *Registry) Versions() []string {
	versions := make([]string, 0, len(r.items))
	for version := range r.items {
		versions = append(versions, version)
	}
	sort.Strings(versions)
	return versions
}
