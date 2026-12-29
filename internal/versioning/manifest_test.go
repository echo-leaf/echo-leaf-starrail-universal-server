package versioning

import "testing"

func TestValidateRejectsTestedWithoutEvidence(t *testing.T) {
	m := Manifest{SchemaVersion: 1, Versions: []Entry{{ID: "5.0", Status: "tested"}}}
	if err := m.Validate(); err == nil {
		t.Fatal("expected tested version without evidence to fail")
	}
}

func TestValidateAcceptsUnsupportedPlaceholder(t *testing.T) {
	m := Manifest{SchemaVersion: 1, Versions: []Entry{{ID: "5.0", Status: "unsupported"}}}
	if err := m.Validate(); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestFind(t *testing.T) {
	m := Manifest{SchemaVersion: 1, Versions: []Entry{{ID: "5.0", Status: "unsupported"}}}
	if _, ok := m.Find("5.0"); !ok {
		t.Fatal("expected version to be found")
	}
	if _, ok := m.Find("missing"); ok {
		t.Fatal("unexpected version match")
	}
}
