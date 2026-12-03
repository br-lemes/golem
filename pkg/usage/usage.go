package usage

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/br-lemes/golem/pkg/best"
	"github.com/br-lemes/golem/pkg/cache"
	"github.com/br-lemes/golem/pkg/catalog"
	"github.com/br-lemes/golem/pkg/console"
	"github.com/br-lemes/golem/pkg/models"
	"github.com/br-lemes/golem/pkg/schemas"
)

type Evaluation struct {
	Needed      bool                       `json:"needed"`
	Transitions []string                   `json:"transitions,omitempty"`
	Monsters    map[string]string          `json:"monsters,omitempty"`
	Effects     []string                   `json:"effects,omitempty"`
	Cycles      map[string]CycleComparison `json:"cycle_seconds,omitempty"`
	Average     *CycleAverage              `json:"cycle_average,omitempty"`
}

type CycleComparison struct {
	WithoutItem float32  `json:"without_item"`
	WithItem    float32  `json:"with_item"`
	Delta       float32  `json:"delta"`
	Percent     *float32 `json:"percent"`
}

type CycleAverage struct {
	WithoutItem        float32  `json:"without_item"`
	WithItem           float32  `json:"with_item"`
	Delta              float32  `json:"delta"`
	Percent            *float32 `json:"percent"`
	ComparableMonsters int      `json:"comparable_monsters"`
}

type combatResult struct {
	Winrate        float32           `json:"winrate"`
	CycleSeconds   float32           `json:"cycle_seconds"`
	FinalEquipment map[string]string `json:"final_equipment"`
}

func Evaluate(codes []string, details, cycles, average bool) (map[string]Evaluation, error) {
	// +gocover:ignore:block public dependency wrapper
	return evaluate(defaultDeps, codes, details, cycles, average)
}

func evaluate(d deps, codes []string, details, cycles, average bool) (map[string]Evaluation, error) {
	cache.BeginFightSimulationBatch()
	defer cache.FlushFightSimulationBatch()
	best.ResetSimulationCache()
	if len(codes) > 0 {
		seen := map[string]bool{}
		for _, code := range codes {
			if seen[code] {
				continue
			}
			item, ok := catalog.Items().Get(code)
			if !ok || !isEquipment(*item) {
				return nil, fmt.Errorf("item is not equipment: %s", code)
			}
			seen[code] = true
		}
	}
	characters, err := d.accountsCharacters("")
	if err != nil {
		return nil, err
	}
	if len(characters) == 0 {
		return nil, fmt.Errorf("account has no characters")
	}
	character := characters[0]
	for _, candidate := range characters[1:] {
		if candidate.Level < character.Level {
			character = candidate
		}
	}
	simulationCharacter := schemas.CharacterSchema{Level: character.Level}
	owned, err := globalOwned(d, characters)
	if err != nil {
		return nil, err
	}
	allCodes := equipmentCodes(simulationCharacter, owned)
	explicitCodes := len(codes) > 0
	if !explicitCodes {
		codes = allCodes
	}
	combatAvailable := combatItems(simulationCharacter, owned)
	if explicitCodes {
		for _, code := range codes {
			if combatAvailable[code] > 0 {
				continue
			}
			item, ok := catalog.Items().Get(code)
			if ok {
				combatAvailable[code] = equipmentQuantityLimit(code, *item)
			}
		}
	}
	result := make(map[string]Evaluation, len(codes))
	for _, code := range codes {
		item, ok := catalog.Items().Get(code)
		if !ok || !isEquipment(*item) || !best.CanEquip(simulationCharacter, *item) {
			continue
		}
		result[code] = Evaluation{Monsters: map[string]string{}}
	}

	monsters := catalog.Monsters.Filter(func(m *schemas.MonsterSchema) bool { return m.Type != "boss" && m.Type != "raid_boss" })
	sort.Slice(monsters, func(i, j int) bool { return monsters[i].Code < monsters[j].Code })
	normalCombat, err := cachedMarkCombat(d, simulationCharacter, monsters, combatAvailable, "normal")
	if err != nil {
		return nil, err
	}
	mergeCombatUsage(result, normalCombat, details)
	err = markCrafting(d, simulationCharacter, owned, result, details)
	if err != nil {
		return nil, err
	}

	for _, code := range insufficientCodes(simulationCharacter, owned) {
		available := cloneCounts(combatAvailable)
		delete(available, code)
		shortageCombat, err := cachedMarkCombat(d, simulationCharacter, monsters, available, "shortage of "+code)
		if err != nil {
			return nil, err
		}
		mergeCombatUsage(result, shortageCombat, details)
		err = markCrafting(d, simulationCharacter, available, result, details)
		if err != nil {
			return nil, err
		}
	}
	for _, code := range codes {
		without := cloneCounts(combatAvailable)
		delete(without, code)
		withoutCombat, err := cachedMarkCombat(d, simulationCharacter, monsters, without, "without "+code)
		if err != nil {
			return nil, err
		}
		mergeTransitions(result, code, normalCombat, withoutCombat, details, cycles, average)
	}
	return result, nil
}

