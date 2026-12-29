package adapter

import "testing"

type testAdapter struct {
	version string
	name    string
}

func (a testAdapter) Version() string         { return a.version }
func (a testAdapter) Name() string            { return a.name }
func (a testAdapter) Capabilities() []string  { return []string{"profile-read"} }

func TestRegistryRegisterAndLookup(t *testing.T) {
	r := NewRegistry()
	a := testAdapter{version: "test-1", name: "fixture"}
	if err := r.Register(a); err != nil {
		t.Fatal(err)
	}
	got, ok := r.Get("test-1")
	if !ok || got.Name() != "fixture" {
		t.Fatalf("unexpected lookup: %#v, %v", got, ok)
	}
}

func TestRegistryRejectsDuplicateVersion(t *testing.T) {
	r := NewRegistry()
	if err := r.Register(testAdapter{version: "v1", name: "one"}); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(testAdapter{version: "v1", name: "two"}); err == nil {
		t.Fatal("expected duplicate registration error")
	}
}

func TestRegistryVersionsSorted(t *testing.T) {
	r := NewRegistry()
	_ = r.Register(testAdapter{version: "z", name: "z"})
	_ = r.Register(testAdapter{version: "a", name: "a"})
	got := r.Versions()
	if len(got) != 2 || got[0] != "a" || got[1] != "z" {
		t.Fatalf("unexpected order: %#v", got)
	}
}
