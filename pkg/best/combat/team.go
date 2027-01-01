package combat

import (
	"fmt"
	"maps"
	"math"
	"slices"
	"sort"
	"strings"

	"github.com/br-lemes/golem/pkg/cache"
	"github.com/br-lemes/golem/pkg/catalog"
	"github.com/br-lemes/golem/pkg/fight/group"
	"github.com/br-lemes/golem/pkg/models"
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
	Unowned               []string     `json:"unowned_equipment,omitempty"`
	Characters            []TeamMember `json:"characters"`
}

type TeamMember struct {
	Position                  int                `json:"position"`
	Name                      string             `json:"name"`
	Equipment                 map[string]string  `json:"equipment"`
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
	winrate         float32
	turns           float32
	hp              float32
	damage          float64
	progress        float64
	raidDamage      float64
	damageSurplus   float64
	survivalSurplus float64
	cycle           float64
	uniqueThreat    bool
	raid            bool
	details         *teamDetails
}

type teamDetails struct {
	Metrics         []group.CharacterMetrics
	FinalHP         []float64
	Cycle           group.SoloCycleMetrics
	RaidDamage      *float64
	SurvivalSurplus float64
}

type cachedTeamScore struct {
	Winrate         float32
	Turns           float32
	HP              float32
	Damage          float64
	Progress        float64
	RaidDamage      float64
	DamageSurplus   float64
	SurvivalSurplus float64
	Cycle           float64
	UniqueThreat    bool
	Raid            bool
	Wins            int
	Fights          int
	Details         *teamDetails
}

func FindTeam(characters []schemas.CharacterSchema, monster schemas.MonsterSchema, options FightOptions) (TeamResult, error) {
	if len(characters) < 1 || len(characters) > 3 {
		return TeamResult{}, fmt.Errorf("team requires 1 to 3 characters")
	}
	requirements, err := parseUseRequirements(characters, options)
	if err != nil {
		return TeamResult{}, err
	}
	available, err := partyAvailable(characters)
	if err != nil {
		return TeamResult{}, err
	}
	owned := maps.Clone(available)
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
	batch := cache.NewCombatSimulationBatch()
	defer batch.Close()
	search := teamSearch{
		characters: characters,
		monster:    monster,
		available:  available,
		options:    options,
		cache:      make(map[string]teamScore),
		batch:      batch,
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
	result, err := search.result(best.loadouts)
	if err != nil {
		return result, err
	}
	result.Unowned = teamUnownedEquipment(result.Characters, owned)
	return result, nil
}

func teamUnownedEquipment(characters []TeamMember, owned map[string]int) []string {
	required := make(map[string]int)
	unowned := make(map[string]bool)
	for _, character := range characters {
		for slot, code := range character.Equipment {
			if code == "" {
				continue
			}
			if slot == "utility1" || slot == "utility2" {
				if owned[code] < 1 {
					unowned[code] = true
				}
			} else {
				required[code]++
			}
		}
	}
	for code, quantity := range required {
		if quantity > owned[code] {
			unowned[code] = true
		}
	}
	result := make([]string, 0, len(unowned))
	for code := range unowned {
		result = append(result, code)
	}
	sort.Strings(result)
	return result
}

func (search *teamSearch) findPlan(plan []map[string]string, choices []map[string][]string) teamCandidate {
	search.weaponChoices = choices
	search.weaponTarget = search.maxTeamWeapons(copyTeamLoadouts(plan), 0)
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
		if teamWeaponCount(seed.loadouts) != search.weaponTarget {
			continue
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
			if betterTeamSearch(seed.score, bestSeed.score) {
				bestSeed = seed
			}
		}
		beam = append(beam, search.refine(bestSeed, choices, plan, betterTeamSearch))
		if search.monster.Type != "raid_boss" {
			originalSeed := seeds[0]
			originalSeed.score = search.evaluate(originalSeed.loadouts, candidateSimulationIterations)
			for _, seed := range seeds[1:] {
				seed.score = search.evaluate(seed.loadouts, candidateSimulationIterations)
				if betterOriginalTeam(seed.score, originalSeed.score) {
					originalSeed = seed
				}
			}
			beam = append(beam, search.refine(originalSeed, choices, plan, betterOriginalTeam))
		}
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
		refined := best
		refined.score = search.evaluate(refined.loadouts, candidateSimulationIterations)
		refined = search.refine(refined, choices, plan, betterTeamSearch)
		best = search.finalist([]teamCandidate{best, refined})
	}
	return best
}

