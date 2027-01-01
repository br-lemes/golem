package group

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"math/rand"
	"reflect"
	"testing"

	"github.com/br-lemes/golem/pkg/schemas"
)

func TestSimulateManySkipLogsPreservesResults(t *testing.T) {
	fighters := []Fighter{{
		Stats: Stats{HP: 200, AttackFire: 20, CriticalStrike: 30},
	}}
	monster := Monster{
		Stats: Stats{HP: 100, AttackWater: 10},
		HP:    100,
		MaxHP: 100,
	}
	withLogs := SimulateMany(fighters, monster, SimulationOptions{
		Iterations: 20,
		RNG:        rand.New(rand.NewSource(1)).Float64,
	})
	withoutLogs := SimulateMany(fighters, monster, SimulationOptions{
		Iterations: 20,
		RNG:        rand.New(rand.NewSource(1)).Float64,
		SkipLogs:   true,
	})
	for index := range withLogs.Results {
		if len(withLogs.Results[index].Logs) == 0 || withoutLogs.Results[index].Logs != nil {
			t.Fatal("unexpected log output")
		}
		withLogs.Results[index].Logs = nil
	}
	if !reflect.DeepEqual(withLogs, withoutLogs) {
		t.Fatalf("results differ with logs disabled: %+v, %+v", withLogs, withoutLogs)
	}
}

func complexSimulationFixture(size int) ([]Fighter, Monster) {
	fighters := make([]Fighter, size)
	for i := range fighters {
		fighters[i] = Fighter{
			Level: 40,
			Stats: Stats{
				HP:             700,
				Initiative:     100,
				AttackFire:     35,
				AttackWater:    20,
				CriticalStrike: 25,
				Healing:        8,
				HealingAura:    12,
				Guard:          15,
				Burn:           10,
				Lifesteal:      10,
				Frenzy:         8,
				Greed:          5,
				Shell:          10,
			},
			Utilities: []Utility{
				{
					Code:     "health_potion",
					Restore:  150,
					Quantity: 100,
					Slot:     0,
				},
				{
					Code:          "health_splash_potion",
					SplashRestore: 100,
					Quantity:      100,
					Slot:          1,
				},
			},
			UtilityCodes:      [2]string{"health_potion", "health_splash_potion"},
			UtilityQuantities: [2]int{100, 100},
		}
	}
	return fighters, Monster{
		Name:          "test boss",
		Type:          "raid_boss",
		HP:            8000,
		MaxHP:         8000,
		Barrier:       200,
		BarrierAmount: 200,
		VoidDrain:     5,
		BerserkerRage: 10,
		Stats: Stats{
			HP:               8000,
			Initiative:       100,
			AttackFire:       70,
			AttackAir:        30,
			CriticalStrike:   25,
			Burn:             8,
			Poison:           5,
			Healing:          5,
			Greed:            5,
			ProtectiveBubble: 10,
			SunShield:        10,
		},
		BubbleElement: -1,
	}
}

func TestSimulateManySkipLogsPreservesComplexResults(t *testing.T) {
	for _, size := range []int{1, 3} {
		for _, seed := range []int64{1, 2, 42} {
			fighters, monster := complexSimulationFixture(size)
			options := SimulationOptions{
				Iterations: 50,
				RNG:        rand.New(rand.NewSource(seed)).Float64,
			}
			logged := SimulateMany(fighters, monster, options)
			options.RNG = rand.New(rand.NewSource(seed)).Float64
			options.SkipLogs = true
			quiet := SimulateMany(fighters, monster, options)
			for i := range logged.Results {
				if len(logged.Results[i].Logs) == 0 || quiet.Results[i].Logs != nil {
					t.Fatalf("size %d seed %d: unexpected logs", size, seed)
				}
				logged.Results[i].Logs = nil
			}
			if !reflect.DeepEqual(logged, quiet) {
				t.Fatalf("size %d seed %d: results differ", size, seed)
			}
		}
	}
}

