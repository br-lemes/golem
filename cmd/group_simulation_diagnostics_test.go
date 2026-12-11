package cmd

import (
	"slices"
	"testing"

	"github.com/br-lemes/golem/pkg/fight/group"
	"github.com/br-lemes/golem/pkg/schemas"
)

func TestGroupSimulationResultFinalHP(t *testing.T) {
	logs := []string{"Fight result: Character_1 HP: 0/100"}
	tests := []struct {
		name string
		win  bool
		want float64
	}{
		{"win", true, 1},
		{"loss", false, 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result := group.Result{
				Win:     test.win,
				FinalHP: []float64{0, 75, 0},
				Logs:    logs,
			}
			output := groupSimulationResult(result, true)
			for _, index := range []int{0, 2} {
				if output.CharacterResults[index]["final_hp"] != test.want {
					t.Fatalf("character %d HP = %v, want %v", index, output.CharacterResults[index]["final_hp"], test.want)
				}
			}
			if output.CharacterResults[1]["final_hp"] != float64(75) {
				t.Fatal("surviving character HP changed")
			}
			if len(output.Logs) != 1 || output.Logs[0] != logs[0] {
				t.Fatal("combat logs changed")
			}
			if result.FinalHP[0] != 0 {
				t.Fatal("combat result HP changed")
			}
		})
	}
}

func TestGroupSimulationResultUtilityQuantities(t *testing.T) {
	result := group.Result{
		FinalHP:           []float64{100},
		UtilityQuantities: [][2]int{{74, 99}},
	}
	output := groupSimulationResult(result, false)
	character := output.CharacterResults[0]
	if character["utility1_slot_quantity"] != 74 || character["utility2_slot_quantity"] != 99 {
		t.Fatalf("utility quantities = %v", character)
	}
}

func TestGroupSimulationReportKeepsDiagnosticsWithoutLogs(t *testing.T) {
	result := schemas.CombatResultSchema{
		CharacterResults: []map[string]any{{"final_hp": float64(100)}},
		Logs: []string{
			"Turn 1: Character_1 used earth attack and dealt 20 damage (Critical strike).",
			"Turn 2: Greed empowers Character_1 (+10% damage, total +10%).",
		},
		Result: "win",
		Turns:  2,
	}

	withLogs := groupSimulationReport([]schemas.CombatResultSchema{result}, true, nil, schemas.MonsterSchema{})
	withoutLogs := groupSimulationReport([]schemas.CombatResultSchema{result}, false, nil, schemas.MonsterSchema{})
	if len(withLogs.Results[0].Logs) != 2 {
		t.Fatalf("logs with --logs = %d, want 2", len(withLogs.Results[0].Logs))
	}
	if len(withoutLogs.Results[0].Logs) != 0 {
		t.Fatalf("logs without --logs = %d, want 0", len(withoutLogs.Results[0].Logs))
	}
	if intValue(withLogs.Diagnostics["player"].(map[string]any)["greed_activations"]) != 1 {
		t.Fatal("diagnostics with logs missed Greed activation")
	}
	if intValue(withoutLogs.Diagnostics["player"].(map[string]any)["greed_activations"]) != 1 {
		t.Fatal("diagnostics without logs missed Greed activation")
	}
}

func TestGroupDiagnosticsCountsGroupedGreedStacks(t *testing.T) {
	results := []schemas.CombatResultSchema{{
		Logs: []string{"Turn 2: Greed empowers Character_1 (+45% damage, total +45%)."},
	}}
	fighters := []group.Fighter{{Stats: group.Stats{Greed: 15}}}
	diagnostics := groupSimulationDiagnostics(results, fighters, schemas.MonsterSchema{})
	player := diagnostics["player"].(map[string]any)
	if intValue(player["greed_activations"]) != 3 {
		t.Fatalf("greed activations = %v, want 3", player["greed_activations"])
	}
}

