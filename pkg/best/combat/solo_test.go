package combat

import (
	"encoding/json"
	"errors"
	"maps"
	"math/rand"
	"reflect"
	"slices"
	"testing"

	"github.com/br-lemes/golem/pkg/account"
	"github.com/br-lemes/golem/pkg/cache"
	"github.com/br-lemes/golem/pkg/catalog"
	"github.com/br-lemes/golem/pkg/config"
	groupfight "github.com/br-lemes/golem/pkg/fight/group"
	"github.com/br-lemes/golem/pkg/schemas"
)

func TestSortEquivalentSlots(t *testing.T) {
	slots := map[string]string{
		"ring1":     "z_ring",
		"ring2":     "a_ring",
		"artifact1": "",
		"artifact2": "z_artifact",
		"artifact3": "a_artifact",
		"utility1":  "z_potion",
		"utility2":  "a_potion",
	}
	sortEquivalentSlots(slots)
	want := map[string]string{
		"ring1":     "a_ring",
		"ring2":     "z_ring",
		"artifact1": "a_artifact",
		"artifact2": "z_artifact",
		"artifact3": "",
		"utility1":  "z_potion",
		"utility2":  "a_potion",
	}
	if !reflect.DeepEqual(slots, want) {
		t.Fatalf("sorted slots = %v, want %v", slots, want)
	}
}

func TestSimulationLoadoutKeyEquivalentSlots(t *testing.T) {
	first := map[string]string{
		"weapon":    "mithril_sword",
		"ring1":     "mithril_ring",
		"ring2":     "gold_ring",
		"artifact1": "altar_totem",
		"artifact3": "life_crystal",
		"utility1":  "health_potion",
		"utility2":  "small_health_potion",
	}
	second := maps.Clone(first)
	second["ring1"], second["ring2"] = second["ring2"], second["ring1"]
	second["artifact1"], second["artifact2"], second["artifact3"] = "", second["artifact3"], second["artifact1"]
	original := maps.Clone(second)
	key := simulationLoadoutKey(first)
	got := simulationLoadoutKey(second)
	if got != key {
		t.Fatalf("equivalent loadouts have different keys: %q != %q", key, got)
	}
	if !reflect.DeepEqual(second, original) {
		t.Fatalf("key generation changed loadout: %v", second)
	}
	second["utility1"], second["utility2"] = second["utility2"], second["utility1"]
	if simulationLoadoutKey(second) == key {
		t.Fatal("utility order must remain part of the key")
	}
	second = maps.Clone(first)
	second["ring2"] = "mithril_ring"
	if simulationLoadoutKey(second) == key {
		t.Fatal("different ring quantities must have different keys")
	}
	second = maps.Clone(first)
	second["artifact1"] = ""
	if simulationLoadoutKey(second) == key {
		t.Fatal("different artifacts must have different keys")
	}
	if len(uniqueSimulationLoadouts([]map[string]string{first, original})) != 1 {
		t.Fatal("equivalent finalists must be deduplicated")
	}
}

