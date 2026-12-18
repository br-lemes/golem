package combat

import (
	"fmt"
	"maps"
	"math"
	"math/rand"
	"slices"
	"sort"
	"strings"

	"github.com/br-lemes/golem/pkg/catalog"
	"github.com/br-lemes/golem/pkg/fight/group"
	"github.com/br-lemes/golem/pkg/schemas"
)

type TeamResult struct {
	Winrate               float32      `json:"winrate"`
	AverageTurns          float32      `json:"average_turns"`
	AverageFinalHP        float32      `json:"average_final_hp"`
	AverageRaidDamage     *float64     `json:"average_raid_damage,omitempty"`
	AverageFightCooldown  float64      `json:"average_fight_cooldown"`
	EstimatedRestCooldown float64      `json:"estimated_rest_cooldown"`
	CycleCost             float64      `json:"cycle_seconds"`
	SurvivalSurplus       float64      `json:"survival_surplus"`
	XP                    *int         `json:"xp"`
	XPPerSecond           *float64     `json:"xp_per_second"`
	GoldPerSecond         *float64     `json:"gold_per_second"`
	ProspectingEfficiency *float64     `json:"prospecting_efficiency"`
	Validation            float32      `json:"validation"`
	Safe                  bool         `json:"safe"`
	Characters            []TeamMember `json:"characters"`
}

type TeamMember struct {
	Position                  int                `json:"position"`
	Name                      string             `json:"name"`
	Equipment                 map[string]string  `json:"equipment"`
	Utilities                 map[string]string  `json:"utilities,omitempty"`
	AverageUtilityConsumption map[string]float64 `json:"average_utility_consumption,omitempty"`
	AverageFinalHP            float64            `json:"average_final_hp"`
	Threat                    int                `json:"threat"`
	Wisdom                    int                `json:"wisdom"`
	Prospecting               int                `json:"prospecting"`
	XP                        *int               `json:"xp"`
	XPPerSecond               *float64           `json:"xp_per_second"`
	GoldPerSecond             *float64           `json:"gold_per_second"`
	ProspectingEfficiency     *float64           `json:"prospecting_efficiency"`
	Defeats                   int                `json:"defeats"`
}

type teamCandidate struct {
	loadouts []map[string]string
	score    teamScore
}

type teamScore struct {
	winrate float32
	turns   float32
	hp      float32
	damage  float64
	cycle   float64
}

func FindTeam(characters []schemas.CharacterSchema, monster schemas.MonsterSchema, options FightOptions) (TeamResult, error) {
	if len(characters) < 2 || len(characters) > 3 {
		return TeamResult{}, fmt.Errorf("team requires 2 or 3 characters")
	}
	requirements, err := parseUseRequirements(characters, options)
	if err != nil {
		return TeamResult{}, err
	}
	available, err := partyAvailable(characters)
	if err != nil {
		return TeamResult{}, err
	}
	if options.All {
		for _, item := range catalog.Items().All() {
			if item.Type != "tool" && item.Subtype != "tool" {
				available[item.Code] = max(available[item.Code], 2*len(characters))
			}
		}
	}
	for _, code := range options.With {
		available[code] = max(available[code], 2*len(characters))
	}
	for _, code := range options.Without {
		delete(available, code)
	}
	plans, err := usePlans(characters, options, available, requirements)
	if err != nil {
		return TeamResult{}, err
	}
	items := make([]schemas.ItemSchema, 0, len(available))
	for code, count := range available {
		item, found := catalog.Items().Get(code)
		if count > 0 && found && item.Subtype != "tool" {
			items = append(items, *item)
		}
	}
	sort.Slice(items, func(i, j int) bool { return items[i].Code < items[j].Code })
	items = nonDominatedParty(items, characters, available, options)
	choices := make([]map[string][]string, len(characters))
	for i, character := range characters {
		choices[i] = make(map[string][]string)
		for _, slot := range append(slices.Clone(simulationBestSlots), simulationBestUtilitySlots...) {
			choices[i][slot] = []string{""}
			for _, item := range items {
				if partyItemAllowed(character, item, options) && slices.Contains(fightItemSlots(item), slot) {
					choices[i][slot] = append(choices[i][slot], item.Code)
				}
			}
		}
	}
	search := teamSearch{
		characters: characters,
		monster:    monster,
		available:  available,
		options:    options,
		cache:      make(map[string]teamScore),
	}
	var best teamCandidate
	found := false
	for _, plan := range plans {
		candidate := search.findPlan(plan, choices)
		if !found || betterTeam(candidate.score, best.score) {
			best = candidate
			found = true
		}
	}
	return search.result(best.loadouts)
}

