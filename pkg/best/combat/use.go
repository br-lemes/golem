package combat

import (
	"fmt"
	"maps"
	"math/bits"
	"slices"

	"github.com/br-lemes/golem/pkg/catalog"
	"github.com/br-lemes/golem/pkg/parser"
	"github.com/br-lemes/golem/pkg/schemas"
)

type useRequirement struct {
	code     string
	slot     string
	quantity *int
	eligible []bool
	targeted bool
}

func matchesFixed(loadout, fixed map[string]string) bool {
	for slot, code := range fixed {
		if loadout[slot] != code {
			return false
		}
	}
	return true
}

func usePlans(characters []schemas.CharacterSchema, options FightOptions, available map[string]int, requirements []useRequirement) ([][]map[string]string, error) {
	for _, requirement := range requirements {
		if requirement.quantity != nil {
			available[requirement.code] = *requirement.quantity
		}
	}
	for _, requirement := range requirements {
		if available[requirement.code] < 1 {
			return nil, fmt.Errorf("item not available: %s", requirement.code)
		}
	}
	loadouts := make([]map[string]string, len(characters))
	for i := range loadouts {
		loadouts[i] = make(map[string]string)
	}
	var plans [][]map[string]string
	best := -1
	var visit func(int, int)
	visit = func(index, count int) {
		if index == len(requirements) {
			if count < best {
				return
			}
			if count > best {
				best = count
				plans = nil
			}
			plan := make([]map[string]string, len(loadouts))
			for i := range loadouts {
				plan[i] = maps.Clone(loadouts[i])
			}
			plans = append(plans, plan)
			return
		}
		requirement := requirements[index]
		item, _ := catalog.Items().Get(requirement.code)
		eligibleMask := 0
		for i, eligible := range requirement.eligible {
			if eligible {
				eligibleMask |= 1 << i
			}
		}
		independent := true
		for otherIndex, other := range requirements {
			if otherIndex != index && other.code == requirement.code {
				independent = false
				break
			}
		}
		if requirement.code == "ring_of_the_adept" && !options.AdeptRing {
			independent = false
		}
		for mask := 1; mask < 1<<len(characters); mask++ {
			if mask & ^eligibleMask != 0 || ((item.Type == "utility" || requirement.targeted) && mask != eligibleMask) {
				continue
			}
			if independent && available[requirement.code] >= bits.OnesCount(uint(eligibleMask)) && mask != eligibleMask {
				continue
			}
			valid := true
			added := 0
			assigned := 0
			for i := range characters {
				if mask&(1<<i) == 0 {
					continue
				}
				if loadouts[i][requirement.slot] == requirement.code {
					continue
				}
				if loadouts[i][requirement.slot] != "" {
					valid = false
					break
				}
				loadouts[i][requirement.slot] = requirement.code
				assigned |= 1 << i
				added++
			}
			if valid && partyLoadoutsAvailable(characters, loadouts, available, options.AdeptRing) {
				visit(index+1, count+added)
			}
			for i := range characters {
				if assigned&(1<<i) != 0 {
					delete(loadouts[i], requirement.slot)
				}
			}
		}
	}
	visit(0, 0)
	if len(plans) == 0 {
		return nil, fmt.Errorf("cannot satisfy required items with available stock")
	}
	return plans, nil
}

func parseUseRequirements(characters []schemas.CharacterSchema, options FightOptions) ([]useRequirement, error) {
	type useInput struct {
		text   string
		target int
	}
	var inputs []useInput
	for i, values := range options.UseByCharacter {
		if len(values) > 0 && (len(characters) < 2 || i >= len(characters)) {
			return nil, fmt.Errorf("--use%d requires a group with that position", i+1)
		}
		for _, value := range values {
			inputs = append(inputs, useInput{text: value, target: i})
		}
	}
	for _, value := range options.Use {
		inputs = append(inputs, useInput{text: value, target: -1})
	}
	requirements := make([]useRequirement, 0, len(inputs))
	quantities := make(map[string]bool)
	for _, input := range inputs {
		items, err := parser.Items([]string{input.text})
		if err != nil {
			return nil, err
		}
		parsed := items[0]
		item, _ := catalog.Items().Get(parsed.Code)
		slots := fightItemSlots(*item)
		if len(slots) == 0 {
			return nil, fmt.Errorf("item cannot be used in combat: %s", parsed.Code)
		}
		if slices.Contains(options.Without, parsed.Code) {
			return nil, fmt.Errorf("item cannot be forbidden and forced: %s", parsed.Code)
		}
		equipment, err := parsed.EquipSchema()
		if err != nil {
			return nil, err
		}
		if equipment.Slot == "" {
			return nil, fmt.Errorf("slot is required for item: %s", parsed.Code)
		}
		if !slices.Contains(slots, equipment.Slot) {
			return nil, fmt.Errorf("item cannot be used in combat: %s", parsed.Code)
		}
		if parsed.Quantity != nil {
			if item.Type == "utility" {
				return nil, fmt.Errorf("utility quantity cannot be specified: %s", parsed.Code)
			}
			if quantities[parsed.Code] {
				return nil, fmt.Errorf("quantity specified more than once: %s", parsed.Code)
			}
			quantities[parsed.Code] = true
			if parsed.Code == "ring_of_the_adept" && *parsed.Quantity > 2*len(characters) {
				return nil, fmt.Errorf("quantity exceeds team capacity: %s", parsed.Code)
			}
		}
		requirement := useRequirement{
			code:     parsed.Code,
			slot:     equipment.Slot,
			quantity: parsed.Quantity,
			eligible: make([]bool, len(characters)),
			targeted: input.target >= 0,
		}
		for i, character := range characters {
			requirement.eligible[i] = CanEquip(character, *item) && (input.target < 0 || input.target == i)
		}
		if !slices.Contains(requirement.eligible, true) {
			return nil, fmt.Errorf("item cannot be equipped by any character: %s", parsed.Code)
		}
		requirements = append(requirements, requirement)
	}
	return requirements, nil
}