func TestSimulationLoadoutKeyInterchangeableUtilities(t *testing.T) {
	first := map[string]string{
		"weapon":   "mithril_sword",
		"utility1": "health_potion",
		"utility2": "diabolic_elixir",
	}
	second := maps.Clone(first)
	second["utility1"], second["utility2"] = second["utility2"], second["utility1"]
	if simulationLoadoutKey(first) != simulationLoadoutKey(second) {
		t.Fatal("independent utilities must share a cache key")
	}
	if len(uniqueSimulationLoadouts([]map[string]string{first, second})) != 1 {
		t.Fatal("independent utilities must produce one finalist")
	}
	sortEquivalentUtilities(first)
	if first["utility1"] != "diabolic_elixir" || first["utility2"] != "health_potion" {
		t.Fatalf("independent utilities were not sorted: %v", first)
	}
	first["utility1"], first["utility2"] = "small_health_potion", "health_potion"
	second = maps.Clone(first)
	second["utility1"], second["utility2"] = second["utility2"], second["utility1"]
	if simulationLoadoutKey(first) == simulationLoadoutKey(second) {
		t.Fatal("competing utilities must keep distinct cache keys")
	}
	sortEquivalentUtilities(first)
	if first["utility1"] != "small_health_potion" {
		t.Fatalf("competing utilities were reordered: %v", first)
	}
	first = map[string]string{"utility2": "health_potion"}
	second = map[string]string{"utility1": "health_potion"}
	if simulationLoadoutKey(first) != simulationLoadoutKey(second) {
		t.Fatal("a single utility must be independent of its slot")
	}
	first = map[string]string{"utility2": "unknown"}
	sortEquivalentUtilities(first)
	if first["utility2"] != "unknown" {
		t.Fatalf("unknown utility was reordered: %v", first)
	}
}

func TestSimulationCacheSharesEquivalentLoadouts(t *testing.T) {
	err := cache.Initialize(config.Storage{Cache: t.TempDir() + "/cache.db"})
	if err != nil {
		t.Fatal(err)
	}
	ResetSimulationCache()
	character := schemas.CharacterSchema{Level: 40}
	monster := schemas.MonsterSchema{Code: "order_cache", Level: 1, Hp: 10}
	first := map[string]string{
		"weapon":    "mithril_sword",
		"ring1":     "mithril_ring",
		"artifact1": "altar_totem",
		"artifact2": "life_crystal",
		"utility1":  "health_potion",
		"utility2":  "diabolic_elixir",
	}
	second := maps.Clone(first)
	second["ring1"], second["ring2"] = "", second["ring1"]
	second["artifact1"], second["artifact2"] = second["artifact2"], second["artifact1"]
	second["utility1"], second["utility2"] = second["utility2"], second["utility1"]
	fresh := (&soloSearch{}).evaluateSimulationLoadoutIterations(character, monster, first, 10)
	memory := (&soloSearch{}).evaluateSimulationLoadoutIterations(character, monster, second, 10)
	setSimulationContext(&fresh, character, monster, first)
	setSimulationContext(&memory, character, monster, second)
	if len(processSimulationCache) != 1 || !reflect.DeepEqual(fresh, memory) {
		t.Fatalf("memory cache mismatch: fresh=%+v memory=%+v", fresh, memory)
	}
	ResetSimulationCache()
	persisted := (&soloSearch{}).evaluateSimulationLoadoutIterations(character, monster, second, 10)
	setSimulationContext(&persisted, character, monster, second)
	if !reflect.DeepEqual(fresh, persisted) {
		t.Fatalf("persistent cache mismatch: fresh=%+v persisted=%+v", fresh, persisted)
	}
	scoreKey := soloScoreCacheKey(character, monster, first, 10)
	stored, found := cache.GetCombatSimulation("solo-score:"+scoreKey, simulationCacheVersion)
	if !found || len(stored.Score) == 0 {
		t.Fatal("solo score was not saved in the group simulation table")
	}
	_, found = cache.GetFightSimulation(scoreKey, simulationCacheVersion)
	if found {
		t.Fatal("best combat must not save scores in the best fight table")
	}
	var score cachedSoloScore
	if !decodeSimulationData(stored.Score, &score) {
		t.Fatal("could not decode solo score")
	}
	score.Result.AverageFinalHP++
	stored.Score, found = encodeSimulationData(score)
	if !found {
		t.Fatal("could not encode solo score")
	}
	cache.SaveCombatSimulation(stored)
	ResetSimulationCache()
	persisted = (&soloSearch{}).evaluateSimulationLoadoutIterations(character, monster, second, 10)
	if persisted.AverageFinalHP != score.Result.AverageFinalHP {
		t.Fatal("equivalent loadout did not reuse the persisted score")
	}
	score.Result.Winrate = -1
	stored.Score, found = encodeSimulationData(score)
	if !found {
		t.Fatal("could not encode invalid solo score")
	}
	cache.SaveCombatSimulation(stored)
	ResetSimulationCache()
	persisted = (&soloSearch{}).evaluateSimulationLoadoutIterations(character, monster, second, 10)
	setSimulationContext(&persisted, character, monster, second)
	if !reflect.DeepEqual(fresh, persisted) {
		t.Fatal("invalid solo score was not recalculated")
	}
}

