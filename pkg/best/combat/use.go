package combat

import (
	"fmt"
	"maps"
	"slices"

	"github.com/br-lemes/golem/pkg/catalog"
	"github.com/br-lemes/golem/pkg/parser"
	"github.com/br-lemes/golem/pkg/schemas"
)

type useRequirement struct {
	code     string
	slots    []string
	quantity *int
	eligible []bool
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
	var visit func(int, int)
	visit = func(index, character int) {
		if index == len(requirements) {
			plan := make([]map[string]string, len(loadouts))
			for i := range loadouts {
				plan[i] = maps.Clone(loadouts[i])
			}
			plans = append(plans, plan)
			return
		}
		requirement := requirements[index]
		if character == len(characters) {
			visit(index+1, 0)
			return
		}
		if !requirement.eligible[character] {
			visit(index, character+1)
			return
		}
		for _, slot := range requirement.slots {
			if loadouts[character][slot] != "" {
				continue
			}
			loadouts[character][slot] = requirement.code
			if partyLoadoutsAvailable(characters, loadouts, available, options.AdeptRing) && requiredUtilitiesAvailable(loadouts, available) {
				visit(index, character+1)
			}
			delete(loadouts[character], slot)
			if slot != "utility1" && slot != "utility2" {
				break
			}
		}
	}
	visit(0, 0)
	if len(plans) == 0 {
		return nil, fmt.Errorf("cannot satisfy required items with available stock")
	}
	return plans, nil
}

func requiredUtilitiesAvailable(loadouts []map[string]string, available map[string]int) bool {
	used := make(map[string]int)
	for _, loadout := range loadouts {
		for _, slot := range simulationBestUtilitySlots {
			code := loadout[slot]
			if code != "" {
				used[code]++
				if used[code] > available[code] {
					return false
				}
			}
		}
	}
	return true
}

func parseUseRequirements(characters []schemas.CharacterSchema, options FightOptions) ([]useRequirement, error) {
	type useInput struct {
		text   string
		target int
	}
	var inputs []useInput
	for i, values := range options.UseByCharacter {
		if len(values) > 0 && i >= len(characters) {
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
		if parsed.Slot != nil {
			return nil, fmt.Errorf("slot cannot be specified for required item: %s", parsed.Code)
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
			slots:    slots,
			quantity: parsed.Quantity,
			eligible: make([]bool, len(characters)),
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
