package player

import (
	"strings"
	"testing"
)

func TestMigrateV1ToCurrent(t *testing.T) {
	raw := []byte(`{"schema_version":1,"id":"demo","display_name":"Demo","level":12,"characters":[{"id":"unit-a","level":20}]}`)
	got, err := Migrate(raw)
	if err != nil {
		t.Fatal(err)
	}
	if got.SchemaVersion != CurrentSchemaVersion {
		t.Fatalf("schema=%d", got.SchemaVersion)
	}
	if got.ID != "demo" || len(got.Characters) != 1 {
		t.Fatalf("unexpected migration result: %#v", got)
	}
	if got.Equipment == nil || got.Inventory == nil {
		t.Fatal("new collections should be initialized")
	}
}

func TestMigrateRejectsUnknownVersion(t *testing.T) {
	_, err := Migrate([]byte(`{"schema_version":99,"id":"x"}`))
	if err == nil || !strings.Contains(err.Error(), "no migration path") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestProfileValidationRejectsDuplicateCharacter(t *testing.T) {
	p := Profile{SchemaVersion: CurrentSchemaVersion, ID: "demo", Characters: []Character{{ID: "same"}, {ID: "same"}}}
	if err := p.Validate(); err == nil {
		t.Fatal("expected duplicate character id to fail")
	}
}

func TestProfileValidationRejectsNegativeInventory(t *testing.T) {
	p := Profile{SchemaVersion: CurrentSchemaVersion, ID: "demo", Inventory: []InventoryItem{{ItemID: "mat", Quantity: -1}}}
	if err := p.Validate(); err == nil {
		t.Fatal("expected negative quantity to fail")
	}
}

func TestMigrateRejectsUnknownFields(t *testing.T) {
	raw := []byte(`{"schema_version":2,"id":"p1","level":1,"characters":[],"equipment":[],"inventory":[],"future_field":true}`)
	if _, err := Migrate(raw); err == nil {
		t.Fatal("expected unknown field to be rejected rather than discarded")
	}
}