func TestGroupDiagnosticsSeparatesCombatEffects(t *testing.T) {
	effects := []schemas.SimpleEffectSchema{{Code: "greed", Value: 20}}
	monster := schemas.MonsterSchema{Effects: &effects}
	fighters := []group.Fighter{{Stats: group.Stats{Greed: 15}}}
	results := []schemas.CombatResultSchema{{
		Logs: []string{
			"Turn 1: Character_1 heals 57 HP from Healing effect.",
			"Turn 2: The monster heals 150 HP from Healing effect.(Cultist Alchemist HP: 2568/3000)",
			"Turn 3: Character_1 used Small Antidote and removed 20 poison.",
			"Turn 5: Character_1 used small_antidote and removed 20 poison.",
			"Turn 7: Character_1 used antidote and removed 50 poison.",
			"Turn 9: Character_1 used antipoison.",
			"Turn 10: Greed empowers the monster (+40% damage, total +40%).",
			"Turn 12: Greed empowers the monster (+20% damage, total +60%).",
			"Turn 13: Greed empowers Character_1 (+30% damage, total +30%).",
			"Turn 14: The monster's Frenzy triggers on critical. +60% damage next turn.",
			"Turn 15: Character_1's Frenzy triggers on critical. +15% damage next turn.",
			"Turn 16: The monster's Frenzy activates. +60% damage applies on its next attack.",
		},
	}}
	diagnostics := groupSimulationDiagnostics(results, fighters, monster)
	player := diagnostics["player"].(map[string]any)
	monsters := diagnostics["monster"].(map[string]any)
	for key, want := range map[string]int{
		"healing_activations": 1,
		"antidotes":           4,
		"greed_activations":   2,
		"frenzy_activations":  1,
	} {
		if intValue(player[key]) != want {
			t.Errorf("player %s = %v, want %d", key, player[key], want)
		}
	}
	for key, want := range map[string]int{
		"healing_activations": 1,
		"greed_activations":   3,
		"frenzy_activations":  1,
	} {
		if intValue(monsters[key]) != want {
			t.Errorf("monster %s = %v, want %d", key, monsters[key], want)
		}
	}
}

func TestGroupSimulationDiagnosticsAppliesHasteAndMinimumCooldown(t *testing.T) {
	results := []schemas.CombatResultSchema{{Turns: 10}}
	fighters := []group.Fighter{{Stats: group.Stats{Haste: 50}}}
	diagnostics := groupSimulationDiagnostics(results, fighters, schemas.MonsterSchema{})
	got := diagnostics["average_fight_cooldown"]
	if got != float32(10) {
		t.Fatalf("haste cooldown = %v, want 10", got)
	}
	minimumResults := []schemas.CombatResultSchema{{Turns: 1}}
	fighters = []group.Fighter{{Stats: group.Stats{Haste: 100}}}
	minimum := groupSimulationDiagnostics(minimumResults, fighters, schemas.MonsterSchema{})
	got = minimum["average_fight_cooldown"]
	if got != float32(5) {
		t.Fatalf("minimum cooldown = %v, want 5", got)
	}
}

func TestGroupSimulationDiagnosticsUsesLoadoutHaste(t *testing.T) {
	fighter := group.FighterFromLoadout("test", 50, []string{
		"adamantite_boots",
		"hell_legs_armor",
	})
	results := []schemas.CombatResultSchema{{Turns: 34}}
	diagnostics := groupSimulationDiagnostics(results, []group.Fighter{fighter}, schemas.MonsterSchema{})
	if diagnostics["average_fight_cooldown"] != float32(58) {
		t.Fatalf("cooldown = %v, want 58", diagnostics["average_fight_cooldown"])
	}
}

func TestGroupSimulationDiagnosticsCalculatesGroupXP(t *testing.T) {
	fighters := []group.Fighter{
		{Level: 20},
		{Level: 24, Stats: group.Stats{Wisdom: 100}},
		{Level: 25},
	}
	monster := schemas.MonsterSchema{Level: 20, Hp: 1000}
	results := []schemas.CombatResultSchema{{Result: "win", Turns: 10}}
	diagnostics := groupSimulationDiagnostics(results, fighters, monster)
	if diagnostics["xp"] != 177 {
		t.Fatalf("group XP = %v, want 177", diagnostics["xp"])
	}
	characters := diagnostics["characters"].(map[string]map[string]any)
	if characters["Character_2"]["xp"] != 63 {
		t.Fatalf("character XP = %v, want 63", characters["Character_2"]["xp"])
	}
}

