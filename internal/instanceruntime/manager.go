// Package instanceruntime coordinates independent engine processes for instances.
package instanceruntime

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/engineprofile"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/instance"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/supervisor"
)

var (
	ErrAlreadyManaged     = errors.New("instance already has a managed process")
	ErrNotManaged         = errors.New("instance has no process managed by this SUS process")
	ErrUnsafePath         = errors.New("engine profile path escapes its installation root")
	ErrManagerClosed      = errors.New("instance runtime manager is closed")
	ErrStartCanceled      = errors.New("instance startup was canceled")
	ErrUnsupportedRuntime = errors.New("engine profile does not support current runtime")
)

type process interface {
	Start() error
	Stop(time.Duration) error
	Snapshot() supervisor.Snapshot
	Done() <-chan struct{}
}

type processFactory func(supervisor.Config) (process, error)

// Manager owns one process manager per instance for the lifetime of this SUS process.
// It never attaches to a PID recovered from persistent metadata.
type Manager struct {
	mu             sync.Mutex
	instances      *instance.Repository
	profiles       *engineprofile.Repository
	root           string
	processes      map[string]process
	starting       map[string]context.CancelFunc
	closed         bool
	newProcess     processFactory
	healthInterval time.Duration
}

func New(instances *instance.Repository, profiles *engineprofile.Repository, root string) (*Manager, error) {
	if instances == nil || profiles == nil {
		return nil, errors.New("instance and engine profile repositories are required")
	}
	if strings.TrimSpace(root) == "" {
		return nil, errors.New("engine installation root is required")
	}
	absolute, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve engine installation root: %w", err)
	}
	info, err := os.Stat(absolute)
	if err != nil {
		return nil, fmt.Errorf("stat engine installation root: %w", err)
	}
	if !info.IsDir() {
		return nil, errors.New("engine installation root must be a directory")
	}
	absolute, err = filepath.EvalSymlinks(absolute)
	if err != nil {
		return nil, fmt.Errorf("resolve engine installation root symlinks: %w", err)
	}
	return &Manager{
		instances:      instances,
		profiles:       profiles,
		root:           absolute,
		processes:      make(map[string]process),
		starting:       make(map[string]context.CancelFunc),
		healthInterval: 10 * time.Second,
		newProcess: func(config supervisor.Config) (process, error) {
			return supervisor.New(config)
		},
	}, nil
}

