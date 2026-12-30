package adapter

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

// LifecycleAdapter is implemented by an adapter that owns runtime resources.
// Adapter metadata remains separate so existing registry-only adapters can be
// inspected without starting them.
type LifecycleAdapter interface {
	Adapter
	Validate(context.Context) error
	Initialize(context.Context) error
	Start(context.Context) error
	Health(context.Context) error
	Shutdown(context.Context) error
}

type State string

const (
	StateRegistered State = "registered"
	StateValidating State = "validating"
	StateInitializing State = "initializing"
	StateStarting State = "starting"
	StateRunning State = "running"
	StateUnhealthy State = "unhealthy"
	StateStopping State = "stopping"
	StateStopped State = "stopped"
	StateFailed State = "failed"
)

var ErrAdapterRunning = errors.New("adapter is already running")
var ErrAdapterNotRunning = errors.New("adapter is not running")
var ErrAdapterNeedsStop = errors.New("adapter resources must be shut down before restart")

type Snapshot struct {
	Version string    `json:"version"`
	Name string       `json:"name"`
	State State       `json:"state"`
	Capabilities []string `json:"capabilities"`
	UpdatedAt time.Time `json:"updated_at"`
	LastError string  `json:"last_error,omitempty"`
}

type lifecycleEntry struct {
	opMu sync.Mutex
	adapter LifecycleAdapter
	state State
	updatedAt time.Time
	lastError string
	initialized bool
}

// LifecycleManager serializes lifecycle operations per adapter version.
type LifecycleManager struct {
	mu sync.RWMutex
	items map[string]*lifecycleEntry
}

func NewLifecycleManager() *LifecycleManager {
	return &LifecycleManager{items: make(map[string]*lifecycleEntry)}
}

func (m *LifecycleManager) Register(a LifecycleAdapter) error {
	if a == nil {
		return errors.New("lifecycle adapter is nil")
	}
	version := a.Version()
	if version == "" {
		return errors.New("adapter version is required")
	}
	if a.Name() == "" {
		return errors.New("adapter name is required")
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, exists := m.items[version]; exists {
		return fmt.Errorf("adapter for version %q already registered", version)
	}
	m.items[version] = &lifecycleEntry{
		adapter: a,
		state: StateRegistered,
		updatedAt: time.Now().UTC(),
	}
	return nil
}

func (m *LifecycleManager) entry(version string) (*lifecycleEntry, error) {
	m.mu.RLock()
	entry := m.items[version]
	m.mu.RUnlock()
	if entry == nil {
		return nil, fmt.Errorf("adapter version %q is not registered", version)
	}
	return entry, nil
}

func (m *LifecycleManager) Start(ctx context.Context, version string) error {
	entry, err := m.entry(version)
	if err != nil {
		return err
	}
	entry.opMu.Lock()
	defer entry.opMu.Unlock()
	if entry.state == StateRunning || entry.state == StateUnhealthy {
		return ErrAdapterRunning
	}
	if entry.initialized {
		return ErrAdapterNeedsStop
	}
	m.setState(entry, StateValidating, "")
	if err := entry.adapter.Validate(ctx); err != nil {
		m.setState(entry, StateFailed, err.Error())
		return fmt.Errorf("validate adapter %q: %w", version, err)
	}
	m.setState(entry, StateInitializing, "")
	entry.initialized = true // Initialize may allocate resources before returning an error.
	if err := entry.adapter.Initialize(ctx); err != nil {
		cleanupErr := entry.adapter.Shutdown(ctx)
		entry.initialized = cleanupErr != nil
		m.setState(entry, StateFailed, joinErrors(err, cleanupErr).Error())
		return fmt.Errorf("initialize adapter %q: %w", version, joinErrors(err, cleanupErr))
	}
	m.setState(entry, StateStarting, "")
	if err := entry.adapter.Start(ctx); err != nil {
		cleanupErr := entry.adapter.Shutdown(ctx)
		entry.initialized = cleanupErr != nil
		m.setState(entry, StateFailed, joinErrors(err, cleanupErr).Error())
		return fmt.Errorf("start adapter %q: %w", version, joinErrors(err, cleanupErr))
	}
	if err := entry.adapter.Health(ctx); err != nil {
		cleanupErr := entry.adapter.Shutdown(ctx)
		entry.initialized = cleanupErr != nil
		m.setState(entry, StateFailed, joinErrors(err, cleanupErr).Error())
		return fmt.Errorf("adapter %q failed its startup health check: %w", version, joinErrors(err, cleanupErr))
	}
	m.setState(entry, StateRunning, "")
	return nil
}

func (m *LifecycleManager) CheckHealth(ctx context.Context, version string) error {
	entry, err := m.entry(version)
	if err != nil {
		return err
	}
	entry.opMu.Lock()
	defer entry.opMu.Unlock()
	if entry.state != StateRunning {
		return ErrAdapterNotRunning
	}
	if err := entry.adapter.Health(ctx); err != nil {
		m.setState(entry, StateUnhealthy, err.Error())
		return fmt.Errorf("adapter %q health check: %w", version, err)
	}
	return nil
}

func (m *LifecycleManager) Stop(ctx context.Context, version string) error {
	entry, err := m.entry(version)
	if err != nil {
		return err
	}
	entry.opMu.Lock()
	defer entry.opMu.Unlock()
	if !entry.initialized {
		m.setState(entry, StateStopped, "")
		return nil
	}
	m.setState(entry, StateStopping, "")
	if err := entry.adapter.Shutdown(ctx); err != nil {
		m.setState(entry, StateFailed, err.Error())
		return fmt.Errorf("shutdown adapter %q: %w", version, err)
	}
	entry.initialized = false
	m.setState(entry, StateStopped, "")
	return nil
}

func (m *LifecycleManager) Snapshot(version string) (Snapshot, bool) {
	entry, err := m.entry(version)
	if err != nil {
		return Snapshot{}, false
	}
	entry.opMu.Lock()
	defer entry.opMu.Unlock()
	return Snapshot{
		Version: entry.adapter.Version(),
		Name: entry.adapter.Name(),
		State: entry.state,
		Capabilities: append([]string(nil), entry.adapter.Capabilities()...),
		UpdatedAt: entry.updatedAt,
		LastError: entry.lastError,
	}, true
}

func (m *LifecycleManager) Versions() []string {
	m.mu.RLock()
	versions := make([]string, 0, len(m.items))
	for version := range m.items {
		versions = append(versions, version)
	}
	m.mu.RUnlock()
	sort.Strings(versions)
	return versions
}

func (m *LifecycleManager) setState(entry *lifecycleEntry, state State, lastError string) {
	entry.state = state
	entry.lastError = lastError
	entry.updatedAt = time.Now().UTC()
}

func joinErrors(primary, cleanup error) error {
	if cleanup == nil {
		return primary
	}
	if primary == nil {
		return cleanup
	}
	return errors.Join(primary, fmt.Errorf("cleanup: %w", cleanup))
}
