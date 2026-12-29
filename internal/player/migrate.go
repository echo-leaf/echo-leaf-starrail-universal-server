package player

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
)

type legacyProfileV1 struct {
	SchemaVersion int         `json:"schema_version"`
	ID            string      `json:"id"`
	DisplayName   string      `json:"display_name,omitempty"`
	Level         int         `json:"level"`
	Characters    []Character `json:"characters,omitempty"`
}

// Migrate upgrades supported historical profile JSON to the current schema.
// It never guesses unknown schema versions or silently drops unknown formats.
func Migrate(raw []byte) (Profile, error) {
	var header struct {
		SchemaVersion int `json:"schema_version"`
	}
	if err := json.Unmarshal(raw, &header); err != nil {
		return Profile{}, fmt.Errorf("decode profile header: %w", err)
	}
	switch header.SchemaVersion {
	case 1:
		var old legacyProfileV1
		if err := decodeStrict(raw, &old); err != nil {
			return Profile{}, fmt.Errorf("decode profile schema v1: %w", err)
		}
		p := Profile{
			SchemaVersion: CurrentSchemaVersion,
			ID:            old.ID,
			DisplayName:   old.DisplayName,
			Level:         old.Level,
			Characters:    old.Characters,
			Equipment:     []Equipment{},
			Inventory:     []InventoryItem{},
		}
		if err := p.Validate(); err != nil {
			return Profile{}, fmt.Errorf("migrated profile invalid: %w", err)
		}
		return p, nil
	case CurrentSchemaVersion:
		var p Profile
		if err := decodeStrict(raw, &p); err != nil {
			return Profile{}, err
		}
		if err := p.Validate(); err != nil {
			return Profile{}, err
		}
		return p, nil
	default:
		return Profile{}, fmt.Errorf("no migration path from schema version %d", header.SchemaVersion)
	}
}

func decodeStrict(raw []byte, destination any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(destination); err != nil {
		return err
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		if err == nil {
			return fmt.Errorf("multiple JSON values")
		}
		return err
	}
	return nil
}
