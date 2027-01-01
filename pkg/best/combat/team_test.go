package combat

import (
	"encoding/json"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/br-lemes/golem/pkg/account"
	"github.com/br-lemes/golem/pkg/cache"
	"github.com/br-lemes/golem/pkg/config"
	"github.com/br-lemes/golem/pkg/fight/group"
	"github.com/br-lemes/golem/pkg/schemas"
)

func TestFindTeamFlushesPersistentSimulations(t *testing.T) {
	err := cache.Initialize(config.Storage{Cache: t.TempDir() + "/cache.db"})
	if err != nil {
		t.Fatal(err)
	}
	original := account.BankItems
	t.Cleanup(func() { account.BankItems = original })
	account.BankItems = func() ([]schemas.SimpleItemSchema, error) {
		return []schemas.SimpleItemSchema{{Code: "iron_sword", Quantity: 1}}, nil
	}
	characters := []schemas.CharacterSchema{{Name: "test", Level: 40}}
	monster := schemas.MonsterSchema{
		Code:  "batch_team",
		Type:  "boss",
		Level: 1,
		Hp:    10,
	}
	first, err := FindTeam(characters, monster, FightOptions{})
	if err != nil {
		t.Fatal(err)
	}
	search := teamSearch{characters: characters, monster: monster}
	loadouts := []map[string]string{first.Characters[0].Equipment}
	key, ok := groupSimulationCacheKey(groupSimulationInput{
		Fighters:   search.fighters(loadouts),
		Monster:    group.MonsterFromSchema(monster),
		Iterations: validationIterations,
		Seed:       2,
		MaxTurns:   group.MaxTurns,
	})
	if !ok {
		t.Fatal("failed to create validation cache key")
	}
	_, found := cache.GetCombatSimulation("winrate:"+key, simulationCacheVersion)
	if !found {
		t.Fatal("validation was not flushed to persistent cache")
	}
	second, err := FindTeam(characters, monster, FightOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("cached result differs: %+v / %+v", first, second)
	}
}

func TestTeamScorePersistsWithoutIndividualFights(t *testing.T) {
	err := cache.Initialize(config.Storage{Cache: t.TempDir() + "/cache.db"})
	if err != nil {
		t.Fatal(err)
	}
	search := teamSearch{
		characters: []schemas.CharacterSchema{{Level: 40}},
		monster: schemas.MonsterSchema{
			Code:  "score_cache",
			Type:  "boss",
			Level: 1,
			Hp:    10,
		},
		cache: make(map[string]teamScore),
	}
	loadouts := []map[string]string{{"weapon": "iron_sword"}}
	want := search.evaluate(loadouts, 10)
	key, ok := groupSimulationCacheKey(groupSimulationInput{
		Fighters:   search.fighters(loadouts),
		Monster:    group.MonsterFromSchema(search.monster),
		Iterations: 10,
		Seed:       1,
		MaxTurns:   group.MaxTurns,
	})
	if !ok {
		t.Fatal("could not create score key")
	}
	stored, found := cache.GetCombatSimulation("team-score:"+key, simulationCacheVersion)
	if !found || len(stored.Score) == 0 {
		t.Fatal("aggregate score was not persisted")
	}
	var score cachedTeamScore
	if !decodeSimulationData(stored.Score, &score) {
		t.Fatal("could not decode score")
	}
	score.HP++
	stored.Score, ok = encodeSimulationData(score)
	if !ok {
		t.Fatal("could not encode score")
	}
	cache.SaveCombatSimulation(stored)
	search.cache = make(map[string]teamScore)
	got := search.evaluate(loadouts, 10)
	if got.hp != score.HP {
		t.Fatal("persistent score was not reused")
	}
	score.Wins = score.Fights + 1
	stored.Score, ok = encodeSimulationData(score)
	if !ok {
		t.Fatal("could not encode invalid score")
	}
	cache.SaveCombatSimulation(stored)
	search.cache = make(map[string]teamScore)
	got = search.evaluate(loadouts, 10)
	if got != want {
		t.Fatalf("invalid score was not recomputed: %+v", got)
	}
}