type teamSearch struct {
	characters    []schemas.CharacterSchema
	monster       schemas.MonsterSchema
	available     map[string]int
	options       FightOptions
	cache         map[string]teamScore
	batch         *cache.CombatSimulationBatch
	weaponChoices []map[string][]string
	weaponTarget  int
}

func teamWeaponCount(loadouts []map[string]string) int {
	count := 0
	for _, loadout := range loadouts {
		if loadout["weapon"] != "" {
			count++
		}
	}
	return count
}

func (search *teamSearch) maxTeamWeapons(loadouts []map[string]string, index int) int {
	if index == len(loadouts) {
		return teamWeaponCount(loadouts)
	}
	if loadouts[index]["weapon"] != "" {
		return search.maxTeamWeapons(loadouts, index+1)
	}
	best := search.maxTeamWeapons(loadouts, index+1)
	limit := teamWeaponCount(loadouts)
	for _, loadout := range loadouts[index:] {
		if loadout["weapon"] == "" {
			limit++
		}
	}
	if best == limit {
		return best
	}
	for _, code := range search.weaponChoices[index]["weapon"] {
		if code == "" {
			continue
		}
		loadouts[index]["weapon"] = code
		if partyLoadoutsAvailable(search.characters, loadouts, search.available, search.options.AdeptRing) {
			best = max(best, search.maxTeamWeapons(loadouts, index+1))
		}
		if best == limit {
			break
		}
	}
	delete(loadouts[index], "weapon")
	return best
}

func (search *teamSearch) fighters(loadouts []map[string]string) []group.Fighter {
	fighters := make([]group.Fighter, len(loadouts))
	for i, loadout := range loadouts {
		fighters[i] = simulationFighter(search.characters[i].Level, loadout)
		fighters[i].Name = search.characters[i].Name
	}
	return fighters
}