func (search *teamSearch) findPlan(plan []map[string]string, choices []map[string][]string) teamCandidate {
	beam := []teamCandidate{{loadouts: copyTeamLoadouts(plan)}}
	for _, slot := range simulationBestSlots {
		for i := range search.characters {
			if plan[i][slot] != "" {
				continue
			}
			beam = search.expand(beam, i, slot, choices[i][slot])
		}
	}
	var seeds []teamCandidate
	for _, seed := range search.roleSeeds(choices) {
		for i := range plan {
			maps.Copy(seed.loadouts[i], plan[i])
		}
		if partyLoadoutsAvailable(search.characters, seed.loadouts, search.available, search.options.AdeptRing) {
			seeds = append(seeds, seed)
		}
	}
	if len(seeds) > 0 {
		bestSeed := seeds[0]
		bestSeed.score = search.evaluate(bestSeed.loadouts, candidateSimulationIterations)
		for _, seed := range seeds[1:] {
			seed.score = search.evaluate(seed.loadouts, candidateSimulationIterations)
			if betterTeam(seed.score, bestSeed.score) {
				bestSeed = seed
			}
		}
		beam = append(beam, search.refine(bestSeed, choices, plan))
	}
	beam = append(beam, seeds...)
	best := search.finalist(beam)
	if best.score.winrate < 100 {
		beam = []teamCandidate{best}
		for _, slot := range simulationBestUtilitySlots {
			for i := range search.characters {
				if plan[i][slot] != "" {
					continue
				}
				beam = search.expand(beam, i, slot, choices[i][slot])
			}
		}
		best = search.finalist(beam)
	}
	return best
}

type teamSearch struct {
	characters []schemas.CharacterSchema
	monster    schemas.MonsterSchema
	available  map[string]int
	options    FightOptions
	cache      map[string]teamScore
}

func (search *teamSearch) fighters(loadouts []map[string]string) []group.Fighter {
	fighters := make([]group.Fighter, len(loadouts))
	for i, loadout := range loadouts {
		fighters[i] = simulationFighter(search.characters[i].Level, loadout)
		fighters[i].Name = search.characters[i].Name
	}
	return fighters
}

func (search *teamSearch) simulate(loadouts []map[string]string, iterations int, seed int64, pessimistic bool) group.Summary {
	options := group.SimulationOptions{
		Iterations: iterations,
		RNG:        rand.New(rand.NewSource(seed)).Float64,
		SkipLogs:   true,
	}
	if pessimistic {
		options.PlayerCriticalChance = new(0)
		options.MonsterCriticalChance = new(100)
	}
	return group.SimulateMany(search.fighters(loadouts), group.MonsterFromSchema(search.monster), options)
}

func (search *teamSearch) evaluate(loadouts []map[string]string, iterations int) teamScore {
	keys := make([]string, len(loadouts))
	for i, loadout := range loadouts {
		keys[i] = simulationLoadoutKey(loadout)
	}
	key := fmt.Sprintf("%d|%s", iterations, strings.Join(keys, "|"))
	score, ok := search.cache[key]
	if ok {
		return score
	}
	summary := search.simulate(loadouts, iterations, 1, false)
	metrics := group.Metrics(summary.Results)
	fighters := search.fighters(loadouts)
	cycle, err := group.TeamCycle(fighters, summary.Results)
	if err != nil {
		panic(fmt.Sprintf("invalid team simulation: %v", err))
	}
	score = teamScore{
		winrate: summary.Winrate,
		turns:   metrics.AverageTurns,
		hp:      metrics.AverageFinalHP,
		cycle:   cycle.AverageCycle,
	}
	target := group.MonsterFromSchema(search.monster)
	for _, fighter := range fighters {
		score.damage += group.EffectiveDamage(fighter, target)
	}
	search.cache[key] = score
	return score
}

func betterTeam(left, right teamScore) bool {
	if left.winrate != right.winrate {
		return left.winrate > right.winrate
	}
	if left.winrate == 0 {
		if left.damage != right.damage {
			return left.damage > right.damage
		}
		if left.turns != right.turns {
			return left.turns > right.turns
		}
	}
	if left.winrate > 0 && left.cycle != right.cycle {
		return left.cycle < right.cycle
	}
	if left.turns != right.turns {
		return left.turns < right.turns
	}
	return left.hp > right.hp
}

