package adapter

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

type lifecycleTestAdapter struct {
	testAdapter
	calls []string
	fail string
}

func (a *lifecycleTestAdapter) Validate(context.Context) error {
	a.calls = append(a.calls, "validate")
	if a.fail == "validate" { return errors.New("validation failed") }
	return nil
}
func (a *lifecycleTestAdapter) Initialize(context.Context) error {
	a.calls = append(a.calls, "initialize")
	if a.fail == "initialize" { return errors.New("initialization failed") }
	return nil
}
func (a *lifecycleTestAdapter) Start(context.Context) error {
	a.calls = append(a.calls, "start")
	if a.fail == "start" { return errors.New("start failed") }
	return nil
}
func (a *lifecycleTestAdapter) Health(context.Context) error {
	a.calls = append(a.calls, "health")
	if a.fail == "health" { return errors.New("health failed") }
	return nil
}
func (a *lifecycleTestAdapter) Shutdown(context.Context) error {
	a.calls = append(a.calls, "shutdown")
	if a.fail == "shutdown" { return errors.New("shutdown failed") }
	return nil
}

func newLifecycleFixture(fail string) *lifecycleTestAdapter {
	return &lifecycleTestAdapter{testAdapter: testAdapter{version:"fixture-1",name:"fixture"}, fail:fail}
}

func TestLifecycleManagerStartHealthStop(t *testing.T) {
	a := newLifecycleFixture("")
	m := NewLifecycleManager()
	if err := m.Register(a); err != nil { t.Fatal(err) }
	if err := m.Start(context.Background(), a.version); err != nil { t.Fatal(err) }
	if got, ok := m.Snapshot(a.version); !ok || got.State != StateRunning { t.Fatalf("snapshot=%+v ok=%v", got, ok) }
	if err := m.CheckHealth(context.Background(), a.version); err != nil { t.Fatal(err) }
	if err := m.Stop(context.Background(), a.version); err != nil { t.Fatal(err) }
	if got, _ := m.Snapshot(a.version); got.State != StateStopped { t.Fatalf("state=%s", got.State) }
	want := []string{"validate","initialize","start","health","health","shutdown"}
	if !reflect.DeepEqual(a.calls,want) { t.Fatalf("calls=%v want=%v",a.calls,want) }
}

func TestLifecycleManagerRejectsDuplicateAndUnknown(t *testing.T) {
	m := NewLifecycleManager()
	a := newLifecycleFixture("")
	if err := m.Register(a); err != nil { t.Fatal(err) }
	if err := m.Register(a); err == nil { t.Fatal("expected duplicate error") }
	if err := m.Start(context.Background(),"missing"); err == nil { t.Fatal("expected unknown adapter error") }
}

func TestLifecycleManagerCleansUpAfterStartFailure(t *testing.T) {
	a := newLifecycleFixture("start")
	m := NewLifecycleManager()
	if err := m.Register(a); err != nil { t.Fatal(err) }
	if err := m.Start(context.Background(),a.version); err == nil { t.Fatal("expected start error") }
	if got, _ := m.Snapshot(a.version); got.State != StateFailed { t.Fatalf("state=%s",got.State) }
	want := []string{"validate","initialize","start","shutdown"}
	if !reflect.DeepEqual(a.calls,want) { t.Fatalf("calls=%v want=%v",a.calls,want) }
}

func TestLifecycleManagerHealthFailureMarksUnhealthy(t *testing.T) {
	a := newLifecycleFixture("")
	m := NewLifecycleManager()
	if err := m.Register(a); err != nil { t.Fatal(err) }
	if err := m.Start(context.Background(),a.version); err != nil { t.Fatal(err) }
	a.fail = "health"
	if err := m.CheckHealth(context.Background(),a.version); err == nil { t.Fatal("expected health error") }
	if got, _ := m.Snapshot(a.version); got.State != StateUnhealthy { t.Fatalf("state=%s",got.State) }
}
