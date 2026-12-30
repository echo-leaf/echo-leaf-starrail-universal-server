package adapter

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
)

type lifecycleTestAdapter struct {
	testAdapter
	mu                sync.Mutex
	calls             []string
	fail              string
	cancelOnStart     context.CancelFunc
	shutdownContextErr error
}

func (a *lifecycleTestAdapter) record(call string) {
	a.mu.Lock()
	a.calls = append(a.calls, call)
	a.mu.Unlock()
}

func (a *lifecycleTestAdapter) shouldFail(stage string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.fail == stage || (a.fail == "start+shutdown" && (stage == "start" || stage == "shutdown"))
}

func (a *lifecycleTestAdapter) setFail(stage string) {
	a.mu.Lock()
	a.fail = stage
	a.mu.Unlock()
}

func (a *lifecycleTestAdapter) callsSnapshot() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]string(nil), a.calls...)
}

func (a *lifecycleTestAdapter) shutdownErrContext() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.shutdownContextErr
}

func (a *lifecycleTestAdapter) Validate(context.Context) error {
	a.record("validate")
	if a.shouldFail("validate") {
		return errors.New("validation failed")
	}
	return nil
}

func (a *lifecycleTestAdapter) Initialize(context.Context) error {
	a.record("initialize")
	if a.shouldFail("initialize") {
		return errors.New("initialization failed")
	}
	return nil
}

func (a *lifecycleTestAdapter) Start(context.Context) error {
	a.record("start")
	a.mu.Lock()
	cancel := a.cancelOnStart
	a.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if a.shouldFail("start") {
		return errors.New("start failed")
	}
	return nil
}

func (a *lifecycleTestAdapter) Health(context.Context) error {
	a.record("health")
	if a.shouldFail("health") {
		return errors.New("health failed")
	}
	return nil
}

func (a *lifecycleTestAdapter) Shutdown(ctx context.Context) error {
	a.record("shutdown")
	a.mu.Lock()
	a.shutdownContextErr = ctx.Err()
	fail := a.fail == "shutdown" || a.fail == "start+shutdown"
	a.mu.Unlock()
	if fail {
		return errors.New("shutdown failed")
	}
	return nil
}

func newLifecycleFixture(fail string) *lifecycleTestAdapter {
	return &lifecycleTestAdapter{
		testAdapter: testAdapter{version: "fixture-1", name: "fixture"},
		fail:        fail,
	}
}

func registerLifecycleFixture(t *testing.T, m *LifecycleManager, a *lifecycleTestAdapter) {
	t.Helper()
	if err := m.Register(a); err != nil {
		t.Fatal(err)
	}
}

func TestLifecycleManagerStartHealthStop(t *testing.T) {
	a := newLifecycleFixture("")
	m := NewLifecycleManager()
	registerLifecycleFixture(t, m, a)

	if err := m.Start(context.Background(), a.version); err != nil {
		t.Fatal(err)
	}
	if got, ok := m.Snapshot(a.version); !ok || got.State != StateRunning {
		t.Fatalf("snapshot=%+v ok=%v", got, ok)
	}
	if err := m.CheckHealth(context.Background(), a.version); err != nil {
		t.Fatal(err)
	}
	if err := m.Stop(context.Background(), a.version); err != nil {
		t.Fatal(err)
	}
	if got, _ := m.Snapshot(a.version); got.State != StateStopped {
		t.Fatalf("state=%s", got.State)
	}
	want := []string{"validate", "initialize", "start", "health", "health", "shutdown"}
	if got := a.callsSnapshot(); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls=%v want=%v", got, want)
	}
}

func TestLifecycleManagerRejectsDuplicateAndUnknown(t *testing.T) {
	m := NewLifecycleManager()
	a := newLifecycleFixture("")
	registerLifecycleFixture(t, m, a)

	if err := m.Register(a); err == nil {
		t.Fatal("expected duplicate error")
	}
	if err := m.Start(context.Background(), "missing"); err == nil {
		t.Fatal("expected unknown adapter error")
	}
}

func TestLifecycleManagerValidationFailureDoesNotInitialize(t *testing.T) {
	a := newLifecycleFixture("validate")
	m := NewLifecycleManager()
	registerLifecycleFixture(t, m, a)

	if err := m.Start(context.Background(), a.version); err == nil {
		t.Fatal("expected validation error")
	}
	if got, _ := m.Snapshot(a.version); got.State != StateFailed {
		t.Fatalf("state=%s", got.State)
	}
	want := []string{"validate"}
	if got := a.callsSnapshot(); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls=%v want=%v", got, want)
	}
}

func TestLifecycleManagerCleansUpAfterInitializeFailure(t *testing.T) {
	a := newLifecycleFixture("initialize")
	m := NewLifecycleManager()
	registerLifecycleFixture(t, m, a)

	if err := m.Start(context.Background(), a.version); err == nil {
		t.Fatal("expected initialization error")
	}
	if got, _ := m.Snapshot(a.version); got.State != StateFailed {
		t.Fatalf("state=%s", got.State)
	}
	want := []string{"validate", "initialize", "shutdown"}
	if got := a.callsSnapshot(); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls=%v want=%v", got, want)
	}
}