func TestCachedSoloScoreRejectsInconsistentWinrate(t *testing.T) {
	score := cachedSoloScore{
		Result: cachedSimulationResult{Winrate: 40},
		Wins:   2,
		Fights: 5,
	}
	if !validCachedSoloScore(score, 5) {
		t.Fatal("valid score was rejected")
	}
	score.Result.Winrate = 100
	if validCachedSoloScore(score, 5) {
		t.Fatal("inconsistent winrate was accepted")
	}
}

func TestSoloConsumptionMatchesDirectSimulation(t *testing.T) {
	character := schemas.CharacterSchema{Level: 40}
	monster := schemas.MonsterSchema{Code: "solo_consumption", Level: 1, Hp: 10}
	slots := map[string]string{
		"weapon":   "mithril_sword",
		"utility1": "health_potion",
	}
	fighter := simulationFighter(character.Level, slots)
	summary := simulateGroup([]groupfight.Fighter{fighter}, groupfight.MonsterFromSchema(monster), finalSimulationIterations, 1, false)
	metrics := groupfight.PerCharacterMetrics([]groupfight.Fighter{fighter}, summary.Results)
	want := metrics[0].AverageConsumption[0]
	got := (&soloSearch{}).simulationUtilityConsumption(character.Level, slots, monster)
	if got["health_potion"] != want {
		t.Fatalf("consumption = %v, want %v", got, want)
	}
}

func TestSoloConsumptionReusesPersistentAggregate(t *testing.T) {
	err := cache.Initialize(config.Storage{Cache: t.TempDir() + "/cache.db"})
	if err != nil {
		t.Fatal(err)
	}
	ResetSimulationCache()
	character := schemas.CharacterSchema{Level: 40}
	monster := schemas.MonsterSchema{
		Code:  "consumption_cache",
		Level: 1,
		Hp:    10,
	}
	slots := map[string]string{
		"weapon":   "iron_sword",
		"utility1": "health_potion",
	}
	search := &soloSearch{}
	search.evaluateSimulationLoadoutIterations(character, monster, slots, finalSimulationIterations)
	key := soloScoreCacheKey(character, monster, slots, finalSimulationIterations)
	stored, found := cache.GetCombatSimulation("solo-score:"+key, simulationCacheVersion)
	if !found {
		t.Fatal("score not persisted")
	}
	var score cachedSoloScore
	if !decodeSimulationData(stored.Score, &score) {
		t.Fatal("could not decode score")
	}
	score.Result.Consumption["health_potion"] = 7
	stored.Score, found = encodeSimulationData(score)
	if !found {
		t.Fatal("could not encode score")
	}
	cache.SaveCombatSimulation(stored)
	ResetSimulationCache()
	got := search.simulationUtilityConsumption(character.Level, slots, monster)
	if got["health_potion"] != 7 {
		t.Fatalf("persistent consumption not reused: %v", got)
	}
}

