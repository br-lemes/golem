package routine

import (
	"fmt"

	"github.com/br-lemes/golem/pkg/best"
	"github.com/br-lemes/golem/pkg/catalog"
	"github.com/br-lemes/golem/pkg/schemas"
	"github.com/br-lemes/golem/pkg/utils"
)

func GatherItem(character schemas.CharacterSchema, code string, quantity int, movement MoveOptions) (schemas.CharacterSchema, bool, error) {
	//+gocover:ignore:block production wrapper over tested implementation
	return gatherItem(defaultDeps, character, code, quantity, movement)
}

func gatherItem(d deps, character schemas.CharacterSchema, code string, quantity int, movement MoveOptions) (schemas.CharacterSchema, bool, error) {
	if quantity <= 0 {
		return character, true, nil
	}
	var selected *schemas.ResourceSchema
	bestRate := 0
	for _, resource := range catalog.Resources.All() {
		level, ok := utils.GetCharacterGatheringSkillLevel(character, resource.Skill)
		if !ok || level < resource.Level {
			continue
		}
		for _, drop := range resource.Drops {
			if drop.Code != code || drop.Rate <= 0 || (bestRate > 0 && drop.Rate >= bestRate) {
				continue
			}
			results := find(d, character, resource.Code, nil, eventPoints(d, resource.Code))
			accessible := false
			for _, result := range results {
				if canUseRequirements(result.Requirements, movement.AllowGold) {
					accessible = true
					break
				}
			}
			if accessible {
				selected = resource
				bestRate = drop.Rate
			}
		}
	}
	if selected == nil {
		return character, false, nil
	}
	equipments, err := d.findEquipmentSchemas(character, best.EquipmentOptions{
		UniqueAdeptRing: true,
		Priorities:      best.GatheringPriorities(character, selected),
	})
	if err != nil {
		return character, true, err
	}
	character, err = equip(d, character.Name, equipments, EquipOptions{
		Movement:       movement,
		ClearUtilities: true,
	})
	if err != nil {
		return character, true, err
	}
	collected := 0
	for collected < quantity {
		var err error
		character, err = inventory(d, nil, character, nil, movement)
		if err != nil {
			return character, true, err
		}
		if InventorySpace(character) == 0 {
			return character, true, fmt.Errorf("no inventory space to gather %s", code)
		}
		character, err = move(d, character, selected.Code, movement)
		if err != nil {
			return character, true, err
		}
		result, err := d.myActionGathering(character.Name)
		if err != nil {
			return character, true, err
		}
		character = result.Character
		for _, item := range result.Details.Items {
			if item.Code == code {
				collected += item.Quantity
			}
		}
	}
	return character, true, nil
}