func TestTeamResultReusesPersistentDetails(t *testing.T) {
	err := cache.Initialize(config.Storage{Cache: t.TempDir() + "/cache.db"})
	if err != nil {
		t.Fatal(err)
	}
	search := teamSearch{
		characters: []schemas.CharacterSchema{{Name: "test", Level: 40}},
		monster: schemas.MonsterSchema{
			Code:  "team_details",
			Type:  "boss",
			Level: 1,
			Hp:    10,
		},
	}
	loadouts := []map[string]string{{
		"weapon":   "iron_sword",
		"utility1": "health_potion",
	}}
	search.evaluate(loadouts, finalSimulationIterations)
	key, ok := groupSimulationCacheKey(groupSimulationInput{
		Fighters:   search.fighters(loadouts),
		Monster:    group.MonsterFromSchema(search.monster),
		Iterations: finalSimulationIterations,
		Seed:       1,
		MaxTurns:   group.MaxTurns,
	})
	if !ok {
		t.Fatal("could not create score key")
	}
	stored, found := cache.GetCombatSimulation("team-score:"+key, simulationCacheVersion)
	if !found {
		t.Fatal("score not persisted")
	}
	var score cachedTeamScore
	if !decodeSimulationData(stored.Score, &score) || score.Details == nil {
		t.Fatal("could not decode details")
	}
	score.Details.Metrics[0].AverageConsumption[0] = 7
	stored.Score, ok = encodeSimulationData(score)
	if !ok {
		t.Fatal("could not encode score")
	}
	cache.SaveCombatSimulation(stored)
	search.cache = nil
	result, err := search.result(loadouts)
	if err != nil {
		t.Fatal(err)
	}
	if result.Characters[0].AverageUtilityConsumption["health_potion"] != 7 {
		t.Fatal("persistent details not reused")
	}
}

func TestTeamSimulationCacheSharesEquivalentLoadouts(t *testing.T) {
	search := teamSearch{
		characters: []schemas.CharacterSchema{{Level: 40}},
		monster: schemas.MonsterSchema{
			Code:  "order_team",
			Type:  "boss",
			Level: 1,
			Hp:    10,
		},
		cache: make(map[string]teamScore),
	}
	first := []map[string]string{{
		"weapon":    "mithril_sword",
		"ring1":     "mithril_ring",
		"artifact1": "altar_totem",
		"artifact2": "life_crystal",
		"utility1":  "health_potion",
		"utility2":  "diabolic_elixir",
	}}
	second := []map[string]string{maps.Clone(first[0])}
	second[0]["ring1"], second[0]["ring2"] = "", second[0]["ring1"]
	second[0]["artifact1"], second[0]["artifact2"] = second[0]["artifact2"], second[0]["artifact1"]
	second[0]["utility1"], second[0]["utility2"] = second[0]["utility2"], second[0]["utility1"]
	fresh := search.evaluate(first, 10)
	cached := search.evaluate(second, 10)
	if len(search.cache) != 1 || fresh != cached {
		t.Fatalf("team cache mismatch: fresh=%+v cached=%+v", fresh, cached)
	}
}

func TestTeamUnownedEquipmentCountsSharedStock(t *testing.T) {
	members := []TeamMember{
		{
			Equipment: map[string]string{
				"weapon":   "sword",
				"ring1":    "ring",
				"ring2":    "ring",
				"utility1": "potion",
			},
		},
		{
			Equipment: map[string]string{
				"weapon":   "sword",
				"utility1": "potion",
				"utility2": "elixir",
			},
		},
	}
	owned := map[string]int{"sword": 1, "ring": 2, "potion": 1}
	got := teamUnownedEquipment(members, owned)
	want := []string{"elixir", "sword"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("unowned = %v, want %v", got, want)
	}
	if owned["sword"] != 1 || owned["potion"] != 1 {
		t.Fatalf("owned stock was changed: %v", owned)
	}
	owned["sword"] = 2
	owned["elixir"] = 1
	got = teamUnownedEquipment(members, owned)
	if len(got) != 0 {
		t.Fatalf("unexpected unowned equipment: %v", got)
	}
}