func TestSimulateManyMatchesPreviousResults(t *testing.T) {
	hash := sha256.New()
	for _, size := range []int{1, 2, 3} {
		for _, monsterType := range []string{"normal", "boss", "raid_boss"} {
			for _, seed := range []int64{1, 2, 17} {
				for _, pessimistic := range []bool{false, true} {
					for _, skipLogs := range []bool{false, true} {
						fighters, monster := complexSimulationFixture(size)
						monster.Type = monsterType
						monster.Reconstitution = 1
						monster.Stats.Corrupted = 5
						monster.Stats.EnchantedMirror = 10
						for i := range fighters {
							fighters[i].Stats.EnchantedMirror = 10
							fighters[i].Stats.VampiricStrike = 10
							fighters[i].Utilities[0].Antipoison = 10
							fighters[i].Boosts = []Boost{
								{Code: "boost_hp", Value: 10, Slot: 0},
							}
						}
						options := SimulationOptions{
							Iterations: 10,
							RNG:        rand.New(rand.NewSource(seed)).Float64,
							SkipLogs:   skipLogs,
						}
						if pessimistic {
							options.PlayerCriticalChance = new(0)
							options.MonsterCriticalChance = new(100)
						}
						result := SimulateMany(fighters, monster, options)
						encoded, err := json.Marshal(result)
						if err != nil {
							t.Fatal(err)
						}
						hash.Write(encoded)
					}
				}
			}
		}
	}
	got := fmt.Sprintf("%x", hash.Sum(nil))
	// Recorded from the simulator before the performance changes.
	const want = "7dc981aafbfd45b978358d28e47ff5c62aa08f8a9128c35ecc88e13065df6d3d"
	if got != want {
		t.Fatalf("simulation results differ from previous implementation: %s", got)
	}
}

func BenchmarkSimulateManyComplex(b *testing.B) {
	for _, size := range []int{1, 3} {
		b.Run(fmt.Sprintf("characters=%d", size), func(b *testing.B) {
			fighters, monster := complexSimulationFixture(size)
			rng := rand.New(rand.NewSource(1)).Float64
			for b.Loop() {
				SimulateMany(fighters, monster, SimulationOptions{
					Iterations: 10,
					RNG:        rng,
					SkipLogs:   true,
				})
			}
		})
	}
}

func TestPerCharacterMetrics(t *testing.T) {
	fighters := []Fighter{
		{UtilityQuantities: [2]int{100, 100}},
		{UtilityQuantities: [2]int{50, 0}},
	}
	results := []Result{
		{
			FinalHP:           []float64{50, 0},
			UtilityQuantities: [][2]int{{98, 100}, {49, 0}},
		},
		{
			FinalHP:           []float64{100, 40},
			UtilityQuantities: [][2]int{{100, 99}, {47, 0}},
		},
	}
	got := PerCharacterMetrics(fighters, results)
	if got[0].AverageFinalHP != 75 || got[0].AverageConsumption != ([2]float64{
		1,
		0.5,
	}) {
		t.Fatalf("first character: %+v", got[0])
	}
	if got[1].AverageFinalHP != 20 || got[1].AverageConsumption != ([2]float64{
		2,
		0,
	}) || got[1].Defeats != 1 {
		t.Fatalf("second character: %+v", got[1])
	}
}

func TestSoloCycle(t *testing.T) {
	fighter := Fighter{Stats: Stats{HP: 100, Haste: 10}}
	results := []Result{
		{Win: true, Turns: 10, FinalHP: []float64{50}, MaxHP: []float64{150}},
		{Win: true, Turns: 1, FinalHP: []float64{120}, MaxHP: []float64{150}},
	}
	got := mustSoloCycle(t, fighter, results)
	if got.AverageFightCooldown != 11.5 || got.AverageRestCooldown != 25 || got.AverageCycle != 36.5 {
		t.Fatalf("cycle metrics: %+v", got)
	}
}

func TestTeamCycleWaitsForSlowestRecovery(t *testing.T) {
	fighters := []Fighter{
		{Stats: Stats{HP: 100, Haste: 10}},
		{Stats: Stats{HP: 200, Haste: 20}},
		{Stats: Stats{HP: 100}},
	}
	results := []Result{
		{Win: true, Turns: 10, FinalHP: []float64{50, 0, 150}},
		{Win: true, Turns: 1, FinalHP: []float64{100, 200, 100}},
		{Win: false, Turns: 30, FinalHP: []float64{0, 0, 0}},
	}
	got, err := TeamCycle(fighters, results)
	if err != nil {
		t.Fatal(err)
	}
	if got.Wins != 2 || got.AverageFightCooldown != 11.5 || got.AverageRestCooldown != 50 || got.AverageCycle != 61.5 {
		t.Fatalf("team cycle = %+v", got)
	}
}

func TestTeamCycleRejectsInvalidInput(t *testing.T) {
	_, err := TeamCycle(nil, nil)
	if err == nil {
		t.Fatal("expected error for empty team")
	}
	_, err = TeamCycle([]Fighter{{Stats: Stats{HP: 100}}}, []Result{{Win: true}})
	if err == nil {
		t.Fatal("expected error for missing character result")
	}
}

