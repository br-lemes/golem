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
		Use: []string{"health_boost_potion@2", "mithril_ring@2=1"},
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

func TestFindSoloKeepsCompetingUtilityOrder(t *testing.T) {
	err := cache.Initialize(config.Storage{Cache: t.TempDir() + "/cache.db"})
	if err != nil {
		t.Fatal(err)
	}
	ResetSimulationCache()
	character := schemas.CharacterSchema{Level: 40}
	monster := schemas.MonsterSchema{Code: "use_utilities", Level: 1, Hp: 10}
	available := map[string]int{
		"mithril_sword":       1,
		"small_health_potion": 1,
		"health_potion":       1,
	}
	result, err := FindFightWithAvailable(character, monster, available, FightOptions{
		Use: []string{"small_health_potion@1", "health_potion@2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Equipment["utility1"] != "small_health_potion" || result.Equipment["utility2"] != "health_potion" {
		t.Fatalf("competing utilities changed order: %v", result.Equipment)
	}
}

func TestParseUseRequirements(t *testing.T) {
	characters := []schemas.CharacterSchema{{Level: 40}, {Level: 35}}
	requirements, err := parseUseRequirements(characters, FightOptions{
		Use: []string{
			"health_boost_potion@1",
			"mithril_ring@1=2",
			"mithril_ring@2",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(requirements) != 3 {
		t.Fatalf("requirements = %+v", requirements)
	}
	if requirements[0].slot != "utility1" || !requirements[0].eligible[0] || requirements[0].eligible[1] {
		t.Fatalf("utility requirement = %+v", requirements[0])
	}
	if requirements[1].slot != "ring1" || *requirements[1].quantity != 2 {
		t.Fatalf("first ring requirement = %+v", requirements[1])
	}
	if requirements[2].slot != "ring2" || requirements[2].quantity != nil {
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
		Use:  []string{"mithril_ring@1=1", "health_boost_potion@1"},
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
	if rings != 1 {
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
		Use: []string{
			"mithril_ring@2",
			"life_crystal@3",
			"health_boost_potion@2",
		},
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
		{Use: []string{"mithril_ring"}},
		{Use: []string{"mithril_sword@1"}},
		{Use: []string{"health_boost_potion@1=1"}},
		{Use: []string{"mithril_ring@1=1", "mithril_ring@2=1"}},
		{Use: []string{"ring_of_the_adept@1=7"}},
		{Use: []string{"mithril_ring@1"}, Without: []string{"mithril_ring"}},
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
	options := FightOptions{Use: []string{"health_boost_potion@1"}}
	_, err := parseUseRequirements(characters, options)
	if err == nil {
		t.Fatal("expected error when no character is eligible")
	}
	options.Use = []string{"iron_ring@1"}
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
	options := FightOptions{Use: []string{"mithril_ring@1=3", "mithril_ring@2"}}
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
		if first == 0 || second == 0 || first+second != 3 {
			t.Fatalf("plan = %v", plan)
		}
	}
}

func TestUsePlansDistributeSharedStock(t *testing.T) {
	characters := []schemas.CharacterSchema{
		{Level: 40},
		{Level: 40},
		{Level: 40},
	}
	options := FightOptions{Use: []string{"mithril_ring@1=2", "mithril_ring@2"}}
	requirements, err := parseUseRequirements(characters, options)
	if err != nil {
		t.Fatal(err)
	}
	available := map[string]int{"mithril_ring": 8}
	plans, err := usePlans(characters, options, available, requirements)
	if err != nil {
		t.Fatal(err)
	}
	if available["mithril_ring"] != 2 || len(plans) != 9 {
		t.Fatalf("stock = %v, plans = %v", available, plans)
	}
	for _, plan := range plans {
		first, second := 0, 0
		for _, loadout := range plan {
			if loadout["ring1"] == "mithril_ring" {
				first++
			}
			if loadout["ring2"] == "mithril_ring" {
				second++
			}
		}
		if first != 1 || second != 1 {
			t.Fatalf("plan = %v", plan)
		}
	}
}

func TestUsePlansRejectInsufficientStock(t *testing.T) {
	characters := []schemas.CharacterSchema{{Level: 40}, {Level: 40}}
	options := FightOptions{Use: []string{"mithril_ring@1=1", "mithril_ring@2"}}
	requirements, err := parseUseRequirements(characters, options)
	if err != nil {
		t.Fatal(err)
	}
	_, err = usePlans(characters, options, map[string]int{}, requirements)
	if err == nil {
		t.Fatal("expected insufficient stock error")
	}
}

func TestUsePlansUtilityAppliesToEligibleCharacters(t *testing.T) {
	characters := []schemas.CharacterSchema{{Level: 40}, {Level: 35}}
	options := FightOptions{Use: []string{"health_boost_potion@1"}}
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
	if len(plans) != 1 || plans[0][0]["utility1"] != "health_boost_potion" || plans[0][1]["utility1"] != "" {
		t.Fatalf("plans = %v", plans)
	}
}

func TestTargetedUseReservesStockBeforeGeneralUse(t *testing.T) {
	characters := []schemas.CharacterSchema{{Level: 40}, {Level: 40}}
	options := FightOptions{
		Use:            []string{"iron_ring@1=1"},
		UseByCharacter: [3][]string{nil, {"iron_ring@1"}},
	}
	requirements, err := parseUseRequirements(characters, options)
	if err != nil {
		t.Fatal(err)
	}
	plans, err := usePlans(characters, options, map[string]int{}, requirements)
	if err != nil {
		t.Fatal(err)
	}
	if len(plans) != 1 || plans[0][0]["ring1"] != "" || plans[0][1]["ring1"] != "iron_ring" {
		t.Fatalf("plans = %v", plans)
	}
}

func TestTargetedAndGeneralUseShareUtilitySlot(t *testing.T) {
	characters := []schemas.CharacterSchema{{Level: 40}, {Level: 40}}
	options := FightOptions{
		Use:            []string{"health_boost_potion@1"},
		UseByCharacter: [3][]string{{"health_boost_potion@1"}},
	}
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
	for _, plan := range plans {
		for _, member := range plan {
			if member["utility1"] != "health_boost_potion" {
				t.Fatalf("plan = %v", plan)
			}
		}
	}
}

func TestTargetedUseRejectsInvalidRequests(t *testing.T) {
	characters := []schemas.CharacterSchema{{Level: 40}, {Level: 35}}
	tests := []FightOptions{
		{
			UseByCharacter: [3][]string{nil, nil, {"iron_ring@1"}},
		},
		{
			UseByCharacter: [3][]string{nil, {"health_boost_potion@1"}},
		},
		{
			Use:            []string{"iron_ring@1=1"},
			UseByCharacter: [3][]string{{"iron_ring@1=2"}},
		},
		{
			UseByCharacter: [3][]string{{"iron_ring@1"}},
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
			UseByCharacter: [3][]string{{"iron_ring@1=1"}, {"iron_ring@1"}},
		},
		{
			UseByCharacter: [3][]string{{"iron_ring@1=1", "copper_ring@1=1"}},
		},
		{
			Use:            []string{"iron_ring@1=2"},
			UseByCharacter: [3][]string{{"copper_ring@1=1"}},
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
			{"health_boost_potion@1"},
			{"health_splash_potion@1"},
			{"health_potion@1"},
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