func TestGroupSimulationDiagnosticsRecognizesGroupEffects(t *testing.T) {
	result := schemas.CombatResultSchema{
		Logs: []string{
			"Turn 1: Character_1 used health_potion and restored 100 HP.",
			"Turn 2: Character_1 heals 4 HP from Healing effect.",
			"Turn 3: Character_1's Vampiric Strike heals Character_2 for 8 HP.",
			"Turn 4: Character_1's Healing Aura heals Character_2 for 6 HP.",
			"Turn 5: Character_1's resistance is corrupted.",
			"Turn 6: The monster's Berserker Rage activates, gaining 20% permanent damage!",
			"Turn 7: Character_1 used antipoison.",
			"Turn 8: The monster uses Reconstitution and restores all HP.",
			"Turn 9: The monster uses Void Drain and drains 10 HP from Character_1.",
			"Turn 10: The monster drains 10 HP from Character_1 using Void Drain.",
			"Turn 10: The monster heals 10 HP from Void Drain. Duskworm HP: 100/200",
		},
	}
	diagnostics := groupSimulationDiagnostics([]schemas.CombatResultSchema{result}, nil, schemas.MonsterSchema{})
	player := diagnostics["player"].(map[string]any)
	if intValue(player["healing_potions"]) != 1 {
		t.Fatal("health potion was not diagnosed")
	}
	if intValue(player["healing_activations"]) != 1 {
		t.Fatal("healing effect was not diagnosed")
	}
	if intValue(player["lifesteal_activations"]) != 1 {
		t.Fatal("Vampiric Strike was not diagnosed")
	}
	if intValue(player["healing_aura_activations"]) != 1 {
		t.Fatal("Healing Aura was not diagnosed")
	}
	if intValue(player["corrupted_applications"]) != 1 {
		t.Fatal("corruption was not diagnosed")
	}
	if intValue(player["antidotes"]) != 1 {
		t.Fatal("antipoison was not diagnosed")
	}
	monster := diagnostics["monster"].(map[string]any)
	if intValue(monster["berserker_activations"]) != 1 {
		t.Fatal("Berserker Rage was not diagnosed")
	}
	if intValue(monster["reconstitution_activations"]) != 1 {
		t.Fatal("Reconstitution was not diagnosed")
	}
	if intValue(monster["void_drain_activations"]) != 2 {
		t.Fatal("Void Drain activations were not diagnosed")
	}
}

func TestGroupActionSequenceDeduplicatesElementalHits(t *testing.T) {
	logs := []string{
		"Turn 1: Character_2 used earth attack and dealt 20 damage.",
		"Turn 1: Character_2 used fire attack and dealt 20 damage.",
		"Turn 2: King Slime used water attack against Character_1 and dealt 14 damage.",
		"Turn 2: King Slime used air attack against Character_1 and dealt 14 damage.",
	}
	sequence := groupActionSequence(logs)
	if len(sequence) != 2 {
		t.Fatalf("action sequence length = %d, want 2", len(sequence))
	}
	if sequence[0].Turn != 1 || sequence[0].Actor != 1 {
		t.Fatalf("first action = %+v, want turn 1 actor 1", sequence[0])
	}
	if sequence[1].Turn != 2 || sequence[1].Actor != -1 {
		t.Fatalf("second action = %+v, want turn 2 monster", sequence[1])
	}
}

func TestGroupReplayMonsterDefeatedByBurn(t *testing.T) {
	logs := []string{
		"Turn 1: Character_1 applies a burn of 77 on the monster. (Monster burn: 77)",
		"Turn 1: Character_1 used water attack and dealt 510 damage. Spider HP: 40/550",
		"Turn 2: Monster suffers 77 burn damage. Spider HP: 0/550",
		"Turn 2: Monster has been defeated!",
	}
	actions := groupActionSequence(logs)
	if len(actions) != 2 || actions[1] != (group.ActionDecision{
		Turn:  2,
		Actor: -1,
	}) {
		t.Fatalf("actions = %+v", actions)
	}
	fighter := group.Fighter{
		Stats: group.Stats{HP: 2055, AttackWater: 510, Burn: 15},
	}
	monster := group.Monster{
		Name:  "Spider",
		Stats: group.Stats{HP: 550, AttackFire: 33, Poison: 20},
		HP:    550,
		MaxHP: 550,
	}
	combat := group.NewCombat([]group.Fighter{fighter}, monster, func() float64 { return 0.99 })
	combat.ActionDecisions = actions
	combat.CriticalDecisions = groupCriticalSequence(logs)
	result := combat.Run(100)
	if !result.Win || result.Turns != 2 || result.FinalHP[0] != 2055 {
		t.Fatalf("replay result = %+v", result)
	}
}

