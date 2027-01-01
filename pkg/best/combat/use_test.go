package combat

import (
	"testing"

	"github.com/br-lemes/golem/pkg/account"
	"github.com/br-lemes/golem/pkg/cache"
	"github.com/br-lemes/golem/pkg/config"
	"github.com/br-lemes/golem/pkg/schemas"
)

func TestFindSoloUsesRequiredSlots(t *testing.T) {
	err := cache.Initialize(config.Storage{Cache: t.TempDir() + "/cache.db"})
	if err != nil {
		t.Fatal(err)
	}
	ResetSimulationCache()
	character := schemas.CharacterSchema{Level: 40}
	monster := schemas.MonsterSchema{Code: "use_solo", Level: 1, Hp: 10}
	available := map[string]int{"mithril_sword": 1, "health_boost_potion": 1}
	result, err := FindFightWithAvailable(character, monster, available, FightOptions{
		Use: []string{"health_boost_potion", "mithril_ring=1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Equipment["utility1"] != "health_boost_potion" || result.Equipment["ring1"] != "mithril_ring" {
		t.Fatalf("equipment = %v", result.Equipment)
	}
	if result.AverageUtilityConsumption["health_boost_potion"] != 1 {
		t.Fatalf("consumption = %v", result.AverageUtilityConsumption)
	}
}

func TestFindSoloChoosesCompetingUtilityOrder(t *testing.T) {
	err := cache.Initialize(config.Storage{Cache: t.TempDir() + "/cache.db"})
	if err != nil {
		t.Fatal(err)
	}
	ResetSimulationCache()
	character := schemas.CharacterSchema{Level: 40}
	monster := schemas.MonsterSchema{
		Code:       "use_utilities",
		Level:      40,
		Hp:         300,
		AttackFire: 200,
	}
	available := map[string]int{
		"mithril_sword":          1,
		"small_health_potion":    1,
		"enhanced_health_potion": 1,
	}
	worse := map[string]string{
		"weapon":   "mithril_sword",
		"utility1": "small_health_potion",
		"utility2": "enhanced_health_potion",
	}
	better := map[string]string{
		"weapon":   "mithril_sword",
		"utility1": "enhanced_health_potion",
		"utility2": "small_health_potion",
	}
	worseScore := (&soloSearch{}).evaluateSimulationLoadoutIterations(character, monster, worse, finalSimulationIterations)
	betterScore := (&soloSearch{}).evaluateSimulationLoadoutIterations(character, monster, better, finalSimulationIterations)
	if worseScore.Winrate != 0 || betterScore.Winrate != 100 {
		t.Fatalf("expected different winrates: %v and %v", worseScore.Winrate, betterScore.Winrate)
	}
	result, err := FindFightWithAvailable(character, monster, available, FightOptions{
		Use: []string{"small_health_potion", "enhanced_health_potion"},
	})
	if err != nil {
		t.Fatal(err)
	}
	reversed, err := FindFightWithAvailable(character, monster, available, FightOptions{
		Use: []string{"enhanced_health_potion", "small_health_potion"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, outcome := range []Result{result, reversed} {
		if outcome.Equipment["utility1"] != "enhanced_health_potion" || outcome.Equipment["utility2"] != "small_health_potion" || outcome.Winrate != 100 {
			t.Fatalf("did not select the better utility order: %+v", outcome)
		}
	}
}

func TestUsePlansTryBothCompetingUtilityOrders(t *testing.T) {
	characters := []schemas.CharacterSchema{{Level: 40}}
	options := FightOptions{
		Use: []string{"small_health_potion", "health_potion"},
	}
	requirements, err := parseUseRequirements(characters, options)
	if err != nil {
		t.Fatal(err)
	}
	plans, err := usePlans(characters, options, map[string]int{
		"small_health_potion": 1,
		"health_potion":       1,
	}, requirements)
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 2 || plans[0][0]["utility1"] == plans[1][0]["utility1"] {
		t.Fatalf("expected both orders: %v", plans)
	}
}

func TestParseUseRequirements(t *testing.T) {
	characters := []schemas.CharacterSchema{{Level: 40}, {Level: 35}}
	requirements, err := parseUseRequirements(characters, FightOptions{
		Use: []string{"health_boost_potion", "mithril_ring=2", "mithril_ring"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(requirements) != 3 {
		t.Fatalf("requirements = %+v", requirements)
	}
	if len(requirements[0].slots) != 2 || !requirements[0].eligible[0] || requirements[0].eligible[1] {
		t.Fatalf("utility requirement = %+v", requirements[0])
	}
	if len(requirements[1].slots) != 2 || *requirements[1].quantity != 2 {
		t.Fatalf("first ring requirement = %+v", requirements[1])
	}
	if len(requirements[2].slots) != 2 || requirements[2].quantity != nil {
		t.Fatalf("requirements = %+v", requirements)
	}
}

func TestFindTeamUsesRequiredSlots(t *testing.T) {
	original := account.BankItems
	t.Cleanup(func() { account.BankItems = original })
	account.BankItems = func() ([]schemas.SimpleItemSchema, error) {
		return []schemas.SimpleItemSchema{{Code: "mithril_sword", Quantity: 2}}, nil
	}
	characters := []schemas.CharacterSchema{{Level: 40}, {Level: 40}}
	monster := schemas.MonsterSchema{
		Code:  "test",
		Type:  "boss",
		Level: 1,
		Hp:    10,
	}
	result, err := FindTeam(characters, monster, FightOptions{
		Use:  []string{"mithril_ring=2", "health_boost_potion"},
		With: []string{"health_boost_potion"},
	})
	if err != nil {
		t.Fatal(err)
	}
	rings := 0
	for _, member := range result.Characters {
		if member.Equipment["ring1"] == "mithril_ring" {
			rings++
		}
		if member.Equipment["utility1"] != "health_boost_potion" {
			t.Fatalf("required utility missing: %+v", result.Characters)
		}
	}
	if rings != 2 {
		t.Fatalf("required rings = %d", rings)
	}
}

func TestFindTeamSortsRequiredEquivalentSlots(t *testing.T) {
	original := account.BankItems
	t.Cleanup(func() { account.BankItems = original })
	account.BankItems = func() ([]schemas.SimpleItemSchema, error) {
		return []schemas.SimpleItemSchema{
			{Code: "mithril_sword", Quantity: 1},
			{Code: "mithril_ring", Quantity: 1},
			{Code: "life_crystal", Quantity: 1},
			{Code: "health_boost_potion", Quantity: 1},
		}, nil
	}
	characters := []schemas.CharacterSchema{{Level: 40}}
	monster := schemas.MonsterSchema{
		Code:  "test",
		Type:  "boss",
		Level: 1,
		Hp:    10,
	}
	result, err := FindTeam(characters, monster, FightOptions{
		Use: []string{"mithril_ring", "life_crystal", "health_boost_potion"},
	})
	if err != nil {
		t.Fatal(err)
	}
	equipment := result.Characters[0].Equipment
	if equipment["ring1"] != "mithril_ring" || equipment["artifact1"] != "life_crystal" {
		t.Fatalf("equivalent slots were not sorted: %v", equipment)
	}
	if equipment["utility1"] != "health_boost_potion" {
		t.Fatalf("utility was not sorted: %v", equipment)
	}
}

func TestParseUseRejectsInvalidOptions(t *testing.T) {
	characters := []schemas.CharacterSchema{{Level: 40}, {Level: 35}}
	cases := []FightOptions{
		{Use: []string{"mithril_ring@1"}},
		{Use: []string{"mithril_sword@1"}},
		{Use: []string{"health_boost_potion=1"}},
		{Use: []string{"mithril_ring=1", "mithril_ring=1"}},
		{Use: []string{"ring_of_the_adept=7"}},
		{Use: []string{"mithril_ring"}, Without: []string{"mithril_ring"}},
		{Use: []string{"health_boost_potion@3"}},
	}
	for _, options := range cases {
		_, err := parseUseRequirements(characters, options)
		if err == nil {
			t.Errorf("expected error for %+v", options)
		}
	}
}

func TestUseRequiresEligibleAndAvailableItems(t *testing.T) {
	characters := []schemas.CharacterSchema{{Level: 35}, {Level: 35}}
	options := FightOptions{Use: []string{"health_boost_potion"}}
	_, err := parseUseRequirements(characters, options)
	if err == nil {
		t.Fatal("expected error when no character is eligible")
	}
	options.Use = []string{"iron_ring"}
	requirements, err := parseUseRequirements(characters, options)
	if err != nil {
		t.Fatal(err)
	}
	_, err = usePlans(characters, options, map[string]int{}, requirements)
	if err == nil {
		t.Fatal("expected error for missing stock")
	}
}

func TestUsePlansFillAvailableCopies(t *testing.T) {
	characters := []schemas.CharacterSchema{
		{Level: 40},
		{Level: 40},
		{Level: 40},
	}
	options := FightOptions{Use: []string{"mithril_ring=6", "mithril_ring"}}
	requirements, err := parseUseRequirements(characters, options)
	if err != nil {
		t.Fatal(err)
	}
	plans, err := usePlans(characters, options, map[string]int{}, requirements)
	if err != nil {
		t.Fatal(err)
	}
	for _, plan := range plans {
		first, second := 0, 0
		for _, member := range plan {
			if member["ring1"] == "mithril_ring" {
				first++
			}
			if member["ring2"] == "mithril_ring" {
				second++
			}
		}
		if first != 3 || second != 3 {
			t.Fatalf("plan = %v", plan)
		}
	}
}

func TestUsePlansRejectPartialSharedStock(t *testing.T) {
	characters := []schemas.CharacterSchema{
		{Level: 40},
		{Level: 40},
		{Level: 40},
	}
	options := FightOptions{Use: []string{"mithril_ring=2"}}
	requirements, err := parseUseRequirements(characters, options)
	if err != nil {
		t.Fatal(err)
	}
	available := map[string]int{"mithril_ring": 8}
	plans, err := usePlans(characters, options, available, requirements)
	if err == nil || available["mithril_ring"] != 2 || len(plans) != 0 {
		t.Fatalf("stock = %v, plans = %v, error = %v", available, plans, err)
	}
}

func TestUsePlansRejectInsufficientStock(t *testing.T) {
	characters := []schemas.CharacterSchema{{Level: 40}, {Level: 40}}
	options := FightOptions{Use: []string{"mithril_ring=1", "mithril_ring"}}
	requirements, err := parseUseRequirements(characters, options)
	if err != nil {
		t.Fatal(err)
	}
	_, err = usePlans(characters, options, map[string]int{}, requirements)
	if err == nil {
		t.Fatal("expected insufficient stock error")
	}
}

func TestUsePlansRejectInsufficientUtilityStock(t *testing.T) {
	characters := []schemas.CharacterSchema{{Level: 40}, {Level: 40}}
	options := FightOptions{Use: []string{"health_boost_potion"}}
	requirements, err := parseUseRequirements(characters, options)
	if err != nil {
		t.Fatal(err)
	}
	_, err = usePlans(characters, options, map[string]int{
		"health_boost_potion": 1,
	}, requirements)
	if err == nil {
		t.Fatal("expected insufficient utility stock error")
	}
}

func TestUsePlansUtilityAppliesToEligibleCharacters(t *testing.T) {
	characters := []schemas.CharacterSchema{{Level: 40}, {Level: 35}}
	options := FightOptions{Use: []string{"health_boost_potion"}}
	requirements, err := parseUseRequirements(characters, options)
	if err != nil {
		t.Fatal(err)
	}
	plans, err := usePlans(characters, options, map[string]int{
		"health_boost_potion": 1,
	}, requirements)
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 2 {
		t.Fatalf("plans = %v", plans)
	}
	for _, plan := range plans {
		if plan[0]["utility1"] != "health_boost_potion" && plan[0]["utility2"] != "health_boost_potion" || len(plan[1]) != 0 {
			t.Fatalf("plan = %v", plan)
		}
	}
}

func TestTargetedUseAddsToGeneralUse(t *testing.T) {
	characters := []schemas.CharacterSchema{{Level: 40}, {Level: 40}}
	options := FightOptions{
		Use:            []string{"iron_ring=3"},
		UseByCharacter: [3][]string{nil, {"iron_ring"}},
	}
	requirements, err := parseUseRequirements(characters, options)
	if err != nil {
		t.Fatal(err)
	}
	plans, err := usePlans(characters, options, map[string]int{}, requirements)
	if err != nil {
		t.Fatal(err)
	}
	for _, plan := range plans {
		if len(plan[0]) != 1 || len(plan[1]) != 2 {
			t.Fatalf("plan = %v", plan)
		}
	}
}

func TestTargetedAndGeneralUseDifferentUtilities(t *testing.T) {
	characters := []schemas.CharacterSchema{{Level: 40}, {Level: 40}}
	options := FightOptions{
		Use:            []string{"health_boost_potion"},
		UseByCharacter: [3][]string{{"health_splash_potion"}},
	}
	requirements, err := parseUseRequirements(characters, options)
	if err != nil {
		t.Fatal(err)
	}
	plans, err := usePlans(characters, options, map[string]int{
		"health_boost_potion":  2,
		"health_splash_potion": 1,
	}, requirements)
	if err != nil {
		t.Fatal(err)
	}
	for _, plan := range plans {
		for _, member := range plan {
			if member["utility1"] != "health_boost_potion" && member["utility2"] != "health_boost_potion" {
				t.Fatalf("plan = %v", plan)
			}
		}
	}
}

func TestTargetedUseRejectsInvalidRequests(t *testing.T) {
	characters := []schemas.CharacterSchema{{Level: 40}, {Level: 35}}
	tests := []FightOptions{
		{
			UseByCharacter: [3][]string{nil, nil, {"iron_ring"}},
		},
		{
			UseByCharacter: [3][]string{nil, {"health_boost_potion"}},
		},
		{
			Use:            []string{"iron_ring=1"},
			UseByCharacter: [3][]string{{"iron_ring=2"}},
		},
		{
			UseByCharacter: [3][]string{{"iron_ring"}},
			Without:        []string{"iron_ring"},
		},
	}
	for _, options := range tests {
		_, err := parseUseRequirements(characters, options)
		if err == nil {
			t.Errorf("expected error for %+v", options)
		}
	}
}

func TestTargetedUseRejectsStockAndSlotConflicts(t *testing.T) {
	characters := []schemas.CharacterSchema{{Level: 40}, {Level: 40}}
	tests := []FightOptions{
		{
			UseByCharacter: [3][]string{{"iron_ring=1"}, {"iron_ring"}},
		},
		{
			UseByCharacter: [3][]string{
				{"iron_ring=1", "copper_ring=1", "mithril_ring=1"},
			},
		},
		{
			Use:            []string{"iron_ring=2"},
			UseByCharacter: [3][]string{{"copper_ring=1", "mithril_ring=1"}},
		},
	}
	for _, options := range tests {
		requirements, err := parseUseRequirements(characters, options)
		if err != nil {
			t.Fatal(err)
		}
		_, err = usePlans(characters, options, map[string]int{}, requirements)
		if err == nil {
			t.Errorf("expected conflict for %+v", options)
		}
	}
}

func TestFindTeamUsesDifferentTargetedUtilities(t *testing.T) {
	original := account.BankItems
	t.Cleanup(func() { account.BankItems = original })
	account.BankItems = func() ([]schemas.SimpleItemSchema, error) { return nil, nil }
	characters := []schemas.CharacterSchema{
		{Level: 40},
		{Level: 35},
		{Level: 35},
	}
	monster := schemas.MonsterSchema{
		Code:  "targeted_use",
		Type:  "boss",
		Level: 1,
		Hp:    10,
	}
	options := FightOptions{
		With: []string{
			"health_boost_potion",
			"health_splash_potion",
			"health_potion",
		},
		UseByCharacter: [3][]string{
			{"health_boost_potion"},
			{"health_splash_potion"},
			{"health_potion"},
		},
	}
	result, err := FindTeam(characters, monster, options)
	if err != nil {
		t.Fatal(err)
	}
	for i, code := range []string{
		"health_boost_potion",
		"health_splash_potion",
		"health_potion",
	} {
		if result.Characters[i].Equipment["utility1"] != code {
			t.Fatalf("character %d utilities = %v", i+1, result.Characters[i].Equipment)
		}
	}
}
