package combat

import (
	"math"

	"github.com/br-lemes/golem/pkg/fight/group"
)

func averagePostCombatHP(fighters []group.Fighter, results []group.Result) []float64 {
	averages := make([]float64, len(fighters))
	if len(results) == 0 {
		return averages
	}
	for _, result := range results {
		for i, fighter := range fighters {
			hp := math.Max(1, result.FinalHP[i])
			averages[i] += math.Min(hp, float64(fighter.Stats.HP))
		}
	}
	for i := range averages {
		averages[i] /= float64(len(results))
	}
	return averages
}