func TestLifecycleManagerCleansUpAfterStartFailure(t *testing.T) {
	a := newLifecycleFixture("start")
	m := NewLifecycleManager()
	registerLifecycleFixture(t, m, a)

	if err := m.Start(context.Background(), a.version); err == nil {
		t.Fatal("expected start error")
	}
	if got, _ := m.Snapshot(a.version); got.State != StateFailed {
		t.Fatalf("state=%s", got.State)
	}
	want := []string{"validate", "initialize", "start", "shutdown"}
	if got := a.callsSnapshot(); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls=%v want=%v", got, want)
	}
}

func TestLifecycleManagerCleanupIgnoresCanceledStartupContext(t *testing.T) {
	a := newLifecycleFixture("start")
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelOnStart = cancel
	m := NewLifecycleManager()
	registerLifecycleFixture(t, m, a)

	if err := m.Start(ctx, a.version); err == nil {
		t.Fatal("expected start error")
	}
	if got := a.shutdownErrContext(); got != nil {
		t.Fatalf("cleanup context was canceled: %v", got)
	}
	if got, _ := m.Snapshot(a.version); got.State != StateFailed {
		t.Fatalf("state=%s", got.State)
	}
}

func TestLifecycleManagerRetriesCleanupAfterShutdownFailure(t *testing.T) {
	a := newLifecycleFixture("start+shutdown")
	m := NewLifecycleManager()
	registerLifecycleFixture(t, m, a)

	// Make both startup and its cleanup fail, leaving resources requiring Stop.
	if err := m.Start(context.Background(), a.version); err == nil {
		t.Fatal("expected startup and cleanup error")
	}
	if got, _ := m.Snapshot(a.version); got.State != StateFailed {
		t.Fatalf("state=%s", got.State)
	}

	a.setFail("")
	if err := m.Stop(context.Background(), a.version); err != nil {
		t.Fatalf("retry shutdown: %v", err)
	}
	if got, _ := m.Snapshot(a.version); got.State != StateStopped {
		t.Fatalf("state=%s", got.State)
	}
	want := []string{"validate", "initialize", "start", "shutdown", "shutdown"}
	if got := a.callsSnapshot(); !reflect.DeepEqual(got, want) {
		t.Fatalf("calls=%v want=%v", got, want)
	}
}

func TestLifecycleManagerHealthFailureMarksUnhealthyAndCanStop(t *testing.T) {
	a := newLifecycleFixture("")
	m := NewLifecycleManager()
	registerLifecycleFixture(t, m, a)

	if err := m.Start(context.Background(), a.version); err != nil {
		t.Fatal(err)
	}
	a.setFail("health")
	if err := m.CheckHealth(context.Background(), a.version); err == nil {
		t.Fatal("expected health error")
	}
	if got, _ := m.Snapshot(a.version); got.State != StateUnhealthy {
		t.Fatalf("state=%s", got.State)
	}
	a.setFail("")
	if err := m.Stop(context.Background(), a.version); err != nil {
		t.Fatal(err)
	}
	if got, _ := m.Snapshot(a.version); got.State != StateStopped {
		t.Fatalf("state=%s", got.State)
	}
}

func TestLifecycleManagerSerializesConcurrentStarts(t *testing.T) {
	const workers = 12
	a := newLifecycleFixture("")
	m := NewLifecycleManager()
	registerLifecycleFixture(t, m, a)

	var wg sync.WaitGroup
	results := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- m.Start(context.Background(), a.version)
		}()
	}
	wg.Wait()
	close(results)

	successes := 0
	alreadyRunning := 0
	for err := range results {
		switch {
		case err == nil:
			successes++
		case errors.Is(err, ErrAdapterRunning):
			alreadyRunning++
		default:
			t.Fatalf("unexpected concurrent start error: %v", err)
		}
	}
	if successes != 1 || alreadyRunning != workers-1 {
		t.Fatalf("successes=%d alreadyRunning=%d", successes, alreadyRunning)
	}
	if err := m.Stop(context.Background(), a.version); err != nil {
		t.Fatal(err)
	}
}

func TestLifecycleManagerRejectsNilContexts(t *testing.T) {
	a := newLifecycleFixture("")
	m := NewLifecycleManager()
	registerLifecycleFixture(t, m, a)

	if err := m.Start(nil, a.version); !errors.Is(err, ErrLifecycleContextRequired) {
		t.Fatalf("Start(nil) error=%v", err)
	}
	if err := m.CheckHealth(nil, a.version); !errors.Is(err, ErrLifecycleContextRequired) {
		t.Fatalf("CheckHealth(nil) error=%v", err)
	}
	if err := m.Stop(nil, a.version); !errors.Is(err, ErrLifecycleContextRequired) {
		t.Fatalf("Stop(nil) error=%v", err)
	}
}