func (search *teamSearch) evaluate(loadouts []map[string]string, iterations int) teamScore {
	if search.cache == nil {
		search.cache = make(map[string]teamScore)
	}
	keys := make([]string, len(loadouts))
	for i, loadout := range loadouts {
		keys[i] = simulationLoadoutKey(loadout)
	}
	key := fmt.Sprintf("%d|%s", iterations, strings.Join(keys, "|"))
	score, ok := search.cache[key]
	if ok {
		return score
	}
	fighters := search.fighters(loadouts)
	target := group.MonsterFromSchema(search.monster)
	scoreKey, validKey := groupSimulationCacheKey(groupSimulationInput{
		Fighters:   fighters,
		Monster:    target,
		Iterations: iterations,
		Seed:       1,
		MaxTurns:   group.MaxTurns,
	})
	if validKey {
		stored, found := search.batch.Get("team-score:"+scoreKey, simulationCacheVersion)
		var cached cachedTeamScore
		if found && decodeSimulationData(stored.Score, &cached) && cached.Fights == max(iterations, 1) && cached.Wins >= 0 && cached.Wins <= cached.Fights && cached.Raid == (search.monster.Type == "raid_boss") && cached.Winrate == float32(cached.Wins)*100/float32(cached.Fights) && (iterations != finalSimulationIterations || validTeamDetails(cached.Details, len(fighters))) {
			score = teamScore{
				winrate:         cached.Winrate,
				turns:           cached.Turns,
				hp:              cached.HP,
				damage:          cached.Damage,
				progress:        cached.Progress,
				raidDamage:      cached.RaidDamage,
				damageSurplus:   cached.DamageSurplus,
				survivalSurplus: cached.SurvivalSurplus,
				cycle:           cached.Cycle,
				uniqueThreat:    cached.UniqueThreat,
				raid:            cached.Raid,
				details:         cached.Details,
			}
			search.cache[key] = score
			return score
		}
	}
	summary := simulateGroup(fighters, target, iterations, 1, false)
	metrics := group.Metrics(summary.Results)
	cycle, err := group.TeamCycle(fighters, summary.Results)
	if err != nil {
		panic(fmt.Sprintf("invalid team simulation: %v", err))
	}
	score = teamScore{
		winrate: summary.Winrate,
		turns:   metrics.AverageTurns,
		hp:      metrics.AverageFinalHP,
		cycle:   cycle.AverageCycle,
		raid:    search.monster.Type == "raid_boss",
	}
	var winningTurns float64
	for _, fight := range summary.Results {
		score.progress += float64(search.monster.Hp) - fight.MonsterFinalHP
		if fight.Win {
			score.raidDamage += float64(search.monster.Hp) - fight.MonsterFinalHP
			winningTurns += float64(fight.Turns)
			weakest := 1.0
			for i, fighter := range fighters {
				weakest = math.Min(weakest, math.Max(0, fight.FinalHP[i])/float64(fighter.Stats.HP))
			}
			score.survivalSurplus += weakest
		}
	}
	score.progress /= float64(len(summary.Results))
	if summary.Wins > 0 {
		score.raidDamage /= float64(summary.Wins)
		score.survivalSurplus /= float64(summary.Wins)
	}
	maxThreat := fighters[0].Stats.Threat
	highestCount := 0
	for _, fighter := range fighters {
		score.damage += group.EffectiveDamage(fighter, target)
		if fighter.Stats.Threat > maxThreat {
			maxThreat = fighter.Stats.Threat
			highestCount = 0
		}
		if fighter.Stats.Threat == maxThreat {
			highestCount++
		}
	}
	score.uniqueThreat = highestCount == 1
	turns := float64(metrics.AverageTurns)
	if summary.Wins > 0 {
		turns = winningTurns / float64(summary.Wins)
	}
	score.damageSurplus = score.damage*turns - float64(search.monster.Hp)
	if iterations == finalSimulationIterations {
		score.details = makeTeamDetails(fighters, search.monster, summary, cycle)
	}
	search.cache[key] = score
	if validKey {
		encoded, ok := encodeSimulationData(cachedTeamScore{
			Winrate:         score.winrate,
			Turns:           score.turns,
			HP:              score.hp,
			Damage:          score.damage,
			Progress:        score.progress,
			RaidDamage:      score.raidDamage,
			DamageSurplus:   score.damageSurplus,
			SurvivalSurplus: score.survivalSurplus,
			Cycle:           score.cycle,
			UniqueThreat:    score.uniqueThreat,
			Raid:            score.raid,
			Wins:            summary.Wins,
			Fights:          len(summary.Results),
			Details:         score.details,
		})
		if ok {
			search.batch.Save(models.CombatSimulation{
				Key:     "team-score:" + scoreKey,
				Version: simulationCacheVersion,
				Score:   encoded,
			})
		}
	}
	return score
}

func validTeamDetails(details *teamDetails, fighters int) bool {
	return details != nil && len(details.Metrics) == fighters && len(details.FinalHP) == fighters
}

func makeTeamDetails(fighters []group.Fighter, monster schemas.MonsterSchema, summary group.Summary, cycle group.SoloCycleMetrics) *teamDetails {
	details := &teamDetails{
		Metrics: group.PerCharacterMetrics(fighters, summary.Results),
		FinalHP: averagePostCombatHP(fighters, summary.Results),
		Cycle:   cycle,
	}
	if monster.Type == "raid_boss" {
		details.RaidDamage = averageRaidDamage(float64(monster.Hp), summary.Results)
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
			details.SurvivalSurplus += math.Min(hp, float64(fighter.Stats.HP)) / float64(fighter.Stats.HP)
		}
	}
	if cycle.Wins > 0 {
		details.SurvivalSurplus /= float64(cycle.Wins * len(fighters))
	}
	return details
}

func betterTeamSearch(left, right teamScore) bool {
	if left.winrate != right.winrate {
		return left.winrate > right.winrate
	}
	if left.winrate > 0 {
		if left.raid && left.raidDamage != right.raidDamage {
			return left.raidDamage > right.raidDamage
		}
		if !left.raid && left.cycle != right.cycle {
			return left.cycle < right.cycle
		}
	} else if left.raid && left.uniqueThreat != right.uniqueThreat {
		return left.uniqueThreat
	}
	if left.damageSurplus != right.damageSurplus {
		return left.damageSurplus > right.damageSurplus
	}
	if left.survivalSurplus != right.survivalSurplus {
		return left.survivalSurplus > right.survivalSurplus
	}
	return betterTeam(left, right)
}

