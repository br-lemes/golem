package combat

import (
	"math/rand"
	"reflect"
	"testing"

	"github.com/br-lemes/golem/pkg/cache"
	"github.com/br-lemes/golem/pkg/config"
	"github.com/br-lemes/golem/pkg/fight/group"
	"github.com/br-lemes/golem/pkg/schemas"
)

func TestGroupSimulationCacheKeySeparatesInputs(t *testing.T) {
	first := simulationFighter(40, map[string]string{
		"utility1": "health_potion",
	})
	second := simulationFighter(35, map[string]string{
		"utility2": "small_health_potion",
	})
	input := groupSimulationInput{
		Fighters:   []group.Fighter{first, second},
		Monster:    group.Monster{HP: 100, MaxHP: 100},
		Iterations: 10,
		Seed:       1,
		MaxTurns:   group.MaxTurns,
	}
	key, ok := groupSimulationCacheKey(input)
	if !ok {
		t.Fatal("failed to create cache key")
	}
	variants := []groupSimulationInput{input, input, input, input, input, input}
	variants[0].Seed = 2
	variants[1].Iterations = 50
	variants[2].Pessimistic = true
	variants[3].Monster.HP++
	variants[4].Fighters = []group.Fighter{second, first}
	variants[5].Fighters = []group.Fighter{first}
	for _, variant := range variants {
		other, valid := groupSimulationCacheKey(variant)
		if !valid || key == other {
			t.Fatalf("different inputs share a cache key: %+v", variant)
		}
	}
}

func TestCachedGroupSimulationMatchesDirectSimulation(t *testing.T) {
	err := cache.Initialize(config.Storage{Cache: t.TempDir() + "/cache.db"})
	if err != nil {
		t.Fatal(err)
	}
	for _, size := range []int{1, 2, 3} {
		fighters := make([]group.Fighter, size)
		for i := range fighters {
			fighters[i] = simulationFighter(40, map[string]string{
				"weapon":   "mithril_sword",
				"utility1": "health_potion",
				"utility2": "diabolic_elixir",
			})
		}
		for _, monsterType := range []string{"normal", "boss", "raid_boss"} {
			monster := group.MonsterFromSchema(schemas.MonsterSchema{
				Code:       "cache_comparison",
				Type:       monsterType,
				Level:      40,
				Hp:         2000,
				AttackFire: 100,
			})
			for _, seed := range []int64{1, 2} {
				for _, pessimistic := range []bool{false, true} {
					options := group.SimulationOptions{
						Iterations: 50,
						RNG:        rand.New(rand.NewSource(seed)).Float64,
						SkipLogs:   true,
					}
					if pessimistic {
						options.PlayerCriticalChance = new(0)
						options.MonsterCriticalChance = new(100)
					}
					want := group.SimulateMany(fighters, monster, options)
					for range 2 {
						got := simulateGroup(fighters, monster, 50, seed, pessimistic)
						if !reflect.DeepEqual(got, want) {
							t.Fatalf("cached result differs: size=%d type=%s seed=%d pessimistic=%t", size, monsterType, seed, pessimistic)
						}
					}
				}
			}
		}
	}
}

func TestCachedGroupWinratePersistsAndValidates(t *testing.T) {
	err := cache.Initialize(config.Storage{Cache: t.TempDir() + "/cache.db"})
	if err != nil {
		t.Fatal(err)
	}
	fighters := []group.Fighter{
		simulationFighter(40, map[string]string{"weapon": "iron_sword"}),
	}
	monster := group.MonsterFromSchema(schemas.MonsterSchema{
		Code:  "validation_cache",
		Level: 5,
		Hp:    50,
	})
	want := cachedGroupWinrate(fighters, monster, 10, 2, false, nil)
	key, ok := groupSimulationCacheKey(groupSimulationInput{
		Fighters:   fighters,
		Monster:    monster,
		Iterations: 10,
		Seed:       2,
		MaxTurns:   group.MaxTurns,
	})
	if !ok {
		t.Fatal("could not create key")
	}
	stored, found := cache.GetCombatSimulation("winrate:"+key, simulationCacheVersion)
	if !found || len(stored.Score) == 0 {
		t.Fatal("aggregate winrate was not persisted")
	}
	marker := cachedWinrate{Wins: 3, Fights: 10}
	stored.Score, ok = encodeSimulationData(marker)
	if !ok {
		t.Fatal("could not encode")
	}
	cache.SaveCombatSimulation(stored)
	got := cachedGroupWinrate(fighters, monster, 10, 2, false, nil)
	if got != 30 {
		t.Fatalf("cache not reused: %v", got)
	}
	marker.Wins = 11
	stored.Score, ok = encodeSimulationData(marker)
	if !ok {
		t.Fatal("could not encode")
	}
	cache.SaveCombatSimulation(stored)
	got = cachedGroupWinrate(fighters, monster, 10, 2, false, nil)
	if got != want {
		t.Fatalf("invalid cache not recomputed: %v", got)
	}
}