func mustSoloCycle(t *testing.T, fighter Fighter, results []Result) SoloCycleMetrics {
	t.Helper()
	metrics, err := SoloCycle(fighter, results)
	if err != nil {
		t.Fatal(err)
	}
	return metrics
}

func TestSoloCycleRejectsInvalidInputs(t *testing.T) {
	fighter := Fighter{Stats: Stats{HP: 100}}
	for _, results := range [][]Result{
		{{Win: true}},
		{{Win: false, FinalHP: []float64{1, 2}}},
	} {
		_, err := SoloCycle(fighter, results)
		if err == nil {
			t.Fatalf("expected error for %+v", results)
		}
	}
	_, err := SoloCycle(Fighter{}, nil)
	if err == nil {
		t.Fatal("expected error for invalid maximum HP")
	}
}

func TestSoloPerformance(t *testing.T) {
	fighter := Fighter{Level: 30, Stats: Stats{HP: 100, AttackFire: 20}}
	monster := schemas.MonsterSchema{
		Level:   30,
		Hp:      100,
		MinGold: 10,
		MaxGold: 30,
	}
	results := []Result{
		{Win: true, Turns: 5, FinalHP: []float64{90}},
		{Win: false, Turns: 10, FinalHP: []float64{0}},
	}
	got, err := SoloPerformance(fighter, monster, results)
	if err != nil {
		t.Fatal(err)
	}
	if got.XP != 24 || got.Cycle.AverageCycle != 20 || got.XPPerSecond != 1.2 {
		t.Fatalf("performance = %+v", got)
	}
	if got.GoldPerSecond != 1 || got.DamageSurplus != 0 || got.SurvivalSurplus != 0.9 {
		t.Fatalf("performance = %+v", got)
	}
}

func TestSimulationReportsBoostedMaximumHP(t *testing.T) {
	fighter := Fighter{
		Stats:             Stats{HP: 100, Initiative: 200, AttackFire: 100},
		Boosts:            []Boost{{Code: "boost_hp", Value: 50, Slot: 0}},
		UtilityQuantities: [2]int{100, 0},
	}
	monster := Monster{Stats: Stats{HP: 10}, HP: 10, MaxHP: 10}
	summary := SimulateMany([]Fighter{fighter}, monster, SimulationOptions{
		Iterations: 1,
		RNG:        rand.New(rand.NewSource(1)).Float64,
	})
	result := summary.Results[0]
	if result.MaxHP[0] != 150 || result.FinalHP[0] != 150 || result.UtilityQuantities[0][0] != 99 {
		t.Fatalf("boost result: %+v", result)
	}
}

func TestSimulateManyCriticalOverrides(t *testing.T) {
	fighters := []Fighter{{
		Stats: Stats{
			HP:             100,
			Initiative:     200,
			AttackFire:     50,
			CriticalStrike: 100,
		},
	}}
	monster := Monster{
		Stats: Stats{HP: 75, Initiative: 100, AttackWater: 20},
		HP:    75,
		MaxHP: 75,
	}
	zero, hundred := 0, 100
	got := SimulateMany(fighters, monster, SimulationOptions{
		Iterations:            1,
		RNG:                   rand.New(rand.NewSource(1)).Float64,
		PlayerCriticalChance:  &zero,
		MonsterCriticalChance: &hundred,
	})
	if got.Results[0].Turns != 3 || got.Results[0].FinalHP[0] != 70 {
		t.Fatalf("overridden criticals: %+v", got.Results[0])
	}
	if fighters[0].Stats.CriticalStrike != 100 || monster.Stats.CriticalStrike != 0 {
		t.Fatal("critical overrides mutated inputs")
	}
}

func TestSoloCycleRestBoundaries(t *testing.T) {
	tests := []struct {
		name  string
		hp    float64
		rest  float64
		turns int
		fight float64
	}{
		{"full", 100, 0, 1, 5},
		{"above natural maximum", 150, 0, 1, 5},
		{"minimum rest", 99, 3, 1, 5},
		{"half health", 50, 50, 10, 18},
	}
	fighter := Fighter{Stats: Stats{HP: 100, Haste: 10}}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := mustSoloCycle(t, fighter, []Result{{
				Win:     true,
				Turns:   test.turns,
				FinalHP: []float64{test.hp},
			}})
			if got.AverageRestCooldown != test.rest || got.AverageFightCooldown != test.fight {
				t.Fatalf("cycle = %+v, want rest %v and fight %v", got, test.rest, test.fight)
			}
		})
	}
	got := mustSoloCycle(t, fighter, nil)
	if got != (SoloCycleMetrics{}) {
		t.Fatalf("empty cycle = %+v", got)
	}
}

