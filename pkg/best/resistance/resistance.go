package resistance

import (
	"cmp"
	"maps"
	"math"
	"slices"

	"github.com/br-lemes/golem/pkg/catalog"
	"github.com/br-lemes/golem/pkg/schemas"
	"github.com/br-lemes/golem/pkg/utils"
)

// Options controls which items can be selected.
type Options struct {
	// Available limits items to the given quantities. A nil map allows every
	// item in the catalog.
	Available map[string]int
	// Without excludes item codes from the selection.
	Without map[string]bool
}

// Totals holds the summed elemental resistances of a loadout.
type Totals struct {
	Fire  int `json:"fire"`
	Water int `json:"water"`
	Earth int `json:"earth"`
	Air   int `json:"air"`
}

// Result holds the best resistance loadout and resulting incoming damage.
type Result struct {
	BaseDamage     int               `json:"base_damage"`
	IncomingDamage int               `json:"incoming_damage"`
	Resistances    Totals            `json:"resistances"`
	Items          map[string]string `json:"items"`
}

type scoredItem struct {
	code     string
	itemType string
	score    int
	res      Totals
}

// Find calculates the best resistance gear for character against monster.
func Find(monster schemas.MonsterSchema, character schemas.CharacterSchema, options Options) Result {
	candidates := collectCandidates(monster, character, options)
	slots := slices.Collect(maps.Keys(catalog.EquipmentSlotToTypes))
	slices.Sort(slots)

	chosen := make(map[string]string)
	var totals Totals

	for i := 0; i < len(slots); {
		itemType := catalog.EquipmentSlotToTypes[slots[i]]
		j := i
		for j < len(slots) && catalog.EquipmentSlotToTypes[slots[j]] == itemType {
			j++
		}
		groupSlots := slots[i:j]
		best := bestGroup(groupSlots, itemType, candidates, options.Available)
		for _, slot := range groupSlots {
			if item, ok := best[slot]; ok {
				chosen[slot] = item.code
				totals.Fire += item.res.Fire
				totals.Water += item.res.Water
				totals.Earth += item.res.Earth
				totals.Air += item.res.Air
			}
		}
		i = j
	}

	return Result{
		BaseDamage:     totalDamage(monster, Totals{}),
		IncomingDamage: totalDamage(monster, totals),
		Resistances:    totals,
		Items:          chosen,
	}
}

func collectCandidates(monster schemas.MonsterSchema, character schemas.CharacterSchema, options Options) []scoredItem {
	var candidates []scoredItem
	for _, item := range catalog.Items().Equipments().All() {
		if options.Without[item.Code] {
			continue
		}
		if options.Available != nil && options.Available[item.Code] < 1 {
			continue
		}
		if !utils.MeetsItemConditions(character, *item) {
			continue
		}
		res := itemResistances(*item)
		score := res.Fire*monster.AttackFire +
			res.Water*monster.AttackWater +
			res.Earth*monster.AttackEarth +
			res.Air*monster.AttackAir
		if score <= 0 {
			continue
		}
		candidates = append(candidates, scoredItem{
			code:     item.Code,
			itemType: item.Type,
			score:    score,
			res:      res,
		})
	}
	slices.SortFunc(candidates, func(a, b scoredItem) int {
		if a.score != b.score {
			return cmp.Compare(b.score, a.score)
		}
		return cmp.Compare(a.code, b.code)
	})
	return candidates
}

func bestGroup(slots []string, itemType string, candidates []scoredItem, available map[string]int) map[string]scoredItem {
	var pool []scoredItem
	for _, c := range candidates {
		if c.itemType == itemType {
			pool = append(pool, c)
		}
	}
	if len(pool) == 0 {
		return nil
	}

	counts := make(map[string]int, len(pool))
	for _, c := range pool {
		if available == nil {
			counts[c.code] = len(slots)
		} else {
			counts[c.code] = available[c.code]
		}
	}

	bestScore := 0
	var best map[string]scoredItem
	current := make(map[string]scoredItem, len(slots))

	var visit func(pos, score int)
	visit = func(pos, score int) {
		if pos == len(slots) {
			if score > bestScore {
				bestScore = score
				best = maps.Clone(current)
			}
			return
		}
		slot := slots[pos]
		visit(pos+1, score)
		for _, item := range pool {
			if counts[item.code] == 0 {
				continue
			}
			if itemType != "ring" && slices.ContainsFunc(slots[:pos], func(s string) bool {
				c, ok := current[s]
				return ok && c.code == item.code
			}) {
				continue
			}
			counts[item.code]--
			current[slot] = item
			visit(pos+1, score+item.score)
			delete(current, slot)
			counts[item.code]++
		}
	}
	visit(0, 0)
	return best
}

func itemResistances(item schemas.ItemSchema) Totals {
	if item.Effects == nil {
		return Totals{}
	}
	var res Totals
	for _, effect := range *item.Effects {
		switch effect.Code {
		case "res_fire":
			res.Fire += effect.Value
		case "res_water":
			res.Water += effect.Value
		case "res_earth":
			res.Earth += effect.Value
		case "res_air":
			res.Air += effect.Value
		}
	}
	return res
}

func totalDamage(monster schemas.MonsterSchema, res Totals) int {
	return elementDamage(monster.AttackFire, res.Fire) +
		elementDamage(monster.AttackWater, res.Water) +
		elementDamage(monster.AttackEarth, res.Earth) +
		elementDamage(monster.AttackAir, res.Air)
}

func elementDamage(attack, resistance int) int {
	if attack <= 0 {
		return 0
	}
	factor := math.Max(0, 1-float64(resistance)/100)
	return int(math.Round(float64(attack) * factor))
}