// Start starts the configured executable for one instance. The executable must
// already be installed beneath root/<profile-id>; this method never downloads,
// extracts, or installs artifacts.
func (m *Manager) Start(id string) error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return ErrManagerClosed
	}
	if _, exists := m.starting[id]; exists {
		m.mu.Unlock()
		return ErrAlreadyManaged
	}
	record, err := m.instances.Get(id)
	if err != nil {
		m.mu.Unlock()
		return fmt.Errorf("load instance: %w", err)
	}
	if existing, exists := m.processes[id]; exists {
		snapshot := existing.Snapshot()
		if snapshot.Running {
			m.mu.Unlock()
			return ErrAlreadyManaged
		}
		delete(m.processes, id)
		switch record.Observed {
		case instance.StateStarting, instance.StateRunning, instance.StateUnhealthy, instance.StateStopping:
			if _, err := m.instances.SetObserved(id, instance.StateCrashed, processExitReason(snapshot)); err != nil {
				m.mu.Unlock()
				return fmt.Errorf("reconcile exited instance before restart: %w", err)
			}
		}
	}
	profile, err := m.profiles.Get(record.ProfileID)
	if err != nil {
		m.mu.Unlock()
		return fmt.Errorf("load engine profile: %w", err)
	}
	config, err := m.resolveConfig(profile)
	if err != nil {
		_, _ = m.instances.SetObserved(id, instance.StateCrashed, err.Error())
		m.mu.Unlock()
		return err
	}
	if _, err := m.instances.SetDesired(id, instance.DesiredRunning); err != nil {
		m.mu.Unlock()
		return fmt.Errorf("set desired state: %w", err)
	}
	if _, err := m.instances.SetObserved(id, instance.StateStarting, ""); err != nil {
		m.mu.Unlock()
		return fmt.Errorf("mark instance starting: %w", err)
	}
	proc, err := m.newProcess(config)
	if err != nil {
		_, _ = m.instances.SetObserved(id, instance.StateCrashed, err.Error())
		m.mu.Unlock()
		return fmt.Errorf("configure instance process: %w", err)
	}
	if err := proc.Start(); err != nil {
		_, _ = m.instances.SetObserved(id, instance.StateCrashed, err.Error())
		m.mu.Unlock()
		return fmt.Errorf("start instance process: %w", err)
	}
	m.processes[id] = proc
	timeout := time.Duration(profile.Readiness.TimeoutSeconds) * time.Second
	readinessCtx, cancel := context.WithTimeout(context.Background(), timeout)
	m.starting[id] = cancel
	m.mu.Unlock()

	// Readiness probes may take seconds. Do not hold the manager lock here:
	// Stop and Close must remain responsive while an engine is warming up.
	// Also observe desired-state changes made directly through the API so a
	// pending startup can be canceled without waiting for the readiness timeout.
	watchDone := make(chan struct{})
	go m.watchStartupDesiredState(readinessCtx, id, cancel, watchDone)
	readinessErr := waitForReadiness(readinessCtx, profile.Readiness, proc)
	cancel()
	<-watchDone

	m.mu.Lock()
	delete(m.starting, id)
	current, exists := m.processes[id]
	if !exists || current != proc {
		m.mu.Unlock()
		return ErrStartCanceled
	}
	currentRecord, recordErr := m.instances.Get(id)
	if recordErr != nil {
		stopErr := proc.Stop(5 * time.Second)
		observed := instance.StateCrashed
		if !proc.Snapshot().Running {
			delete(m.processes, id)
		} else {
			// The process is still owned and alive; keep monitoring it even
			// though startup could not confirm its persisted instance record.
			observed = instance.StateUnhealthy
			go m.monitorInstance(id, proc, profile.Readiness)
		}
		_, stateErr := m.instances.SetObserved(id, observed, recordErr.Error())
		m.mu.Unlock()
		return errors.Join(
			fmt.Errorf("reload instance after readiness: %w", recordErr),
			wrapOptionalError("stop process after instance reload failure", stopErr),
			wrapOptionalError("record crashed instance after reload failure", stateErr),
		)
	}
	if currentRecord.Desired != instance.DesiredRunning {
		m.mu.Unlock()
		// The desired state may be changed directly through the repository/API
		// while readiness is pending. Do not leave the newly started process
		// running without a monitor when startup observes that cancellation.
		stopErr := m.Stop(id)
		return errors.Join(ErrStartCanceled, wrapOptionalError("stop instance after desired state changed during startup", stopErr))
	}
	if readinessErr != nil {
		observed := instance.StateUnhealthy
		if !proc.Snapshot().Running {
			observed = instance.StateCrashed
		}
		if _, stateErr := m.instances.SetObserved(id, observed, readinessErr.Error()); stateErr != nil {
			go m.monitorInstance(id, proc, profile.Readiness)
			m.mu.Unlock()
			return fmt.Errorf("readiness failed (%v) and state update failed: %w", readinessErr, stateErr)
		}
		go m.monitorInstance(id, proc, profile.Readiness)
		m.mu.Unlock()
		return fmt.Errorf("instance did not become ready: %w", readinessErr)
	}
	if _, err := m.instances.SetObserved(id, instance.StateRunning, ""); err != nil {
		stopErr := proc.Stop(5 * time.Second)
		observed := instance.StateCrashed
		if !proc.Snapshot().Running {
			delete(m.processes, id)
		} else {
			// Keep ownership and monitoring if persistence failed and the
			// process could not actually be stopped.
			observed = instance.StateUnhealthy
			go m.monitorInstance(id, proc, profile.Readiness)
		}
		_, stateErr := m.instances.SetObserved(id, observed, err.Error())
		m.mu.Unlock()
		return errors.Join(
			fmt.Errorf("record running instance: %w", err),
			wrapOptionalError("stop process after running-state persistence failure", stopErr),
			wrapOptionalError("record process state after running-state persistence failure", stateErr),
		)
	}
	go m.monitorInstance(id, proc, profile.Readiness)
	m.mu.Unlock()
	return nil
}

// watchStartupDesiredState cancels readiness when the persisted desired state
// changes away from running. Repository read errors are transient and retried.
func (m *Manager) watchStartupDesiredState(ctx context.Context, id string, cancel context.CancelFunc, done chan<- struct{}) {
	defer close(done)
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			record, err := m.instances.Get(id)
			if err == nil && record.Desired != instance.DesiredRunning {
				cancel()
				return
			}
		}
	}
}

