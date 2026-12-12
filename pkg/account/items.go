package account

import (
	"slices"

	"github.com/br-lemes/golem/pkg/schemas"
)

type ItemsOptions struct {
	Bank       bool
	Inventory  bool
	Equipped   bool
	Characters []string
}

type ItemLocations struct {
	Bank       map[string]int
	Characters map[string]CharacterItems
}

type CharacterItems struct {
	Inventory map[string]int
	Equipped  map[string]int
}

var Items = func(options ItemsOptions) (ItemLocations, error) {
	result := ItemLocations{
		Bank:       map[string]int{},
		Characters: map[string]CharacterItems{},
	}
	if options.Bank {
		items, err := BankItems()
		if err != nil {
			return ItemLocations{}, err
		}
		for _, item := range items {
			addQuantity(result.Bank, item.Code, item.Quantity)
		}
	}
	if !options.Inventory && !options.Equipped {
		return result, nil
	}
	if options.Characters != nil && len(options.Characters) == 0 {
		return result, nil
	}
	characters, err := Characters()
	if err != nil {
		return ItemLocations{}, err
	}
	for _, character := range characters {
		if options.Characters != nil && !slices.Contains(options.Characters, character.Name) {
			continue
		}
		items := CharacterItems{
			Inventory: map[string]int{},
			Equipped:  map[string]int{},
		}
		if options.Inventory && character.Inventory != nil {
			for _, item := range *character.Inventory {
				addQuantity(items.Inventory, item.Code, item.Quantity)
			}
		}
		if options.Equipped {
			addEquipped(items.Equipped, character)
		}
		result.Characters[character.Name] = items
	}
	return result, nil
}

func (items ItemLocations) Total(code string) int {
	total := items.Bank[code]
	for _, character := range items.Characters {
		total += character.Inventory[code] + character.Equipped[code]
	}
	return total
}

func (items ItemLocations) Totals() map[string]int {
	result := map[string]int{}
	addAll := func(quantities map[string]int) {
		for code, quantity := range quantities {
			addQuantity(result, code, quantity)
		}
	}
	addAll(items.Bank)
	for _, character := range items.Characters {
		addAll(character.Inventory)
		addAll(character.Equipped)
	}
	return result
}

func addQuantity(items map[string]int, code string, quantity int) {
	if code != "" && quantity > 0 {
		items[code] += quantity
	}
}

func addEquipped(items map[string]int, character schemas.CharacterSchema) {
	for _, code := range []string{
		character.AmuletSlot,
		character.Artifact1Slot,
		character.Artifact2Slot,
		character.Artifact3Slot,
		character.BagSlot,
		character.BodyArmorSlot,
		character.BootsSlot,
		character.HelmetSlot,
		character.LegArmorSlot,
		character.Ring1Slot,
		character.Ring2Slot,
		character.RuneSlot,
		character.ShieldSlot,
		character.WeaponSlot,
	} {
		addQuantity(items, code, 1)
	}
	addQuantity(items, character.Utility1Slot, character.Utility1SlotQuantity)
	addQuantity(items, character.Utility2Slot, character.Utility2SlotQuantity)
}