func TestPerCharacterMetricsFromConsumedUtilities(t *testing.T) {
	fighters := []Fighter{
		{
			Stats: Stats{HP: 100},
			Utilities: []Utility{
				{Code: "heal", Restore: 20, Quantity: 3, Slot: 0},
				{Code: "antidote", Antipoison: 10, Quantity: 3, Slot: 1},
			},
			UtilityQuantities: [2]int{3, 3},
		},
		{
			Stats:             Stats{HP: 100},
			UtilityQuantities: [2]int{2, 0},
		},
	}
	combat := NewCombat(fighters, Monster{}, func() float64 { return 0.5 })
	combat.Players[0].HP = 10
	combat.Players[0].Poison = 15
	combat.consumeRestore(0, 1)
	combat.consumeRestore(0, 2)
	combat.applyPoison(0, 1)
	combat.applyPoison(0, 2)
	combat.Players[1].HP = 0
	result := combat.finishResult(2, MaxTurns, nil)
	metrics := PerCharacterMetrics(fighters, []Result{result})
	if metrics[0].AverageConsumption != [2]float64{2, 2} || metrics[0].Defeats != 0 {
		t.Fatalf("first character: %+v", metrics[0])
	}
	if metrics[1].AverageConsumption != [2]float64{0, 0} || metrics[1].Defeats != 1 {
		t.Fatalf("second character: %+v", metrics[1])
	}
	empty := PerCharacterMetrics(fighters, nil)
	if len(empty) != 2 || empty[0] != (CharacterMetrics{}) || empty[1] != (CharacterMetrics{}) {
		t.Fatalf("empty metrics: %+v", empty)
	}
}

func TestSimulateManyCriticalOverridesMultipleElements(t *testing.T) {
	fighter := Fighter{
		Stats: Stats{
			HP:             100,
			Initiative:     200,
			AttackFire:     20,
			AttackWater:    20,
			CriticalStrike: 100,
		},
	}
	monster := Monster{
		Stats: Stats{HP: 100, AttackEarth: 10, AttackAir: 10},
		HP:    100,
		MaxHP: 100,
	}
	zero, hundred := 0, 100
	summary := SimulateMany([]Fighter{fighter}, monster, SimulationOptions{
		Iterations:            1,
		RNG:                   func() float64 { return 0.5 },
		PlayerCriticalChance:  &zero,
		MonsterCriticalChance: &hundred,
	})
	if summary.Results[0].Turns != 5 || summary.Results[0].FinalHP[0] != 40 {
		t.Fatalf("critical override result: %+v", summary.Results[0])
	}
}

func TestPerCharacterMetricsSplashAndBoost(t *testing.T) {
	fighters := []Fighter{
		{
			Stats: Stats{HP: 100},
			Boosts: []Boost{
				{Code: "boost_hp", Value: 50, Slot: 0},
				{Code: "boost_dmg_fire", Value: 10, Slot: 0},
			},
			Utilities: []Utility{{
				Code:          "splash",
				SplashRestore: 30,
				Quantity:      2,
				Slot:          1,
			}},
			UtilityQuantities: [2]int{2, 2},
		},
		{
			Stats: Stats{HP: 100},
		},
	}
	combat := NewCombat(fighters, Monster{}, func() float64 { return 0.5 })
	combat.Players[1].HP = 20
	combat.applyBoosts(0, 1)
	combat.consumeSplashRestore(0, 1)
	result := combat.finishResult(1, MaxTurns, nil)
	metrics := PerCharacterMetrics(fighters, []Result{result})
	if metrics[0].AverageConsumption != [2]float64{1, 1} {
		t.Fatalf("consumption = %+v", metrics)
	}
	if metrics[1].AverageConsumption != [2]float64{0, 0} {
		t.Fatalf("consumption = %+v", metrics)
	}
	if metrics[0].AverageFinalHP != 150 || metrics[1].AverageFinalHP != 50 {
		t.Fatalf("final HP = %+v", metrics)
	}
}

func TestSoloCycleUsesAverageOfIndividualCooldowns(t *testing.T) {
	fighter := Fighter{Stats: Stats{HP: 100}}
	results := []Result{
		{Win: true, Turns: 1, FinalHP: []float64{100}},
		{Win: true, Turns: 4, FinalHP: []float64{99}},
	}
	got := mustSoloCycle(t, fighter, results)
	if got.AverageFightCooldown != 6.5 || got.AverageRestCooldown != 1.5 || got.AverageCycle != 8 {
		t.Fatalf("cycle metrics: %+v", got)
	}
}

