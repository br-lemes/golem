package combat

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math/rand"
	"sync"

	"github.com/br-lemes/golem/pkg/cache"
	"github.com/br-lemes/golem/pkg/fight/group"
	"github.com/br-lemes/golem/pkg/models"
	"github.com/klauspost/compress/zstd"
)

// CACHE_VERSION / ACTION REQUIRED: increment when the combat optimizer,
// simulation, or cached data format changes for the same inputs.
const simulationCacheVersion = 1

var simulationEncoder = sync.OnceValues(func() (*zstd.Encoder, error) {
	return zstd.NewWriter(nil, zstd.WithEncoderConcurrency(1), zstd.WithEncoderLevel(zstd.SpeedFastest))
})

var simulationDecoder = sync.OnceValues(func() (*zstd.Decoder, error) {
	return zstd.NewReader(nil, zstd.WithDecoderConcurrency(1))
})

type groupSimulationInput struct {
	Fighters    []group.Fighter
	Monster     group.Monster
	Iterations  int
	Seed        int64
	Pessimistic bool
	MaxTurns    int
}

func simulateGroup(fighters []group.Fighter, monster group.Monster, iterations int, seed int64, pessimistic bool) group.Summary {
	options := group.SimulationOptions{
		Iterations: iterations,
		RNG:        rand.New(rand.NewSource(seed)).Float64,
		SkipLogs:   true,
	}
	if pessimistic {
		options.PlayerCriticalChance = new(0)
		options.MonsterCriticalChance = new(100)
	}
	return group.SimulateMany(fighters, monster, options)
}

type cachedWinrate struct {
	Wins   int
	Fights int
}

func cachedGroupWinrate(fighters []group.Fighter, monster group.Monster, iterations int, seed int64, pessimistic bool, batch *cache.CombatSimulationBatch) float32 {
	key, ok := groupSimulationCacheKey(groupSimulationInput{
		Fighters:    fighters,
		Monster:     monster,
		Iterations:  iterations,
		Seed:        seed,
		Pessimistic: pessimistic,
		MaxTurns:    group.MaxTurns,
	})
	if ok {
		stored, found := batch.Get("winrate:"+key, simulationCacheVersion)
		var result cachedWinrate
		if found && decodeSimulationData(stored.Score, &result) && result.Fights == max(iterations, 1) && result.Wins >= 0 && result.Wins <= result.Fights {
			return float32(result.Wins) * 100 / float32(result.Fights)
		}
	}
	summary := simulateGroup(fighters, monster, iterations, seed, pessimistic)
	if ok {
		encoded, valid := encodeSimulationData(cachedWinrate{
			Wins:   summary.Wins,
			Fights: len(summary.Results),
		})
		if valid {
			batch.Save(models.CombatSimulation{
				Key:     "winrate:" + key,
				Version: simulationCacheVersion,
				Score:   encoded,
			})
		}
	}
	return summary.Winrate
}

func encodeSimulationData(value any) ([]byte, bool) {
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, false
	}
	encoder, err := simulationEncoder()
	if err != nil {
		return nil, false
	}
	return encoder.EncodeAll(encoded, nil), true
}

func decodeSimulationData(encoded []byte, value any) bool {
	decoder, err := simulationDecoder()
	if err != nil {
		return false
	}
	encoded, err = decoder.DecodeAll(encoded, nil)
	if err != nil {
		return false
	}
	return json.Unmarshal(encoded, value) == nil
}

func groupSimulationCacheKey(input groupSimulationInput) (string, bool) {
	encoded, err := json.Marshal(input)
	if err != nil {
		return "", false
	}
	hash := sha256.Sum256(encoded)
	return hex.EncodeToString(hash[:]), true
}