func cachedMarkCombat(d deps, character schemas.CharacterSchema, monsters []*schemas.MonsterSchema, available map[string]int, scenario string) (map[string]combatResult, error) {
	key := combatCacheKey(character.Level, monsters, available)
	console.Debugf("usage: combat cache scenario=%s key=%s available=%s\n", scenario, key, canonicalAvailable(available))
	stored, ok := cache.GetUsageCombat(cache.UsageCombatType, key)
	if ok {
		var loadouts map[string]combatResult
		err := json.Unmarshal([]byte(stored.Results), &loadouts)
		if err == nil {
			return loadouts, nil
		}
	}
	loadouts, err := markCombat(d, character, monsters, available, scenario)
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(loadouts)
	if err != nil {
		//+gocover:ignore:block loadout map is always JSON-serializable
		return nil, err
	}
	cache.SaveUsageCombat(models.UsageCombat{
		Type:    cache.UsageCombatType,
		Key:     key,
		Version: cache.UsageCombatVersion,
		Results: string(encoded),
	})
	return loadouts, nil
}

func combatCacheKey(level int, monsters []*schemas.MonsterSchema, available map[string]int) string {
	monsterCodes := make([]string, 0, len(monsters))
	for _, monster := range monsters {
		monsterCodes = append(monsterCodes, monster.Code)
	}
	sort.Strings(monsterCodes)
	input := strconv.Itoa(level) + "|" + strings.Join(monsterCodes, ",") + "|" + canonicalAvailable(available)
	hash := sha256.Sum256([]byte(input))
	return hex.EncodeToString(hash[:])
}

func canonicalAvailable(available map[string]int) string {
	codes := make([]string, 0, len(available))
	for code, quantity := range available {
		if quantity > 0 {
			canonicalQuantity := quantity
			item, ok := catalog.Items().Get(code)
			if ok {
				if item.Type == "utility" {
					canonicalQuantity = 1
				} else if isEquipment(*item) {
					canonicalQuantity = min(canonicalQuantity, equipmentQuantityLimit(code, *item))
				}
			}
			codes = append(codes, code+"="+strconv.Itoa(canonicalQuantity))
		}
	}
	sort.Strings(codes)
	return strings.Join(codes, ",")
}

func equipmentQuantityLimit(code string, item schemas.ItemSchema) int {
	if code == "ring_of_the_adept" {
		return 6
	}
	if item.Type == "ring" {
		return 10
	}
	return 5
}

func markCombat(d deps, character schemas.CharacterSchema, monsters []*schemas.MonsterSchema, available map[string]int, scenario string) (map[string]combatResult, error) {
	loadouts := map[string]combatResult{}
	for _, monster := range monsters {
		console.Debugf("usage: checking %s against monster %s\n", scenario, monster.Code)
		fight, err := d.findFight(character, *monster, available, best.FightOptions{})
		if err != nil {
			return nil, fmt.Errorf("check monster %s (%s): %w", monster.Code, scenario, err)
		}
		loadouts[monster.Code] = combatResult{
			Winrate:        fight.Winrate,
			CycleSeconds:   fight.CycleCost,
			FinalEquipment: fight.FinalEquipment,
		}
	}
	return loadouts, nil
}