func TestSoloCycleExcludesLosses(t *testing.T) {
	fighter := Fighter{Stats: Stats{HP: 100}}
	results := []Result{
		{Win: true, Turns: 5, FinalHP: []float64{90}},
		{Win: false, Turns: 20, FinalHP: []float64{0}},
	}
	got := mustSoloCycle(t, fighter, results)
	if got.Wins != 1 || got.AverageFightCooldown != 10 || got.AverageRestCooldown != 10 || got.AverageCycle != 20 {
		t.Fatalf("winning cycle = %+v", got)
	}
	got = mustSoloCycle(t, fighter, results[1:])
	if got != (SoloCycleMetrics{}) {
		t.Fatalf("cycle without wins = %+v", got)
	}
}

func TestSoloCycleBoostedHPAfterFight(t *testing.T) {
	// The official simulator returned 1295 and 1220 HP for these two
	// respective combat log values with an unboosted maximum of 1295.
	fighter := Fighter{Stats: Stats{HP: 1295}}
	results := []Result{
		{Win: true, Turns: 9, FinalHP: []float64{1309}, MaxHP: []float64{1545}},
		{Win: true, Turns: 9, FinalHP: []float64{1220}, MaxHP: []float64{1545}},
	}
	got := mustSoloCycle(t, fighter, results)
	if got.Wins != 2 || got.AverageRestCooldown != 3 {
		t.Fatalf("boosted HP cycle: %+v", got)
	}
}

func TestValidateMetricsInputs(t *testing.T) {
	fighters := []Fighter{{UtilityQuantities: [2]int{2, 0}}}
	valid := Result{FinalHP: []float64{50}, UtilityQuantities: [][2]int{{1, 0}}}
	err := ValidateMetricsInputs(fighters, []Result{valid})
	if err != nil {
		t.Fatal(err)
	}
	for _, result := range []Result{
		{FinalHP: []float64{50}},
		{FinalHP: []float64{50}, UtilityQuantities: [][2]int{{3, 0}}},
		{FinalHP: []float64{50}, UtilityQuantities: [][2]int{{-1, 0}}},
	} {
		err = ValidateMetricsInputs(fighters, []Result{result})
		if err == nil {
			t.Fatalf("expected error for %+v", result)
		}
		got := PerCharacterMetrics(fighters, []Result{result})
		if got != nil {
			t.Fatalf("invalid result returned metrics: %+v", got)
		}
	}
}

func TestPerCharacterMetricsUtilityCodes(t *testing.T) {
	fighter := Fighter{
		UtilityCodes:      [2]string{"health_boost_potion", "health_potion"},
		UtilityQuantities: [2]int{2, 3},
	}
	result := Result{
		FinalHP:           []float64{100},
		UtilityQuantities: [][2]int{{1, 1}},
	}
	metrics := PerCharacterMetrics([]Fighter{fighter}, []Result{result})
	if metrics[0].UtilityCodes != fighter.UtilityCodes {
		t.Fatalf("utility metrics = %+v", metrics[0])
	}
	if metrics[0].AverageConsumption != [2]float64{1, 2} {
		t.Fatalf("utility metrics = %+v", metrics[0])
	}
}

func TestCombatXPAndDamage(t *testing.T) {
	fighters := []Fighter{{Level: 30, Stats: Stats{Wisdom: 100}}, {Level: 40}}
	monster := schemas.MonsterSchema{Level: 30, Hp: 1000, Type: "elite"}
	xp, err := CombatXP(fighters, 0, monster)
	if err != nil || xp != 88 {
		t.Fatalf("XP = %d, error = %v", xp, err)
	}
	_, err = CombatXP(nil, 0, monster)
	if err == nil {
		t.Fatal("expected error for empty group")
	}
	fighter := Fighter{Stats: Stats{AttackFire: 100, Dmg: 10, DmgFire: 20}}
	target := Monster{Stats: Stats{ResFire: 50}}
	got := EffectiveDamage(fighter, target)
	if got != 65 {
		t.Fatalf("effective damage = %v, want 65", got)
	}
}

func BenchmarkSimulateMany(b *testing.B) {
	fighters := []Fighter{{Stats: Stats{HP: 200, AttackFire: 20}}}
	monster := Monster{
		Stats: Stats{HP: 100, AttackWater: 10},
		HP:    100,
		MaxHP: 100,
	}
	for _, skip := range []bool{false, true} {
		b.Run(fmt.Sprintf("skip_logs=%t", skip), func(b *testing.B) {
			rng := rand.New(rand.NewSource(1)).Float64
			for b.Loop() {
				SimulateMany(fighters, monster, SimulationOptions{
					Iterations: 10,
					RNG:        rng,
					SkipLogs:   skip,
				})
			}
		})
	}
}
