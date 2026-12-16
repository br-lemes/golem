package group

import (
	"testing"

	"github.com/br-lemes/golem/pkg/schemas"
)

func TestFighterFromLoadoutIncludesHaste(t *testing.T) {
	fighter := FighterFromLoadout("test", 50, []string{
		"adamantite_boots",
		"hell_legs_armor",
	})
	if fighter.Stats.Haste != 15 {
		t.Fatalf("haste = %d, want 15", fighter.Stats.Haste)
	}
}

func TestBoostPotionAppliesOnFirstTurn(t *testing.T) {
	code, quantity := "health_boost_potion", 1
	character := schemas.FakeCharacterSchema{
		Level:                45,
		Utility1Slot:         &code,
		Utility1SlotQuantity: &quantity,
	}
	fighter := FighterFromFakeCharacter(0, character)
	monster := Monster{Stats: Stats{HP: 1000}, HP: 1000, MaxHP: 1000}
	combat := NewCombat([]Fighter{fighter}, monster, func() float64 { return 0.99 })
	combat.Players[0].HP = 60
	if combat.Players[0].MaxHP != 340 {
		t.Fatalf("initial max HP = %v, want 340", combat.Players[0].MaxHP)
	}
	logs := combat.preparePlayerAction(0, 2)
	if combat.Players[0].HP != 310 || combat.Players[0].MaxHP != 590 {
		t.Fatalf("HP after boost = %v/%v, want 310/590", combat.Players[0].HP, combat.Players[0].MaxHP)
	}
	want := "Turn 2: Character_1 used Health Boost Potion and increased max HP by 250. (HP: 310/590)"
	if len(logs) != 1 || logs[0] != want {
		t.Fatalf("boost logs = %v, want %q", logs, want)
	}
	next := combat.preparePlayerAction(0, 4)
	if len(next) != 0 {
		t.Fatalf("boost repeated on second turn: %v", next)
	}
}

func TestDamageBoostLogIncludesGlobalDamage(t *testing.T) {
	fighter := Fighter{
		Stats: Stats{HP: 100, Dmg: 67, DmgWater: 98},
		Boosts: []Boost{{
			Name:  "Enhanced Boost Potion",
			Code:  "boost_dmg_water",
			Value: 20,
		}},
	}
	monster := Monster{Stats: Stats{HP: 1000}, HP: 1000, MaxHP: 1000}
	combat := NewCombat([]Fighter{fighter}, monster, func() float64 { return 0.99 })
	logs := combat.preparePlayerAction(0, 2)
	want := "Turn 2: Character_1 used Enhanced Boost Potion and increased water damage by 20%. (New water damage bonus: 185%)"
	if len(logs) != 1 || logs[0] != want {
		t.Fatalf("boost logs = %v, want %q", logs, want)
	}
}

func TestUtilityQuantitiesPreserveSlotsAndConsumeBoostOnce(t *testing.T) {
	boost, potion := "enhanced_boost_potion", "health_potion"
	boostQuantity, potionQuantity := 3, 2
	character := schemas.FakeCharacterSchema{
		Level:                45,
		Utility1Slot:         &boost,
		Utility1SlotQuantity: &boostQuantity,
		Utility2Slot:         &potion,
		Utility2SlotQuantity: &potionQuantity,
	}
	fighter := FighterFromFakeCharacter(0, character)
	if fighter.UtilityCodes != ([2]string{
		"enhanced_boost_potion",
		"health_potion",
	}) {
		t.Fatalf("utility codes = %v", fighter.UtilityCodes)
	}
	monster := Monster{Stats: Stats{HP: 1000}, HP: 1000, MaxHP: 1000}
	combat := NewCombat([]Fighter{fighter}, monster, func() float64 { return 0.99 })
	combat.Players[0].HP = 169
	combat.preparePlayerAction(0, 1)
	result := combat.finishResult(1, 100, nil)
	if result.UtilityQuantities[0] != [2]int{2, 1} {
		t.Fatalf("remaining utilities = %v, want [2 1]", result.UtilityQuantities[0])
	}
	combat.preparePlayerAction(0, 3)
	result = combat.finishResult(3, 100, nil)
	if result.UtilityQuantities[0] != [2]int{2, 1} {
		t.Fatalf("remaining utilities after second turn = %v, want [2 1]", result.UtilityQuantities[0])
	}
}

func TestFighterFromCharacterOmitsPlayerEffects(t *testing.T) {
	character := schemas.CharacterSchema{
		Name:                 "test",
		MaxHp:                100,
		Threat:               25,
		Utility1Slot:         "health_potion",
		Utility1SlotQuantity: 10,
	}
	fighter := FighterFromCharacter(character)
	if fighter.Stats.Threat != 25 {
		t.Fatalf("threat = %d, want 25", fighter.Stats.Threat)
	}
	if len(fighter.Utilities) != 0 {
		t.Fatalf("utilities = %v, want none", fighter.Utilities)
	}
}