func TestNormalizeLoadoutSlots(t *testing.T) {
	equipment := map[string]string{
		"weapon":   "mithril_sword",
		"utility2": "health_potion",
	}
	normalizeLoadoutSlots(equipment)
	if equipment["weapon"] != "mithril_sword" {
		t.Fatalf("weapon = %q", equipment["weapon"])
	}
	for _, slot := range append(slices.Clone(simulationBestSlots), simulationBestUtilitySlots...) {
		_, ok := equipment[slot]
		if !ok {
			t.Fatalf("missing slot %s", slot)
		}
	}
	if equipment["utility1"] != "" || equipment["utility2"] != "health_potion" {
		t.Fatalf("utilities = %v", equipment)
	}
	data, err := json.Marshal(Result{Equipment: equipment})
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]json.RawMessage
	err = json.Unmarshal(data, &decoded)
	if err != nil {
		t.Fatal(err)
	}
	var slots map[string]string
	err = json.Unmarshal(decoded["equipment"], &slots)
	if err != nil {
		t.Fatal(err)
	}
	_, ok := slots["utility1"]
	if !ok || slots["utility2"] != "health_potion" {
		t.Fatalf("serialized equipment = %s", decoded["equipment"])
	}
	_, ok = decoded["utilities"]
	if ok {
		t.Fatal("utilities must not be serialized separately")
	}
}