func TestGroupActionSequenceNonfatalBurn(t *testing.T) {
	logs := []string{
		"Turn 2: Monster suffers 77 burn damage. Spider HP: 100/550",
		"Turn 2: Spider used fire attack against Character_1 and dealt 33 damage.",
	}
	actions := groupActionSequence(logs)
	if len(actions) != 1 || actions[0] != (group.ActionDecision{
		Turn:  2,
		Actor: -1,
	}) {
		t.Fatalf("actions = %+v", actions)
	}
}

func TestGroupResultDifferences(t *testing.T) {
	api := schemas.CombatResultSchema{
		Result: "win",
		Turns:  2,
		CharacterResults: []map[string]any{{
			"final_hp":               float64(100),
			"utility1_slot_quantity": float64(3),
			"utility2_slot_quantity": float64(4),
		}},
	}
	local := schemas.CombatResultSchema{
		Result: "loss",
		Turns:  1,
		CharacterResults: []map[string]any{{
			"final_hp":               float64(99),
			"utility1_slot_quantity": 3,
			"utility2_slot_quantity": 2,
		}},
	}
	got := groupResultDifferences(api, local)
	for _, want := range []string{
		"result",
		"turns",
		"character_results.1.final_hp",
		"character_results.1.utility2_slot_quantity",
	} {
		if !slices.Contains(got, want) {
			t.Errorf("differences %v missing %s", got, want)
		}
	}
	if slices.Contains(got, "character_results.1.utility1_slot_quantity") {
		t.Fatalf("equivalent numeric values differ: %v", got)
	}
	local.CharacterResults = nil
	if !slices.Contains(groupResultDifferences(api, local), "character_results.length") {
		t.Fatal("missing character count difference")
	}
}

func TestGroupDiagnosticActionKeyDistinguishesActors(t *testing.T) {
	player := "Turn 1: Character_1 used fire attack and dealt 20 damage (Critical strike)."
	playerHit := "Turn 1: Character_1 used water attack and dealt 20 damage (Critical strike)."
	monster := "Turn 2: King Slime used fire attack against Character_1 and dealt 14 damage (Critical strike)."
	if groupDiagnosticActionKey(player) != groupDiagnosticActionKey(playerHit) {
		t.Fatal("elemental hits from one action should share a key")
	}
	if groupDiagnosticActionKey(player) == groupDiagnosticActionKey(monster) {
		t.Fatal("different turns or actors should not share an action key")
	}
}

func TestGroupCriticalSequenceDeduplicatesOnlyActionHits(t *testing.T) {
	logs := []string{
		"Turn 1: Character_1 used fire attack and dealt 20 damage (Critical strike).",
		"Turn 1: Character_1 used water attack and dealt 20 damage (Critical strike).",
		"Turn 2: King Slime used fire attack against Character_1 and dealt 14 damage (Critical strike).",
	}
	sequence := groupCriticalSequence(logs)
	if len(sequence) != 2 {
		t.Fatalf("critical sequence length = %d, want 2", len(sequence))
	}
	if sequence[0].Actor != 0 || !sequence[0].Critical {
		t.Fatalf("player decision = %+v, want Character_1 critical", sequence[0])
	}
	if sequence[1].Actor != -1 || !sequence[1].Critical {
		t.Fatalf("monster decision = %+v, want monster critical", sequence[1])
	}
}

func TestGroupCriticalSequenceIgnoresUtilityUse(t *testing.T) {
	logs := []string{
		"Turn 1: Character_1 used Health Potion and restored 100 HP.",
		"Turn 1: Character_1 used fire attack and dealt 20 damage (Critical strike).",
		"Turn 1: Character_1 used earth attack and dealt 30 damage (Critical strike).",
		"Turn 2: Lich used earth attack against Character_1 and dealt 10 damage.",
	}
	sequence := groupCriticalSequence(logs)
	if len(sequence) != 2 {
		t.Fatalf("critical decisions = %v, want two attacks", sequence)
	}
	if sequence[0].Actor != 0 || !sequence[0].Critical {
		t.Fatalf("player critical decision = %+v", sequence[0])
	}
	if sequence[1].Actor != -1 || sequence[1].Critical {
		t.Fatalf("monster critical decision = %+v", sequence[1])
	}
}

