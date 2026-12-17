package combat

import (
	"testing"

	"github.com/br-lemes/golem/pkg/account"
	"github.com/br-lemes/golem/pkg/schemas"
)

func TestFindTeamUsesSharedEquipment(t *testing.T) {
	original := account.BankItems
	t.Cleanup(func() { account.BankItems = original })
	account.BankItems = func() ([]schemas.SimpleItemSchema, error) {
		return []schemas.SimpleItemSchema{{Code: "mithril_sword", Quantity: 1}}, nil
	}
	characters := []schemas.CharacterSchema{
		{Name: "one", Level: 40},
		{Name: "two", Level: 40},
	}
	monster := schemas.MonsterSchema{
		Code:  "test",
		Type:  "boss",
		Level: 1,
		Hp:    10,
	}
	result, err := FindTeam(characters, monster, FightOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Winrate != 100 || len(result.Characters) != 2 {
		t.Fatalf("team result = %+v", result)
	}
	weapons := 0
	for _, member := range result.Characters {
		if member.Equipment["weapon"] == "mithril_sword" {
			weapons++
		}
		if member.Defeats != 0 {
			t.Fatalf("unexpected defeat: %+v", member)
		}
	}
	if weapons != 1 {
		t.Fatalf("assigned %d copies of the sword", weapons)
	}
}

func TestRoleSeedUsesSupportRunesWithinStock(t *testing.T) {
	search := teamSearch{
		characters: []schemas.CharacterSchema{
			{Name: "tank", Level: 40},
			{Name: "one", Level: 40},
			{Name: "two", Level: 40},
		},
		available: map[string]int{"healing_rune": 1, "healing_aura_rune": 2},
	}
	choices := []map[string][]string{
		{"rune": {"", "healing_rune", "healing_aura_rune"}},
		{"rune": {"", "healing_rune", "healing_aura_rune"}},
		{"rune": {"", "healing_rune", "healing_aura_rune"}},
	}
	loadouts := search.roleSeed(choices, 0, true)
	if loadouts[0]["rune"] != "healing_rune" || loadouts[1]["rune"] != "healing_aura_rune" || loadouts[2]["rune"] != "healing_aura_rune" {
		t.Fatalf("role seed = %v", loadouts)
	}
}

func TestBetterTeamDoesNotPreferFasterDefeat(t *testing.T) {
	longer := teamScore{damage: 100, turns: 30}
	shorter := teamScore{damage: 100, turns: 20}
	if !betterTeam(longer, shorter) || betterTeam(shorter, longer) {
		t.Fatal("zero-win tie should favor longer survival")
	}
	longer.winrate = 100
	shorter.winrate = 100
	if !betterTeam(shorter, longer) {
		t.Fatal("winning teams should favor fewer turns")
	}
}