// Stop stops only a process started by this Manager. It never signals a PID
// loaded from disk or discovered outside this process.
func (m *Manager) Stop(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if cancel, starting := m.starting[id]; starting {
		cancel()
	}

	proc, exists := m.processes[id]
	record, recordErr := m.instances.Get(id)
	if recordErr != nil {
		if !exists {
			return fmt.Errorf("load instance: %w", recordErr)
		}
	}
	var stopErrors []error
	if recordErr != nil {
		stopErrors = append(stopErrors, fmt.Errorf("load instance: %w", recordErr))
	}
	if !exists {
		if record.Observed == instance.StateCreated || record.Observed == instance.StateStopped ||
			record.Observed == instance.StateCrashed || record.Observed == instance.StateRecoveryRequired ||
			record.Observed == instance.StateOrphaned {
			_, err := m.instances.SetDesired(id, instance.DesiredStopped)
			return errors.Join(errors.Join(stopErrors...), err)
		}
		if len(stopErrors) > 0 {
			return errors.Join(stopErrors...)
		}
		return ErrNotManaged
	}

	// A failed state write must not leave a process owned by this manager
	// running. Record errors, but continue through the actual stop operation.
	_, desiredErr := m.instances.SetDesired(id, instance.DesiredStopped)
	if desiredErr != nil {
		stopErrors = append(stopErrors, fmt.Errorf("set desired state: %w", desiredErr))
	}
	snapshot := proc.Snapshot()
	if !snapshot.Running {
		delete(m.processes, id)
		if recordErr == nil && record.Observed != instance.StateCrashed && record.Observed != instance.StateStopped {
			if _, err := m.instances.SetObserved(id, instance.StateCrashed, processExitReason(snapshot)); err != nil {
				stopErrors = append(stopErrors, fmt.Errorf("record exited instance: %w", err))
			}
		}
		if desiredErr != nil {
			if _, err := m.instances.SetDesired(id, instance.DesiredStopped); err != nil {
				stopErrors = append(stopErrors, fmt.Errorf("retry desired stopped state: %w", err))
			}
		}
		if _, err := m.instances.SetObserved(id, instance.StateStopped, ""); err != nil {
			stopErrors = append(stopErrors, fmt.Errorf("record stopped instance: %w", err))
		}
		return errors.Join(stopErrors...)
	}

	if _, err := m.instances.SetObserved(id, instance.StateStopping, ""); err != nil {
		stopErrors = append(stopErrors, fmt.Errorf("mark instance stopping: %w", err))
	}
	stopTimeout := 5 * time.Second
	if recordErr == nil {
		if profile, err := m.profiles.Get(record.ProfileID); err == nil && profile.Stop.TimeoutSeconds > 0 {
			stopTimeout = time.Duration(profile.Stop.TimeoutSeconds) * time.Second
		}
	}
	stopErr := proc.Stop(stopTimeout)
	if stopErr != nil {
		stopErrors = append(stopErrors, fmt.Errorf("stop instance process: %w", stopErr))
	}
	if proc.Snapshot().Running {
		if stopErr == nil {
			stopErrors = append(stopErrors, errors.New("process remains running after stop returned successfully"))
		}
		// Keep ownership so a later Stop can retry; never report a live
		// process as stopped or forget the only handle capable of stopping it.
		if desiredErr != nil {
			if _, err := m.instances.SetDesired(id, instance.DesiredStopped); err != nil {
				stopErrors = append(stopErrors, fmt.Errorf("retry desired stopped state: %w", err))
			}
		}
		return errors.Join(stopErrors...)
	}
	delete(m.processes, id)
	if desiredErr != nil {
		if _, err := m.instances.SetDesired(id, instance.DesiredStopped); err != nil {
			stopErrors = append(stopErrors, fmt.Errorf("retry desired stopped state: %w", err))
		}
	}
	lastError := ""
	if stopErr != nil {
		lastError = stopErr.Error()
	}
	if _, err := m.instances.SetObserved(id, instance.StateStopped, lastError); err != nil {
		stopErrors = append(stopErrors, fmt.Errorf("record stopped instance: %w", err))
	}
	return errors.Join(stopErrors...)
}

func wrapOptionalError(operation string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", operation, err)
}