func TestGroupSimulationDiagnosticsByCharacter(t *testing.T) {
	result := schemas.CombatResultSchema{
		Logs: []string{
			"Turn 3: Character_2 used earth attack and dealt 10 damage (Critical strike).",
			"Turn 4: Character_1's Vampiric Strike heals Character_2 for 8 HP.",
			"Turn 5: Character_1 used Health Potion and restored 100 HP. (HP: 100/200)",
			"Turn 6: King Slime used fire attack against Character_2 and dealt 13 damage (Critical strike). Character_2 HP: 87/100",
			"Turn 6: King Slime used earth attack against Character_2 and dealt 13 damage. Character_2 HP: 74/100",
			"Turn 7: Character_2 has been defeated!",
		},
	}
	diagnostics := groupSimulationDiagnostics([]schemas.CombatResultSchema{result}, nil, schemas.MonsterSchema{})
	characters := diagnostics["characters"].(map[string]map[string]any)
	if intValue(characters["Character_2"]["critical_hits"]) != 1 {
		t.Fatal("critical hit was assigned to the wrong character")
	}
	monster := diagnostics["monster"].(map[string]any)
	if intValue(monster["critical_hits"]) != 1 {
		t.Fatal("monster critical hit was assigned to the wrong side")
	}
	if intValue(characters["Character_1"]["vampiric_strike_activations"]) != 1 {
		t.Fatal("Vampiric Strike was assigned to the wrong character")
	}
	if intValue(characters["Character_1"]["healing_potions"]) != 1 {
		t.Fatal("potion use was not assigned to Character_1")
	}
	if intValue(characters["Character_2"]["damage_dealt"]) != 10 {
		t.Fatal("damage dealt was parsed incorrectly")
	}
	if intValue(characters["Character_2"]["damage_received"]) != 26 {
		t.Fatal("damage received was parsed incorrectly")
	}
	if intValue(characters["Character_1"]["damage_received"]) != 0 {
		t.Fatal("damage was assigned to the wrong character")
	}
	if intValue(characters["Character_2"]["defeats"]) != 1 {
		t.Fatal("defeat was not assigned to Character_2")
	}
}

func TestGroupDiagnosticDifferencesIncludesMonster(t *testing.T) {
	api := map[string]any{
		"monster": map[string]any{
			"critical_hits":         float64(2),
			"healing_activations":   3,
			"lifesteal_activations": 1,
		},
	}
	local := map[string]any{
		"monster": map[string]any{
			"critical_hits":          2,
			"healing_activations":    4,
			"frenzy_activations":     1,
			"void_drain_activations": 0,
		},
	}
	differences := groupDiagnosticDifferences(api, local)
	for _, want := range []string{
		"diagnostics.monster.healing_activations",
		"diagnostics.monster.lifesteal_activations",
		"diagnostics.monster.frenzy_activations",
		"diagnostics.monster.void_drain_activations",
	} {
		if !slices.Contains(differences, want) {
			t.Errorf("differences %v missing %s", differences, want)
		}
	}
	if len(differences) != 4 {
		t.Fatalf("differences = %v, want four monster differences", differences)
	}
}

func TestGroupDiagnosticDifferencesDetectsMissingMetrics(t *testing.T) {
	api := map[string]any{
		"characters": map[string]map[string]any{
			"Character_1": {"critical_hits": 2},
		},
	}
	local := map[string]any{
		"characters": map[string]map[string]any{
			"Character_1": {"critical_hits": 1, "damage_dealt": 10},
		},
	}
	differences := groupDiagnosticDifferences(api, local)
	if len(differences) != 2 {
		t.Fatalf("differences = %v, want two entries", differences)
	}
}

func TestGroupDamageSequenceReadsEachHit(t *testing.T) {
	logs := []string{
		"Turn 1: King Slime used fire attack against Character_1 and dealt 13 damage.",
		"Turn 1: King Slime used earth attack against Character_1 and dealt 20 damage (Critical strike).",
	}
	damages := groupDamageSequence(logs)
	if len(damages) != 2 || damages[0] != 13 || damages[1] != 20 {
		t.Fatalf("damage sequence = %v, want [13 20]", damages)
	}
}