func copyTeamLoadouts(loadouts []map[string]string) []map[string]string {
	copied := make([]map[string]string, len(loadouts))
	for i, loadout := range loadouts {
		copied[i] = maps.Clone(loadout)
	}
	return copied
}

func (search *teamSearch) expand(beam []teamCandidate, character int, slot string, options []string) []teamCandidate {
	var expanded []teamCandidate
	for _, candidate := range beam {
		for _, code := range options {
			loadouts := copyTeamLoadouts(candidate.loadouts)
			loadouts[character][slot] = code
			if !partyLoadoutsAvailable(search.characters, loadouts, search.available, search.options.AdeptRing) {
				continue
			}
			expanded = append(expanded, teamCandidate{
				loadouts: loadouts,
				score:    search.evaluate(loadouts, candidateSimulationIterations),
			})
		}
	}
	sort.SliceStable(expanded, func(i, j int) bool { return betterTeam(expanded[i].score, expanded[j].score) })
	if len(expanded) > 20 {
		expanded = expanded[:20]
	}
	return expanded
}

func (search *teamSearch) roleSeeds(choices []map[string][]string) []teamCandidate {
	var seeds []teamCandidate
	for tank := -1; tank < len(search.characters); tank++ {
		for _, support := range []bool{false, true} {
			loadouts := search.roleSeed(choices, tank, support)
			if partyLoadoutsAvailable(search.characters, loadouts, search.available, search.options.AdeptRing) {
				seeds = append(seeds, teamCandidate{loadouts: loadouts})
			}
		}
	}
	return seeds
}

func (search *teamSearch) roleSeed(choices []map[string][]string, tank int, support bool) []map[string]string {
	available := maps.Clone(search.available)
	loadouts := make([]map[string]string, len(search.characters))
	for i, character := range search.characters {
		profile := "balanced"
		if i == tank {
			profile = "survival"
		}
		loadouts[i] = heuristicSimulationLoadout(choices[i], search.monster, available, "", profile)
		if support {
			effect := "healing_aura"
			if i == tank {
				effect = "healing"
			}
			rune := supportRune(choices[i]["rune"], available, effect)
			if rune != "" {
				loadouts[i]["rune"] = rune
			}
		}
		if !search.options.AdeptRing && !adeptRingAllowed(character, loadouts[i]) {
			limitAdeptRing(loadouts[i])
		}
		for _, code := range loadouts[i] {
			if code != "" {
				available[code]--
			}
		}
	}
	return loadouts
}

func supportRune(options []string, available map[string]int, effect string) string {
	code := ""
	value := 0
	for _, candidate := range options {
		item, found := catalog.Items().Get(candidate)
		if !found || available[candidate] < 1 || item.Effects == nil {
			continue
		}
		for _, itemEffect := range *item.Effects {
			if itemEffect.Code == effect && itemEffect.Value > value {
				code, value = candidate, itemEffect.Value
			}
		}
	}
	return code
}

func (search *teamSearch) refine(candidate teamCandidate, choices []map[string][]string, fixed []map[string]string) teamCandidate {
	for range 2 {
		for i := range search.characters {
			for _, slot := range simulationBestSlots {
				if fixed[i][slot] != "" {
					continue
				}
				best := candidate
				for _, code := range choices[i][slot] {
					loadouts := copyTeamLoadouts(candidate.loadouts)
					loadouts[i][slot] = code
					if !partyLoadoutsAvailable(search.characters, loadouts, search.available, search.options.AdeptRing) {
						continue
					}
					score := search.evaluate(loadouts, candidateSimulationIterations)
					if betterTeam(score, best.score) {
						best = teamCandidate{loadouts: loadouts, score: score}
					}
				}
				candidate = best
			}
		}
	}
	return candidate
}

func (search *teamSearch) finalist(candidates []teamCandidate) teamCandidate {
	best := candidates[0]
	best.score = search.evaluate(best.loadouts, finalSimulationIterations)
	for _, candidate := range candidates[1:] {
		candidate.score = search.evaluate(candidate.loadouts, finalSimulationIterations)
		if betterTeam(candidate.score, best.score) {
			best = candidate
		}
	}
	return best
}

