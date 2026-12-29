package sim

import (
	"errors"
	"fmt"
	"sort"
)

type Actor struct {
	ID      string `json:"id"`
	HP      int    `json:"hp"`
	MaxHP   int    `json:"max_hp"`
	Attack  int    `json:"attack"`
	Defense int    `json:"defense"`
	Speed   int    `json:"speed"`
}

type ActionKind string

const (
	Strike ActionKind = "strike"
	Guard  ActionKind = "guard"
	Heal   ActionKind = "heal"
)

type Action struct {
	ActorID  string     `json:"actor_id"`
	TargetID string     `json:"target_id,omitempty"`
	Kind     ActionKind `json:"kind"`
	Power    int        `json:"power,omitempty"`
}

type Event struct {
	ActorID  string     `json:"actor_id"`
	TargetID string     `json:"target_id,omitempty"`
	Kind     ActionKind `json:"kind"`
	Amount   int        `json:"amount,omitempty"`
}

type Result struct {
	Actors []Actor `json:"actors"`
	Events []Event `json:"events"`
}

func ValidateActors(actors []Actor) error {
	seen := make(map[string]bool, len(actors))
	for _, a := range actors {
		if a.ID == "" {
			return errors.New("actor id is required")
		}
		if seen[a.ID] {
			return fmt.Errorf("duplicate actor id %q", a.ID)
		}
		seen[a.ID] = true
		if a.MaxHP <= 0 || a.HP < 0 || a.HP > a.MaxHP {
			return fmt.Errorf("actor %q has invalid hp", a.ID)
		}
		if a.Attack < 0 || a.Defense < 0 || a.Speed < 0 {
			return fmt.Errorf("actor %q has negative stats", a.ID)
		}
	}
	return nil
}

// ResolveRound is deterministic: actions resolve by descending speed, then actor ID.
// Guard actions are registered before resolution so protection applies for the whole round.
func ResolveRound(actors []Actor, actions []Action) (Result, error) {
	if err := ValidateActors(actors); err != nil {
		return Result{}, err
	}
	byID := make(map[string]int, len(actors))
	for i := range actors {
		byID[actors[i].ID] = i
	}
	seen := make(map[string]bool, len(actions))
	ordered := append([]Action(nil), actions...)
	for _, action := range ordered {
		if _, ok := byID[action.ActorID]; !ok {
			return Result{}, fmt.Errorf("unknown acting actor %q", action.ActorID)
		}
		if seen[action.ActorID] {
			return Result{}, fmt.Errorf("actor %q submitted multiple actions", action.ActorID)
		}
		seen[action.ActorID] = true
		switch action.Kind {
		case Strike, Heal:
			if _, ok := byID[action.TargetID]; !ok {
				return Result{}, fmt.Errorf("unknown target %q", action.TargetID)
			}
			if action.Power < 0 {
				return Result{}, errors.New("action power cannot be negative")
			}
		case Guard:
			if action.TargetID != "" && action.TargetID != action.ActorID {
				return Result{}, errors.New("guard target must be empty or the acting actor")
			}
		default:
			return Result{}, fmt.Errorf("unsupported action kind %q", action.Kind)
		}
	}
	sort.Slice(ordered, func(i, j int) bool {
		left := actors[byID[ordered[i].ActorID]]
		right := actors[byID[ordered[j].ActorID]]
		if left.Speed != right.Speed {
			return left.Speed > right.Speed
		}
		return left.ID < right.ID
	})

	next := append([]Actor(nil), actors...)
	guarded := make(map[string]bool)
	for _, action := range ordered {
		if action.Kind == Guard {
			guarded[action.ActorID] = true
		}
	}
	events := make([]Event, 0, len(ordered))
	for _, action := range ordered {
		actor := next[byID[action.ActorID]]
		if actor.HP == 0 {
			continue
		}
		switch action.Kind {
		case Guard:
			events = append(events, Event{ActorID: actor.ID, Kind: Guard})
		case Strike:
			targetIndex := byID[action.TargetID]
			target := &next[targetIndex]
			if target.HP == 0 {
				continue
			}
			damage := actor.Attack + action.Power - target.Defense
			if damage < 1 {
				damage = 1
			}
			if guarded[target.ID] {
				damage = (damage + 1) / 2
			}
			if damage > target.HP {
				damage = target.HP
			}
			target.HP -= damage
			events = append(events, Event{ActorID: actor.ID, TargetID: target.ID, Kind: Strike, Amount: damage})
		case Heal:
			targetIndex := byID[action.TargetID]
			target := &next[targetIndex]
			if target.HP == 0 {
				continue
			}
			healed := action.Power
			if healed > target.MaxHP-target.HP {
				healed = target.MaxHP - target.HP
			}
			target.HP += healed
			events = append(events, Event{ActorID: actor.ID, TargetID: target.ID, Kind: Heal, Amount: healed})
		}
	}
	return Result{Actors: next, Events: events}, nil
}