func mergeCombatUsage(result map[string]Evaluation, loadouts map[string]combatResult, details bool) {
	for monster, combat := range loadouts {
		if combat.Winrate < 100 {
			continue
		}
		loadout := combat.FinalEquipment
		for code := range result {
			if !loadoutContains(loadout, code) {
				continue
			}
			current := result[code]
			current.Needed = true
			if details {
				if current.Monsters == nil {
					current.Monsters = map[string]string{}
				}
				current.Monsters[monster] = combatState(combat)
			}
			result[code] = current
		}
	}
}

func combatState(combat combatResult) string {
	if combat.Winrate < 100 {
		return "defeat"
	}
	if combat.FinalEquipment["utility1"] != "" || combat.FinalEquipment["utility2"] != "" {
		return "utility"
	}
	return "victory"
}

func mergeTransitions(result map[string]Evaluation, code string, withItem, withoutItem map[string]combatResult, details, cycles, average bool) {
	evaluation, ok := result[code]
	if !ok {
		return
	}
	var withoutTotal, withTotal float32
	count := 0
	transitions := map[string]bool{}
	for monster, after := range withItem {
		before := withoutItem[monster]
		beforeState, afterState := combatState(before), combatState(after)
		if beforeState != afterState && (beforeState != "defeat" || afterState != "defeat") {
			transitions[beforeState+" → "+afterState] = true
		}
		if details {
			if beforeState == "defeat" && afterState == "defeat" {
				continue
			}
			if evaluation.Monsters == nil {
				evaluation.Monsters = map[string]string{}
			}
			if beforeState == afterState {
				evaluation.Monsters[monster] = afterState
			} else {
				evaluation.Monsters[monster] = beforeState + " → " + afterState
			}
		}
		if cycles {
			if evaluation.Cycles == nil {
				evaluation.Cycles = map[string]CycleComparison{}
			}
			evaluation.Cycles[monster] = cycleComparison(before, after)
		}
		if average && comparableCombat(before, after) {
			withoutTotal += before.CycleSeconds
			withTotal += after.CycleSeconds
			count++
		}
	}
	if average && count > 0 {
		withoutAverage := withoutTotal / float32(count)
		withAverage := withTotal / float32(count)
		withoutResult := successfulCombat(withoutAverage)
		withResult := successfulCombat(withAverage)
		comparison := cycleComparison(withoutResult, withResult)
		evaluation.Average = &CycleAverage{
			WithoutItem:        comparison.WithoutItem,
			WithItem:           comparison.WithItem,
			Delta:              comparison.Delta,
			Percent:            comparison.Percent,
			ComparableMonsters: count,
		}
	}
	for transition := range transitions {
		evaluation.Transitions = append(evaluation.Transitions, transition)
	}
	sort.Strings(evaluation.Transitions)
	result[code] = evaluation
}

func comparableCombat(withoutItem, withItem combatResult) bool {
	withoutState := combatState(withoutItem)
	withState := combatState(withItem)
	if withoutState != withState {
		return false
	}
	return withoutState == "victory" || withoutState == "utility"
}

func successfulCombat(cycleSeconds float32) combatResult {
	return combatResult{Winrate: 100, CycleSeconds: cycleSeconds}
}

func cycleComparison(withoutItem, withItem combatResult) CycleComparison {
	withoutSeconds := cycleSeconds(withoutItem)
	withSeconds := cycleSeconds(withItem)
	comparison := CycleComparison{
		WithoutItem: withoutSeconds,
		WithItem:    withSeconds,
		Delta:       withSeconds - withoutSeconds,
	}
	if withoutSeconds > 0 {
		percent := comparison.Delta / withoutSeconds * 100
		comparison.Percent = &percent
	}
	return comparison
}

func cycleSeconds(combat combatResult) float32 {
	if combat.Winrate < 100 {
		return 0
	}
	return combat.CycleSeconds
}