func (search *teamSearch) result(loadouts []map[string]string) (TeamResult, error) {
	summary := search.simulate(loadouts, finalSimulationIterations, 1, false)
	validation := search.simulate(loadouts, validationIterations, 2, false)
	pessimistic := search.simulate(loadouts, finalSimulationIterations, 1, true)
	fighters := search.fighters(loadouts)
	metrics := group.PerCharacterMetrics(fighters, summary.Results)
	finalHP := averagePostCombatHP(fighters, summary.Results)
	cycle, err := group.TeamCycle(fighters, summary.Results)
	if err != nil {
		return TeamResult{}, err
	}
	result := TeamResult{
		Winrate:               summary.Winrate,
		AverageTurns:          group.Metrics(summary.Results).AverageTurns,
		AverageFightCooldown:  cycle.AverageFightCooldown,
		EstimatedRestCooldown: cycle.AverageRestCooldown,
		CycleCost:             cycle.AverageCycle,
		Validation:            validation.Winrate,
		Safe:                  pessimistic.Winrate == 100,
		Characters:            make([]TeamMember, len(loadouts)),
	}
	if search.monster.Type == "raid_boss" {
		result.AverageRaidDamage = averageRaidDamage(float64(search.monster.Hp), summary.Results)
	}
	for _, hp := range finalHP {
		result.AverageFinalHP += float32(hp)
	}
	for _, fight := range summary.Results {
		if !fight.Win {
			continue
		}
		for i, fighter := range fighters {
			hp := fight.FinalHP[i]
			if hp <= 0 {
				hp = 1
			}
			result.SurvivalSurplus += math.Min(hp, float64(fighter.Stats.HP)) / float64(fighter.Stats.HP)
		}
	}
	if cycle.Wins > 0 {
		result.SurvivalSurplus /= float64(cycle.Wins * len(fighters))
	}
	for i := range fighters {
		wisdom, _ := simulationLoadoutMeta(search.characters[i], loadouts[i])
		fighters[i].Stats.Wisdom = wisdom
	}
	regularRewards := search.monster.Type != "raid_boss"
	if regularRewards {
		result.XP = new(0)
		result.XPPerSecond = new(0.0)
		result.GoldPerSecond = new(0.0)
		result.ProspectingEfficiency = new(0.0)
	}
	for i, loadout := range loadouts {
		wisdom, prospecting := simulationLoadoutMeta(search.characters[i], loadout)
		member := TeamMember{
			Position:       i + 1,
			Name:           search.characters[i].Name,
			Equipment:      make(map[string]string),
			Utilities:      make(map[string]string),
			Defeats:        metrics[i].Defeats,
			AverageFinalHP: finalHP[i],
			Threat:         fighters[i].Stats.Threat,
			Wisdom:         wisdom,
			Prospecting:    prospecting,
		}
		if regularRewards {
			xp, err := group.CombatXP(fighters, i, search.monster)
			if err != nil {
				return TeamResult{}, err
			}
			member.XP = new(xp)
			member.XPPerSecond = new(0.0)
			member.GoldPerSecond = new(0.0)
			member.ProspectingEfficiency = new(0.0)
			*result.XP += xp
			if cycle.Wins > 0 {
				*member.XPPerSecond = float64(xp) / cycle.AverageCycle
				*member.GoldPerSecond = (float64(search.monster.MinGold) + float64(search.monster.MaxGold)) / 2 / cycle.AverageCycle
				*member.ProspectingEfficiency = (1 + float64(prospecting)/1000) / cycle.AverageCycle
				*result.XPPerSecond += *member.XPPerSecond
				*result.GoldPerSecond += *member.GoldPerSecond
				*result.ProspectingEfficiency += *member.ProspectingEfficiency
			}
		}
		for slot, code := range loadout {
			if code == "" {
				continue
			}
			if slot == "utility1" || slot == "utility2" {
				member.Utilities[slot] = code
			} else {
				member.Equipment[slot] = code
			}
		}
		for slot, code := range metrics[i].UtilityCodes {
			if code != "" {
				if member.AverageUtilityConsumption == nil {
					member.AverageUtilityConsumption = make(map[string]float64)
				}
				member.AverageUtilityConsumption[code] += metrics[i].AverageConsumption[slot]
			}
		}
		result.Characters[i] = member
	}
	return result, nil
}

func averageRaidDamage(initialHP float64, results []group.Result) *float64 {
	var damage float64
	wins := 0
	for _, result := range results {
		if result.Win {
			damage += initialHP - result.MonsterFinalHP
			wins++
		}
	}
	if wins == 0 {
		return nil
	}
	return new(damage / float64(wins))
}