func betterTeam(left, right teamScore) bool {
	if left.winrate != right.winrate {
		return left.winrate > right.winrate
	}
	if left.winrate == 0 {
		if !left.raid && left.progress != right.progress {
			return left.progress > right.progress
		}
		if left.raid && left.uniqueThreat != right.uniqueThreat {
			return left.uniqueThreat
		}
		if left.turns != right.turns {
			return left.turns > right.turns
		}
		if left.damage != right.damage {
			return left.damage > right.damage
		}
	}
	if left.winrate > 0 && left.raid && left.raidDamage != right.raidDamage {
		return left.raidDamage > right.raidDamage
	}
	if left.winrate > 0 && !left.raid && left.cycle != right.cycle {
		return left.cycle < right.cycle
	}
	if left.turns != right.turns {
		return left.turns < right.turns
	}
	return left.hp > right.hp
}

func betterOriginalTeam(left, right teamScore) bool {
	if left.winrate == 0 && right.winrate == 0 {
		if left.damage != right.damage {
			return left.damage > right.damage
		}
		if left.turns != right.turns {
			return left.turns > right.turns
		}
		return left.hp > right.hp
	}
	return betterTeam(left, right)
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
			if slot == "weapon" && search.maxTeamWeapons(loadouts, character+1) < search.weaponTarget {
				continue
			}
			expanded = append(expanded, teamCandidate{
				loadouts: loadouts,
				score:    search.evaluate(loadouts, candidateSimulationIterations),
			})
		}
	}
	return selectTeamBeam(expanded, search.monster.Type != "raid_boss")
}

func selectTeamBeam(candidates []teamCandidate, diversify bool) []teamCandidate {
	sort.SliceStable(candidates, func(i, j int) bool { return betterTeamSearch(candidates[i].score, candidates[j].score) })
	if len(candidates) <= 20 {
		return candidates
	}
	if !diversify {
		return candidates[:20]
	}
	selected := append([]teamCandidate(nil), candidates[:10]...)
	remaining := append([]teamCandidate(nil), candidates[10:]...)
	sort.SliceStable(remaining, func(i, j int) bool {
		left, right := remaining[i].score, remaining[j].score
		if left.winrate != right.winrate {
			return left.winrate > right.winrate
		}
		if left.winrate == 0 && left.turns != right.turns {
			return left.turns > right.turns
		}
		return betterTeamSearch(left, right)
	})
	return append(selected, remaining[:10]...)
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

func (search *teamSearch) refine(candidate teamCandidate, choices []map[string][]string, fixed []map[string]string, better func(teamScore, teamScore) bool) teamCandidate {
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
					if slot == "weapon" && teamWeaponCount(loadouts) < search.weaponTarget {
						continue
					}
					score := search.evaluate(loadouts, candidateSimulationIterations)
					if better(score, best.score) {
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
	fighters := search.fighters(loadouts)
	score := search.evaluate(loadouts, finalSimulationIterations)
	details := score.details
	target := group.MonsterFromSchema(search.monster)
	validation := cachedGroupWinrate(fighters, target, validationIterations, 2, false, search.batch)
	pessimistic := cachedGroupWinrate(fighters, target, finalSimulationIterations, 1, true, search.batch)
	metrics := details.Metrics
	finalHP := details.FinalHP
	cycle := details.Cycle
	result := TeamResult{
		Winrate:               score.winrate,
		AverageTurns:          score.turns,
		AverageFightCooldown:  cycle.AverageFightCooldown,
		EstimatedRestCooldown: cycle.AverageRestCooldown,
		CycleCost:             cycle.AverageCycle,
		Validation:            validation,
		Safe:                  pessimistic == 100,
		Characters:            make([]TeamMember, len(loadouts)),
		AverageRaidDamage:     details.RaidDamage,
		SurvivalSurplus:       details.SurvivalSurplus,
	}
	for _, hp := range finalHP {
		result.AverageFinalHP += float32(hp)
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
		normalizeLoadoutSlots(loadout)
		sortEquivalentSlots(loadout)
		sortEquivalentUtilities(loadout)
		member := TeamMember{
			Position:       i + 1,
			Name:           search.characters[i].Name,
			Equipment:      loadout,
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
