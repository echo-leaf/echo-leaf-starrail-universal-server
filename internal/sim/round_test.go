package sim

import "testing"

func TestResolveRoundDeterministicOrder(t *testing.T) {
	actors := []Actor{
		{ID: "zeta", HP: 20, MaxHP: 20, Attack: 4, Speed: 10},
		{ID: "alpha", HP: 20, MaxHP: 20, Attack: 4, Speed: 10},
		{ID: "target", HP: 30, MaxHP: 30, Defense: 1},
	}
	actions := []Action{
		{ActorID: "zeta", TargetID: "target", Kind: Strike},
		{ActorID: "alpha", TargetID: "target", Kind: Strike},
	}
	first, err := ResolveRound(actors, actions)
	if err != nil {
		t.Fatal(err)
	}
	second, err := ResolveRound(actors, []Action{actions[1], actions[0]})
	if err != nil {
		t.Fatal(err)
	}
	if first.Actors[2].HP != 24 || second.Actors[2].HP != 24 {
		t.Fatalf("damage result differs: %d / %d", first.Actors[2].HP, second.Actors[2].HP)
	}
	if first.Events[0].ActorID != "alpha" || first.Events[1].ActorID != "zeta" {
		t.Fatalf("unexpected deterministic tie order: %#v", first.Events)
	}
}

func TestGuardReducesIncomingDamage(t *testing.T) {
	actors := []Actor{
		{ID: "attacker", HP: 10, MaxHP: 10, Attack: 9, Speed: 20},
		{ID: "defender", HP: 20, MaxHP: 20, Defense: 1, Speed: 1},
	}
	result, err := ResolveRound(actors, []Action{
		{ActorID: "attacker", TargetID: "defender", Kind: Strike},
		{ActorID: "defender", Kind: Guard},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Actors[1].HP != 16 {
		t.Fatalf("guarded HP=%d, want 16", result.Actors[1].HP)
	}
}

func TestHealIsCappedAtMaxHP(t *testing.T) {
	actors := []Actor{
		{ID: "healer", HP: 10, MaxHP: 10, Speed: 5},
		{ID: "ally", HP: 8, MaxHP: 10},
	}
	result, err := ResolveRound(actors, []Action{{ActorID: "healer", TargetID: "ally", Kind: Heal, Power: 9}})
	if err != nil {
		t.Fatal(err)
	}
	if result.Actors[1].HP != 10 || result.Events[0].Amount != 2 {
		t.Fatalf("unexpected heal result: %#v", result)
	}
}

func TestRejectsDuplicateActions(t *testing.T) {
	actors := []Actor{{ID: "one", HP: 5, MaxHP: 5}, {ID: "two", HP: 5, MaxHP: 5}}
	_, err := ResolveRound(actors, []Action{
		{ActorID: "one", Kind: Guard},
		{ActorID: "one", Kind: Strike, TargetID: "two"},
	})
	if err == nil {
		t.Fatal("expected duplicate action error")
	}
}