func waitForReadiness(ctx context.Context, readiness engineprofile.Readiness, proc process) error {
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	done := proc.Done()
	var lastErr error

	for {
		if done != nil {
			select {
			case <-done:
				return fmt.Errorf("process exited before readiness: %s", processExitReason(proc.Snapshot()))
			default:
			}
		}
		probeCtx, probeCancel := context.WithTimeout(ctx, 2*time.Second)
		err := probeReadiness(probeCtx, readiness, proc)
		probeCancel()
		if err == nil {
			return nil
		}
		lastErr = err

		select {
		case <-ctx.Done():
			return fmt.Errorf("readiness probe ended (%s): %w", ctx.Err(), lastErr)
		case <-done:
			return fmt.Errorf("process exited before readiness: %s", processExitReason(proc.Snapshot()))
		case <-ticker.C:
		}
	}
}

func probeReadiness(ctx context.Context, readiness engineprofile.Readiness, proc process) error {
	switch readiness.Kind {
	case "process":
		if !proc.Snapshot().Running {
			return errors.New("managed process is not running")
		}
		return nil
	case "tcp":
		conn, err := (&net.Dialer{Timeout: 2 * time.Second}).DialContext(ctx, "tcp", readiness.Address)
		if err != nil {
			return err
		}
		return conn.Close()
	case "http":
		endpoint := "http://" + readiness.Address + readiness.Path
		request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
		if err != nil {
			return fmt.Errorf("create HTTP readiness request: %w", err)
		}
		client := &http.Client{
			Timeout: 2 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
		response, err := client.Do(request)
		if err != nil {
			return err
		}
		defer response.Body.Close()
		if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
			return fmt.Errorf("HTTP readiness returned status %d", response.StatusCode)
		}
		return nil
	default:
		return fmt.Errorf("unsupported readiness kind %q", readiness.Kind)
	}
}

// monitorInstance continuously reconciles process exit and readiness while the
// instance is desired to run. Probe I/O happens without holding the manager lock.
func (m *Manager) monitorInstance(id string, proc process, readiness engineprofile.Readiness) {
	done := proc.Done()
	interval := m.healthInterval
	if interval <= 0 {
		interval = 10 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-done:
			// A transient repository read/write failure must not permanently
			// abandon reconciliation of a process that has already exited.
			for !m.reconcileExit(id, proc) {
				timer := time.NewTimer(interval)
				<-timer.C
			}
			return
		case <-ticker.C:
			if !proc.Snapshot().Running {
				for !m.reconcileExit(id, proc) {
					timer := time.NewTimer(interval)
					<-timer.C
				}
				return
			}
			probeTimeout := time.Duration(readiness.TimeoutSeconds) * time.Second
			if probeTimeout <= 0 || probeTimeout > 5*time.Second {
				probeTimeout = 5 * time.Second
			}
			ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
			err := probeReadiness(ctx, readiness, proc)
			cancel()

			m.mu.Lock()
			current, exists := m.processes[id]
			if !exists || current != proc {
				m.mu.Unlock()
				return
			}
			record, getErr := m.instances.Get(id)
			if getErr != nil {
				// Keep the monitor alive and retry on the next health interval.
				m.mu.Unlock()
				continue
			}
			if record.Desired == instance.DesiredStopped {
				// Desired state can be changed through the API independently of
				// the runtime endpoints. Reconcile it here instead of abandoning
				// monitoring while leaving an owned process alive.
				m.mu.Unlock()
				stopErr := m.Stop(id)
				if stopErr == nil || !proc.Snapshot().Running {
					return
				}
				// If stopping failed and the process is still alive, retain this
				// monitor so a later health interval can retry the stop.
				continue
			}
			if record.Desired != instance.DesiredRunning {
				m.mu.Unlock()
				return
			}
			if err != nil && record.Observed == instance.StateRunning {
				_, _ = m.instances.SetObserved(id, instance.StateUnhealthy, err.Error())
			} else if err == nil && record.Observed == instance.StateUnhealthy {
				_, _ = m.instances.SetObserved(id, instance.StateRunning, "")
			}
			m.mu.Unlock()
		}
	}
}

