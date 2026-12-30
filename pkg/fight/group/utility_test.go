package group

import (
	"math/rand"
	"reflect"
	"testing"

	"github.com/br-lemes/golem/pkg/schemas"
)

func TestUtilitiesInterchangeable(t *testing.T) {
	tests := []struct {
		first  string
		second string
		want   bool
	}{
		{"", "", true},
		{"", "health_potion", true},
		{"health_potion", "diabolic_elixir", true},
		{"health_potion", "antidote", true},
		{"health_potion", "health_splash_potion", true},
		{"diabolic_elixir", "fire_res_potion", true},
		{"health_potion", "small_health_potion", false},
		{"antidote", "small_antidote", false},
		{"health_splash_potion", "enhanced_health_splash_potion", false},
		{"health_potion", "unknown", false},
		{"", "unknown", false},
		{"health_potion", "mithril_sword", false},
	}
	for _, test := range tests {
		got := UtilitiesInterchangeable(test.first, test.second)
		if got != test.want {
			t.Errorf("UtilitiesInterchangeable(%q, %q) = %t", test.first, test.second, got)
		}
		got = UtilitiesInterchangeable(test.second, test.first)
		if got != test.want {
			t.Errorf("reversed UtilitiesInterchangeable(%q, %q) = %t", test.second, test.first, got)
		}
	}
}

func TestInterchangeableUtilitiesSimulateIdentically(t *testing.T) {
	first := schemas.FakeCharacterSchema{
		Level:                40,
		WeaponSlot:           new("mithril_sword"),
		Utility1Slot:         new("health_potion"),
		Utility1SlotQuantity: new(10),
		Utility2Slot:         new("diabolic_elixir"),
		Utility2SlotQuantity: new(10),
	}
	second := first
	second.Utility1Slot, second.Utility2Slot = first.Utility2Slot, first.Utility1Slot
	monster := MonsterFromSchema(schemas.MonsterSchema{
		Code:       "test",
		Level:      40,
		Hp:         3000,
		AttackFire: 200,
	})
	left := SimulateMany([]Fighter{FighterFromFakeCharacter(0, first)}, monster, SimulationOptions{
		Iterations: 100,
		RNG:        rand.New(rand.NewSource(1)).Float64,
		SkipLogs:   true,
	})
	right := SimulateMany([]Fighter{FighterFromFakeCharacter(0, second)}, monster, SimulationOptions{
		Iterations: 100,
		RNG:        rand.New(rand.NewSource(1)).Float64,
		SkipLogs:   true,
	})
	usedHealing := false
	for i, result := range left.Results {
		other := right.Results[i]
		other.UtilityQuantities[0][0], other.UtilityQuantities[0][1] = other.UtilityQuantities[0][1], other.UtilityQuantities[0][0]
		if !reflect.DeepEqual(result, other) {
			t.Fatalf("fight %d differs after swapping utilities: %+v != %+v", i, result, other)
		}
		if result.UtilityQuantities[0][0] < 10 {
			usedHealing = true
		}
	}
	if !usedHealing {
		t.Fatal("test did not exercise the healing potion")
	}
}

func TestInterchangeableUtilitiesApplyIndependentEffects(t *testing.T) {
	pairs := [][2]string{
		{"health_potion", "antidote"},
		{"health_potion", "health_splash_potion"},
		{"health_boost_potion", "diabolic_elixir"},
	}
	for _, pair := range pairs {
		first := schemas.FakeCharacterSchema{
			Level:                40,
			Utility1Slot:         new(pair[0]),
			Utility1SlotQuantity: new(10),
			Utility2Slot:         new(pair[1]),
			Utility2SlotQuantity: new(10),
		}
		second := first
		second.Utility1Slot, second.Utility2Slot = first.Utility2Slot, first.Utility1Slot
		ally := FighterFromFakeCharacter(1, schemas.FakeCharacterSchema{
			Level: 40,
		})
		monster := Monster{HP: 1000, MaxHP: 1000}
		left := NewCombat([]Fighter{FighterFromFakeCharacter(0, first), ally}, monster, nil)
		right := NewCombat([]Fighter{FighterFromFakeCharacter(0, second), ally}, monster, nil)
		for _, combat := range []*Combat{&left, &right} {
			combat.Players[0].HP = 100
			combat.Players[0].Poison = 100
			combat.Players[1].HP = 100
			combat.preparePlayerAction(0, 1)
		}
		if left.Players[0].HP != right.Players[0].HP {
			t.Fatalf("player HP differs for %v", pair)
		}
		if left.Players[0].Poison != right.Players[0].Poison {
			t.Fatalf("player poison differs for %v", pair)
		}
		if left.Players[0].Fighter.Stats != right.Players[0].Fighter.Stats {
			t.Fatalf("player stats differ for %v", pair)
		}
		if left.Players[1].HP != right.Players[1].HP {
			t.Fatalf("ally HP differs for %v", pair)
		}
		leftQuantities := left.Players[0].Fighter.UtilityQuantities
		rightQuantities := right.Players[0].Fighter.UtilityQuantities
		if leftQuantities != [2]int{9, 9} || rightQuantities != [2]int{9, 9} {
			t.Fatalf("expected both utilities to be used for %v: %v / %v", pair, leftQuantities, rightQuantities)
		}
	}
}

func TestCompetingUtilitiesDependOnSlotOrder(t *testing.T) {
	first := schemas.FakeCharacterSchema{
		Level:                40,
		Utility1Slot:         new("small_health_potion"),
		Utility1SlotQuantity: new(10),
		Utility2Slot:         new("enhanced_health_potion"),
		Utility2SlotQuantity: new(10),
	}
	second := first
	second.Utility1Slot, second.Utility2Slot = first.Utility2Slot, first.Utility1Slot
	monster := Monster{HP: 1000, MaxHP: 1000}
	left := NewCombat([]Fighter{FighterFromFakeCharacter(0, first)}, monster, nil)
	right := NewCombat([]Fighter{FighterFromFakeCharacter(0, second)}, monster, nil)
	left.Players[0].HP = 100
	right.Players[0].HP = 100
	left.preparePlayerAction(0, 1)
	right.preparePlayerAction(0, 1)
	if left.Players[0].HP == right.Players[0].HP {
		t.Fatal("competing healing potions should depend on slot order")
	}
}
