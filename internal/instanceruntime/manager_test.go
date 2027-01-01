package instanceruntime

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/engineprofile"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/instance"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/store"
	"github.com/echo-leaf/echo-leaf-starrail-universal-server/internal/supervisor"
)

type fakeProcess struct {
	mu       sync.Mutex
	running  bool
	startErr error
	stopErr  error
	stopWait time.Duration
	done     chan struct{}
	once     sync.Once
}

func (p *fakeProcess) Start() error {
	if p.startErr != nil {
		return p.startErr
	}
	p.mu.Lock()
	p.running = true
	p.done = make(chan struct{})
	p.mu.Unlock()
	return nil
}

func (p *fakeProcess) Stop(timeout time.Duration) error {
	p.mu.Lock()
	p.stopWait = timeout
	p.running = false
	p.mu.Unlock()
	p.finish()
	return p.stopErr
}

func (p *fakeProcess) Done() <-chan struct{} {
	return p.done
}

func (p *fakeProcess) exit() {
	p.mu.Lock()
	p.running = false
	p.mu.Unlock()
	p.finish()
}

func (p *fakeProcess) finish() {
	if p.done != nil {
		p.once.Do(func() { close(p.done) })
	}
}

func (p *fakeProcess) Snapshot() supervisor.Snapshot {
	p.mu.Lock()
	running := p.running
	p.mu.Unlock()
	return supervisor.Snapshot{Configured: true, Running: running, PID: 1234}
}

