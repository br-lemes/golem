package group

import (
	"math/rand"
	"slices"
	"sort"
	"testing"
)

func TestActorOrderMatchesStableSort(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for size := range 8 {
		for range 500 {
			combat := Combat{
				Players: make([]Player, size),
				Monster: Monster{
					Stats: Stats{HP: rng.Intn(3), Initiative: rng.Intn(3)},
				},
				tieBreak: make([]float64, size+1),
			}
			for i := range combat.Players {
				combat.Players[i] = Player{
					Fighter: Fighter{
						Stats: Stats{HP: rng.Intn(3), Initiative: rng.Intn(3)},
					},
					Alive: rng.Intn(2) == 0,
					HP:    float64(rng.Intn(2)),
				}
				combat.tieBreak[i] = float64(rng.Intn(3))
			}
			combat.tieBreak[size] = float64(rng.Intn(3))
			expected := make([]int, 0, size+1)
			for i, player := range combat.Players {
				if player.Alive && player.HP > 0 {
					expected = append(expected, i)
				}
			}
			expected = append(expected, -1)
			sort.SliceStable(expected, func(i, j int) bool {
				left, right := combat.actorStats(expected[i]), combat.actorStats(expected[j])
				if left.Initiative != right.Initiative {
					return left.Initiative > right.Initiative
				}
				if left.HP != right.HP {
					return left.HP > right.HP
				}
				return combat.tieBreakValue(expected[i]) > combat.tieBreakValue(expected[j])
			})
			got := combat.ActorOrder()
			if !slices.Equal(got, expected) {
				t.Fatalf("order = %v, want %v", got, expected)
			}
		}
	}
}

func TestSelectTargetThreatAndLowHP(t *testing.T) {
	combat := NewCombat([]Fighter{
		{Name: "tank", Stats: Stats{HP: 100, Threat: 20}},
		{Name: "damage", Stats: Stats{HP: 100, Threat: 10}},
	}, Monster{}, func() float64 { return 0.5 })
	got := combat.SelectTarget()
	if got != 0 {
		t.Fatalf("target = %d, want highest threat", got)
	}
	combat.Players[0].HP = 40
	combat.RNG = func() float64 { return 0.05 }
	got = combat.SelectTarget()
	if got != 0 {
		t.Fatalf("target = %d, want lowest HP on threat fallback tie", got)
	}
}

func TestTargetTieBreakers(t *testing.T) {
	combat := NewCombat([]Fighter{
		{Name: "healthy", Stats: Stats{HP: 100, Threat: 20}},
		{Name: "wounded", Stats: Stats{HP: 100, Threat: 20}},
	}, Monster{}, func() float64 { return 0.99 })
	combat.Players[0].HP = 90
	combat.Players[1].HP = 40
	got := combat.SelectTarget()
	if got != 1 {
		t.Fatalf("threat tie target = %d, want lower HP character 1", got)
	}

	combat.RNG = func() float64 { return 0.05 }
	combat.Players[0].HP = 40
	got = combat.SelectTarget()
	if got != 0 {
		t.Fatalf("lowest HP tie target = %d, want first tied character 0", got)
	}
	combat.RNG = func() float64 { return 0.99 }
	got = combat.SelectTarget()
	if got != 1 {
		t.Fatalf("lowest HP tie target = %d, want randomly selected character 1", got)
	}
}

func TestInitiativeTieBreaksByHP(t *testing.T) {
	combat := NewCombat([]Fighter{
		{Name: "low", Stats: Stats{HP: 100, Initiative: 20}},
		{Name: "high", Stats: Stats{HP: 120, Initiative: 20}},
	}, Monster{}, nil)
	order := combat.TurnOrder()
	if order[0] != 1 {
		t.Fatalf("initiative tie first actor = %d, want higher HP character 1", order[0])
	}
}

func TestInitiativeAndHPTieUsesRandomOrder(t *testing.T) {
	fighters := []Fighter{
		{Name: "first", Stats: Stats{HP: 100, Initiative: 20}},
		{Name: "second", Stats: Stats{HP: 100, Initiative: 20}},
	}
	combat := NewCombat(fighters, Monster{}, sequenceRNG(0.1, 0.9, 0.5))
	order := combat.TurnOrder()
	if order[0] != 1 || order[1] != 0 {
		t.Fatalf("tied initiative order = %v, want character 1 first", order)
	}
	combat = NewCombat(fighters, Monster{}, sequenceRNG(0.9, 0.1, 0.5))
	order = combat.TurnOrder()
	if order[0] != 0 || order[1] != 1 {
		t.Fatalf("tied initiative order = %v, want character 0 first", order)
	}
}

func TestInitiativeAndHPTieRandomizesMonsterOrder(t *testing.T) {
	fighters := []Fighter{{Name: "one", Stats: Stats{HP: 100, Initiative: 20}}}
	monster := Monster{Stats: Stats{HP: 100, Initiative: 20}}
	combat := NewCombat(fighters, monster, sequenceRNG(0.9, 0.1))
	order := combat.ActorOrder()
	if order[0] != 0 || order[1] != -1 {
		t.Fatalf("tied actor order = %v, want character first", order)
	}
	combat = NewCombat(fighters, monster, sequenceRNG(0.1, 0.9))
	order = combat.ActorOrder()
	if order[0] != -1 || order[1] != 0 {
		t.Fatalf("tied actor order = %v, want monster first", order)
	}
}

func sequenceRNG(values ...float64) RNG {
	index := 0
	return func() float64 {
		value := values[index]
		index++
		return value
	}
}

func TestDefeatedCharacterLeavesOrderAndTargetCandidates(t *testing.T) {
	fighters := []Fighter{
		{Stats: Stats{HP: 100, Threat: 100, Initiative: 100}},
		{Stats: Stats{HP: 100, Threat: 1, Initiative: 90}},
	}
	combat := NewCombat(fighters, Monster{Stats: Stats{Initiative: 200}}, func() float64 { return 0.99 })
	combat.Players[0].HP = 0
	combat.Players[0].Alive = false

	order := combat.ActorOrder()
	for _, actor := range order {
		if actor == 0 {
			t.Fatal("defeated character remained in actor order")
		}
	}
	got := combat.SelectTarget()
	if got != 1 {
		t.Fatalf("selected defeated character: got %d, want 1", got)
	}
}