func TestFindTeamReportsUnownedEquipmentWithAll(t *testing.T) {
	original := account.BankItems
	t.Cleanup(func() { account.BankItems = original })
	account.BankItems = func() ([]schemas.SimpleItemSchema, error) {
		return []schemas.SimpleItemSchema{{Code: "copper_dagger", Quantity: 1}}, nil
	}
	characters := []schemas.CharacterSchema{
		{Name: "one", Level: 1},
		{Name: "two", Level: 1},
	}
	monster := schemas.MonsterSchema{
		Code:  "test",
		Type:  "boss",
		Level: 1,
		Hp:    10,
	}
	result, err := FindTeam(characters, monster, FightOptions{
		All: true,
		Use: []string{"copper_dagger"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Characters) != 2 || result.Characters[0].Equipment["weapon"] != "copper_dagger" || result.Characters[1].Equipment["weapon"] != "copper_dagger" {
		t.Fatalf("team equipment = %+v", result.Characters)
	}
	if !slices.Contains(result.Unowned, "copper_dagger") {
		t.Fatalf("unowned equipment = %v", result.Unowned)
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"unowned_equipment"`) {
		t.Fatalf("unowned equipment missing from JSON: %s", data)
	}
}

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
	if len(result.Unowned) != 0 {
		t.Fatalf("unexpected unowned equipment: %v", result.Unowned)
	}
}

func TestFindTeamWithOneCharacter(t *testing.T) {
	original := account.BankItems
	t.Cleanup(func() { account.BankItems = original })
	account.BankItems = func() ([]schemas.SimpleItemSchema, error) {
		return []schemas.SimpleItemSchema{{Code: "mithril_sword", Quantity: 1}}, nil
	}
	characters := []schemas.CharacterSchema{{Name: "one", Level: 40}}
	for _, monsterType := range []string{"boss", "raid_boss"} {
		monster := schemas.MonsterSchema{
			Code:  "test",
			Type:  monsterType,
			Level: 1,
			Hp:    10,
		}
		options := FightOptions{UseByCharacter: [3][]string{{"mithril_sword"}}}
		result, err := FindTeam(characters, monster, options)
		if err != nil {
			t.Fatalf("%s: %v", monsterType, err)
		}
		if len(result.Characters) != 1 || result.Characters[0].Equipment["weapon"] != "mithril_sword" {
			t.Fatalf("%s result = %+v", monsterType, result)
		}
		if monsterType == "raid_boss" && result.AverageRaidDamage == nil {
			t.Fatal("raid damage must be reported for a solo raid")
		}
	}
}

func TestFindTeamRejectsInvalidTeamSize(t *testing.T) {
	for _, characters := range [][]schemas.CharacterSchema{
		nil,
		make([]schemas.CharacterSchema, 4),
	} {
		_, err := FindTeam(characters, schemas.MonsterSchema{}, FightOptions{})
		if err == nil {
			t.Fatalf("expected error for %d characters", len(characters))
		}
	}
}

func TestTeamWeaponAllocationPreservesRestrictedWeapons(t *testing.T) {
	search := teamSearch{
		characters: []schemas.CharacterSchema{{Level: 50}, {Level: 10}},
		available:  map[string]int{"mithril_sword": 1, "iron_sword": 1},
		weaponChoices: []map[string][]string{
			{"weapon": {"", "iron_sword", "mithril_sword"}},
			{"weapon": {"", "iron_sword"}},
		},
	}
	loadouts := []map[string]string{{}, {}}
	count := search.maxTeamWeapons(loadouts, 0)
	if count != 2 {
		t.Fatalf("maximum weapons = %d, want 2", count)
	}
	loadouts[0]["weapon"] = "iron_sword"
	count = search.maxTeamWeapons(loadouts, 1)
	if count != 1 {
		t.Fatalf("maximum weapons after allocation = %d, want 1", count)
	}
	loadouts[0]["weapon"] = "mithril_sword"
	count = search.maxTeamWeapons(loadouts, 1)
	if count != 2 {
		t.Fatalf("maximum weapons after allocation = %d, want 2", count)
	}
}

func TestFindTeamEquipsAvailableWeapons(t *testing.T) {
	original := account.BankItems
	t.Cleanup(func() { account.BankItems = original })
	account.BankItems = func() ([]schemas.SimpleItemSchema, error) {
		return []schemas.SimpleItemSchema{{Code: "mithril_sword", Quantity: 2}}, nil
	}
	characters := []schemas.CharacterSchema{{Level: 40}, {Level: 40}}
	monster := schemas.MonsterSchema{
		Code:  "test",
		Type:  "raid_boss",
		Level: 1,
		Hp:    10000,
	}
	result, err := FindTeam(characters, monster, FightOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, member := range result.Characters {
		if member.Equipment["weapon"] != "mithril_sword" {
			t.Fatalf("member missing available weapon: %+v", member)
		}
	}
}

func TestTeamResultDiagnostics(t *testing.T) {
	characters := []schemas.CharacterSchema{
		{Name: "one", Level: 40, Wisdom: 20, Prospecting: 100},
		{Name: "two", Level: 40},
	}
	monster := schemas.MonsterSchema{
		Code:    "test",
		Type:    "boss",
		Level:   40,
		Hp:      10,
		MinGold: 10,
		MaxGold: 30,
	}
	search := teamSearch{characters: characters, monster: monster}
	loadouts := []map[string]string{
		{"weapon": "mithril_sword"},
		{"weapon": "mithril_sword"},
	}
	result, err := search.result(loadouts)
	if err != nil {
		t.Fatal(err)
	}
	if result.CycleCost != 5 || result.XP == nil || *result.XP != 83 {
		t.Fatalf("team diagnostics: %+v", result)
	}
	if *result.Characters[0].XP != 42 || *result.Characters[1].XP != 41 {
		t.Fatalf("individual XP: %+v", result.Characters)
	}
	if *result.GoldPerSecond != 8 || math.Abs(*result.ProspectingEfficiency-0.42) > 0.000001 {
		t.Fatalf("team diagnostics: %+v", result)
	}
	data, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"iterations"`) {
		t.Fatalf("unexpected iterations field: %s", data)
	}
}

func TestTeamResultReportsThreat(t *testing.T) {
	search := teamSearch{
		characters: []schemas.CharacterSchema{{Level: 40}, {Level: 40}},
		monster: schemas.MonsterSchema{
			Code:  "threat_test",
			Type:  "boss",
			Level: 1,
			Hp:    10,
		},
	}
	loadouts := []map[string]string{
		{"weapon": "mithril_sword", "ring1": "mithril_ring"},
		{"weapon": "mithril_sword"},
	}
	result, err := search.result(loadouts)
	if err != nil {
		t.Fatal(err)
	}
	fighters := search.fighters(loadouts)
	if result.Characters[0].Threat != fighters[0].Stats.Threat || result.Characters[0].Threat == 0 {
		t.Fatalf("first threat = %d", result.Characters[0].Threat)
	}
	if result.Characters[1].Threat != fighters[1].Stats.Threat {
		t.Fatalf("second threat = %d", result.Characters[1].Threat)
	}
}

func TestTeamResultOmitsUnverifiedRaidRewards(t *testing.T) {
	search := teamSearch{
		characters: []schemas.CharacterSchema{{Level: 40}, {Level: 40}},
		monster: schemas.MonsterSchema{
			Code:  "raid",
			Type:  "raid_boss",
			Level: 40,
			Hp:    10,
		},
	}
	result, err := search.result([]map[string]string{
		{"weapon": "mithril_sword"},
		{"weapon": "mithril_sword"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.XP != nil || result.XPPerSecond != nil || result.GoldPerSecond != nil || result.ProspectingEfficiency != nil {
		t.Fatalf("unverified raid rewards: %+v", result)
	}
}

func TestAverageRaidDamageOnlyWins(t *testing.T) {
	results := []group.Result{
		{Win: true, MonsterFinalHP: 70},
		{Win: false, MonsterFinalHP: 10},
		{Win: true, MonsterFinalHP: 50},
	}
	got := averageRaidDamage(100, results)
	if got == nil || *got != 40 {
		t.Fatalf("average raid damage = %v, want 40", got)
	}
	got = averageRaidDamage(100, results[1:2])
	if got != nil {
		t.Fatalf("average raid damage without wins = %v, want nil", *got)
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
	longer := teamScore{damage: 100, turns: 30, raid: true}
	shorter := teamScore{damage: 200, turns: 20, raid: true}
	if !betterTeam(longer, shorter) || betterTeam(shorter, longer) {
		t.Fatal("zero-win tie should favor longer survival")
	}
	longer.winrate = 100
	shorter.winrate = 100
	if !betterTeam(shorter, longer) {
		t.Fatal("winning teams should favor fewer turns")
	}
}

func TestBetterTeamPrefersUniqueThreatAtZeroWinrate(t *testing.T) {
	unique := teamScore{uniqueThreat: true, turns: 90, raid: true}
	tied := teamScore{turns: 90, raid: true}
	if !betterTeam(unique, tied) || betterTeam(tied, unique) {
		t.Fatal("zero-win teams should prefer a unique highest threat")
	}
	tied.turns = 91
	if !betterTeam(unique, tied) {
		t.Fatal("unique threat should take priority over raid survival")
	}
	unique.winrate = 1
	tied.winrate = 1
	tied.raidDamage = 20
	unique.raidDamage = 10
	if !betterTeam(tied, unique) {
		t.Fatal("unique threat should not override damage for winning raid teams")
	}
}

func TestBetterTeamPrefersSimulatedProgressForBosses(t *testing.T) {
	progress := teamScore{progress: 50, turns: 10}
	survival := teamScore{progress: 40, turns: 90, uniqueThreat: true}
	if !betterTeam(progress, survival) || betterTeam(survival, progress) {
		t.Fatal("boss teams should prefer simulated damage progress")
	}
}

func TestTeamBeamPreservesSurvivalCandidates(t *testing.T) {
	candidates := make([]teamCandidate, 30)
	for i := range candidates {
		candidates[i].score.progress = float64(30 - i)
		candidates[i].score.damageSurplus = float64(30 - i)
		candidates[i].score.turns = float32(i)
	}
	beam := selectTeamBeam(candidates, true)
	if len(beam) != 20 || beam[0].score.progress != 30 || beam[10].score.turns != 29 {
		t.Fatalf("unexpected diverse beam: %+v", beam)
	}
}

func TestTeamSearchUsesSurplusesWithoutChangingFinalRanking(t *testing.T) {
	left := teamScore{
		winrate:         100,
		cycle:           20,
		damageSurplus:   10,
		survivalSurplus: 0.2,
		hp:              20,
	}
	right := teamScore{
		winrate:         100,
		cycle:           20,
		damageSurplus:   5,
		survivalSurplus: 0.8,
		hp:              30,
	}
	if !betterTeamSearch(left, right) || !betterTeam(right, left) {
		t.Fatal("search and final ranking should use their respective tie breakers")
	}
	right.damageSurplus = left.damageSurplus
	if !betterTeamSearch(right, left) {
		t.Fatal("search should prefer the greater survival margin after damage")
	}
}

func TestBetterTeamPrioritizesWinrateAndCycle(t *testing.T) {
	reliable := teamScore{winrate: 100, cycle: 100, turns: 30}
	fast := teamScore{winrate: 98, cycle: 50, turns: 20}
	if !betterTeam(reliable, fast) {
		t.Fatal("winrate must take priority over cycle")
	}
	fast.winrate = 100
	fast.turns = 40
	if !betterTeam(fast, reliable) || betterTeam(reliable, fast) {
		t.Fatal("winning teams should prefer shorter cycles over fewer turns")
	}
}

func TestBetterTeamRaidPrioritizesDamageNotCycle(t *testing.T) {
	damage := teamScore{raid: true, winrate: 100, raidDamage: 200, cycle: 300}
	fast := teamScore{raid: true, winrate: 100, raidDamage: 100, cycle: 100}
	if !betterTeam(damage, fast) || betterTeam(fast, damage) {
		t.Fatal("raid damage should take priority over cycle")
	}
	fast.raidDamage = 200
	if betterTeam(damage, fast) || betterTeam(fast, damage) {
		t.Fatal("raid cycle should not break ties")
	}
}

func TestTeamSearchCycleMatchesDiagnostics(t *testing.T) {
	search := teamSearch{
		characters: []schemas.CharacterSchema{{Level: 40}, {Level: 40}},
		monster: schemas.MonsterSchema{
			Code:  "test",
			Type:  "boss",
			Level: 40,
			Hp:    10,
		},
		cache: make(map[string]teamScore),
	}
	loadouts := []map[string]string{
		{"weapon": "mithril_sword"},
		{"weapon": "mithril_sword"},
	}
	score := search.evaluate(loadouts, finalSimulationIterations)
	result, err := search.result(loadouts)
	if err != nil {
		t.Fatal(err)
	}
	if score.cycle != result.CycleCost || score.winrate != result.Winrate {
		t.Fatalf("search score = %+v, result = %+v", score, result)
	}
}
