package group

import (
	"fmt"
	"math"

	"github.com/br-lemes/golem/pkg/schemas"
)

const MaxTurns = 100

type SimulationOptions struct {
	Iterations            int
	RNG                   RNG
	SkipLogs              bool
	PlayerCriticalChance  *int
	MonsterCriticalChance *int
}

type Summary struct {
	Results []Result
	Wins    int
	Losses  int
	Winrate float32
}

type SimulationMetrics struct {
	AverageTurns   float32
	AverageFinalHP float32
}

func SimulateMany(fighters []Fighter, monster Monster, options SimulationOptions) Summary {
	if options.Iterations < 1 {
		options.Iterations = 1
	}
	summary := Summary{Results: make([]Result, 0, options.Iterations)}
	if options.PlayerCriticalChance != nil {
		fighters = append([]Fighter(nil), fighters...)
		for i := range fighters {
			fighters[i].Stats.CriticalStrike = *options.PlayerCriticalChance
		}
	}
	if options.MonsterCriticalChance != nil {
		monster.Stats.CriticalStrike = *options.MonsterCriticalChance
	}
	for range options.Iterations {
		combat := NewCombat(fighters, monster, options.RNG)
		combat.SkipLogs = options.SkipLogs
		result := combat.Run(MaxTurns)
		if options.SkipLogs {
			result.Logs = nil
		}
		summary.Results = append(summary.Results, result)
		if result.Win {
			summary.Wins++
		} else {
			summary.Losses++
		}
	}
	summary.Winrate = float32(summary.Wins) * 100 / float32(options.Iterations)
	return summary
}

type CharacterMetrics struct {
	AverageFinalHP     float64
	UtilityCodes       [2]string
	AverageConsumption [2]float64
	Defeats            int
}

func PerCharacterMetrics(fighters []Fighter, results []Result) []CharacterMetrics {
	if ValidateMetricsInputs(fighters, results) != nil {
		return nil
	}
	metrics := make([]CharacterMetrics, len(fighters))
	for i := range fighters {
		metrics[i].UtilityCodes = fighters[i].UtilityCodes
	}
	if len(results) == 0 {
		return metrics
	}
	for _, result := range results {
		for i := range fighters {
			if i < len(result.FinalHP) {
				metrics[i].AverageFinalHP += result.FinalHP[i]
				if result.FinalHP[i] <= 0 {
					metrics[i].Defeats++
				}
			}
			if i < len(result.UtilityQuantities) {
				for slot := range 2 {
					metrics[i].AverageConsumption[slot] += float64(fighters[i].UtilityQuantities[slot] - result.UtilityQuantities[i][slot])
				}
			}
		}
	}
	for i := range metrics {
		metrics[i].AverageFinalHP /= float64(len(results))
		for slot := range 2 {
			metrics[i].AverageConsumption[slot] /= float64(len(results))
		}
	}
	return metrics
}

func ValidateMetricsInputs(fighters []Fighter, results []Result) error {
	for index, result := range results {
		if len(result.FinalHP) != len(fighters) || len(result.UtilityQuantities) != len(fighters) {
			return fmt.Errorf("result %d does not match %d fighters", index, len(fighters))
		}
		for i, fighter := range fighters {
			for slot := range 2 {
				remaining := result.UtilityQuantities[i][slot]
				if remaining < 0 || remaining > fighter.UtilityQuantities[slot] {
					return fmt.Errorf("result %d character %d utility %d has invalid quantity", index, i, slot+1)
				}
			}
		}
	}
	return nil
}

func CombatXP(fighters []Fighter, index int, monster schemas.MonsterSchema) (int, error) {
	if len(fighters) == 0 || index < 0 || index >= len(fighters) {
		return 0, fmt.Errorf("invalid character index or empty group")
	}
	level := 0
	for _, fighter := range fighters {
		if fighter.Level < 1 {
			return 0, fmt.Errorf("invalid character level: %d", fighter.Level)
		}
		level += fighter.Level
	}
	level /= len(fighters)
	penalty := 1.0
	if level-monster.Level > 10 {
		penalty = 0
	} else if level-monster.Level > 5 {
		penalty = 0.7
	}
	multiplier := 1.0
	switch monster.Type {
	case "elite":
		multiplier = 1.4
	case "boss", "raid_boss":
		multiplier = 2
	}
	base := float64(monster.Level)/float64(level)*20 + float64(monster.Hp)*0.04
	return int(math.Round(base * penalty * multiplier * (1 + float64(fighters[index].Stats.Wisdom)*0.001))), nil
}

func EffectiveDamage(fighter Fighter, monster Monster) float64 {
	// This approximation excludes combat effects and random outcomes.
	attacks := [4]int{
		fighter.Stats.AttackFire,
		fighter.Stats.AttackEarth,
		fighter.Stats.AttackWater,
		fighter.Stats.AttackAir,
	}
	bonuses := [4]int{
		fighter.Stats.DmgFire,
		fighter.Stats.DmgEarth,
		fighter.Stats.DmgWater,
		fighter.Stats.DmgAir,
	}
	resistances := [4]int{
		monster.Stats.ResFire,
		monster.Stats.ResEarth,
		monster.Stats.ResWater,
		monster.Stats.ResAir,
	}
	total := 0.0
	for i := range attacks {
		total += float64(attacks[i]) * (1 + float64(fighter.Stats.Dmg+bonuses[i])/100) * math.Max(0, 1-float64(resistances[i])/100)
	}
	return total
}