func (m *Manager) reconcileExit(id string, proc process) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	current, exists := m.processes[id]
	if !exists || current != proc {
		return true
	}
	record, err := m.instances.Get(id)
	if err != nil {
		return false
	}
	if record.Desired == instance.DesiredStopped {
		if record.Observed != instance.StateStopped {
			if _, err := m.instances.SetObserved(id, instance.StateStopped, ""); err != nil {
				return false
			}
		}
		delete(m.processes, id)
		return true
	}
	if record.Desired != instance.DesiredRunning {
		return true
	}
	if record.Observed != instance.StateRunning && record.Observed != instance.StateStarting &&
		record.Observed != instance.StateUnhealthy {
		return true
	}
	_, err = m.instances.SetObserved(id, instance.StateCrashed, processExitReason(proc.Snapshot()))
	return err == nil
}

func processExitReason(snapshot supervisor.Snapshot) string {
	if snapshot.LastError != "" {
		return snapshot.LastError
	}
	if snapshot.ExitCode != nil {
		return fmt.Sprintf("engine process exited unexpectedly with exit code %d", *snapshot.ExitCode)
	}
	return "engine process exited unexpectedly"
}

func (m *Manager) Snapshot(id string) (supervisor.Snapshot, error) {
	if _, err := m.instances.Get(id); err != nil {
		return supervisor.Snapshot{}, fmt.Errorf("load instance: %w", err)
	}
	m.mu.Lock()
	proc, exists := m.processes[id]
	m.mu.Unlock()
	if !exists {
		return supervisor.Snapshot{}, ErrNotManaged
	}
	return proc.Snapshot(), nil
}

func (m *Manager) resolveConfig(profile engineprofile.Profile) (supervisor.Config, error) {
	if !containsString(profile.Runtime.GOOS, runtime.GOOS) || !containsString(profile.Runtime.GOARCH, runtime.GOARCH) {
		return supervisor.Config{}, fmt.Errorf("%w: engine profile %q does not support current runtime %s/%s", ErrUnsupportedRuntime, profile.ID, runtime.GOOS, runtime.GOARCH)
	}
	profileRoot, err := safePath(m.root, filepath.Join(m.root, profile.ID))
	if err != nil {
		return supervisor.Config{}, err
	}
	executablePath := filepath.FromSlash(profile.Launch.Executable)
	if filepath.IsAbs(executablePath) {
		return supervisor.Config{}, errors.New("absolute launch executable paths are not permitted by the instance runtime")
	}
	executable, err := safePath(profileRoot, filepath.Join(profileRoot, executablePath))
	if err != nil {
		return supervisor.Config{}, fmt.Errorf("resolve launch executable: %w", err)
	}
	executableInfo, err := os.Stat(executable)
	if err != nil {
		return supervisor.Config{}, fmt.Errorf("inspect launch executable: %w", err)
	}
	if !executableInfo.Mode().IsRegular() {
		return supervisor.Config{}, errors.New("launch executable must be a regular file")
	}
	if executableInfo.Mode().Perm()&0o111 == 0 {
		return supervisor.Config{}, errors.New("launch executable lacks execute permission; grant execute permission to the installed engine binary")
	}
	workingDir := profileRoot
	if profile.Launch.WorkingDir != "" {
		workingDir, err = safePath(profileRoot, filepath.Join(profileRoot, filepath.FromSlash(profile.Launch.WorkingDir)))
		if err != nil {
			return supervisor.Config{}, fmt.Errorf("resolve launch working directory: %w", err)
		}
	}
	return supervisor.Config{
		Executable: executable,
		Args:       append([]string(nil), profile.Launch.Args...),
		Dir:        workingDir,
	}, nil
}

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func safePath(root, candidate string) (string, error) {
	resolvedRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("resolve root: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(candidate)
	if err != nil {
		return "", fmt.Errorf("resolve candidate: %w", err)
	}
	relative, err := filepath.Rel(resolvedRoot, resolved)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", ErrUnsafePath
	}
	return resolved, nil
}

// Close prevents new starts and gracefully stops every process owned by this
// manager. It never attempts to attach to or signal PIDs recovered from disk.
func (m *Manager) Close() error {
	m.mu.Lock()
	m.closed = true
	ids := make([]string, 0, len(m.processes))
	for id := range m.processes {
		ids = append(ids, id)
	}
	m.mu.Unlock()

	sort.Strings(ids)
	var closeErrors []error
	for _, id := range ids {
		if err := m.Stop(id); err != nil {
			closeErrors = append(closeErrors, fmt.Errorf("stop instance %q: %w", id, err))
		}
	}
	return errors.Join(closeErrors...)
}
