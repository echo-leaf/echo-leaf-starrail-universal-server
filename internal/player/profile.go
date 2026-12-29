package player

import (
	"errors"
	"fmt"
	"strings"
)

const CurrentSchemaVersion = 2

type Profile struct {
	SchemaVersion int                 `json:"schema_version"`
	ID            string              `json:"id"`
	DisplayName   string              `json:"display_name,omitempty"`
	Level         int                 `json:"level"`
	Characters    []Character         `json:"characters"`
	Equipment     []Equipment         `json:"equipment"`
	Inventory     []InventoryItem     `json:"inventory"`
}

type Character struct {
	ID       string `json:"id"`
	Level    int    `json:"level"`
	Progress int    `json:"progress,omitempty"`
}

type Equipment struct {
	ID          string `json:"id"`
	OwnerID     string `json:"owner_id,omitempty"`
	Level       int    `json:"level"`
	Slot        string `json:"slot,omitempty"`
}

type InventoryItem struct {
	ItemID   string `json:"item_id"`
	Quantity int    `json:"quantity"`
}

func (p Profile) Validate() error {
	if p.SchemaVersion != CurrentSchemaVersion {
		return fmt.Errorf("unsupported player profile schema version %d", p.SchemaVersion)
	}
	if strings.TrimSpace(p.ID) == "" {
		return errors.New("profile id is required")
	}
	if p.Level < 0 {
		return errors.New("profile level cannot be negative")
	}
	characterIDs := make(map[string]bool, len(p.Characters))
	for _, c := range p.Characters {
		if strings.TrimSpace(c.ID) == "" { return errors.New("character id is required") }
		if characterIDs[c.ID] { return fmt.Errorf("duplicate character id %q", c.ID) }
		characterIDs[c.ID] = true
		if c.Level < 0 || c.Progress < 0 { return fmt.Errorf("character %q has negative values", c.ID) }
	}
	for _, e := range p.Equipment {
		if strings.TrimSpace(e.ID) == "" { return errors.New("equipment id is required") }
		if e.Level < 0 { return fmt.Errorf("equipment %q has negative level", e.ID) }
	}
	for _, item := range p.Inventory {
		if strings.TrimSpace(item.ItemID) == "" { return errors.New("inventory item id is required") }
		if item.Quantity < 0 { return fmt.Errorf("inventory item %q has negative quantity", item.ItemID) }
	}
	return nil
}
