package combat

import (
	"fmt"

	"github.com/br-lemes/golem/pkg/fight/group"
	"github.com/br-lemes/golem/pkg/schemas"
)

type UtilityRequirements struct {
	Maximum [][2]int
}

func AnalyzeUtilityRequirements(characters []schemas.CharacterSchema, loadouts []map[string]string, monster schemas.MonsterSchema, limits [][2]int) (UtilityRequirements, error) {
	if len(characters) == 0 || len(characters) != len(loadouts) || len(characters) != len(limits) {
		return UtilityRequirements{}, fmt.Errorf("invalid utility analysis team")
	}
	fighters := make([]group.Fighter, len(characters))
	for i, character := range characters {
		fighters[i] = simulationFighter(character.Level, loadouts[i])
		fighters[i].Name = character.Name
	}
	maximum := make([][2]int, len(fighters))
	target := group.MonsterFromSchema(monster)
	for _, sample := range []struct {
		seed        int64
		pessimistic bool
	}{
		{1, false},
		{2, false},
		{1, true},
	} {
		summary := simulateGroup(fighters, target, finalSimulationIterations, sample.seed, sample.pessimistic)
		for _, fight := range summary.Results {
			for i, fighter := range fighters {
				for slot, quantity := range fighter.UtilityQuantities {
					consumed := quantity - fight.UtilityQuantities[i][slot]
					maximum[i][slot] = max(maximum[i][slot], consumed)
				}
			}
		}
	}
	for i, fighter := range fighters {
		for slot, code := range fighter.UtilityCodes {
			if code == "" {
				continue
			}
			if limits[i][slot] < 1 || limits[i][slot] > 100 {
				return UtilityRequirements{}, fmt.Errorf("utility%d limit must be between 1 and 100", slot+1)
			}
			if maximum[i][slot] > limits[i][slot] {
				return UtilityRequirements{}, fmt.Errorf("%s: utility%d %s consumed up to %d in one simulated fight, exceeding limit %d", characters[i].Name, slot+1, code, maximum[i][slot], limits[i][slot])
			}
		}
	}
	return UtilityRequirements{Maximum: maximum}, nil
}