func TestFindFightByNameUsesAccount(t *testing.T) {
	originalCharacters, originalBank := account.Characters, account.BankItems
	t.Cleanup(func() { account.Characters, account.BankItems = originalCharacters, originalBank })
	err := cache.Initialize(config.Storage{Cache: t.TempDir() + "/cache.db"})
	if err != nil {
		t.Fatal(err)
	}
	ResetSimulationCache()
	account.Characters = func() ([]schemas.CharacterSchema, error) {
		return []schemas.CharacterSchema{
			{Name: "Alice", Level: 40, WeaponSlot: "mithril_sword"},
			{Name: "alice", Level: 40, WeaponSlot: "iron_sword"},
		}, nil
	}
	account.BankItems = func() ([]schemas.SimpleItemSchema, error) {
		return nil, nil
	}
	monster, ok := catalog.Monsters.Get("chicken")
	if !ok {
		t.Fatal("chicken not found")
	}
	result, err := FindFightByName("Alice", *monster, FightOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Equipment["weapon"] != "mithril_sword" {
		t.Fatalf("equipment = %v", result.Equipment)
	}
	result, err = FindFightByName("alice", *monster, FightOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if result.Equipment["weapon"] != "iron_sword" {
		t.Fatalf("equipment = %v", result.Equipment)
	}
	_, err = FindFightByName("ALICE", *monster, FightOptions{})
	if err == nil {
		t.Fatal("expected error for different capitalization")
	}
	_, err = FindFightByName("other", *monster, FightOptions{})
	if err == nil {
		t.Fatal("expected error for character outside the account")
	}
}

func TestFindFightAccountErrors(t *testing.T) {
	originalCharacters, originalBank := account.Characters, account.BankItems
	t.Cleanup(func() { account.Characters, account.BankItems = originalCharacters, originalBank })
	failure := errors.New("account unavailable")
	account.Characters = func() ([]schemas.CharacterSchema, error) { return nil, failure }
	_, err := FindFightByName("Alice", schemas.MonsterSchema{}, FightOptions{})
	if !errors.Is(err, failure) {
		t.Fatalf("character error = %v", err)
	}
	account.BankItems = func() ([]schemas.SimpleItemSchema, error) { return nil, failure }
	_, err = FindFightAtLevel(40, schemas.MonsterSchema{}, FightOptions{})
	if !errors.Is(err, failure) {
		t.Fatalf("bank error = %v", err)
	}
}

func TestSimulationFighterPreservesUtilitySlots(t *testing.T) {
	fighter := simulationFighter(40, map[string]string{
		"weapon":   "mithril_sword",
		"utility1": "health_boost_potion",
		"utility2": "health_potion",
	})
	if fighter.UtilityCodes != ([2]string{
		"health_boost_potion",
		"health_potion",
	}) {
		t.Fatalf("utility codes = %v", fighter.UtilityCodes)
	}
	if fighter.UtilityQuantities != [2]int{100, 100} || len(fighter.Boosts) == 0 || len(fighter.Utilities) == 0 {
		t.Fatalf("fighter utilities = %+v", fighter)
	}
}

func TestSimulationUtilityConsumption(t *testing.T) {
	monster := schemas.MonsterSchema{Code: "test", Level: 1, Hp: 10}
	slots := map[string]string{
		"weapon":   "mithril_sword",
		"utility1": "health_boost_potion",
		"utility2": "health_potion",
	}
	got := (&soloSearch{}).simulationUtilityConsumption(40, slots, monster)
	if got["health_boost_potion"] != 1 || got["health_potion"] != 0 || len(got) != 2 {
		t.Fatalf("consumption = %v", got)
	}
	if (&soloSearch{}).simulationUtilityConsumption(40, map[string]string{
		"weapon": "mithril_sword",
	}, monster) != nil {
		t.Fatal("expected no consumption without utilities")
	}
}

func TestFindFightReportsForcedUtilityConsumption(t *testing.T) {
	err := cache.Initialize(config.Storage{Cache: t.TempDir() + "/cache.db"})
	if err != nil {
		t.Fatal(err)
	}
	ResetSimulationCache()
	monster, ok := catalog.Monsters.Get("chicken")
	if !ok {
		t.Fatal("chicken not found")
	}
	available := map[string]int{"mithril_sword": 1, "health_boost_potion": 1}
	result, err := FindFightWithAvailable(schemas.CharacterSchema{Level: 40}, *monster, available, FightOptions{
		Use: []string{"health_boost_potion"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.AverageUtilityConsumption["health_boost_potion"] != 1 {
		t.Fatalf("consumption = %v", result.AverageUtilityConsumption)
	}
	if result.Validation != 100 {
		t.Fatalf("validation winrate = %v", result.Validation)
	}
}

func TestSoloProspectingEfficiency(t *testing.T) {
	err := cache.Initialize(config.Storage{Cache: t.TempDir() + "/cache.db"})
	if err != nil {
		t.Fatal(err)
	}
	ResetSimulationCache()
	character := schemas.CharacterSchema{Level: 40, Prospecting: 100}
	monster := schemas.MonsterSchema{Code: "test_prospecting", Level: 1, Hp: 10}
	result := (&soloSearch{}).evaluateSimulationLoadoutIterations(character, monster, map[string]string{
		"weapon": "mithril_sword",
	}, 10)
	if result.CycleCost <= 0 {
		t.Fatalf("cycle = %v", result.CycleCost)
	}
	expected := float32(1.1) / result.CycleCost
	if result.ProspectingEfficiency != expected {
		t.Fatalf("prospecting efficiency = %v, want %v", result.ProspectingEfficiency, expected)
	}
}

func TestBetterSimulationScorePrefersProgressWhenBothLose(t *testing.T) {
	progress := Result{
		Winrate:        0,
		DamageSurplus:  -100,
		AverageFinalHP: 1,
		AverageTurns:   5,
	}
	quickDefeat := Result{
		Winrate:        0,
		DamageSurplus:  -500,
		AverageFinalHP: 1,
		AverageTurns:   1,
	}
	if !betterSimulationScore(progress, quickDefeat) {
		t.Fatal("expected more progress to beat faster defeat")
	}
	if betterSimulationScore(quickDefeat, progress) {
		t.Fatal("faster defeat must not beat more progress")
	}
}

func TestBetterSimulationScoreStillPrioritizesWinsAndCycle(t *testing.T) {
	winner := Result{Winrate: 2, DamageSurplus: -500}
	loser := Result{Winrate: 0, DamageSurplus: 100}
	if !betterSimulationScore(winner, loser) || betterSimulationScore(loser, winner) {
		t.Fatal("winrate must take precedence over progress")
	}
	fast := Result{Winrate: 100, CycleCost: 10, DamageSurplus: 1}
	slow := Result{Winrate: 100, CycleCost: 20, DamageSurplus: 100}
	if !betterSimulationScore(fast, slow) || betterSimulationScore(slow, fast) {
		t.Fatal("cycle must take precedence when both candidates win")
	}
}

func TestAvailableIncludesEquippedUtility(t *testing.T) {
	originalBank := account.BankItems
	t.Cleanup(func() { account.BankItems = originalBank })
	account.BankItems = func() ([]schemas.SimpleItemSchema, error) { return nil, nil }
	character := schemas.CharacterSchema{
		Level:                40,
		WeaponSlot:           "mithril_sword",
		Utility1Slot:         "health_boost_potion",
		Utility1SlotQuantity: 1,
	}
	available, err := partyAvailable([]schemas.CharacterSchema{character})
	if err != nil || available["health_boost_potion"] != 1 {
		t.Fatalf("available = %v, error = %v", available, err)
	}
}

func TestValidateSimulationLoadoutUsesIndependentSeed(t *testing.T) {
	monster := schemas.MonsterSchema{
		Code:           "test",
		Level:          10,
		Hp:             300,
		AttackFire:     25,
		CriticalStrike: 40,
	}
	slots := map[string]string{"weapon": "mithril_sword"}
	fighter := simulationFighter(10, slots)
	expected := groupfight.SimulateMany([]groupfight.Fighter{fighter}, groupfight.MonsterFromSchema(monster), groupfight.SimulationOptions{
		Iterations: validationIterations,
		RNG:        rand.New(rand.NewSource(2)).Float64,
		SkipLogs:   true,
	})
	got := (&soloSearch{}).validateSimulationLoadout(10, slots, monster)
	if got != expected.Winrate {
		t.Fatalf("validation winrate = %v, want %v", got, expected.Winrate)
	}
}

func BenchmarkValidateSimulationLoadout(b *testing.B) {
	monster, ok := catalog.Monsters.Get("owlbear")
	if !ok {
		b.Fatal("owlbear not found")
	}
	slots := map[string]string{
		"weapon":   "sanguine_edge_of_rosen",
		"utility1": "health_boost_potion",
	}
	for b.Loop() {
		(&soloSearch{}).validateSimulationLoadout(40, slots, *monster)
	}
}

func TestEvaluateUsesGroupSimulationAndPersistentCache(t *testing.T) {
	err := cache.Initialize(config.Storage{Cache: t.TempDir() + "/cache.db"})
	if err != nil {
		t.Fatal(err)
	}
	ResetSimulationCache()
	character := schemas.CharacterSchema{Level: 10}
	monster := schemas.MonsterSchema{Code: "test", Level: 10, Hp: 100}
	slots := map[string]string{"weapon": "mithril_sword"}
	fighter := simulationFighter(character.Level, slots)
	summary := groupfight.SimulateMany([]groupfight.Fighter{fighter}, groupfight.MonsterFromSchema(monster), groupfight.SimulationOptions{
		Iterations: 10,
		RNG:        rand.New(rand.NewSource(1)).Float64,
		SkipLogs:   true,
	})
	want, err := groupfight.SoloPerformance(fighter, monster, summary.Results)
	if err != nil {
		t.Fatal(err)
	}
	got := (&soloSearch{}).evaluateSimulationLoadoutIterations(character, monster, slots, 10)
	if got.Winrate != summary.Winrate || got.CycleCost != float32(want.Cycle.AverageCycle) || got.XP != want.XP {
		t.Fatalf("evaluation = %+v, group performance = %+v", got, want)
	}
	ResetSimulationCache()
	cached := (&soloSearch{}).evaluateSimulationLoadoutIterations(character, monster, slots, 10)
	if cached.Winrate != got.Winrate || cached.CycleCost != got.CycleCost || cached.XP != got.XP {
		t.Fatalf("persistent cache = %+v, original = %+v", cached, got)
	}
}