func setupRuntime(t *testing.T, readinessOverride ...engineprofile.Readiness) (*Manager, *instance.Repository, *engineprofile.Repository, string) {
	t.Helper()
	data, err := store.NewJSON(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	instances, err := instance.NewRepository(data)
	if err != nil {
		t.Fatal(err)
	}
	profiles, err := engineprofile.NewRepository(data)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	profileRoot := filepath.Join(root, "demo-engine")
	if err := os.MkdirAll(profileRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(profileRoot, "engine")
	if err := os.WriteFile(executable, []byte("placeholder"), 0o700); err != nil {
		t.Fatal(err)
	}
	readiness := engineprofile.Readiness{Kind: "process", TimeoutSeconds: 10}
	if len(readinessOverride) > 0 {
		readiness = readinessOverride[0]
	}
	profile := engineprofile.Profile{
		SchemaVersion: 1,
		ID:            "demo-engine",
		Version:       "1.0.0",
		License:       "MIT",
		Runtime:       engineprofile.Runtime{GOOS: []string{runtime.GOOS}, GOARCH: []string{runtime.GOARCH}},
		Artifact:      engineprofile.Artifact{URL: "https://example.org/engine.tar.gz", Revision: "v1.0.0", SHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
		Launch:        engineprofile.Launch{Executable: "engine"},
		Readiness:     readiness,
		Stop:          engineprofile.StopPolicy{TimeoutSeconds: 10},
	}
	if _, err := profiles.Create(profile); err != nil {
		t.Fatal(err)
	}
	if _, err := instances.Create("world-1", "World One", profile.ID); err != nil {
		t.Fatal(err)
	}
	manager, err := New(instances, profiles, root)
	if err != nil {
		t.Fatal(err)
	}
	return manager, instances, profiles, root
}

func TestStopUsesProfileStopTimeout(t *testing.T) {
	manager, _, _, _ := setupRuntime(t)
	fake := &fakeProcess{}
	manager.newProcess = func(supervisor.Config) (process, error) { return fake, nil }
	if err := manager.Start("world-1"); err != nil {
		t.Fatal(err)
	}
	if err := manager.Stop("world-1"); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	got := fake.stopWait
	fake.mu.Unlock()
	if want := 10 * time.Second; got != want {
		t.Fatalf("process stop timeout=%s, want profile policy %s", got, want)
	}
}

func TestResolveConfigRejectsUnsupportedRuntime(t *testing.T) {
	manager, _, profiles, _ := setupRuntime(t)
	profile, err := profiles.Get("demo-engine")
	if err != nil {
		t.Fatal(err)
	}

	otherGOOS := "android"
	if runtime.GOOS == "android" {
		otherGOOS = "linux"
	}
	profile.Runtime.GOOS = []string{otherGOOS}
	if _, err := manager.resolveConfig(profile); !errors.Is(err, ErrUnsupportedRuntime) || !strings.Contains(err.Error(), "does not support current runtime") {
		t.Fatalf("resolveConfig() with unsupported GOOS error=%v", err)
	}

	otherGOARCH := "arm64"
	if runtime.GOARCH == "arm64" {
		otherGOARCH = "amd64"
	}
	profile.Runtime.GOOS = []string{runtime.GOOS}
	profile.Runtime.GOARCH = []string{otherGOARCH}
	if _, err := manager.resolveConfig(profile); !errors.Is(err, ErrUnsupportedRuntime) || !strings.Contains(err.Error(), "does not support current runtime") {
		t.Fatalf("resolveConfig() with unsupported GOARCH error=%v", err)
	}
}

func TestHTTPReadinessProbeAcceptsSuccessfulHealthResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	fake := &fakeProcess{}
	if err := fake.Start(); err != nil {
		t.Fatal(err)
	}
	readiness := engineprofile.Readiness{
		Kind: "http", Address: server.Listener.Addr().String(), Path: "/health", TimeoutSeconds: 2,
	}
	if err := waitForReadiness(context.Background(), readiness, fake); err != nil {
		t.Fatalf("successful HTTP readiness probe failed: %v", err)
	}
}

func TestHTTPReadinessProbeRejectsUnsuccessfulHealthResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "not ready", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	fake := &fakeProcess{}
	if err := fake.Start(); err != nil {
		t.Fatal(err)
	}
	readiness := engineprofile.Readiness{
		Kind: "http", Address: server.Listener.Addr().String(), Path: "/health", TimeoutSeconds: 1,
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := waitForReadiness(ctx, readiness, fake); err == nil {
		t.Fatal("expected unsuccessful HTTP readiness response to time out")
	}
}

func TestTCPReadinessProbeConnectsToConfiguredEndpoint(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	fake := &fakeProcess{}
	if err := fake.Start(); err != nil {
		t.Fatal(err)
	}
	readiness := engineprofile.Readiness{
		Kind: "tcp", Address: listener.Addr().String(), TimeoutSeconds: 2,
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := probeReadiness(ctx, readiness, fake); err != nil {
		t.Fatalf("TCP readiness probe failed: %v", err)
	}
}

func TestManagerContinuouslyReconcilesReadinessHealth(t *testing.T) {
	var healthy atomic.Bool
	healthy.Store(true)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if !healthy.Load() {
			http.Error(w, "unhealthy", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	readiness := engineprofile.Readiness{
		Kind: "http", Address: server.Listener.Addr().String(), Path: "/health", TimeoutSeconds: 2,
	}
	manager, instances, _, _ := setupRuntime(t, readiness)
	manager.healthInterval = 10 * time.Millisecond
	fake := &fakeProcess{}
	manager.newProcess = func(supervisor.Config) (process, error) { return fake, nil }
	if err := manager.Start("world-1"); err != nil {
		t.Fatalf("initial readiness: %v", err)
	}

	waitForObserved := func(want instance.ObservedState) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			record, err := instances.Get("world-1")
			if err != nil {
				t.Fatal(err)
			}
			if record.Observed == want {
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
		record, _ := instances.Get("world-1")
		t.Fatalf("observed state=%s, want %s", record.Observed, want)
	}

	healthy.Store(false)
	waitForObserved(instance.StateUnhealthy)
	healthy.Store(true)
	waitForObserved(instance.StateRunning)
	if err := manager.Stop("world-1"); err != nil {
		t.Fatal(err)
	}
}

func TestManagerMonitorRetriesTransientInstanceReadFailure(t *testing.T) {
	var healthy atomic.Bool
	healthy.Store(true)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if !healthy.Load() {
			http.Error(w, "unhealthy", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	data, err := store.NewJSON(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	failingStore := &failOnceProfiles{Profiles: data}
	instances, err := instance.NewRepository(failingStore)
	if err != nil {
		t.Fatal(err)
	}
	profiles, err := engineprofile.NewRepository(data)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	profileRoot := filepath.Join(root, "demo-engine")
	if err := os.MkdirAll(profileRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profileRoot, "engine"), []byte("placeholder"), 0o700); err != nil {
		t.Fatal(err)
	}
	profile := engineprofile.Profile{
		SchemaVersion: 1,
		ID:            "demo-engine",
		Version:       "1.0.0",
		License:       "MIT",
		Runtime:       engineprofile.Runtime{GOOS: []string{runtime.GOOS}, GOARCH: []string{runtime.GOARCH}},
		Artifact:      engineprofile.Artifact{URL: "https://example.org/engine.tar.gz", Revision: "v1.0.0", SHA256: strings.Repeat("a", 64)},
		Launch:        engineprofile.Launch{Executable: "engine"},
		Readiness:     engineprofile.Readiness{Kind: "http", Address: server.Listener.Addr().String(), Path: "/health", TimeoutSeconds: 2},
		Stop:          engineprofile.StopPolicy{TimeoutSeconds: 10},
	}
	if _, err := profiles.Create(profile); err != nil {
		t.Fatal(err)
	}
	if _, err := instances.Create("world-1", "World One", profile.ID); err != nil {
		t.Fatal(err)
	}
	manager, err := New(instances, profiles, root)
	if err != nil {
		t.Fatal(err)
	}
	manager.healthInterval = 10 * time.Millisecond
	fake := &fakeProcess{}
	manager.newProcess = func(supervisor.Config) (process, error) { return fake, nil }
	if err := manager.Start("world-1"); err != nil {
		t.Fatalf("initial readiness: %v", err)
	}

	// Fail exactly one repository read during a failed health probe. The
	// monitor must retry rather than silently stop monitoring this instance.
	failingStore.failGet.Store(true)
	healthy.Store(false)
	// Allow multiple monitor intervals without performing a competing read
	// through the injected store, so the one-shot failure is consumed by the monitor.
	time.Sleep(100 * time.Millisecond)
	record, err := instances.Get("world-1")
	if err != nil {
		t.Fatal(err)
	}
	if record.Observed != instance.StateUnhealthy {
		t.Fatalf("monitor did not recover from transient repository read failure; observed=%s", record.Observed)
	}
	// Also verify that an exited process is eventually reconciled when the
	// first repository read after its Done notification fails.
	failingStore.failGet.Store(true)
	fake.exit()
	time.Sleep(100 * time.Millisecond)
	record, err = instances.Get("world-1")
	if err != nil {
		t.Fatal(err)
	}
	if record.Observed != instance.StateCrashed {
		t.Fatalf("exit reconciliation did not retry transient repository read failure; observed=%s", record.Observed)
	}
	if err := manager.Stop("world-1"); err != nil {
		t.Fatal(err)
	}
}

func TestManagerMonitorStopsProcessWhenDesiredStateChangesToStopped(t *testing.T) {
	manager, instances, _, _ := setupRuntime(t)
	manager.healthInterval = 10 * time.Millisecond
	fake := &fakeProcess{}
	manager.newProcess = func(supervisor.Config) (process, error) { return fake, nil }
	if err := manager.Start("world-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := instances.SetDesired("world-1", instance.DesiredStopped); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		record, err := instances.Get("world-1")
		if err != nil {
			t.Fatal(err)
		}
		if !fake.Snapshot().Running && record.Observed == instance.StateStopped {
			if _, err := manager.Snapshot("world-1"); !errors.Is(err, ErrNotManaged) {
				t.Fatalf("stopped process should no longer be managed; snapshot error=%v", err)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	record, _ := instances.Get("world-1")
	t.Fatalf("desired stopped state was not reconciled; running=%t observed=%s", fake.Snapshot().Running, record.Observed)
}

func TestManagerReconcilesExitedProcessAfterDesiredStopped(t *testing.T) {
	manager, instances, _, _ := setupRuntime(t)
	manager.healthInterval = 10 * time.Millisecond
	fake := &fakeProcess{}
	manager.newProcess = func(supervisor.Config) (process, error) { return fake, nil }
	if err := manager.Start("world-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := instances.SetDesired("world-1", instance.DesiredStopped); err != nil {
		t.Fatal(err)
	}
	fake.exit()

	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		record, err := instances.Get("world-1")
		if err != nil {
			t.Fatal(err)
		}
		if record.Observed == instance.StateStopped {
			if _, err := manager.Snapshot("world-1"); !errors.Is(err, ErrNotManaged) {
				t.Fatalf("exited process should be removed from manager; snapshot error=%v", err)
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	record, _ := instances.Get("world-1")
	t.Fatalf("exited process was not reconciled to stopped; observed=%s", record.Observed)
}

func TestManagerRecordsUnhealthyWhenReadinessTimesOut(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "starting", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	readiness := engineprofile.Readiness{
		Kind: "http", Address: server.Listener.Addr().String(), Path: "/health", TimeoutSeconds: 1,
	}
	manager, instances, _, _ := setupRuntime(t, readiness)
	fake := &fakeProcess{}
	manager.newProcess = func(supervisor.Config) (process, error) { return fake, nil }
	if err := manager.Start("world-1"); err == nil {
		t.Fatal("expected readiness timeout")
	}
	record, err := instances.Get("world-1")
	if err != nil {
		t.Fatal(err)
	}
	if record.Observed != instance.StateUnhealthy || record.Desired != instance.DesiredRunning {
		t.Fatalf("unexpected state after readiness timeout: %#v", record)
	}
	if !fake.Snapshot().Running {
		t.Fatal("readiness timeout should not silently kill the running process")
	}
	if err := manager.Stop("world-1"); err != nil {
		t.Fatal(err)
	}
}

func TestManagerStartsAndStopsIndependentInstanceProcess(t *testing.T) {
	manager, instances, _, _ := setupRuntime(t)
	fake := &fakeProcess{}
	manager.newProcess = func(config supervisor.Config) (process, error) {
		if config.Executable == "" || config.Dir == "" {
			t.Fatal("expected resolved executable and working directory")
		}
		return fake, nil
	}
	if err := manager.Start("world-1"); err != nil {
		t.Fatal(err)
	}
	record, err := instances.Get("world-1")
	if err != nil {
		t.Fatal(err)
	}
	if record.Desired != instance.DesiredRunning || record.Observed != instance.StateRunning {
		t.Fatalf("unexpected started record: %#v", record)
	}
	snapshot, err := manager.Snapshot("world-1")
	if err != nil || !snapshot.Running {
		t.Fatalf("snapshot=%#v err=%v", snapshot, err)
	}
	if err := manager.Start("world-1"); !errors.Is(err, ErrAlreadyManaged) {
		t.Fatalf("second Start error=%v; want ErrAlreadyManaged", err)
	}
	if err := manager.Stop("world-1"); err != nil {
		t.Fatal(err)
	}
	record, err = instances.Get("world-1")
	if err != nil {
		t.Fatal(err)
	}
	if record.Desired != instance.DesiredStopped || record.Observed != instance.StateStopped {
		t.Fatalf("unexpected stopped record: %#v", record)
	}
	if fake.Snapshot().Running {
		t.Fatal("process remains running after Stop")
	}
}

func TestManagerMarksUnexpectedProcessExitAsCrashed(t *testing.T) {
	manager, instances, _, _ := setupRuntime(t)
	fake := &fakeProcess{}
	manager.newProcess = func(supervisor.Config) (process, error) { return fake, nil }
	if err := manager.Start("world-1"); err != nil {
		t.Fatal(err)
	}
	fake.exit()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		record, err := instances.Get("world-1")
		if err != nil {
			t.Fatal(err)
		}
		if record.Observed == instance.StateCrashed {
			if record.LastError == "" {
				t.Fatal("crashed instance must explain the unexpected exit")
			}
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	record, _ := instances.Get("world-1")
	t.Fatalf("unexpected exit was not reconciled; observed=%s", record.Observed)
}

func TestManagerCanRestartAfterUnexpectedExit(t *testing.T) {
	manager, instances, _, _ := setupRuntime(t)
	var processes []*fakeProcess
	manager.newProcess = func(supervisor.Config) (process, error) {
		fake := &fakeProcess{}
		processes = append(processes, fake)
		return fake, nil
	}
	if err := manager.Start("world-1"); err != nil {
		t.Fatal(err)
	}
	processes[0].exit()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		record, err := instances.Get("world-1")
		if err != nil {
			t.Fatal(err)
		}
		if record.Observed == instance.StateCrashed {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	record, err := instances.Get("world-1")
	if err != nil {
		t.Fatal(err)
	}
	if record.Observed != instance.StateCrashed {
		t.Fatalf("instance did not reach crashed state: %s", record.Observed)
	}
	if err := manager.Start("world-1"); err != nil {
		t.Fatalf("restart after crash: %v", err)
	}
	if len(processes) != 2 || !processes[1].Snapshot().Running {
		t.Fatal("expected a new process to be running after restart")
	}
	if err := manager.Stop("world-1"); err != nil {
		t.Fatal(err)
	}
}

func TestManagerStopDoesNotMarkExpectedExitAsCrash(t *testing.T) {
	manager, instances, _, _ := setupRuntime(t)
	fake := &fakeProcess{}
	manager.newProcess = func(supervisor.Config) (process, error) { return fake, nil }
	if err := manager.Start("world-1"); err != nil {
		t.Fatal(err)
	}
	if err := manager.Stop("world-1"); err != nil {
		t.Fatal(err)
	}
	record, err := instances.Get("world-1")
	if err != nil {
		t.Fatal(err)
	}
	if record.Observed != instance.StateStopped {
		t.Fatalf("expected stop was misclassified: %#v", record)
	}
}

func TestManagerRejectsExecutableSymlinkEscape(t *testing.T) {
	manager, instances, _, root := setupRuntime(t)
	profileRoot := filepath.Join(root, "demo-engine")
	outside := filepath.Join(t.TempDir(), "outside-engine")
	if err := os.WriteFile(outside, []byte("outside"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(profileRoot, "engine")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(profileRoot, "engine")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	manager.newProcess = func(supervisor.Config) (process, error) {
		t.Fatal("must not create a process for an escaping symlink")
		return nil, nil
	}
	if err := manager.Start("world-1"); !errors.Is(err, ErrUnsafePath) {
		t.Fatalf("Start error=%v; want ErrUnsafePath", err)
	}
	record, err := instances.Get("world-1")
	if err != nil {
		t.Fatal(err)
	}
	if record.Observed != instance.StateCrashed {
		t.Fatalf("expected failed configuration state crashed, got %s", record.Observed)
	}
}

func TestManagerStopWithoutLocalProcessDoesNotSignalRecoveredPID(t *testing.T) {
	manager, instances, _, _ := setupRuntime(t)
	if _, err := instances.SetObserved("world-1", instance.StateStarting, ""); err != nil {
		t.Fatal(err)
	}
	if _, err := instances.SetObserved("world-1", instance.StateUnhealthy, "probe failed"); err != nil {
		t.Fatal(err)
	}
	if _, err := instances.MarkForRecovery(); err != nil {
		t.Fatal(err)
	}
	if err := manager.Stop("world-1"); err != nil {
		t.Fatal(err)
	}
	record, err := instances.Get("world-1")
	if err != nil {
		t.Fatal(err)
	}
	if record.Observed != instance.StateRecoveryRequired || record.Desired != instance.DesiredStopped {
		t.Fatalf("unexpected recovery record after safe stop: %#v", record)
	}
}

func TestManagerCloseStopsOwnedProcessesAndRejectsNewStarts(t *testing.T) {
	manager, instances, _, _ := setupRuntime(t)
	fake := &fakeProcess{}
	manager.newProcess = func(supervisor.Config) (process, error) { return fake, nil }
	if err := manager.Start("world-1"); err != nil {
		t.Fatalf("start instance: %v", err)
	}
	if err := manager.Close(); err != nil {
		t.Fatalf("close manager: %v", err)
	}
	if fake.Snapshot().Running {
		t.Fatal("instance process remains running after manager Close")
	}
	record, err := instances.Get("world-1")
	if err != nil {
		t.Fatal(err)
	}
	if record.Desired != instance.DesiredStopped || record.Observed != instance.StateStopped {
		t.Fatalf("instance was not recorded as stopped: %#v", record)
	}
	if err := manager.Start("world-1"); !errors.Is(err, ErrManagerClosed) {
		t.Fatalf("Start after Close error=%v; want ErrManagerClosed", err)
	}
}

func TestStopCancelsStartupReadinessWithoutWaitingForTimeout(t *testing.T) {
	readiness := engineprofile.Readiness{
		Kind: "http", Address: "127.0.0.1:1", Path: "/ready", TimeoutSeconds: 30,
	}
	manager, _, _, _ := setupRuntime(t, readiness)
	fake := &fakeProcess{}
	var factoryCalls atomic.Int32
	manager.newProcess = func(supervisor.Config) (process, error) {
		factoryCalls.Add(1)
		return fake, nil
	}

	startResult := make(chan error, 1)
	go func() { startResult <- manager.Start("world-1") }()
	deadline := time.Now().Add(2 * time.Second)
	for !fake.Snapshot().Running && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !fake.Snapshot().Running {
		t.Fatal("instance process did not start")
	}
	// A second caller must not launch another process while the first caller
	// is still waiting for readiness.
	if err := manager.Start("world-1"); !errors.Is(err, ErrAlreadyManaged) {
		t.Fatalf("concurrent Start error=%v; want ErrAlreadyManaged", err)
	}
	if got := factoryCalls.Load(); got != 1 {
		t.Fatalf("process factory called %d times; want exactly once", got)
	}
	stopStarted := time.Now()
	if err := manager.Stop("world-1"); err != nil {
		t.Fatalf("stop while readiness is pending: %v", err)
	}
	if elapsed := time.Since(stopStarted); elapsed > time.Second {
		t.Fatalf("Stop took %s while startup readiness was pending", elapsed)
	}
	select {
	case err := <-startResult:
		if !errors.Is(err, ErrStartCanceled) {
			t.Fatalf("Start error=%v; want ErrStartCanceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Start did not return after Stop canceled readiness")
	}
}

func TestManagerCloseCancelsStartupReadinessAndStopsProcess(t *testing.T) {
	readiness := engineprofile.Readiness{
		Kind: "http", Address: "127.0.0.1:1", Path: "/ready", TimeoutSeconds: 30,
	}
	manager, instances, _, _ := setupRuntime(t, readiness)
	fake := &fakeProcess{}
	manager.newProcess = func(supervisor.Config) (process, error) { return fake, nil }

	startResult := make(chan error, 1)
	go func() { startResult <- manager.Start("world-1") }()
	deadline := time.Now().Add(2 * time.Second)
	for !fake.Snapshot().Running && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !fake.Snapshot().Running {
		t.Fatal("instance process did not start")
	}

	if err := manager.Close(); err != nil {
		t.Fatalf("close manager during startup: %v", err)
	}
	if fake.Snapshot().Running {
		t.Fatal("instance process remains running after Close")
	}
	select {
	case err := <-startResult:
		if !errors.Is(err, ErrStartCanceled) {
			t.Fatalf("Start error=%v; want ErrStartCanceled", err)
		}
	case <-time.After(time.Second):
		t.Fatal("Start did not return after Close canceled readiness")
	}
	record, err := instances.Get("world-1")
	if err != nil {
		t.Fatal(err)
	}
	if record.Desired != instance.DesiredStopped || record.Observed != instance.StateStopped {
		t.Fatalf("instance was not safely recorded as stopped: %#v", record)
	}
}

func TestManagerStopsProcessWhenDesiredStateChangesDuringStartup(t *testing.T) {
	readiness := engineprofile.Readiness{
		Kind: "http", Address: "127.0.0.1:1", Path: "/ready", TimeoutSeconds: 30,
	}
	manager, instances, _, _ := setupRuntime(t, readiness)
	fake := &fakeProcess{}
	manager.newProcess = func(supervisor.Config) (process, error) { return fake, nil }

	startResult := make(chan error, 1)
	go func() { startResult <- manager.Start("world-1") }()
	deadline := time.Now().Add(2 * time.Second)
	for !fake.Snapshot().Running && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if !fake.Snapshot().Running {
		t.Fatal("instance process did not start")
	}

	if _, err := instances.SetDesired("world-1", instance.DesiredStopped); err != nil {
		t.Fatalf("set desired stopped during startup: %v", err)
	}
	select {
	case err := <-startResult:
		if !errors.Is(err, ErrStartCanceled) {
			t.Fatalf("Start error=%v; want ErrStartCanceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Start did not finish after desired state changed")
	}
	if fake.Snapshot().Running {
		t.Fatal("process remained running after desired state changed during startup")
	}
	record, err := instances.Get("world-1")
	if err != nil {
		t.Fatal(err)
	}
	if record.Desired != instance.DesiredStopped || record.Observed != instance.StateStopped {
		t.Fatalf("instance state after startup cancellation: %#v", record)
	}
	if _, err := manager.Snapshot("world-1"); !errors.Is(err, ErrNotManaged) {
		t.Fatalf("Snapshot error=%v; want ErrNotManaged after process cleanup", err)
	}
}

func TestStartReportsMissingEngineExecutePermission(t *testing.T) {
	manager, _, _, root := setupRuntime(t)
	executable := filepath.Join(root, "demo-engine", "engine")
	if err := os.Chmod(executable, 0o600); err != nil {
		t.Fatal(err)
	}
	fake := &fakeProcess{}
	manager.newProcess = func(supervisor.Config) (process, error) { return fake, nil }
	err := manager.Start("world-1")
	if err == nil || !strings.Contains(err.Error(), "lacks execute permission") {
		t.Fatalf("Start error=%v; want actionable execute-permission diagnostic", err)
	}
	if fake.Snapshot().Running {
		t.Fatal("process factory should not run when executable permissions are invalid")
	}
}

type failOnceProfiles struct {
	store.Profiles
	fail    atomic.Bool
	failGet atomic.Bool
}

func (s *failOnceProfiles) Get(id string) (json.RawMessage, bool, error) {
	if s.failGet.CompareAndSwap(true, false) {
		return nil, false, errors.New("injected read failure")
	}
	return s.Profiles.Get(id)
}

func (s *failOnceProfiles) Put(id string, value json.RawMessage) error {
	if s.fail.CompareAndSwap(true, false) {
		return errors.New("injected persistence failure")
	}
	return s.Profiles.Put(id, value)
}

type failRunningObservedStore struct {
	store.Profiles
	fail atomic.Bool
}

func (s *failRunningObservedStore) Put(id string, value json.RawMessage) error {
	var record struct {
		Observed instance.ObservedState `json:"observed_state"`
	}
	if strings.HasPrefix(id, "instance:") && json.Unmarshal(value, &record) == nil &&
		record.Observed == instance.StateRunning && s.fail.CompareAndSwap(true, false) {
		return errors.New("injected running-state persistence failure")
	}
	return s.Profiles.Put(id, value)
}

func TestStopStopsOwnedProcessWhenDesiredStatePersistenceFails(t *testing.T) {
	data, err := store.NewJSON(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	failingStore := &failOnceProfiles{Profiles: data}
	instances, err := instance.NewRepository(failingStore)
	if err != nil {
		t.Fatal(err)
	}
	profiles, err := engineprofile.NewRepository(data)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	profileRoot := filepath.Join(root, "demo-engine")
	if err := os.MkdirAll(profileRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profileRoot, "engine"), []byte("placeholder"), 0o700); err != nil {
		t.Fatal(err)
	}
	profile := engineprofile.Profile{
		SchemaVersion: 1,
		ID:            "demo-engine",
		Version:       "1.0.0",
		License:       "MIT",
		Runtime:       engineprofile.Runtime{GOOS: []string{runtime.GOOS}, GOARCH: []string{runtime.GOARCH}},
		Artifact:      engineprofile.Artifact{URL: "https://example.org/engine.tar.gz", Revision: "v1.0.0", SHA256: strings.Repeat("a", 64)},
		Launch:        engineprofile.Launch{Executable: "engine"},
		Readiness:     engineprofile.Readiness{Kind: "process", TimeoutSeconds: 10},
		Stop:          engineprofile.StopPolicy{TimeoutSeconds: 10},
	}
	if _, err := profiles.Create(profile); err != nil {
		t.Fatal(err)
	}
	if _, err := instances.Create("world-1", "World One", profile.ID); err != nil {
		t.Fatal(err)
	}
	manager, err := New(instances, profiles, root)
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeProcess{}
	manager.newProcess = func(supervisor.Config) (process, error) { return fake, nil }
	if err := manager.Start("world-1"); err != nil {
		t.Fatalf("start instance: %v", err)
	}

	failingStore.fail.Store(true)
	if err := manager.Stop("world-1"); err == nil || !strings.Contains(err.Error(), "injected persistence failure") {
		t.Fatalf("Stop error=%v; want the injected persistence failure to be reported", err)
	}
	if fake.Snapshot().Running {
		t.Fatal("owned process remained running after desired-state persistence failed")
	}
	record, err := instances.Get("world-1")
	if err != nil {
		t.Fatal(err)
	}
	if record.Desired != instance.DesiredStopped || record.Observed != instance.StateStopped {
		t.Fatalf("stop did not reconcile persisted state after retry: %#v", record)
	}
}

type failReadOnStartProcess struct {
	*fakeProcess
	onStart func()
}

func (p *failReadOnStartProcess) Start() error {
	if err := p.fakeProcess.Start(); err != nil {
		return err
	}
	p.onStart()
	return nil
}

type stubbornProcess struct {
	*fakeProcess
}

func (p *stubbornProcess) Stop(time.Duration) error {
	return errors.New("injected stop failure; process remains alive")
}

type noOpStopProcess struct {
	*fakeProcess
}

func (p *noOpStopProcess) Stop(time.Duration) error {
	return nil
}

func TestStopAttemptsOwnedProcessWhenInstanceReadFails(t *testing.T) {
	data, err := store.NewJSON(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	failingStore := &failOnceProfiles{Profiles: data}
	instances, err := instance.NewRepository(failingStore)
	if err != nil {
		t.Fatal(err)
	}
	profiles, err := engineprofile.NewRepository(data)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	profileRoot := filepath.Join(root, "demo-engine")
	if err := os.MkdirAll(profileRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profileRoot, "engine"), []byte("placeholder"), 0o700); err != nil {
		t.Fatal(err)
	}
	profile := engineprofile.Profile{
		SchemaVersion: 1, ID: "demo-engine", Version: "1.0.0", License: "MIT",
		Runtime:   engineprofile.Runtime{GOOS: []string{runtime.GOOS}, GOARCH: []string{runtime.GOARCH}},
		Artifact:  engineprofile.Artifact{URL: "https://example.org/engine.tar.gz", Revision: "v1.0.0", SHA256: strings.Repeat("a", 64)},
		Launch:    engineprofile.Launch{Executable: "engine"},
		Readiness: engineprofile.Readiness{Kind: "process", TimeoutSeconds: 10},
		Stop:      engineprofile.StopPolicy{TimeoutSeconds: 10},
	}
	if _, err := profiles.Create(profile); err != nil {
		t.Fatal(err)
	}
	if _, err := instances.Create("world-1", "World One", profile.ID); err != nil {
		t.Fatal(err)
	}
	manager, err := New(instances, profiles, root)
	if err != nil {
		t.Fatal(err)
	}
	fake := &fakeProcess{}
	manager.newProcess = func(supervisor.Config) (process, error) { return fake, nil }
	if err := manager.Start("world-1"); err != nil {
		t.Fatalf("start: %v", err)
	}

	failingStore.failGet.Store(true)
	err = manager.Stop("world-1")
	if err == nil || !strings.Contains(err.Error(), "injected read failure") {
		t.Fatalf("Stop error=%v; want read failure reported", err)
	}
	if fake.Snapshot().Running {
		t.Fatal("owned process remained running after initial instance read failed")
	}
	record, err := instances.Get("world-1")
	if err != nil {
		t.Fatal(err)
	}
	if record.Desired != instance.DesiredStopped || record.Observed != instance.StateStopped {
		t.Fatalf("instance state after stop despite read failure: %#v", record)
	}
}

func TestStopRetainsOwnershipWhenProcessRemainsRunning(t *testing.T) {
	manager, instances, _, _ := setupRuntime(t)
	fake := &stubbornProcess{fakeProcess: &fakeProcess{}}
	manager.newProcess = func(supervisor.Config) (process, error) { return fake, nil }
	if err := manager.Start("world-1"); err != nil {
		t.Fatalf("start: %v", err)
	}

	err := manager.Stop("world-1")
	if err == nil || !strings.Contains(err.Error(), "process remains") && !strings.Contains(err.Error(), "injected stop failure") {
		t.Fatalf("Stop error=%v; want process stop failure", err)
	}
	if !fake.Snapshot().Running {
		t.Fatal("test process unexpectedly stopped")
	}
	manager.mu.Lock()
	owned := manager.processes["world-1"] == fake
	manager.mu.Unlock()
	if !owned {
		t.Fatal("manager forgot ownership of a process that is still running")
	}
	record, err := instances.Get("world-1")
	if err != nil {
		t.Fatal(err)
	}
	if record.Observed != instance.StateStopping {
		t.Fatalf("live process must remain stopping, got %s", record.Observed)
	}

	fake.exit()
	if err := manager.Stop("world-1"); err != nil {
		t.Fatalf("retry Stop after process exit: %v", err)
	}
	manager.mu.Lock()
	_, owned = manager.processes["world-1"]
	manager.mu.Unlock()
	if owned {
		t.Fatal("manager retained ownership after process exit was confirmed")
	}
	record, err = instances.Get("world-1")
	if err != nil {
		t.Fatal(err)
	}
	if record.Observed != instance.StateStopped {
		t.Fatalf("final state=%s, want stopped", record.Observed)
	}
}

func TestStartStopsProcessWhenInstanceReloadAfterReadinessFails(t *testing.T) {
	data, err := store.NewJSON(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	failingStore := &failOnceProfiles{Profiles: data}
	instances, err := instance.NewRepository(failingStore)
	if err != nil {
		t.Fatal(err)
	}
	profiles, err := engineprofile.NewRepository(data)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	profileRoot := filepath.Join(root, "demo-engine")
	if err := os.MkdirAll(profileRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profileRoot, "engine"), []byte("placeholder"), 0o700); err != nil {
		t.Fatal(err)
	}
	profile := engineprofile.Profile{
		SchemaVersion: 1, ID: "demo-engine", Version: "1.0.0", License: "MIT",
		Runtime:   engineprofile.Runtime{GOOS: []string{runtime.GOOS}, GOARCH: []string{runtime.GOARCH}},
		Artifact:  engineprofile.Artifact{URL: "https://example.org/engine.tar.gz", Revision: "v1.0.0", SHA256: strings.Repeat("a", 64)},
		Launch:    engineprofile.Launch{Executable: "engine"},
		Readiness: engineprofile.Readiness{Kind: "process", TimeoutSeconds: 10},
		Stop:      engineprofile.StopPolicy{TimeoutSeconds: 10},
	}
	if _, err := profiles.Create(profile); err != nil {
		t.Fatal(err)
	}
	if _, err := instances.Create("world-1", "World One", profile.ID); err != nil {
		t.Fatal(err)
	}
	manager, err := New(instances, profiles, root)
	if err != nil {
		t.Fatal(err)
	}
	fake := &failReadOnStartProcess{fakeProcess: &fakeProcess{}, onStart: func() { failingStore.failGet.Store(true) }}
	manager.newProcess = func(supervisor.Config) (process, error) { return fake, nil }

	err = manager.Start("world-1")
	if err == nil || !strings.Contains(err.Error(), "injected read failure") {
		t.Fatalf("Start error=%v; want instance reload read failure", err)
	}
	if fake.Snapshot().Running {
		t.Fatal("process remained running after startup could not reload its instance record")
	}
	manager.mu.Lock()
	_, owned := manager.processes["world-1"]
	manager.mu.Unlock()
	if owned {
		t.Fatal("manager retained process ownership after cleanup confirmed it stopped")
	}
	record, err := instances.Get("world-1")
	if err != nil {
		t.Fatal(err)
	}
	if record.Observed != instance.StateCrashed {
		t.Fatalf("observed state=%s, want crashed", record.Observed)
	}
}

func TestStopRetainsOwnershipWhenStopReturnsNilButProcessIsRunning(t *testing.T) {
	manager, instances, _, _ := setupRuntime(t)
	fake := &noOpStopProcess{fakeProcess: &fakeProcess{}}
	manager.newProcess = func(supervisor.Config) (process, error) { return fake, nil }
	if err := manager.Start("world-1"); err != nil {
		t.Fatalf("start: %v", err)
	}

	err := manager.Stop("world-1")
	if err == nil || !strings.Contains(err.Error(), "process remains running") {
		t.Fatalf("Stop error=%v; want live-process diagnostic", err)
	}
	if !fake.Snapshot().Running {
		t.Fatal("test process unexpectedly stopped")
	}
	manager.mu.Lock()
	_, owned := manager.processes["world-1"]
	manager.mu.Unlock()
	if !owned {
		t.Fatal("manager forgot ownership after Stop returned nil while process remained alive")
	}
	record, err := instances.Get("world-1")
	if err != nil {
		t.Fatal(err)
	}
	if record.Observed != instance.StateStopping {
		t.Fatalf("live process must remain stopping, got %s", record.Observed)
	}

	fake.exit()
	if err := manager.Stop("world-1"); err != nil {
		t.Fatalf("retry Stop after process exit: %v", err)
	}
	manager.mu.Lock()
	_, owned = manager.processes["world-1"]
	manager.mu.Unlock()
	if owned {
		t.Fatal("manager retained ownership after process exit was confirmed")
	}
	record, err = instances.Get("world-1")
	if err != nil {
		t.Fatal(err)
	}
	if record.Observed != instance.StateStopped {
		t.Fatalf("final state=%s, want stopped", record.Observed)
	}
}

func TestStartRetainsProcessWhenRunningStatePersistenceFailsAndStopDoesNotStop(t *testing.T) {
	data, err := store.NewJSON(filepath.Join(t.TempDir(), "store.json"))
	if err != nil {
		t.Fatal(err)
	}
	failingStore := &failRunningObservedStore{Profiles: data}
	instances, err := instance.NewRepository(failingStore)
	if err != nil {
		t.Fatal(err)
	}
	profiles, err := engineprofile.NewRepository(data)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	profileRoot := filepath.Join(root, "demo-engine")
	if err := os.MkdirAll(profileRoot, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(profileRoot, "engine"), []byte("placeholder"), 0o700); err != nil {
		t.Fatal(err)
	}
	profile := engineprofile.Profile{
		SchemaVersion: 1, ID: "demo-engine", Version: "1.0.0", License: "MIT",
		Runtime:   engineprofile.Runtime{GOOS: []string{runtime.GOOS}, GOARCH: []string{runtime.GOARCH}},
		Artifact:  engineprofile.Artifact{URL: "https://example.org/engine.tar.gz", Revision: "v1.0.0", SHA256: strings.Repeat("a", 64)},
		Launch:    engineprofile.Launch{Executable: "engine"},
		Readiness: engineprofile.Readiness{Kind: "process", TimeoutSeconds: 10},
		Stop:      engineprofile.StopPolicy{TimeoutSeconds: 10},
	}
	if _, err := profiles.Create(profile); err != nil {
		t.Fatal(err)
	}
	if _, err := instances.Create("world-1", "World One", profile.ID); err != nil {
		t.Fatal(err)
	}
	manager, err := New(instances, profiles, root)
	if err != nil {
		t.Fatal(err)
	}
	fake := &noOpStopProcess{fakeProcess: &fakeProcess{}}
	manager.newProcess = func(supervisor.Config) (process, error) { return fake, nil }
	failingStore.fail.Store(true)

	err = manager.Start("world-1")
	if err == nil || !strings.Contains(err.Error(), "injected running-state persistence failure") {
		t.Fatalf("Start error=%v; want running-state persistence failure", err)
	}
	if !fake.Snapshot().Running {
		t.Fatal("test process unexpectedly stopped")
	}
	manager.mu.Lock()
	owned := manager.processes["world-1"] == fake
	manager.mu.Unlock()
	if !owned {
		t.Fatal("manager forgot a process that remained alive after cleanup attempt")
	}
	record, err := instances.Get("world-1")
	if err != nil {
		t.Fatal(err)
	}
	if record.Observed != instance.StateUnhealthy {
		t.Fatalf("live process state=%s, want unhealthy", record.Observed)
	}

	fake.exit()
	if err := manager.Stop("world-1"); err != nil {
		t.Fatalf("stop after process exit: %v", err)
	}
	manager.mu.Lock()
	_, owned = manager.processes["world-1"]
	manager.mu.Unlock()
	if owned {
		t.Fatal("manager retained ownership after process exit")
	}
}

func TestManagerCloseIsIdempotentAndRejectsNewStarts(t *testing.T) {
	manager, _, _, _ := setupRuntime(t)

	if err := manager.Close(); err != nil {
		t.Fatalf("first Close: %v", err)
	}
	if err := manager.Close(); err != nil {
		t.Fatalf("second Close should be idempotent: %v", err)
	}
	if err := manager.Start("world-1"); !errors.Is(err, ErrManagerClosed) {
		t.Fatalf("Start after Close error=%v, want ErrManagerClosed", err)
	}
}