func markCrafting(d deps, character schemas.CharacterSchema, available map[string]int, result map[string]Evaluation, details bool) error {
	for _, priority := range []string{"wisdom", "prospecting"} {
		selected, err := d.findEquipment(character, best.EquipmentOptions{
			UniqueAdeptRing: true,
			Owned:           available,
			Priorities:      []string{priority},
		})
		if err != nil {
			return fmt.Errorf("check crafting priority %s: %w", priority, err)
		}
		loadout := characterLoadout(character)
		for slot, item := range selected {
			loadout[slot] = item.Code
		}
		for code := range result {
			if loadoutContains(loadout, code) {
				current := result[code]
				current.Needed = true
				if details && !contains(current.Effects, priority) {
					current.Effects = append(current.Effects, priority)
				}
				result[code] = current
			}
		}
	}
	return nil
}

func globalOwned(d deps, characters []schemas.CharacterSchema) (map[string]int, error) {
	owned := map[string]int{}
	bank, err := d.myBankItems()
	if err != nil {
		return nil, err
	}
	for _, item := range bank {
		owned[item.Code] += item.Quantity
	}
	for _, character := range characters {
		for _, code := range characterLoadout(character) {
			if code != "" {
				owned[code]++
			}
		}
		if character.Inventory != nil {
			for _, item := range *character.Inventory {
				owned[item.Code] += item.Quantity
			}
		}
	}
	return owned, nil
}

func equipmentCodes(character schemas.CharacterSchema, owned map[string]int) []string {
	codes := []string{}
	for code := range owned {
		item, ok := catalog.Items().Get(code)
		if ok && isEquipment(*item) && best.CanEquip(character, *item) {
			codes = append(codes, code)
		}
	}
	sort.Strings(codes)
	return codes
}

func insufficientCodes(character schemas.CharacterSchema, owned map[string]int) []string {
	codes := []string{}
	for _, code := range equipmentCodes(character, owned) {
		item, _ := catalog.Items().Get(code)
		required := 5
		if item.Type == "ring" {
			required = 10
			if code == "ring_of_the_adept" {
				required = 5
			}
		}
		if owned[code] < required {
			codes = append(codes, code)
		}
	}
	return codes
}

func isEquipment(item schemas.ItemSchema) bool {
	_, ok := catalog.EquipmentTypeToSlots[item.Type]
	return ok && item.Type != "utility" && item.Subtype != "tool"
}

func combatItems(character schemas.CharacterSchema, owned map[string]int) map[string]int {
	available := map[string]int{}
	for code, quantity := range owned {
		item, ok := catalog.Items().Get(code)
		if !ok || quantity < 1 {
			continue
		}
		if (isEquipment(*item) || item.Type == "utility") && best.CanEquip(character, *item) {
			available[code] = quantity
		}
	}
	return available
}

func cloneCounts(source map[string]int) map[string]int {
	result := map[string]int{}
	for code, quantity := range source {
		result[code] = quantity
	}
	return result
}

func loadoutContains(loadout map[string]string, code string) bool {
	for _, selected := range loadout {
		if selected == code {
			return true
		}
	}
	return false
}

func contains(values []string, value string) bool {
	for _, candidate := range values {
		if candidate == value {
			return true
		}
	}
	return false
}

func characterLoadout(c schemas.CharacterSchema) map[string]string {
	return map[string]string{
		"amulet":     c.AmuletSlot,
		"artifact1":  c.Artifact1Slot,
		"artifact2":  c.Artifact2Slot,
		"artifact3":  c.Artifact3Slot,
		"bag":        c.BagSlot,
		"body_armor": c.BodyArmorSlot,
		"boots":      c.BootsSlot,
		"helmet":     c.HelmetSlot,
		"leg_armor":  c.LegArmorSlot,
		"ring1":      c.Ring1Slot,
		"ring2":      c.Ring2Slot,
		"rune":       c.RuneSlot,
		"shield":     c.ShieldSlot,
		"utility1":   c.Utility1Slot,
		"utility2":   c.Utility2Slot,
		"weapon":     c.WeaponSlot,
	}
}