type SoloCycleMetrics struct {
	Wins                 int
	AverageFightCooldown float64
	AverageRestCooldown  float64
	AverageCycle         float64
}

func TeamCycle(fighters []Fighter, results []Result) (SoloCycleMetrics, error) {
	// Rest is parallel; defeated members return at 1 HP.
	var metrics SoloCycleMetrics
	if len(fighters) == 0 {
		return metrics, fmt.Errorf("team must contain a character")
	}
	haste := 0
	for _, fighter := range fighters {
		if fighter.Stats.HP <= 0 {
			return metrics, fmt.Errorf("character maximum HP must be positive")
		}
		haste += fighter.Stats.Haste
	}
	averageHaste := math.Round(float64(haste) / float64(len(fighters)))
	for index, result := range results {
		if len(result.FinalHP) != len(fighters) {
			return SoloCycleMetrics{}, fmt.Errorf("result %d does not match team", index)
		}
		if !result.Win {
			continue
		}
		metrics.Wins++
		metrics.AverageFightCooldown += math.Max(5, math.Round(float64(result.Turns*2)*(1-averageHaste/100)))
		longestRest := 0.0
		for i, fighter := range fighters {
			hp := result.FinalHP[i]
			if hp <= 0 {
				hp = 1
			}
			maxHP := float64(fighter.Stats.HP)
			missing := maxHP - math.Min(hp, maxHP)
			if missing > 0 {
				longestRest = math.Max(longestRest, math.Max(3, math.Ceil(missing/maxHP*100)))
			}
		}
		metrics.AverageRestCooldown += longestRest
	}
	if metrics.Wins > 0 {
		metrics.AverageFightCooldown /= float64(metrics.Wins)
		metrics.AverageRestCooldown /= float64(metrics.Wins)
		metrics.AverageCycle = metrics.AverageFightCooldown + metrics.AverageRestCooldown
	}
	return metrics, nil
}

func SoloCycle(fighter Fighter, results []Result) (SoloCycleMetrics, error) {
	// Assume rest after every victory; exclude food, travel and replenishment.
	var metrics SoloCycleMetrics
	if fighter.Stats.HP <= 0 {
		return metrics, fmt.Errorf("character maximum HP must be positive")
	}
	for index, result := range results {
		if len(result.FinalHP) != 1 {
			return SoloCycleMetrics{}, fmt.Errorf("result %d must contain one character", index)
		}
		if !result.Win {
			continue
		}
		metrics.Wins++
		cooldown := math.Max(5, math.Round(float64(result.Turns*2)*(1-float64(fighter.Stats.Haste)/100)))
		metrics.AverageFightCooldown += cooldown
		maxHP := float64(fighter.Stats.HP)
		missing := maxHP - math.Min(result.FinalHP[0], maxHP)
		if missing > 0 {
			metrics.AverageRestCooldown += math.Max(3, math.Ceil(missing/maxHP*100))
		}
	}
	if metrics.Wins > 0 {
		metrics.AverageFightCooldown /= float64(metrics.Wins)
		metrics.AverageRestCooldown /= float64(metrics.Wins)
		metrics.AverageCycle = metrics.AverageFightCooldown + metrics.AverageRestCooldown
	}
	return metrics, nil
}

type SoloPerformanceMetrics struct {
	Cycle           SoloCycleMetrics
	XP              int
	XPPerSecond     float64
	GoldPerSecond   float64
	DamageSurplus   float64
	SurvivalSurplus float64
}

func SoloPerformance(fighter Fighter, monster schemas.MonsterSchema, results []Result) (SoloPerformanceMetrics, error) {
	var metrics SoloPerformanceMetrics
	cycle, err := SoloCycle(fighter, results)
	if err != nil {
		return metrics, err
	}
	xp, err := CombatXP([]Fighter{fighter}, 0, monster)
	if err != nil {
		return metrics, err
	}
	metrics.Cycle, metrics.XP = cycle, xp
	if cycle.Wins == 0 {
		return metrics, nil
	}
	var turns, hp float64
	for _, result := range results {
		if result.Win {
			turns += float64(result.Turns)
			hp += math.Min(result.FinalHP[0], float64(fighter.Stats.HP))
		}
	}
	turns /= float64(cycle.Wins)
	hp /= float64(cycle.Wins)
	metrics.DamageSurplus = EffectiveDamage(fighter, MonsterFromSchema(monster))*turns - float64(monster.Hp)
	metrics.SurvivalSurplus = hp / float64(fighter.Stats.HP)
	metrics.XPPerSecond = float64(xp) / cycle.AverageCycle
	metrics.GoldPerSecond = (float64(monster.MinGold) + float64(monster.MaxGold)) / 2 / cycle.AverageCycle
	return metrics, nil
}

func Metrics(results []Result) SimulationMetrics {
	metrics := SimulationMetrics{}
	for _, result := range results {
		metrics.AverageTurns += float32(result.Turns)
		for _, hp := range result.FinalHP {
			metrics.AverageFinalHP += float32(hp)
		}
	}
	if len(results) > 0 {
		metrics.AverageTurns /= float32(len(results))
		metrics.AverageFinalHP /= float32(len(results))
	}
	return metrics
}
