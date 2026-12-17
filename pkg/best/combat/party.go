package combat

import (
	"github.com/br-lemes/golem/pkg/schemas"
)

func partyAvailable(characters []schemas.CharacterSchema) (map[string]int, error) {
	available, err := bankAvailable()
	if err != nil {
		return nil, err
	}
	for _, character := range characters {
		if character.Inventory != nil {
			for _, item := range *character.Inventory {
				if item.Code != "" && item.Quantity > 0 {
					available[item.Code] += item.Quantity
				}
			}
		}
		for _, code := range characterSlots(character) {
			if code != "" {
				available[code]++
			}
		}
		for _, utility := range []struct {
			code     string
			quantity int
		}{
			{character.Utility1Slot, character.Utility1SlotQuantity},
			{character.Utility2Slot, character.Utility2SlotQuantity},
		} {
			if utility.code != "" && utility.quantity > 0 {
				available[utility.code] += utility.quantity
			}
		}
	}
	return available, nil
}

func partyLoadoutsAvailable(characters []schemas.CharacterSchema, loadouts []map[string]string, available map[string]int, allowDuplicateAdeptRing bool) bool {
	if len(characters) != len(loadouts) {
		return false
	}
	used := make(map[string]int)
	for index, loadout := range loadouts {
		if !allowDuplicateAdeptRing && !adeptRingAllowed(characters[index], loadout) {
			return false
		}
		artifacts := make(map[string]bool)
		utilities := make(map[string]bool)
		for slot, code := range loadout {
			if code == "" {
				continue
			}
			switch slot {
			case "utility1", "utility2":
				if utilities[code] || available[code] < 1 {
					return false
				}
				utilities[code] = true
				continue
			case "artifact1", "artifact2", "artifact3":
				if artifacts[code] {
					return false
				}
				artifacts[code] = true
			}
			used[code]++
			if used[code] > available[code] {
				return false
			}
		}
	}
	return true
}
