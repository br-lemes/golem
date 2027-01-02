package combat

import (
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"github.com/br-lemes/golem/pkg/fight/group"
	"github.com/br-lemes/golem/pkg/schemas"
)

func TestAnalyzeUtilityRequirementsBoost(t *testing.T) {
	characters := []schemas.CharacterSchema{{Name: "hero", Level: 40}}
	loadouts := []map[string]string{{
		"weapon":   "iron_sword",
		"utility1": "health_boost_potion",
	}}
	monster := schemas.MonsterSchema{Code: "boost_test", Level: 1, Hp: 10}
	result, err := AnalyzeUtilityRequirements(characters, loadouts, monster, [][2]int{
		{1, 100},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Maximum[0] != [2]int{1, 0} {
		t.Fatalf("maximum consumption = %v", result.Maximum)
	}
}

func TestAnalyzeUtilityRequirementsForTeam(t *testing.T) {
	characters := []schemas.CharacterSchema{
		{Name: "one", Level: 40},
		{Name: "two", Level: 40},
	}
	loadouts := []map[string]string{
		{"weapon": "iron_sword", "utility1": "health_boost_potion"},
		{"weapon": "iron_sword", "utility1": "health_boost_potion"},
	}
	monster := schemas.MonsterSchema{
		Code:  "team_boost",
		Type:  "boss",
		Level: 1,
		Hp:    100,
	}
	result, err := AnalyzeUtilityRequirements(characters, loadouts, monster, [][2]int{
		{37, 100},
		{38, 100},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(result.Maximum, [][2]int{{1, 0}, {1, 0}}) {
		t.Fatalf("maximum consumption = %v", result.Maximum)
	}
}

func TestLimitedBoostMatchesFullStack(t *testing.T) {
	slots := map[string]string{
		"weapon":   "iron_sword",
		"utility1": "health_boost_potion",
	}
	full := simulationFighter(40, slots)
	limited := full
	limited.Utilities = append([]group.Utility(nil), full.Utilities...)
	limited.UtilityQuantities[0] = 1
	for i := range limited.Utilities {
		if limited.Utilities[i].Slot == 0 {
			limited.Utilities[i].Quantity = 1
		}
	}
	monster := group.MonsterFromSchema(schemas.MonsterSchema{
		Code:       "limited_boost",
		Level:      40,
		Hp:         500,
		AttackFire: 50,
	})
	options := group.SimulationOptions{
		Iterations: 50,
		RNG:        rand.New(rand.NewSource(1)).Float64,
		SkipLogs:   true,
	}
	want := group.SimulateMany([]group.Fighter{full}, monster, options)
	options.RNG = rand.New(rand.NewSource(1)).Float64
	got := group.SimulateMany([]group.Fighter{limited}, monster, options)
	for i := range want.Results {
		want.Results[i].UtilityQuantities[0][0] = 100 - want.Results[i].UtilityQuantities[0][0]
		got.Results[i].UtilityQuantities[0][0] = 1 - got.Results[i].UtilityQuantities[0][0]
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("limited boost simulation differs from the full stack")
	}
}

func TestObservedHealingLimitMatchesFullStack(t *testing.T) {
	slots := map[string]string{
		"weapon":   "iron_sword",
		"utility1": "health_potion",
	}
	full := simulationFighter(40, slots)
	monster := group.MonsterFromSchema(schemas.MonsterSchema{
		Code:       "limited_healing",
		Level:      40,
		Hp:         10000,
		AttackFire: 100,
	})
	options := group.SimulationOptions{
		Iterations: 50,
		RNG:        rand.New(rand.NewSource(1)).Float64,
		SkipLogs:   true,
	}
	want := group.SimulateMany([]group.Fighter{full}, monster, options)
	maximum := 0
	for _, result := range want.Results {
		maximum = max(maximum, 100-result.UtilityQuantities[0][0])
	}
	if maximum < 2 || maximum >= 100 {
		t.Fatalf("unexpected maximum consumption: %d", maximum)
	}
	limited := full
	limited.Utilities = append([]group.Utility(nil), full.Utilities...)
	limited.UtilityQuantities[0] = maximum
	for i := range limited.Utilities {
		if limited.Utilities[i].Slot == 0 {
			limited.Utilities[i].Quantity = maximum
		}
	}
	options.RNG = rand.New(rand.NewSource(1)).Float64
	got := group.SimulateMany([]group.Fighter{limited}, monster, options)
	for i := range want.Results {
		want.Results[i].UtilityQuantities[0][0] = 100 - want.Results[i].UtilityQuantities[0][0]
		got.Results[i].UtilityQuantities[0][0] = maximum - got.Results[i].UtilityQuantities[0][0]
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatal("observed healing limit changes the simulated fights")
	}
}

func TestAnalyzeUtilityRequirementsRejectsInsufficientLimit(t *testing.T) {
	characters := []schemas.CharacterSchema{{Name: "hero", Level: 40}}
	loadouts := []map[string]string{{
		"weapon":   "iron_sword",
		"utility1": "health_potion",
	}}
	monster := schemas.MonsterSchema{
		Code:       "long_fight",
		Level:      40,
		Hp:         10000,
		AttackFire: 100,
	}
	_, err := AnalyzeUtilityRequirements(characters, loadouts, monster, [][2]int{
		{1, 100},
	})
	if err == nil || !strings.Contains(err.Error(), "exceeding limit") {
		t.Fatalf("expected insufficient limit error, got %v", err)
	}
}

func TestAnalyzeUtilityRequirementsRejectsInvalidTeam(t *testing.T) {
	_, err := AnalyzeUtilityRequirements(nil, nil, schemas.MonsterSchema{}, nil)
	if err == nil {
		t.Fatal("expected invalid team error")
	}
}
